package cloudbackend

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/pem"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

func TestPostgresConfigUsesMountedSettings(t *testing.T) {
	for key, value := range map[string]string{
		"PGHOST": "ambient.invalid", "PGPORT": "no-port", "PGDATABASE": "ambient_db", "PGUSER": "ambient_user",
		"PGPASSWORD": "ambient-secret", "PGSSLMODE": "invalid", "PGSSLROOTCERT": "ambient.pem",
		"PGCONNECT_TIMEOUT": "-10", "PGTZ": "ambient-zone", "PGOPTIONS": "-c invalid=true",
		"PGSSLCERTMODE": "", "PGCHANNELBINDING": "invalid", "PGREQUIREAUTH": "invalid",
	} {
		t.Setenv(key, value)
	}
	t.Setenv("PGSERVICE", "")
	password := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(password, []byte("mounted-fixture-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	settings := cloudconfig.Postgres{Host: "db.invalid", Port: 6543, Database: "mounted_db", User: "mounted.user", TLSMode: "verify-full", PasswordFile: password}
	config, err := postgresConfig(settings)
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != settings.Host || config.Port != settings.Port || config.Database != settings.Database ||
		config.User != settings.User || config.Password != "mounted-fixture-value\n" || len(config.Fallbacks) != 0 ||
		len(config.RuntimeParams) != 1 || config.TLSConfig.ServerName != settings.Host || config.TLSConfig.InsecureSkipVerify {
		t.Fatal("pgx settings did not come exclusively from the Cloud configuration and password file")
	}
	t.Setenv("PGSERVICE", "ambient")
	if _, err := postgresConfig(settings); err == nil || !strings.Contains(err.Error(), "PGSERVICE") {
		t.Fatal("ambient service file override was not rejected")
	}
}

func TestPostgresMigrationIntegration(t *testing.T) {
	settings := postgresFixtureSettings(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	isolate := postgresIsolate(t, ctx, settings)
	t.Run("upgrade from baseline history", func(t *testing.T) {
		fixture := isolate(t, "upgrade")
		db := openFixture(t, ctx, fixture)
		defer db.Close()
		const migration = "00001_backend_baseline.sql"
		baseline, err := migrationFiles.ReadFile("migrations/" + migration)
		if err != nil {
			t.Fatal(err)
		}
		if err := runMigrations(ctx, db, fstest.MapFS{migration: {Data: baseline}}); err != nil {
			t.Fatal(err)
		}
		assertCount(t, db, "SELECT count(*) FROM pg_tables WHERE tablename = 'cloud_applications'", 0)
		if err := migratePostgres(ctx, db); err != nil {
			t.Fatal(err)
		}
		assertCount(t, db, "SELECT count(*) FROM goose_db_version WHERE version_id IN (1, 2) AND is_applied", 2)
		assertCount(t, db, "SELECT count(*) FROM pg_tables WHERE tablename IN ('cloud_owners','cloud_applications')", 2)
		assertCount(t, db, "SELECT count(*) FROM pg_tables WHERE tablename = 'cloud_application_memberships'", 1)
		assertCount(t, db, "SELECT count(*) FROM pg_tables WHERE tablename IN ('cloud_application_skill_roles','cloud_application_skill_role_grants')", 2)
		assertCount(t, db, "SELECT count(*) FROM pg_tables WHERE tablename IN ('cloud_application_integrations','cloud_application_integration_keys')", 2)
		assertCount(t, db, "SELECT count(*) FROM goose_db_version WHERE version_id IN (12, 13, 14, 15, 16) AND is_applied", 5)
	})
	t.Run("locked baseline, offline recovery and restart", func(t *testing.T) {
		fixture := isolate(t, "baseline")
		contents, err := fs.ReadDir(migrationFiles, "migrations")
		if err != nil || len(contents) != 16 || contents[0].Name() != "00001_backend_baseline.sql" || contents[1].Name() != "00002_owner_applications.sql" || contents[2].Name() != "00003_staged_revisions.sql" || contents[3].Name() != "00004_publication_requests.sql" ||
			contents[4].Name() != "00005_publication_operation_identity.sql" || contents[5].Name() != "00006_application_variables.sql" ||
			contents[6].Name() != "00007_mission_timeout.sql" || contents[7].Name() != "00008_publication_recovery.sql" ||
			contents[8].Name() != "00009_application_memberships.sql" || contents[9].Name() != "00010_application_skill_roles.sql" ||
			contents[10].Name() != "00011_application_integrations.sql" || contents[11].Name() != "00012_publication_attempts.sql" ||
			contents[12].Name() != "00013_publication_dispatch_marker.sql" || contents[13].Name() != "00014_application_history_identity.sql" ||
			contents[14].Name() != "00015_application_writers.sql" || contents[15].Name() != "00016_application_row_security.sql" {
			t.Fatal("production migration inventory is incorrect")
		}
		gate := loopback(t)
		realAddress := net.JoinHostPort(fixture.Host, strconv.Itoa(int(fixture.Port)))
		var available atomic.Bool
		servePostgresGate(t, gate, realAddress, &available, nil)
		fixture.Port = uint16(gate.Addr().(*net.TCPAddr).Port)
		backend := New()
		retrying := make(chan struct{}, 1)
		address, stop := serveFixture(t, ctx, backend, fixture, StartupDependencies{
			Wait: func(ctx context.Context, delay time.Duration) bool {
				if delay == time.Second {
					select {
					case retrying <- struct{}{}:
					default:
					}
				}
				return waitFor(ctx, 25*time.Millisecond)
			},
		}, slog.New(slog.DiscardHandler))
		select {
		case <-retrying:
		case <-ctx.Done():
			t.Fatal("native database connection never entered its retry loop")
		}
		waitForStatus(t, ctx, address, http.StatusServiceUnavailable)
		available.Store(true)
		waitForStatus(t, ctx, address, http.StatusOK)
		state := stateOf(t, backend)
		assertCount(t, state.DB, "SELECT count(*) FROM goose_db_version WHERE version_id IN (1, 2) AND is_applied", 2)
		stop()
		backend = New()
		address, stop = serveFixture(t, ctx, backend, fixture, StartupDependencies{}, slog.New(slog.DiscardHandler))
		defer stop()
		waitForStatus(t, ctx, address, http.StatusOK)
		assertCount(t, stateOf(t, backend).DB, "SELECT count(*) FROM goose_db_version WHERE version_id IN (1, 2)", 2)
	})
	t.Run("two independent sessions wait and commit one migration", func(t *testing.T) {
		fixture := isolate(t, "once")
		holder := openFixture(t, ctx, fixture)
		defer holder.Close()
		conn, err := holder.Conn(ctx)
		if err != nil {
			t.Fatal("could not reserve lock-holder connection")
		}
		defer conn.Close()
		const gooseLock = 4097083626
		if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", int64(gooseLock)); err != nil {
			t.Fatal("could not hold production advisory key")
		}
		first, second := openFixture(t, ctx, fixture), openFixture(t, ctx, fixture)
		defer first.Close()
		defer second.Close()
		results := make(chan error, 2)
		for _, db := range []*sql.DB{first, second} {
			go func() { results <- runMigrations(ctx, db, os.DirFS("testdata/migrations/once")) }()
		}
		for {
			var waiting int
			err := holder.QueryRowContext(ctx, `SELECT count(*) FROM pg_stat_activity
				WHERE datname = current_database() AND pid <> pg_backend_pid()
				AND query LIKE 'SELECT pg_try_advisory_lock(%'`).Scan(&waiting)
			if err != nil {
				t.Fatal("could not observe migration contenders")
			}
			if waiting == 2 {
				break
			}
			if !waitFor(ctx, 25*time.Millisecond) {
				t.Fatal("did not observe two independent advisory lock contenders")
			}
		}
		assertCount(t, holder, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('migration_effect', 'goose_db_version')", 0)
		var released bool
		if err := conn.QueryRowContext(ctx, "SELECT pg_advisory_unlock($1)", int64(gooseLock)).Scan(&released); err != nil || !released {
			t.Fatal("could not release initial advisory lock")
		}
		for range 2 {
			select {
			case err := <-results:
				if err != nil {
					t.Fatalf("locked migration failed: %s", databaseReason(err))
				}
			case <-ctx.Done():
				t.Fatal("contender did not complete")
			}
		}
		assertCount(t, holder, "SELECT count(*) FROM migration_effect WHERE value = 1", 1)
		assertCount(t, holder, "SELECT count(*) FROM goose_db_version WHERE version_id = 1 AND is_applied", 1)
	})
	t.Run("failed transaction keeps service unready", func(t *testing.T) {
		fixture := isolate(t, "failure")
		backend := New()
		log := &fixtureLog{migration: make(chan struct{}, 1)}
		address, stop := serveFixture(t, ctx, backend, fixture, StartupDependencies{
			Migrate: func(ctx context.Context, db *sql.DB) error {
				return runMigrations(ctx, db, os.DirFS("testdata/migrations/fail"))
			},
		}, slog.New(slog.NewTextHandler(log, nil)))
		defer stop()
		select {
		case <-log.migration:
		case <-ctx.Done():
			t.Fatal("migration did not finish")
		}
		waitForStatus(t, ctx, address, http.StatusServiceUnavailable)
		stop()
		if !strings.Contains(log.String(), "stage=migration") || !strings.Contains(log.String(), "version=1") ||
			!strings.Contains(log.String(), "42P01") || !strings.Contains(log.String(), "restart") {
			t.Fatalf("incomplete migration diagnostic: %q", log.String())
		}
		db := openFixture(t, ctx, fixture)
		defer db.Close()
		assertCount(t, db, "SELECT count(*) FROM pg_tables WHERE tablename = 'migration_effect'", 0)
		assertCount(t, db, "SELECT count(*) FROM goose_db_version WHERE version_id = 1 AND is_applied", 0)
	})
	t.Run("native TLS verifies trust and hostname", func(t *testing.T) {
		certServer := httptest.NewTLSServer(http.NotFoundHandler())
		certServer.Close()
		certificates := certServer.TLS.Certificates
		ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificates[0].Certificate[0]})
		caPath := filepath.Join(t.TempDir(), "ca.crt")
		if err := os.WriteFile(caPath, ca, 0600); err != nil {
			t.Fatal(err)
		}
		gate := loopback(t)
		realAddress := net.JoinHostPort(settings.Host, strconv.Itoa(int(settings.Port)))
		var available atomic.Bool
		available.Store(true)
		servePostgresGate(t, gate, realAddress, &available, &tls.Config{Certificates: certificates, MinVersion: tls.VersionTLS12})
		fixture := settings
		fixture.Port = uint16(gate.Addr().(*net.TCPAddr).Port)
		fixture.TLSMode = "verify-full"
		fixture.RootCAFile = caPath
		db := openFixture(t, ctx, fixture)
		db.Close()
		for _, changed := range []cloudconfig.Postgres{
			{Host: "localhost", Port: fixture.Port, Database: fixture.Database, User: fixture.User, TLSMode: fixture.TLSMode, PasswordFile: fixture.PasswordFile, RootCAFile: fixture.RootCAFile},
			{Host: fixture.Host, Port: fixture.Port, Database: fixture.Database, User: fixture.User, TLSMode: fixture.TLSMode, PasswordFile: fixture.PasswordFile},
		} {
			short, cancel := context.WithTimeout(ctx, 3*time.Second)
			db, err := connectPostgres(short, changed)
			cancel()
			if err == nil {
				db.Close()
				t.Fatal("an invalid database TLS target was accepted")
			}
		}
	})
}

func postgresFixtureSettings(t *testing.T) cloudconfig.Postgres {
	t.Helper()
	port, configured := os.LookupEnv("LOOMSPAN_TEST_PGPORT")
	if !configured {
		t.Skip("requires an explicit disposable loopback PostgreSQL fixture with LOOMSPAN_TEST_PGPORT, LOOMSPAN_TEST_PGUSER, LOOMSPAN_TEST_PGDB and LOOMSPAN_TEST_PGPASSWORD_FILE")
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	database, user, passwordFile := os.Getenv("LOOMSPAN_TEST_PGDB"), os.Getenv("LOOMSPAN_TEST_PGUSER"), os.Getenv("LOOMSPAN_TEST_PGPASSWORD_FILE")
	if err != nil || portNumber == 0 || !strings.HasPrefix(database, "loomspan_test_") || user == "" || !filepath.IsAbs(passwordFile) {
		t.Fatal("supply a loopback port, dedicated loomspan_test_* database, explicit username and absolute fixture password path")
	}
	t.Setenv("PGSERVICE", "")
	return cloudconfig.Postgres{Host: "127.0.0.1", Port: uint16(portNumber), Database: database, User: user, TLSMode: "disable", PasswordFile: passwordFile}
}

func postgresIsolate(t *testing.T, ctx context.Context, settings cloudconfig.Postgres) func(*testing.T, string) cloudconfig.Postgres {
	t.Helper()
	admin := openFixture(t, ctx, settings)
	t.Cleanup(func() { admin.Close() })
	return func(t *testing.T, suffix string) cloudconfig.Postgres {
		t.Helper()
		fixture := settings
		fixture.Database = fmt.Sprintf("loomspan_test_%d_%s", time.Now().UnixNano(), suffix)
		if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+fixture.Database); err != nil {
			t.Fatal("dedicated fixture role needs CREATE DATABASE access")
		}
		t.Cleanup(func() {
			cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			if _, err := admin.ExecContext(cleanup, "DROP DATABASE "+fixture.Database); err != nil {
				t.Error("could not remove isolated fixture database")
			}
		})
		return fixture
	}
}

func openFixture(t *testing.T, ctx context.Context, settings cloudconfig.Postgres) *sql.DB {
	t.Helper()
	db, err := connectPostgres(ctx, settings)
	if err != nil {
		t.Fatalf("explicit loopback Postgres fixture is unavailable: %s", databaseReason(err))
	}
	return db
}

func assertCount(t *testing.T, db *sql.DB, statement string, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var got int
	if err := db.QueryRowContext(ctx, statement).Scan(&got); err != nil || got != want {
		t.Fatalf("fixture count for %q = %d, want %d, failure %v", statement, got, want, err != nil)
	}
}

func serveFixture(t *testing.T, ctx context.Context, backend *Backend, settings cloudconfig.Postgres, deps StartupDependencies, logger *slog.Logger, issuer ...string) (string, func()) {
	t.Helper()
	address, stop, _ := serveFixtureWithConfigPath(t, ctx, backend, settings, deps, logger, issuer...)
	return address, stop
}

func serveFixtureWithConfigPath(t *testing.T, ctx context.Context, backend *Backend, settings cloudconfig.Postgres, deps StartupDependencies, logger *slog.Logger, issuer ...string) (string, func(), string) {
	t.Helper()
	if deps.PublicOrigin == "" {
		deps.PublicOrigin = "https://cloud.example.test"
	}
	if deps.ApplicationHistoryPath == "" {
		deps.ApplicationHistoryPath = newHistoryFixturePath(t, t.TempDir())
	}
	if deps.VariableKeyFile == "" {
		deps.VariableKeyFile = filepath.Join(t.TempDir(), "variable-key")
		writeFixtureVariableKey(t, deps.VariableKeyFile, 1)
	}
	issuerURL := "https://offline.invalid/auth/v1"
	if len(issuer) > 0 {
		issuerURL = issuer[0]
	}
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	replaceConfig(t, path, fmt.Sprintf(`startup:
  issuer: %q
  supabase-publishable-key: sb_publishable_fixture
  postgres:
    host: %q
    port: %d
    database: %q
    user: %q
    password-file: %q
    tls: {mode: %q}
`, issuerURL, settings.Host, settings.Port, settings.Database, settings.User, settings.PasswordFile, settings.TLSMode))
	address, stop := serveFixtureFromConfig(t, ctx, backend, path, deps, logger)
	return address, stop, path
}

func serveFixtureFromConfig(t *testing.T, ctx context.Context, backend *Backend, path string, deps StartupDependencies, logger *slog.Logger) (string, func()) {
	t.Helper()
	listener := loopback(t)
	serverCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- backend.Serve(serverCtx, listener, path, logger, deps) }()
	stop := sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error("fixture server shutdown failed:", err)
		}
	})
	t.Cleanup(stop)
	return "http://" + listener.Addr().String() + ReadinessPath, stop
}

// servePostgresGate relays real PostgreSQL traffic once enabled. When a TLS test
// server is supplied, it handles the native SSLRequest before relaying.
func servePostgresGate(t *testing.T, listener net.Listener, upstream string, available *atomic.Bool, tlsConfig *tls.Config) {
	t.Helper()
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func(client net.Conn) {
				defer client.Close()
				if !available.Load() {
					return
				}
				if tlsConfig != nil {
					var request [8]byte
					if _, err := io.ReadFull(client, request[:]); err != nil ||
						request != [8]byte{0, 0, 0, 8, 4, 210, 22, 47} {
						return
					}
					if _, err := client.Write([]byte{'S'}); err != nil {
						return
					}
					client = tls.Server(client, tlsConfig)
				}
				server, err := net.DialTimeout("tcp", upstream, time.Second)
				if err != nil {
					return
				}
				defer server.Close()
				go func() {
					_, _ = io.Copy(server, client)
					server.Close()
				}()
				_, _ = io.Copy(client, server)
			}(connection)
		}
	}()
}
