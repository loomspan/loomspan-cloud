package browserapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

const savedBrowserTraceID = "trace-single-attempt-success"
const savedBrowserVersion = "1.0.0-beta.10-SNAPSHOT"

type savedBrowserFixture struct {
	*savedupload.Store
	deleted       savedupload.DeleteAllResult
	deleteFailure *consolecore.Error
	bulkCalls     int
}

func (fixture *savedBrowserFixture) PreviewUpload(ctx context.Context, namespace string, stream savedupload.Stream) (savedupload.PreviewResult, *consolecore.Error) {
	return fixture.PreviewFor(ctx, namespace, []string{namespace}, stream)
}

func (fixture *savedBrowserFixture) SaveUpload(ctx context.Context, namespace string, stream savedupload.Stream, confirmation savedupload.Confirmation) (savedupload.Upload, *consolecore.Error) {
	return fixture.ConfirmSave(ctx, namespace, stream, confirmation, nil)
}

func (fixture *savedBrowserFixture) SelectAnalysisByID(ctx context.Context, namespace, uploadID string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error) {
	return fixture.ResolveAnalysisByID(ctx, nil, namespace, uploadID)
}

func (fixture *savedBrowserFixture) DeleteAll() (savedupload.DeleteAllResult, *consolecore.Error) {
	fixture.bulkCalls++
	return fixture.deleted, fixture.deleteFailure
}

type savedBrowserRequest struct {
	router    *Router
	cookie    *http.Cookie
	tab, csrf string
}

func newSavedBrowserRequest(t *testing.T, fixture *savedBrowserFixture) savedBrowserRequest {
	t.Helper()
	router, tab, cookie := artifactTestRouter(t, &fakeArtifactService{})
	router.options.SavedUploads = fixture
	security, err := router.options.Sessions.Bootstrap(t.Context(), cookie.Value, tab)
	if err != nil {
		t.Fatal(err)
	}
	return savedBrowserRequest{router: router, cookie: cookie, tab: security.TabID, csrf: security.CSRF}
}

func (paired savedBrowserRequest) request(method, uri string, body []byte) *http.Request {
	req := httptest.NewRequest(method, "http://127.0.0.1:7943"+localSavedUploadsPath+uri, bytes.NewReader(body))
	if method != http.MethodGet {
		req.Header.Set("Origin", "http://127.0.0.1:7943")
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	if paired.cookie != nil {
		req.AddCookie(paired.cookie)
		req.Header.Set("X-loomspan-Console-Tab", paired.tab)
		req.Header.Set(csrfHeader, paired.csrf)
	}
	return req
}

func (paired savedBrowserRequest) serve(t *testing.T, req *http.Request, status int, fragments ...string) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	paired.router.ServeHTTP(response, req)
	if response.Code != status {
		t.Fatalf("saved upload response = %d %s, want %d", response.Code, response.Body, status)
	}
	for _, fragment := range fragments {
		if !strings.Contains(response.Body.String(), fragment) {
			t.Fatalf("saved upload response lacks %q: %s", fragment, response.Body)
		}
	}
	return response
}

func savedBrowserBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "traces", "single-attempt-success.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSavedUploadImportLimits(t *testing.T) {
	raw := savedBrowserBytes(t)
	fixture := &savedBrowserFixture{Store: savedupload.New(t.TempDir(), traceanalysis.NewServiceForCompatibilityVersion(nil, savedBrowserVersion), int64(len(raw)))}
	paired := newSavedBrowserRequest(t, fixture)
	oversize := append(append([]byte{}, raw...), '\n')
	uploadID := savedupload.IDForTrace(savedBrowserTraceID)
	query := "?mode=save&destination=default&recordedNamespace=default&uploadId=" + uploadID
	const endpoint = "/default/import"
	req := paired.request("POST", endpoint+"?mode=preview", raw)
	paired.serve(t, req, 200, savedBrowserTraceID, `"uploadId":"`+uploadID+`"`)
	paired.serve(t, paired.request("POST", endpoint+query, oversize), 413, "LIMIT_EXCEEDED")
	req = paired.request("POST", endpoint+query, oversize)
	req.ContentLength = -1
	paired.serve(t, req, 413, "LIMIT_EXCEEDED")
	req = paired.request("POST", endpoint+query, raw)
	req.ContentLength--
	paired.serve(t, req, 422, "INVALID_ARTIFACT")
	for _, test := range []struct {
		query, media string
	}{
		{"?mode=preview&mode=save", "application/x-ndjson"},
		{"?mode=preview&unknown=true", "application/x-ndjson"},
		{"?mode=preview", "application/x-ndjson; charset=utf-8"},
		{"?mode=save&destination=default&recordedNamespace=default&traceId=" + savedBrowserTraceID, "application/x-ndjson"},
		{"?mode=save&destination=default&recordedNamespace=default&uploadId=abc", "application/x-ndjson"},
		{query + "&overwrite=false", "application/x-ndjson"},
	} {
		req := paired.request("POST", endpoint+test.query, raw)
		req.Header.Set("Content-Type", test.media)
		paired.serve(t, req, 400)
	}
	wrongID := "?mode=save&destination=default&recordedNamespace=default&uploadId=" + savedupload.IDForTrace("different-trace")
	paired.serve(t, paired.request("POST", endpoint+wrongID, raw), 400, "differs from the confirmed preview")
	paired.serve(t, paired.request("POST", "/default/list", nil), 200, `"uploads":[]`)
	paired.serve(t, paired.request("POST", endpoint+query, raw), 200, savedBrowserTraceID)
}

func TestLocalSavedUploadRoutes(t *testing.T) {
	raw := savedBrowserBytes(t)
	fixture := &savedBrowserFixture{
		Store:   savedupload.New(t.TempDir(), traceanalysis.NewServiceForCompatibilityVersion(nil, savedBrowserVersion), 0),
		deleted: savedupload.DeleteAllResult{DeletedCount: 2, FailedCount: 1},
	}
	paired := newSavedBrowserRequest(t, fixture)
	unpaired := paired
	unpaired.cookie = nil
	req := unpaired.request("POST", "/default/list", nil)
	req.Header.Set("Authorization", "Bearer standalone-mcp-key")
	paired.serve(t, req, 401, "SESSION_REQUIRED")
	req = paired.request("POST", "/default/list", nil)
	req.Host = "example.invalid"
	paired.serve(t, req, 400)
	req = paired.request("POST", "/default/list", nil)
	req.Header.Set("Origin", "http://example.invalid")
	paired.serve(t, req, 403)
	paired.serve(t, paired.request("POST", "/delete-all", []byte(`{"confirmed":false}`)), 400)
	withoutCSRF := paired
	withoutCSRF.csrf = ""
	paired.serve(t, withoutCSRF.request("POST", "/delete-all", []byte(`{"confirmed":true}`)), 403)
	paired.serve(t, withoutCSRF.request("POST", "/default/import?mode=preview", raw), 403)
	if fixture.bulkCalls != 0 {
		t.Fatal("rejected bulk mutation reached storage")
	}
	paired.serve(t, paired.request("POST", "/delete-all", []byte(`{"confirmed":true}`)), 200, `"deletedCount":2`, `"failedCount":1`)
	fixture.deleteFailure = consolecore.NewError(consolecore.CodeLocalStorageUnavailable, "Scan failed.", "", consolecore.Details{}, nil)
	paired.serve(t, paired.request("POST", "/delete-all", []byte(`{"confirmed":true}`)), 503,
		`"deletedCount":2`, `"failedCount":1`, "LOCAL_STORAGE_UNAVAILABLE")
	paired.serve(t, paired.request("POST", "/default/import?mode=save&destination=default&recordedNamespace=default&uploadId="+savedupload.IDForTrace(savedBrowserTraceID), raw), 200)
	download := "/default/" + savedupload.IDForTrace(savedBrowserTraceID) + "/raw"
	paired.serve(t, paired.request("POST", "/default/list", nil), 200, `"uploadId":"`+savedupload.IDForTrace(savedBrowserTraceID)+`"`)
	paired.serve(t, paired.request("POST", "/default/"+savedBrowserTraceID+"/delete", nil), 400)
	paired.serve(t, unpaired.request("GET", download, nil), 401)
	req = paired.request("GET", download, nil)
	req.Header.Set("Sec-Fetch-Site", "same-site")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	paired.serve(t, req, 403)
	req = paired.request("POST", download, nil)
	req.Header.Del("Origin")
	paired.serve(t, req, 405)
	req = paired.request("GET", download, nil)
	req.Header.Set("Range", "bytes=0-1")
	paired.serve(t, req, 400)
	paired.serve(t, paired.request("GET", "/default/..%2Foutside/raw", nil), 400)
	res := paired.serve(t, paired.request("GET", download, nil), 200)
	if !bytes.Equal(res.Body.Bytes(), raw) || res.Header().Get("Content-Disposition") != `attachment; filename="trace.ndjson"` {
		t.Fatal("raw stream changed bytes or attachment name")
	}
}

type watchedSavedRaw struct {
	*bytes.Reader
	readBytes, maxRead int
	closed             bool
}

func (file *watchedSavedRaw) Read(p []byte) (int, error) {
	n, err := file.Reader.Read(p)
	file.readBytes += n
	file.maxRead = max(file.maxRead, len(p))
	return n, err
}

func (file *watchedSavedRaw) Close() error {
	file.closed = true
	return nil
}

type interruptSavedWriter struct {
	*httptest.ResponseRecorder
	interrupt func() error
}

func (writer interruptSavedWriter) Write(data []byte) (int, error) {
	if err := writer.interrupt(); err != nil {
		return 0, err
	}
	return writer.ResponseRecorder.Write(data)
}

func TestSavedUploadRawStreamStopsAfterCommit(t *testing.T) {
	data := bytes.Repeat([]byte("a"), 3*rawDownloadBufferSize)
	for _, name := range []string{"writer_error", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			req := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
			file := &watchedSavedRaw{Reader: bytes.NewReader(data)}
			recorder := httptest.NewRecorder()
			writer := interruptSavedWriter{ResponseRecorder: recorder, interrupt: func() error {
				if name == "writer_error" {
					return errors.New("fixture write failed")
				}
				cancel()
				return nil
			}}
			StreamSavedRaw(writer, req, file, int64(len(data)))
			if recorder.Code != 200 || file.readBytes != rawDownloadBufferSize || file.maxRead > rawDownloadBufferSize || !file.closed ||
				!bytes.Equal(recorder.Body.Bytes(), data[:recorder.Body.Len()]) {
				t.Fatalf("raw stream status = %d, read = %d, max read = %d, closed = %v, written = %d",
					recorder.Code, file.readBytes, file.maxRead, file.closed, recorder.Body.Len())
			}
		})
	}
}
