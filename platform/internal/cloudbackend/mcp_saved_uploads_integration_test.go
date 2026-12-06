package cloudbackend

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

func startSavedMCPFixture(t *testing.T, root string) reviewedPackFixture {
	t.Helper()
	return startReviewedPackFixtureWithStartup(t, "mcp_saved_uploads", func() string { return "[]" }, nil,
		StartupDependencies{ManualUploadsRoot: root, Wait: noSavedFixtureReload}, slog.New(slog.DiscardHandler))
}

func cloudSavedSelection(namespace, traceID string) mcpArgs {
	return mcpArgs{"applicationId": namespace, "source": "SAVED_UPLOAD", "uploadId": savedupload.IDForTrace(traceID)}
}

func cloudSavedList(namespace string) mcpArgs {
	return mcpArgs{"applicationId": namespace, "sources": []string{"SAVED_UPLOAD"}}
}

func cloudTraceImport(namespace, traceID string, raw []byte, overwrite bool) mcpArgs {
	return mcpArgs{"applicationId": namespace, "mode": "save", "traceId": traceID, "recordedNamespace": "default",
		"traceBase64": base64.StdEncoding.EncodeToString(raw), "overwrite": overwrite}
}

type savedMCPEnvelope[T any] struct {
	Result T
	Error  *struct {
		Code    string
		Message string
	}
}

type savedMCPListItem struct {
	ApplicationID   string
	EvidenceSources []string
	savedupload.Entry
}

func verifyCloudTraceFailure(t *testing.T, actual mcptest.ToolResult, rest publishHTTPResult) {
	t.Helper()
	var httpOutcome, toolOutcome map[string]any
	if json.Unmarshal(rest.body, &httpOutcome) != nil || json.Unmarshal(actual.Structured, &toolOutcome) != nil || !actual.IsError {
		t.Fatalf("expected structured REST and MCP failures: REST status=%d MCP text=%q", rest.status, actual.Text)
	}
	if nested, ok := toolOutcome["error"].(map[string]any); ok {
		toolOutcome = nested
	}
	if details, ok := toolOutcome["details"].(map[string]any); ok && len(details) == 0 {
		delete(toolOutcome, "details")
	}
	if !reflect.DeepEqual(toolOutcome, httpOutcome) {
		t.Fatalf("MCP outcome %v differs from REST outcome %v", toolOutcome, httpOutcome)
	}
}

func TestCloudMCPSavedUploadWorkflow(t *testing.T) {
	root := t.TempDir()
	fixture := startSavedMCPFixture(t, root)
	setFixtureMember(t, fixture, fixtureMemberEmail, ManagerRole)
	manager := fixture.issuer.bearer(t, fixtureMemberEmail)
	other := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "mcp-other")
	membershipCall(t, fixture.ctx, fixture.base, other, fixture.owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	session := fixtureMCP(t, fixture, fixtureMemberEmail)
	mcptest.RequireSavedTraceTools(t, fixture.ctx, session, "32 MiB")
	call := func(name string, args mcpArgs) mcptest.ToolResult {
		t.Helper()
		return mcpTool(t, fixture, session, name, args)
	}
	rest := func(method, namespace, suffix string, data []byte) publishHTTPResult {
		return sendSavedCloud(fixture.ctx, fixture.base, method, namespace, suffix, manager, bytes.NewReader(data))
	}
	ns, id := fixture.namespace, savedFixtureTraceID
	selection, item := cloudSavedSelection(ns, id), "/"+savedupload.IDForTrace(id)
	raw := savedUploadFixtureBytes(t)
	larger := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
	preview := mcpDecode[savedupload.PreviewResult](t, call("import_trace", mcpArgs{"applicationId": ns, "mode": "preview", "traceBase64": base64.StdEncoding.EncodeToString(raw)}))
	restPreview := rest("POST", ns, "?mode=preview", raw)
	restPreview.want(t, 200)
	var expectedPreview savedupload.PreviewResult
	if json.Unmarshal(restPreview.body, &expectedPreview) != nil || !reflect.DeepEqual(preview, expectedPreview) ||
		preview.TraceID != id || preview.RecordedNamespace != "default" || preview.ProposedDestination != ns ||
		!slices.Contains(preview.PermittedDestinations, other) {
		t.Fatal("preview did not return the recorded facts and permitted destinations")
	}
	type list struct{ Items []savedMCPListItem }
	readList := func(namespace string) []savedMCPListItem {
		return mcpDecode[savedMCPEnvelope[list]](t, call("LOOMSPAN_list_traces", cloudSavedList(namespace))).Result.Items
	}
	if len(readList(ns)) != 0 || len(readList(other)) != 0 {
		t.Fatal("preview created a saved copy")
	}
	saved := mcpDecode[savedupload.UploadResult](t, call("import_trace", cloudTraceImport(ns, id, larger, false)))
	savedREST := rest("GET", ns, item, nil)
	savedREST.want(t, 200)
	var expected savedupload.UploadResult
	if json.Unmarshal(savedREST.body, &expected) != nil || !reflect.DeepEqual(saved, expected) ||
		saved.TraceID != id || string(saved.Source) != "SAVED_UPLOAD" || saved.Namespace != ns ||
		saved.SizeBytes != int64(len(larger)) || saved.ConfirmedAt.IsZero() {
		t.Fatal("MCP and REST did not report the same confirmed copy")
	}
	listed := call("LOOMSPAN_list_traces", cloudSavedList(ns))
	entries := mcpDecode[savedMCPEnvelope[list]](t, listed).Result.Items
	if len(entries) != 1 || entries[0].ApplicationID != ns || !slices.Equal(entries[0].EvidenceSources, []string{"SAVED_UPLOAD"}) ||
		entries[0].UploadID != selection["uploadId"] || entries[0].SizeBytes != saved.SizeBytes || !entries[0].ConfirmedAt.Equal(saved.ConfirmedAt) ||
		strings.Contains(string(listed.Structured), "uploader") || strings.Contains(string(listed.Structured), fixtureMemberEmail) {
		t.Fatal("saved list did not expose the expected scope and copy facts")
	}
	detail := call("LOOMSPAN_get_trace", selection)
	if detail.IsError || !strings.Contains(detail.Text, `"recordCount":`) || !strings.Contains(detail.Text, `"source":"SAVED_UPLOAD"`) ||
		!strings.Contains(detail.Text, `"sizeBytes":`+strconv.Itoa(len(larger))) {
		t.Fatalf("saved analysis did not match selected copy: %s", detail.Text)
	}
	records := call("LOOMSPAN_query_trace_records", selection)
	recordPage := mcpDecode[savedRecordPage](t, records)
	var contentRef string
	for _, record := range recordPage.Result.Items {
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
	if read := call("LOOMSPAN_read_trace_content", content); read.IsError || !strings.Contains(read.Text, `"actualStart":0`) {
		t.Fatalf("selected content failed: %s", read.Text)
	}
	duplicate := rest("POST", ns, savedConfirmation(ns, "default", id, false), raw)
	duplicate.want(t, 409, "ARTIFACT_ALREADY_EXISTS")
	verifyCloudTraceFailure(t, call("import_trace", cloudTraceImport(ns, id, raw, false)), duplicate)
	listing := rest("GET", ns, "", nil).body
	mcptest.ReadSavedOriginal(t, fixture.ctx, session, selection, larger)

	future := "next-reader-for-mcp"
	incompatible := bytes.Replace(raw, []byte(release.FrameworkCompatibilityVersion()), []byte(future), 1)
	for _, invalid := range [][]byte{[]byte("malformed NDJSON"), incompatible} {
		for _, namespace := range []string{ns, other} {
			overwrite := namespace == ns
			httpFailure := rest("POST", namespace, savedConfirmation(namespace, "default", id, overwrite), invalid)
			verifyCloudTraceFailure(t, call("import_trace", cloudTraceImport(namespace, id, invalid, overwrite)), httpFailure)
		}
	}
	changed := cloudTraceImport(ns, id, raw, true)
	changed["traceBase64"] = "bad?"
	mcpExpectError(t, call("import_trace", changed), "base64")
	changed = cloudTraceImport(ns, id, raw, true)
	delete(changed, "recordedNamespace")
	mcpExpectError(t, call("import_trace", changed), "recorded namespace")
	changed["recordedNamespace"] = "wrong"
	mcpExpectError(t, call("import_trace", changed), "INVALID_ARGUMENT")
	if !bytes.Equal(rest("GET", ns, "", nil).body, listing) || !bytes.Equal(rest("GET", ns, item+"/raw", nil).body, larger) || len(readList(other)) != 0 {
		t.Fatal("duplicate or invalid save changed persistent state")
	}

	updated := mcpDecode[savedupload.UploadResult](t, call("import_trace", cloudTraceImport(ns, id, raw, true)))
	if updated.SizeBytes != int64(len(raw)) || updated.ConfirmedAt.Before(saved.ConfirmedAt) {
		t.Fatal("confirmed overwrite did not replace the metadata")
	}
	mcptest.ReadSavedOriginal(t, fixture.ctx, session, selection, raw)
	rest("POST", other, savedConfirmation(other, "default", id, false), larger).want(t, 200)
	if removed := call("delete_saved_upload", selection); removed.IsError {
		t.Fatal(removed.Text)
	}
	rest("GET", ns, item, nil).want(t, 404)
	if len(readList(ns)) != 0 || !bytes.Equal(rest("GET", other, item+"/raw", nil).body, larger) {
		t.Fatal("MCP removal changed the wrong collection")
	}
	incompatibleID := "trace-saved-future"
	incompatible = bytes.ReplaceAll(incompatible, []byte(id), []byte(incompatibleID))
	store := savedupload.New(root, traceanalysis.NewServiceForCompatibilityVersion(nil, future), 0)
	if _, domain := store.Save(fixture.ctx, savedupload.SaveRequest{
		Namespace: ns, Raw: bytes.NewReader(incompatible), DeclaredLength: int64(len(incompatible)), ConfirmedAt: time.Now().UTC(),
	}); domain != nil {
		t.Fatal(domain)
	}
	incompatibleSelection := cloudSavedSelection(ns, incompatibleID)
	if entries := readList(ns); len(entries) != 1 || entries[0].UploadID != savedupload.IDForTrace(incompatibleID) {
		t.Fatal("incompatible copy disappeared from the list")
	}
	incompatibleREST := rest("GET", ns, "/"+savedupload.IDForTrace(incompatibleID), nil)
	incompatibleREST.want(t, 409, release.FrameworkCompatibilityVersion(), future)
	verifyCloudTraceFailure(t, call("LOOMSPAN_get_trace", incompatibleSelection), incompatibleREST)
	mcptest.ReadSavedOriginal(t, fixture.ctx, session, incompatibleSelection, incompatible)
	if removed := call("delete_saved_upload", incompatibleSelection); removed.IsError || len(readList(ns)) != 0 {
		t.Fatalf("incompatible copy was not deleted: %s", removed.Text)
	}
}

type savedRecordPage = savedMCPEnvelope[struct {
	Items []struct{ Content *struct{ ContentRef string } }
}]

func TestCloudMCPSavedUploadAccess(t *testing.T) {
	fixture := startSavedMCPFixture(t, t.TempDir())
	ns, id := fixture.namespace, savedFixtureTraceID
	other := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "mcp-other")
	setFixtureMember(t, fixture, fixtureMemberEmail, ManagerRole)
	setFixtureMember(t, fixture, fixtureCallerEmail, CallerRole)
	for _, email := range []string{fixtureMemberEmail, "other@example.test"} {
		membershipCall(t, fixture.ctx, fixture.base, other, fixture.owner, http.MethodPut, "/members", memberBody(email, ManagerRole)).want(t, 204)
	}
	owner := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	manager := fixtureMCP(t, fixture, fixtureMemberEmail)
	raw := savedUploadFixtureBytes(t)
	otherRaw := bytes.ReplaceAll(raw, []byte("test-entry"), []byte("next-entry"))
	for destination, original := range map[string][]byte{ns: raw, other: otherRaw} {
		mcpDecode[savedupload.UploadResult](t, mcpTool(t, fixture, owner, "import_trace", cloudTraceImport(destination, id, original, false)))
	}
	args := cloudSavedSelection(ns, id)
	rawArgs := maps.Clone(args)
	rawArgs["maxBytes"] = 701
	type continuation struct{ Continuation string }
	start := mcpDecode[savedMCPEnvelope[continuation]](t, mcpTool(t, fixture, manager, "LOOMSPAN_read_trace_artifact", rawArgs)).Result
	if start.Continuation == "" {
		t.Fatal("range did not supply a continuation")
	}
	rawArgs["continuation"] = start.Continuation
	query := maps.Clone(args)
	query["pageSize"] = 1
	page := mcpDecode[savedMCPEnvelope[continuation]](t, mcpTool(t, fixture, manager, "LOOMSPAN_query_trace_records", query)).Result
	if page.Continuation == "" {
		t.Fatal("inspection did not supply a continuation")
	}
	query["continuation"] = page.Continuation
	mcpDecode[savedMCPEnvelope[continuation]](t, mcpTool(t, fixture, manager, "LOOMSPAN_query_trace_records", query))
	wrong := maps.Clone(rawArgs)
	wrong["applicationId"] = other
	mcpExpectError(t, mcpTool(t, fixture, manager, "LOOMSPAN_read_trace_artifact", wrong), "INVALID_CURSOR")
	mcptest.ReadSavedOriginal(t, fixture.ctx, manager, cloudSavedSelection(other, id), otherRaw)
	denied := func(session *mcptest.Session, reason string) {
		t.Helper()
		for _, operation := range []struct {
			name string
			args mcpArgs
		}{
			{"LOOMSPAN_list_traces", cloudSavedList(ns)},
			{"LOOMSPAN_get_trace", args},
			{"LOOMSPAN_query_trace_records", query},
			{"LOOMSPAN_read_trace_artifact", rawArgs},
			{"delete_saved_upload", args},
			{"import_trace", cloudTraceImport(ns, id, raw, true)},
			{"import_trace", mcpArgs{"applicationId": ns, "mode": "preview", "traceBase64": "bad?"}},
		} {
			outcome := mcpTool(t, fixture, session, operation.name, operation.args)
			mcpExpectError(t, outcome, reason)
			for _, leaked := range []string{id, "sizeBytes", "actualStart", "confirmedAt"} {
				if strings.Contains(outcome.Text, leaked) || strings.Contains(string(outcome.Structured), leaked) {
					t.Fatalf("denied %s exposed saved evidence", operation.name)
				}
			}
		}
	}
	denied(fixtureMCP(t, fixture, "other@example.test"), "Application not found.")
	denied(fixtureMCP(t, fixture, fixtureCallerEmail), "You do not have permission")
	setFixtureMember(t, fixture, fixtureMemberEmail, CallerRole)
	denied(manager, "You do not have permission")
	mcptest.ReadSavedOriginal(t, fixture.ctx, owner, args, raw)
}

func TestCloudMCPSavedUploadQuota(t *testing.T) {
	fixture := startSavedMCPFixture(t, t.TempDir())
	session := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	ns, id := fixture.namespace, savedFixtureTraceID
	raw := savedUploadFixtureBytes(t)
	larger := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
	quota := func(limit int64, overrides string) {
		t.Helper()
		next := *fixture.backend.runtime.Load()
		next.Reloadable = savedUploadQuotas(t, limit, overrides)
		fixture.backend.runtime.Store(&next)
	}
	compareDenied := func(data []byte, overwrite bool, status int, code string, expected manualUploadQuotaError) {
		t.Helper()
		rest := sendSavedCloud(fixture.ctx, fixture.base, "POST", ns, savedConfirmation(ns, "default", id, overwrite), fixture.owner, bytes.NewReader(data))
		rest.want(t, status, code)
		actual := mcpTool(t, fixture, session, "import_trace", cloudTraceImport(ns, id, data, overwrite))
		verifyCloudTraceFailure(t, actual, rest)
		if status == 409 {
			var measure manualUploadQuotaError
			if json.Unmarshal(actual.Structured, &measure) != nil || measure != expected {
				t.Fatalf("quota fields = %+v, want %+v", measure, expected)
			}
		}
	}
	quota(0, "")
	compareDenied(raw, false, 409, "manual_upload_quota_exceeded", manualUploadQuotaError{0, 0, uint64(len(raw))})
	sendSavedCloud(fixture.ctx, fixture.base, "GET", ns, "/"+savedupload.IDForTrace(id), fixture.owner, nil).want(t, 404)
	quota(int64(len(raw)), "")
	mcpDecode[savedupload.UploadResult](t, mcpTool(t, fixture, session, "import_trace", cloudTraceImport(ns, id, raw, false)))
	list := func() []byte {
		return sendSavedCloud(fixture.ctx, fixture.base, "GET", ns, "", fixture.owner, nil).body
	}
	originalList := list()
	compareDenied(larger, true, 409, "manual_upload_quota_exceeded", manualUploadQuotaError{int64(len(raw)), int64(len(raw)), uint64(len(larger) - len(raw))})
	quota(int64(len(larger)), "  application-overrides:\n    "+ns+": {manual-upload-bytes: -1}\n")
	mcpDecode[savedupload.PreviewResult](t, mcpTool(t, fixture, session, "import_trace", mcpArgs{"applicationId": ns, "mode": "preview", "traceBase64": base64.StdEncoding.EncodeToString(raw)}))
	compareDenied(larger, true, 503, "LOCAL_STORAGE_UNAVAILABLE", manualUploadQuotaError{})
	compareDenied(raw, false, 503, "LOCAL_STORAGE_UNAVAILABLE", manualUploadQuotaError{})
	if !bytes.Equal(originalList, list()) {
		t.Fatal("quota rejection changed the saved metadata")
	}
	selection := cloudSavedSelection(ns, id)
	mcptest.ReadSavedOriginal(t, fixture.ctx, session, selection, raw)
	other := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "quota-other")
	mcpDecode[savedupload.UploadResult](t, mcpTool(t, fixture, session, "import_trace", cloudTraceImport(other, id, raw, false)))
	if outcome := mcpTool(t, fixture, session, "delete_saved_upload", selection); outcome.IsError {
		t.Fatal(outcome.Text)
	}
}

func TestCloudMCPSavedUploadTransportLimit(t *testing.T) {
	fixture := startSavedMCPFixture(t, t.TempDir())
	ns := fixture.namespace
	const id = "trace-cloud-transport-size"
	data, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "traces", "canonical-concurrent-contract.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	raw := bytes.ReplaceAll(data, []byte("canonical-concurrent-contract"), []byte("cloud-transport-size"))
	raw = bytes.Replace(raw, []byte("1.0.0-beta.10-SNAPSHOT"), []byte(release.FrameworkCompatibilityVersion()), 1)
	raw = mcptest.PadNDJSON(t, raw, (24<<20)+1024)
	next := *fixture.backend.runtime.Load()
	next.Reloadable = savedUploadQuotas(t, 32<<20, "")
	fixture.backend.runtime.Store(&next)
	args := cloudTraceImport(ns, id, raw, false)
	encoded, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "import_trace", "arguments": args}})
	if err != nil || len(encoded) <= fullCloudMCPBodyLimit || len(raw) >= 32<<20 {
		t.Fatal("test file does not cross only the encoded transport limit")
	}
	claims := fixture.issuer.claims(testissuer.OwnerEmail)
	claims["aud"] = fixtureCloudOrigin + mcpPath
	request, err := http.NewRequestWithContext(fixture.ctx, "POST", fixture.base+mcpPath, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", signREST(t, fixture.issuer.key, claims))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", "2025-11-25")
	answer := reviewedPublicationResponse(sendStage(http.DefaultClient, request))
	answer.want(t, http.StatusRequestEntityTooLarge)
	sendSavedCloud(fixture.ctx, fixture.base, "GET", ns, "/"+savedupload.IDForTrace(id), fixture.owner, nil).want(t, 404)
	sendSavedCloud(fixture.ctx, fixture.base, "POST", ns, savedConfirmation(ns, "default", id, false), fixture.owner, bytes.NewReader(raw)).want(t, 200, `"sizeBytes":`+strconv.Itoa(len(raw)))
	download := sendSavedCloud(fixture.ctx, fixture.base, "GET", ns, "/"+savedupload.IDForTrace(id)+"/raw", fixture.owner, nil)
	download.want(t, 200)
	if !bytes.Equal(download.body, raw) {
		t.Fatal("raw REST transfer did not preserve the bytes")
	}
}
