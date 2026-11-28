package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudconfig"
	"github.com/pressly/goose/v3"
)

type RuntimeState struct {
	Startup      cloudconfig.Startup
	Reloadable   *cloudconfig.Reloadable
	DB           *sql.DB
	Verifier     *cloudauth.Verifier
	Applications *ApplicationOperations
	staging      *stagingOperations
	publications *publicationOperations
	logger       *slog.Logger
}

func (backend *Backend) Runtime() (RuntimeState, bool) {
	if state := backend.runtime.Load(); state != nil {
		return *state, true
	}
	return RuntimeState{}, false
}

type StartupDependencies struct {
	Connect         func(context.Context, cloudconfig.Postgres) (*sql.DB, error)
	Migrate         func(context.Context, *sql.DB) error
	IssuerTransport http.RoundTripper
	// PackRoot overrides the deployed pack mount for disposable fixtures.
	PackRoot string
	// Wait controls background work timing in tests. It returns false on cancellation.
	Wait func(context.Context, time.Duration) bool
}

type startupLoop struct {
	path      string
	logger    *slog.Logger
	deps      StartupDependencies
	placement func() (EngineTarget, bool, bool)
	refresh   func(context.Context, EngineIdentity) (applicationclient.Instance, error)
}

const configPollInterval = 2 * time.Second

func (loop startupLoop) run(ctx context.Context, current *atomic.Pointer[RuntimeState]) {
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
	state.Verifier = cloudauth.New(state.Startup.Issuer, loop.deps.IssuerTransport)
	state.Applications = &ApplicationOperations{store: postgresApplicationStore{db}}
	packRoot := loop.deps.PackRoot
	if packRoot == "" {
		packRoot = cloudconfig.PackRoot
	}
	state.staging = newStagingOperations(ctx, postgresStagingStore{db: db, packs: packStore{root: packRoot}}, loop.placement, loop.logger)
	state.publications = newPublicationOperations(ctx, postgresPublicationStore{db: db, packs: packStore{root: packRoot}}, loop.placement, loop.refresh, loop.logger)
	state.logger = loop.logger
	current.Store(state)
	for loop.deps.Wait(ctx, configPollInterval) {
		reloadable, err := cloudconfig.ReadReloadable(loop.path)
		if err != nil {
			loop.logger.Warn("Cloud configuration retained", "stage", "reload", "error", err)
			continue
		}
		loop.logInvalid(reloadable)
		next := *state
		next.Reloadable = reloadable
		current.Store(&next)
	}
}

func (loop startupLoop) prepare(ctx context.Context) *RuntimeState {
	for ctx.Err() == nil {
		startup, reloadable, err := cloudconfig.ReadStartup(loop.path)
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
