package cloudbackend

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/release"
)

func TestFullCloudWiresSharedProxyWithoutStandaloneRoutes(t *testing.T) {
	backend := New()
	if backend.api.proxy != backend.proxy || backend.placement.proxy != backend.proxy || backend.router.proxy != backend.proxy {
		t.Fatal("Full Cloud components must share one Console proxy")
	}
	if backend.api.placement != backend.placement || backend.api.router != backend.router {
		t.Fatal("Cloud API must share the composed placement controller and router")
	}
	if backend.proxy.expectedVersion != release.ProductVersion() {
		t.Fatal("Console proxy must use the linked compatibility version")
	}
	address, err := applicationclient.NormalizeAddress("https://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	policy := applicationclient.NetworkPolicy{
		ConnectTimeout: time.Second, ResponseHeaderTimeout: time.Second, RequestTimeout: time.Second,
		CABundlePEM: []byte("invalid"),
	}
	if _, err := backend.proxy.newClient(address, policy); err == nil {
		t.Fatal("shared application client did not enforce the supplied trust policy")
	}
	policy.CABundlePEM = nil
	client, err := backend.proxy.newClient(address, policy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/"},
		{http.MethodPost, "/mcp"},
		{http.MethodPost, "/api/console/v1/bootstrap"},
		{http.MethodPost, "/api/console/v1/pairing/exchange"},
		{http.MethodPost, "/api/console/v1/observability/instance"},
	} {
		recorder := httptest.NewRecorder()
		backend.Handler().ServeHTTP(recorder, httptest.NewRequest(route.method, route.path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404", route.method, route.path, recorder.Code)
		}
	}
}
