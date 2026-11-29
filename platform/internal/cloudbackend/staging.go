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
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

var (
	errApplicationDeleting = errors.New("application is deleting")
	errStageUnavailable    = errors.New("could not stage the ZIP")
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
	completed(context.Context, revisionKey) (*CompletedValidation, error)
	saveReport(context.Context, revisionKey, *CompletedValidation) error
}

type postgresStagingStore struct {
	db    *sql.DB
	packs packStore
}

type revisionKey struct {
	namespace, id string
}

type stagingQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func lockOwnedApplication(ctx context.Context, tx *sql.Tx, namespace, actor string) (Application, error) {
	app, err := scanApplication(tx.QueryRowContext(ctx, "SELECT "+applicationColumns+
		" FROM cloud_applications AS a JOIN cloud_owners AS o ON a.owner_id = o.id"+
		" WHERE a.namespace = $1 AND o.email = $2 FOR UPDATE OF a", namespace, actor))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Application{}, ErrApplicationNotFound
	case err != nil:
		return Application{}, fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	case app.State == ApplicationDeleting:
		return Application{}, errApplicationDeleting
	default:
		return app, nil
	}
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
	app, err := lockOwnedApplication(ctx, tx, authorized.Namespace, actor)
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
	if revision.ID == "" || revision.Digest != digest {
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
	return revision, app, nil
}

func (store postgresStagingStore) completed(ctx context.Context, key revisionKey) (*CompletedValidation, error) {
	var report []byte
	if err := store.db.QueryRowContext(ctx, "SELECT completed_report FROM cloud_staged_revisions"+
		" WHERE namespace = $1 AND revision_id = $2", key.namespace, key.id).Scan(&report); err != nil {
		return nil, err
	}
	return decodeSavedValidation(report)
}

func (store postgresStagingStore) saveReport(ctx context.Context, key revisionKey, report *CompletedValidation) error {
	encoded, err := json.Marshal(report)
	if err != nil {
		return err
	}
	result, err := store.db.ExecContext(ctx, "UPDATE cloud_staged_revisions SET completed_report = $1::json,"+
		" checked_at = clock_timestamp() WHERE namespace = $2 AND revision_id = $3", string(encoded), key.namespace, key.id)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return fmt.Errorf("save completed report for %d revisions: %w", count, errors.Join(err, sql.ErrNoRows))
	}
	return nil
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
	active  map[revisionKey]*stageAttempt
	closed  bool
	workers sync.WaitGroup
}

func newStagingOperations(ctx context.Context, store stagingStore, missionTimeout cloudconfig.MissionTimeoutPolicy,
	configuredNames func(context.Context, string) ([]string, error),
	placement func() (EngineTarget, bool, bool), logger *slog.Logger,
) *stagingOperations {
	return &stagingOperations{
		ctx: ctx, store: store, missionTimeout: missionTimeout, configuredNames: configuredNames,
		placement: placement, logger: logger, active: make(map[revisionKey]*stageAttempt),
	}
}

func (operations *stagingOperations) stage(ctx context.Context, app Application, actor cloudauth.Caller, data []byte) (stageResult, error) {
	pack, err := publicationpack.Inspect(app.Namespace, data)
	if err != nil {
		return stageResult{}, err
	}
	revision, app, err := operations.store.accept(ctx, app, actor.Email(), pack.Digest, data)
	if err != nil {
		return stageResult{}, err
	}
	if revision.Report != nil {
		return stageResult{revision.ID, completedFeedback(revision.Report)}, nil
	}
	attempt := operations.claim(revisionKey{app.Namespace, revision.ID}, app, data, pack.Variables)
	select {
	case <-attempt.done:
		return stageResult{revision.ID, attempt.result}, nil
	case <-ctx.Done():
		return stageResult{}, ctx.Err()
	}
}

func (operations *stagingOperations) claim(key revisionKey, app Application, data []byte, variables publicationpack.Discovery) *stageAttempt {
	operations.mu.Lock()
	defer operations.mu.Unlock()
	if attempt := operations.active[key]; attempt != nil {
		return attempt
	}
	attempt := &stageAttempt{done: make(chan struct{})}
	if operations.closed || operations.ctx.Err() != nil {
		attempt.result = unavailableFeedback(false)
		close(attempt.done)
		return attempt
	}
	operations.active[key] = attempt
	operations.workers.Go(func() {
		result := operations.validate(key, app, data, variables)
		operations.mu.Lock()
		defer operations.mu.Unlock()
		attempt.result = result
		delete(operations.active, key)
		close(attempt.done)
	})
	return attempt
}

const reportSQLTimeout = 5 * time.Second

func (operations *stagingOperations) validate(key revisionKey, app Application, data []byte,
	variables publicationpack.Discovery,
) stageValidation {
	readCtx, cancel := context.WithTimeout(operations.ctx, reportSQLTimeout)
	report, err := operations.store.completed(readCtx, key)
	cancel()
	if err != nil {
		operations.logger.Warn("Could not load staged validation feedback", "reason", databaseReason(err))
		return unavailableFeedback(false)
	}
	if report != nil {
		return completedFeedback(report)
	}
	feedback := operations.validateConfiguredNames(app, data, variables)
	if feedback.CompletedValidation == nil {
		return feedback
	}
	saveCtx, cancel := context.WithTimeout(operations.ctx, reportSQLTimeout)
	defer cancel()
	if err := operations.store.saveReport(saveCtx, key, feedback.CompletedValidation); err != nil {
		operations.logger.Warn("Could not save staged validation feedback", "reason", databaseReason(err))
		return unavailableFeedback(false)
	}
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
	return completedFeedback(report)
}

func (operations *stagingOperations) waitForShutdown() {
	operations.mu.Lock()
	operations.closed = true
	operations.mu.Unlock()
	operations.workers.Wait()
}
