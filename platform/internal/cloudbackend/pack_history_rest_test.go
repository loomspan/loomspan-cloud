package cloudbackend

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestRetainedPackRoutes(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	foreign := issuer.bearer(t, "other@example.test")
	expired := signREST(t, issuer.key, testissuer.Claims(issuer.url, testissuer.OwnerEmail, time.Now().Add(-2*time.Hour), time.Minute))
	get := func(namespace, endpoint, bearer, query string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := createRequest(http.MethodGet, createApplicationPath+"/"+namespace+endpoint, bearer, "")
		req.URL.RawQuery = query
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, req)
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), want)
		if response.Header().Get("X-Content-SHA256") != "" {
			t.Fatal("error response included a ZIP digest")
		}
		return response
	}
	get(stageNamespace, "/packs", owner, "", http.StatusServiceUnavailable)
	get(stageNamespace, "/packs/download", owner, "stagedRevisionId=A", http.StatusServiceUnavailable)
	routeRuntime(backend, issuer, app)
	for _, route := range []struct{ endpoint, query string }{
		{"/packs", ""}, {"/packs/download", "stagedRevisionId=A"},
	} {
		unauthorized := get(stageNamespace, route.endpoint, "", route.query, http.StatusUnauthorized)
		if !strings.HasPrefix(unauthorized.Header().Get("WWW-Authenticate"), "Bearer") {
			t.Fatal("missing Bearer challenge")
		}
		get(stageNamespace, route.endpoint, tamperSignature(t, owner), route.query, http.StatusUnauthorized)
		get(stageNamespace, route.endpoint, expired, route.query, http.StatusUnauthorized)
		inaccessible := get(stageNamespace, route.endpoint, foreign, "%", http.StatusNotFound)
		absent := get("u1-absent", route.endpoint, owner, "%", http.StatusNotFound)
		if inaccessible.Body.String() != absent.Body.String() {
			t.Fatal("inaccessible and absent application responses differ")
		}
		app.lookupErr = errors.New("application lookup unavailable")
		get(stageNamespace, route.endpoint, owner, "%", http.StatusServiceUnavailable)
		app.lookupErr = nil
	}
	for _, query := range []string{
		"", "stagedRevisionId=", "publicationVersion=", "stagedRevisionId=A&publicationVersion=B",
		"stagedRevisionId=A&stagedRevisionId=A", "publicationVersion=A&publicationVersion=",
		"stagedRevisionId=A&extra=B", "unknown=A", "stagedRevisionId=%",
	} {
		get(stageNamespace, "/packs/download", owner, query, http.StatusBadRequest)
	}
	for _, query := range []string{
		"includeValidation=", "includeValidation=True", "includeValidation=1", "includeValidation=%",
		"includeValidation=true&includeValidation=false", "includeValidation=true&extra=B", "unknown=true",
	} {
		get(stageNamespace, "/packs", owner, query, http.StatusBadRequest)
	}
}

func TestRetainedPackStorageDiagnostic(t *testing.T) {
	const mountName = "private-pack-mount-fixture"
	root := filepath.Join(t.TempDir(), mountName)
	ops := retainedPackOperations{packs: packStore{root: root}}
	_, err := ops.readPack(stageNamespace, sha256.Sum256(nil))
	if err == nil {
		t.Fatal("unavailable fixture mount unexpectedly opened")
	}
	var log bytes.Buffer
	state := &RuntimeState{logger: slog.New(slog.NewTextHandler(&log, nil))}
	request := httptest.NewRequest(http.MethodGet, createApplicationPath+"/u1-sales/packs", nil)
	response := httptest.NewRecorder()
	writePackReadError(response, request, state, err)
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusServiceUnavailable)
	if !strings.Contains(log.String(), "check retained pack storage availability and access") ||
		strings.Contains(log.String(), "PostgreSQL") || strings.Contains(log.String(), mountName) {
		t.Fatalf("unexpected retained pack storage diagnostic: %s", log.String())
	}
}
