package cloudbackend

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
	"github.com/loomspan/loomspan-cloud/platform/internal/workspace"
)

func TestPostgresPhaseFourSignedInvocationWorkflow(t *testing.T) {
	if os.Getenv("LOOMSPAN_TEST_PHASE_FOUR_CHROMIUM") != "1" {
		t.Skip("set LOOMSPAN_TEST_PHASE_FOUR_CHROMIUM=1 to run signed Chromium")
	}
	jar, version := phaseFourPinnedEngine(t)
	var javaLog string
	fixture := startRetentionIntegrationWithBackend(t, "phase_four_invocation", nil, true,
		func(backend *Backend, traceRoot string) {
			javaLog = phaseFourStartEngine(t, t.Context(), backend, jar, version, traceRoot)
		})
	ctx, backend, issuer, base := fixture.ctx, fixture.backend, fixture.issuer, fixture.origin
	owner := phaseFourBrowserBearer(t, issuer, testissuer.OwnerEmail)
	caller := phaseFourBrowserBearer(t, issuer, fixtureCallerEmail)
	manager := phaseFourBrowserBearer(t, issuer, fixtureMemberEmail)
	const companionCaller = "phase-four-companion-caller@example.test"
	public := deletionInterfaces{ctx: ctx, base: base, origin: base, owner: owner, issuer: issuer}
	ownerCompanion := cloudMCPSession(t, base, phaseFourApproveCompanion(t, ctx, base, issuer, owner))

	namespace := phaseFourCreate(t, public, "signed-echo")
	private := phaseFourCreate(t, public, "private-control")
	for email, role := range map[string]ApplicationRole{
		fixtureMemberEmail: ManagerRole, fixtureCallerEmail: CallerRole, companionCaller: CallerRole,
	} {
		membershipCall(t, ctx, base, namespace, owner, http.MethodPut, "/members", memberBody(email, role)).want(t, http.StatusNoContent)
	}
	phaseFourSetTracePolicy(t, public, namespace)
	waitStagePlacement(t, backend)
	stage := mcpDecode[stageResult](t, public.mcp(t, ownerCompanion, "upload_pack", mcpArgs{
		"applicationId": namespace, "zipBase64": base64.StdEncoding.EncodeToString(authoredStageSample(t, namespace)),
	}))
	if stage.RevisionID == "" {
		t.Fatal("approved Owner companion did not stage the echo pack")
	}
	receipt := phaseFourPublish(t, public, backend, namespace, stage.RevisionID)

	callerCompanion := public.connect(t, companionCaller)
	wantDiscovery := applicationDiscovery{namespace, namespace, CallerRole, base + createApplicationPath + "/" + namespace + applicationDocumentationSuffix}
	restDiscovery := decodeIntegrationResponse[applicationDiscoveryResult](t,
		membershipCall(t, ctx, base, "", caller, http.MethodGet, "", ""), http.StatusOK)
	for _, discovery := range [][]applicationDiscovery{restDiscovery.Applications, discoverMCP(t, callerCompanion)} {
		if !slices.Equal(discovery, []applicationDiscovery{wantDiscovery}) {
			t.Fatalf("Caller discovery = %+v, want one shared application %+v", discovery, wantDiscovery)
		}
	}
	document := membershipCall(t, ctx, base, namespace, caller, http.MethodGet, applicationDocumentationSuffix, "")
	openAPI := decodeIntegrationResponse[openAPIDocument](t, document, http.StatusOK)
	if openAPI.PublicationVersion == nil || *openAPI.PublicationVersion != receipt.TargetVersion ||
		openAPI.Paths[createApplicationPath+"/"+namespace+"/invoke"] == nil || !bytes.Contains(document.body, []byte(`"echo"`)) {
		t.Fatal("Caller documentation does not identify the live publication and echo operation")
	}
	mcpDocument := public.mcp(t, callerCompanion, "get_invocation_documentation", mcpArgs{"applicationId": namespace})
	requireRetainedMCPSuccess(t, mcpDocument)
	compareCatalogDocuments(t, document.body, mcpDocument.Structured)

	slower := startMCPCall(ctx, callerCompanion, "invoke_skill", mcpArgs{
		"applicationId": namespace, "skill": "echo", "arguments": mcpArgs{"text": "cancel-caller"},
	})
	eventually(t, "signed MCP Caller entered the Java executor", func() bool {
		log, err := os.ReadFile(javaLog)
		return err == nil && bytes.Contains(log, []byte("MILESTONE_EXECUTOR_STARTED cancel-caller"))
	})
	otherReply := phaseFourInvoke(t, public, namespace, caller, "other-views-off-root")
	other := phaseFourReadInvoke(t, otherReply.body, "other-views-off-root", false)
	selectedReply := awaitMCPCall(t, slower)
	requireRetainedMCPSuccess(t, selectedReply)
	selected := phaseFourReadInvoke(t, selectedReply.Structured, "cancel-caller", false)
	if selected == other {
		t.Fatal("two signed users received the same root session ID")
	}
	index := backend.proxy.retained.Load()
	run := waitRetainedLookup(t, index, namespace, selected, retainedHit)
	otherRun := waitRetainedLookup(t, index, namespace, other, retainedHit)
	if run.traceID == otherRun.traceID || otherRun.StartedAt.Before(run.StartedAt) ||
		!otherRun.StartedAt.Before(run.StartedAt.Add(run.Elapsed)) {
		t.Fatal("retained Java evidence does not establish distinct, overlapping Caller runs")
	}

	membershipCall(t, ctx, base, namespace, manager, http.MethodPut, "/settings/execution-views", `{"executionViewsEnabled":true}`).want(t, http.StatusNoContent)
	viewReply := phaseFourInvoke(t, public, namespace, caller, "caller-view-enabled")
	viewRoot := phaseFourReadInvoke(t, viewReply.body, "caller-view-enabled", true)
	if viewRoot == selected || viewRoot == other {
		t.Fatal("view-enabled invocation reused a prior root")
	}
	viewRun := waitRetainedLookup(t, index, namespace, viewRoot, retainedHit)
	history := decodeIntegrationResponse[invocationHistoryPage](t,
		membershipCall(t, ctx, base, namespace, manager, http.MethodGet, "/invocation-history", ""), http.StatusOK)
	if len(history.Entries) != 3 {
		t.Fatalf("expected three invocation history entries, got %d", len(history.Entries))
	}
	for i, want := range []struct {
		email     string
		transport invocationInterface
	}{{fixtureCallerEmail, invocationREST}, {fixtureCallerEmail, invocationREST}, {companionCaller, invocationMCP}} {
		got := history.Entries[i]
		if got.Email != want.email || got.Interface != want.transport || got.Skill != "echo" || got.RoutingDecision != invocationEngineSelected {
			t.Fatalf("unexpected signed invocation history entry: %+v", got)
		}
	}

	for _, suffix := range []string{"/diagnostics/activity", "/runs/" + viewRoot, "/runs/" + viewRoot + "/raw"} {
		membershipCall(t, ctx, base, namespace, caller, http.MethodGet, suffix, "").want(t, http.StatusForbidden)
	}
	diagnosticHTTP(t, base+createApplicationPath+"/"+namespace+"/diagnostics/activity/stream",
		http.MethodPost, caller, "caller-view-enabled", "{}").want(t, http.StatusForbidden)
	viewCallerMCP := retainedMCPCall(t, ctx, public.connect(t, fixtureCallerEmail))
	mcpExpectError(t, viewCallerMCP("LOOMSPAN_get_execution_activity", mcpArgs{
		"applicationId": namespace, "sessionId": viewRoot, "pageSize": 20,
	}), "permission")
	mcpExpectError(t, viewCallerMCP("LOOMSPAN_list_traces", mcpArgs{
		"applicationId": namespace, "sources": []string{"RETAINED_RUN"}, "sessionId": viewRoot,
	}), "permission")
	mcpExpectError(t, viewCallerMCP("LOOMSPAN_get_trace", mcpArgs{
		"applicationId": namespace, "source": "RETAINED_RUN", "traceId": viewRun.traceID,
	}), "permission")

	verifyRetainedDetail(t, retainedREST(ctx, base, manager, namespace, "/"+selected, http.MethodGet, ""), namespace, selected, run.traceID)
	original := retainedREST(ctx, base, manager, namespace, "/"+selected+"/raw", http.MethodGet, "")
	original.want(t, http.StatusOK)
	raw, err := os.ReadFile(filepath.Join(fixture.engineRoot, run.location.relative))
	var start struct {
		RecordType, SessionID, TraceID string
		Metadata                       struct{ EntryNamespace, EntrySkill string }
	}
	first, _, split := bytes.Cut(raw, []byte{'\n'})
	if err != nil || !bytes.Equal(raw, original.body) || !split || json.Unmarshal(first, &start) != nil ||
		start.RecordType != "TRACE_STARTED" || start.SessionID != selected || start.TraceID != run.traceID ||
		start.Metadata.EntryNamespace != namespace || start.Metadata.EntrySkill != namespace+":echo" ||
		run.EntrySkill != start.Metadata.EntrySkill || run.Outcome != "SUCCEEDED" ||
		bytes.Contains(raw, []byte(other)) || bytes.Contains(raw, []byte("other-views-off-root")) {
		t.Fatalf("selected Manager REST evidence does not match the Java-only root and skill: %v", err)
	}
	managerMCP := retainedMCPCall(t, ctx, public.connect(t, fixtureMemberEmail))
	lookup := mcpDecode[savedMCPEnvelope[retainedMCPList]](t, managerMCP("LOOMSPAN_list_traces",
		mcpArgs{"applicationId": namespace, "sources": []string{"RETAINED_RUN"}, "sessionId": selected})).Result
	if len(lookup.Items) != 1 || lookup.Items[0].TraceID != run.traceID || lookup.Items[0].SessionID != selected ||
		lookup.Items[0].EntrySkill != run.EntrySkill {
		t.Fatalf("Manager MCP lookup selected the wrong run: %+v", lookup)
	}
	selection := mcpArgs{"applicationId": namespace, "source": "RETAINED_RUN", "traceId": run.traceID}
	detail := managerMCP("LOOMSPAN_get_trace", selection)
	requireRetainedMCPSuccess(t, detail)
	if !bytes.Contains(detail.Structured, []byte(selected)) || !bytes.Contains(detail.Structured, []byte(run.traceID)) {
		t.Fatal("MCP inspection did not identify the selected root and trace")
	}
	selection["maxBytes"] = max(1, len(raw)/3)
	verifyRetainedRanges(t, managerMCP, selection, selected, raw)
	runPhaseFourChromium(t, ctx, "opens the signed Caller and Manager workspace", map[string]string{
		"origin": base, "issuer": issuer.url, "application": namespace, "privateApplication": private,
		"version": receipt.TargetVersion, "selectedRoot": selected, "selectedTrace": run.traceID, "viewRoot": viewRoot,
		"managerToken": strings.TrimPrefix(manager, "Bearer "), "callerToken": strings.TrimPrefix(caller, "Bearer "),
	})
	t.Logf("Local MCP and Chromium verified namespace %s, publication %s, views-off root %s and trace %s", namespace, receipt.TargetVersion, selected, run.traceID)
}

func phaseFourPinnedEngine(t *testing.T) (jar, version string) {
	t.Helper()
	jar = os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	lock := struct{ Commit string }{}
	readDrainTestJSON(t, filepath.Join("..", "..", "framework-inputs.lock"), &lock)
	version = stageFrameworkVersion(t)
	verifyDrainTestJar(t, jar, lock.Commit, version, "")
	return jar, version
}

func phaseFourStartEngine(t *testing.T, ctx context.Context, backend *Backend, jar, version, traceRoot string) string {
	t.Helper()
	tls := makeStageTLS(t)
	peer, logDir, _ := launchStageJava(t, ctx, jar, tls, traceRoot)
	backend.proxy.expectedVersion = version
	setStageObserver(backend, tls.client(t, peer, version), func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		pod := publicationPod("phase-four-java", false)
		pod.Ready = true
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	})
	return filepath.Join(logDir, "java.log")
}

func phaseFourCreate(t *testing.T, public deletionInterfaces, slug string) string {
	t.Helper()
	response := public.rest(t, http.MethodPost, "", "", public.owner, fmt.Sprintf(`{"slug":%q}`, slug))
	if response.err != nil || response.status != http.StatusCreated {
		t.Fatalf("new application Create status = %d: %v", response.status, response.err)
	}
	return readCreated(t, createHTTPResult{status: response.status, header: response.header, body: response.body})
}

func phaseFourSetTracePolicy(t *testing.T, public deletionInterfaces, namespace string) {
	t.Helper()
	suffix := strings.TrimPrefix(tracePolicyPath, createApplicationPath+"/{applicationId}")
	membershipCall(t, public.ctx, public.base, namespace, public.owner, http.MethodPut, suffix,
		`{"tracePersistencePolicy":"ALWAYS"}`).want(t, http.StatusNoContent)
}

func phaseFourPublish(t *testing.T, public deletionInterfaces, backend *Backend, namespace, revision string) publicationReceipt {
	t.Helper()
	receipt := publicationCall(public.ctx, http.MethodPost, public.base, namespace, public.owner, revision).
		receipt(t, http.StatusOK, publicationSucceeded)
	eventually(t, "authenticated JVM observation of the published namespace and version", func() bool {
		current := backend.EngineObservations().Current
		target, routable := backend.InvokeTarget(namespace)
		return current != nil && current.Connected && routable && target.Identity.InstanceID == current.Instance.InstanceID &&
			observesVersion(current.Instance, namespace, receipt.TargetVersion)
	})
	return receipt
}

func phaseFourInvoke(t *testing.T, public deletionInterfaces, namespace, bearer, marker string) publishHTTPResult {
	t.Helper()
	reply := invokeCall(public.ctx, public.base, namespace, bearer, strings.NewReader(fmt.Sprintf(`{"skill":"echo","input":{"text":%q}}`, marker)))
	reply.want(t, http.StatusOK)
	return reply
}

func phaseFourReadInvoke(t *testing.T, raw []byte, marker string, views bool) string {
	t.Helper()
	var response invocationResponse
	if json.Unmarshal(raw, &response) != nil || response.SessionID == nil || !retainedUUID.MatchString(*response.SessionID) ||
		response.Result == nil || *response.Result != "staged/"+marker {
		t.Fatalf("invoke returned an unexpected root or result for %q", marker)
	}
	if views {
		var view struct {
			SessionID string
			Events    []json.RawMessage
		}
		if json.Unmarshal(response.ExecutionView, &view) != nil || view.SessionID != *response.SessionID || len(view.Events) == 0 {
			t.Fatal("Caller did not receive the execution view for their own root")
		}
	} else {
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || len(fields) != 2 {
			t.Fatal("views-off invocation included fields beyond the result and root")
		}
	}
	return *response.SessionID
}

func phaseFourBrowserBearer(t *testing.T, issuer *restIssuer, email string) string {
	t.Helper()
	return signREST(t, issuer.key, testissuer.Claims(issuer.url, email, time.Now(), 5*time.Minute))
}

func phaseFourApproveCompanion(t *testing.T, ctx context.Context, base string, issuer *restIssuer, owner string) string {
	t.Helper()
	const handle = "abcdefghijklmnopqrstuvwxyz234567"
	const companion = "Phase Four Local Companion"
	code, state := rand.Text(), rand.Text()
	returned := make(chan struct{}, 1)
	callback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/callback" ||
			r.URL.Query().Get("code") != code || r.URL.Query().Get("state") != state {
			http.NotFound(w, r)
			return
		}
		select {
		case returned <- struct{}{}:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusConflict)
		}
	}))
	defer callback.Close()
	params := url.Values{"code": {code}, "state": {state}}
	runPhaseFourChromium(t, ctx, "approves the named local MCP companion", map[string]string{
		"origin": base, "issuer": issuer.url, "ownerToken": strings.TrimPrefix(owner, "Bearer "),
		"handle": handle, "companion": companion, "callback": callback.URL + "/callback?" + params.Encode(),
	})
	select {
	case <-returned:
		claims := testissuer.Claims(issuer.url, testissuer.OwnerEmail, time.Now(), 5*time.Minute)
		claims["aud"] = base + mcpPath
		return signREST(t, issuer.key, claims)
	default:
		t.Fatal("local MCP client did not receive the approved issuer callback")
		return ""
	}
}

func runPhaseFourChromium(t *testing.T, ctx context.Context, title string, fixture map[string]string) {
	t.Helper()
	descriptor, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal("could not encode Phase 4 browser fixture")
	}
	work, err := workspace.Open(filepath.Join(t.TempDir(), "signed-browser"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := errors.Join(work.Cleanup(), work.Close()); err != nil {
			t.Error(err)
		}
	}()
	path := filepath.Join(work.Transient, "phase-four-browser-fixture.json")
	if err := os.WriteFile(path, descriptor, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "node", "web/node_modules/@playwright/test/cli.js", "test",
		"--config", "web/playwright.config.ts", "--workers=1", "--trace", "off", "--grep", title, "cloud-phase-four-invocation.spec.ts")
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "LOOMSPAN_BROWSER_PHASE_FOUR_FIXTURE="+path)
	output, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte("1 passed")) {
		t.Fatalf("signed Phase 4 Chromium failed: %v\n%s", err, output)
	}
	t.Logf("Signed Phase 4 Chromium %s:\n%s", title, output)
}
