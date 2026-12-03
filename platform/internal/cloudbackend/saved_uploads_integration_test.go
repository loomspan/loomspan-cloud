package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

const savedFixtureTraceID = "trace-single-attempt-success"

func savedUploadFixtureBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "traces", "single-attempt-success.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Replace(raw, []byte(`"consoleCompatibilityVersion":"1.0.0-beta.10-SNAPSHOT"`),
		[]byte(`"consoleCompatibilityVersion":`+strconv.Quote(release.ProductVersion())), 1)
}

func savedConfirmation(namespace, recordedNamespace, traceID string, overwrite bool) string {
	query := url.Values{"mode": {"save"}, "destination": {namespace}, "uploadId": {savedupload.IDForTrace(traceID)}, "recordedNamespace": {recordedNamespace}}
	if overwrite {
		query.Set("overwrite", "true")
	}
	return "?" + query.Encode()
}

func sendSavedCloud(ctx context.Context, base, method, namespace, suffix, bearer string, body io.Reader) publishHTTPResult {
	request, err := http.NewRequestWithContext(ctx, method, base+createApplicationPath+"/"+namespace+"/uploads"+suffix, body)
	if err != nil {
		return publishHTTPResult{err: err}
	}
	request.Header.Set("Authorization", bearer)
	request.Header.Set("Content-Type", "application/x-ndjson")
	return reviewedPublicationResponse(sendStage(http.DefaultClient, request))
}

func noSavedFixtureReload(ctx context.Context, _ time.Duration) bool {
	<-ctx.Done()
	return false
}

func TestPostgresSavedUploadRoutesIntegration(t *testing.T) {
	root := t.TempDir()
	fixture := startReviewedPackFixtureWithStartup(t, "saved_uploads", func() string { return "[]" }, nil,
		StartupDependencies{ManualUploadsRoot: root, Wait: noSavedFixtureReload}, slog.New(slog.DiscardHandler))
	raw := savedUploadFixtureBytes(t)
	const traceID = savedFixtureTraceID
	item := "/" + savedupload.IDForTrace(traceID)
	call := func(t *testing.T, method, namespace, suffix, bearer string, body []byte) publishHTTPResult {
		t.Helper()
		return sendSavedCloud(fixture.ctx, fixture.base, method, namespace, suffix, bearer, bytes.NewReader(body))
	}
	confirmation := savedConfirmation(fixture.namespace, "default", traceID, false)
	saveOverwrite := savedConfirmation(fixture.namespace, "default", traceID, true)
	t.Run("authorized_preview_then_save", func(t *testing.T) {
		call(t, http.MethodPost, fixture.namespace, "?mode=preview", fixture.owner, raw).
			want(t, http.StatusOK, traceID, fixture.namespace, "recordedNamespace")
		namespaces, domain := stateOf(t, fixture.backend).SavedUploads.Namespaces()
		if domain != nil || len(namespaces) != 0 {
			t.Fatalf("preview left saved namespaces %v, error %v", namespaces, domain)
		}
		call(t, http.MethodPost, fixture.namespace, confirmation, fixture.owner, raw).want(t, http.StatusOK)
		call(t, http.MethodGet, fixture.namespace, "", fixture.owner, nil).
			want(t, http.StatusOK, traceID, `"uploadId":"`+savedupload.IDForTrace(traceID)+`"`, `"sizeBytes":`+strconv.Itoa(len(raw)), "confirmedAt")
		call(t, http.MethodGet, fixture.namespace, "/"+traceID, fixture.owner, nil).want(t, http.StatusBadRequest)
		got := call(t, http.MethodGet, fixture.namespace, item+"/raw", fixture.owner, nil)
		got.want(t, http.StatusOK)
		if !bytes.Equal(got.body, raw) {
			t.Fatal("download differs from the uploaded file")
		}
	})
	t.Run("current_roles_destinations_and_selected_copy", func(t *testing.T) {
		alternate := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "alternate")
		callerApp := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "caller")
		setFixtureMember(t, fixture, fixtureMemberEmail, ManagerRole)
		setFixtureMember(t, fixture, fixtureCallerEmail, CallerRole)
		membershipCall(t, fixture.ctx, fixture.base, alternate, fixture.owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
		membershipCall(t, fixture.ctx, fixture.base, callerApp, fixture.owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
		manager := fixture.issuer.bearer(t, fixtureMemberEmail)
		caller := fixture.issuer.bearer(t, fixtureCallerEmail)
		integration := decodeIntegrationResponse[applicationIntegration](t, membershipCall(t, fixture.ctx, fixture.base,
			fixture.namespace, fixture.owner, "POST", "/integrations", `{"name":"saved uploads test"}`), 201)
		integrationKey := decodeIntegrationResponse[issuedIntegrationKey](t, membershipCall(t, fixture.ctx, fixture.base,
			fixture.namespace, fixture.owner, "POST", "/integrations/"+integration.ID+"/keys", ""), 201)
		for _, route := range []struct{ method, suffix string }{
			{"POST", "?mode=preview"}, {"POST", confirmation}, {"GET", ""}, {"GET", item},
			{"GET", item + "/raw"}, {"POST", item + "/analysis/records"}, {"DELETE", item},
		} {
			call(t, route.method, fixture.namespace, route.suffix, caller, raw).want(t, 403)
			call(t, route.method, fixture.namespace, route.suffix, fixture.foreign, raw).want(t, 404)
			call(t, route.method, "u1-missing", route.suffix, fixture.owner, raw).want(t, 404)
			call(t, route.method, fixture.namespace, route.suffix, "Bearer "+integrationKey.Secret, raw).want(t, 401)
		}
		preview := func(recorded, proposed string) {
			data := []byte(strings.NewReplacer(`"default"`, strconv.Quote(recorded), "default:test-entry", recorded+":test-entry").Replace(string(raw)))
			result := call(t, "POST", fixture.namespace, "?mode=preview", manager, data)
			result.want(t, 200, `"recordedNamespace":`+strconv.Quote(recorded), `"proposedDestination":`+strconv.Quote(proposed))
			var body savedupload.PreviewResult
			if err := json.Unmarshal(result.body, &body); err != nil || len(body.PermittedDestinations) != 2 {
				t.Fatalf("preview allowed destinations: %s (%v)", result.body, err)
			}
		}
		preview(alternate, alternate)
		preview(callerApp, fixture.namespace)
		call(t, "POST", fixture.namespace, "?mode=save", manager, raw).want(t, 400)
		call(t, "POST", fixture.namespace, savedConfirmation(alternate, "default", traceID, false), manager, raw).want(t, 400)
		call(t, "POST", fixture.namespace, savedConfirmation(fixture.namespace, alternate, traceID, true), manager, raw).want(t, 400)
		call(t, "POST", fixture.namespace, confirmation, manager, raw).want(t, 409, "ARTIFACT_ALREADY_EXISTS")
		invalid := []byte("malformed NDJSON")
		_, expected := fixture.backend.runtime.Load().SavedUploads.Preview(fixture.ctx, bytes.NewReader(invalid), int64(len(invalid)))
		if expected == nil {
			t.Fatal("malformed test data unexpectedly passed the processor")
		}
		for namespace, confirm := range map[string]string{
			fixture.namespace: saveOverwrite, alternate: savedConfirmation(alternate, "default", traceID, false),
		} {
			result := call(t, "POST", namespace, confirm, manager, invalid)
			result.want(t, 422)
			var actual struct {
				Code    consolecore.Code
				Message string
			}
			if err := json.Unmarshal(result.body, &actual); err != nil || actual.Code != expected.Code || actual.Message != expected.Message {
				t.Fatalf("REST changed the processor diagnostic: %s (%v)", result.body, err)
			}
		}
		if got := call(t, "GET", fixture.namespace, item+"/raw", manager, nil); !bytes.Equal(got.body, raw) {
			t.Fatal("duplicate or invalid replacement changed stored bytes")
		}
		replacement := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
		call(t, "POST", fixture.namespace, saveOverwrite, manager, replacement).want(t, 200, `"sizeBytes":`+strconv.Itoa(len(replacement)))
		call(t, "POST", alternate, savedConfirmation(alternate, "default", traceID, false), manager, raw).want(t, 200)
		saved := call(t, "GET", fixture.namespace, item, manager, nil)
		saved.want(t, 200, "SAVED_UPLOAD", `"entryNamespace":"default"`)
		if bytes.Contains(saved.body, []byte("uploader")) || bytes.Contains(saved.body, []byte(fixtureMemberEmail)) {
			t.Fatal("saved metadata included uploader attribution")
		}
		call(t, "POST", fixture.namespace, item+"/analysis/records", manager, []byte("{")).want(t, 400)
		call(t, "POST", fixture.namespace, item+"/analysis/records", manager, []byte(`{"source":"IMPORTED"}`)).want(t, 400)
		call(t, "POST", fixture.namespace, item+"/analysis/records", manager, []byte(`{"traceId":"`+traceID+`"}`)).want(t, 400)
		call(t, "POST", fixture.namespace, item+"/analysis/unknown", manager, []byte("{}")).want(t, 404)
		cache, domain := fixture.backend.runtime.Load().savedAnalysis.artifacts.StorageSnapshot()
		if domain != nil || cache.ChargedBytes != 0 {
			t.Fatalf("rejected requests prepared a saved analysis bundle: bytes=%d, error=%v", cache.ChargedBytes, domain)
		}
		call(t, "POST", fixture.namespace, item+"/analysis/records", manager, []byte(`{"pageSize":1}`)).want(t, 200, "SAVED_UPLOAD", `"hasMore":true`)
		call(t, "POST", fixture.namespace, item+"/analysis/raw-record-range", manager,
			[]byte(`{"recordSequence":1,"maxBytes":64}`)).want(t, 200, "SAVED_UPLOAD", `"hasMore":true`)
		if got := call(t, "GET", fixture.namespace, item+"/raw", manager, nil); !bytes.Equal(got.body, replacement) {
			t.Fatal("confirmed overwrite changed more than its selected original")
		}
		setFixtureMember(t, fixture, fixtureMemberEmail, CallerRole)
		for _, route := range []string{"", item, item + "/raw"} {
			call(t, "GET", fixture.namespace, route, manager, nil).want(t, 403)
		}
		call(t, "POST", fixture.namespace, item+"/analysis/records", manager, []byte(`{}`)).want(t, 403)
		if _, err := fixture.db.ExecContext(fixture.ctx, "UPDATE cloud_applications SET lifecycle_state = 'Deleting' WHERE namespace = $1", fixture.namespace); err != nil {
			t.Fatal(err)
		}
		call(t, "POST", fixture.namespace, saveOverwrite, fixture.owner, raw).want(t, 409, `"reason":"Deleting"`)
		call(t, "POST", fixture.namespace, "?mode=preview", fixture.owner, raw).want(t, 200, `"proposedDestination":""`, alternate)
		originalState := fixture.backend.runtime.Load()
		incompatible := *originalState
		incompatible.SavedUploads = savedupload.New(root, traceanalysis.NewServiceForCompatibilityVersion(nil, "future-reader"), 0)
		incompatible.savedAnalysis.artifacts = nil
		fixture.backend.runtime.Store(&incompatible)
		defer fixture.backend.runtime.Store(originalState)
		call(t, "GET", fixture.namespace, "", fixture.owner, nil).want(t, 200, traceID)
		call(t, "POST", fixture.namespace, item+"/analysis/records", fixture.owner, []byte(`{}`)).want(t, 503, "LOCAL_STORAGE_UNAVAILABLE")
		call(t, "GET", fixture.namespace, item, fixture.owner, nil).want(t, 409, "INCOMPATIBLE_ARTIFACT", "future-reader", release.ProductVersion())
		if got := call(t, "GET", fixture.namespace, item+"/raw", fixture.owner, nil); !bytes.Equal(got.body, replacement) {
			t.Fatal("incompatible original raw download differs")
		}
		call(t, "DELETE", fixture.namespace, item, fixture.owner, nil).want(t, 204)
		call(t, "GET", fixture.namespace, item+"/raw", fixture.owner, nil).want(t, 404)
		if got := call(t, "GET", alternate, item+"/raw", manager, nil); !bytes.Equal(got.body, raw) {
			t.Fatal("removal affected another destination")
		}
		call(t, "DELETE", alternate, item, manager, nil).want(t, 204)
		call(t, "GET", alternate, item, manager, nil).want(t, 404)
	})
	analysisRoot := fixture.backend.runtime.Load().savedAnalysis.root
	fixture.stop()
	if analysisRoot == "" {
		t.Fatal("Cloud did not create a disposable analysis workspace")
	}
	if _, err := os.Stat(analysisRoot); !os.IsNotExist(err) {
		t.Fatalf("Cloud left its analysis workspace: %v", err)
	}
}

func TestSavedUploadRouteAdmission(t *testing.T) {
	root := t.TempDir()
	issuer, backend := newRESTIssuer(t), New()
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	state := routeRuntime(backend, issuer, app)
	state.SavedUploads = savedupload.New(root, traceanalysis.New(), 1)
	state.Reloadable = savedUploadQuotas(t, 1, "")
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	confirm := savedConfirmation(stageNamespace, "default", savedFixtureTraceID, false)
	request := func(bearer, query string, body io.Reader, length int64, media string) publishHTTPResult {
		r := httptest.NewRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/uploads"+query, body)
		r.Header.Set("Authorization", bearer)
		r.Header.Set("Content-Type", media)
		r.ContentLength = length
		w := httptest.NewRecorder()
		backend.applyHTTPPolicy(backend.Handler()).ServeHTTP(w, r)
		return publishHTTPResult{status: w.Code, body: w.Body.Bytes()}
	}
	denied := func(bearer, query string, want int, parts ...string) {
		t.Helper()
		body := &countingStageBody{}
		request(bearer, query, body, 1, "application/x-ndjson").want(t, want, parts...)
		if body.reads != 0 {
			t.Fatal("denied Save read its body")
		}
	}
	denied("", confirm, 401)
	denied(tamperSignature(t, owner), confirm, 401)
	app.lookupErr = errors.New("test lookup unavailable")
	denied(owner, confirm, 503)
	app.lookupErr = nil
	app.app.State = ApplicationDeleting
	denied(owner, confirm, 409, `"reason":"Deleting"`)
	app.app.State = ApplicationActive
	denied(owner, savedConfirmation("different", "default", savedFixtureTraceID, false), 400)
	denied(owner, confirm+"&traceId=again", 400)
	denied(owner, confirm+"&unknown=true", 400)
	request(owner, confirm, strings.NewReader("a"), 1, "application/x-ndjson; charset=utf-8").want(t, 400)
	request(owner, confirm, strings.NewReader("ab"), -1, "application/x-ndjson").want(t, 413, "LIMIT_EXCEEDED")
	request(owner, confirm, &countingStageBody{}, 2, "application/x-ndjson").want(t, 413, "LIMIT_EXCEEDED")
	if namespaces, domain := state.SavedUploads.Namespaces(); domain != nil || len(namespaces) != 0 {
		t.Fatalf("failed requests left saved uploads: %v (%v)", namespaces, domain)
	}
	budget := httptest.NewRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/uploads"+confirm, nil)
	budget.ContentLength = 2 << 30
	if backend.responseBudget(budget) != 0 || savedupload.New(root, traceanalysis.New(), 0).ImportLimit() != 4<<30 {
		t.Fatal("Cloud trace uploads must use the trace import cap without a pack or invocation budget")
	}
}

func TestSavedUploadStorageFailureLogsCause(t *testing.T) {
	issuer, backend := newRESTIssuer(t), New()
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	state := routeRuntime(backend, issuer, app)
	const missingRoot = "missing-saved-root"
	state.SavedUploads = savedupload.New(filepath.Join(t.TempDir(), missingRoot), traceanalysis.New(), 0)
	var logs bytes.Buffer
	state.logger = slog.New(slog.NewTextHandler(&logs, nil))
	request := httptest.NewRequest(http.MethodGet, createApplicationPath+"/"+stageNamespace+"/uploads", nil)
	request.Header.Set("Authorization", issuer.bearer(t, testissuer.OwnerEmail))
	response := httptest.NewRecorder()
	backend.Handler().ServeHTTP(response, request)
	result := publishHTTPResult{status: response.Code, body: response.Body.Bytes()}
	result.want(t, http.StatusServiceUnavailable, "LOCAL_STORAGE_UNAVAILABLE")
	if strings.Contains(response.Body.String(), missingRoot) {
		t.Fatal("the response exposed the local storage path")
	}
	if !strings.Contains(logs.String(), missingRoot) {
		t.Fatal("the server log omitted the underlying filesystem error")
	}
}

func savedUploadQuotas(t *testing.T, limit int64, overrides string) *cloudconfig.Reloadable {
	t.Helper()
	path := filepath.Join(t.TempDir(), "quota.yaml")
	replaceConfig(t, path, startupConfig+fmt.Sprintf("reloadable:\n  quota-defaults: {manual-upload-bytes: %d}\n%s", limit, overrides))
	result, err := cloudconfig.ReadReloadable(path)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

type stoppedUploadReader struct {
	started chan struct{}
	release chan struct{}
	reader  io.Reader
	first   bool
}

func (reader *stoppedUploadReader) Read(buffer []byte) (int, error) {
	if !reader.first {
		reader.first = true
		close(reader.started)
		<-reader.release
	}
	return reader.reader.Read(buffer)
}

func TestSavedUploadQuotaReloadAndReplacement(t *testing.T) {
	root := t.TempDir()
	fixture := startReviewedPackFixtureWithStartup(t, "saved_quota", func() string { return "[]" }, nil,
		StartupDependencies{ManualUploadsRoot: root, Wait: noSavedFixtureReload}, slog.New(slog.DiscardHandler))
	raw := savedUploadFixtureBytes(t)
	larger := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
	smaller := bytes.TrimSuffix(raw, []byte("\n"))
	namespace := fixture.namespace
	item := "/" + savedupload.IDForTrace(savedFixtureTraceID)
	quota := func(limit int64, invalid bool) {
		t.Helper()
		override := ""
		if invalid {
			override = fmt.Sprintf("  application-overrides:\n    %s: {manual-upload-bytes: -1}\n", namespace)
		}
		next := *fixture.backend.runtime.Load()
		next.Reloadable = savedUploadQuotas(t, limit, override)
		fixture.backend.runtime.Store(&next)
	}
	send := func(method, path string, body []byte) publishHTTPResult {
		return sendSavedCloud(fixture.ctx, fixture.base, method, namespace, path, fixture.owner, bytes.NewReader(body))
	}
	save := func(data []byte, overwrite bool) publishHTTPResult {
		return send("POST", savedConfirmation(namespace, "default", savedFixtureTraceID, overwrite), data)
	}
	reject := func(result publishHTTPResult, current, limit, excess int64) {
		t.Helper()
		result.want(t, 409, "manual_upload_quota_exceeded")
		var decoded manualUploadQuotaError
		if err := json.Unmarshal(result.body, &decoded); err != nil || decoded != (manualUploadQuotaError{current, limit, uint64(excess)}) {
			t.Fatalf("quota fields = %s (%v)", result.body, err)
		}
	}
	unchanged := func(data, listing []byte) {
		t.Helper()
		if got := send("GET", item+"/raw", nil); !bytes.Equal(got.body, data) {
			t.Fatal("quota rejection changed stored bytes")
		}
		if got := send("GET", "", nil); !bytes.Equal(got.body, listing) {
			t.Fatal("quota rejection changed persisted metadata")
		}
	}
	quota(0, false)
	reject(save(raw, false), 0, 0, int64(len(raw)))
	quota(int64(len(raw)), false)
	save(raw, false).want(t, 200, "confirmedAt")
	listing := send("GET", "", nil).body
	reject(save(larger, true), int64(len(raw)), int64(len(raw)), int64(len(larger)-len(raw)))
	unchanged(raw, listing)
	quota(0, false)
	unchanged(raw, listing)
	save(raw, true).want(t, 200)
	save(smaller, true).want(t, 200, `"sizeBytes":`+strconv.Itoa(len(smaller)))
	reject(save(raw, true), int64(len(smaller)), 0, int64(len(raw)))
	send("DELETE", item, nil).want(t, 204)
	quota(int64(len(larger)), false)
	save(larger, false).want(t, 200)
	listing = send("GET", "", nil).body
	quota(int64(len(larger)+len(raw)), true)
	save(larger, true).want(t, 503)
	secondary := []byte(strings.ReplaceAll(string(raw), savedFixtureTraceID, "trace-secondary"))
	send("POST", savedConfirmation(namespace, "default", "trace-secondary", false), secondary).want(t, 503)
	other := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "other-quota")
	sendSavedCloud(fixture.ctx, fixture.base, "POST", other, savedConfirmation(other, "default", savedFixtureTraceID, false),
		fixture.owner, bytes.NewReader(raw)).want(t, 200)
	for _, invalid := range []bool{false, true} {
		quota(int64(len(larger)+len(raw)), false)
		body := &stoppedUploadReader{started: make(chan struct{}), release: make(chan struct{}), reader: bytes.NewReader(secondary)}
		r := httptest.NewRequestWithContext(fixture.ctx, http.MethodPost, createApplicationPath+"/"+namespace+"/uploads"+
			savedConfirmation(namespace, "default", "trace-secondary", false), body)
		r.Header.Set("Authorization", fixture.owner)
		r.Header.Set("Content-Type", "application/x-ndjson")
		r.ContentLength = int64(len(secondary))
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			fixture.backend.servingHandler().ServeHTTP(w, r)
		}()
		select {
		case <-body.started:
		case <-fixture.ctx.Done():
			close(body.release)
			t.Fatal("authorized stream did not reach the Save body")
		}
		quota(0, invalid)
		close(body.release)
		select {
		case <-done:
		case <-fixture.ctx.Done():
			t.Fatal("Save did not return after quota reload")
		}
		response := publishHTTPResult{status: w.Code, body: w.Body.Bytes()}
		if invalid {
			response.want(t, 503)
		} else {
			reject(response, int64(len(larger)), 0, int64(len(larger)+len(secondary)))
		}
		unchanged(larger, listing)
		files, err := os.ReadDir(filepath.Join(root, "ns-"+namespace))
		if err != nil || len(files) != 1 || strings.HasPrefix(files[0].Name(), ".stage-") {
			t.Fatalf("rejected Save left a stage: %v (%v)", files, err)
		}
	}
	quota(int64(len(larger)+len(secondary)), false)
	send("POST", savedConfirmation(namespace, "default", "trace-secondary", false), secondary).want(t, 200)
}

func TestSavedUploadConcurrentQuotaAdmission(t *testing.T) {
	ctx := t.Context()
	raw := savedUploadFixtureBytes(t)
	limit := int64(len(raw))
	store := savedupload.New(t.TempDir(), traceanalysis.New(), 0)
	backend := New()
	backend.runtime.Store(&RuntimeState{Reloadable: savedUploadQuotas(t, limit, "")})
	check := backend.checkManualUploadQuota(store, stageNamespace)
	originals := saveConcurrentQuotaUploads(t, ctx, store, stageNamespace, raw, check, func() {
		if usage, domain := store.Usage(stageNamespace); usage != 0 || domain != nil {
			t.Fatalf("staged files counted in quota: %d (%v)", usage, domain)
		}
	})
	want := int64(len(originals["trace-a"]) + len(originals["trace-b"]))
	if usage, domain := store.Usage(stageNamespace); usage != want || domain != nil || usage <= limit {
		t.Fatalf("concurrent committed usage: %d (%v), expected %d above limit %d", usage, domain, want, limit)
	}
	for traceID, expected := range originals {
		file, _, domain := store.OpenRaw(stageNamespace, savedupload.IDForTrace(traceID))
		if domain != nil {
			t.Fatal(domain)
		}
		got, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Equal(got, expected) {
			t.Fatalf("concurrent publication differs for %s (%v)", traceID, err)
		}
	}
	var quota *manualUploadQuotaError
	domain := check(ctx, savedupload.SaveObservation{IncomingSizeBytes: 1})
	if domain == nil || !errors.As(domain, &quota) || quota.CurrentUsageBytes != want || quota.ExcessBytes != uint64(want-limit+1) {
		t.Fatalf("next increasing save did not include concurrent overage: %v", domain)
	}
}

func saveConcurrentQuotaUploads(t *testing.T, ctx context.Context, store *savedupload.Store, namespace string, raw []byte,
	check func(context.Context, savedupload.SaveObservation) *consolecore.Error, whileStaged func()) map[string][]byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	var writers sync.WaitGroup
	defer func() {
		cancel()
		writers.Wait()
	}()
	admitted := make(chan struct{}, 2)
	release := make(chan struct{})
	results := make(chan *consolecore.Error, 2)
	originals := map[string][]byte{}
	for _, id := range []string{"trace-a", "trace-b"} {
		data := []byte(strings.ReplaceAll(string(raw), savedFixtureTraceID, id))
		originals[id] = data
		writers.Go(func() {
			_, domain := store.Save(ctx, savedupload.SaveRequest{
				Namespace: namespace, Raw: bytes.NewReader(data), DeclaredLength: int64(len(data)),
				Admit: func(ctx context.Context, observed savedupload.SaveObservation) *consolecore.Error {
					if domain := check(ctx, observed); domain != nil {
						return domain
					}
					admitted <- struct{}{}
					select {
					case <-release:
						return nil
					case <-ctx.Done():
						return consolecore.NewError(consolecore.CodeConsoleError, "Admission gate timed out.", "", consolecore.Details{}, ctx.Err())
					}
				},
			})
			results <- domain
		})
	}
	for range 2 {
		select {
		case <-admitted:
		case failure := <-results:
			t.Fatalf("writer finished before both admissions: %v", failure)
		case <-ctx.Done():
			t.Fatal("independent writers could not both reach admission")
		}
	}
	whileStaged()
	close(release)
	for range 2 {
		if domain := <-results; domain != nil {
			t.Fatal(domain)
		}
	}
	return originals
}

func TestPostgresSavedUploadConcurrentQuotaAdmission(t *testing.T) {
	fixture := startQuotaIntegration(t, "concurrent_quota", false)
	raw := savedUploadFixtureBytes(t)
	namespace := fixture.app.Namespace
	admissionLimit := strconv.Itoa(len(raw))
	fixture.reload(quotaReloadFields(namespace, "{manual-upload-bytes: "+admissionLimit+"}", 21))
	store := fixture.state.SavedUploads
	check := fixture.backend.checkManualUploadQuota(store, namespace)
	originals := saveConcurrentQuotaUploads(t, fixture.ctx, store, namespace, raw, check, func() {
		fixture.check(t, namespace, expectedQuotaRows(0, admissionLimit, "202", "303", nil))
	})
	want := len(originals["trace-a"]) + len(originals["trace-b"])
	if want <= len(raw) {
		t.Fatal("fixture cannot exercise concurrent overshoot")
	}
	fixture.check(t, namespace, expectedQuotaRows(want, admissionLimit, "202", "303", nil))
	checkOriginals := func() {
		t.Helper()
		list := fixture.sendUpload(http.MethodGet, "", nil)
		list.want(t, 200, "trace-a", "trace-b")
		for traceID, expected := range originals {
			item := "/" + savedupload.IDForTrace(traceID)
			download := fixture.sendUpload(http.MethodGet, item+"/raw", nil)
			download.want(t, 200)
			if !bytes.Equal(download.body, expected) {
				t.Fatalf("concurrent publication differs for %s", traceID)
			}
		}
	}
	checkOriginals()
	fixture.save(raw, savedFixtureTraceID, false).want(t, 409, "manual_upload_quota_exceeded",
		fmt.Sprintf(`"currentUsageBytes":%d`, want), fmt.Sprintf(`"excessBytes":%d`, want))

	retainedTrace, _ := retentionTrace(t, fixture.engineRoot, namespace, 1, 24, "ALWAYS", false, "eligible trace")
	retainedPack, _ := fixture.seedPack(t, fixture.app, "eligible pack", false)
	fixture.reload(quotaReloadFields(namespace, "{manual-upload-bytes: 0, engine-trace-bytes: 0, pack-history-bytes: 0}", 22))
	fixture.run(t, newRetentionPass(fixture.engineRoot, fixture.client, fixture.logger))
	requireRetentionMissing(t, retainedTrace)
	requireRetentionMissing(t, retainedPack)
	checkOriginals()
	summary, measured := fixture.state.retentionUsage.get(selectionFor(fixture.app).creation())
	if !measured || summary.Engine.Bytes != 0 || summary.Packs.Bytes != 0 {
		t.Fatalf("eligible cleanup did not report both empty collections: %+v present=%v", summary, measured)
	}
	fixture.check(t, namespace, expectedQuotaRows(want, "0", "0", "0", &summary))
	original := originals["trace-a"]
	fixture.save(original, "trace-a", true).want(t, 200)
	fixture.check(t, namespace, expectedQuotaRows(want, "0", "0", "0", &summary))
	smaller := bytes.TrimSuffix(original, []byte("\n"))
	fixture.save(smaller, "trace-a", true).want(t, 200)
	fixture.check(t, namespace, expectedQuotaRows(want-len(original)+len(smaller), "0", "0", "0", &summary))
	fixture.sendUpload(http.MethodDelete, "/"+savedupload.IDForTrace("trace-a"), nil).want(t, 204)
	fixture.check(t, namespace, expectedQuotaRows(len(originals["trace-b"]), "0", "0", "0", &summary))
}
