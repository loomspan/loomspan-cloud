package cloudbackend

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func migratePostgres(ctx context.Context, db *sql.DB) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	return runMigrations(ctx, db, files)
}

func runMigrations(ctx context.Context, db *sql.DB, files fs.FS) error {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files,
		goose.WithSessionLocker(boundedMigrationLocker{locker}),
		goose.WithDisableGlobalRegistry(true),
		goose.WithSlog(slog.New(slog.DiscardHandler)),
	)
	if err != nil {
		return fmt.Errorf("load embedded migrations: %w", err)
	}
	// Up checks and can create the migration history without a lock.
	// ApplyVersion checks and applies each version on the locked SQL session.
	for _, source := range provider.ListSources() {
		_, err := provider.ApplyVersion(ctx, source.Version, true)
		if err != nil {
			_, joined := err.(interface{ Unwrap() []error })
			if joined || !errors.Is(err, goose.ErrAlreadyApplied) {
				return err
			}
		}
	}
	return nil
}

type boundedMigrationLocker struct {
	lock.SessionLocker
}

func (locker boundedMigrationLocker) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	// Goose detaches unlock from the startup context so cancellation still
	// releases the advisory lock. A stalled connection must not stop shutdown.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return locker.SessionLocker.SessionUnlock(ctx, conn)
}
