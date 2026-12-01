package cloudbackend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestStageRouteRequiresBearer(t *testing.T) {
	backend := New()
	routeRuntime(backend, newRESTIssuer(t), &applicationSpy{})
	response := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(response,
		httptest.NewRequest(http.MethodPost, createApplicationPath+"/u1-sales/staging", nil))
	assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusUnauthorized)
}

func TestValidateRoute(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	valid := `{"stagedRevisionId":"A"}`
	post := func(bearer, body, media string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := createRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/validate", bearer, body)
		req.Header.Set("Content-Type", media)
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, req)
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), want)
		return response
	}
	post(owner, valid, "application/json", 503)
	// Leaving staging unset shows responses end before entering the operation.
	routeRuntime(backend, issuer, app)
	post("", valid, "application/json", 401)
	post(tamperSignature(t, owner), valid, "application/json", 401)
	post(issuer.bearer(t, "other@example.test"), valid, "application/json", 404)
	app.lookupErr = errors.New("fixture application lookup unavailable")
	post(owner, valid, "application/json", 503)
	app.lookupErr = nil
	app.app.State = ApplicationDeleting
	if conflict := post(owner, `{}`, "text/plain", 409); !strings.Contains(conflict.Body.String(), `"reason":"Deleting"`) {
		t.Fatalf("deleting validation response = %s", conflict.Body)
	}
	app.app.State = ApplicationActive
	post(owner, valid, "text/plain", 400)
	for _, invalid := range []string{`{}`, `null`, `[]`, `{"stagedRevisionId":1}`,
		`{"stagedRevisionId":null}`, `{"stagedRevisionId":" "}`, `{"stagedRevisionId":`, valid + `{}`,
		valid + strings.Repeat(" ", publicationBodyLimit)} {
		post(owner, invalid, "application/json", 400)
	}
}

type countingStageBody struct{ reads int }

func (body *countingStageBody) Read([]byte) (int, error) {
	body.reads++
	return 0, io.EOF
}

func TestStageAdmission(t *testing.T) {
	issuer := newRESTIssuer(t)
	backend := New()
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	state := routeRuntime(backend, issuer, app)
	store := makeMemoryStagingStore()
	state.staging = newStagingOperations(t.Context(), store, cloudconfig.DefaultMissionTimeoutPolicy(), emptyFixtureVariableNames, func() (EngineTarget, bool, bool) {
		return EngineTarget{}, false, false
	}, state.logger)
	t.Cleanup(state.staging.waitForShutdown)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	other := issuer.bearer(t, "other@example.test")
	denied := func(namespace, bearer string, want int) string {
		t.Helper()
		body := &countingStageBody{}
		req := stageRequest(t.Context(), stageURL("", namespace), bearer, body)
		rec := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(rec, req)
		assertMessage(t, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Bytes(), want)
		if body.reads != 0 || store.accepted != 0 {
			t.Fatal("authorization or lifecycle gate consumed body or staged data")
		}
		return rec.Body.String()
	}
	denied(stageNamespace, "", 401)
	denied(stageNamespace, tamperSignature(t, owner), 401)
	if a, b := denied(stageNamespace, other, 404), denied("u1-missing", owner, 404); a != b {
		t.Fatal("missing and other-owned application responses differ")
	}
	app.lookupErr = errors.New("database fixture unavailable")
	denied(stageNamespace, owner, 503)
	app.lookupErr = nil
	app.app.State = ApplicationDeleting
	if conflict := denied(stageNamespace, owner, 409); !strings.Contains(conflict, `"reason":"Deleting"`) {
		t.Fatal("deleting response lacks exact reason")
	}
	app.app.State = ApplicationActive
	issuer.handler.Store(nil)
	denied(stageNamespace, signREST(t, restKey(t), issuer.claims(testissuer.OwnerEmail)), 503)
	issuer.publish(t, issuer.key)
	state.Applications = &ApplicationOperations{store: immutableStageApplication{app: app.app}}

	listener := httptest.NewServer(backend.servingHandler())
	t.Cleanup(listener.Close)
	target := stageURL(listener.URL, stageNamespace)
	valid := stageArchive(t, stageNamespace, "loomspan: {}\n")
	upload := func(request *http.Request, want int) stageHTTPResult {
		t.Helper()
		response := sendStage(listener.Client(), request)
		if response.err != nil {
			t.Fatal(response.err)
		}
		if want != 200 {
			assertMessage(t, response.status, response.header.Get("Content-Type"), response.body, want)
		}
		return response
	}
	request := func(data io.Reader) *http.Request { return stageRequest(t.Context(), target, owner, data) }
	invalidMedia := request(bytes.NewReader(valid))
	invalidMedia.Header.Set("Content-Type", "application/json")
	upload(invalidMedia, 400)
	upload(request(strings.NewReader("not a ZIP")), 400)
	blank := stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"loomspan/skills/file.yaml", "name: echo\nexecutor: echo\nconfig: {value: {$var: ' '}}\n"})
	failure := upload(request(bytes.NewReader(blank)), 400)
	for _, part := range []string{`"reason":"blank-name"`, `"source":"loomspan/skills/file.yaml"`, `"path":"config.value"`} {
		if !strings.Contains(string(failure.body), part) {
			t.Fatalf("blank response %s lacks %s", failure.body, part)
		}
	}
	if store.accepted != 0 {
		t.Fatal("preflight denials reached the pack store")
	}

	exact := stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"asset", ""})
	padding := publicationpack.MaxZIPBytes - len(exact)
	exact = stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"asset", strings.Repeat("x", padding)})
	oversized := append(bytes.Clone(exact), 'x')
	known := upload(request(bytes.NewReader(exact)), 200).revision(t, "unavailable")
	streamed := upload(request(struct{ io.Reader }{bytes.NewReader(exact)}), 200).revision(t, "unavailable")
	upload(request(bytes.NewReader(oversized)), 413)
	upload(request(struct{ io.Reader }{bytes.NewReader(oversized)}), 413)
	store.mu.Lock()
	originalRetained := store.accepted == 2 && bytes.Equal(store.captured, exact)
	store.mu.Unlock()
	if known.RevisionID != streamed.RevisionID || !originalRetained {
		t.Fatal("known-length and streamed ZIPs did not observe the inclusive gate and exact data")
	}
	name := strings.Repeat("s", 64-len(stageNamespace)-2)
	namePack := func(name string) []byte {
		return stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"loomspan/skills/name.yaml", "name: " + name + "\n"})
	}
	at64 := upload(request(bytes.NewReader(namePack(name))), 200).revision(t, "unavailable")
	at65 := upload(request(bytes.NewReader(namePack(name+"s"))), 400)
	if !strings.Contains(string(at65.body), "loomspan/skills/name.yaml") || !strings.Contains(string(at65.body), "64 characters") {
		t.Fatalf("offline qualified skill diagnostic = %s", at65.body)
	}
	if after := upload(request(bytes.NewReader(namePack(name))), 200).revision(t, "unavailable"); after.RevisionID != at64.RevisionID {
		t.Fatal("rejecting a length-65 skill replaced the current revision")
	}
}

func emptyFixtureVariableNames(context.Context, string) ([]string, error) {
	return nil, nil
}
