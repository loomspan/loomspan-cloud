package cloudbackend

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPostgresCloudCompanionDiscoveryIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "companion")
	issuer, backend := newRESTIssuer(t), New()
	endpoint, stop := serveFixture(t, ctx, backend, settings, StartupDependencies{
		PublicOrigin:    fixtureCloudOrigin,
		IssuerTransport: issuer.server.Client().Transport,
	}, slog.New(slog.DiscardHandler), issuer.url)
	defer stop()
	waitForStatus(t, ctx, endpoint, http.StatusOK)
	base := strings.TrimSuffix(endpoint, ReadinessPath)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	other := issuer.bearer(t, "companion@example.test")
	owned := createStageApplication(t, ctx, base, other, "personal")
	shared := createStageApplication(t, ctx, base, owner, "shared")
	createStageApplication(t, ctx, base, owner, "hidden")
	membershipCall(t, ctx, base, shared, owner, http.MethodPut, "/members",
		memberBody(" CoMpAnIoN@EXAMPLE.TEST ", CallerRole)).want(t, 204)

	claims := issuer.claims(" COMPANION@EXAMPLE.TEST ")
	claims["aud"] = fixtureCloudOrigin + mcpPath
	session := cloudMCPSession(t, base, signREST(t, issuer.key, claims))
	want := []applicationDiscovery{
		{owned, owned, OwnerRole, fixtureCloudOrigin + createApplicationPath + "/" + owned + applicationDocumentationSuffix},
		{shared, shared, CallerRole, fixtureCloudOrigin + createApplicationPath + "/" + shared + applicationDocumentationSuffix},
	}
	rest := membershipCall(t, ctx, base, "", other, http.MethodGet, "", "")
	var observed applicationDiscoveryResult
	if rest.status != 200 || json.Unmarshal(rest.body, &observed) != nil || !slices.Equal(observed.Applications, want) {
		t.Fatalf("REST discovery = %+v, want %+v", observed.Applications, want)
	}
	if got := discoverMCP(t, session); !slices.Equal(got, want) {
		t.Fatalf("MCP discovery = %+v, want %+v", got, want)
	}
	membershipCall(t, ctx, base, shared, owner, http.MethodDelete, "/members?email="+url.QueryEscape("companion@example.test"), "").want(t, 204)
	if got := discoverMCP(t, session); !slices.Equal(got, want[:1]) {
		t.Fatalf("MCP discovery did not reflect membership removal: %+v", got)
	}
}

func TestConfiguredCloudIssuerOAuth(t *testing.T) {
	sessionsPath := os.Getenv("LOOMSPAN_TEST_SUPABASE_SESSIONS")
	if sessionsPath == "" {
		t.Skip("set LOOMSPAN_TEST_SUPABASE_SESSIONS to explicit disposable issuer sessions")
	}
	issuer := os.Getenv("LOOMSPAN_TEST_SUPABASE_ISSUER")
	origin := os.Getenv("LOOMSPAN_TEST_SUPABASE_ORIGIN")
	site := os.Getenv("LOOMSPAN_TEST_SUPABASE_SITE_ORIGIN")
	publicKey := os.Getenv("LOOMSPAN_TEST_SUPABASE_PUBLISHABLE_KEY")
	if issuer == "" || origin == "" || site == "" || !strings.HasPrefix(publicKey, "sb_publishable_") {
		t.Fatal("set the explicit test issuer, publishable key, canonical Cloud origin and issuer Site URL")
	}
	data, err := os.ReadFile(sessionsPath)
	if err != nil {
		t.Fatal("could not read disposable issuer sessions")
	}
	var sessions struct {
		BrowserAccessToken          string `json:"browserAccessToken"`
		BrowserRefreshedAccessToken string `json:"browserRefreshedAccessToken"`
	}
	if err := json.Unmarshal(data, &sessions); err != nil {
		t.Fatal("invalid disposable issuer sessions")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	t.Cleanup(transport.CloseIdleConnections)
	if caPath := os.Getenv("LOOMSPAN_TEST_SUPABASE_CA"); caPath != "" {
		certificate, err := os.ReadFile(caPath)
		roots := x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM(certificate) {
			t.Fatal("cannot load disposable issuer CA")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	backend := New()
	state := &RuntimeState{
		Verifier:     cloudauth.New(issuer, transport),
		Applications: &ApplicationOperations{store: &applicationSpy{}, publicOrigin: origin},
		logger:       slog.New(slog.DiscardHandler),
	}
	state.setPublicOrigin(origin)
	backend.runtime.Store(state)
	server := httptest.NewServer(backend.servingHandler())
	t.Cleanup(server.Close)
	for _, token := range []string{sessions.BrowserAccessToken, sessions.BrowserRefreshedAccessToken} {
		if token == "" {
			t.Fatal("missing ordinary issuer token")
		}
		bearer := "Bearer " + token
		recorder := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(recorder, createRequest(http.MethodGet, createApplicationPath, bearer, ""))
		if recorder.Code != 200 || cloudPostMCP(backend, bearer).Code != 401 {
			t.Fatalf("ordinary issuer token had unexpected browser/REST or MCP admission: REST %d", recorder.Code)
		}
	}
	fixture := issuerOAuthFixture{t, issuerFixtureClient(transport), issuer, site, origin, publicKey}
	for range 2 {
		for _, token := range fixture.connect(sessions.BrowserAccessToken) {
			bearer := "Bearer " + token
			discoverMCP(t, cloudMCPSession(t, server.URL, bearer))
			recorder := httptest.NewRecorder()
			backend.servingHandler().ServeHTTP(recorder, createRequest(http.MethodGet, createApplicationPath, bearer, ""))
			if recorder.Code != 401 {
				t.Fatalf("companion token reached REST discovery: %d", recorder.Code)
			}
		}
	}
}
