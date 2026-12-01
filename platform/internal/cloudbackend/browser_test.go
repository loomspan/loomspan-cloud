package cloudbackend

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/webhost"
)

func TestCloudBrowserProfile(t *testing.T) {
	backend := NewInCluster(fstest.MapFS{
		"index.html":             {Data: []byte("<html>cloud shell</html>")},
		"assets/app-abcdefgh.js": {Data: []byte("console.log('fixture')")},
	})
	issuer := newRESTIssuer(t)
	state := routeRuntime(backend, issuer, &applicationSpy{})
	state.setPublicOrigin(fixtureCloudOrigin)
	state.Startup = cloudconfig.Startup{
		Issuer: issuer.url, IssuerOrigin: issuer.server.URL, SupabasePublishableKey: "sb_publishable_browser_fixture",
	}
	for _, route := range []struct{ path, cache, content string }{
		{"/", "no-store", "cloud shell"},
		{"/oauth/consent?authorization_id=fixture", "no-store", "cloud shell"},
		{webhost.ProfilePath, "no-store", `"profile":"cloud"`},
		{"/assets/app-abcdefgh.js", "public, max-age=31536000, immutable", "console.log"},
	} {
		recorder := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, route.path, nil))
		if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != route.cache ||
			!strings.Contains(recorder.Body.String(), route.content) ||
			!strings.Contains(recorder.Header().Get("Content-Security-Policy"), "connect-src 'self' "+issuer.server.URL+";") {
			t.Fatalf("unexpected Full Cloud browser response for %s: %d", route.path, recorder.Code)
		}
		if route.path == webhost.ProfilePath &&
			(!strings.Contains(recorder.Body.String(), issuer.url) || !strings.Contains(recorder.Body.String(), issuer.server.URL+companionNameRPCPath) ||
				!strings.Contains(recorder.Body.String(), state.Startup.SupabasePublishableKey)) {
			t.Fatal("browser profile does not expose the issuer public settings")
		}
	}
	for _, path := range []string{"/api/cloud/v1/missing", "/api/console/v1/bootstrap", "/.well-known/missing", "/mcp/missing"} {
		recorder := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound || strings.Contains(recorder.Body.String(), "cloud shell") {
			t.Fatalf("unknown API path %s fell through to browser shell", path)
		}
	}
}

func TestCloudBrowserSession(t *testing.T) {
	backend, issuer, store := New(), newRESTIssuer(t), &applicationSpy{}
	routeRuntime(backend, issuer, store)
	for _, tc := range []struct {
		audience any
		want     int
	}{
		{"authenticated", 200}, {[]string{"other", "authenticated"}, 200}, {fixtureCloudOrigin + mcpPath, 401}, {nil, 401},
	} {
		claims := issuer.claims(" Caller@Example.Test ")
		claims["aud"] = tc.audience
		recorder := httptest.NewRecorder()
		backend.Handler().ServeHTTP(recorder, createRequest(http.MethodGet, browserSessionPath, signREST(t, issuer.key, claims), ""))
		if recorder.Code != tc.want || recorder.Header().Get("Set-Cookie") != "" ||
			recorder.Header().Get("Cache-Control") != "no-store" ||
			(tc.want == 200 && recorder.Body.String() != "{\"email\":\"caller@example.test\"}\n") {
			t.Fatalf("browser session status = %d, want %d", recorder.Code, tc.want)
		}
	}
	if store.discoveries != 0 || store.lookups != 0 {
		t.Fatal("browser identity verification reached application storage")
	}
}
