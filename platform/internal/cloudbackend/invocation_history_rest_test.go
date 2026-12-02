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
	app := &applicationSpy{app: Application{Namespace: stageNamespace, historyID: "creation"}, roles: map[string]ApplicationRole{caller: CallerRole, manager: ManagerRole}}
	state := routeRuntime(backend, issuer, app)
	state.history = historyFixture(t, newHistoryFixturePath(t, t.TempDir()), nil)
	managerBearer := issuer.bearer(t, manager)
	for _, entry := range []invocationLogEntry{
		fixtureInvocationEntry(time.Now(), "selected"),
		fixtureInvocationEntry(time.Now(), "different"),
	} {
		if err := state.history.recordInvocation(t.Context(), app.app.historyID, entry); err != nil {
			t.Fatal(err)
		}
	}
	response := get(stageNamespace, managerBearer, "?skill=missing&interface=REST")
	if response.Code != http.StatusOK || response.Body.String() != "{\"entries\":[],\"nextCursor\":null}\n" ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("empty invocation history = %d %s", response.Code, response.Body.String())
	}
	response = get(stageNamespace, managerBearer, "?skill=selected&caller=history%40example.test&interface=REST")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"skill":"selected"`) || strings.Contains(response.Body.String(), `"skill":"different"`) {
		t.Fatalf("filtered invocation history = %d %s", response.Code, response.Body.String())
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
	state.history = nil
	response = get(stageNamespace, managerBearer, "")
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 503)
	app.lookupErr = errors.New("fixture lookup unavailable")
	response = get(stageNamespace, managerBearer, "?cursor=!")
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 503)
}
