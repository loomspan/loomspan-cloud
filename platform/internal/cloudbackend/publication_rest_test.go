package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPublishREST(t *testing.T) {
	issuer := newRESTIssuer(t)
	backend := New()
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	state := routeRuntime(backend, issuer, app)
	store := &publishRouteStore{}
	state.publications = newPublicationOperations(t.Context(), store, nil, nil, nil, state.logger)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	post := func(bearer, body, media string) *httptest.ResponseRecorder {
		t.Helper()
		req := createRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/publish", bearer, body)
		req.Header.Set("Content-Type", media)
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, req)
		return response
	}
	valid := `{"selectedRevisionId":"selected"}`
	for _, tc := range []struct {
		name, bearer, body, media string
		status                    int
	}{
		{"missing bearer", "", valid, "application/json", 401},
		{"invalid bearer", tamperSignature(t, owner), valid, "application/json", 401},
		{"foreign owner", issuer.bearer(t, "other@example.test"), valid, "application/json", 404},
		{"wrong content type", owner, valid, "text/plain", 400},
		{"missing selection", owner, `{}`, "application/json", 400},
		{"wrong selection type", owner, `{"selectedRevisionId":1}`, "application/json", 400},
		{"empty confirmation", owner, `{"selectedRevisionId":"A","currentStagedRevisionId":" "}`, "application/json", 400},
		{"null confirmation", owner, `{"selectedRevisionId":"A","currentStagedRevisionId":null}`, "application/json", 400},
		{"wrong confirmation type", owner, `{"selectedRevisionId":"A","currentStagedRevisionId":1}`, "application/json", 400},
		{"trailing JSON", owner, valid + `{}`, "application/json", 400},
		{"incomplete JSON", owner, `{"selectedRevisionId":`, "application/json", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := post(tc.bearer, tc.body, tc.media)
			assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), tc.status)
		})
	}
	issuer.handler.Store(nil)
	res := post(signREST(t, restKey(t), issuer.claims(testissuer.OwnerEmail)), valid, "application/json")
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), 503)
	app.lookupErr = errors.New("fixture application lookup unavailable")
	res = post(owner, `{}`, "text/plain")
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), 503)
	app.lookupErr = nil
	app.app.State = ApplicationDeleting
	res = post(owner, valid, "application/json")
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), 409)
	if !strings.Contains(res.Body.String(), `"reason":"Deleting"`) || store.calls != 0 {
		t.Fatalf("deleting bypassed admission gate: %s, calls %d", res.Body, store.calls)
	}
	path := createApplicationPath + "/" + stageNamespace + "/requests/missing"
	get := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(get, createRequest(http.MethodGet, path, owner, ""))
	assertMessage(t, get.Code, get.Header().Get("Content-Type"), get.Body.Bytes(), 404)
	if !strings.Contains(get.Body.String(), "Publication request not found") || store.reads != 1 {
		t.Fatalf("deleting app receipt lookup = %s, calls %d", get.Body, store.reads)
	}
	for _, req := range []*http.Request{
		createRequest(http.MethodGet, path, owner, ""),
		createRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/publish", owner, valid),
	} {
		get := httptest.NewRecorder()
		New().servingHandler().ServeHTTP(get, req)
		assertMessage(t, get.Code, get.Header().Get("Content-Type"), get.Body.Bytes(), 503)
	}
	app.app.State = ApplicationActive
	t.Run("no_staged_revision", func(t *testing.T) {
		response := post(owner, valid, "application/json")
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusConflict)
		if !strings.Contains(response.Body.String(), `"code":"no_staged_revision"`) ||
			strings.Contains(response.Body.String(), "requestId") || strings.Contains(response.Body.String(), "targetVersion") || store.calls != 1 {
			t.Fatalf("response = %s", response.Body.String())
		}
	})
}

type publishRouteStore struct {
	publicationStore
	calls, reads int
}

func (store *publishRouteStore) accept(context.Context, string, string, publishSelection) (publicationIntent, error) {
	store.calls++
	return publicationIntent{}, publicationSelection{Code: "no_staged_revision", Message: "Stage a pack first."}
}

func (store *publishRouteStore) readReceipt(context.Context, string, string) (publicationReceipt, error) {
	store.reads++
	return publicationReceipt{}, sql.ErrNoRows
}
