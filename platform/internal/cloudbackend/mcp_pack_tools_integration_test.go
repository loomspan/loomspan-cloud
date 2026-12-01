package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

func TestCloudMCPQueuedPublishIntegration(t *testing.T) {
	fixture, observed := startRestartFixture(t, "mcp_queued_publish")
	session := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	app := fixture.namespace
	aData := stageArchive(t, app, "loomspan: {}\n", stageEntry{"asset", "A"})
	bData := stageArchive(t, app, "loomspan: {}\n", stageEntry{"asset", "B"})
	a := stageMCPPack(t, fixture, session, aData, validEngineReport)
	b := stageMCPPack(t, fixture, session, bData, validEngineReport)
	first := startMCPCall(fixture.ctx, session, "publish_pack", mcpArgs{"applicationId": app, "selectedRevisionId": a.RevisionID, "currentStagedRevisionId": b.RevisionID})
	fixture.next(t, "/internal/v1/validate", aData).reply <- reviewedPackReply{200, validEngineReport}
	aDispatch := fixture.next(t, "/internal/v1/publish", aData)
	aDispatch.reply <- reviewedPackReply{}
	second := startMCPCall(fixture.ctx, session, "publish_pack", mcpArgs{"applicationId": app, "selectedRevisionId": b.RevisionID})
	var requestID, targetVersion string
	var pod sql.NullString
	eventually(t, "B durably queued", func() bool {
		return fixture.db.QueryRowContext(fixture.ctx, `SELECT request_id, target_version, pod_uid FROM cloud_publication_requests
			WHERE namespace=$1 AND revision_id=$2 AND status='pending'`, app, b.RevisionID).Scan(&requestID, &targetVersion, &pod) == nil && !pod.Valid
	})
	hold := time.NewTimer(31 * time.Second)
	defer hold.Stop()
	select {
	case <-hold.C:
	case result := <-second:
		t.Fatalf("queued MCP Publish returned before its predecessor cleared: %s (%v)", result.result.Structured, result.err)
	case exchange := <-fixture.exchanges:
		t.Fatalf("queued MCP Publish dispatched early: %s", exchange.path)
	case <-fixture.ctx.Done():
		t.Fatal(fixture.ctx.Err())
	}
	pending := mcpDecode[publicationReceipt](t, mcpTool(t, fixture, session, "get_operation_request", mcpArgs{"applicationId": app, "requestId": requestID}))
	if pending.Status != publicationPending || pending.TargetVersion != targetVersion {
		t.Fatalf("B lost its original pending receipt: %+v", pending)
	}
	aResult := mcpDecode[publicationReceipt](t, awaitMCPCall(t, first))
	if aResult.Status != publicationUnconfirmed || aResult.RequestID == "" || aResult.TargetVersion != aDispatch.metadata.PublicationVersion ||
		aResult.Message == nil || !strings.Contains(*aResult.Message, "may still") {
		t.Fatalf("first call did not keep its original ambiguous receipt: %+v", aResult)
	}
	observed.Store(&restartObservation{aDispatch.metadata.PublicationVersion, "generation-A"})
	fixture.next(t, "/internal/v1/validate", bData).reply <- reviewedPackReply{200, validEngineReport}
	bDispatch := fixture.next(t, "/internal/v1/publish", bData)
	bDispatch.reply <- reviewedPackReply{204, ""}
	result := mcpDecode[publicationReceipt](t, awaitMCPCall(t, second))
	if result.Status != publicationSucceeded || result.RequestID != requestID || result.TargetVersion != targetVersion ||
		result.ConfirmedAt == nil || bDispatch.metadata.PublicationVersion != targetVersion || len(fixture.exchanges) != 0 {
		t.Fatalf("original B call did not return confirmed success after one dispatch: %+v", result)
	}
	exact := mcpDecode[publicationReceipt](t, mcpTool(t, fixture, session, "get_operation_request", mcpArgs{"applicationId": app, "requestId": requestID}))
	if exact.RequestID != requestID || exact.Status != publicationSucceeded {
		t.Fatalf("durable B receipt = %+v", exact)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 2)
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
	restartID := assertRestartDispatch(t, fixture, published.TargetVersion, "published-A")
	observed.Store(&restartObservation{published.TargetVersion, "restarted-A"})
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
	if latest.LatestOperation == nil || latest.LatestOperation.RequestID != restartID {
		t.Fatalf("offline latest operation = %+v", latest)
	}
	for _, receipt := range []publicationReceipt{published, failed, restarted} {
		result := mcpDecode[publicationReceipt](t, mcpTool(t, fixture, session, "get_operation_request", mcpArgs{"applicationId": app, "requestId": receipt.RequestID}))
		if result.RequestID != receipt.RequestID || result.Status != receipt.Status || result.TargetVersion != receipt.TargetVersion ||
			(receipt.Message != nil && (result.Message == nil || *result.Message != *receipt.Message)) {
			t.Fatalf("offline by-ID read changed older receipt: %+v", result)
		}
		rest := publicationCall(fixture.ctx, http.MethodGet, fixture.base, app, fixture.issuer.bearer(t, manager), receipt.RequestID).
			operationReceipt(t, http.StatusOK, receipt.Status, receipt.Operation)
		if rest.TargetVersion != result.TargetVersion || rest.RequestID != result.RequestID {
			t.Fatal("REST and MCP by-ID receipts diverged")
		}
	}
}
