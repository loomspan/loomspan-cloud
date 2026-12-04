package cloudbackend

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPostgresCloudLiveDiagnosticsIsolation(t *testing.T) {
	settings := postgresFixtureSettings(t)
	backend, issuer, tls := New(), newRESTIssuer(t), makeStageTLS(t)
	const executions = "/_loomspan/observability/v1/active-executions"
	console := stageObservationPeer(backend, jvmOne, nil, nil)
	var namespaces [2]string
	configured := make(chan struct{})
	raw := diagnosticExecutionFixture(t)
	var failScan atomic.Bool
	type detailGate struct{ started, release chan struct{} }
	var heldDetail atomic.Pointer[detailGate]
	events := make(chan live.Activity, 64)
	rows := map[string]json.RawMessage{}
	peer := tls.peer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		select {
		case <-configured:
		case <-r.Context().Done():
			return
		}
		w.Header().Set(applicationclient.InstanceIDHeader, jvmOne)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == executions:
			var page []json.RawMessage
			var next *string
			switch r.URL.Query().Get("cursor") {
			case "":
				page, next = []json.RawMessage{rows["session-a1"], rows["session-b1"]}, new("engine-private-page")
			case "engine-private-page":
				if failScan.Load() {
					w.WriteHeader(http.StatusBadGateway)
					return
				}
				page, next = []json.RawMessage{rows["session-b1"]}, new("engine-private-final")
			default:
				page = []json.RawMessage{rows["session-a2"]}
			}
			fmt.Fprintf(w, `{"items":%s,"hasMore":%t,"nextCursor":%s,"observedAt":"2026-07-25T11:59:59Z","resumeCursor":"9"}`,
				mustDiagnosticJSON(page), next != nil, mustDiagnosticJSON(next))
		case strings.HasPrefix(r.URL.Path, executions+"/"):
			session := strings.TrimPrefix(r.URL.Path, executions+"/")
			if gate := heldDetail.Load(); gate != nil && session == "session-a1" {
				close(gate.started)
				if !waitSignal(r.Context(), gate.release) {
					return
				}
			}
			if row := rows[session]; row != nil {
				w.Write(row)
			} else {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"status":404,"code":"NOT_FOUND","message":"Execution not found."}`)
			}
		case r.URL.Path == "/_loomspan/observability/v1/activity":
			writeHandshake(w, jvmOne, "9")
			for {
				select {
				case event := <-events:
					writeDiagnosticEngineEvent(w, event)
				case <-r.Context().Done():
					return
				}
			}
		default:
			console(w, r)
		}
	}))
	source := controlledStagePodSource()
	setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), source.run)
	config := postgresIsolate(t, t.Context(), settings)(t, "live_diagnostics")
	deps := StartupDependencies{IssuerTransport: issuer.server.Client().Transport, PackRoot: t.TempDir()}
	address, _ := serveFixture(t, t.Context(), backend, config, deps, slog.New(slog.DiscardHandler), issuer.url)
	waitForStatus(t, t.Context(), address, http.StatusOK)
	base := strings.TrimSuffix(address, ReadinessPath)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	namespaces[0] = createStageApplication(t, t.Context(), base, owner, "sales")
	namespaces[1] = createStageApplication(t, t.Context(), base, owner, "support")
	empty := createStageApplication(t, t.Context(), base, owner, "empty")
	for _, entry := range []struct {
		session string
		app     int
	}{{"session-a1", 0}, {"session-b1", 1}, {"session-a2", 0}} {
		rows[entry.session] = diagnosticFixtureRow(raw, namespaces[entry.app], entry.session, "trace-"+entry.session)
	}
	membershipCall(t, t.Context(), base, namespaces[0], owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, http.StatusNoContent)
	membershipCall(t, t.Context(), base, namespaces[0], owner, http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, http.StatusNoContent)
	close(configured)
	source.update(t, true)
	waitStagePlacement(t, backend)
	manager := issuer.bearer(t, fixtureMemberEmail)
	caller := issuer.bearer(t, fixtureCallerEmail)
	path := func(namespace string) string { return base + createApplicationPath + "/" + namespace + "/diagnostics" }
	get := func(namespace, suffix, bearer string) publishHTTPResult {
		return diagnosticHTTP(t, path(namespace)+suffix, http.MethodGet, bearer, "", "")
	}
	var first observability.ActivePage
	t.Run("rest_scoped_first_page", func(t *testing.T) {
		got := get(namespaces[0], "/executions?pageSize=1", manager)
		got.want(t, http.StatusOK, "session-a1", `"hasMore":true`)
		for _, private := range []string{"session-b1", "session-a2", "engine-private-page", `"resumeCursor":"9"`} {
			if strings.Contains(string(got.body), private) {
				t.Errorf("scoped response exposed %s", private)
			}
		}
		first = decodeIntegrationResponse[observability.ActivePage](t, got, http.StatusOK)
	})
	t.Run("rest_detail_continuation_and_access", func(t *testing.T) {
		if first.NextCursor == nil {
			t.Fatal("scoped list omitted its continuation")
		}
		next := "/executions?pageSize=1&cursor=" + url.QueryEscape(*first.NextCursor)
		got := get(namespaces[0], next, manager)
		page := decodeIntegrationResponse[observability.ActivePage](t, got, http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].SessionID != "session-a2" || page.HasMore || page.ResumeCursor != nil {
			t.Fatalf("unexpected final page: %+v", page)
		}
		get(namespaces[1], next, owner).want(t, 400)
		get(namespaces[1], next, manager).want(t, 404)
		get(namespaces[0], next, caller).want(t, 403)
		get(namespaces[0], "/activity?cursor="+*first.NextCursor, manager).want(t, 400)
		get(namespaces[0], "/executions/session-a1", manager).want(t, 200, "trace-session-a1")
		foreign := get(namespaces[0], "/executions/session-b1", manager)
		missing := get(namespaces[0], "/executions/missing", manager)
		foreign.want(t, 404)
		missing.want(t, 404)
		if string(foreign.body) != string(missing.body) {
			t.Fatal("foreign and missing detail outcomes differ")
		}
		failScan.Store(true)
		failed := get(namespaces[0], "/executions?pageSize=1", manager)
		failScan.Store(false)
		failed.want(t, 503, "Retry the request.")
		if strings.Contains(string(failed.body), "session-a1") {
			t.Fatal("failed active scan exposed a partial result")
		}
		get(namespaces[0], "/executions?pageSize=1", manager).want(t, 200, "session-a1")
	})
	t.Run("already_admitted_read_completes_after_revocation", func(t *testing.T) {
		gate := &detailGate{started: make(chan struct{}), release: make(chan struct{})}
		heldDetail.Store(gate)
		defer heldDetail.Store(nil)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", path(namespaces[0])+"/executions/session-a1", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", manager)
		result := startReviewedRequest(req)
		awaitSignal(t, gate.started)
		membershipCall(t, t.Context(), base, namespaces[0], owner, http.MethodDelete, "/members?email="+url.QueryEscape(fixtureMemberEmail), "").want(t, 204)
		get(namespaces[0], "/executions/session-a1", manager).want(t, 404)
		close(gate.release)
		reviewedPublicationResponse(<-result).want(t, 200, "session-a1")
		membershipCall(t, t.Context(), base, namespaces[0], owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	})
	t.Run("scoped_recent_replay_and_mcp", func(t *testing.T) {
		read := func(namespace, query, bearer string) live.RecentResponse {
			return decodeIntegrationResponse[live.RecentResponse](t, get(namespace, "/activity"+query, bearer), 200)
		}
		from := read(namespaces[0], "", manager)
		emptyFrom := read(empty, "", owner)
		if from.ResumeCursor == "" || emptyFrom.ResumeCursor == "" || from.ResumeCursor == emptyFrom.ResumeCursor {
			t.Fatal("empty applications require independent checkpoints")
		}
		for i, session := range []string{"session-a1", "session-b1", "unknown", "session-a1", "session-a2", "session-b1"} {
			item := diagnosticTestActivity(jvmOne, strconv.Itoa(10+i), session)
			events <- item
		}
		eventually(t, "interleaved verified activity", func() bool {
			data := read(namespaces[0], "", manager)
			return len(data.Items) == 3
		})
		got := read(namespaces[0], "?limit=1&cursor="+from.ResumeCursor, manager)
		if len(got.Items) != 1 || got.Items[0].SessionID != "session-a1" || !got.HasMore ||
			got.NextCursor == "" || got.ResumeCursor == got.NextCursor || got.Items[0].InstanceID == jvmOne {
			t.Fatalf("activity positions were not scoped: %+v", got)
		}
		if after := read(empty, "", owner); after.ResumeCursor != emptyFrom.ResumeCursor || len(after.Items) != 0 {
			t.Fatal("foreign activity moved the empty checkpoint")
		}
		get(namespaces[0], "/activity?cursor="+emptyFrom.ResumeCursor, manager).want(t, 400)
		stream, cleanup := openDiagnosticFixtureRelay(t, path(namespaces[0]), manager, "rest-replay", from.ResumeCursor)
		defer cleanup()
		item := readDiagnosticFrame[live.Activity](t, stream, "loomspan.activity")
		if item.SessionID != "session-a1" || item.Cursor != got.NextCursor {
			t.Fatal("relay did not replay the authorized recent item")
		}
		fixture := reviewedPackFixture{ctx: t.Context(), base: base, issuer: issuer}
		mcp := fixtureMCP(t, fixture, fixtureMemberEmail)
		list := mcpTool(t, fixture, mcp, mcpadapter.ListExecutionsToolName, mcpArgs{"applicationId": namespaces[0], "pageSize": 1})
		parsed := mcpDecode[savedMCPEnvelope[struct {
			Continuation string
			Items        []observability.ActiveExecution
		}]](t, list).Result
		if len(parsed.Items) != 1 || parsed.Items[0].SessionID != "session-a1" || parsed.Continuation == "" {
			t.Fatalf("unexpected first MCP list page: %+v", parsed)
		}
		next := mcpTool(t, fixture, mcp, mcpadapter.ListExecutionsToolName, mcpArgs{"applicationId": namespaces[0], "pageSize": 1, "continuation": parsed.Continuation})
		if next.IsError || !strings.Contains(string(next.Structured), "session-a2") || strings.Contains(string(next.Structured), "session-b1") {
			t.Fatal("MCP list continuation did not stay scoped")
		}
		ownerSession := fixtureMCP(t, fixture, testissuer.OwnerEmail)
		foreignPage := mcpTool(t, fixture, ownerSession, mcpadapter.ListExecutionsToolName, mcpArgs{"applicationId": namespaces[1], "pageSize": 1, "continuation": parsed.Continuation})
		if !foreignPage.IsError || !strings.Contains(string(foreignPage.Structured), "INVALID_CURSOR") {
			t.Fatal("MCP accepted another application's continuation")
		}
		detail := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionToolName, mcpArgs{"applicationId": namespaces[0], "sessionId": "session-a1"})
		if detail.IsError || !strings.Contains(string(detail.Structured), "session-a1") {
			t.Fatal("MCP detail did not expose the scoped execution")
		}
		missingDetail := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionToolName, mcpArgs{"applicationId": namespaces[0], "sessionId": "missing"})
		foreignDetail := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionToolName, mcpArgs{"applicationId": namespaces[0], "sessionId": "session-b1"})
		if !missingDetail.IsError || !foreignDetail.IsError || string(missingDetail.Structured) != string(foreignDetail.Structured) {
			t.Fatal("MCP exposed a difference between missing and foreign execution IDs")
		}
		activity := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionActivityToolName, mcpArgs{"applicationId": namespaces[0], "sessionId": "session-a1", "pageSize": 1})
		checkpoint := mcpDecode[savedMCPEnvelope[struct{ Continuation string }]](t, activity).Result.Continuation
		if checkpoint == "" || strings.Contains(string(activity.Structured), "session-b1") {
			t.Fatal("MCP activity failed to return scoped activity and checkpoint")
		}
		wrong := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionActivityToolName, mcpArgs{"applicationId": namespaces[0], "sessionId": "session-a2", "pageSize": 1, "continuation": checkpoint})
		if !wrong.IsError || !strings.Contains(string(wrong.Structured), "INVALID_CURSOR") {
			t.Fatal("changed MCP session selector accepted a continuation")
		}
		payload, signature, _ := strings.Cut(checkpoint, ".")
		decoded, err := base64.RawURLEncoding.DecodeString(payload)
		if err != nil {
			t.Fatal("invalid fixture continuation")
		}
		tampered := base64.RawURLEncoding.EncodeToString([]byte(strings.ReplaceAll(string(decoded), "session-a1", "session-a2"))) + "." + signature
		for _, bad := range []string{parsed.Continuation, tampered} {
			result := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionActivityToolName, mcpArgs{
				"applicationId": namespaces[0], "sessionId": "session-a2", "pageSize": 1, "continuation": bad,
			})
			if !result.IsError || !strings.Contains(string(result.Structured), "INVALID_CURSOR") {
				t.Fatal("MCP accepted a continuation for another tool or a tampered selector")
			}
		}
		for i := range 6 {
			item := diagnosticTestActivity(jvmOne, strconv.Itoa(16+i), "session-a1")
			item.Kind = live.KindModelAttemptFailed
			item.Details = json.RawMessage(mustDiagnosticJSON(map[string]string{"exceptionType": strings.Repeat(string(rune('a'+i)), 8500)}))
			events <- item
		}
		eventually(t, "byte-budget fixture backlog", func() bool {
			return len(read(namespaces[0], "?sessionId=session-a1", manager).Items) == 8
		})
		seen := make(map[string]bool)
		pages := 0
		for more := true; more; {
			pages++
			if pages > 6 {
				t.Fatal("MCP byte-budget paging did not terminate")
			}
			result := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionActivityToolName, mcpArgs{
				"applicationId": namespaces[0], "sessionId": "session-a1", "pageSize": 64, "continuation": checkpoint,
			})
			page := mcpDecode[savedMCPEnvelope[struct {
				Items []struct {
					Cursor    string
					SessionID string
				}
				HasMore      bool
				Continuation string
			}]](t, result).Result
			for _, item := range page.Items {
				if item.SessionID != "session-a1" || seen[item.Cursor] {
					t.Fatal("MCP byte-budget paging duplicated an item or included a foreign session")
				}
				seen[item.Cursor] = true
			}
			checkpoint, more = page.Continuation, page.HasMore
		}
		if len(seen) != 6 || pages < 2 {
			t.Fatalf("byte budget yielded %d items across %d pages", len(seen), pages)
		}
		// Newer events for another session in the same app should not hide an
		// older, still-retained event for the selected session.
		sparse := read(namespaces[0], "?sessionId=session-a2&limit=4", manager)
		if len(sparse.Items) != 1 || sparse.Items[0].SessionID != "session-a2" || sparse.HasMore {
			t.Fatalf("REST omitted retained activity for the selected session: %+v", sparse)
		}
		result := mcpTool(t, fixture, mcp, mcpadapter.GetExecutionActivityToolName, mcpArgs{
			"applicationId": namespaces[0], "sessionId": "session-a2", "pageSize": 4,
		})
		sparseMCP := mcpDecode[savedMCPEnvelope[struct {
			Items   []live.Activity
			HasMore bool
		}]](t, result).Result
		if len(sparseMCP.Items) != 1 || sparseMCP.Items[0].Cursor != sparse.Items[0].Cursor || sparseMCP.HasMore {
			t.Fatalf("MCP did not return the same retained event as REST: %+v", sparseMCP)
		}
	})
	t.Run("revoked_and_caller_relay", func(t *testing.T) {
		fixture := reviewedPackFixture{ctx: t.Context(), base: base, issuer: issuer}
		callerSession := fixtureMCP(t, fixture, fixtureCallerEmail)
		managerSession := fixtureMCP(t, fixture, fixtureMemberEmail)
		checkMCPDenied := func(session *mcptest.Session, code string) {
			t.Helper()
			arguments := []struct {
				tool string
				args mcpArgs
			}{
				{mcpadapter.ListExecutionsToolName, mcpArgs{"applicationId": namespaces[0], "continuation": "malformed"}},
				{mcpadapter.GetExecutionToolName, mcpArgs{"applicationId": namespaces[0], "sessionId": "session-a1"}},
				{mcpadapter.GetExecutionActivityToolName, mcpArgs{"applicationId": namespaces[0], "sessionId": "session-a1", "pageSize": 1}},
			}
			for _, test := range arguments {
				result := mcpTool(t, fixture, session, test.tool, test.args)
				if !result.IsError || !strings.Contains(string(result.Structured), `"code":"`+code+`"`) ||
					strings.Contains(string(result.Structured), "trace-session-a1") {
					t.Fatalf("%s did not return scoped access failure %s", test.tool, code)
				}
			}
		}
		for _, suffix := range []string{"/executions", "/executions/session-a1", "/activity"} {
			get(namespaces[0], suffix, caller).want(t, 403)
		}
		checkMCPDenied(callerSession, "TARGET_ACCESS_BLOCKED")
		diagnosticHTTP(t, path(namespaces[0])+"/activity/stream", "POST", caller, "caller-tab", "{}").want(t, 403)
		membershipCall(t, t.Context(), base, namespaces[0], owner, http.MethodDelete, "/members?email="+url.QueryEscape(fixtureMemberEmail), "").want(t, 204)
		get(namespaces[0], "/executions?cursor=malformed", manager).want(t, 404)
		get(namespaces[0], "/activity", manager).want(t, 404)
		checkMCPDenied(managerSession, "NOT_FOUND")
		diagnosticHTTP(t, path(namespaces[0])+"/activity/stream", "POST", manager, "manager-tab", "{}").want(t, 404)
	})
}

func TestPostgresCloudLiveDiagnosticsPermissions(t *testing.T) {
	backend, issuer := New(), newRESTIssuer(t)
	config := postgresIsolate(t, t.Context(), postgresFixtureSettings(t))(t, "diagnostic_permissions")
	reload := make(chan struct{})
	deps := StartupDependencies{IssuerTransport: issuer.server.Client().Transport, PackRoot: t.TempDir()}
	deps.Wait = func(ctx context.Context, delay time.Duration) bool {
		if delay == configPollInterval {
			return waitSignal(ctx, reload)
		}
		return waitFor(ctx, delay)
	}
	address, _, configPath := serveFixtureWithConfigPath(t, t.Context(), backend, config, deps, slog.New(slog.DiscardHandler), issuer.url)
	waitForStatus(t, t.Context(), address, http.StatusOK)
	original, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	setInterval := func(interval string, expected time.Duration, publish bool) {
		t.Helper()
		previous := backend.runtime.Load().reloadChanged
		replaceConfig(t, configPath, string(original)+"\nreloadable:\n  subscription-permission-check-interval: "+interval+"\n")
		select {
		case reload <- struct{}{}:
		case <-time.After(3 * time.Second):
			t.Fatal("Cloud configuration poll was not waiting")
		}
		if publish {
			awaitSignal(t, previous)
		} else {
			// Wait until the invalid poll has completed and re-entered its wait.
			select {
			case reload <- struct{}{}:
			case <-time.After(3 * time.Second):
				t.Fatal("Cloud configuration poll did not finish")
			}
		}
		state := backend.runtime.Load()
		if state.Reloadable.SubscriptionPermissionCheckInterval() != expected ||
			publish == (state.reloadChanged == previous) {
			t.Fatal("Cloud changed the effective interval incorrectly")
		}
	}

	owner := issuer.bearer(t, testissuer.OwnerEmail)
	manager := issuer.bearer(t, fixtureMemberEmail)
	base := strings.TrimSuffix(address, ReadinessPath)
	namespace := createStageApplication(t, t.Context(), base, owner, "sales")
	control := createStageApplication(t, t.Context(), base, owner, "support")
	membershipCall(t, t.Context(), base, namespace, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	endpoint := func(namespace string) string { return base + createApplicationPath + "/" + namespace + "/diagnostics" }
	managerReader, stopManager := openDiagnosticFixtureRelay(t, endpoint(namespace), manager, "manager", "")
	defer stopManager()
	ownerReader, stopOwner := openDiagnosticFixtureRelay(t, endpoint(namespace), owner, "owner", "")
	defer stopOwner()
	controlReader, stopControl := openDiagnosticFixtureRelay(t, endpoint(control), owner, "owner", "")
	defer stopControl()
	diagnostics := &backend.proxy.observer.diagnostics
	diagnostics.publish(namespace, diagnosticTestActivity(jvmOne, "10", "session-a1"))
	readDiagnosticFrame[live.Activity](t, managerReader, "loomspan.activity")
	readDiagnosticFrame[live.Activity](t, ownerReader, "loomspan.activity")

	db := backend.runtime.Load().DB
	ctx := t.Context()
	var previousID, newID string
	if err := db.QueryRowContext(ctx, "SELECT history_id::text FROM cloud_applications WHERE namespace=$1", namespace).Scan(&previousID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM cloud_applications WHERE namespace=$1", namespace); err != nil {
		t.Fatal(err)
	}
	if recreated := createStageApplication(t, ctx, base, owner, "sales"); recreated != namespace {
		t.Fatal("fixture failed to recreate the namespace")
	}
	if err := db.QueryRowContext(ctx, "SELECT history_id::text FROM cloud_applications WHERE namespace=$1", namespace).Scan(&newID); err != nil || newID == previousID {
		t.Fatalf("fixture did not change the creation identity: %v", err)
	}
	setInterval("100ms", 100*time.Millisecond, true)
	if closed := readDiagnosticConnectionReason(t, managerReader, "application_access_lost"); closed.Connected {
		t.Fatal("former Manager still has a relay")
	}
	diagnosticHTTP(t, endpoint(namespace)+"/activity/stream", "POST", manager, "manager", "{}").want(t, 404)
	diagnostics.publish(namespace, diagnosticTestActivity(jvmOne, "11", "session-a2"))
	diagnostics.publish(control, diagnosticTestActivity(jvmOne, "12", "session-b1"))
	if got := readDiagnosticFrame[live.Activity](t, ownerReader, "loomspan.activity"); got.SessionID != "session-a2" {
		t.Fatal("recreated namespace did not reach the owner's original relay")
	}
	if got := readDiagnosticFrame[live.Activity](t, controlReader, "loomspan.activity"); got.SessionID != "session-b1" {
		t.Fatal("another namespace lost its original relay")
	}
	diagnosticHTTP(t, endpoint(namespace)+"/activity", "GET", owner, "", "").want(t, 200, "session-a2")
	setInterval("200ms", 200*time.Millisecond, true)
	setInterval("0s", 200*time.Millisecond, false)
	if _, err := db.ExecContext(ctx, "DELETE FROM cloud_applications WHERE namespace=$1", namespace); err != nil {
		t.Fatal(err)
	}
	readDiagnosticConnectionReason(t, ownerReader, "application_access_lost")
	diagnostics.publish(control, diagnosticTestActivity(jvmOne, "13", "session-b2"))
	if got := readDiagnosticFrame[live.Activity](t, controlReader, "loomspan.activity"); got.SessionID != "session-b2" {
		t.Fatal("absence of the first namespace affected the control relay")
	}
}

func readDiagnosticConnectionReason(t *testing.T, reader *bufio.Reader, reason string) live.ConnectionFact {
	t.Helper()
	for {
		fact := readDiagnosticFrame[live.ConnectionFact](t, reader, "console.connection")
		if fact.Reason == reason {
			return fact
		}
	}
}

func diagnosticReloadable(t *testing.T, interval time.Duration) *cloudconfig.Reloadable {
	t.Helper()
	path := t.TempDir() + "/reloadable.yaml"
	replaceConfig(t, path, fmt.Sprintf("reloadable:\n  subscription-permission-check-interval: %s\n", interval))
	config, err := cloudconfig.ReadReloadable(path)
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func diagnosticExecutionFixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../.framework-inputs/loomspan-console-fixtures/application-rest/active-execution-detail.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func diagnosticFixtureRow(raw, namespace, session, trace string) json.RawMessage {
	return json.RawMessage(strings.NewReplacer("default", namespace, "session-1", session, "trace-1", trace).Replace(raw))
}

func diagnosticTestActivity(instance, cursor, session string) live.Activity {
	return live.Activity{InstanceID: instance, Cursor: cursor, SessionID: session, TraceID: "trace-" + session,
		Timestamp: time.Now().UTC(), Kind: live.KindTraceStarted, Summary: "Execution activity", Details: json.RawMessage(`{}`)}
}

func writeDiagnosticEngineEvent(w http.ResponseWriter, event live.Activity) {
	fmt.Fprintf(w, "event: activity\nid: %s\ndata: %s\n\n", event.Cursor, mustDiagnosticJSON(event))
	w.(http.Flusher).Flush()
}

func diagnosticHTTP(t *testing.T, path, method, bearer, tab, body string) publishHTTPResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", bearer)
	request.Header.Set(diagnosticTabHeader, tab)
	return reviewedPublicationResponse(sendStage(http.DefaultClient, request))
}

func openDiagnosticFixtureRelay(t *testing.T, path, bearer, tab, cursor string) (*bufio.Reader, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	return openDiagnosticFixtureRelayContext(t, ctx, path, bearer, tab, cursor)
}

func openDiagnosticFixtureRelayContext(t *testing.T, parent context.Context, path, bearer, tab, cursor string) (*bufio.Reader, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(parent)
	t.Cleanup(cancel)
	body := strings.NewReader(mustDiagnosticJSON(map[string]string{"afterCursor": cursor}))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, path+"/activity/stream", body)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", bearer)
	request.Header.Set(diagnosticTabHeader, tab)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	if response.StatusCode != 200 {
		t.Fatalf("relay admission: %d", response.StatusCode)
	}
	return bufio.NewReader(response.Body), func() { cancel(); response.Body.Close() }
}

func readDiagnosticFrame[T any](t *testing.T, reader *bufio.Reader, event string) T {
	t.Helper()
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("waiting for %s: %v", event, err)
		}
		if strings.TrimSpace(line) != "event: "+event {
			continue
		}
		data, err := reader.ReadString('\n')
		var item T
		if err != nil || json.Unmarshal([]byte(strings.TrimPrefix(data, "data: ")), &item) != nil {
			t.Fatalf("invalid %s response: %v", event, err)
		}
		return item
	}
}

func mustDiagnosticJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
