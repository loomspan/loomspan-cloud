package cloudbackend

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

var (
	errApplicationDeleting   = errors.New("application is deleting")
	errStageUnavailable      = errors.New("could not stage the ZIP")
	errValidationUnavailable = errors.New("could not select the staged ZIP for validation")
)

type stagedRevision struct {
	Namespace, ID string
	Digest        [sha256.Size]byte
	FormatVersion int
	Actor         string
	StagedAt      time.Time
	Report        *CompletedValidation
	CheckedAt     *time.Time
}

type stagingStore interface {
	accept(context.Context, Application, string, [sha256.Size]byte, []byte) (stagedRevision, Application, error)
	selectRevision(context.Context, revisionKey) (Application, [sha256.Size]byte, error)
	readPack(string, [sha256.Size]byte) ([]byte, error)
	completed(context.Context, revisionKey) (*CompletedValidation, *time.Time, error)
	saveReport(context.Context, revisionKey, *CompletedValidation) (time.Time, error)
}

type postgresStagingStore struct {
	db    *sql.DB
	packs packStore
	log   *applicationHistory
}

type revisionKey struct {
	namespace, id string
}

type stagingQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type applicationRowLock string

const (
	waitForApplicationRow applicationRowLock = "FOR UPDATE OF a"
	tryApplicationRow     applicationRowLock = "FOR UPDATE OF a NOWAIT"
)

func lockApplication(ctx context.Context, tx *sql.Tx, namespace string) (Application, error) {
	return lockApplicationRow(ctx, tx, namespace, waitForApplicationRow)
}

func lockApplicationRow(ctx context.Context, tx *sql.Tx, namespace string, lock applicationRowLock) (Application, error) {
	app, err := scanApplication(tx.QueryRowContext(ctx, "SELECT "+applicationColumns+
		" FROM cloud_applications AS a WHERE a.namespace = $1 "+string(lock), namespace))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Application{}, ErrApplicationNotFound
	case err != nil:
		return Application{}, err
	case app.State == ApplicationDeleting:
		return Application{}, errApplicationDeleting
	default:
		return app, nil
	}
}

func lockAdmittedApplication(ctx context.Context, tx *sql.Tx, admitted Application) (Application, error) {
	app, err := lockApplication(ctx, tx, admitted.Namespace)
	if err == nil && admitted.historyID != "" && app.historyID != admitted.historyID {
		return Application{}, ErrApplicationNotFound
	}
	return app, err
}

func lookupStagedRevision(ctx context.Context, query stagingQuery, key revisionKey) (stagedRevision, error) {
	revision := stagedRevision{Namespace: key.namespace, ID: key.id}
	var digest storedDigest
	var report []byte
	err := query.QueryRowContext(ctx, "SELECT digest, format_version, staged_by, staged_at, completed_report, checked_at"+
		" FROM cloud_staged_revisions WHERE namespace = $1 AND revision_id = $2", key.namespace, key.id).
		Scan(&digest, &revision.FormatVersion, &revision.Actor, &revision.StagedAt, &report, &revision.CheckedAt)
	if err != nil {
		return stagedRevision{}, err
	}
	revision.Digest = [sha256.Size]byte(digest)
	revision.Report, err = decodeSavedValidation(report)
	return revision, err
}

type storedDigest [sha256.Size]byte

func (digest *storedDigest) Scan(source any) error {
	value, ok := source.(string)
	if !ok {
		return errors.New("invalid stored pack digest type")
	}
	n, err := hex.Decode(digest[:], []byte(value))
	if err != nil || n != len(digest) {
		return errors.New("invalid stored pack digest")
	}
	return nil
}

func decodeSavedValidation(raw []byte) (*CompletedValidation, error) {
	if raw == nil {
		return nil, nil
	}
	var report CompletedValidation
	if err := json.Unmarshal(raw, &report); err != nil {
		return nil, err
	}
	return &report, nil
}

func (store postgresStagingStore) accept(ctx context.Context, authorized Application, actor string,
	digest [sha256.Size]byte, data []byte,
) (stagedRevision, Application, error) {
	tx, err := store.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return stagedRevision{}, Application{}, fmt.Errorf("%w: begin: %w", errStageUnavailable, err)
	}
	defer tx.Rollback()
	app, err := lockAdmittedApplication(ctx, tx, authorized)
	if err != nil && !errors.Is(err, ErrApplicationNotFound) && !errors.Is(err, errApplicationDeleting) {
		return stagedRevision{}, Application{}, fmt.Errorf("%w: %w", errStageUnavailable, err)
	}
	if err != nil {
		return stagedRevision{}, Application{}, err
	}

	var revision stagedRevision
	if app.CurrentStagedRevision != nil {
		revision, err = lookupStagedRevision(ctx, tx, revisionKey{app.Namespace, *app.CurrentStagedRevision})
		if err != nil {
			return stagedRevision{}, Application{}, fmt.Errorf("%w: read current revision: %w", errStageUnavailable, err)
		}
	}
	if err := store.packs.ensure(app.Namespace, digest, data); err != nil {
		return stagedRevision{}, Application{}, fmt.Errorf("%w: store pack: %w", errStageUnavailable, err)
	}
	newRevision := revision.ID == "" || revision.Digest != digest
	if newRevision {
		revision = stagedRevision{
			Namespace: app.Namespace, ID: rand.Text(), Digest: digest,
			FormatVersion: publicationpack.FormatVersion, Actor: actor,
		}
		err := tx.QueryRowContext(ctx, "INSERT INTO cloud_staged_revisions"+
			" (namespace, revision_id, digest, format_version, staged_by) VALUES ($1, $2, $3, $4, $5)"+
			" RETURNING staged_at", revision.Namespace, revision.ID, hex.EncodeToString(digest[:]),
			revision.FormatVersion, revision.Actor).Scan(&revision.StagedAt)
		if err != nil {
			return stagedRevision{}, Application{}, fmt.Errorf("%w: record revision: %w", errStageUnavailable, err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET current_staged_revision = $1 WHERE namespace = $2",
			revision.ID, revision.Namespace); err != nil {
			return stagedRevision{}, Application{}, fmt.Errorf("%w: select revision: %w", errStageUnavailable, err)
		}
		app.CurrentStagedRevision = &revision.ID
	}
	if err := tx.Commit(); err != nil {
		return stagedRevision{}, Application{}, fmt.Errorf("%w: commit: %w", errStageUnavailable, err)
	}
	if newRevision {
		store.log.appendOperation(ctx, app, operationLogEntry{
			Actor: revision.Actor, At: revision.StagedAt, Action: "push", StagedRevisionID: revision.ID,
		})
	}
	return revision, app, nil
}

func lookupStagedDigest(ctx context.Context, query stagingQuery, key revisionKey) ([sha256.Size]byte, error) {
	if strings.ContainsRune(key.id, 0) || !utf8.ValidString(key.id) {
		return [sha256.Size]byte{}, sql.ErrNoRows
	}
	var digest storedDigest
	err := query.QueryRowContext(ctx, "SELECT digest FROM cloud_staged_revisions"+
		" WHERE namespace = $1 AND revision_id = $2", key.namespace, key.id).Scan(&digest)
	return [sha256.Size]byte(digest), err
}

func (store postgresStagingStore) selectRevision(ctx context.Context, key revisionKey) (Application, [sha256.Size]byte, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Application{}, [sha256.Size]byte{}, fmt.Errorf("%w: %w", errValidationUnavailable, err)
	}
	defer tx.Rollback()
	app, err := lockApplication(ctx, tx, key.namespace)
	if err != nil && !errors.Is(err, ErrApplicationNotFound) && !errors.Is(err, errApplicationDeleting) {
		return Application{}, [sha256.Size]byte{}, fmt.Errorf("%w: %w", errValidationUnavailable, err)
	}
	if err != nil {
		return Application{}, [sha256.Size]byte{}, err
	}
	digest, err := lookupStagedDigest(ctx, tx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return Application{}, [sha256.Size]byte{}, err
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return Application{}, [sha256.Size]byte{}, fmt.Errorf("%w: %w", errValidationUnavailable, err)
	}
	return app, digest, nil
}

func (store postgresStagingStore) readPack(namespace string, digest [sha256.Size]byte) ([]byte, error) {
	return store.packs.read(namespace, digest)
}

func (store postgresStagingStore) completed(ctx context.Context, key revisionKey) (*CompletedValidation, *time.Time, error) {
	var report []byte
	var checkedAt *time.Time
	if err := store.db.QueryRowContext(ctx, "SELECT completed_report, checked_at FROM cloud_staged_revisions"+
		" WHERE namespace = $1 AND revision_id = $2", key.namespace, key.id).Scan(&report, &checkedAt); err != nil {
		return nil, nil, err
	}
	completed, err := decodeSavedValidation(report)
	return completed, checkedAt, err
}

func (store postgresStagingStore) saveReport(ctx context.Context, key revisionKey, report *CompletedValidation) (time.Time, error) {
	encoded, err := json.Marshal(report)
	if err != nil {
		return time.Time{}, err
	}
	var checkedAt time.Time
	err = store.db.QueryRowContext(ctx, "UPDATE cloud_staged_revisions SET completed_report = $1::json,"+
		" checked_at = clock_timestamp() WHERE namespace = $2 AND revision_id = $3 RETURNING checked_at",
		string(encoded), key.namespace, key.id).Scan(&checkedAt)
	return checkedAt, err
}

type stageResult struct {
	RevisionID string          `json:"stagedRevisionId"`
	Validation stageValidation `json:"validation"`
}

type stageAttempt struct {
	done   chan struct{}
	result stageValidation
}

type stagingOperations struct {
	store           stagingStore
	missionTimeout  cloudconfig.MissionTimeoutPolicy
	configuredNames func(context.Context, string) ([]string, error)
	ctx             context.Context
	placement       func() (target EngineTarget, admitted, shuttingDown bool)
	logger          *slog.Logger

	mu      sync.Mutex
	active  map[revisionKey][]*stageAttempt
	closed  bool
	workers sync.WaitGroup
}

func newStagingOperations(ctx context.Context, store stagingStore, missionTimeout cloudconfig.MissionTimeoutPolicy,
	configuredNames func(context.Context, string) ([]string, error),
	placement func() (EngineTarget, bool, bool), logger *slog.Logger,
) *stagingOperations {
	return &stagingOperations{
		ctx: ctx, store: store, missionTimeout: missionTimeout, configuredNames: configuredNames,
		placement: placement, logger: logger, active: make(map[revisionKey][]*stageAttempt),
	}
}

func (operations *stagingOperations) stage(ctx context.Context, app Application, actor cloudauth.Caller, data []byte, admission *applicationAdmission) (stageResult, error) {
	pack, err := publicationpack.Inspect(app.Namespace, data)
	if err != nil {
		return stageResult{}, err
	}
	revision, app, err := operations.store.accept(ctx, app, actor.Email(), pack.Digest, data)
	if err != nil {
		return stageResult{}, err
	}
	if revision.Report != nil {
		return stageResult{revision.ID, completedFeedback(revision.Report, revision.CheckedAt)}, nil
	}
	attempt := operations.claim(revisionKey{app.Namespace, revision.ID}, app, data, pack.Variables, false, admission)
	return waitForStageAttempt(ctx, revision.ID, attempt, false)
}

func (operations *stagingOperations) revalidate(ctx context.Context, app Application, id string, admission *applicationAdmission) (stageResult, error) {
	key := revisionKey{app.Namespace, id}
	readCtx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	app, digest, err := operations.store.selectRevision(readCtx, key)
	cancel()
	if err != nil {
		return stageResult{}, err
	}
	// Selection commits a snapshot of the settings. The attempt only needs
	// the complete verified bytes once it has read the ZIP.
	data, err := operations.store.readPack(key.namespace, digest)
	if errors.Is(err, errPackMissing) {
		return stageResult{}, sql.ErrNoRows
	}
	if err != nil {
		return stageResult{}, fmt.Errorf("%w: %w", errValidationUnavailable, err)
	}
	pack, err := publicationpack.Inspect(key.namespace, data)
	if err != nil {
		return stageResult{}, fmt.Errorf("%w: %w", errValidationUnavailable, err)
	}
	attempt := operations.claim(key, app, data, pack.Variables, true, admission)
	return waitForStageAttempt(ctx, id, attempt, true)
}

func waitForStageAttempt(ctx context.Context, id string, attempt *stageAttempt, explicit bool) (stageResult, error) {
	select {
	case <-attempt.done:
		result := attempt.result
		if explicit && result.Status == "unavailable" {
			result = unavailableValidationFeedback(result.shuttingDown, explicitValidationUnavailableMessage)
		}
		return stageResult{id, result}, nil
	case <-ctx.Done():
		return stageResult{}, ctx.Err()
	}
}

func (operations *stagingOperations) claim(key revisionKey, app Application, data []byte, variables publicationpack.Discovery, explicit bool, admission *applicationAdmission) *stageAttempt {
	operations.mu.Lock()
	defer operations.mu.Unlock()
	// With no cached report, Stage shares the oldest active attempt for
	// the same revision. Explicit calls always start a fresh attempt.
	if active := operations.active[key]; !explicit && len(active) > 0 {
		return active[0]
	}
	attempt := &stageAttempt{done: make(chan struct{})}
	if operations.closed || operations.ctx.Err() != nil {
		attempt.result = unavailableFeedback(false)
		close(attempt.done)
		return attempt
	}
	operations.active[key] = append(operations.active[key], attempt)
	release := admission.hold()
	operations.workers.Go(func() {
		result := operations.validate(key, app, data, variables, explicit)
		operations.mu.Lock()
		defer operations.mu.Unlock()
		attempt.result = result
		active := operations.active[key]
		active = slices.DeleteFunc(active, func(candidate *stageAttempt) bool { return candidate == attempt })
		if len(active) == 0 {
			delete(operations.active, key)
		} else {
			operations.active[key] = active
		}
		release()
		close(attempt.done)
	})
	return attempt
}

const reportSQLTimeout = 5 * time.Second

func (operations *stagingOperations) validate(key revisionKey, app Application, data []byte,
	variables publicationpack.Discovery, explicit bool,
) stageValidation {
	if !explicit {
		readCtx, cancel := context.WithTimeout(operations.ctx, reportSQLTimeout)
		report, checkedAt, err := operations.store.completed(readCtx, key)
		cancel()
		if err != nil {
			operations.logger.Warn("Could not load staged validation feedback", "reason", databaseReason(err))
			return unavailableFeedback(false)
		}
		if report != nil {
			return completedFeedback(report, checkedAt)
		}
	}
	feedback := operations.validateConfiguredNames(app, data, variables)
	if feedback.CompletedValidation == nil {
		return feedback
	}
	saveCtx, cancel := context.WithTimeout(operations.ctx, reportSQLTimeout)
	defer cancel()
	checkedAt, err := operations.store.saveReport(saveCtx, key, feedback.CompletedValidation)
	if err != nil {
		operations.logger.Warn("Could not save staged validation feedback", "reason", databaseReason(err))
		return unavailableFeedback(false)
	}
	feedback.CompletedAt = &checkedAt
	return feedback
}

func (operations *stagingOperations) validateConfiguredNames(app Application, data []byte, variables publicationpack.Discovery) stageValidation {
	namesCtx, stopNames := context.WithTimeout(operations.ctx, reportSQLTimeout)
	names, err := operations.configuredNames(namesCtx, app.Namespace)
	stopNames()
	target, admitted, shuttingDown := operations.placement()
	if !admitted {
		return unavailableFeedback(shuttingDown)
	}
	if err != nil {
		operations.logger.Warn("Could not load configured variable names for staged validation", "reason", databaseReason(err))
		return unavailableFeedback(false)
	}
	configured := make(map[string]bool, len(names))
	for _, name := range names {
		configured[name] = true
	}
	report, err := validatePack(operations.ctx, target, app.Namespace, data, effectivePublicationSettings(app, operations.missionTimeout), variables,
		func(name string) bool { return configured[name] })
	if err != nil {
		return unavailableFeedback(false)
	}
	return completedFeedback(report, nil)
}

func (operations *stagingOperations) waitForShutdown() {
	operations.mu.Lock()
	operations.closed = true
	operations.mu.Unlock()
	operations.workers.Wait()
}
