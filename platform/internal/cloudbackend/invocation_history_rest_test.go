package cloudbackend

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestInvocationHistoryRoutes(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	const caller, manager = "history-caller@example.test", "history-manager@example.test"
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	get := func(namespace, bearer, suffix string) *httptest.ResponseRecorder {
		t.Helper()
		request := createRequest(http.MethodGet, createApplicationPath+"/"+namespace+"/invocation-history"+suffix, bearer, "")
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, request)
		return response
	}
	startup := get(stageNamespace, owner, "")
	assertMessage(t, startup.Code, startup.Header().Get("Content-Type"), startup.Body.Bytes(), 503)
	app := &applicationSpy{app: Application{Namespace: stageNamespace}, roles: map[string]ApplicationRole{caller: CallerRole, manager: ManagerRole}}
	state := routeRuntime(backend, issuer, app)
	state.invocationLog = &invocationLog{root: t.TempDir(), logger: slog.New(slog.DiscardHandler)}
	managerBearer := issuer.bearer(t, manager)
	response := get(stageNamespace, managerBearer, "")
	if response.Code != http.StatusOK || response.Body.String() != "{\"entries\":[],\"nextCursor\":null}\n" ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("empty invocation history = %d %s", response.Code, response.Body.String())
	}
	for _, requirement := range []struct {
		namespace, bearer, suffix string
		status                    int
	}{
		{stageNamespace, "", "?cursor=!", 401},
		{stageNamespace, tamperSignature(t, owner), "?cursor=!", 401},
		{stageNamespace, issuer.bearer(t, caller), "?cursor=!", 403},
		{"u44-missing", managerBearer, "?cursor=!", 404},
		{stageNamespace, managerBearer, "?cursor=", 400},
		{stageNamespace, managerBearer, "?cursor=!", 400},
		{stageNamespace, managerBearer, "?cursor=one&cursor=two", 400},
	} {
		response := get(requirement.namespace, requirement.bearer, requirement.suffix)
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), requirement.status)
	}
	state.invocationLog.root = filepath.Join(t.TempDir(), "missing")
	response = get(stageNamespace, managerBearer, "")
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 503)
	app.lookupErr = errors.New("fixture lookup unavailable")
	response = get(stageNamespace, managerBearer, "?cursor=!")
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 503)
}
