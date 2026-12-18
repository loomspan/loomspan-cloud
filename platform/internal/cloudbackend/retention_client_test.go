package cloudbackend

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRetentionDialRetry(t *testing.T) {
	for _, code := range []int{204, 307, 500, 0} {
		var requests, dials atomic.Int32
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if code == 0 {
				panic(http.ErrAbortHandler)
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(code)
		}))
		client := server.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		transport := client.Transport.(*http.Transport)
		transport.DisableKeepAlives = true
		transport.DialContext = retryRetentionDial(func(ctx context.Context, network, addr string) (net.Conn, error) {
			if dials.Add(1) == 1 {
				return nil, errors.New("temporary failure")
			}
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		})
		err := (retentionClient{server.URL, client}).call(t.Context(), "POST", "check", struct{}{}, nil, 0)
		server.Close()
		if (err == nil) != (code == 204) || requests.Load() != 1 || dials.Load() != 2 {
			t.Fatal(code, err, requests.Load(), dials.Load())
		}
	}
	calls := 0
	dial := retryRetentionDial(func(context.Context, string, string) (net.Conn, error) { calls++; return nil, errors.New("failure") })
	if _, e := dial(t.Context(), "tcp", ""); e == nil || calls != 3 {
		t.Fatal(calls, e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := dial(ctx, "tcp", ""); !errors.Is(e, context.Canceled) || calls != 3 {
		t.Fatal(calls, e)
	}
}
