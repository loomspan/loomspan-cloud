package cloudbackend

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationOperationsLogRoutes(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	get := func(namespace, bearer string, query ...string) *httptest.ResponseRecorder {
		request := createRequest(http.MethodGet, createApplicationPath+"/"+namespace+"/operations-log"+strings.Join(query, ""), bearer, "")
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, request)
		return response
	}
	checkError := func(response *httptest.ResponseRecorder, want int) {
		t.Helper()
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), want)
	}
	checkError(get(stageNamespace, owner), http.StatusServiceUnavailable)
	app := &applicationSpy{app: Application{Namespace: stageNamespace, historyID: "creation", State: ApplicationDeleting}}
	state := routeRuntime(backend, issuer, app)
	at := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	state.history = historyFixture(t, newHistoryFixturePath(t, t.TempDir()), func() time.Time { return at })
	response := get(stageNamespace, owner)
	if response.Code != http.StatusOK || response.Body.String() != "{\"entries\":[],\"nextCursor\":null}\n" ||
		response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("empty operations log = %d %s", response.Code, response.Body.String())
	}
	if err := state.history.recordOperation(t.Context(), app.app.historyID, operationLogEntry{
		Actor: testissuer.OwnerEmail, At: at, Action: "push", StagedRevisionID: "first",
	}); err != nil {
		t.Fatal(err)
	}
	response = get(stageNamespace, owner, "?action=push&actor=OWNER%40EXAMPLE.TEST")
	expected := `{"entries":[{"actor":"` + testissuer.OwnerEmail + `","at":"2026-11-29T10:00:00Z","action":"push","stagedRevisionId":"first"}],"nextCursor":null}` + "\n"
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
	checkError(get(stageNamespace, owner, "?from=invalid"), http.StatusBadRequest)
	state.history = nil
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
