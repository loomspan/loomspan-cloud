package cloudbackend

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

const historyNSObservation = `[{"namespace":"u1-sales","generationId":"gen-a","publicationVersion":"version-a","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`

func TestPostgresInvocationHistoryIntegration(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Second)
	var clock atomic.Int64
	clock.Store(at.UnixNano())
	type arrivalGate struct{ entered, resume chan struct{} }
	var nextArrival atomic.Pointer[arrivalGate]
	path := newHistoryFixturePath(t, t.TempDir())
	history := historyFixture(t, path, nil)
	var historyID string
	var warnings operationsLogWarnings
	logger := slog.New(slog.NewJSONHandler(&warnings, nil))
	var dispatches atomic.Int32
	deps := StartupDependencies{
		ApplicationHistoryPath: path,
		invocationClock: func() time.Time {
			now := time.Unix(0, clock.Load()).UTC()
			if gate := nextArrival.Swap(nil); gate != nil {
				close(gate.entered)
				select {
				case <-gate.resume:
				case <-t.Context().Done():
				}
			}
			return now
		},
	}
	fixture := confirmInvokeFixturePublication(t, startReviewedPackFixtureWithStartup(t, "invoke_history", func() string {
		return historyNSObservation
	}, func(writer http.ResponseWriter, request *http.Request) {
		call, err := observeInvoke(request)
		if err != nil {
			t.Errorf("invalid invocation envelope: %v", err)
			writer.WriteHeader(500)
			return
		}
		dispatches.Add(1)
		if call.Skill != "locked" {
			var data []byte
			err := history.db.QueryRow("SELECT payload FROM invocations WHERE application_id = ? ORDER BY id DESC LIMIT 1", historyID).Scan(&data)
			if err != nil {
				t.Errorf("engine started before history was available: %v", err)
				writer.WriteHeader(500)
				return
			}
			var record invocationLogEntry
			if err := json.Unmarshal(data, &record); err != nil ||
				record.Skill != call.Skill || record.RoutingDecision != invocationEngineSelected {
				t.Errorf("engine began without the selected history record for %q", call.Skill)
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		switch call.Skill {
		case "lost":
			conn, _, err := writer.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
			} else {
				conn.Close()
			}
		case "failure":
			writer.WriteHeader(400)
			fmt.Fprint(writer, `{"message":"failure","sessionId":"test"}`)
		default:
			fmt.Fprint(writer, `{"result":"never-history-result","sessionId":"never-history-session"}`)
		}
	}, deps, logger))
	historyID = historyFixtureApplication(t, fixture.ctx, fixture.db, fixture.namespace).historyID
	const email = "history-user@example.test"
	membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPut, "/members", memberBody(email, ManagerRole)).want(t, 204)
	rest := fixture.issuer.bearer(t, " HISTORY-USER@EXAMPLE.TEST ")
	mcpBearer := invokeMCPFixtureBearer(t, fixture, " HISTORY-USER@EXAMPLE.TEST ")
	mcp := cloudMCPSession(t, fixture.base, mcpBearer)
	const ordinary = `{"secret":"ordinary","nested":[9007199254740993,null]}`
	restInvoke := func(bearer, skill, input string) publishHTTPResult {
		t.Helper()
		return invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, bearer, "application/json",
			[]byte(fmt.Sprintf(`{"skill":%q,"input":%s,"interface":"UI","clientInfo":{"name":"wire-only-companion"}}`, skill, input)))
	}
	mcpInvoke := func(skill string, files []cloudInvokeFile, wantError bool, expected string) {
		t.Helper()
		result, err := mcp.CallResult(fixture.ctx, "invoke_skill", cloudInvokeInput{
			cloudApplicationInput{fixture.namespace}, skill, json.RawMessage(ordinary), files,
		})
		if err != nil || result.IsError != wantError || !strings.Contains(result.Text, expected) {
			t.Fatalf("invoke_skill %s error=%v response=%s transport=%v", skill, result.IsError, result.Text, err)
		}
	}
	checkRecordCount := func(want int) []invocationLogEntry {
		t.Helper()
		data := historyFixturePayloads(t, history, invocationsHistory, historyID)
		dec := json.NewDecoder(bytes.NewReader(data))
		records := make([]invocationLogEntry, 0, want)
		for dec.More() {
			var entry invocationLogEntry
			if err := dec.Decode(&entry); err != nil {
				t.Fatal(err)
			}
			records = append(records, entry)
		}
		if len(records) != want {
			t.Fatalf("history contains %d records, want %d", len(records), want)
		}
		return records
	}
	lastCount := 0
	for _, outcome := range []struct {
		skill  string
		status int
		expect string
	}{{"success", 200, "never-history-result"}, {"failure", 400, "failure"}, {"lost", 502, "unknown"}} {
		restInvoke(rest, outcome.skill, ordinary).want(t, outcome.status, outcome.expect)
		lastCount++
		if got := checkRecordCount(lastCount)[lastCount-1]; got.Skill != outcome.skill || got.Email != email ||
			got.Interface != invocationREST || got.RoutingDecision != invocationEngineSelected || !got.At.Equal(at) {
			t.Fatalf("history record for %q differs: %+v", outcome.skill, got)
		}
	}
	files := []applicationclient.InvokeFile{
		{Path: "/documents/0/f~1original~0name", Filename: "prova ó.bin", ContentType: "application/octet-stream", Data: []byte("never-history-file-contents")},
		{Path: "/documents/1/empty", Filename: "empty.dat", ContentType: "text/plain", Data: []byte{}},
	}
	media, multipartBody := restInvokeMultipart(t,
		`{"skill":"browser-rest","input":`+ordinary+`,"files":[{"part":"part-01","path":"/documents/0/f~1original~0name"},{"part":"part-02","path":"/documents/1/empty"}]}`, files)
	browserRequest, err := http.NewRequestWithContext(fixture.ctx, http.MethodPost, fixture.base+createApplicationPath+"/"+fixture.namespace+"/invoke", bytes.NewReader(multipartBody))
	if err != nil {
		t.Fatal(err)
	}
	browserRequest.Header.Set("Origin", "https://cloud.example.test")
	browserRequest.Header.Set("Authorization", rest)
	browserRequest.Header.Set("Content-Type", media)
	readPublishHTTPResponse(http.DefaultClient.Do(browserRequest)).want(t, 200)
	mcpFiles := make([]cloudInvokeFile, 0, len(files))
	for _, file := range files {
		mcpFiles = append(mcpFiles, cloudInvokeFile{file.Filename, file.ContentType, base64.StdEncoding.EncodeToString(file.Data), file.Path})
	}
	mcpInvoke("mcp", mcpFiles, false, "never-history-result")
	key, engineIssuer := fixtureIssuedInvokeKey(t, fixture)
	const assertedSubject = " Customer 7 "
	invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, key, "application/json",
		[]byte(`{"skill":"integration","input":`+ordinary+`,"caller":{"subject":" Customer 7 ","roles":["private-role"]}}`)).want(t, 200)
	lastCount += 3
	records := checkRecordCount(lastCount)
	expectedFiles := []invocationLogFile{
		{files[0].Path, files[0].Filename, files[0].ContentType, len(files[0].Data)},
		{files[1].Path, files[1].Filename, files[1].ContentType, 0},
	}
	for index, source := range []invocationInterface{invocationREST, invocationMCP} {
		record := records[3+index]
		if record.Email != email || record.Interface != source || string(record.Arguments) != ordinary ||
			!reflect.DeepEqual(record.Files, expectedFiles) {
			t.Fatalf("wrong %s invocation history attribution or metadata: %+v", source, record)
		}
	}
	asserted := records[5]
	if asserted.IntegrationID != strings.TrimPrefix(engineIssuer, "loomspan-cloud-integration:") || asserted.EndUserID != assertedSubject ||
		asserted.Email != "" || asserted.Interface != invocationREST || len(asserted.Files) != 0 {
		t.Fatalf("wrong application key history: %+v", asserted)
	}
	contents := historyFixturePayloads(t, history, invocationsHistory, historyID)
	for _, omitted := range []string{
		"local-test-companion", "wire-only-companion", strings.TrimPrefix(key, "Bearer "), "private-role", "never-history-file-contents",
		base64.StdEncoding.EncodeToString(files[0].Data), "never-history-result", "never-history-session",
	} {
		if bytes.Contains(contents, []byte(omitted)) {
			t.Fatalf("unexpected outcome, credential, upload data or companion name in history")
		}
	}
	payload := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_invocations","arguments":{"applicationId":%q}}}`, fixture.namespace)
	rawHistoryRequest, err := http.NewRequestWithContext(fixture.ctx, http.MethodPost, fixture.base+mcpPath, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	rawHistoryRequest.Header.Set("Accept", "application/json, text/event-stream")
	rawHistoryRequest.Header.Set("Authorization", mcpBearer)
	rawHistoryRequest.Header.Set("Content-Type", "application/json")
	rawHistory := readPublishHTTPResponse(http.DefaultClient.Do(rawHistoryRequest))
	rawHistory.want(t, 200)
	var rpc struct {
		Result struct{ StructuredContent invocationHistoryPage }
	}
	if err := json.Unmarshal(rawHistory.body, &rpc); err != nil || len(rpc.Result.StructuredContent.Entries) != lastCount ||
		string(rpc.Result.StructuredContent.Entries[0].Arguments) != ordinary {
		t.Fatalf("submitted numbers changed in the actual MCP history response: %v", err)
	}
	// Hold each admitted HTTP entry point before it consumes the body and routes.
	for i, source := range []invocationInterface{invocationREST, invocationMCP} {
		when := at.Add(time.Duration(i+1) * time.Minute)
		clock.Store(when.UnixNano())
		gate := &arrivalGate{make(chan struct{}), make(chan struct{})}
		nextArrival.Store(gate)
		result := make(chan error, 1)
		go func() {
			if source == invocationREST {
				got := invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, rest, "application/json", []byte(`{"skill":"delayed","input":{}}`))
				if got.err == nil && got.status != 200 {
					got.err = fmt.Errorf("delayed REST invocation returned %d", got.status)
				}
				result <- got.err
				return
			}
			got, err := mcp.CallResult(fixture.ctx, "invoke_skill", cloudInvokeInput{cloudApplicationInput{fixture.namespace}, "delayed", json.RawMessage(`{}`), nil})
			if err == nil && got.IsError {
				err = fmt.Errorf("delayed MCP invocation returned a tool error: %s", got.Text)
			}
			result <- err
		}()
		awaitSignal(t, gate.entered)
		clock.Store(when.Add(7 * time.Second).UnixNano())
		close(gate.resume)
		if err := <-result; err != nil {
			t.Fatal(err)
		}
		lastCount++
		if got := checkRecordCount(lastCount)[lastCount-1]; !got.At.Equal(when) || got.Interface != source {
			t.Fatalf("arrival shifted to later processing: %+v", got)
		}
	}
	restInvoke("Bearer invalid", "bad-auth", ordinary).want(t, 401)
	restInvoke(fixture.foreign, "no-access", ordinary).want(t, 404)
	restInvoke("Bearer "+integrationKeyPrefix+"invalid", "bad-key", ordinary).want(t, 401)
	restInvoke(rest, "malformed", `null`).want(t, 400)
	offlineBearer := signREST(t, restKey(t), fixture.issuer.claims(email))
	fixture.issuer.handler.Store(nil)
	restInvoke(offlineBearer, "issuer-unavailable", ordinary).want(t, 503)
	fixture.issuer.publish(t, fixture.issuer.key)
	invokeHTTPBody(fixture.ctx, fixture.base, "u9-missing", key, "application/json", []byte(`{"skill":"wrong-key-target","input":{}}`)).want(t, 404)
	invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, mcpBearer, "application/json", []byte(`{"skill":"wrong-audience","input":{}}`)).want(t, 401)
	never := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "never-published")
	invokeHTTPBody(fixture.ctx, fixture.base, never, key, "application/json", []byte(`{"skill":"wrong-key-target","input":{}}`)).want(t, 404)
	invokeHTTPBody(fixture.ctx, fixture.base, never, fixture.owner, "application/json", []byte(`{"skill":"unpublished","input":{}}`)).want(t, 409)
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", fixture.namespace)
	restInvoke(rest, "deleting", ordinary).want(t, 409)
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Active' WHERE namespace=$1", fixture.namespace)
	checkRecordCount(lastCount)
	fixture.source.update(t, false)
	waitEligible := func(expected bool) {
		t.Helper()
		eventually(t, "routing availability", func() bool {
			_, ok := fixture.backend.InvokeTarget(fixture.namespace)
			return ok == expected
		})
	}
	waitEligible(false)
	beforeDispatches := dispatches.Load()
	restInvoke(rest, "no-target", ordinary).want(t, 503, "no_eligible_engine")
	lastCount++
	if record := checkRecordCount(lastCount)[lastCount-1]; record.RoutingDecision != invocationRejectedBeforeDispatch ||
		record.Skill != "no-target" || dispatches.Load() != beforeDispatches {
		t.Fatalf("missing target did not record a single pre-dispatch rejection: %+v", record)
	}
	fixture.source.update(t, true)
	waitEligible(true)
	release := holdHistoryWriter(t, history.db)
	defer release()
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET requests_enabled=false WHERE namespace=$1", fixture.namespace)
	beforeWarnings := invocationWarningsSnapshot(&warnings)
	restInvoke(rest, "disabled-rest", ordinary).want(t, 503, "requests_disabled")
	mcpInvoke("disabled-mcp", nil, true, "Requests are disabled")
	if after := invocationWarningsSnapshot(&warnings); beforeWarnings != after || dispatches.Load() != beforeDispatches {
		t.Fatal("disabled calls logged or dispatched")
	}
	checkRecordCount(lastCount)
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET requests_enabled=true WHERE namespace=$1", fixture.namespace)
	restInvoke(rest, "locked", ordinary).want(t, 200)
	if dispatches.Load() != beforeDispatches+1 {
		t.Fatal("append failure prevented a runnable invocation")
	}
	checkRecordCount(lastCount)
	after := invocationWarningsSnapshot(&warnings)
	if !strings.HasPrefix(after, beforeWarnings) {
		t.Fatal("operator log does not contain the prior log")
	}
	var entry struct{ Msg, Namespace, Error string }
	if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(after, beforeWarnings))), &entry); err != nil ||
		entry.Msg != "Could not append application invocation history" || entry.Namespace != fixture.namespace || entry.Error == "" {
		t.Fatalf("append warning did not identify namespace and failure: %+v, %v", entry, err)
	}
	attemptRead := historyREST(t, fixture, key, nil)
	attemptRead.want(t, 401)
}

func invocationWarningsSnapshot(log *operationsLogWarnings) string {
	log.mu.Lock()
	defer log.mu.Unlock()
	return log.data.String()
}

func historyREST(t *testing.T, fixture reviewedPackFixture, bearer string, cursor *string) publishHTTPResult {
	t.Helper()
	path := "/invocation-history"
	if cursor != nil {
		path += "?" + url.Values{"cursor": {*cursor}}.Encode()
	}
	return membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, bearer, http.MethodGet, path, "")
}

func TestPostgresInvocationHistoryPagingIntegration(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Second)
	var clock atomic.Int64
	clock.Store(at.Add(historyRetention - time.Nanosecond).UnixNano())
	fixture := startReviewedPackFixtureWithStartup(t, "invoke_history_paging", func() string { return "[]" }, nil,
		StartupDependencies{invocationClock: func() time.Time { return time.Unix(0, clock.Load()).UTC() }},
		slog.New(slog.DiscardHandler))
	state := stateOf(t, fixture.backend)
	app := historyFixtureApplication(t, fixture.ctx, fixture.db, fixture.namespace)
	const managerEmail, callerEmail = "history-manager@example.test", "history-caller@example.test"
	for email, role := range map[string]ApplicationRole{managerEmail: ManagerRole, callerEmail: CallerRole} {
		membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPut, "/members", memberBody(email, role)).want(t, 204)
	}
	managerREST, callerREST := fixture.issuer.bearer(t, managerEmail), fixture.issuer.bearer(t, callerEmail)
	managerMCP := cloudMCPSession(t, fixture.base, invokeMCPFixtureBearer(t, fixture, managerEmail))
	callerMCP := cloudMCPSession(t, fixture.base, invokeMCPFixtureBearer(t, fixture, callerEmail))
	add := func(skill string) {
		t.Helper()
		if err := state.history.recordInvocation(fixture.ctx, app.historyID, fixtureInvocationEntry(at, skill)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 55 {
		add(fmt.Sprintf("original-%02d", i))
	}
	decodeREST := func(cursor *string) invocationHistoryPage {
		t.Helper()
		return decodeIntegrationResponse[invocationHistoryPage](t, historyREST(t, fixture, managerREST, cursor), 200)
	}
	tool := func(session *mcptest.Session, cursor *string, expectedError string) invocationHistoryPage {
		t.Helper()
		result, err := session.CallResult(fixture.ctx, "list_invocations", cloudInvocationHistoryInput{cloudApplicationInput{fixture.namespace}, invocationSearch{historySearch: historySearch{Cursor: cursor}}})
		if err != nil || result.IsError != (expectedError != "") || !strings.Contains(result.Text, expectedError) {
			t.Fatalf("list_invocations result error=%v text=%q transport=%v", result.IsError, result.Text, err)
		}
		var page invocationHistoryPage
		if expectedError == "" {
			if err := json.Unmarshal(result.Structured, &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	restPage, mcpPage := decodeREST(nil), tool(managerMCP, nil, "")
	if len(restPage.Entries) != 50 || restPage.NextCursor == nil || !reflect.DeepEqual(restPage, mcpPage) {
		t.Fatal("REST and MCP did not return the same initial page")
	}
	principal, err := state.Verifier.VerifyBearer(fixture.ctx, managerREST, "authenticated")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := state.ApplicationInvocationHistory(context.Background(), principal, fixture.namespace, inputValue(invocationSearch{}))
	if err != nil || !reflect.DeepEqual(restPage, shared) {
		t.Fatalf("shared history disagrees with HTTP: %v", err)
	}
	add("new-tie")
	originalTailREST, originalTailMCP := decodeREST(mcpPage.NextCursor), tool(managerMCP, restPage.NextCursor, "")
	if len(originalTailREST.Entries) != 5 || originalTailREST.NextCursor != nil ||
		!reflect.DeepEqual(originalTailREST, originalTailMCP) {
		t.Fatal("cross-interface cursor did not preserve the original traversal")
	}
	for index, record := range originalTailREST.Entries {
		if record.Skill != fmt.Sprintf("original-%02d", 4-index) {
			t.Fatalf("wrong original entry at offset %d: %s", index, record.Skill)
		}
	}
	if page := decodeREST(nil); page.Entries[0].Skill != "new-tie" {
		t.Fatal("refresh did not pick up the concurrent append")
	}
	historyREST(t, fixture, callerREST, restPage.NextCursor).want(t, 403)
	tool(callerMCP, restPage.NextCursor, "permission")
	if err := state.history.recordOperation(fixture.ctx, app.historyID, operationLogEntry{Actor: testissuer.OwnerEmail, At: at.Add(-time.Hour), Action: "old_fixture"}); err != nil {
		t.Fatal(err)
	}
	clock.Store(at.Add(historyRetention).UnixNano())
	before := historyFixturePayloads(t, state.history, invocationsHistory, app.historyID)
	if page := decodeREST(restPage.NextCursor); len(page.Entries) != 0 || page.NextCursor != nil {
		t.Fatal("entries did not expire exactly at 30 days")
	}
	if page := tool(managerMCP, nil, ""); len(page.Entries) != 0 || page.NextCursor != nil {
		t.Fatal("MCP did not honor the same expiry")
	}
	if !bytes.Equal(before, historyFixturePayloads(t, state.history, invocationsHistory, app.historyID)) {
		t.Fatal("logical expiry physically changed history")
	}
	operationLog := readOperationsLog(t, fixture.ctx, fixture.base, fixture.namespace, managerREST)
	for _, entry := range operationLog {
		if entry.Action == "old_fixture" {
			t.Fatal("expired operations entry remained visible")
		}
	}
	membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPut, "/members", memberBody(managerEmail, CallerRole)).want(t, 204)
	historyREST(t, fixture, managerREST, restPage.NextCursor).want(t, 403)
	tool(managerMCP, restPage.NextCursor, "permission")
	membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodDelete, "/members?email="+url.QueryEscape(managerEmail), "").want(t, 204)
	historyREST(t, fixture, managerREST, restPage.NextCursor).want(t, 404)
	tool(managerMCP, restPage.NextCursor, "not found")
}
