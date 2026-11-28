package cloudbackend

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/testissuer"
)

func TestInvokeRouteRequiresBearer(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	store := &applicationSpy{}
	post := func() *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, createRequest(http.MethodPost,
			createApplicationPath+"/u1-sales/invoke", "", `{"skill":"echo","input":{}}`))
		return response
	}
	routeRuntime(backend, issuer, store)
	response := post()
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusUnauthorized)
	if store.lookups != 0 || issuer.fetches.Load() != 0 {
		t.Fatal("missing bearer reached the issuer or application store")
	}
	backend.runtime.Store(nil)
	response = post()
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusServiceUnavailable)
}

func TestInvokeREST(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	store := &applicationSpy{app: Application{Namespace: "u1-sales", State: ApplicationActive, RequestsEnabled: true}}
	state := routeRuntime(backend, issuer, store)
	closedDB, err := sql.Open("pgx", "")
	if err != nil {
		t.Fatal(err)
	}
	closedDB.Close()
	state.DB = closedDB
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	nonowner := issuer.bearer(t, testissuer.NonownerEmail)
	base := createApplicationPath + "/u1-sales/invoke"
	call := func(path, bearer, input, media string, reader io.ReadCloser) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		request := createRequest(http.MethodPost, path, bearer, input)
		request.Header.Set("Content-Type", media)
		if reader != nil {
			request.Body = reader
		}
		backend.servingHandler().ServeHTTP(response, request)
		return response
	}
	const jsonMedia = "application/json"
	const valid = `{"skill":"echo","input":{}}`
	unread := &invokeUnreadBody{t}
	authFailure := call(base, tamperSignature(t, owner), valid, jsonMedia, unread)
	assertMessage(t, authFailure.Code, authFailure.Header().Get("Content-Type"), authFailure.Body.Bytes(), 401)
	unavailable := signREST(t, restKey(t), issuer.claims(testissuer.OwnerEmail))
	issuer.handler.Store(nil)
	failedIssuer := call(base, unavailable, valid, jsonMedia, unread)
	assertMessage(t, failedIssuer.Code, failedIssuer.Header().Get("Content-Type"), failedIssuer.Body.Bytes(), 503)
	issuer.publish(t, issuer.key)
	denied := call(base, nonowner, valid, jsonMedia, unread)
	assertMessage(t, denied.Code, denied.Header().Get("Content-Type"), denied.Body.Bytes(), 404)
	missing := call(createApplicationPath+"/u9-missing/invoke", owner, valid, jsonMedia, unread)
	if missing.Code != denied.Code || missing.Body.String() != denied.Body.String() {
		t.Fatal("missing and inaccessible responses differ")
	}
	store.lookupErr = errors.New("fixture lookup unavailable")
	lookup := call(base, owner, valid, jsonMedia, unread)
	assertMessage(t, lookup.Code, lookup.Header().Get("Content-Type"), lookup.Body.Bytes(), 503)
	store.lookupErr = nil
	store.app.State = ApplicationDeleting
	deleting := call(base, owner, valid, jsonMedia, unread)
	if deleting.Code != 409 || !strings.Contains(deleting.Body.String(), `"reason":"Deleting"`) {
		t.Fatalf("deleting = %d %s", deleting.Code, deleting.Body)
	}
	store.app.State, store.app.RequestsEnabled = ApplicationActive, false
	disabled := call(base, owner, valid, jsonMedia, unread)
	if disabled.Code != 503 || disabled.Header().Get("Retry-After") != "" ||
		disabled.Body.String() != "{\"outcome\":\"rejected_before_execution\",\"reason\":\"requests_disabled\",\"message\":\"Requests are disabled for this application.\"}\n" {
		t.Fatalf("disabled = %d %s", disabled.Code, disabled.Body)
	}
	store.app.RequestsEnabled = true
	unsupported := call(base, owner, valid, "text/plain", unread)
	assertMessage(t, unsupported.Code, unsupported.Header().Get("Content-Type"), unsupported.Body.Bytes(), 400)
	for _, body := range []string{
		`{}`, `[]`, `null`, `{"skill":42,"input":{}}`, `{"skill":"   ","input":{}}`, `{"skill":"echo"}`,
		`{"skill":"echo","input":null}`, `{"skill":"echo","input":[]}`, `{"skill":"echo","input":"value"}`,
		valid + ` {}`,
	} {
		bad := call(base, owner, body, jsonMedia, nil)
		assertMessage(t, bad.Code, bad.Header().Get("Content-Type"), bad.Body.Bytes(), 400)
	}
	database := call(base, owner, valid, jsonMedia, nil)
	assertMessage(t, database.Code, database.Header().Get("Content-Type"), database.Body.Bytes(), 503)
	if strings.Contains(database.Body.String(), "not_yet_published") {
		t.Fatalf("publication lookup failure resembled an unpublished application: %s", database.Body)
	}
}

type invokeUnreadBody struct{ t *testing.T }

func (body *invokeUnreadBody) Read([]byte) (int, error) {
	body.t.Fatal("request consumed a body before admission")
	return 0, io.EOF
}

func (*invokeUnreadBody) Close() error { return nil }

func invokeSizedBody(size int) string {
	const prefix = `{"skill":"echo","input":{"text":"`
	const suffix = `"}}`
	return prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
}

func TestInvokeBodyLimit(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	store := &applicationSpy{app: Application{Namespace: "u1-sales", State: ApplicationActive, RequestsEnabled: true}}
	state := routeRuntime(backend, issuer, store)
	closedDB, err := sql.Open("pgx", "")
	if err != nil {
		t.Fatal(err)
	}
	closedDB.Close()
	state.DB = closedDB
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	exact := invokeSizedBody(invokeBodyLimit)
	for _, tc := range []struct {
		name    string
		body    string
		chunked bool
		status  int
	}{
		{"exact length reaches publication lookup", exact, false, 503},
		{"exact chunked reaches publication lookup", exact, true, 503},
		{"oversize length", invokeSizedBody(invokeBodyLimit + 1), false, 413},
		{"oversize chunked", invokeSizedBody(invokeBodyLimit + 1), true, 413},
		{"oversize whitespace after valid object", exact + " ", true, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := createRequest(http.MethodPost, createApplicationPath+"/u1-sales/invoke", bearer, tc.body)
			if tc.chunked {
				request.ContentLength = -1
			}
			response := httptest.NewRecorder()
			backend.servingHandler().ServeHTTP(response, request)
			assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), tc.status)
			if tc.status == 413 && response.Body.String() != "{\"outcome\":\"rejected_before_execution\",\"reason\":\"body_too_large\",\"message\":\"The Invoke body exceeds 20,971,520 bytes. The skill did not start.\"}\n" {
				t.Fatalf("size rejection = %s", response.Body)
			}
		})
	}
}
