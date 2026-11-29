package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type validateJob struct {
	response chan string
	canceled <-chan struct{}
	pack     []byte
	settings applicationclient.RuntimeSettings
}

func TestPostgresStagingIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 55*time.Second)
	defer cancel()
	isolate := postgresIsolate(t, ctx, postgresFixtureSettings(t))
	t.Run("upgrade a v2 app", func(t *testing.T) {
		db := openFixture(t, ctx, isolate(t, "stage_upgrade"))
		defer db.Close()
		prior := fstest.MapFS{}
		for _, name := range []string{"00001_backend_baseline.sql", "00002_owner_applications.sql"} {
			data, err := migrationFiles.ReadFile("migrations/" + name)
			if err != nil {
				t.Fatal(err)
			}
			prior[name] = &fstest.MapFile{Data: data}
		}
		if err := runMigrations(ctx, db, prior); err != nil {
			t.Fatal(err)
		}
		sqlExec(t, db, "INSERT INTO cloud_owners (email) VALUES ($1)", testissuer.OwnerEmail)
		sqlExec(t, db, "INSERT INTO cloud_applications (namespace, owner_id, slug) VALUES ($1,1,'sales')", stageNamespace)
		if err := migratePostgres(ctx, db); err != nil {
			t.Fatal(err)
		}
		app, err := (postgresApplicationStore{db}).findOwned(ctx, testissuer.OwnerEmail, stageNamespace)
		if err != nil || app.CurrentPublicationRequestID != nil || app.CurrentStagedRevision != nil || app.MissionTimeoutOverride != nil {
			t.Fatalf("upgraded application = %+v, %v", app, err)
		}
		assertCount(t, db, "SELECT count(*) FROM goose_db_version WHERE version_id = 3 AND is_applied", 1)
	})
	t.Run("durable staging, concurrency and retry", func(t *testing.T) {
		fixture := isolate(t, "stage")
		issuer := newRESTIssuer(t)
		root := t.TempDir()
		backend := New()
		tls := makeStageTLS(t)
		jobs := make(chan validateJob, 8)
		var engineCalls atomic.Int32
		peer := tls.peer(t, stageObservationPeer(backend, jvmOne, nil, func(w http.ResponseWriter, r *http.Request) {
			engineCalls.Add(1)
			job := validateJob{response: make(chan string, 1), canceled: r.Context().Done()}
			parts, err := r.MultipartReader()
			if err != nil {
				t.Error(err)
				return
			}
			pack, err := parts.NextPart()
			if err != nil {
				t.Error(err)
				return
			}
			job.pack, err = io.ReadAll(pack)
			if err != nil {
				t.Error(err)
				return
			}
			metadata, err := parts.NextPart()
			if err != nil {
				t.Error(err)
				return
			}
			var envelope struct {
				RuntimeSettings applicationclient.RuntimeSettings
			}
			if err := json.NewDecoder(metadata).Decode(&envelope); err != nil {
				t.Error(err)
				return
			}
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Error(err)
				return
			}
			job.settings = envelope.RuntimeSettings
			select {
			case jobs <- job:
			case <-r.Context().Done():
				return
			}
			select {
			case body := <-job.response:
				if body == "" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				fmt.Fprint(w, body)
			case <-r.Context().Done():
			}
		}))
		engine := tls.client(t, peer, backend.proxy.expectedVersion)
		source := controlledStagePodSource()
		setStageObserver(backend, engine, source.run)
		base, stop := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
		db := stateOf(t, backend).DB
		bearer := issuer.bearer(t, testissuer.OwnerEmail)
		namespace := createStageApplication(t, ctx, base, bearer, "sales")
		otherNamespace := createStageApplication(t, ctx, base, bearer, "other")
		sqlExec(t, db, "UPDATE cloud_applications SET trace_persistence='ALWAYS' WHERE namespace=$1", namespace)
		data := func(label string) []byte {
			return stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
		}
		upload := func(ctx context.Context, pack []byte) stageHTTPResult {
			return sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(pack)))
		}
		async := func(ctx context.Context, pack []byte) <-chan stageHTTPResult {
			out := make(chan stageHTTPResult, 1)
			go func() { out <- upload(ctx, pack) }()
			return out
		}

		packA := data("A")
		offline := upload(ctx, packA).revision(t, "unavailable")
		digestA := sha256.Sum256(packA)
		pathA := filepath.Join(root, namespace, packFilename(digestA))
		infoA, err := os.Stat(pathA)
		if err != nil {
			t.Fatal(err)
		}
		storedA, err := os.ReadFile(pathA)
		if err != nil || !bytes.Equal(packA, storedA) {
			t.Fatalf("stored ZIP did not preserve exact bytes: %v", err)
		}
		keyA := revisionKey{namespace, offline.RevisionID}
		revisionA, err := lookupStagedRevision(ctx, db, keyA)
		if err != nil || revisionA.Digest != digestA || revisionA.FormatVersion != 1 ||
			revisionA.Actor != testissuer.OwnerEmail || revisionA.StagedAt.IsZero() || revisionA.Report != nil ||
			revisionA.CheckedAt != nil || currentStage(t, db, namespace) != keyA.id || engineCalls.Load() != 0 {
			t.Fatalf("offline durable revision = %+v, %v", revisionA, err)
		}
		servingRequest := seedConfirmedPublication(t, db, namespace, keyA.id, "serving")
		retained, err := (packStore{root}).read(namespace, revisionA.Digest)
		if err != nil || !bytes.Equal(retained, packA) {
			t.Fatalf("selected verified ZIP read differs from original: %v", err)
		}
		if _, err := lookupStagedRevision(ctx, db, revisionKey{otherNamespace, keyA.id}); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("another namespace resolved staged revision: %v", err)
		}
		if _, err := db.ExecContext(ctx, "UPDATE cloud_applications SET current_staged_revision=$1 WHERE namespace=$2", keyA.id, otherNamespace); err == nil {
			t.Fatal("database allowed another namespace to select the revision")
		}
		source.update(t, true)
		waitStagePlacement(t, backend)

		requestCtx, cancelRequest := context.WithCancel(ctx)
		defer cancelRequest()
		firstUpload := async(requestCtx, packA)
		jobA := awaitValidateJob(t, jobs)
		if !bytes.Equal(jobA.pack, packA) || jobA.settings.ExecutionTrace.Persistence != "ALWAYS" {
			t.Fatal("Stage sent different bytes or ignored the application's saved trace policy")
		}
		duplicateGate, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer duplicateGate.Rollback()
		if _, err := lockOwnedApplication(ctx, duplicateGate, namespace, testissuer.OwnerEmail); err != nil {
			t.Fatal(err)
		}
		duplicateA := async(ctx, packA)
		awaitStagingRowWait(t, ctx, db, 1)
		secondDuplicateA := async(ctx, packA)
		awaitStagingRowWait(t, ctx, db, 2)
		cancelRequest()
		if first := readStageResponse(t, firstUpload); !errors.Is(first.err, context.Canceled) {
			t.Fatalf("first waiter cancellation = %v", first.err)
		}
		select {
		case <-jobA.canceled:
			t.Fatal("disconnecting a waiter canceled admitted validation")
		default:
		}
		if err := duplicateGate.Commit(); err != nil {
			t.Fatal(err)
		}
		packB := data("B")
		inFlightB := async(ctx, packB)
		jobB := awaitValidateJob(t, jobs)
		jobB.response <- strings.Replace(invalidEngineReport, "Unknown executor", "Unknown\\u0000executor", 1)
		resultsB := readStageResponse(t, inFlightB)
		revisionB := resultsB.revision(t, "completed")
		if revisionB.Validation.EngineReport.Valid || !strings.Contains(string(resultsB.body), "\\u0000") ||
			currentStage(t, db, namespace) != revisionB.RevisionID {
			t.Fatalf("B invalid result or current stage = %s", resultsB.body)
		}
		jobA.response <- validEngineReport
		resultsA := readStageResponse(t, duplicateA)
		if stageA := resultsA.revision(t, "completed"); stageA.RevisionID != keyA.id ||
			!stageA.Validation.EngineReport.Valid || currentStage(t, db, namespace) != revisionB.RevisionID {
			t.Fatal("a superseded validation escaped its original staged revision")
		}
		if second := readStageResponse(t, secondDuplicateA); second.status != 200 || !bytes.Equal(second.body, resultsA.body) {
			t.Fatalf("simultaneous identical uploads did not receive the same response: %s / %s", resultsA.body, second.body)
		}
		if replay := upload(ctx, packB); !bytes.Equal(replay.body, resultsB.body) || engineCalls.Load() != 2 {
			t.Fatalf("saved invalid report was not replayed: %s", replay.body)
		}
		finishedA, err := lookupStagedRevision(ctx, db, keyA)
		if err != nil || finishedA.Report == nil || !finishedA.Report.EngineReport.Valid || finishedA.CheckedAt == nil ||
			finishedA.Actor != revisionA.Actor || !finishedA.StagedAt.Equal(revisionA.StagedAt) {
			t.Fatalf("superseded durable A feedback = %+v, %v", finishedA, err)
		}

		restaging := async(ctx, packA)
		awaitValidateJob(t, jobs).response <- validEngineReport
		restaged := readStageResponse(t, restaging).revision(t, "completed")
		updated, err := os.Stat(pathA)
		if err != nil || !os.SameFile(infoA, updated) || !updated.ModTime().Equal(infoA.ModTime()) || restaged.RevisionID == keyA.id {
			t.Fatalf("older original did not retain file identity with new revision: %v", err)
		}
		upload(ctx, packA).revision(t, "completed")
		if engineCalls.Load() != 3 {
			t.Fatal("saved completed valid report dispatched again")
		}
		app, err := (postgresApplicationStore{db}).findOwned(ctx, testissuer.OwnerEmail, namespace)
		if err != nil || app.CurrentPublicationRequestID == nil || *app.CurrentPublicationRequestID != servingRequest {
			t.Fatal("Stage changed the publication pointer")
		}

		beforeDiagnosticsLimit := readStagedFeedback(t, db, namespace, restaged.RevisionID)
		var diagnosticSkill strings.Builder
		fmt.Fprintf(&diagnosticSkill, "name: echo\nexecutor: echo\nconfig:\n  base: &reference\n    ? %s\n    : {$var: v}\n", strings.Repeat("v", 256<<10))
		for i := range 127 {
			fmt.Fprintf(&diagnosticSkill, "  item-%d: *reference\n", i)
		}
		largeDiagnostics := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/size.yaml", diagnosticSkill.String()})
		diagnosticsRejection := upload(ctx, largeDiagnostics)
		assertMessage(t, diagnosticsRejection.status, diagnosticsRejection.header.Get("Content-Type"), diagnosticsRejection.body, 400)
		if !bytes.Contains(diagnosticsRejection.body, []byte(`"reason":"variable-diagnostics-too-large"`)) {
			t.Fatalf("diagnostic limit response = %s", diagnosticsRejection.body)
		}
		if currentStage(t, db, namespace) != restaged.RevisionID || engineCalls.Load() != 3 ||
			readStagedFeedback(t, db, namespace, restaged.RevisionID) != beforeDiagnosticsLimit {
			t.Fatal("diagnostic limit rejection changed the revision or completed feedback or called Java")
		}
		if _, err := os.Stat(filepath.Join(root, namespace, packFilename(sha256.Sum256(largeDiagnostics)))); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("diagnostic limit rejection created a pack path: %v", err)
		}

		packC := data("file write failure")
		failedDigest := sha256.Sum256(packC)
		if err := os.Mkdir(filepath.Join(root, namespace, packFilename(failedDigest)), 0700); err != nil {
			t.Fatal(err)
		}
		denied := upload(ctx, packC)
		assertMessage(t, denied.status, denied.header.Get("Content-Type"), denied.body, 503)
		if currentStage(t, db, namespace) != restaged.RevisionID || engineCalls.Load() != 3 {
			t.Fatal("failed file write changed the staged pointer or called Java")
		}

		oversizedPack := data("oversized engine feedback")
		oversized := async(ctx, oversizedPack)
		awaitValidateJob(t, jobs).response <- validEngineReport + strings.Repeat(" ", (16<<20)-len(validEngineReport)+1)
		oversizedResult := readStageResponse(t, oversized).revision(t, "unavailable")
		oversizedKey := revisionKey{namespace, oversizedResult.RevisionID}
		savedOversized, err := lookupStagedRevision(ctx, db, oversizedKey)
		if err != nil || savedOversized.Report != nil || savedOversized.CheckedAt != nil ||
			currentStage(t, db, namespace) != oversizedKey.id {
			t.Fatalf("oversized Java response did not leave the new revision staged without feedback: %+v, %v", savedOversized, err)
		}
		retryOversized := async(ctx, oversizedPack)
		awaitValidateJob(t, jobs).response <- validEngineReport
		if retried := readStageResponse(t, retryOversized).revision(t, "completed"); retried.RevisionID != oversizedKey.id {
			t.Fatal("retry after an oversized Java response replaced the revision")
		}

		packD := data("feedback save failure")
		sqlExec(t, db, "CREATE FUNCTION fixture_reject_report() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''fixture report store failure''; END;'")
		sqlExec(t, db, "CREATE TRIGGER fixture_reject_report BEFORE UPDATE OF completed_report ON cloud_staged_revisions FOR EACH ROW EXECUTE FUNCTION fixture_reject_report()")
		incomplete := async(ctx, packD)
		awaitValidateJob(t, jobs).response <- validEngineReport
		noReport := readStageResponse(t, incomplete).revision(t, "unavailable")
		if currentStage(t, db, namespace) != noReport.RevisionID {
			t.Fatal("failed report save unstaged the pack")
		}
		sqlExec(t, db, "DROP TRIGGER fixture_reject_report ON cloud_staged_revisions")
		retry := async(ctx, packD)
		awaitValidateJob(t, jobs).response <- validEngineReport
		if retryResult := readStageResponse(t, retry).revision(t, "completed"); retryResult.RevisionID != noReport.RevisionID {
			t.Fatal("failed report save changed the revision during retry")
		}

		packE := data("process restart before report")
		inFlight := async(ctx, packE)
		interrupted := awaitValidateJob(t, jobs)
		incompleteID := currentStage(t, db, namespace)
		keyE := revisionKey{namespace, incompleteID}
		old, err := lookupStagedRevision(ctx, db, keyE)
		if err != nil || old.Report != nil {
			t.Fatalf("pre-restart revision = %+v, %v", old, err)
		}
		stop()
		_ = readStageResponse(t, inFlight)
		awaitSignal(t, interrupted.canceled)

		backend = New()
		engine = tls.client(t, peer, backend.proxy.expectedVersion)
		source = controlledStagePodSource()
		setStageObserver(backend, engine, source.run)
		base, _ = stageSQLBackend(t, ctx, backend, fixture, root, issuer)
		db = stateOf(t, backend).DB
		source.update(t, true)
		waitStagePlacement(t, backend)
		retry = async(ctx, packE)
		awaitValidateJob(t, jobs).response <- validEngineReport
		if recovered := readStageResponse(t, retry).revision(t, "completed"); recovered.RevisionID != incompleteID {
			t.Fatal("process restart replaced the staged revision")
		}
		saved, err := lookupStagedRevision(ctx, db, keyE)
		if err != nil || saved.Report == nil || saved.CheckedAt == nil ||
			saved.Actor != old.Actor || !saved.StagedAt.Equal(old.StagedAt) {
			t.Fatalf("post-restart persisted stage = %+v, %v", saved, err)
		}
		preservedReport := readStagedFeedback(t, db, namespace, incompleteID)

		row, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer row.Rollback()
		if _, err := lockOwnedApplication(ctx, row, namespace, testissuer.OwnerEmail); err != nil {
			t.Fatal(err)
		}
		preDeletion := engineCalls.Load()
		queuedPack := data("queued before Deleting")
		queued := async(ctx, queuedPack)
		awaitStagingRowWait(t, ctx, db, 1)
		if _, err := row.ExecContext(ctx, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace); err != nil {
			t.Fatal(err)
		}
		if err := row.Commit(); err != nil {
			t.Fatal(err)
		}
		deletingPack := data("submitted after Deleting")
		for _, res := range []stageHTTPResult{readStageResponse(t, queued), upload(ctx, deletingPack)} {
			assertMessage(t, res.status, res.header.Get("Content-Type"), res.body, 409)
			if !strings.Contains(string(res.body), "\"reason\":\"Deleting\"") {
				t.Fatalf("Deleting outcome is %s", res.body)
			}
		}
		if currentStage(t, db, namespace) != incompleteID || engineCalls.Load() != preDeletion ||
			readStagedFeedback(t, db, namespace, incompleteID) != preservedReport {
			t.Fatal("lifecycle transition rewrote the staged revision, changed feedback or dispatched validation")
		}
		for _, deniedPack := range [][]byte{queuedPack, deletingPack} {
			if _, err := os.Stat(filepath.Join(root, namespace, packFilename(sha256.Sum256(deniedPack)))); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("Deleting stage created a pack path: %v", err)
			}
		}
		t.Log("Native PostgreSQL preserved exact bytes, scoped rows, actor/time, older feedback, publication pointer, and restart recovery.")
	})
}

func awaitStagingRowWait(t *testing.T, ctx context.Context, db *sql.DB, want int) {
	t.Helper()
	eventually(t, "Stage authorization completed and final row lock is waiting", func() bool {
		var waiting int
		err := db.QueryRowContext(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()"+
			" AND wait_event_type='Lock' AND query LIKE '%FOR UPDATE OF a%'").Scan(&waiting)
		return err == nil && waiting == want
	})
}

func sqlExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func awaitValidateJob(t *testing.T, jobs <-chan validateJob) validateJob {
	t.Helper()
	select {
	case job := <-jobs:
		return job
	case <-time.After(5 * time.Second):
		t.Fatal("expected engine Validate request")
		return validateJob{}
	}
}

func readStageResponse(t *testing.T, results <-chan stageHTTPResult) stageHTTPResult {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(6 * time.Second):
		t.Fatal("Stage did not return")
		return stageHTTPResult{}
	}
}

type stagePodSource struct{ active chan bool }

func controlledStagePodSource() stagePodSource { return stagePodSource{make(chan bool)} }

func (source stagePodSource) run(ctx context.Context, _ *slog.Logger, update podUpdate) {
	update(map[string]EnginePod{}, true)
	for {
		select {
		case active := <-source.active:
			pods := make(map[string]EnginePod)
			if active {
				pod := EnginePod{UID: "stage-fixture", Name: engineName, Namespace: engineNamespace, IP: "127.0.0.1"}
				pods[pod.UID] = pod
			}
			update(pods, true)
		case <-ctx.Done():
			return
		}
	}
}

func (source stagePodSource) update(t *testing.T, active bool) {
	t.Helper()
	select {
	case source.active <- active:
	case <-time.After(5 * time.Second):
		t.Fatal("engine placement fixture did not accept update")
	}
}

func setStageObserver(backend *Backend, client *applicationclient.Client, source podSource) {
	observer := &backend.proxy.observer
	observer.source, observer.wait = source, waitFor
	observer.newClient = func(EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
		return client, consoleKey(stageKey), nil
	}
}

func waitStagePlacement(t *testing.T, backend *Backend) {
	t.Helper()
	eventually(t, "authenticated engine placement", func() bool {
		_, ok := backend.PlacementTarget()
		return ok
	})
}
