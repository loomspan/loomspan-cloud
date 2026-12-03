package cloudbackend

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
)

func retainedREST(ctx context.Context, base, bearer, namespace, suffix, method, body string) publishHTTPResult {
	req, err := http.NewRequestWithContext(ctx, method, base+createApplicationPath+"/"+namespace+"/runs"+suffix, strings.NewReader(body))
	if err != nil {
		return publishHTTPResult{err: err}
	}
	req.Header.Set("Authorization", bearer)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return reviewedPublicationResponse(sendStage(http.DefaultClient, req))
}

func TestPostgresRetainedRunPublicReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	pg := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "retained_run_public")
	backend, issuer := New(), newRESTIssuer(t)
	root := t.TempDir()
	const ns = "u1-retained-public"
	ids := []string{retainedTestID(91), retainedTestID(92)}
	traces := map[string]string{ids[0]: retainedTestID(101), ids[1]: retainedTestID(102)}
	raw := make(map[string][]byte)
	paths := make(map[string]string)
	for _, id := range ids {
		raw[id] = retainedFixtureBytes(t, ns, id, traces[id])
		paths[id] = retainedTestWrite(t, root, ns, retainedTestFilename(id, traces[id]), string(raw[id]))
	}
	firstCandidate, resume, ticks := make(chan string, 1), make(chan struct{}), make(chan time.Time, 1)
	var first sync.Once
	var readFailure atomic.Bool
	var pausedSources atomic.Pointer[map[string]*retainedSourcePause]
	ready, stop := serveFixture(t, ctx, backend, pg, StartupDependencies{
		IssuerTransport: issuer.server.Client().Transport, EngineTraceRoot: root, PackRoot: t.TempDir(), ManualUploadsRoot: t.TempDir(),
		retainedTicks: ticks,
		retainedAfterCandidate: func(ctx context.Context, namespace, filename string) {
			if namespace == ns {
				first.Do(func() {
					firstCandidate <- strings.SplitN(filename, ".", 2)[0]
					waitSignal(ctx, resume)
				})
			}
		},
		retainedWrapOriginal: func(file *os.File) retainedReader {
			if readFailure.Load() {
				return &lateRetainedReadFailure{File: file, remaining: 85}
			}
			if pauses := pausedSources.Load(); pauses != nil {
				if pause := (*pauses)[filepath.Base(file.Name())]; pause != nil {
					return &pausedRetainedOriginal{File: file, pause: pause}
				}
			}
			return file
		},
	}, slog.New(slog.DiscardHandler), issuer.url)
	defer stop()
	waitForStatus(t, ctx, ready, 200)
	base, owner := strings.TrimSuffix(ready, ReadinessPath), issuer.bearer(t, "Owner@Example.com")
	if got := createStageApplication(t, ctx, base, owner, "retained-public"); got != ns {
		t.Fatalf("fixture namespace = %q, want %q", got, ns)
	}
	manager := issuer.bearer(t, fixtureMemberEmail)
	caller := issuer.bearer(t, fixtureCallerEmail)
	const controlEmail = "control-manager@example.test"
	control := issuer.bearer(t, controlEmail)
	membershipCall(t, ctx, base, ns, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	membershipCall(t, ctx, base, ns, owner, http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, 204)
	membershipCall(t, ctx, base, ns, owner, http.MethodPut, "/members", memberBody(controlEmail, ManagerRole)).want(t, 204)
	other := createStageApplication(t, ctx, base, owner, "retained-other")
	const outsiderEmail = "other-manager@example.test"
	membershipCall(t, ctx, base, other, owner, http.MethodPut, "/members", memberBody(outsiderEmail, ManagerRole)).want(t, 204)
	membershipCall(t, ctx, base, other, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	session := receiveRetainedCandidate(t, ctx, firstCandidate)
	pending := ids[0]
	if pending == session {
		pending = ids[1]
	}
	trace, suffix := traces[session], "/"+session
	index := backend.proxy.retained.Load()
	mcp := fixtureMCP(t, reviewedPackFixture{ctx: ctx, base: base, issuer: issuer}, fixtureMemberEmail)
	call := retainedMCPCall(t, ctx, mcp)
	list := mcpArgs{"applicationId": ns, "sources": []string{"RETAINED_RUN"}}
	lookup := maps.Clone(list)
	lookup["sessionId"] = session
	open := mcpArgs{"applicationId": ns, "source": "RETAINED_RUN", "traceId": trace}
	read := func(bearer, app, suffix string) publishHTTPResult {
		return retainedREST(ctx, base, bearer, app, suffix, http.MethodGet, "")
	}
	checkExact := func(id string) {
		t.Helper()
		verifyRetainedDetail(t, read(manager, ns, "/"+id), ns, id, traces[id])
		lookup["sessionId"] = id
		value := mcpDecode[savedMCPEnvelope[retainedMCPList]](t, call("LOOMSPAN_list_traces", lookup)).Result
		if len(value.Items) != 1 || value.Items[0].TraceID != traces[id] || value.Items[0].SessionID != id {
			t.Fatalf("lookup did not return selected run: %+v", value)
		}
	}
	read("", ns, suffix).want(t, 401)
	read(caller, ns, "/"+pending).want(t, 403)
	read(issuer.bearer(t, outsiderEmail), ns, suffix).want(t, 404, "Application not found.")
	read(manager, ns, "").want(t, 200, `"loading":true`, session)
	listed := mcpDecode[savedMCPEnvelope[retainedMCPList]](t, call("LOOMSPAN_list_traces", list)).Result
	if !listed.Loading || len(listed.Items) != 1 || listed.Items[0].SessionID != session {
		t.Fatalf("initial collection returned %+v", listed)
	}
	checkExact(session)
	lookup["sessionId"] = pending
	pendingREST := read(manager, ns, "/"+pending)
	pendingREST.want(t, 503, "RUN_HISTORY_LOADING", "Run history is still loading. Try again shortly.")
	verifyCloudTraceFailure(t, call("LOOMSPAN_list_traces", lookup), pendingREST)
	close(resume)
	waitRetainedLookup(t, index, ns, retainedTestID(999), retainedAbsent)
	read(manager, ns, "").want(t, 200, `"loading":false`, session, pending)
	checkExact(pending)
	lookup["sessionId"] = retainedTestID(999)
	missing := read(manager, ns, "/"+retainedTestID(999))
	missing.want(t, 404, "No retained trace found for this session.")
	verifyCloudTraceFailure(t, call("LOOMSPAN_list_traces", lookup), missing)
	read(manager, other, suffix).want(t, 404, "No retained trace found for this session.")
	verifyRetainedDetail(t, read(owner, ns, suffix), ns, session, trace)

	requireRetainedMCPSuccess(t, call("LOOMSPAN_get_trace", open))
	for _, op := range []string{"frames", "records"} {
		path := suffix + "/analysis/" + op
		retainedREST(ctx, base, manager, ns, path, http.MethodPost, `{"source":"RETAINED_RUN","traceId":"`+trace+`","pageSize":1}`).want(t, 200, `"source":"RETAINED_RUN"`)
		retainedREST(ctx, base, manager, ns, path, http.MethodPost, `{"traceId":"`+traces[pending]+`"}`).want(t, 400)
	}
	recordArgs := maps.Clone(open)
	recordArgs["pageSize"] = 1
	page := mcpDecode[savedMCPEnvelope[retainedMCPRecords]](t, call("LOOMSPAN_query_trace_records", recordArgs)).Result
	if page.Continuation == "" || len(page.Items) != 1 || page.Items[0].Content == nil || page.Items[0].Content.ContentRef == "" {
		t.Fatalf("detailed records omitted a cursor or content reference: %+v", page)
	}
	recordArgs["continuation"] = page.Continuation
	requireRetainedMCPSuccess(t, call("LOOMSPAN_query_trace_records", recordArgs))
	contentArgs := maps.Clone(open)
	contentArgs["contentRef"] = page.Items[0].Content.ContentRef
	requireRetainedMCPSuccess(t, call("LOOMSPAN_read_trace_content", contentArgs))
	list["pageSize"] = 1
	listed = mcpDecode[savedMCPEnvelope[retainedMCPList]](t, call("LOOMSPAN_list_traces", list)).Result
	if listed.Continuation == "" {
		t.Fatal("retained collection omitted its continuation")
	}
	list["continuation"] = listed.Continuation
	requireRetainedMCPSuccess(t, call("LOOMSPAN_list_traces", list))
	original := read(manager, ns, suffix+"/raw")
	original.want(t, 200)
	if !bytes.Equal(original.body, raw[session]) {
		t.Fatal("retained attachment changed the original bytes")
	}
	verifyRetainedAttachments(t, ctx, base, manager, ns, session, pending, traces, raw,
		stateOf(t, backend).savedAnalysis.workspace.Transient, &pausedSources)
	rawArgs := maps.Clone(open)
	rawArgs["maxBytes"] = 113
	retainedCursor := verifyRetainedRanges(t, call, rawArgs, session, raw[session])

	saved := bytes.ReplaceAll(raw[session], []byte("\n"), []byte("\r\n"))
	sendSavedCloud(ctx, base, http.MethodPost, ns, savedConfirmation(ns, ns, trace, false), manager, bytes.NewReader(saved)).want(t, 200)
	savedSelection := cloudSavedSelection(ns, trace)
	mcptest.ReadSavedOriginal(t, ctx, mcp, savedSelection, saved)
	savedSelection["maxBytes"] = 113
	savedPart := mcpDecode[savedMCPEnvelope[retainedMCPRange]](t, call("LOOMSPAN_read_trace_artifact", savedSelection)).Result
	rawArgs["continuation"] = savedPart.Continuation
	savedSelection["continuation"] = retainedCursor
	mcpExpectError(t, call("LOOMSPAN_read_trace_artifact", rawArgs), "INVALID_CURSOR")
	mcpExpectError(t, call("LOOMSPAN_read_trace_artifact", savedSelection), "INVALID_CURSOR")
	rawArgs["continuation"] = retainedCursor

	readFailure.Store(true)
	unreadable := read(manager, ns, suffix)
	unreadable.want(t, 422, "trace_unreadable", "This trace could not be read.")
	verifyCloudTraceFailure(t, call("LOOMSPAN_get_trace", open), unreadable)
	failedRaw := read(manager, ns, suffix+"/raw")
	failedRaw.want(t, 422, "trace_unreadable")
	if count := retainedSpoolCount(t, stateOf(t, backend).savedAnalysis.workspace.Transient); count != 0 {
		t.Fatalf("failed source left %d prepared downloads", count)
	}
	verifyCloudTraceFailure(t, call("LOOMSPAN_read_trace_artifact", rawArgs), failedRaw)
	readFailure.Store(false)
	verifyRetainedDetail(t, read(manager, ns, suffix), ns, session, trace)
	info, err := os.Stat(paths[session])
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Clone(raw[session])
	damaged[bytes.IndexByte(damaged, '\n')+1] = '!'
	if err := os.WriteFile(paths[session], damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(paths[session], info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	unreadable = read(manager, ns, suffix)
	unreadable.want(t, 422, "trace_unreadable")
	verifyCloudTraceFailure(t, call("LOOMSPAN_get_trace", open), unreadable)
	retainedREST(ctx, base, manager, ns, suffix+"/analysis/records", http.MethodPost, `{"source":"RETAINED_RUN"}`).want(t, 422)
	if got := read(manager, ns, suffix+"/raw"); got.status != 200 || !bytes.Equal(got.body, damaged) {
		t.Fatal("readable malformed original was not available unchanged")
	}
	delete(rawArgs, "continuation")
	_ = verifyRetainedRanges(t, call, rawArgs, session, damaged)

	// Hold live continuations for the intact original at the instant of
	// revocation, in addition to the corrupt and stale reads above.
	if err := os.WriteFile(paths[session], raw[session], 0600); err != nil {
		t.Fatal(err)
	}
	requireRetainedMCPSuccess(t, call("LOOMSPAN_get_trace", open))
	delete(recordArgs, "continuation")
	page = mcpDecode[savedMCPEnvelope[retainedMCPRecords]](t, call("LOOMSPAN_query_trace_records", recordArgs)).Result
	if page.Continuation == "" || len(page.Items) != 1 || page.Items[0].Content == nil || page.Items[0].Content.ContentRef == "" {
		t.Fatal("restored analysis omitted a cursor or content reference")
	}
	recordArgs["continuation"] = page.Continuation
	contentArgs["contentRef"] = page.Items[0].Content.ContentRef
	retainedCursor = mcpDecode[savedMCPEnvelope[retainedMCPRange]](t, call("LOOMSPAN_read_trace_artifact", rawArgs)).Result.Continuation
	if retainedCursor == "" {
		t.Fatal("restored original omitted its continuation")
	}
	callerMCP := retainedMCPCall(t, ctx, fixtureMCP(t, reviewedPackFixture{ctx: ctx, base: base, issuer: issuer}, fixtureCallerEmail))
	mcpExpectError(t, callerMCP("LOOMSPAN_query_trace_records", recordArgs), "permission")
	membershipCall(t, ctx, base, ns, owner, http.MethodDelete, "/members?email="+url.QueryEscape(fixtureMemberEmail), "").want(t, 204)
	for _, suffix := range []string{"", suffix, suffix + "/raw"} {
		read(manager, ns, suffix).want(t, 404, "Application not found.")
	}
	retainedREST(ctx, base, manager, ns, suffix+"/analysis/records", http.MethodPost, "invalid JSON").want(t, 404, "Application not found.")
	rawArgs["continuation"] = retainedCursor
	mcpExpectError(t, call("LOOMSPAN_list_traces", list), "Application not found.")
	mcpExpectError(t, call("LOOMSPAN_query_trace_records", recordArgs), "Application not found.")
	mcpExpectError(t, call("LOOMSPAN_read_trace_content", contentArgs), "Application not found.")
	mcpExpectError(t, call("LOOMSPAN_read_trace_artifact", rawArgs), "Application not found.")
	verifyRetainedDetail(t, read(control, ns, "/"+pending), ns, pending, traces[pending])

	sqlExec(t, stateOf(t, backend).DB, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", ns)
	read(control, ns, "").want(t, 409)
	sqlExec(t, stateOf(t, backend).DB, "UPDATE cloud_applications SET lifecycle_state='Active' WHERE namespace=$1", ns)
	if err := os.Remove(paths[pending]); err != nil {
		t.Fatal(err)
	}
	stale := read(control, ns, "/"+pending)
	stale.want(t, 404, "TRACE_NO_LONGER_AVAILABLE", "This trace is no longer available.")
	read(control, ns, "/"+pending+"/raw").want(t, 404, "TRACE_NO_LONGER_AVAILABLE")
	controlMCP := retainedMCPCall(t, ctx, fixtureMCP(t, reviewedPackFixture{ctx: ctx, base: base, issuer: issuer}, controlEmail))
	open["traceId"] = traces[pending]
	verifyCloudTraceFailure(t, controlMCP("LOOMSPAN_get_trace", open), stale)
	verifyCloudTraceFailure(t, controlMCP("LOOMSPAN_read_trace_artifact", open), stale)
	ticks <- time.Now()
	waitRetainedLookup(t, index, ns, pending, retainedAbsent)
	missing = read(control, ns, "/"+pending)
	missing.want(t, 404, "No retained trace found for this session.")
	lookup["sessionId"] = pending
	verifyCloudTraceFailure(t, controlMCP("LOOMSPAN_list_traces", lookup), missing)
	if got := read(control, ns, ""); bytes.Contains(got.body, []byte(pending)) {
		t.Fatal("reconciliation retained removed run")
	}
}

func receiveRetainedCandidate(t *testing.T, ctx context.Context, candidates <-chan string) string {
	t.Helper()
	select {
	case candidate := <-candidates:
		return candidate
	case <-ctx.Done():
		t.Fatal(ctx.Err())
		return ""
	}
}

func verifyRetainedDetail(t *testing.T, result publishHTTPResult, ns, session, trace string) {
	t.Helper()
	result.want(t, 200)
	var detail struct {
		retainedRunView
		Summary struct {
			Source, SessionID, TraceID string
			RecordCount                int
		}
	}
	if json.Unmarshal(result.body, &detail) != nil || detail.ApplicationID != ns || detail.SessionID != session || detail.TraceID != trace ||
		detail.Source != "RETAINED_RUN" || detail.Summary.Source != "RETAINED_RUN" || detail.Summary.TraceID != trace ||
		detail.Summary.SessionID != session || detail.Summary.RecordCount < 2 {
		t.Fatalf("unexpected retained detail: %s", result.body)
	}
}

func retainedMCPCall(t *testing.T, ctx context.Context, session *mcptest.Session) func(string, mcpArgs) mcptest.ToolResult {
	t.Helper()
	return func(name string, args mcpArgs) mcptest.ToolResult {
		t.Helper()
		return mcpTool(t, reviewedPackFixture{ctx: ctx}, session, name, args)
	}
}

func requireRetainedMCPSuccess(t *testing.T, result mcptest.ToolResult) {
	t.Helper()
	if result.IsError {
		t.Fatalf("retained tool failed: %s", result.Text)
	}
}

type retainedMCPList struct {
	Loading      bool
	Continuation string
	Items        []retainedRunView
}

type retainedMCPRecords struct {
	Continuation string
	Items        []struct{ Content *struct{ ContentRef string } }
}

type retainedMCPRange struct {
	Evidence                            struct{ ApplicationID, SessionID, Source, TraceID string }
	ActualStart, ActualEnd, TotalLength int
	Content, Encoding, Continuation     string
	HasMore                             bool
}

func verifyRetainedRanges(t *testing.T, call func(string, mcpArgs) mcptest.ToolResult, selection mcpArgs, session string, original []byte) string {
	t.Helper()
	args := maps.Clone(selection)
	var reconstructed []byte
	var first string
	for len(reconstructed) < len(original) {
		part := mcpDecode[savedMCPEnvelope[retainedMCPRange]](t, call("LOOMSPAN_read_trace_artifact", args)).Result
		data := []byte(part.Content)
		if part.Encoding == "BASE64" {
			var err error
			data, err = base64.StdEncoding.DecodeString(part.Content)
			if err != nil {
				t.Fatal(err)
			}
		}
		if part.Evidence.ApplicationID != args["applicationId"] || part.Evidence.TraceID != args["traceId"] ||
			part.Evidence.Source != "RETAINED_RUN" || part.Evidence.SessionID != session ||
			len(data) == 0 || part.ActualStart != len(reconstructed) || part.ActualEnd != len(reconstructed)+len(data) ||
			part.TotalLength != len(original) || part.HasMore != (part.ActualEnd < len(original)) ||
			part.HasMore != (part.Continuation != "") {
			t.Fatalf("unexpected retained range: %+v", part)
		}
		reconstructed = append(reconstructed, data...)
		args["continuation"] = part.Continuation
		if first == "" {
			first = part.Continuation
		}
	}
	if first == "" || !bytes.Equal(reconstructed, original) {
		t.Fatal("retained MCP ranges did not reproduce the original")
	}
	return first
}

type lateRetainedReadFailure struct {
	*os.File
	remaining int
}

type retainedSourcePause struct {
	reached chan struct{}
	release <-chan struct{}
}

type pausedRetainedOriginal struct {
	*os.File
	pause *retainedSourcePause
	once  sync.Once
}

func (original *pausedRetainedOriginal) Read(p []byte) (int, error) {
	original.once.Do(func() {
		close(original.pause.reached)
		<-original.pause.release
	})
	return original.File.Read(p)
}

func retainedSpoolCount(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "retained-original-") {
			count++
		}
	}
	return count
}

func verifyRetainedAttachments(t *testing.T, ctx context.Context, base, manager, ns, first, second string,
	traces map[string]string, raw map[string][]byte, spoolDir string, paused *atomic.Pointer[map[string]*retainedSourcePause],
) {
	t.Helper()
	left, right := make(chan struct{}), make(chan struct{})
	releaseLeft, releaseRight := sync.OnceFunc(func() { close(left) }), sync.OnceFunc(func() { close(right) })
	defer releaseLeft()
	defer releaseRight()
	pausedFirst, pausedSecond := &retainedSourcePause{make(chan struct{}), left}, &retainedSourcePause{make(chan struct{}), right}
	pauses := map[string]*retainedSourcePause{
		retainedTestFilename(first, traces[first]):   pausedFirst,
		retainedTestFilename(second, traces[second]): pausedSecond,
	}
	paused.Store(&pauses)
	defer paused.Store(nil)
	get := func(ctx context.Context, id string, headers http.Header) stageHTTPResult {
		url := base + createApplicationPath + "/" + ns + "/runs/" + id + "/raw"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return stageHTTPResult{err: err}
		}
		req.Header.Set("Authorization", manager)
		for key, values := range headers {
			req.Header[key] = values
		}
		return sendStage(http.DefaultClient, req)
	}
	for _, headers := range []http.Header{{"Range": {"bytes=0-4"}}, {"If-Match": {"some-etag"}}} {
		if result := get(ctx, first, headers); result.status != 400 {
			t.Fatalf("conditional or HTTP range request status = %d, want 400", result.status)
		}
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	firstResult, secondResult := make(chan stageHTTPResult, 1), make(chan stageHTTPResult, 1)
	go func() { firstResult <- get(cancelCtx, first, nil) }()
	awaitSignal(t, pausedFirst.reached)
	go func() { secondResult <- get(ctx, second, nil) }()
	awaitSignal(t, pausedSecond.reached)
	if count := retainedSpoolCount(t, spoolDir); count != 2 {
		t.Fatalf("concurrent downloads have %d private spools, want 2", count)
	}
	releaseRight()
	select {
	case result := <-secondResult:
		if result.err != nil || result.status != 200 || !bytes.Equal(result.body, raw[second]) ||
			result.header.Get("Content-Length") != strconv.Itoa(len(raw[second])) ||
			result.header.Get("Cache-Control") != "no-store" || result.header.Get("Content-Type") != "application/x-ndjson" ||
			result.header.Get("Content-Disposition") != `attachment; filename="trace.ndjson"` {
			t.Fatalf("concurrent retained attachment did not serve exact bytes and headers: %d, %v", result.status, result.err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	releaseLeft()
	select {
	case result := <-firstResult:
		if result.err == nil {
			t.Fatal("a canceled retained transfer did not cancel the client")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	eventually(t, "prepared downloads are removed after success and canceled source read", func() bool {
		return retainedSpoolCount(t, spoolDir) == 0
	})
}

func (source *lateRetainedReadFailure) Read(p []byte) (int, error) {
	if source.remaining <= 0 {
		return 0, syscall.EIO
	}
	n, err := source.File.Read(p[:min(len(p), source.remaining)])
	source.remaining -= n
	return n, err
}

func retainedFixtureBytes(t *testing.T, namespace, session, trace string) []byte {
	t.Helper()
	source := string(savedUploadFixtureBytes(t))
	return []byte(strings.NewReplacer(
		"session-single-attempt-success", session, savedFixtureTraceID, trace,
		`"default`, `"`+namespace,
	).Replace(source))
}
