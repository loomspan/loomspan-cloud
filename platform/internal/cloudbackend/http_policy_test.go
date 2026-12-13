package cloudbackend

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

func TestHTTPResponseBudgets(t *testing.T) {
	const prefix = "/api/cloud/v1/applications/"
	backend := New()
	backend.runtime.Store(&RuntimeState{Startup: cloudconfig.Startup{MissionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}})
	for _, tc := range []struct {
		method, path string
		want         time.Duration
	}{
		{"POST", prefix + "u42-sales/publish", 210 * time.Second},
		{"POST", prefix + "u42-sales/restart", 210 * time.Second},
		{"POST", "/mcp", 210 * time.Second},
		{"GET", "/mcp", 0},
		{"POST", "/mcp/", 0},
		{"GET", prefix + "u42-sales/restart", 0},
		{"POST", prefix + "u42-sales/restart/", 0},
		{"POST", prefix + "u42-sales/x/restart", 0},
		{"POST", prefix + "u42-sales/invoke", 150 * time.Second},
		{"POST", prefix + "u42-sales/invoke?query=value", 150 * time.Second},
		{"GET", prefix + "u42-sales/publish", 0},
		{"PUT", prefix + "u42-sales/invoke", 0},
		{"POST", prefix + "u42-sales/invoke/", 0},
		{"POST", prefix + "u42-sales/x/invoke", 0},
		{"POST", prefix + "u42%2Fsales/invoke", 0},
		{"POST", prefix + "/publish", 0},
		{"POST", prefix + "u42-sales/staging", 0},
		{"POST", "/readyz", 0},
		{"POST", "/api/cloud/v2/applications/u42-sales/publish", 0},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			for _, counted := range []bool{false, true} {
				body := "unmodified request"
				req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(body))
				if !counted {
					req.ContentLength = -1
				}
				start := time.Now()
				next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					deadline, ok := r.Context().Deadline()
					if tc.want == 0 && ok {
						t.Fatal("unbounded route got a deadline")
					}
					if tc.want > 0 && (!ok || deadline.Before(start.Add(tc.want)) || deadline.After(time.Now().Add(tc.want))) {
						t.Fatalf("deadline = %v, want a %v budget", deadline, tc.want)
					}
					data, err := io.ReadAll(r.Body)
					if err != nil || string(data) != body || r.ContentLength != req.ContentLength {
						t.Fatal("policy changed the request body")
					}
				})
				backend.applyHTTPPolicy(next).ServeHTTP(httptest.NewRecorder(), req)
			}
		})
	}
	for _, path := range []string{prefix + "u42-sales/invoke", "/mcp"} {
		req := httptest.NewRequest("POST", path, nil)
		deadline := time.Now().Add(time.Second)
		ctx, cancel := context.WithDeadline(req.Context(), deadline)
		backend.applyHTTPPolicy(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			got, ok := request.Context().Deadline()
			if !ok || !got.Equal(deadline) {
				t.Fatalf("earlier deadline for %s changed: %v", path, got)
			}
		})).ServeHTTP(httptest.NewRecorder(), req.WithContext(ctx))
		cancel()
	}
}

func TestStreamFlushAndUnboundedWriteDeadline(t *testing.T) {
	backend := New()
	bounded := make(chan bool, 1)
	stream, disconnected := make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			deadline, ok := r.Context().Deadline()
			<-r.Context().Done()
			// The socket and context share a deadline. If the socket fires
			// first, net/http cancels the request before the context timer runs.
			bounded <- ok && !time.Now().Before(deadline)
			return
		}
		fmt.Fprintln(w, "first")
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		if r.URL.Path == "/disconnect" {
			<-r.Context().Done()
			close(disconnected)
			return
		}
		select {
		case <-stream:
			fmt.Fprintln(w, "second")
			_ = http.NewResponseController(w).Flush()
		case <-r.Context().Done():
		}
	})
	server := httptest.NewServer(withResponseBudget(handler, func(r *http.Request) time.Duration {
		if backend.responseBudget(r) > 0 {
			return 35 * time.Millisecond
		}
		return 0
	}))
	defer server.Close()
	client := &http.Client{Timeout: 4 * time.Second}
	response, err := client.Get(server.URL + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	reader := bufio.NewReader(response.Body)
	readLine(t, reader, "first\n")
	post, err := client.Post(server.URL+"/api/cloud/v1/applications/u42-sales/publish", "application/json", nil)
	if err == nil {
		post.Body.Close()
		t.Fatal("bounded request wrote a response after its socket deadline")
	}
	select {
	case expired := <-bounded:
		if !expired {
			t.Error("handler canceled without reaching its request deadline")
		}
	case <-time.After(time.Second):
		t.Fatal("no bounded deadline reached")
	}
	close(stream)
	readLine(t, reader, "second\n")
	response, err = client.Get(server.URL + "/disconnect")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("disconnect did not cancel the context")
	}
}

func TestBoundedRouteStopsReadingIncompleteBody(t *testing.T) {
	backend := New()
	for _, headers := range []string{"Content-Length: 2\r\n\r\nx", "Transfer-Encoding: chunked\r\n\r\n2\r\nx"} {
		read := make(chan error, 1)
		handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			read <- err
		})
		server := httptest.NewServer(withResponseBudget(handler, func(r *http.Request) time.Duration {
			if backend.responseBudget(r) > 0 {
				return 50 * time.Millisecond
			}
			return 0
		}))
		t.Cleanup(server.Close)
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		if _, err := io.WriteString(conn, "POST /api/cloud/v1/applications/u42-sales/invoke HTTP/1.1\r\nHost: localhost\r\n"+headers); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-read:
			if !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Errorf("body read returned %v, want deadline exceeded", err)
			}
		case <-time.After(time.Second):
			t.Fatal("request body read exceeded the route budget")
		}
	}
}

func readLine(t *testing.T, reader *bufio.Reader, want string) {
	t.Helper()
	if line, err := reader.ReadString('\n'); err != nil || line != want {
		t.Fatalf("line: %q, %v, want %q", line, err, want)
	}
}
