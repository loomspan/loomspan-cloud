package cloudbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

func TestInvokeBudgetsForHeadersAndBody(t *testing.T) {
	for _, tc := range []struct {
		name    string
		partial bool
		budget  time.Duration
	}{
		{"headers", false, 400 * time.Millisecond},
		{"body", true, 650 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tls := makeStageTLS(t)
			var dispatched atomic.Int32
			peer := tls.peer(t, func(w http.ResponseWriter, r *http.Request) {
				dispatched.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				if tc.partial {
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, `{"result":"unfinished`)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			})
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			client := tls.client(t, peer, "fixture")
			started := time.Now()
			result := client.Invoke(ctx, applicationclient.InvokeRequest{Namespace: "u1-sales", Skill: "echo",
				Caller: applicationclient.InvokeCaller{Issuer: "loomspan-cloud", Subject: "owner@example.com", Roles: []string{}},
				Input:  json.RawMessage(`{}`)}, tc.budget)
			elapsed := time.Since(started)
			if result.Disposition != applicationclient.InvokeUnknown || dispatched.Load() != 1 ||
				elapsed < tc.budget || elapsed >= tc.budget+2*time.Second {
				t.Fatalf("Invoke elapsed %v, dispatched %d, result %+v for %v budget", elapsed, dispatched.Load(), result, tc.budget)
			}
		})
	}
}

func TestInvokeOutboundDeadline(t *testing.T) {
	if os.Getenv("LOOMSPAN_TEST_INVOKE_DEADLINE") != "1" {
		t.Skip("set LOOMSPAN_TEST_INVOKE_DEADLINE=1 for real 75-second loopback exchanges")
	}
	const complete = `{"result":"ok","sessionId":"id"}`
	for _, tc := range []struct {
		name           string
		parent         time.Duration
		reply          func(http.ResponseWriter, *http.Request)
		status         int
		minimum, limit time.Duration
	}{
		{"delayed success", 90 * time.Second, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(32 * time.Second):
				fmt.Fprint(w, complete)
			case <-r.Context().Done():
			}
		}, 200, 31 * time.Second, 59 * time.Second},
		{"headers lost", 90 * time.Second, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}, 502, 74 * time.Second, 82 * time.Second},
		{"partial body", 90 * time.Second, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"result":"unfinished`)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}, 502, 74 * time.Second, 82 * time.Second},
		{"short parent deadline", time.Second, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}, 502, 900 * time.Millisecond, 3 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tls := makeStageTLS(t)
			var calls atomic.Int32
			peer := tls.peer(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "application/json")
				tc.reply(w, r)
			})
			client := tls.client(t, peer, "fixture")
			ctx, cancel := context.WithTimeout(t.Context(), tc.parent)
			defer cancel()
			started := time.Now()
			outcome := client.Invoke(ctx, applicationclient.InvokeRequest{Namespace: "u1-sales", Skill: "echo",
				Caller: applicationclient.InvokeCaller{Issuer: "loomspan-cloud", Subject: "owner@example.com", Roles: []string{}},
				Input:  json.RawMessage(`{}`)}, 75*time.Second)
			elapsed := time.Since(started)
			response := httptest.NewRecorder()
			writeInvocationResult(response, outcome)
			if response.Code != tc.status || calls.Load() != 1 || elapsed < tc.minimum || elapsed >= tc.limit {
				t.Fatalf("elapsed %v, dispatched %d, response %d %s", elapsed, calls.Load(), response.Code, response.Body)
			}
			t.Logf("elapsed %v, dispatches %d, HTTP %d %s", elapsed, calls.Load(), response.Code, response.Body)
		})
	}
}
