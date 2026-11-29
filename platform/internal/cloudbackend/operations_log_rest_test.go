package cloudbackend

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationOperationsLogRoutes(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	get := func(namespace, bearer string) *httptest.ResponseRecorder {
		request := createRequest(http.MethodGet, createApplicationPath+"/"+namespace+"/operations-log", bearer, "")
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, request)
		return response
	}
	checkError := func(response *httptest.ResponseRecorder, want int) {
		t.Helper()
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), want)
	}
	checkError(get(stageNamespace, owner), http.StatusServiceUnavailable)
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationDeleting}}
	state := routeRuntime(backend, issuer, app)
	root := t.TempDir()
	state.operationsLog = &operationsLog{root: root, logger: slog.New(slog.DiscardHandler)}
	response := get(stageNamespace, owner)
	if response.Code != http.StatusOK || response.Body.String() != "{\"entries\":[]}\n" ||
		response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("empty operations log = %d %s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, operationLogFilename(stageNamespace))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reading empty history created a file: %v", err)
	}
	at := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	if err := state.operationsLog.appendEntry(stageNamespace, operationLogEntry{
		Actor: testissuer.OwnerEmail, At: at, Action: "push", StagedRevisionID: "first",
	}); err != nil {
		t.Fatal(err)
	}
	response = get(stageNamespace, owner)
	expected := `{"entries":[{"actor":"` + testissuer.OwnerEmail + `","at":"2026-11-29T10:00:00Z","action":"push","stagedRevisionId":"first"}]}` + "\n"
	if response.Code != http.StatusOK || response.Body.String() != expected {
		t.Fatalf("recorded operations log = %d %s", response.Code, response.Body.String())
	}
	for _, bearer := range []string{"", tamperSignature(t, owner)} {
		response := get(stageNamespace, bearer)
		checkError(response, http.StatusUnauthorized)
		if !strings.HasPrefix(response.Header().Get("WWW-Authenticate"), "Bearer") {
			t.Fatal("missing Bearer challenge")
		}
	}
	state.operationsLog = &operationsLog{root: filepath.Join(root, "missing-mount"), logger: state.logger}
	foreign := get(stageNamespace, issuer.bearer(t, "other@example.test"))
	absent := get("u1-absent", owner)
	checkError(foreign, http.StatusNotFound)
	checkError(absent, http.StatusNotFound)
	if foreign.Body.String() != absent.Body.String() {
		t.Fatal("foreign and absent application responses differ")
	}
	app.lookupErr = errors.New("lookup unavailable")
	checkError(get(stageNamespace, owner), http.StatusServiceUnavailable)
	app.lookupErr = nil
	response = get(stageNamespace, owner)
	checkError(response, http.StatusServiceUnavailable)
	if strings.Contains(response.Body.String(), "missing-mount") {
		t.Fatal("storage path disclosed")
	}
}
