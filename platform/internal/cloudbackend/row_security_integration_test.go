package cloudbackend

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestPostgresRowSecurityIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	isolate := postgresIsolate(t, ctx, postgresFixtureSettings(t))
	fixture := isolate(t, "rls")
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}

	// Discover tables after migration so new application tables are covered too.
	// Goose owns the migration ledger, which is not an application table.
	assertCount(t, db, `SELECT count(*) FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
		  AND c.relname <> 'goose_db_version'
		  AND (NOT c.relrowsecurity OR c.relforcerowsecurity
		       OR c.relowner <> current_user::regrole
		       OR EXISTS (SELECT FROM pg_policy WHERE polrelid = c.oid))`, 0)

	store := postgresApplicationStore{db: db}
	app, _, err := store.create(ctx, "owner@example.test", "private")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := store.findCurrent(ctx, app.Namespace); err != nil || got.Namespace != app.Namespace {
		t.Fatalf("backend read after create: namespace %q, error %v", got.Namespace, err)
	}

	// Browser and OAuth sessions share the same non-owner database privileges.
	// Simulate an accidental grant. Roll back both the role and its privileges.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	client := fixture.Database + "_client"
	for _, stmt := range []string{
		"CREATE ROLE " + client + " NOLOGIN NOSUPERUSER NOBYPASSRLS",
		"GRANT " + client + " TO CURRENT_USER",
		"GRANT USAGE ON SCHEMA public TO " + client,
		"GRANT SELECT, INSERT, UPDATE, DELETE ON cloud_applications TO " + client,
		"SET LOCAL ROLE " + client,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	var protected bool
	if err := tx.QueryRowContext(ctx, `SELECT row_security_active('cloud_applications')
		AND has_table_privilege('cloud_applications', 'INSERT')`).Scan(&protected); err != nil || !protected {
		t.Fatalf("expected an INSERT grant with active row security, got %v, error %v", protected, err)
	}
	var visible int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM cloud_applications").Scan(&visible); err != nil || visible != 0 {
		t.Fatalf("client read: visible rows %d, error %v", visible, err)
	}
	for _, stmt := range []string{
		"UPDATE cloud_applications SET requests_enabled = false WHERE namespace = $1",
		"DELETE FROM cloud_applications WHERE namespace = $1",
	} {
		result, err := tx.ExecContext(ctx, stmt, app.Namespace)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := result.RowsAffected(); err != nil || n != 0 {
			t.Fatalf("%s: affected rows %d, error %v", stmt, n, err)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO cloud_applications (namespace, owner_id, slug)
		VALUES ('u' || $1::bigint || '-other', $1, 'other')`, app.OwnerID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("expected row security to reject client insert, got %v", err)
	}
}
