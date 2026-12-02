package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func fixtureMCP(t *testing.T, fixture reviewedPackFixture, email string) *mcptest.Session {
	t.Helper()
	claims := fixture.issuer.claims(email)
	claims["aud"] = fixtureCloudOrigin + mcpPath
	return cloudMCPSession(t, fixture.base, signREST(t, fixture.issuer.key, claims))
}

type mcpArgs = map[string]any

func mcpTool(t *testing.T, fixture reviewedPackFixture, session *mcptest.Session, name string, args any) mcptest.ToolResult {
	t.Helper()
	result, err := session.CallResult(fixture.ctx, name, args)
	if err != nil {
		t.Fatalf("%s transport failed: %v", name, err)
	}
	return result
}

func mcpDecode[T any](t *testing.T, result mcptest.ToolResult) T {
	t.Helper()
	var output T
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", result.Text)
	}
	if err := json.Unmarshal(result.Structured, &output); err != nil {
		t.Fatalf("invalid structured tool result: %v", err)
	}
	return output
}

func mcpExpectError(t *testing.T, result mcptest.ToolResult, text string) {
	t.Helper()
	if !result.IsError || !strings.Contains(result.Text, text) {
		t.Fatalf("tool error = %t, message = %q, want %q", result.IsError, result.Text, text)
	}
}

type mcpCallOutcome struct {
	result mcptest.ToolResult
	err    error
}

func startMCPCall(ctx context.Context, session *mcptest.Session, name string, args mcpArgs) <-chan mcpCallOutcome {
	done := make(chan mcpCallOutcome, 1)
	go func() {
		result, err := session.CallResult(ctx, name, args)
		done <- mcpCallOutcome{result, err}
	}()
	return done
}

func awaitMCPCall(t *testing.T, done <-chan mcpCallOutcome) mcptest.ToolResult {
	t.Helper()
	select {
	case answer := <-done:
		if answer.err != nil {
			t.Fatalf("MCP transport failed: %v", answer.err)
		}
		return answer.result
	case <-time.After(8 * time.Second):
		t.Fatal("MCP call did not complete after the engine response")
		return mcptest.ToolResult{}
	}
}

func stageMCPPack(t *testing.T, fixture reviewedPackFixture, session *mcptest.Session, data []byte, report string) stageResult {
	t.Helper()
	done := startMCPCall(fixture.ctx, session, "upload_pack", mcpArgs{"applicationId": fixture.namespace, "zipBase64": base64.StdEncoding.EncodeToString(data)})
	fixture.next(t, "/internal/v1/validate", data).reply <- reviewedPackReply{200, report}
	return mcpDecode[stageResult](t, awaitMCPCall(t, done))
}

func publishMCPPack(t *testing.T, fixture reviewedPackFixture, session *mcptest.Session, args mcpArgs, data []byte, reply reviewedPackReply) mcptest.ToolResult {
	t.Helper()
	done := startMCPCall(fixture.ctx, session, "publish_pack", args)
	fixture.next(t, "/internal/v1/validate", data).reply <- reviewedPackReply{200, validEngineReport}
	fixture.next(t, "/internal/v1/publish", data).reply <- reply
	return awaitMCPCall(t, done)
}

func TestCloudMCPPackTransferIntegration(t *testing.T) {
	fixture := startReviewedPackFixture(t, "mcp_pack_transfer")
	session := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	app := fixture.namespace
	archive := func(contents string) []byte {
		return stageArchive(t, app, "loomspan: {}\n", stageEntry{"asset", contents})
	}
	data := archive(strings.Repeat("a", publicationpack.MaxZIPBytes-len(archive(""))))
	if len(data) != publicationpack.MaxZIPBytes || base64.StdEncoding.EncodedLen(len(data)) <= 1<<20 {
		t.Fatal("maximum ZIP fixture did not exceed the prior encoded request limit")
	}
	files := t.TempDir()
	source, destination := filepath.Join(files, "source.zip"), filepath.Join(files, "download.zip")
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	diskBytes, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	staged := stageMCPPack(t, fixture, session, diskBytes, invalidEngineReport)
	if staged.RevisionID == "" || staged.Validation.Status != "completed" || staged.Validation.CompletedValidation == nil || staged.Validation.EngineReport.Valid {
		t.Fatalf("invalid report was not returned with the staged pack: %+v", staged)
	}
	download := mcpDecode[map[string]string](t, mcpTool(t, fixture, session, "download_pack", mcpArgs{"applicationId": app, "stagedRevisionId": staged.RevisionID}))
	decoded, err := base64.StdEncoding.DecodeString(download["zipBase64"])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, decoded, 0600); err != nil {
		t.Fatal(err)
	}
	readBack, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(diskBytes)
	if !bytes.Equal(diskBytes, readBack) || sha256.Sum256(readBack) != digest || download["sha256"] != hex.EncodeToString(digest[:]) {
		t.Fatal("disk-to-disk companion transfer changed bytes or digest")
	}
	saved := fixture.revision(t, staged.RevisionID)
	duplicate := mcpDecode[stageResult](t, mcpTool(t, fixture, session, "upload_pack", mcpArgs{"applicationId": app, "zipBase64": base64.StdEncoding.EncodeToString(diskBytes)}))
	afterDuplicate := fixture.revision(t, duplicate.RevisionID)
	if len(fixture.exchanges) != 0 || duplicate.RevisionID != staged.RevisionID || !afterDuplicate.StagedAt.Equal(saved.StagedAt) || afterDuplicate.Actor != saved.Actor ||
		duplicate.Validation.CompletedAt == nil || !duplicate.Validation.CompletedAt.Equal(*staged.Validation.CompletedAt) || duplicate.Validation.EngineReport.Valid {
		t.Fatal("identical staged bytes lost the original invalid validation or provenance")
	}
	for _, tc := range []struct{ input, message string }{
		{"!not-base64!", "standard padded base64"},
		{base64.StdEncoding.EncodeToString(make([]byte, publicationpack.MaxZIPBytes+1)), "exceeds 1,000,000 bytes"},
	} {
		mcpExpectError(t, mcpTool(t, fixture, session, "upload_pack", mcpArgs{"applicationId": app, "zipBase64": tc.input}), tc.message)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_staged_revisions", 1)
	if len(fixture.exchanges) != 0 {
		t.Fatal("an invalid upload reached the engine")
	}
	plain := mcpDecode[historyFixtureView](t, mcpTool(t, fixture, session, "list_packs", mcpArgs{"applicationId": app}))
	full := mcpDecode[historyFixtureView](t, mcpTool(t, fixture, session, "list_packs", mcpArgs{"applicationId": app, "includeValidation": true}))
	if len(plain.Staged) != 1 || plain.Staged[0].Validation != nil || len(full.Staged) != 1 ||
		!full.Staged[0].Current || !bytes.Contains(full.Staged[0].Validation, []byte(`"valid":false`)) {
		t.Fatal("optional validation projection changed")
	}
	validate := mcpArgs{"applicationId": app, "stagedRevisionId": staged.RevisionID}
	validation := startMCPCall(fixture.ctx, session, "validate_pack", validate)
	fixture.next(t, "/internal/v1/validate", diskBytes).reply <- reviewedPackReply{200, validEngineReport}
	completed := mcpDecode[stageResult](t, awaitMCPCall(t, validation)).Validation
	if completed.CompletedValidation == nil || !completed.EngineReport.Valid {
		t.Fatal("explicit revalidation did not replace the completed report")
	}
	publication := mcpDecode[publicationReceipt](t, publishMCPPack(t, fixture, session,
		mcpArgs{"applicationId": app, "selectedRevisionId": staged.RevisionID}, diskBytes, reviewedPackReply{204, ""}))
	if publication.Status != publicationSucceeded {
		t.Fatalf("publication status = %s", publication.Status)
	}
	byVersion := mcpDecode[map[string]string](t, mcpTool(t, fixture, session, "download_pack", mcpArgs{"applicationId": app, "publicationVersion": publication.TargetVersion}))
	if byVersion["zipBase64"] != download["zipBase64"] || byVersion["sha256"] != download["sha256"] {
		t.Fatal("published selection did not preserve the ZIP and digest")
	}
	stopPackFixturePlacement(t, fixture)
	unavailable := mcpDecode[stageResult](t, mcpTool(t, fixture, session, "validate_pack", validate))
	if unavailable.Validation.Status != "unavailable" {
		t.Fatalf("offline validation = %+v", unavailable)
	}
	offline := mcpDecode[stageResult](t, mcpTool(t, fixture, session, "upload_pack", mcpArgs{"applicationId": app, "zipBase64": base64.StdEncoding.EncodeToString(archive("new"))}))
	history := mcpDecode[historyFixtureView](t, mcpTool(t, fixture, session, "list_packs", mcpArgs{"applicationId": app, "includeValidation": true}))
	var retained stageValidation
	if len(history.Published) != 1 || !history.Published[0].Current || len(history.Staged) != 2 ||
		history.Staged[0].RevisionID != offline.RevisionID || !history.Staged[0].Current || string(history.Staged[0].Validation) != "null" ||
		history.Staged[1].Current || json.Unmarshal(history.Staged[1].Validation, &retained) != nil || retained.CompletedAt == nil ||
		!retained.CompletedAt.Equal(*completed.CompletedAt) || !retained.EngineReport.Valid {
		t.Fatalf("offline pack metadata changed: %+v", history)
	}
	other := createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "other")
	wrong := mcpTool(t, fixture, session, "download_pack", mcpArgs{"applicationId": other, "stagedRevisionId": staged.RevisionID})
	mcpExpectError(t, wrong, "Retained pack not found.")
	rest := retainedPackGET(fixture, other, fixture.owner, packDownloadQuery("stagedRevisionId", staged.RevisionID))
	expectPackReadError(t, rest, 404)
	if !bytes.Contains(rest.body, []byte(wrong.Text)) {
		t.Fatal("wrong-app selector error differs from REST")
	}
	const caller = "pack-caller@example.test"
	membershipCall(t, fixture.ctx, fixture.base, app, fixture.owner, http.MethodPut, "/members", memberBody(caller, CallerRole)).want(t, 204)
	callerSession := fixtureMCP(t, fixture, caller)
	mcpExpectError(t, mcpTool(t, fixture, callerSession, "download_pack", validate), "permission")
	mcpExpectError(t, mcpTool(t, fixture, callerSession, "upload_pack", mcpArgs{"applicationId": app, "zipBase64": "!"}), "permission")
	foreign := fixtureMCP(t, fixture, "no-access@example.test")
	mcpExpectError(t, mcpTool(t, fixture, foreign, "download_pack", validate), "Application not found.")
}

func TestCloudMCPPublicationBusyIntegration(t *testing.T) {
	var observed atomic.Pointer[restartObservation]
	fixture := startReviewedPackFixtureWithStartup(t, "mcp_publication_busy",
		func() string { return restartObservationRows(observed.Load()) }, nil,
		StartupDependencies{ApplicationHistoryPath: newHistoryFixturePath(t, t.TempDir())}, slog.New(slog.DiscardHandler))
	session := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	app := fixture.namespace
	aData := stageArchive(t, app, "loomspan: {}\n", stageEntry{"asset", "A"})
	bData := stageArchive(t, app, "loomspan: {}\n", stageEntry{"asset", "B"})
	a := stageMCPPack(t, fixture, session, aData, validEngineReport)
	b := stageMCPPack(t, fixture, session, bData, validEngineReport)
	firstCtx, cancelFirst := context.WithCancel(fixture.ctx)
	defer cancelFirst()
	first := startReviewedRequest(fixture.request(firstCtx, app, "/publish",
		fmt.Sprintf(`{"selectedRevisionId":%q,"currentStagedRevisionId":%q}`, a.RevisionID, b.RevisionID)))
	fixture.next(t, "/internal/v1/validate", aData).reply <- reviewedPackReply{200, validEngineReport}
	dispatch := fixture.next(t, "/internal/v1/publish", aData)
	var requestID string
	if err := fixture.db.QueryRowContext(fixture.ctx,
		`SELECT request_id FROM cloud_publication_requests WHERE namespace=$1 AND status='pending'`, app).Scan(&requestID); err != nil {
		t.Fatal(err)
	}

	assertBusy := func(tool string, args mcpArgs) {
		t.Helper()
		ctx, cancel := context.WithTimeout(fixture.ctx, 2*time.Second)
		defer cancel()
		result, err := session.CallResult(ctx, tool, args)
		var busy publicationSelection
		if err != nil || !result.IsError || json.Unmarshal(result.Structured, &busy) != nil ||
			busy.Code != "publication_in_progress" || busy.RequestID != requestID {
			t.Fatalf("expected immediate busy error for %s: %+v (%v)", requestID, result, err)
		}
	}
	appArg := mcpArgs{"applicationId": app}
	publishB := mcpArgs{"applicationId": app, "selectedRevisionId": b.RevisionID}
	assertBusy("publish_pack", publishB)
	assertBusy("restart_application", appArg)
	cancelFirst()
	if result := <-first; result.err == nil {
		t.Fatalf("canceled caller returned HTTP %d", result.status)
	}
	assertBusy("publish_pack", publishB)
	const lowerRole = "busy-caller@example.test"
	membershipCall(t, fixture.ctx, fixture.base, app, fixture.owner, http.MethodPut, "/members", memberBody(lowerRole, CallerRole)).want(t, 204)
	lower := mcpTool(t, fixture, fixtureMCP(t, fixture, lowerRole), "restart_application", appArg)
	mcpExpectError(t, lower, "permission")
	if bytes.Contains(lower.Structured, []byte(requestID)) || strings.Contains(lower.Text, requestID) {
		t.Fatal("Caller learned the Manager's active request identity")
	}
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", app)
	deleting := reviewedPublicationResponse(sendStage(http.DefaultClient, restartRequest(fixture)))
	deleting.want(t, http.StatusConflict, "Deleting")
	if bytes.Contains(deleting.body, []byte(requestID)) {
		t.Fatal("Deleting application exposed an active request identity")
	}
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Active' WHERE namespace=$1", app)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)
	if len(fixture.exchanges) != 0 {
		t.Fatal("overlapping request reached the engine")
	}
	var attempts []operationLogEntry
	for _, entry := range readOperationsLog(t, fixture.ctx, fixture.base, app, fixture.owner) {
		if entry.Action == publicationOperationPublish || entry.Action == publicationOperationRestart {
			attempts = append(attempts, entry)
		}
	}
	if len(attempts) != 1 || attempts[0].RequestID != requestID || attempts[0].Event != "accepted" {
		t.Fatalf("overlap added a publication log event: %+v", attempts)
	}
	other := fixture
	other.namespace = createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "other")
	otherData := stageArchive(t, other.namespace, "loomspan: {}\n", stageEntry{"asset", "independent"})
	otherPack := stageMCPPack(t, other, session, otherData, validEngineReport)
	publishRetainedFixturePack(t, other, otherPack.RevisionID, otherData, http.StatusNoContent)
	dispatch.reply <- reviewedPackReply{204, ""}
	firstReceipt := awaitFixtureReceipt(t, fixture, requestID, publicationSucceeded)
	observed.Store(&restartObservation{firstReceipt.TargetVersion, "original"})

	restart := startMCPCall(fixture.ctx, session, "restart_application", appArg)
	restartDispatch := fixture.next(t, "/internal/v1/publish", aData)
	restartID := assertRestartDispatch(t, fixture, firstReceipt.TargetVersion)
	assertRESTBusy := func(request *http.Request) {
		t.Helper()
		ctx, cancel := context.WithTimeout(fixture.ctx, 2*time.Second)
		defer cancel()
		response := reviewedPublicationResponse(sendStage(http.DefaultClient, request.WithContext(ctx)))
		var busy publicationSelection
		response.want(t, http.StatusConflict, "publication_in_progress")
		if err := json.Unmarshal(response.body, &busy); err != nil || busy.RequestID != restartID {
			t.Fatalf("REST overlap did not expose active Restart %q: %s (%v)", restartID, response.body, err)
		}
	}
	assertRESTBusy(fixture.publish(b.RevisionID, ""))
	assertRESTBusy(restartRequest(fixture))
	restartDispatch.reply <- reviewedPackReply{204, ""}
	if result := mcpDecode[publicationReceipt](t, awaitMCPCall(t, restart)); result.Status != publicationSucceeded ||
		result.RequestID != restartID || result.TargetVersion != firstReceipt.TargetVersion {
		t.Fatalf("original Restart yielded %+v", result)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 3)

	unknown := publishMCPPack(t, fixture, session, publishB, bData, reviewedPackReply{})
	var failed publicationReceipt
	if err := json.Unmarshal(unknown.Structured, &failed); err != nil || !unknown.IsError ||
		failed.Status != publicationUnknown || failed.RequestID == "" || failed.Message == nil || *failed.Message != publicationReplyLostMessage {
		t.Fatalf("MCP unknown did not include its terminal receipt: %+v (%v)", unknown, err)
	}
	byID := mcpDecode[publicationReceipt](t, mcpTool(t, fixture, session, "get_operation_request", mcpArgs{"applicationId": app, "requestId": failed.RequestID}))
	latest := mcpDecode[latestOperationView](t, mcpTool(t, fixture, session, "get_latest_operation", appArg)).LatestOperation
	if byID.Status != publicationUnknown || byID.Message == nil || *byID.Message != *failed.Message ||
		latest == nil || latest.RequestID != failed.RequestID || latest.Status != publicationUnknown {
		t.Fatalf("MCP unknown read mismatch: by-ID %+v, latest %+v", byID, latest)
	}
	assertFixtureVersion(t, fixture, firstReceipt.TargetVersion)
}
func TestCloudMCPReviewedPublishIntegration(t *testing.T) {
	fixture, observed := startRestartFixture(t, "mcp_reviewed_publish")
	app := fixture.namespace
	const manager = "mcp-publisher@example.test"
	membershipCall(t, fixture.ctx, fixture.base, app, fixture.owner, http.MethodPut, "/members", memberBody(manager, ManagerRole)).want(t, 204)
	session := fixtureMCP(t, fixture, manager)
	appArg := mcpArgs{"applicationId": app}
	selection := func(selected, current string) mcpArgs {
		args := mcpArgs{"applicationId": app, "selectedRevisionId": selected}
		if current != "" {
			args["currentStagedRevisionId"] = current
		}
		return args
	}
	publicationError := func(tool string, args mcpArgs, code string) publicationSelection {
		t.Helper()
		result := mcpTool(t, fixture, session, tool, args)
		var warning publicationSelection
		if !result.IsError || json.Unmarshal(result.Structured, &warning) != nil || warning.Code != code ||
			warning.Message == "" || !strings.Contains(result.Text, warning.Message) || bytes.Contains(result.Structured, []byte(`"requestId"`)) {
			t.Fatalf("%s missing structured %s outcome: %+v", tool, code, result)
		}
		return warning
	}
	publicationError("restart_application", appArg, "not_yet_published")
	publicationError("publish_pack", selection("unused", ""), "no_staged_revision")
	if before := mcpDecode[latestOperationView](t, mcpTool(t, fixture, session, "get_latest_operation", appArg)); before.LatestOperation != nil {
		t.Fatal("a precondition error allocated an operation")
	}
	archive := func(label string) []byte {
		return stageArchive(t, app, "loomspan: {}\n", stageEntry{"asset", label})
	}
	aBytes, bBytes, cBytes := archive("A"), archive("B"), archive("C")
	a := stageMCPPack(t, fixture, session, aBytes, validEngineReport)
	b := stageMCPPack(t, fixture, session, bBytes, validEngineReport)
	if warning := publicationError("publish_pack", selection(a.RevisionID, ""), "stale_selection"); warning.SelectedRevisionID != a.RevisionID || warning.CurrentStagedRevisionID != b.RevisionID {
		t.Fatalf("initial warning = %+v", warning)
	}
	c := stageMCPPack(t, fixture, session, cBytes, validEngineReport)
	if warning := publicationError("publish_pack", selection(a.RevisionID, b.RevisionID), "stale_selection"); warning.SelectedRevisionID != a.RevisionID || warning.CurrentStagedRevisionID != c.RevisionID {
		t.Fatalf("fresh warning = %+v", warning)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 0)
	if len(fixture.exchanges) != 0 {
		t.Fatal("publication preconditions dispatched engine work")
	}
	published := mcpDecode[publicationReceipt](t, publishMCPPack(t, fixture, session,
		selection(a.RevisionID, c.RevisionID), aBytes, reviewedPackReply{204, ""}))
	if published.Status != publicationSucceeded || published.RequestID == "" || published.ConfirmedAt == nil ||
		currentStage(t, fixture.db, app) != c.RevisionID {
		t.Fatalf("confirming retained A did not preserve staged C: %+v", published)
	}
	observed.Store(&restartObservation{published.TargetVersion, "published-A"})
	done := mcpDecode[publicationSelection](t, mcpTool(t, fixture, session, "publish_pack", selection(a.RevisionID, c.RevisionID)))
	if done.Code != "already_published" {
		t.Fatalf("repeat A Publish outcome = %+v", done)
	}
	bPath := filepath.Join(fixture.root, app, packFilename(fixture.revision(t, b.RevisionID).Digest))
	if err := os.Remove(bPath); err != nil {
		t.Fatal(err)
	}
	if warning := publicationError("publish_pack", selection(b.RevisionID, c.RevisionID), ""); !strings.Contains(warning.Message, "Re-upload") {
		t.Fatalf("evicted selection = %+v", warning)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)
	if len(fixture.exchanges) != 0 {
		t.Fatal("already published or evicted selection dispatched engine work")
	}
	const diagnostic = "  The engine rejected this pack.\r\n"
	failedTool := publishMCPPack(t, fixture, session, selection(c.RevisionID, ""), cBytes, reviewedPackReply{409, diagnostic})
	var failed publicationReceipt
	if !failedTool.IsError || failedTool.Text != diagnostic || json.Unmarshal(failedTool.Structured, &failed) != nil ||
		failed.Status != publicationFailed || failed.RequestID == "" || failed.TargetVersion == "" ||
		failed.Message == nil || *failed.Message != diagnostic {
		t.Fatalf("engine rejection did not retain the original receipt and message: %+v", failedTool)
	}
	restartCall := startMCPCall(fixture.ctx, session, "restart_application", appArg)
	restartDispatch := fixture.next(t, "/internal/v1/publish", aBytes)
	restartID := assertRestartDispatch(t, fixture, published.TargetVersion)
	restartDispatch.reply <- reviewedPackReply{204, ""}
	restarted := mcpDecode[publicationReceipt](t, awaitMCPCall(t, restartCall))
	if restarted.Status != publicationSucceeded || restarted.Operation != publicationOperationRestart ||
		restarted.TargetVersion != published.TargetVersion || restarted.RequestID != restartID || restarted.RequestID == published.RequestID {
		t.Fatalf("Restart outcome = %+v", restarted)
	}
	stopPackFixturePlacement(t, fixture)
	history := mcpDecode[historyFixtureView](t, mcpTool(t, fixture, session, "list_packs", appArg))
	if len(history.Staged) != 2 || history.Staged[0].RevisionID != c.RevisionID || !history.Staged[0].Current ||
		history.Staged[1].RevisionID != a.RevisionID || history.Staged[1].Current ||
		history.Staged[0].StagedBy != manager || len(history.Published) != 1 || !history.Published[0].Current ||
		history.Published[0].PublishedBy != manager || history.Published[0].Version != published.TargetVersion {
		t.Fatalf("offline history lost Manager attribution or independent markers: %+v", history)
	}
	latest := mcpDecode[latestOperationView](t, mcpTool(t, fixture, session, "get_latest_operation", appArg))
	if latest.LatestOperation == nil || latest.LatestOperation.RequestID != restartID ||
		latest.LatestOperation.Status != publicationSucceeded || latest.LatestOperation.TargetVersion != published.TargetVersion {
		t.Fatalf("offline latest operation = %+v", latest)
	}
	restStatus := readLifecycleStatus(t, fixture.ctx, fixture.base, app, fixture.issuer.bearer(t, manager))
	mcpStatus := mcpDecode[applicationStatusView](t, mcpTool(t, fixture, session, "get_application_status", appArg))
	for _, status := range []applicationStatusView{restStatus, mcpStatus} {
		if status.ServingStatus != "temporarily_unavailable" || status.LatestOperation == nil ||
			status.LatestOperation.Status != publicationSucceeded || status.LatestOperation.RequestID != restartID ||
			status.LatestOperation.TargetVersion != published.TargetVersion || status.LastConfirmation == nil ||
			status.LastConfirmation.Operation != publicationOperationRestart || restarted.ConfirmedAt == nil ||
			!status.LastConfirmation.ConfirmedAt.Equal(*restarted.ConfirmedAt) {
			t.Fatalf("offline Restart status = %+v", status)
		}
	}
	if len(fixture.exchanges) != 0 {
		t.Fatal("Restart or offline status dispatched an extra engine request")
	}
	for _, receipt := range []publicationReceipt{published, failed, restarted} {
		result := mcpDecode[publicationReceipt](t, mcpTool(t, fixture, session, "get_operation_request", mcpArgs{"applicationId": app, "requestId": receipt.RequestID}))
		if result.RequestID != receipt.RequestID || result.Status != receipt.Status || result.TargetVersion != receipt.TargetVersion ||
			(receipt.Message != nil && (result.Message == nil || *result.Message != *receipt.Message)) {
			t.Fatalf("offline by-ID read changed older receipt: %+v", result)
		}
		rest := publicationCall(fixture.ctx, http.MethodGet, fixture.base, app, fixture.issuer.bearer(t, manager), receipt.RequestID).
			operationReceipt(t, http.StatusOK, receipt.Status, receipt.Operation)
		if rest.TargetVersion != result.TargetVersion || rest.RequestID != result.RequestID ||
			(rest.ConfirmedAt != nil && (result.ConfirmedAt == nil || !result.ConfirmedAt.Equal(*rest.ConfirmedAt))) {
			t.Fatal("REST and MCP by-ID receipts diverged")
		}
	}
}
