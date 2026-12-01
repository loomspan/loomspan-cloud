package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestCloudMCPPromotionIntegration(t *testing.T) {
	destination, observed := startPromotionFixture(t, "promote")
	source := promotionSourceFixture(t, destination)
	promotionMembership(t, source, fixtureMemberEmail, ManagerRole)
	promotionMembership(t, destination, fixtureMemberEmail, ManagerRole)
	source.set(t, "/variables", `{"name":"endpoint","value":"the source supplies this"}`)
	destination.set(t, "/variables", `{"name":"unused","value":"destination variable"}`)
	destination.set(t, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`)

	data := stageArchive(t, source.namespace,
		fmt.Sprintf("loomspan: {executor-config: {%s: {worker: {endpoint: {$var: endpoint}}}}}\n", source.namespace),
		stageEntry{"loomspan/skills/echo.yaml", "name: echo\nexecutor: worker\nconfig: {external: 'external:example'}\n"},
		stageEntry{"references/asset", "preserve authored content"})
	const selected, latestSource, serving = "retained-original", "source-latest", "destination-serving"
	seedPromotionPack(t, source, data, selected)
	seedPromotionPack(t, source, stageArchive(t, source.namespace, "loomspan: {}\n", stageEntry{"asset", "later source revision"}), latestSource)
	seedPromotionPack(t, destination, stageArchive(t, destination.namespace, "loomspan: {}\n"), serving)
	observed.Store(&restartObservation{serving, "promotion-destination-generation"})
	assertPromotionServing(t, destination, serving)
	sourceHistory := retainedPackGET(source, source.namespace, source.owner, "?includeValidation=true")
	reviewedPublicationResponse(sourceHistory).want(t, http.StatusOK)
	sourceLog := readOperationsLog(t, source.ctx, source.base, source.namespace, source.owner)

	expected, err := publicationpack.RewriteNamespace(source.namespace, destination.namespace, data)
	if err != nil {
		t.Fatal(err)
	}
	manager := destination.issuer.bearer(t, fixtureMemberEmail)
	upload := func() stageResult {
		t.Helper()
		response := startReviewedRequest(promotionRequest(destination, manager, source.namespace, selected))
		exchange := destination.next(t, "/internal/v1/validate", expected)
		if exchange.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ALWAYS" || exchange.metadata.VariableValues != nil {
			t.Fatalf("validation ignored destination configuration: %+v", exchange.metadata)
		}
		exchange.reply <- reviewedPackReply{http.StatusOK, invalidEngineReport}
		return readStageResponse(t, response).revision(t, "completed")
	}
	args := promotionArguments(source.namespace, destination.namespace, selected)
	first := upload()
	if first.Validation.EngineReport.Valid || first.Validation.CompletedAt == nil ||
		len(first.Validation.MissingVariables) != 1 || first.Validation.MissingVariables[0].Name != "endpoint" ||
		!strings.Contains(first.Validation.MissingVariables[0].Path, destination.namespace) {
		t.Fatalf("ordinary destination validation differs: %+v", first.Validation)
	}
	assertPromotionRevision(t, destination, first, fixtureMemberEmail)
	initialHistory := retainedPackGET(destination, destination.namespace, destination.owner, "?includeValidation=true")
	verifyPackDownload(t, destination, "stagedRevisionId", first.RevisionID, expected)
	session := fixtureMCP(t, destination, fixtureMemberEmail)
	repeated := mcpDecode[stageResult](t, mcpTool(t, destination, session, "promote_pack", args))
	if !reflect.DeepEqual(first, repeated) {
		t.Fatalf("MCP repeat changed staging feedback: REST %+v, MCP %+v", first, repeated)
	}
	assertPromotionRevision(t, destination, repeated, fixtureMemberEmail)
	if history := retainedPackGET(destination, destination.namespace, destination.owner, "?includeValidation=true"); !bytes.Equal(history.body, initialHistory.body) {
		t.Fatalf("idempotent MCP repeat changed stage history: %s vs %s", history.body, initialHistory.body)
	}
	assertNoPromotionExchange(t, destination)

	ordinary := destination.stage(t, stageArchive(t, destination.namespace, "loomspan: {}\n", stageEntry{"asset", "different destination bytes"}), validEngineReport).
		revision(t, "completed")
	newStage := upload()
	if newStage.RevisionID == first.RevisionID || newStage.RevisionID == ordinary.RevisionID {
		t.Fatalf("promotion after intervening upload reused a revision: %+v", newStage)
	}
	assertPromotionRevision(t, destination, newStage, fixtureMemberEmail)
	verifyPackDownload(t, destination, "stagedRevisionId", newStage.RevisionID, expected)
	verifyPackDownload(t, source, "publicationVersion", selected, data)
	if after := retainedPackGET(source, source.namespace, source.owner, "?includeValidation=true"); !bytes.Equal(after.body, sourceHistory.body) {
		t.Fatalf("source pack history changed: %s", after.body)
	}
	if after := readOperationsLog(t, source.ctx, source.base, source.namespace, source.owner); !reflect.DeepEqual(after, sourceLog) {
		t.Fatal("source operations history changed")
	}
	assertPromotionServing(t, destination, serving)
	assertFixtureVersion(t, source, latestSource)
	assertNoPromotionExchange(t, destination)
}

func TestPostgresPromotionRejectionsIntegration(t *testing.T) {
	destination, observed := startPromotionFixture(t, "promote_rejection")
	source := promotionSourceFixture(t, destination)
	promotionMembership(t, source, fixtureMemberEmail, ManagerRole)
	promotionMembership(t, destination, fixtureMemberEmail, ManagerRole)
	const selected, serving = "original", "destination-serving"
	sourceZIP := stageArchive(t, source.namespace, "loomspan: {}\n")
	sourceRevision := seedPromotionPack(t, source, sourceZIP, selected)
	const unpublished, pending = "never-confirmed", "pending-source"
	sqlExec(t, source.db, `INSERT INTO cloud_publication_requests
		(namespace, request_id, target_version, operation, actor, revision_id, digest, status, pod_uid, instance_id, failure_status, diagnostic)
		SELECT namespace, $3, $4, 'publish', staged_by, revision_id, digest, 'failed', 'fixture', $5, 400, convert_to('fixture failed validation', 'UTF8')
		FROM cloud_staged_revisions WHERE namespace=$1 AND revision_id=$2`,
		source.namespace, sourceRevision.RevisionID, "failed-promotion-source", unpublished, jvmOne)
	sqlExec(t, source.db, `INSERT INTO cloud_publication_requests
		(namespace, request_id, target_version, operation, actor, revision_id, digest)
		SELECT namespace, $3, $4, 'publish', staged_by, revision_id, digest
		FROM cloud_staged_revisions WHERE namespace=$1 AND revision_id=$2`,
		source.namespace, sourceRevision.RevisionID, "pending-promotion-source", pending)
	seedPromotionPack(t, destination, stageArchive(t, destination.namespace, "loomspan: {}\n"), serving)
	observed.Store(&restartObservation{serving, "rejected-promotion-generation"})
	previous := destination.stage(t, stageArchive(t, destination.namespace, "loomspan: {}\n", stageEntry{"asset", "previous review"}), invalidEngineReport).
		revision(t, "completed")
	promotionMembership(t, source, fixtureCallerEmail, CallerRole)
	promotionMembership(t, destination, fixtureCallerEmail, ManagerRole)
	beforeHistory := retainedPackGET(destination, destination.namespace, destination.owner, "?includeValidation=true")
	beforeLog := readOperationsLog(t, destination.ctx, destination.base, destination.namespace, destination.owner)
	beforeFiles := snapshotPromotionFiles(t, destination)
	manager := destination.issuer.bearer(t, fixtureMemberEmail)
	session := fixtureMCP(t, destination, fixtureMemberEmail)
	post := func(target reviewedPackFixture, bearer, version string, status int, message string) {
		t.Helper()
		result := reviewedPublicationResponse(sendStage(http.DefaultClient, promotionRequest(target, bearer, source.namespace, version)))
		result.want(t, status, message)
	}
	post(destination, source.owner, selected, 404, "Application not found.")
	post(destination, destination.owner, selected, 404, "Application not found.")
	caller := destination.issuer.bearer(t, fixtureCallerEmail)
	post(destination, caller, selected, 403, "permission")
	mcpExpectError(t, mcpTool(t, destination, fixtureMCP(t, destination, fixtureCallerEmail), "promote_pack",
		promotionArguments(source.namespace, destination.namespace, selected)), "permission")
	for _, version := range []string{"missing-version", unpublished, pending, serving} {
		post(destination, manager, version, 404, "Retained pack not found.")
	}
	mcpExpectError(t, mcpTool(t, destination, session, "promote_pack",
		promotionArguments(source.namespace, destination.namespace, unpublished)), "Retained pack not found.")

	packFile := filepath.Join(source.root, source.namespace, packFilename(sha256.Sum256(sourceZIP)))
	if err := os.Rename(packFile, packFile+".absent"); err != nil {
		t.Fatal(err)
	}
	post(destination, manager, selected, 404, "Retained pack not found.")
	if err := os.Rename(packFile+".absent", packFile); err != nil {
		t.Fatal(err)
	}
	if after := retainedPackGET(destination, destination.namespace, destination.owner, "?includeValidation=true"); !bytes.Equal(after.body, beforeHistory.body) {
		t.Fatalf("rejected promotion changed staged history: %s", after.body)
	}
	if after := readOperationsLog(t, destination.ctx, destination.base, destination.namespace, destination.owner); !reflect.DeepEqual(after, beforeLog) {
		t.Fatalf("rejected promotion changed operations history: %+v", after)
	}
	if after := snapshotPromotionFiles(t, destination); !reflect.DeepEqual(after, beforeFiles) {
		t.Fatal("rejected promotion changed destination ZIPs")
	}
	if saved := destination.revision(t, previous.RevisionID); !saved.CheckedAt.Equal(*previous.Validation.CompletedAt) {
		t.Fatal("the previous completed validation time changed")
	}
	assertPromotionServing(t, destination, serving)

	longDestination := destination
	longDestination.namespace = createStageApplication(t, longDestination.ctx, longDestination.base, longDestination.owner, strings.Repeat("d", 45))
	promotionMembership(t, longDestination, fixtureMemberEmail, ManagerRole)
	prior := longDestination.stage(t, stageArchive(t, longDestination.namespace, "loomspan: {}\n"), invalidEngineReport).revision(t, "completed")
	longData := stageArchive(t, source.namespace, "loomspan: {}\n",
		stageEntry{"loomspan/skills/skill.yaml", "name: " + strings.Repeat("s", 25)})
	seedPromotionPack(t, source, longData, "long-skill")
	longName := strings.Repeat("a", 1<<16-1-len(source.namespace)-1)
	seedPromotionPack(t, source, stageArchive(t, source.namespace, "loomspan: {}\n", stageEntry{longName, "asset"}), "long-entry-name")
	longHistory := retainedPackGET(longDestination, longDestination.namespace, longDestination.owner, "?includeValidation=true")
	longLog := readOperationsLog(t, longDestination.ctx, longDestination.base, longDestination.namespace, longDestination.owner)
	longFiles := snapshotPromotionFiles(t, longDestination)
	post(longDestination, manager, "long-skill", 400, "exceeds 64 characters")
	mcpExpectError(t, mcpTool(t, longDestination, session, "promote_pack",
		promotionArguments(source.namespace, longDestination.namespace, "long-skill")), "exceeds 64 characters")
	post(longDestination, manager, "long-entry-name", 400, "ZIP entry name exceeds 65535 bytes")
	mcpExpectError(t, mcpTool(t, longDestination, session, "promote_pack",
		promotionArguments(source.namespace, longDestination.namespace, "long-entry-name")), "ZIP entry name exceeds 65535 bytes")
	if after := retainedPackGET(longDestination, longDestination.namespace, longDestination.owner, "?includeValidation=true"); !bytes.Equal(after.body, longHistory.body) {
		t.Fatalf("long-namespace rejection changed the original revision and report: %s", after.body)
	}
	if after := snapshotPromotionFiles(t, longDestination); !reflect.DeepEqual(after, longFiles) {
		t.Fatal("long-namespace rejection changed destination ZIPs")
	}
	if after := readOperationsLog(t, longDestination.ctx, longDestination.base, longDestination.namespace, longDestination.owner); !reflect.DeepEqual(after, longLog) {
		t.Fatal("long-namespace rejection changed operations history")
	}
	assertPromotionRevision(t, longDestination, prior, testissuer.OwnerEmail)
	assertNoPromotionExchange(t, destination)
}

type promotionAccessCounter struct {
	applicationStore
	namespaces []string
}

func (store *promotionAccessCounter) findAccessible(ctx context.Context, email, namespace string, includeSkillRoles bool) (applicationAccess, error) {
	store.namespaces = append(store.namespaces, namespace)
	return store.applicationStore.findAccessible(ctx, email, namespace, includeSkillRoles)
}

type promotionPackReadFunc func(string, [sha256.Size]byte) ([]byte, error)

func (read promotionPackReadFunc) read(namespace string, digest [sha256.Size]byte) ([]byte, error) {
	return read(namespace, digest)
}

type promotionOutcome struct {
	result stageResult
	err    error
}

func TestPostgresPromotionAdmissionIntegration(t *testing.T) {
	destination := startReviewedPackFixture(t, "promote_admission")
	source := promotionSourceFixture(t, destination)
	const selected = "selected"
	data := stageArchive(t, source.namespace, "loomspan: {}\n")
	seedPromotionPack(t, source, data, selected)
	state := stateOf(t, destination.backend)
	operations := *state.Applications
	access := &promotionAccessCounter{applicationStore: operations.store}
	operations.store = access
	state.Applications = &operations
	actualReader := state.packHistory.packs
	reads := 0
	state.packHistory.packs = promotionPackReadFunc(func(namespace string, digest [sha256.Size]byte) ([]byte, error) {
		reads++
		return actualReader.read(namespace, digest)
	})
	caller := verifiedFixtureMember(t, destination.ctx, state, destination.issuer.bearer(t, fixtureMemberEmail))
	do := func(namespace, source, version string) (stageResult, error) {
		return state.Promote(destination.ctx, caller, namespace, inputValue(promotionSelection{source, version}))
	}
	promotionMembership(t, source, fixtureMemberEmail, ManagerRole)
	promotionMembership(t, destination, fixtureMemberEmail, CallerRole)
	if _, err := do(destination.namespace, source.namespace, selected); !errors.Is(err, ErrApplicationForbidden) ||
		!slices.Equal(access.namespaces, []string{destination.namespace}) || reads != 0 {
		t.Fatalf("destination denial observed access=%v reads=%d error=%v", access.namespaces, reads, err)
	}
	promotionMembership(t, destination, fixtureMemberEmail, ManagerRole)
	promotionMembership(t, source, fixtureMemberEmail, CallerRole)
	access.namespaces = nil
	if _, err := do(destination.namespace, source.namespace, selected); !errors.Is(err, ErrApplicationForbidden) ||
		!slices.Equal(access.namespaces, []string{destination.namespace, source.namespace}) || reads != 0 {
		t.Fatalf("source denial observed access=%v reads=%d error=%v", access.namespaces, reads, err)
	}

	promotionMembership(t, source, fixtureMemberEmail, ManagerRole)
	access.namespaces = nil
	entered, release := make(chan struct{}), make(chan struct{})
	state.packHistory.packs = promotionPackReadFunc(func(namespace string, digest [sha256.Size]byte) ([]byte, error) {
		reads++
		close(entered)
		select {
		case <-release:
			return actualReader.read(namespace, digest)
		case <-destination.ctx.Done():
			return nil, destination.ctx.Err()
		}
	})
	outcome := make(chan promotionOutcome, 1)
	go func() {
		result, err := do(destination.namespace, source.namespace, selected)
		outcome <- promotionOutcome{result, err}
	}()
	select {
	case <-entered:
	case <-time.After(6 * time.Second):
		t.Fatal("admitted operation did not enter the retained pack reader")
	}
	promotionMembership(t, source, fixtureMemberEmail, CallerRole)
	close(release)
	expected, err := publicationpack.RewriteNamespace(source.namespace, destination.namespace, data)
	if err != nil {
		t.Fatal(err)
	}
	destination.next(t, "/internal/v1/validate", expected).reply <- reviewedPackReply{http.StatusOK, validEngineReport}
	completed := waitForPromotion(t, outcome)
	if completed.err != nil || completed.result.Validation.Status != "completed" ||
		!slices.Equal(access.namespaces, []string{destination.namespace, source.namespace}) || reads != 1 {
		t.Fatalf("admitted promotion changed after membership downgrade: %+v access=%v reads=%d", completed, access.namespaces, reads)
	}
	if _, err := do(destination.namespace, source.namespace, selected); !errors.Is(err, ErrApplicationForbidden) || reads != 1 {
		t.Fatalf("new request ignored downgrade: %v", err)
	}
	state.packHistory.packs = promotionPackReadFunc(func(namespace string, digest [sha256.Size]byte) ([]byte, error) {
		reads++
		return actualReader.read(namespace, digest)
	})
	seedConfirmedPublication(t, destination.db, destination.namespace, completed.result.RevisionID, "same-app")
	access.namespaces = nil
	result, err := do(destination.namespace, destination.namespace, "same-app")
	if err != nil || !reflect.DeepEqual(result, completed.result) || reads != 2 ||
		!slices.Equal(access.namespaces, []string{destination.namespace}) {
		t.Fatalf("same-application promotion did not reuse admission/revision: %+v %v access=%v reads=%d", result, err, access.namespaces, reads)
	}
	assertNoPromotionExchange(t, destination)
}

func TestPostgresPromotionConcurrencyIntegration(t *testing.T) {
	destination, observed := startPromotionFixture(t, "promote_concurrency")
	source := promotionSourceFixture(t, destination)
	promotionMembership(t, destination, fixtureMemberEmail, ManagerRole)
	promotionMembership(t, source, fixtureMemberEmail, ManagerRole)
	const selected, serving = "same-bytes", "serving"
	data := stageArchive(t, source.namespace, "loomspan: {}\n")
	seedPromotionPack(t, source, data, selected)
	seedPromotionPack(t, destination, stageArchive(t, destination.namespace, "loomspan: {}\n", stageEntry{"asset", "running"}), serving)
	observed.Store(&restartObservation{serving, "concurrent-promotion-generation"})
	args := promotionArguments(source.namespace, destination.namespace, selected)
	manager := destination.issuer.bearer(t, fixtureMemberEmail)
	promoted, err := publicationpack.RewriteNamespace(source.namespace, destination.namespace, data)
	if err != nil {
		t.Fatal(err)
	}
	state := stateOf(t, destination.backend)
	reader := state.packHistory.packs
	var reads atomic.Int32
	var validationOffline atomic.Bool
	originalStaging := state.staging
	state.staging = newStagingOperations(originalStaging.ctx, originalStaging.store, originalStaging.missionTimeout,
		originalStaging.configuredNames, func() (EngineTarget, bool, bool) {
			if validationOffline.Load() {
				return EngineTarget{}, false, false
			}
			return originalStaging.placement()
		}, originalStaging.logger)
	t.Cleanup(state.staging.waitForShutdown)
	overlap := make(chan struct{})
	state.packHistory.packs = promotionPackReadFunc(func(namespace string, digest [sha256.Size]byte) ([]byte, error) {
		if reads.Add(1) == 2 {
			close(overlap)
		}
		return reader.read(namespace, digest)
	})
	destination.backend.runtime.Store(&state)
	rest := startReviewedRequest(promotionRequest(destination, manager, source.namespace, selected))
	exchange := destination.next(t, "/internal/v1/validate", promoted)
	mcp := startMCPCall(destination.ctx, fixtureMCP(t, destination, fixtureMemberEmail), "promote_pack", args)
	select {
	case <-overlap:
	case <-time.After(6 * time.Second):
		t.Fatal("second promotion did not reach the source read while validation was active")
	}
	exchange.reply <- reviewedPackReply{http.StatusOK, validEngineReport}
	checked := readStageResponse(t, rest).revision(t, "completed")
	if repeat := mcpDecode[stageResult](t, awaitMCPCall(t, mcp)); !reflect.DeepEqual(repeat, checked) {
		t.Fatalf("overlapping processes staged different revisions: %+v %+v", repeat, checked)
	}
	assertPromotionRevision(t, destination, checked, fixtureMemberEmail)
	assertPromotionServing(t, destination, serving)
	assertNoPromotionExchange(t, destination)

	sourceNext := stageArchive(t, source.namespace, "loomspan: {}\n", stageEntry{"asset", "new source bytes"})
	seedPromotionPack(t, source, sourceNext, "offline")
	validationOffline.Store(true)
	unavailable := sendStage(http.DefaultClient, promotionRequest(destination, manager, source.namespace, "offline")).revision(t, "unavailable")
	assertPromotionServing(t, destination, serving)
	validationOffline.Store(false)
	rewritten, err := publicationpack.RewriteNamespace(source.namespace, destination.namespace, sourceNext)
	if err != nil {
		t.Fatal(err)
	}
	response := startReviewedRequest(promotionRequest(destination, manager, source.namespace, "offline"))
	destination.next(t, "/internal/v1/validate", rewritten).reply <- reviewedPackReply{http.StatusOK, validEngineReport}
	retried := readStageResponse(t, response).revision(t, "completed")
	if retried.RevisionID != unavailable.RevisionID {
		t.Fatal("retry of accepted stage allocated a new revision")
	}
	assertPromotionRevision(t, destination, retried, fixtureMemberEmail)
	assertPromotionServing(t, destination, serving)
	assertNoPromotionExchange(t, destination)
}

func startPromotionFixture(t *testing.T, suffix string) (reviewedPackFixture, *atomic.Pointer[restartObservation]) {
	t.Helper()
	var observed atomic.Pointer[restartObservation]
	fixture := startReviewedPackFixtureWithInvoke(t, suffix, func() string {
		return restartObservationRows(observed.Load())
	}, func(writer http.ResponseWriter, _ *http.Request) {
		t.Error("promotion made an unexpected Invoke request")
		writer.WriteHeader(http.StatusInternalServerError)
	})
	return fixture, &observed
}

func promotionSourceFixture(t *testing.T, destination reviewedPackFixture) reviewedPackFixture {
	t.Helper()
	source := destination
	source.owner = destination.foreign
	source.namespace = createStageApplication(t, destination.ctx, destination.base, source.owner, "source")
	return source
}

func promotionMembership(t *testing.T, fixture reviewedPackFixture, email string, role ApplicationRole) {
	t.Helper()
	membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPut, "/members", memberBody(email, role)).
		want(t, http.StatusNoContent)
}

func seedPromotionPack(t *testing.T, fixture reviewedPackFixture, data []byte, version string) stageResult {
	t.Helper()
	result := fixture.stage(t, data, invalidEngineReport).revision(t, "completed")
	seedConfirmedPublication(t, fixture.db, fixture.namespace, result.RevisionID, version)
	return result
}

func promotionRequest(fixture reviewedPackFixture, bearer, source, version string) *http.Request {
	request := fixture.request(fixture.ctx, fixture.namespace, "/promotions", fmt.Sprintf(`{"sourceApplicationId":%q,"publicationVersion":%q}`, source, version))
	request.Header.Set("Authorization", bearer)
	return request
}

func promotionArguments(source, destination, version string) mcpArgs {
	return mcpArgs{"sourceApplicationId": source, "destinationApplicationId": destination, "publicationVersion": version}
}

func assertPromotionRevision(t *testing.T, fixture reviewedPackFixture, result stageResult, actor string) {
	t.Helper()
	history := readRetainedHistory(t, fixture, "?includeValidation=true")
	var matches []operationLogEntry
	for _, entry := range readOperationsLog(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner) {
		if entry.Action == "push" && entry.StagedRevisionID == result.RevisionID {
			matches = append(matches, entry)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("staging revision %s has %d pushes, want 1", result.RevisionID, len(matches))
	}
	for _, entry := range history.Staged {
		if entry.RevisionID != result.RevisionID {
			continue
		}
		if !entry.Current || entry.StagedBy != actor || matches[0].Actor != actor ||
			entry.StagedAt.IsZero() || !entry.StagedAt.Equal(matches[0].At) || len(entry.Validation) == 0 {
			t.Fatalf("ordinary staging provenance differs: stage %+v log %+v", entry, matches[0])
		}
		return
	}
	t.Fatalf("staged revision %s was absent from history", result.RevisionID)
}

func assertPromotionServing(t *testing.T, fixture reviewedPackFixture, version string) {
	t.Helper()
	assertFixtureVersion(t, fixture, version)
	target, ok := fixture.backend.PlacementTarget()
	if !ok {
		t.Fatal("the destination engine is unobservable")
	}
	if _, err := fixture.backend.RefreshEngine(fixture.ctx, target.Identity); err != nil {
		t.Fatal(err)
	}
	if status := readLifecycleStatus(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner); status.ServingStatus != "serving" {
		t.Fatalf("promotion changed destination serving state: %+v", status)
	}
	var receipts int
	err := fixture.db.QueryRowContext(fixture.ctx, "SELECT count(*) FROM cloud_publication_requests WHERE namespace=$1", fixture.namespace).Scan(&receipts)
	if err != nil || receipts != 1 {
		t.Fatalf("destination publication receipt count = %d, want 1: %v", receipts, err)
	}
}

func assertNoPromotionExchange(t *testing.T, fixture reviewedPackFixture) {
	t.Helper()
	select {
	case exchange := <-fixture.exchanges:
		t.Fatalf("unexpected engine exchange during promotion: %s", exchange.path)
	default:
	}
}

func snapshotPromotionFiles(t *testing.T, fixture reviewedPackFixture) map[string][sha256.Size]byte {
	t.Helper()
	out := make(map[string][sha256.Size]byte)
	root := filepath.Join(fixture.root, fixture.namespace)
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil {
			out[entry.Name()] = sha256.Sum256(data)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func waitForPromotion(t *testing.T, outcome <-chan promotionOutcome) promotionOutcome {
	t.Helper()
	select {
	case result := <-outcome:
		return result
	case <-time.After(6 * time.Second):
		t.Fatal("promotion did not finish after the engine response")
		return promotionOutcome{}
	}
}
