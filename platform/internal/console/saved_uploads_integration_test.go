package console

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpcredential"
	consoleprofile "github.com/loomspan/loomspan-cloud/platform/internal/profile"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

type pairedSavedConsole struct {
	ctx       context.Context
	origin    string
	cookie    *http.Cookie
	tab, csrf string
	stop      func()
}

func startPairedSavedConsole(t *testing.T, profile, workspace string) pairedSavedConsole {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	output := &lineWriter{lines: make(chan string, 16)}
	closed := make(chan struct{})
	var runErr error
	go func() {
		defer close(closed)
		runErr = Run(ctx, Options{
			ConfigPath: profile, WorkDirectory: workspace, ListenOverride: "127.0.0.1:0", NoOpenBrowser: true,
		}, Dependencies{Files: fstest.MapFS{"index.html": {Data: []byte("<main>loomspan</main>")}}, Output: output})
	}()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case <-closed:
			if runErr != nil {
				t.Error(runErr)
			}
		case <-time.After(5 * time.Second):
			t.Error("Console did not shut down")
		}
	})
	t.Cleanup(stop)
	timeout := time.After(5 * time.Second)
	for {
		select {
		case <-closed:
			t.Fatalf("Console exited before pairing: %v", runErr)
		case <-timeout:
			t.Fatal("Console did not announce a pairing URL")
		case line := <-output.lines:
			if text, ok := strings.CutPrefix(line, "Pairing URL: "); ok {
				pairing, err := url.Parse(strings.TrimSpace(text))
				if err != nil {
					t.Fatal("invalid Console pairing URL")
				}
				client := pairedSavedConsole{ctx: ctx, origin: "http://" + pairing.Host, stop: stop}
				response, _ := client.call(t, "POST", "/pairing/exchange", []byte(fmt.Sprintf(`{"secret":%q}`, strings.TrimPrefix(pairing.Fragment, "/pair/"))), "application/json", 200)
				if cookies := response.Cookies(); len(cookies) == 1 {
					client.cookie = cookies[0]
				} else {
					t.Fatal("pairing omitted session cookie")
				}
				_, boot := client.call(t, "POST", "/bootstrap", []byte("{}"), "application/json", 200)
				var security struct {
					TabID     string `json:"tabId"`
					CSRFToken string `json:"csrfToken"`
				}
				if err := json.Unmarshal(boot, &security); err != nil || security.TabID == "" || security.CSRFToken == "" {
					t.Fatal("bootstrap omitted tab authorization")
				}
				client.tab, client.csrf = security.TabID, security.CSRFToken
				return client
			}
		}
	}
}

func (console pairedSavedConsole) call(t *testing.T, method, route string, body []byte, media string, status int, fragments ...string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(console.ctx, method, console.origin+"/api/console/v1"+route, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", media)
	if method != http.MethodGet {
		req.Header.Set("Origin", console.origin)
	}
	if console.cookie != nil {
		req.AddCookie(console.cookie)
		req.Header.Set("X-loomspan-Console-Tab", console.tab)
		req.Header.Set("X-loomspan-Console-CSRF", console.csrf)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != status {
		t.Fatalf("Console %s response = %d %s (%v), want %d", route, response.StatusCode, content, err, status)
	}
	for _, part := range fragments {
		if !bytes.Contains(content, []byte(part)) {
			t.Fatalf("Console %s response lacks %q: %s", route, part, content)
		}
	}
	return response, content
}

func TestConsoleSavedUploadsOfflineAndAcrossTargets(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "profile", "config.yaml")
	work := filepath.Join(t.TempDir(), "work")
	owned, err := consoleprofile.Open(profile)
	if err != nil {
		t.Fatal(err)
	}
	contents := []byte("version: 1\nlistener: {address: '127.0.0.1:0'}\ntrace-workspace: {max-bytes: 128KiB, idle-ttl: 1h}\n")
	writeErr := os.WriteFile(owned.ConfigPath, contents, 0600)
	closeErr := owned.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "traces", "single-attempt-success.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte(`"consoleCompatibilityVersion":"1.0.0-beta.10-SNAPSHOT"`),
		[]byte(`"consoleCompatibilityVersion":`+strconv.Quote(release.FrameworkCompatibilityVersion())), 1)
	const traceID = "trace-single-attempt-success"
	const ndjson = "application/x-ndjson"
	const jsonMedia = "application/json"
	path := func(namespace string) string { return "/uploads/" + namespace }
	save := func(namespace string, overwrite bool) string {
		query := url.Values{"mode": {"save"}, "destination": {namespace}, "uploadId": {savedupload.IDForTrace(traceID)}, "recordedNamespace": {"default"}}
		if overwrite {
			query.Set("overwrite", "true")
		}
		return path(namespace) + "/import?" + query.Encode()
	}

	var firstID, secondID atomic.Value
	firstID.Store(javaInstanceID)
	secondID.Store("22222222-2222-4222-8222-222222222222")
	keyA, keyB := strings.Repeat("a", 32), strings.Repeat("b", 32)
	first, firstProbes := savedUploadTarget(t, &firstID, keyA, "default", "alternate")
	second, _ := savedUploadTarget(t, &secondID, keyB, "default")
	local := startPairedSavedConsole(t, profile, work)
	connect := func(server, key string) {
		t.Helper()
		payload := []byte(fmt.Sprintf(`{"targetAddress":%q,"applicationKey":%q}`, server, key))
		local.call(t, "POST", "/target/connect", payload, jsonMedia, 200)
	}
	local.call(t, "POST", "/artifacts/import", raw, ndjson, 200, "IMPORTED")
	local.call(t, "POST", save("default", false), raw, ndjson, 503, "TARGET_UNAVAILABLE")
	connect(first.URL, keyA)
	local.call(t, "POST", path("default")+"/list", nil, jsonMedia, 200, `"uploads":[]`)
	before := firstProbes.Load()
	local.call(t, "POST", path("alternate")+"/import?mode=preview", raw, ndjson, 200, `"proposedDestination":"default"`, "alternate")
	local.call(t, "POST", save("default", false), raw, ndjson, 200, "SAVED_UPLOAD")
	if firstProbes.Load() < before+2 {
		t.Fatal("preview and Save did not each freshly probe the authenticated target")
	}
	local.call(t, "POST", save("alternate", false), raw, ndjson, 200)
	local.call(t, "POST", path("default")+"/import?mode=preview", bytes.Repeat([]byte("a"), 129<<10), ndjson, 413, "LIMIT_EXCEEDED")
	firstID.Store("33333333-3333-4333-8333-333333333333")
	local.call(t, "POST", save("default", true), raw, ndjson, 409, "TARGET_CHANGED")
	connect(second.URL, keyB)
	local.call(t, "POST", path("default")+"/list", nil, jsonMedia, 200, traceID)
	local.call(t, "POST", save("default", false), raw, ndjson, 409, "ARTIFACT_ALREADY_EXISTS")
	local.call(t, "POST", path("alternate")+"/list", nil, jsonMedia, 200, traceID)
	local.call(t, "POST", save("alternate", true), raw, ndjson, 403, "TARGET_ACCESS_BLOCKED")
	second.Close()
	local.call(t, "POST", save("default", true), raw, ndjson, 503, "TARGET_UNAVAILABLE")
	local.stop()
	local = startPairedSavedConsole(t, profile, work)
	local.call(t, "POST", "/uploads/namespaces", nil, jsonMedia, 200, `"namespaces":["alternate","default"]`)
	local.call(t, "POST", path("default")+"/list", nil, jsonMedia, 200, traceID)
	item := "/" + savedupload.IDForTrace(traceID)
	local.call(t, "POST", path("default")+item+"/inspect", nil, jsonMedia, 200, "SAVED_UPLOAD", `"entryNamespace":"default"`)
	local.call(t, "POST", path("default")+item+"/analysis/records", []byte(`{"pageSize":1}`), jsonMedia, 200, "SAVED_UPLOAD", `"hasMore":true`)
	local.call(t, "POST", "/traces/analysis/summary", []byte(fmt.Sprintf(`{"source":"IMPORTED","traceId":%q}`, traceID)), jsonMedia, 404)
	response, actual := local.call(t, "GET", path("default")+item+"/raw", nil, "", 200)
	if !bytes.Equal(actual, raw) || response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("Content-Disposition") != `attachment; filename="trace.ndjson"` {
		t.Fatal("offline raw download changed bytes or safe attachment headers")
	}
	local.call(t, "POST", save("default", true), raw, ndjson, 503, "TARGET_UNAVAILABLE")
	local.call(t, "POST", "/uploads/delete-all", []byte(`{"confirmed":false}`), jsonMedia, 400)
	local.call(t, "POST", "/uploads/delete-all", []byte(`{}`), jsonMedia, 400)
	withoutCSRF := local
	withoutCSRF.csrf = ""
	withoutCSRF.call(t, "POST", "/uploads/delete-all", []byte(`{"confirmed":true}`), jsonMedia, 403)
	local.call(t, "POST", path("default")+item+"/delete", nil, jsonMedia, 204)
	local.call(t, "GET", path("default")+item+"/raw", nil, "", 404)
	local.call(t, "POST", "/uploads/delete-all", []byte(`{"confirmed":true}`), jsonMedia, 200, `"deletedCount":1`, `"failedCount":0`)
	local.call(t, "POST", "/uploads/namespaces", nil, jsonMedia, 200, `"namespaces":[]`)
}

func savedUploadTarget(t *testing.T, instance *atomic.Value, key string, namespaces ...string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	rows := []string{}
	for _, namespace := range namespaces {
		rows = append(rows, fmt.Sprintf(`{"namespace":%q,"generationId":"generation","publicationVersion":null,"tracePersistencePolicy":"ALWAYS","missionTimeout":"5s","priorGenerationsDrained":true}`, namespace))
	}
	var probeCount atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(applicationclient.APIKeyHeader) != key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/instance") {
			if strings.Contains(r.URL.Path, "/traces/") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"status":404,"code":"NOT_FOUND","message":"Trace not found."}`)
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		probeCount.Add(1)
		id := instance.Load().(string)
		w.Header().Set(applicationclient.InstanceIDHeader, id)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"instanceId":%q,"consoleCompatibilityVersion":%q,"observedAt":"2026-07-25T12:00:00Z","liveMonitoringAvailable":false,"namespaces":[%s]}`,
			id, release.FrameworkCompatibilityVersion(), strings.Join(rows, ","))
	}))
	t.Cleanup(server.Close)
	return server, &probeCount
}
func newSavedMCPProfile(t *testing.T, capacity string) (config, work, key, uploadRoot string) {
	t.Helper()
	config = filepath.Join(t.TempDir(), "profile", "config.yaml")
	work = filepath.Join(t.TempDir(), "work")
	owned, err := consoleprofile.Open(config)
	if err != nil {
		t.Fatal(err)
	}
	defer owned.Close()
	contents := []byte("version: 1\nlistener: {address: '127.0.0.1:0'}\ntrace-workspace: {max-bytes: " + capacity + ", idle-ttl: 1h}\n")
	if err := os.WriteFile(owned.ConfigPath, contents, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := mcpcredential.Open(owned.Directory, nil)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := store.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	key, err = store.CommitEnable(prepared)
	if err != nil {
		t.Fatal(err)
	}
	uploadRoot, err = owned.PrepareManualUploadsRoot(work)
	if err != nil {
		t.Fatal(err)
	}
	return config, work, key, uploadRoot
}

func consoleSavedMCP(t *testing.T, local pairedSavedConsole, key string) *mcptest.Session {
	t.Helper()
	session, err := mcptest.Connect(local.ctx, local.origin+"/mcp", "Bearer "+key)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

const consoleSavedTraceID = "trace-single-attempt-success"
const savedNDJSON = "application/x-ndjson"
const savedJSON = "application/json"

func consoleSavedFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "traces", "single-attempt-success.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Replace(raw, []byte("1.0.0-beta.10-SNAPSHOT"), []byte(release.FrameworkCompatibilityVersion()), 1)
}

func consoleTraceSelection(namespace, traceID string) map[string]any {
	return map[string]any{"namespace": namespace, "source": "SAVED_UPLOAD", "uploadId": savedupload.IDForTrace(traceID)}
}

func consoleTraceImport(namespace, traceID string, data []byte, overwrite bool) map[string]any {
	return map[string]any{"namespace": namespace, "mode": "save", "traceId": traceID, "recordedNamespace": "default",
		"traceBase64": base64.StdEncoding.EncodeToString(data), "overwrite": overwrite}
}

func localFixtureSavePath(namespace, traceID string, overwrite bool) string {
	values := url.Values{"mode": {"save"}, "destination": {namespace}, "uploadId": {savedupload.IDForTrace(traceID)}, "recordedNamespace": {"default"}}
	if overwrite {
		values.Set("overwrite", "true")
	}
	return "/uploads/" + namespace + "/import?" + values.Encode()
}

func connectSavedTC(t *testing.T, local pairedSavedConsole, target, key string) {
	t.Helper()
	local.call(t, "POST", "/target/connect", []byte(fmt.Sprintf("{\"targetAddress\":%q,\"applicationKey\":%q}", target, key)), savedJSON, 200)
}

type localSavedMCPResult[T any] struct{ Result T }
type localSavedList struct {
	Items []struct {
		EvidenceSources []string
		savedupload.Entry
	}
	Namespaces   []string
	HasMore      bool
	Continuation string
}

func parseLocalMCP[T any](t *testing.T, outcome mcptest.ToolResult) T {
	t.Helper()
	var envelope localSavedMCPResult[T]
	if outcome.IsError || json.Unmarshal(outcome.Structured, &envelope) != nil {
		t.Fatalf("MCP call failed: %s", outcome.Text)
	}
	return envelope.Result
}

func TestConsoleMCPSavedUploadWorkflow(t *testing.T) {
	profile, work, key, root := newSavedMCPProfile(t, "128KiB")
	var instance atomic.Value
	instance.Store(javaInstanceID)
	targetKey := strings.Repeat("a", 32)
	targetServer, _ := savedUploadTarget(t, &instance, targetKey, "default", "alternate")
	local := startPairedSavedConsole(t, profile, work)
	connectSavedTC(t, local, targetServer.URL, targetKey)
	session := consoleSavedMCP(t, local, key)
	mcptest.RequireSavedTraceTools(t, local.ctx, session, "1 MiB")
	call := func(name string, args map[string]any) mcptest.ToolResult {
		t.Helper()
		result, err := session.CallResult(local.ctx, name, args)
		if err != nil {
			t.Fatalf("MCP %s: %v", name, err)
		}
		return result
	}
	list := func(namespace string) localSavedList {
		t.Helper()
		args := map[string]any{"sources": []string{"SAVED_UPLOAD"}}
		if namespace != "" {
			args["namespace"] = namespace
		}
		return parseLocalMCP[localSavedList](t, call("LOOMSPAN_list_traces", args))
	}
	checkFailure := func(outcome mcptest.ToolResult, text string) {
		t.Helper()
		if !outcome.IsError || !strings.Contains(outcome.Text, text) {
			t.Fatalf("expected MCP error %q: %s", text, outcome.Text)
		}
	}
	compareFailures := func(actual mcptest.ToolResult, rest []byte) {
		t.Helper()
		type response struct{ Error map[string]any }
		var httpResponse, mcpResponse response
		if !actual.IsError || json.Unmarshal(rest, &httpResponse) != nil || json.Unmarshal(actual.Structured, &mcpResponse) != nil {
			t.Fatalf("expected matching structured errors: %s", actual.Text)
		}
		if details, ok := mcpResponse.Error["details"].(map[string]any); ok && len(details) == 0 && httpResponse.Error["details"] == nil {
			delete(mcpResponse.Error, "details")
		}
		if !reflect.DeepEqual(httpResponse.Error, mcpResponse.Error) {
			t.Fatalf("MCP diagnostic %v differs from browser diagnostic %v", mcpResponse.Error, httpResponse.Error)
		}
	}
	const ns, id = "alternate", consoleSavedTraceID
	path := "/uploads/" + ns
	item := path + "/" + savedupload.IDForTrace(id)
	selection := consoleTraceSelection(ns, id)
	raw := consoleSavedFixture(t)
	larger := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
	local.call(t, "POST", "/artifacts/import", raw, savedNDJSON, 200, "IMPORTED")
	preview := parseLocalMCP[savedupload.PreviewResult](t, call("import_trace", map[string]any{
		"namespace": ns, "mode": "preview", "traceBase64": base64.StdEncoding.EncodeToString(raw),
	}))
	_, previewBody := local.call(t, "POST", path+"/import?mode=preview", raw, savedNDJSON, 200)
	var expectedPreview savedupload.PreviewResult
	if json.Unmarshal(previewBody, &expectedPreview) != nil || !reflect.DeepEqual(preview, expectedPreview) ||
		preview.TraceID != id || preview.RecordedNamespace != "default" || preview.ProposedDestination != "default" ||
		!slices.Contains(preview.PermittedDestinations, ns) || len(list(ns).Items) != 0 {
		t.Fatal("preview did not report the unchanged recorded facts and permitted choices")
	}
	saved := parseLocalMCP[savedupload.UploadResult](t, call("import_trace", consoleTraceImport(ns, id, larger, false)))
	_, inspected := local.call(t, "POST", item+"/inspect", nil, savedJSON, 200)
	var expected savedupload.UploadResult
	if json.Unmarshal(inspected, &expected) != nil || !reflect.DeepEqual(saved, expected) || saved.Namespace != ns ||
		saved.SizeBytes != int64(len(larger)) || saved.ConfirmedAt.IsZero() || string(saved.Source) != "SAVED_UPLOAD" {
		t.Fatal("local browser and MCP reported different saved copy facts")
	}
	items := list(ns).Items
	if len(items) != 1 || !slices.Equal(items[0].EvidenceSources, []string{"SAVED_UPLOAD"}) ||
		items[0].UploadID != selection["uploadId"] || items[0].Namespace != ns || items[0].SizeBytes != int64(len(larger)) || !items[0].ConfirmedAt.Equal(saved.ConfirmedAt) {
		t.Fatal("MCP did not list the confirmed saved upload")
	}
	transient := call("LOOMSPAN_get_trace", map[string]any{"traceId": id})
	persisted := call("LOOMSPAN_get_trace", selection)
	if transient.IsError || persisted.IsError || strings.Contains(transient.Text, "SAVED_UPLOAD") ||
		!strings.Contains(persisted.Text, "SAVED_UPLOAD") || strings.Contains(string(persisted.Structured), "uploader") {
		t.Fatalf("saved and transient selections were not independent: %s %s", transient.Text, persisted.Text)
	}
	records := maps.Clone(selection)
	records["pageSize"] = 1
	detailed := call("LOOMSPAN_query_trace_records", records)
	if detailed.IsError || !strings.Contains(detailed.Text, "continuation") {
		t.Fatalf("local saved detailed query failed: %s", detailed.Text)
	}
	pageWithContent := parseLocalMCP[struct {
		Items []struct{ Content *struct{ ContentRef string } }
	}](t, call("LOOMSPAN_query_trace_records", selection))
	var contentRef string
	for _, record := range pageWithContent.Items {
		if record.Content != nil && record.Content.ContentRef != "" {
			contentRef = record.Content.ContentRef
			break
		}
	}
	if contentRef == "" {
		t.Fatal("fixture has no selected content")
	}
	content := maps.Clone(selection)
	content["contentRef"] = contentRef
	if selected := call("LOOMSPAN_read_trace_content", content); selected.IsError {
		t.Fatalf("local saved content failed: %s", selected.Text)
	}

	_, duplicate := local.call(t, "POST", localFixtureSavePath(ns, id, false), raw, savedNDJSON, 409)
	compareFailures(call("import_trace", consoleTraceImport(ns, id, raw, false)), duplicate)
	_, listing := local.call(t, "POST", path+"/list", nil, savedJSON, 200)
	mcptest.ReadSavedOriginal(t, local.ctx, session, selection, larger)

	incompatible := bytes.Replace(raw, []byte(release.FrameworkCompatibilityVersion()), []byte("future-local-reader"), 1)
	for _, invalid := range []struct {
		body   []byte
		status int
	}{{[]byte("malformed NDJSON"), 422}, {incompatible, 409}} {
		for _, destination := range []string{ns, "default"} {
			overwrite := destination == ns
			_, body := local.call(t, "POST", localFixtureSavePath(destination, id, overwrite), invalid.body, savedNDJSON, invalid.status)
			compareFailures(call("import_trace", consoleTraceImport(destination, id, invalid.body, overwrite)), body)
		}
	}
	invalid := consoleTraceImport(ns, id, raw, true)
	invalid["traceBase64"] = "bad?"
	checkFailure(call("import_trace", invalid), "base64")
	invalid = consoleTraceImport(ns, id, raw, true)
	delete(invalid, "recordedNamespace")
	checkFailure(call("import_trace", invalid), "recorded namespace")
	invalid["recordedNamespace"] = "wrong"
	checkFailure(call("import_trace", invalid), "INVALID_ARGUMENT")
	tooLarge := mcptest.PadNDJSON(t, raw, (128<<10)+1)
	limit := call("import_trace", consoleTraceImport(ns, id, tooLarge, true))
	for _, fragment := range []string{"LIMIT_EXCEEDED", "raw REST", "browser"} {
		checkFailure(limit, fragment)
	}
	for _, fragment := range []string{"traceImportBytes", "131072"} {
		if !strings.Contains(string(limit.Structured), fragment) {
			t.Fatal("import size error omitted the limit")
		}
	}
	_, after := local.call(t, "POST", path+"/list", nil, savedJSON, 200)
	_, beforeDownload := local.call(t, "GET", item+"/raw", nil, "", 200)
	if !bytes.Equal(after, listing) || !bytes.Equal(beforeDownload, larger) || len(list("default").Items) != 0 {
		t.Fatal("declined or rejected save changed persistent state")
	}
	parseLocalMCP[savedupload.UploadResult](t, call("import_trace", consoleTraceImport(ns, id, raw, true)))
	mcptest.ReadSavedOriginal(t, local.ctx, session, selection, raw)
	local.call(t, "POST", localFixtureSavePath("default", id, false), larger, savedNDJSON, 200)

	local.stop()
	targetServer.Close()
	futureID := "trace-local-future"
	incompatible = bytes.ReplaceAll(incompatible, []byte(id), []byte(futureID))
	writer := savedupload.New(root, traceanalysis.NewServiceForCompatibilityVersion(nil, "future-local-reader"), 0)
	if _, domain := writer.Save(t.Context(), savedupload.SaveRequest{Namespace: ns, Raw: bytes.NewReader(incompatible),
		DeclaredLength: int64(len(incompatible)), ConfirmedAt: time.Now().UTC()}); domain != nil {
		t.Fatal(domain)
	}
	local = startPairedSavedConsole(t, profile, work)
	session = consoleSavedMCP(t, local, key)
	if found := list(""); !slices.Equal(found.Namespaces, []string{"alternate", "default"}) || len(found.Items) != 0 {
		t.Fatalf("offline collection discovery = %+v", found)
	}
	collections := map[string]any{"sources": []string{"SAVED_UPLOAD"}, "pageSize": 1}
	firstCollection := parseLocalMCP[localSavedList](t, call("LOOMSPAN_list_traces", collections))
	if !slices.Equal(firstCollection.Namespaces, []string{"alternate"}) || !firstCollection.HasMore || firstCollection.Continuation == "" {
		t.Fatalf("unexpected first collection page: %+v", firstCollection)
	}
	collections["continuation"] = firstCollection.Continuation
	lastCollection := parseLocalMCP[localSavedList](t, call("LOOMSPAN_list_traces", collections))
	if !slices.Equal(lastCollection.Namespaces, []string{"default"}) || lastCollection.HasMore || lastCollection.Continuation != "" {
		t.Fatalf("unexpected last collection page: %+v", lastCollection)
	}
	checkFailure(call("LOOMSPAN_list_traces", map[string]any{"namespace": ns, "sources": []string{"SAVED_UPLOAD", "IMPORTED"}}), "INVALID_ARGUMENT")
	checkFailure(call("LOOMSPAN_list_traces", map[string]any{"namespace": ns, "sources": []string{"SAVED_UPLOAD"}, "order": "IMPORTED_DESC"}), "INVALID_ARGUMENT")
	paged := map[string]any{"namespace": ns, "sources": []string{"SAVED_UPLOAD"}, "pageSize": 1}
	page := parseLocalMCP[localSavedList](t, call("LOOMSPAN_list_traces", paged))
	if len(page.Items) != 1 || page.Items[0].UploadID != savedupload.IDForTrace(futureID) || !page.HasMore || page.Continuation == "" {
		t.Fatalf("unexpected first page: %+v", page)
	}
	paged["continuation"] = page.Continuation
	next := parseLocalMCP[localSavedList](t, call("LOOMSPAN_list_traces", paged))
	if len(next.Items) != 1 || next.Items[0].UploadID != selection["uploadId"] || next.HasMore || next.Continuation != "" {
		t.Fatalf("unexpected second page: %+v", next)
	}
	paged["namespace"] = "default"
	checkFailure(call("LOOMSPAN_list_traces", paged), "INVALID_CURSOR")
	future := consoleTraceSelection(ns, futureID)
	inspection := call("LOOMSPAN_get_trace", future)
	checkFailure(inspection, "INCOMPATIBLE_ARTIFACT")
	_, incompatibleBrowser := local.call(t, "POST", path+"/"+savedupload.IDForTrace(futureID)+"/inspect", nil, savedJSON, 409)
	compareFailures(inspection, incompatibleBrowser)
	for _, version := range []string{release.FrameworkCompatibilityVersion(), "future-local-reader"} {
		if !strings.Contains(string(inspection.Structured), version) {
			t.Fatalf("offline inspection omitted compatibility version %q", version)
		}
	}
	checkFailure(call("LOOMSPAN_read_trace_artifact", consoleTraceSelection("default", futureID)), "NOT_FOUND")
	if regular := call("LOOMSPAN_get_trace", selection); regular.IsError {
		t.Fatalf("ordinary offline inspection failed: %s", regular.Text)
	}
	mcptest.ReadSavedOriginal(t, local.ctx, session, future, incompatible)
	mcptest.ReadSavedOriginal(t, local.ctx, session, selection, raw)
	for _, overwrite := range []bool{false, true} {
		checkFailure(call("import_trace", consoleTraceImport(ns, id, raw, overwrite)), "TARGET_UNAVAILABLE")
	}
	for _, selection := range []map[string]any{future, selection} {
		if removal := call("delete_saved_upload", selection); removal.IsError {
			t.Fatal(removal.Text)
		}
	}
	if len(list(ns).Items) != 0 {
		t.Fatal("offline deletion left the saved copies")
	}
	mcptest.ReadSavedOriginal(t, local.ctx, session, consoleTraceSelection("default", id), larger)
}

func TestConsoleMCPSavedUploadTransportLimit(t *testing.T) {
	profile, work, key, _ := newSavedMCPProfile(t, "2MiB")
	var instance atomic.Value
	instance.Store(javaInstanceID)
	targetKey := strings.Repeat("a", 32)
	target, _ := savedUploadTarget(t, &instance, targetKey, "default")
	local := startPairedSavedConsole(t, profile, work)
	connectSavedTC(t, local, target.URL, targetKey)
	const ns, id = "default", "trace-local-transport-size"
	raw := bytes.ReplaceAll(consoleSavedFixture(t), []byte(consoleSavedTraceID), []byte(id))
	raw = mcptest.PadNDJSON(t, raw, (768<<10)+1024)
	args := consoleTraceImport(ns, id, raw, false)
	encoded, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "import_trace", "arguments": args}})
	if err != nil || len(encoded) <= 1<<20 || len(raw) >= 2<<20 {
		t.Fatal("test file does not cross only the encoded transport limit")
	}
	request := func(body io.Reader) {
		t.Helper()
		req, err := http.NewRequestWithContext(local.ctx, "POST", local.origin+"/mcp", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("MCP-Protocol-Version", "2025-11-25")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversized local MCP import returned %d", response.StatusCode)
		}
	}
	request(bytes.NewReader(encoded))
	request(io.LimitReader(bytes.NewReader(encoded), int64(len(encoded))))
	local.call(t, "POST", "/uploads/default/list", nil, savedJSON, 200, "\"uploads\":[]")
	local.call(t, "POST", localFixtureSavePath(ns, id, false), raw, savedNDJSON, 200, "\"sizeBytes\":"+strconv.Itoa(len(raw)))
	_, downloaded := local.call(t, "GET", "/uploads/"+ns+"/"+savedupload.IDForTrace(id)+"/raw", nil, "", 200)
	if !bytes.Equal(downloaded, raw) {
		t.Fatal("browser raw transfer did not preserve the bytes")
	}
}
