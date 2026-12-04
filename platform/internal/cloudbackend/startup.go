package cloudbackend

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/config"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/loomspan/loomspan-cloud/platform/internal/workspace"
	"github.com/pressly/goose/v3"
)

type RuntimeState struct {
	Startup        cloudconfig.Startup
	publicOrigin   string
	mcpResource    string
	mcpMetadata    string
	Reloadable     *cloudconfig.Reloadable
	reloadChanged  chan struct{}
	DB             *sql.DB
	Verifier       *cloudauth.Verifier
	Applications   *ApplicationOperations
	SavedUploads   *savedupload.Store
	savedAnalysis  savedAnalysisRuntime
	staging        *stagingOperations
	publications   *publicationOperations
	deletions      *applicationDeletions
	packHistory    retainedPackOperations
	variables      variableSettingsStore
	history        *applicationHistory
	retention      applicationRetention
	retentionUsage *retentionUsageStore
	logger         *slog.Logger
}

func (backend *Backend) Runtime() (RuntimeState, bool) {
	if state := backend.runtime.Load(); state != nil {
		return *state, true
	}
	return RuntimeState{}, false
}

type StartupDependencies struct {
	ExpectedMissionTimeout *cloudconfig.MissionTimeoutPolicy
	PublicOrigin           string
	RetentionListenAddress string
	retentionListener      net.Listener
	retentionServerTLSDir  string
	retentionStorageHooks  *retentionStorageHooks
	Connect                func(context.Context, cloudconfig.Postgres) (*sql.DB, error)
	Migrate                func(context.Context, *sql.DB) error
	IssuerTransport        http.RoundTripper
	// PackRoot overrides the deployed pack mount for disposable fixtures.
	PackRoot string
	// ManualUploadsRoot overrides the deployed upload mount for disposable fixtures.
	ManualUploadsRoot string
	// EngineTraceRoot overrides the shared engine trace mount for disposable fixtures.
	EngineTraceRoot        string
	retainedAfterNamespace func(context.Context, string)
	retainedAfterCandidate func(context.Context, string, string)
	retainedTicks          <-chan time.Time
	retainedWrapOriginal   func(*os.File) retainedReader
	// SavedAnalysisWorkspace selects the installation's reusable, pod-local workspace.
	SavedAnalysisWorkspace string
	// ApplicationHistoryPath overrides the deployed database path for disposable fixtures.
	ApplicationHistoryPath string
	// invocationClock controls arrival and retention time in disposable fixtures.
	invocationClock func() time.Time
	// VariableKeyFile overrides the mounted variable key for disposable fixtures.
	VariableKeyFile string
	// InitializeVariableKey supplies a startup double when fixtures do not use SQL.
	InitializeVariableKey func(context.Context, *sql.DB, string) (cipher.AEAD, error)
	// ClassifyPublications supplies a startup double when fixtures do not use SQL.
	ClassifyPublications func(context.Context, *sql.DB) error
	// Wait controls background work timing in tests. It returns false on cancellation.
	Wait func(context.Context, time.Duration) bool
}

type startupLoop struct {
	path       string
	logger     *slog.Logger
	deps       StartupDependencies
	placement  func() (EngineTarget, bool, bool)
	refresh    func(context.Context, EngineIdentity) (applicationclient.Instance, error)
	controller *placementController
	backend    *Backend
}

const configPollInterval = 2 * time.Second

func (loop startupLoop) run(ctx context.Context, current *atomic.Pointer[RuntimeState]) {
	var publicOrigin string
	if loop.deps.PublicOrigin != "" {
		var err error
		publicOrigin, err = normalizePublicOrigin(loop.deps.PublicOrigin)
		if err != nil {
			loop.logger.Error("Cloud public origin is invalid", "error", err)
			return
		}
	}
	if loop.deps.Connect == nil {
		loop.deps.Connect = connectPostgres
	}
	if loop.deps.Migrate == nil {
		loop.deps.Migrate = migratePostgres
	}
	if loop.deps.Wait == nil {
		loop.deps.Wait = waitFor
	}
	state := loop.prepare(ctx)
	if state == nil {
		return
	}
	db := state.DB
	if err := loop.deps.Migrate(ctx, db); err != nil || ctx.Err() != nil {
		db.Close()
		if ctx.Err() == nil {
			var partial *goose.PartialError
			if errors.As(err, &partial) && partial.Failed != nil {
				loop.logger.Error("Cloud startup migration failed; remediate and restart", "stage", "migration", "version", partial.Failed.Source.Version, "reason", databaseReason(err))
			} else {
				loop.logger.Error("Cloud startup migration failed; check Goose history, database permissions and connectivity, then restart", "stage", "migration", "reason", databaseReason(err))
			}
		}
		return
	}
	key, ok := loop.waitForVariableKey(ctx, db)
	if !ok {
		db.Close()
		return
	}
	state.Verifier = cloudauth.New(state.Startup.Issuer, loop.deps.IssuerTransport)
	state.setPublicOrigin(publicOrigin)
	packRoot := loop.deps.PackRoot
	if packRoot == "" {
		packRoot = cloudconfig.PackRoot
	}
	uploadsRoot := loop.deps.ManualUploadsRoot
	if uploadsRoot == "" {
		uploadsRoot = cloudconfig.ManualUploadsRoot
	}
	traceVersion := loop.controller.proxy.expectedVersion
	state.SavedUploads = savedupload.New(uploadsRoot, traceanalysis.NewServiceForCompatibilityVersion(nil, traceVersion), 0)
	historyPath := loop.deps.ApplicationHistoryPath
	if historyPath == "" {
		historyPath = cloudconfig.ApplicationHistoryPath
	}
	historyCtx, cancelHistory := context.WithTimeout(ctx, historyReadTimeout)
	history, err := openApplicationHistory(historyCtx, historyPath, loop.logger, loop.deps.invocationClock)
	cancelHistory()
	if err != nil {
		loop.logger.Warn("Cloud application history database unavailable; check the history volume and restart", "error", err)
		history = &applicationHistory{logger: loop.logger, clock: loop.deps.invocationClock}
	}
	state.history = history
	state.Applications = &ApplicationOperations{store: postgresApplicationStore{db}, publicOrigin: publicOrigin, log: state.history}
	state.variables = postgresVariableStore{db: db, key: key, log: state.history}
	packs := packStore{root: packRoot}
	state.retention = applicationRetention{db: db, packs: packs, history: history, hooks: loop.deps.retentionStorageHooks}
	state.retentionUsage = &retentionUsageStore{entries: make(map[string]retentionUsageEntry)}
	state.packHistory = retainedPackOperations{db: db, packs: packs}
	state.staging = newStagingOperations(ctx, postgresStagingStore{db: db, packs: packs, log: state.history},
		state.Startup.MissionTimeout, state.variables.configuredNames, loop.placement, loop.logger)
	store := postgresPublicationStore{db: db, packs: packs, missionTimeout: state.Startup.MissionTimeout, log: state.history}
	state.publications = newPublicationOperations(ctx, store,
		state.variables.readValues, loop.placement, loop.refresh, loop.logger)
	if !loop.closeInterruptedPublications(ctx, store) {
		state.history.close()
		db.Close()
		return
	}
	state.savedAnalysis, err = openSavedAnalysis(loop.deps.SavedAnalysisWorkspace, traceVersion)
	if err != nil {
		loop.logger.Warn("Cloud saved upload analysis cache unavailable", "error", err)
	}
	recovery := &publicationRecovery{ops: state.publications, store: store, observer: &loop.controller.proxy.observer,
		controller: loop.controller, admissions: &state.Applications.admissions}
	state.logger = loop.logger
	if loop.backend != nil {
		state.deletions = &applicationDeletions{ctx: ctx, backend: loop.backend, state: state,
			uploadsRoot: uploadsRoot, retained: loop.backend.proxy.retained.Load()}
		state.deletions.workers.Go(func() { loop.backend.proxy.observer.persistExits(ctx, db, loop.logger) })
	}
	state.publications.workers.Go(recovery.run)
	state.reloadChanged = make(chan struct{})
	current.Store(state)
	published := state
	for loop.deps.Wait(ctx, configPollInterval) {
		reloadable, err := cloudconfig.ReadReloadable(loop.path)
		if err != nil {
			loop.logger.Warn("Cloud configuration retained", "stage", "reload", "error", err)
			continue
		}
		loop.logInvalid(reloadable)
		next := *state
		next.Reloadable = reloadable
		next.reloadChanged = published.reloadChanged
		if next.Reloadable.SubscriptionPermissionCheckInterval() != published.Reloadable.SubscriptionPermissionCheckInterval() {
			next.reloadChanged = make(chan struct{})
		}
		current.Store(&next)
		if next.reloadChanged != published.reloadChanged {
			close(published.reloadChanged)
		}
		published = &next
	}
}

type savedAnalysisRuntime struct {
	root      string
	workspace *workspace.Workspace
	artifacts *artifact.Service
	queries   *traceanalysis.Service
}

func openSavedAnalysis(path, compatibilityVersion string) (savedAnalysisRuntime, error) {
	var state savedAnalysisRuntime
	var err error
	if path == "" {
		state.root, err = os.MkdirTemp("", "loomspan-cloud-analysis-")
		if err != nil {
			return savedAnalysisRuntime{}, err
		}
		path = filepath.Join(state.root, "workspace")
	}
	state.workspace, err = workspace.Open(path)
	if err == nil {
		state.queries = traceanalysis.NewServiceForCompatibilityVersion(nil, compatibilityVersion)
		state.artifacts, err = artifact.New(artifact.Config{MaxBytes: config.DefaultMaxBytes, IdleTTL: config.DefaultIdleTTL}, artifact.Dependencies{
			Workspace: state.workspace, Processor: state.queries, FileOnly: true,
		})
	}
	if err != nil {
		return savedAnalysisRuntime{}, errors.Join(err, state.close())
	}
	state.queries.SetArtifactService(state.artifacts)
	return state, nil
}

func (state savedAnalysisRuntime) close() error {
	if state.artifacts != nil {
		state.artifacts.Close()
	}
	if state.workspace != nil {
		if err := errors.Join(state.workspace.Cleanup(), state.workspace.Close()); err != nil {
			return err
		}
	}
	if state.root != "" {
		return os.RemoveAll(state.root)
	}
	return nil
}

func (loop startupLoop) closeInterruptedPublications(ctx context.Context, store postgresPublicationStore) bool {
	classify := store.classifyInterrupted
	if fixture := loop.deps.ClassifyPublications; fixture != nil {
		classify = func(ctx context.Context) error { return fixture(ctx, store.db) }
	}
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
		err := classify(attempt)
		cancel()
		if err == nil {
			return ctx.Err() == nil
		}
		loop.logger.Warn("Cloud startup waiting for publication storage", "reason", databaseReason(err))
		if !loop.deps.Wait(ctx, configPollInterval) {
			break
		}
	}
	return false
}

func (loop startupLoop) waitForVariableKey(ctx context.Context, db *sql.DB) (cipher.AEAD, bool) {
	path := loop.deps.VariableKeyFile
	if path == "" {
		path = variableKeyPath
	}
	initialize := loop.deps.InitializeVariableKey
	if initialize == nil {
		initialize = initializeVariableKey
	}
	for ctx.Err() == nil {
		key, err := initialize(ctx, db, path)
		if err == nil {
			return key, ctx.Err() == nil
		}
		loop.logger.Warn("Cloud startup waiting for application variable encryption", "stage", "variable-key", "reason", err)
		if !loop.deps.Wait(ctx, configPollInterval) {
			break
		}
	}
	return nil, false
}

func (loop startupLoop) prepare(ctx context.Context) *RuntimeState {
	for ctx.Err() == nil {
		startup, reloadable, err := cloudconfig.ReadStartup(loop.path)
		if expected := loop.deps.ExpectedMissionTimeout; err == nil && expected != nil && startup.MissionTimeout != *expected {
			err = errors.New("mounted mission timeout policy differs from the installed transport policy; correct cloud.yaml or rerun the installer")
		}
		if err == nil {
			loop.logInvalid(reloadable)
			db, settingErr := loop.connect(ctx, startup.Postgres)
			if settingErr == nil {
				if db == nil {
					return nil
				}
				return &RuntimeState{Startup: startup, Reloadable: reloadable, DB: db}
			}
			err = settingErr
		}
		loop.logger.Warn("Cloud startup waiting for configuration", "stage", "configuration", "error", err)
		if !loop.deps.Wait(ctx, configPollInterval) {
			break
		}
	}
	return nil
}

func (loop startupLoop) logInvalid(reloadable *cloudconfig.Reloadable) {
	reloadable.InvalidOverrides(func(namespace string, err error) {
		loop.logger.Warn("Cloud quota processing skipped", "application", namespace, "error", err)
	})
}

func (loop startupLoop) connect(ctx context.Context, settings cloudconfig.Postgres) (*sql.DB, error) {
	backoff := time.Second
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		db, err := loop.deps.Connect(attempt, settings)
		cancel()
		if err == nil {
			return db, nil
		}
		if ctx.Err() != nil {
			break
		}
		var settingErr databaseSettingError
		if errors.As(err, &settingErr) {
			return nil, settingErr
		}
		loop.logger.Warn("Cloud startup waiting for PostgreSQL", "stage", "database", "reason", databaseReason(err), "retry_in", backoff)
		if !loop.deps.Wait(ctx, backoff) {
			break
		}
		backoff = min(15*time.Second, backoff*2)
	}
	return nil, nil
}

func databaseReason(err error) string {
	var postgresErr *pgconn.PgError
	var connectErr *pgconn.ConnectError
	switch {
	case errors.As(err, &postgresErr):
		return fmt.Sprintf("PostgreSQL SQLSTATE %s", postgresErr.Code)
	case errors.As(err, &connectErr):
		return "check PostgreSQL reachability, login and TLS trust"
	case errors.Is(err, context.DeadlineExceeded), os.IsTimeout(err):
		return "PostgreSQL operation timed out"
	default:
		var setting databaseSettingError
		if errors.As(err, &setting) {
			return setting.Error()
		}
		return "check PostgreSQL access, password-file, TLS settings and migration state"
	}
}

type databaseSettingError string

func (err databaseSettingError) Error() string { return string(err) }

func waitFor(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
