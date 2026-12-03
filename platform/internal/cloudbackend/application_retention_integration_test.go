package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPostgresPackRetentionAccounting(t *testing.T) {
	historyPath := newHistoryFixturePath(t, t.TempDir())
	fixture := startReviewedPackFixtureWithStartup(t, "pack_trim_accounting", func() string { return "[]" }, nil,
		StartupDependencies{ApplicationHistoryPath: historyPath}, slog.New(slog.DiscardHandler))
	ctx, namespace := fixture.ctx, fixture.namespace
	state := stateOf(t, fixture.backend)
	app := historyFixtureApplication(t, ctx, fixture.db, namespace)
	selection := retentionCreation{namespace, app.historyID}
	store := postgresStagingStore{db: fixture.db, packs: state.retention.packs, log: state.history}
	pack := func(label string) []byte {
		return stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
	}
	stage := func(data []byte) stagedRevision {
		t.Helper()
		revision, _, err := store.accept(ctx, app, testissuer.OwnerEmail, sha256.Sum256(data), data)
		if err != nil {
			t.Fatal(err)
		}
		return revision
	}
	path := func(data []byte) string {
		return filepath.Join(fixture.root, namespace, packFilename(sha256.Sum256(data)))
	}
	old, orphan, keep := pack("old"), pack("complete archive from a failed Stage"), pack("keep this newest eligible pack")
	published, pending, current := pack("published"), pack("pending"), pack("current")
	first := stage(old)
	stage(keep)
	if restaged := stage(old); first.ID == restaged.ID || first.Digest != restaged.Digest {
		t.Fatal("restaging did not create another revision of the same ZIP")
	}
	publishedRevision := stage(published)
	pendingRevision := stage(pending)
	currentRevision := stage(current)
	if err := os.WriteFile(path(orphan), orphan, 0600); err != nil {
		t.Fatal(err)
	}
	for index, data := range [][]byte{old, orphan, keep, published, pending, current} {
		at := time.Date(2026, 1, 1+index, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(path(data), at, at); err != nil {
			t.Fatal(err)
		}
	}
	publishedID := seedConfirmedPublication(t, fixture.db, namespace, publishedRevision.ID, "retention-published")
	publications := postgresPublicationStore{db: fixture.db, packs: state.retention.packs, log: state.history}
	intent, err := publications.admit(ctx, ctx, app, testissuer.OwnerEmail, publicationOperationPublish,
		publishSelection{selectedRevisionID: pendingRevision.ID, currentStagedRevisionID: currentRevision.ID})
	if err != nil {
		t.Fatal(err)
	}
	before := historyFixturePayloads(t, state.history, operationsHistory, app.historyID)
	if len(before) == 0 {
		t.Fatal("expected operation history before pack trimming")
	}
	otherNamespace := createStageApplication(t, ctx, fixture.base, fixture.owner, "other-packs")
	otherApp := historyFixtureApplication(t, ctx, fixture.db, otherNamespace)
	otherSelection := retentionCreation{otherNamespace, otherApp.historyID}
	retention := state.retention
	if measurement, err := retention.trimPacks(ctx, otherSelection, 0); err != nil ||
		measurement.EligibleBytes != 0 || measurement.MeasuredAt.IsZero() {
		t.Fatalf("empty application trim = %+v, %v", measurement, err)
	}
	otherData := stageArchive(t, otherNamespace, "loomspan: {}\n", stageEntry{"asset", "another application"})
	otherDigest := sha256.Sum256(otherData)
	if _, _, err := store.accept(ctx, otherApp, testissuer.OwnerEmail, otherDigest, otherData); err != nil {
		t.Fatal(err)
	}
	trim := func(limit, want int64) {
		t.Helper()
		start := time.Now()
		got, err := retention.trimPacks(ctx, selection, limit)
		if err != nil || got.EligibleBytes != want || got.MeasuredAt.Location() != time.UTC ||
			got.MeasuredAt.Before(start) || got.MeasuredAt.After(time.Now()) {
			t.Errorf("trim(%d) = %+v, %v; want %d bytes and current UTC measurement", limit, got, err, want)
		}
	}
	missing := func(data []byte) {
		t.Helper()
		if _, err := os.Lstat(path(data)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("removed ZIP %s still exists or could not be checked: %v", filepath.Base(path(data)), err)
		}
	}
	present := func(data []byte) {
		t.Helper()
		if got, err := os.ReadFile(path(data)); err != nil || !bytes.Equal(got, data) {
			t.Errorf("retained ZIP %s changed: %v", filepath.Base(path(data)), err)
		}
	}
	exact := int64(len(old) + len(orphan) + len(keep))
	trim(exact, exact)
	present(old)
	present(orphan)
	present(keep)
	trim(int64(len(orphan)+len(keep)), int64(len(orphan)+len(keep)))
	missing(old)
	present(orphan)
	trim(int64(len(keep)), int64(len(keep)))
	missing(orphan)
	present(keep)
	trim(0, 0)
	missing(keep)
	for _, data := range [][]byte{current, published, pending} {
		present(data)
	}
	verifyPackDownload(t, fixture, "publicationVersion", "retention-published", published)
	verifyPackDownload(t, fixture, "stagedRevisionId", pendingRevision.ID, pending)
	saved := historyFixtureApplication(t, ctx, fixture.db, namespace)
	if saved.CurrentPublicationRequestID == nil || *saved.CurrentPublicationRequestID != publishedID ||
		saved.CurrentStagedRevision == nil || *saved.CurrentStagedRevision != currentRevision.ID {
		t.Fatalf("retention changed current pointers: %+v", saved)
	}
	if receipt, err := readPublicationReceipt(ctx, fixture.db, namespace, intent.receipt.RequestID); err != nil ||
		receipt.Status != publicationPending {
		t.Fatalf("retention changed the pending Publish receipt: %+v, %v", receipt, err)
	}
	if got := historyFixturePayloads(t, state.history, operationsHistory, app.historyID); !bytes.Equal(got, before) {
		t.Fatal("retention changed the operation history")
	}
	if got, err := retention.packs.read(otherNamespace, otherDigest); err != nil || !bytes.Equal(got, otherData) {
		t.Fatalf("trim changed another application's ZIP: %v", err)
	}
	if _, err := publications.record(ctx, intent, publicationOutcome{
		status: publicationFailed, failureCode: http.StatusConflict, message: "Fixture closed the pending Publish.",
	}); err != nil {
		t.Fatal(err)
	}
	restart, err := publications.admit(ctx, ctx, saved, testissuer.OwnerEmail, publicationOperationRestart, publishSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if restart.digest != publishedRevision.Digest || restart.receipt.Operation != publicationOperationRestart ||
		restart.receipt.Status != publicationPending {
		t.Fatalf("Restart did not establish a pending reference: %+v", restart.receipt)
	}
	if err := retention.withCreation(ctx, selection, func(attempt context.Context, tx *sql.Tx) error {
		// Isolate the pending reference source in this rolled-back transaction.
		if _, err := tx.ExecContext(attempt, "UPDATE cloud_applications SET current_publication_request_id = NULL WHERE namespace=$1",
			namespace); err != nil {
			return err
		}
		protected, err := packDigestProtected(attempt, tx, namespace, restart.digest)
		if err == nil && !protected {
			t.Error("the pending Restart ZIP was unprotected")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	trim(0, 0)
	missing(pending)
	present(published)
	present(current)
	for _, in := range []struct {
		selection retentionCreation
		limit     int64
	}{
		{retentionCreation{}, 0},
		{retentionCreation{namespace, ""}, 0},
		{retentionCreation{"../outside", app.historyID}, 0},
		{selection, -1},
	} {
		if got, err := retention.trimPacks(ctx, in.selection, in.limit); err == nil ||
			errors.Is(err, errRetentionIneligible) || got != (packRetentionMeasurement{}) {
			t.Errorf("invalid trim returned a usable result: %+v, %v", got, err)
		}
	}
	brokenNamespace := createStageApplication(t, ctx, fixture.base, fixture.owner, "broken-pack-dir")
	broken := historyFixtureApplication(t, ctx, fixture.db, brokenNamespace)
	if err := os.WriteFile(filepath.Join(fixture.root, brokenNamespace), []byte("non-directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := retention.trimPacks(ctx, retentionCreation{brokenNamespace, broken.historyID}, 0); err == nil ||
		errors.Is(err, errRetentionIneligible) || got != (packRetentionMeasurement{}) {
		t.Errorf("filesystem failure returned a usable result: %+v, %v", got, err)
	}
}

func TestPostgresPackRetentionPublishRace(t *testing.T) {
	fixture := startReviewedPackFixture(t, "pack_trim_publish")
	ctx, cancel := context.WithCancel(fixture.ctx)
	defer cancel()
	namespace := fixture.namespace
	retention := stateOf(t, fixture.backend).retention
	app := historyFixtureApplication(t, ctx, fixture.db, namespace)
	selection := retentionCreation{namespace, app.historyID}
	stage := func(label string) (string, []byte) {
		t.Helper()
		data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
		revision := fixture.stage(t, data, validEngineReport).revision(t, "completed")
		return revision.RevisionID, data
	}
	scan := func() []packCandidate {
		t.Helper()
		inventory, err := retention.packs.inventory(ctx, namespace)
		if err != nil {
			t.Fatal(err)
		}
		return inventory
	}
	apply := func(inventory []packCandidate, limit, want int64) {
		t.Helper()
		trimCtx, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		if got, err := retention.trimPackInventory(trimCtx, selection, limit, inventory); err != nil ||
			got.EligibleBytes != want || got.MeasuredAt.IsZero() {
			t.Fatalf("inventory apply = %+v, %v; want %d eligible bytes", got, err, want)
		}
	}
	selected, selectedBytes := stage("Publish accepted first")
	_, otherBytes := stage("other eligible ZIP")
	current, _ := stage("current stage before first Publish")
	inventory := scan()
	if len(inventory) != 3 {
		t.Fatalf("scan before Publish selected %d files", len(inventory))
	}
	request := startReviewedRequest(fixture.publish(selected, current).WithContext(ctx))
	validation := fixture.next(t, "/internal/v1/validate", selectedBytes)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests WHERE status='pending'", 1)
	apply(inventory, int64(len(otherBytes)), int64(len(otherBytes)))
	apply(inventory, 0, 0)
	select {
	case <-request:
		t.Fatal("Publish returned while its engine validation was held")
	default:
	}
	verifyPackDownload(t, fixture, "stagedRevisionId", selected, selectedBytes)
	validation.reply <- reviewedPackReply{http.StatusOK, validEngineReport}
	fixture.next(t, "/internal/v1/publish", selectedBytes).reply <- reviewedPackReply{http.StatusNoContent, ""}
	receipt := reviewedPublicationResponse(readStageResponse(t, request)).receipt(t, http.StatusOK, publicationSucceeded)
	verifyPackDownload(t, fixture, "publicationVersion", receipt.TargetVersion, selectedBytes)

	removed, removedBytes := stage("trim applied first")
	current, currentBytes := stage("current stage when trim wins")
	inventory = scan()
	start := make(chan struct{})
	ready := make(chan struct{})
	result := make(chan stageHTTPResult, 1)
	reviewed := fixture.publish(removed, current).WithContext(ctx)
	go func() {
		close(ready)
		select {
		case <-start:
			result <- sendStage(http.DefaultClient, reviewed)
		case <-ctx.Done():
		}
	}()
	<-ready
	apply(inventory, 0, 0)
	if _, err := retention.packs.read(namespace, sha256.Sum256(removedBytes)); !errors.Is(err, errPackMissing) {
		t.Fatalf("trim-first ZIP remained: %v", err)
	}
	close(start)
	response := reviewedPublicationResponse(readStageResponse(t, result))
	response.want(t, http.StatusConflict, "Re-upload")
	if bytes.Contains(response.body, []byte(`"requestId"`)) || bytes.Contains(response.body, []byte(`"targetVersion"`)) {
		t.Fatalf("missing ZIP allocated a receipt: %s", response.body)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)
	select {
	case exchange := <-fixture.exchanges:
		t.Fatalf("missing ZIP dispatched %s", exchange.path)
	default:
	}
	verifyPackDownload(t, fixture, "publicationVersion", receipt.TargetVersion, selectedBytes)
	verifyPackDownload(t, fixture, "stagedRevisionId", current, currentBytes)
}

func TestPostgresPackRetentionProtectionChanges(t *testing.T) {
	fixture := startReviewedPackFixture(t, "pack_trim_protection_changes")
	ctx, namespace := fixture.ctx, fixture.namespace
	retention := stateOf(t, fixture.backend).retention
	app := historyFixtureApplication(t, ctx, fixture.db, namespace)
	selection := retentionCreation{namespace, app.historyID}
	store := postgresStagingStore{db: fixture.db, packs: retention.packs}
	stage := func(label string) [sha256.Size]byte {
		t.Helper()
		data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
		digest := sha256.Sum256(data)
		if _, _, err := store.accept(ctx, app, testissuer.OwnerEmail, digest, data); err != nil {
			t.Fatal(err)
		}
		return digest
	}
	oldest, second, newest := stage("oldest"), stage("second"), stage("newest")
	stage("oldest")
	for index, digest := range [][sha256.Size]byte{oldest, second, newest} {
		at := time.Date(2026, 1, 1+index, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(fixture.root, namespace, packFilename(digest)), at, at); err != nil {
			t.Fatal(err)
		}
	}
	files, err := retention.packs.inventory(ctx, namespace)
	if err != nil || len(files) != 3 {
		t.Fatalf("retention scan = %v, %v", files, err)
	}
	inventory := packTrimInventory{files: files, sizes: inventorySizes(files)}
	trimOne := func() {
		t.Helper()
		if advanced, err := retention.trimNextPack(ctx, selection, 0, &inventory); !advanced || err != nil {
			t.Fatalf("trim next = %v, %v", advanced, err)
		}
	}
	assertPack := func(digest [sha256.Size]byte, wantErr error) {
		t.Helper()
		if _, err := retention.packs.read(namespace, digest); !errors.Is(err, wantErr) {
			t.Fatalf("read %s = %v, want %v", packFilename(digest), err, wantErr)
		}
	}
	trimOne()
	assertPack(second, errPackMissing)
	assertPack(oldest, nil)
	current := stage("new current stage")
	trimOne()
	assertPack(oldest, errPackMissing)
	assertPack(newest, nil)
	assertPack(current, nil)
}

func TestPostgresRetentionCreationIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "retention_creation")
	db := openFixture(t, ctx, settings)
	defer db.Close()
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	apps := postgresApplicationStore{db: db}
	create := func() Application {
		t.Helper()
		app, exists, err := apps.create(ctx, testissuer.OwnerEmail, "reused")
		if err != nil || exists || app.historyID == "" {
			t.Fatalf("create retention fixture: existing=%v, %v", exists, err)
		}
		return app
	}
	original := create()
	initial := retentionCreation{original.Namespace, original.historyID}
	root := t.TempDir()
	directory := filepath.Join(root, original.Namespace)
	data := stageArchive(t, original.Namespace, "loomspan: {}\n", stageEntry{"asset", "same pack path"})
	path := filepath.Join(directory, packFilename(sha256.Sum256(data)))
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	cutoff, recent := now.Add(-historyRetention), now.Add(-time.Hour)
	entered := make(chan struct{}, 1)
	history := historyFixture(t, newHistoryFixturePath(t, t.TempDir()), func() time.Time {
		// Cutoff selection happens after the first Postgres eligibility check.
		select {
		case entered <- struct{}{}:
		default:
		}
		return now
	})
	retention := applicationRetention{db: db, packs: packStore{root: root}, history: history}
	seedRetentionHistory(t, history, original.historyID, cutoff, recent)
	inventory, err := retention.packs.inventory(ctx, initial.namespace)
	if err != nil || len(inventory) != 1 {
		t.Fatalf("retention scan = %v, %v", inventory, err)
	}

	history.writer <- struct{}{}
	releaseWriter := sync.OnceFunc(func() { <-history.writer })
	defer releaseWriter()
	late := make(chan error, 1)
	go func() { late <- retention.expireHistory(ctx, initial) }()
	select {
	case <-entered:
	case err := <-late:
		t.Fatalf("expiry returned before passing the first guard: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", original.Namespace)
	releaseWriter()
	select {
	case err := <-late:
		if !errors.Is(err, errRetentionIneligible) {
			t.Fatalf("late expiry returned %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	assertRetentionHistory(t, history, original.historyID, cutoff, recent)

	assertIneligible := func() {
		t.Helper()
		if result, err := retention.trimPackInventory(ctx, initial, 0, inventory); !errors.Is(err, errRetentionIneligible) ||
			result != (packRetentionMeasurement{}) {
			t.Fatalf("original candidate apply = %+v, %v", result, err)
		}
		if result, err := retention.trimPacks(ctx, initial, 0); !errors.Is(err, errRetentionIneligible) ||
			result != (packRetentionMeasurement{}) {
			t.Fatalf("original trim = %+v, %v", result, err)
		}
		if err := retention.expireHistory(ctx, initial); !errors.Is(err, errRetentionIneligible) {
			t.Fatalf("original expiry = %v", err)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
			t.Fatalf("stale retention changed ZIP bytes: %v", err)
		}
		assertRetentionHistory(t, history, original.historyID, cutoff, recent)
	}
	assertIneligible()
	sqlExec(t, db, "DELETE FROM cloud_applications WHERE namespace=$1", original.Namespace)
	assertIneligible()
	replacement := create()
	if replacement.Namespace != original.Namespace || replacement.historyID == original.historyID {
		t.Fatal("fixture did not recreate the same namespace with a fresh creation ID")
	}
	if err := os.Rename(path, filepath.Join(directory, "original-held")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	seedRetentionHistory(t, history, replacement.historyID, cutoff, recent)
	assertIneligible()
	if result, err := retention.trimPackInventory(ctx, initial, 0, nil); !errors.Is(err, errRetentionIneligible) ||
		result != (packRetentionMeasurement{}) {
		t.Fatalf("final measurement accepted a stale creation: %+v, %v", result, err)
	}
	assertRetentionHistory(t, history, replacement.historyID, cutoff, recent)
	if err := retention.expireHistory(ctx, retentionCreation{replacement.Namespace, replacement.historyID}); err != nil {
		t.Fatal(err)
	}
	assertRetentionHistory(t, history, replacement.historyID, recent)
	assertRetentionHistory(t, history, original.historyID, cutoff, recent)
}

func TestPostgresRetentionExpiryDoesNotBlockHistoryOnBusyApplication(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "retention_expiry_busy")
	db := openFixture(t, ctx, settings)
	defer db.Close()
	db.SetMaxOpenConns(2) // The expiry and the competing transaction each reserve one connection.
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	apps := postgresApplicationStore{db: db}
	create := func(slug string) Application {
		t.Helper()
		app, exists, err := apps.create(ctx, testissuer.OwnerEmail, slug)
		if err != nil || exists {
			t.Fatalf("create %q: existing=%v, %v", slug, exists, err)
		}
		return app
	}
	selected, other := create("selected"), create("other")
	entered, resume := make(chan struct{}), make(chan struct{})
	var firstCutoff sync.Once
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	history := historyFixture(t, newHistoryFixturePath(t, t.TempDir()), func() time.Time {
		firstCutoff.Do(func() {
			close(entered)
			select {
			case <-resume:
			case <-ctx.Done():
			}
		})
		return now
	})
	cutoff := now.Add(-historyRetention)
	seedRetentionHistory(t, history, selected.historyID, cutoff, now)
	retention := applicationRetention{db: db, history: history}
	selection := retentionCreation{selected.Namespace, selected.historyID}
	expired := make(chan error, 1)
	go func() {
		expired <- retention.expireHistory(ctx, selection)
	}()
	select {
	case <-entered:
	case err := <-expired:
		t.Fatalf("expiry stopped before its initial eligibility check: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	holder, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := lockApplication(ctx, holder, selected.Namespace); err != nil {
		t.Fatal(err)
	}
	close(resume)
	finish := time.NewTimer(historyWriteTimeout)
	defer finish.Stop()
	select {
	case err := <-expired:
		var lockErr *pgconn.PgError
		if !errors.As(err, &lockErr) || lockErr.Code != "55P03" {
			t.Fatalf("expiry of a busy application = %v, want a PostgreSQL lock contention error", err)
		}
	case <-finish.C:
		t.Fatal("expiry held up the history writer while the application row was busy")
	}
	// The app row remains held. Other applications must still be able to append.
	seedRetentionHistory(t, history, other.historyID, now)
	assertRetentionHistory(t, history, other.historyID, now)
	assertRetentionHistory(t, history, selected.historyID, cutoff, now)
	if err := holder.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := retention.expireHistory(ctx, selection); err != nil {
		t.Fatal(err)
	}
	assertRetentionHistory(t, history, selected.historyID, now)
}
