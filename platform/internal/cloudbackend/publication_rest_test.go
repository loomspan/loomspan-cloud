package cloudbackend

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPublicationRESTDuringShutdown(t *testing.T) {
	for _, operation := range []string{publicationOperationPublish, publicationOperationRestart} {
		t.Run(operation, func(t *testing.T) {
			process, stop := context.WithCancel(t.Context())
			defer stop()
			issuer, backend := newRESTIssuer(t), New()
			app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
			state := routeRuntime(backend, issuer, app)
			store := &memoryPublicationJournal{receipts: make(map[string]publicationReceipt)}
			ops := newPublicationOperations(process, store, nil, nil, nil, state.logger)
			state.publications = ops
			dispatch := make(chan publicationIntent, 1)
			ops.exchange = func(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
				dispatch <- intent
				<-process.Done()
				return publicationOutcome{}, applicationclient.PublishResult{}
			}
			body := ""
			if operation == publicationOperationPublish {
				body = `{"selectedRevisionId":"already-accepted"}`
			}
			request := createRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/"+operation,
				issuer.bearer(t, testissuer.OwnerEmail), body).WithContext(process)
			response := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				backend.servingHandler().ServeHTTP(response, request)
			}()
			var accepted publicationIntent
			select {
			case accepted = <-dispatch:
			case <-done:
				t.Fatalf("request returned before the accepted exchange: %s", response.Body)
			case <-t.Context().Done():
				t.Fatal("accepted exchange did not begin")
			}
			stop()
			<-done
			ops.waitForShutdown()
			receipt, err := store.readReceipt(t.Context(), stageNamespace, accepted.receipt.RequestID)
			if err != nil || response.Code != http.StatusServiceUnavailable ||
				receipt.RequestID != accepted.receipt.RequestID || receipt.Operation != operation ||
				receipt.TargetVersion != accepted.receipt.TargetVersion || receipt.Status != publicationPending {
				t.Fatalf("shutdown response after acceptance = %d %s, stored %+v (%v)", response.Code, response.Body, receipt, err)
			}
		})
	}
}

type shutdownPublicationBody struct {
	io.ReadCloser
	stop context.CancelFunc
}

func (body shutdownPublicationBody) Read(data []byte) (int, error) {
	count, err := body.ReadCloser.Read(data)
	if err == io.EOF {
		body.stop()
	}
	return count, err
}

func TestPublicationRESTShutdownBeforeAdmission(t *testing.T) {
	for _, operation := range []string{publicationOperationPublish, publicationOperationRestart} {
		t.Run(operation, func(t *testing.T) {
			process, stop := context.WithCancel(t.Context())
			defer stop()
			issuer, backend := newRESTIssuer(t), New()
			app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
			state := routeRuntime(backend, issuer, app)
			store := &publishRouteStore{}
			state.publications = newPublicationOperations(process, store, nil, nil, nil, state.logger)
			body := ""
			if operation == publicationOperationPublish {
				body = `{"selectedRevisionId":"selected"}`
			}
			request := createRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/"+operation,
				issuer.bearer(t, testissuer.OwnerEmail), body).WithContext(process)
			request.Body = shutdownPublicationBody{ReadCloser: request.Body, stop: stop}
			response := httptest.NewRecorder()
			backend.servingHandler().ServeHTTP(response, request)

			assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusServiceUnavailable)
			if store.calls != 0 || strings.Contains(response.Body.String(), "requestId") {
				t.Fatalf("shutdown unexpectedly accepted an operation: %d admissions, body %s", store.calls, response.Body)
			}
		})
	}
}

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
	restartErr   error
	busy         error
}

func (store *publishRouteStore) activeRequest(context.Context, string) error { return store.busy }

func TestPublicationRESTBusyBeforeReadingInput(t *testing.T) {
	issuer, backend := newRESTIssuer(t), New()
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	state := routeRuntime(backend, issuer, app)
	store := &publishRouteStore{busy: publicationSelection{
		Code: "publication_in_progress", RequestID: "active-attempt", Message: "A publication attempt is already in progress.",
	}}
	state.publications = newPublicationOperations(t.Context(), store, nil, nil, nil, state.logger)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	for _, operation := range []string{publicationOperationPublish, publicationOperationRestart} {
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, createRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/"+operation, owner, "invalid"))
		var busy publicationSelection
		if err := json.Unmarshal(response.Body.Bytes(), &busy); err != nil || response.Code != http.StatusConflict ||
			busy.Code != "publication_in_progress" || busy.RequestID != "active-attempt" || store.calls != 0 {
			t.Fatalf("busy %s returned HTTP %d: %s (%v)", operation, response.Code, response.Body, err)
		}
	}

	// HTTP/1.1 can drain an unread body after the handler returns. Hold the
	// body at the client until the server actually sends the busy response.
	server := httptest.NewServer(backend.servingHandler())
	defer server.Close()
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	const body = `{"selectedRevisionId":"selected"}`
	if _, err := fmt.Fprintf(conn, "POST %s/%s/publish HTTP/1.1\r\nHost: %s\r\nAuthorization: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n",
		createApplicationPath, stageNamespace, server.Listener.Addr(), owner, len(body)); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("busy response waited for the request body: %v", err)
	}
	defer response.Body.Close()
	var busy publicationSelection
	if err := json.NewDecoder(response.Body).Decode(&busy); err != nil || response.StatusCode != http.StatusConflict ||
		busy.Code != "publication_in_progress" || busy.RequestID != "active-attempt" {
		t.Fatalf("busy response before the request body = %d %+v (%v)", response.StatusCode, busy, err)
	}
}

func TestRestartREST(t *testing.T) {
	issuer, backend := newRESTIssuer(t), New()
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	state := routeRuntime(backend, issuer, app)
	store := &publishRouteStore{}
	state.publications = newPublicationOperations(t.Context(), store, nil, nil, nil, state.logger)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	path := createApplicationPath + "/" + stageNamespace + "/restart"
	post := func(target *Backend, bearer, body string, chunked bool) *httptest.ResponseRecorder {
		request := createRequest(http.MethodPost, path, bearer, body)
		if chunked {
			request.ContentLength = -1
			request.TransferEncoding = []string{"chunked"}
		}
		response := httptest.NewRecorder()
		target.servingHandler().ServeHTTP(response, request)
		return response
	}
	response := post(backend, owner, "", false)
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusConflict)
	if !strings.Contains(response.Body.String(), `"code":"not_yet_published"`) || strings.Contains(response.Body.String(), "requestId") || store.calls != 1 {
		t.Fatalf("unpublished Restart: response %s, admissions %d", response.Body.String(), store.calls)
	}
	for _, test := range []struct {
		bearer, body string
		chunked      bool
		status       int
	}{
		{"", "", false, 401},
		{tamperSignature(t, owner), "", false, 401},
		{issuer.bearer(t, "other@example.test"), "", false, 404},
		{owner, `{}`, false, 400},
		{owner, " ", true, 400},
	} {
		response = post(backend, test.bearer, test.body, test.chunked)
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), test.status)
	}
	starting := New()
	response = post(starting, owner, "", false)
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 503)
	for _, peer := range []struct{ method, path string }{{http.MethodPost, "/publish"}, {http.MethodGet, "/packs"}} {
		other := httptest.NewRecorder()
		request := createRequest(peer.method, createApplicationPath+"/"+stageNamespace+peer.path, owner, "")
		starting.servingHandler().ServeHTTP(other, request)
		if response.Body.String() != other.Body.String() || response.Header().Get("Retry-After") != other.Header().Get("Retry-After") {
			t.Fatalf("startup response for Restart differed from %s: %s vs %s", peer.path, response.Body.String(), other.Body.String())
		}
	}
	app.app.State = ApplicationDeleting
	response = post(backend, owner, `{}`, false)
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 409)
	if !strings.Contains(response.Body.String(), `"reason":"Deleting"`) || store.calls != 1 {
		t.Fatalf("rejected Restart reached admission: response %s, admissions %d", response.Body.String(), store.calls)
	}
	app.app.State = ApplicationActive
	app.lookupErr = errors.New("fixture application lookup unavailable")
	response = post(backend, owner, "", false)
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 503)
	if store.calls != 1 {
		t.Fatal("Restart reached admission without a verified application")
	}
	app.lookupErr = nil
	store.restartErr = errPublicationUnavailable
	response = post(backend, owner, "", false)
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), 503)
	if !strings.Contains(response.Body.String(), "Could not accept the Restart request") || store.calls != 2 {
		t.Fatalf("unexpected Restart admission error: %s", response.Body.String())
	}
}

func (store *publishRouteStore) acceptRestart(context.Context, context.Context, string, string) (publicationIntent, error) {
	store.calls++
	if store.restartErr != nil {
		return publicationIntent{}, store.restartErr
	}
	return publicationIntent{}, publicationSelection{Code: "not_yet_published", Message: "Publish a pack first."}
}

func (store *publishRouteStore) accept(context.Context, context.Context, string, string, publishSelection) (publicationIntent, error) {
	store.calls++
	return publicationIntent{}, publicationSelection{Code: "no_staged_revision", Message: "Stage a pack first."}
}

func (store *publishRouteStore) readReceipt(context.Context, string, string) (publicationReceipt, error) {
	store.reads++
	return publicationReceipt{}, sql.ErrNoRows
}
