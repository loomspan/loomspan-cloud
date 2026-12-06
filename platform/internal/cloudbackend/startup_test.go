package cloudbackend

import (
	"bytes"
	"context"
	"crypto/cipher"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/workspace"
)

func TestSavedUploadAnalysisWorkspaceRecoversAfterRestart(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "workspace")
	work, err := workspace.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(work.Transient, "interrupted-analysis")
	if err := errors.Join(os.WriteFile(stale, []byte("abandoned derived data"), 0o600), work.Close()); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(root, "saved-original")
	if err := os.WriteFile(original, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	state, err := openSavedAnalysis(path, release.FrameworkCompatibilityVersion())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := state.close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("abandoned derived data remains after restart: %v", err)
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "original" {
		t.Fatalf("workspace startup touched a file outside the cache: %v", err)
	}
}

func fakeVariableKey(context.Context, *sql.DB, string) (cipher.AEAD, error) { return nil, nil }

const startupConfig = `startup:
  issuer: https://first.invalid/auth/v1
  supabase-publishable-key: sb_publishable_fixture
  postgres:
    host: 127.0.0.1
    port: 5432
    database: fixture
    user: fixture
    password-file: /etc/loomspan/postgres/password
    tls: {mode: disable}
`

func TestStartupRereadsInvalidPostgresFileSetting(t *testing.T) {
	t.Setenv("PGSERVICE", "")
	dir := t.TempDir()
	config := filepath.Join(dir, "cloud.yaml")
	password := filepath.Join(dir, "password")
	if err := os.WriteFile(password, []byte("local-fixture-password"), 0600); err != nil {
		t.Fatal(err)
	}
	writeConfig := func(path string) {
		replaceConfig(t, config, strings.Replace(startupConfig, cloudconfig.PasswordPath, strconv.Quote(path), 1))
	}
	writeConfig(filepath.Join(dir, "missing-password"))

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	backend := New()
	listener := loopback(t)
	waiting, corrected := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	deps := StartupDependencies{
		Connect: func(_ context.Context, settings cloudconfig.Postgres) (*sql.DB, error) {
			if _, err := postgresConfig(settings); err != nil {
				return nil, err
			}
			return sql.Open("pgx", "")
		},
		Migrate:               func(context.Context, *sql.DB) error { return nil },
		InitializeVariableKey: fakeVariableKey,
		ClassifyPublications:  func(context.Context, *sql.DB) error { return nil },
		Wait: func(ctx context.Context, _ time.Duration) bool {
			select {
			case <-ctx.Done():
				return false
			case waiting <- struct{}{}:
			}
			select {
			case <-ctx.Done():
				return false
			case <-corrected:
				return true
			}
		},
	}
	go func() { done <- backend.Serve(ctx, listener, config, slog.Default(), deps) }()
	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatal("startup did not reject the unreadable password file")
	}
	address := "http://" + listener.Addr().String() + ReadinessPath
	waitForStatus(t, ctx, address, http.StatusServiceUnavailable)
	writeConfig(password)
	corrected <- struct{}{}
	waitForStatus(t, ctx, address, http.StatusOK)
	if got := stateOf(t, backend).Startup.Postgres.PasswordFile; got != password {
		t.Errorf("startup password file = %q, want %q", got, password)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestConfigReloadPublishesOneSnapshot(t *testing.T) {
	manifest, err := os.ReadFile(filepath.Join("..", "..", "deploy", "k3s", "manifests", "backend.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	manifest = bytes.ReplaceAll(manifest, []byte("\r\n"), []byte("\n"))
	if !bytes.Contains(manifest, []byte("mountPath: "+cloudconfig.ManualUploadsRoot+"\n")) {
		t.Fatalf("default manual uploads root %q differs from the backend mount", cloudconfig.ManualUploadsRoot)
	}
	uploadsRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first := `reloadable:
  subscription-permission-check-interval: 40s
  quota-defaults: {manual-upload-bytes: 11, engine-trace-bytes: 12, pack-history-bytes: 13}
  application-overrides:
    u1-sales: {manual-upload-bytes: 0}
    u2-tools: {pack-history-bytes: -1}
`
	second := `reloadable:
  subscription-permission-check-interval: 50s
  quota-defaults: {manual-upload-bytes: 21, engine-trace-bytes: 22, pack-history-bytes: 23}
  application-overrides:
    u2-tools: {engine-trace-bytes: 0}
`
	config := filepath.Join(t.TempDir(), "cloud.yaml")
	replaceConfig(t, config, startupConfig+first)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	backend := New()
	var log bytes.Buffer
	done := make(chan error, 1)
	reload, waiting := make(chan struct{}), make(chan struct{})
	db, err := sql.Open("pgx", "")
	if err != nil {
		t.Fatal(err)
	}
	deps := StartupDependencies{
		Connect:                func(context.Context, cloudconfig.Postgres) (*sql.DB, error) { return db, nil },
		Migrate:                func(context.Context, *sql.DB) error { return nil },
		InitializeVariableKey:  fakeVariableKey,
		ClassifyPublications:   func(context.Context, *sql.DB) error { return nil },
		ManualUploadsRoot:      uploadsRoot,
		ApplicationHistoryPath: filepath.Join(t.TempDir(), "history.sqlite"),
		Wait: func(ctx context.Context, _ time.Duration) bool {
			select {
			case <-ctx.Done():
				return false
			case waiting <- struct{}{}:
			}
			select {
			case <-ctx.Done():
				return false
			case <-reload:
				return true
			}
		},
	}
	listener := loopback(t)
	go func() { done <- backend.Serve(ctx, listener, config, slog.New(slog.NewTextHandler(&log, nil)), deps) }()
	wait := func() {
		t.Helper()
		select {
		case <-waiting:
		case <-ctx.Done():
			t.Fatal("reload loop did not finish a cycle")
		}
	}
	wait()
	old := stateOf(t, backend)
	if old.SavedUploads == nil {
		t.Fatal("startup omitted saved uploads")
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "traces", "single-attempt-success.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	encodedVersion := `"consoleCompatibilityVersion":` + strconv.Quote(release.FrameworkCompatibilityVersion())
	raw = bytes.Replace(raw, []byte(`"consoleCompatibilityVersion":"1.0.0-beta.10-SNAPSHOT"`), []byte(encodedVersion), 1)
	saved, domain := old.SavedUploads.Save(ctx, savedupload.SaveRequest{
		Namespace: "u1-sales", Raw: bytes.NewReader(raw), DeclaredLength: int64(len(raw)),
	})
	if domain != nil {
		t.Fatalf("save using Cloud startup store: %v (%v)", domain, domain.Unwrap())
	}
	files, err := os.ReadDir(filepath.Join(uploadsRoot, "ns-u1-sales"))
	if err != nil || len(files) != 1 {
		t.Fatalf("overridden upload mount = %v, error = %v", files, err)
	}
	quota, ok := old.Reloadable.QuotasFor("u1-sales")
	if !ok || quota != (cloudconfig.Quotas{ManualUploadBytes: 0, EngineTraceBytes: 12, PackHistoryBytes: 13}) {
		t.Fatalf("wrong initial quota: %+v, %v", quota, ok)
	}
	if _, ok = old.Reloadable.QuotasFor("u2-tools"); ok {
		t.Fatal("bad startup entry did not skip its application")
	}
	nextStartup := strings.ReplaceAll(startupConfig, "first.invalid", "second.invalid")
	nextStartup = strings.Replace(nextStartup, "  issuer:", "  mission-timeout-default: 90s\n  mission-timeout-maximum: 100s\n  issuer:", 1)
	replaceConfig(t, config, nextStartup+second)
	reload <- struct{}{}
	wait()
	next := stateOf(t, backend)
	if next.Startup.Issuer != old.Startup.Issuer || next.Startup.MissionTimeout != old.Startup.MissionTimeout ||
		next.Reloadable.SubscriptionPermissionCheckInterval() != 50*time.Second || next.DB != db {
		t.Fatalf("wrong retained startup or changed interval: %+v", next)
	}
	if old.Verifier == nil || next.Verifier != old.Verifier || old.Applications == nil || next.Applications != old.Applications {
		t.Fatal("configuration reload replaced the process-owned verifier or application operations")
	}
	entries, domain := next.SavedUploads.List(saved.Namespace)
	if next.SavedUploads != old.SavedUploads || domain != nil || len(entries) != 1 || entries[0] != saved.Entry {
		t.Fatalf("reload changed saved uploads: entries = %+v, diagnostic = %v", entries, domain)
	}
	for namespace, want := range map[string]cloudconfig.Quotas{
		"u1-sales": {ManualUploadBytes: 21, EngineTraceBytes: 22, PackHistoryBytes: 23},
		"u2-tools": {ManualUploadBytes: 21, EngineTraceBytes: 0, PackHistoryBytes: 23},
	} {
		if quota, ok := next.Reloadable.QuotasFor(namespace); !ok || quota != want {
			t.Fatalf("wrong reloaded quota for %s: %+v, %v", namespace, quota, ok)
		}
	}
	badWrites := []func(){
		func() { replaceConfig(t, config, "reloadable: [") },
		func() { replaceConfig(t, config, "reloadable: {subscription-permission-check-interval: -1s}") },
		func() {
			if err := os.Remove(config); err != nil {
				t.Fatal(err)
			}
		},
	}
	for _, badWrite := range badWrites {
		badWrite()
		reload <- struct{}{}
		wait()
		if current := stateOf(t, backend); current != next {
			t.Fatal("invalid reload changed the last valid runtime")
		}
	}
	replaceConfig(t, config, nextStartup+first)
	reload <- struct{}{}
	wait()
	badOverride := stateOf(t, backend)
	if _, ok := badOverride.Reloadable.QuotasFor("u2-tools"); ok {
		t.Fatal("bad reload entry did not skip its application")
	}
	replaceConfig(t, config, nextStartup+second)
	reload <- struct{}{}
	wait()
	if _, ok := stateOf(t, backend).Reloadable.QuotasFor("u2-tools"); !ok {
		t.Fatal("corrected application entry stayed skipped")
	}

	// Exercise readers while the same loop publishes alternating snapshots.
	stopReaders := make(chan struct{})
	invalid := make(chan struct{}, 1)
	var readers sync.WaitGroup
	readers.Go(func() {
		for {
			select {
			case <-stopReaders:
				return
			default:
			}
			state, ok := backend.Runtime()
			if !ok {
				invalid <- struct{}{}
				return
			}
			quota, _ := state.Reloadable.QuotasFor("u1-sales")
			_, secondOK := state.Reloadable.QuotasFor("u2-tools")
			interval := state.Reloadable.SubscriptionPermissionCheckInterval()
			isOld := interval == 40*time.Second && quota.ManualUploadBytes == 0 && quota.EngineTraceBytes == 12 && quota.PackHistoryBytes == 13 && !secondOK
			isNew := interval == 50*time.Second && quota.ManualUploadBytes == 21 && quota.EngineTraceBytes == 22 && quota.PackHistoryBytes == 23 && secondOK
			if !isOld && !isNew {
				invalid <- struct{}{}
				return
			}
		}
	})
	for _, candidate := range []string{first, second, first, second} {
		replaceConfig(t, config, nextStartup+candidate)
		reload <- struct{}{}
		wait()
	}
	close(stopReaders)
	readers.Wait()
	select {
	case <-invalid:
		t.Fatal("reader observed a partial reload")
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, ok := backend.Runtime(); ok {
		t.Fatal("runtime stayed available after shutdown")
	}
	if err := db.Ping(); err == nil || !strings.Contains(err.Error(), "database is closed") {
		t.Fatalf("database was not closed: %v", err)
	}
	if !strings.Contains(log.String(), "u2-tools") || !strings.Contains(log.String(), "stage=reload") {
		t.Fatalf("missing override or reload diagnostics: %q", log.String())
	}
	if startup, _, err := cloudconfig.ReadStartup(config); err != nil || startup.Issuer != "https://second.invalid/auth/v1" {
		t.Fatalf("fresh startup did not observe the new issuer: %v", err)
	}
}

func TestMissionTimeoutStartupRecoversOnSameListener(t *testing.T) {
	config := filepath.Join(t.TempDir(), "cloud.yaml")
	write := func(limit string) {
		t.Helper()
		replaceConfig(t, config, strings.Replace(startupConfig, "  issuer:",
			"  mission-timeout-maximum: "+limit+"\n  issuer:", 1))
	}
	write("45s")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	backend, listener := New(), loopback(t)
	var log bytes.Buffer
	waiting, corrected := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	attempt := make(chan struct{}, 1)
	retries := 0
	want := cloudconfig.MissionTimeoutPolicy{Default: time.Minute, Maximum: 80 * time.Second}
	deps := StartupDependencies{
		ExpectedMissionTimeout: &want,
		Connect: func(context.Context, cloudconfig.Postgres) (*sql.DB, error) {
			attempt <- struct{}{}
			return sql.Open("pgx", "")
		},
		Migrate:               func(context.Context, *sql.DB) error { return nil },
		InitializeVariableKey: fakeVariableKey,
		ClassifyPublications:  func(context.Context, *sql.DB) error { return nil },
		Wait: func(ctx context.Context, _ time.Duration) bool {
			if retries == 2 {
				<-ctx.Done()
				return false
			}
			retries++
			select {
			case <-ctx.Done():
				return false
			case waiting <- struct{}{}:
			}
			select {
			case <-ctx.Done():
				return false
			case <-corrected:
				return true
			}
		},
	}
	go func() { done <- backend.Serve(ctx, listener, config, slog.New(slog.NewTextHandler(&log, nil)), deps) }()
	address := "http://" + listener.Addr().String() + ReadinessPath
	for _, next := range []string{"90s", "80s"} {
		select {
		case <-waiting:
		case <-ctx.Done():
			t.Fatal("invalid or mismatched timeout did not keep startup waiting")
		}
		waitForStatus(t, ctx, address, http.StatusServiceUnavailable)
		select {
		case <-attempt:
			t.Fatal("invalid or mismatched timeout allowed a database connection attempt")
		default:
		}
		write(next)
		corrected <- struct{}{}
	}
	waitForStatus(t, ctx, address, http.StatusOK)
	if state := stateOf(t, backend); state.Startup.MissionTimeout != want {
		t.Fatalf("corrected policy = %+v, want %+v", state.Startup.MissionTimeout, want)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "startup.mission-timeout-maximum") ||
		!strings.Contains(log.String(), "differs from the installed transport policy") {
		t.Fatal("startup error did not identify the invalid timeout settings")
	}
}

func TestReadyFailureAndCancellation(t *testing.T) {
	for _, stage := range []string{"configuration", "database", "migration", "failed migration", "active request"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			path := filepath.Join(t.TempDir(), "cloud.yaml")
			if stage != "configuration" {
				replaceConfig(t, path, startupConfig)
			}
			backend := New()
			listener := loopback(t)
			log := &fixtureLog{migration: make(chan struct{}, 1)}
			reached := make(chan struct{}, 1)
			signal := func() {
				select {
				case reached <- struct{}{}:
				default:
				}
			}
			deps := StartupDependencies{
				InitializeVariableKey: fakeVariableKey,
				ClassifyPublications:  func(context.Context, *sql.DB) error { return nil },
				Wait: func(ctx context.Context, _ time.Duration) bool {
					if stage != "active request" {
						signal()
					}
					<-ctx.Done()
					return false
				},
				Connect: func(context.Context, cloudconfig.Postgres) (*sql.DB, error) {
					if stage == "database" {
						return nil, errors.New("synthetic password=fixture-only-value")
					}
					return sql.Open("pgx", "")
				},
				Migrate: func(ctx context.Context, _ *sql.DB) error {
					switch stage {
					case "failed migration":
						return errors.New("synthetic password=fixture-only-value")
					case "migration":
						signal()
						<-ctx.Done()
						return ctx.Err()
					default:
						return nil
					}
				},
			}
			backend.api.routes.HandleFunc("/active", func(w http.ResponseWriter, r *http.Request) {
				signal()
				<-r.Context().Done()
				w.WriteHeader(http.StatusNoContent)
			})
			done := make(chan error, 1)
			go func() { done <- backend.Serve(ctx, listener, path, slog.New(slog.NewTextHandler(log, nil)), deps) }()
			url := "http://" + listener.Addr().String()
			if stage == "active request" {
				waitForStatus(t, ctx, url+ReadinessPath, http.StatusOK)
				go func() {
					response, err := http.Get(url + "/active")
					if err == nil {
						response.Body.Close()
					}
				}()
			}
			stageReached := reached
			if stage == "failed migration" {
				stageReached = log.migration
			}
			select {
			case <-stageReached:
			case <-ctx.Done():
				t.Fatal("startup did not enter the stage")
			}
			if stage != "active request" {
				waitForStatus(t, ctx, url+ReadinessPath, http.StatusServiceUnavailable)
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			result := log.String()
			if strings.Contains(result, "fixture-only-value") ||
				(stage == "failed migration" && (!strings.Contains(result, "stage=migration") || !strings.Contains(result, "restart"))) {
				t.Fatalf("unexpected startup log %q", result)
			}
		})
	}
}

func replaceConfig(t *testing.T, path, config string) {
	t.Helper()
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cloud-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tmp.WriteString(config); err != nil {
		tmp.Close()
		t.Fatal(err)
	}
	if err := tmp.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		t.Fatal(err)
	}
}

func stateOf(t *testing.T, backend *Backend) RuntimeState {
	t.Helper()
	state, ok := backend.Runtime()
	if !ok {
		t.Fatal("runtime was not published")
	}
	return state
}

func loopback(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	return listener
}

func waitForStatus(t *testing.T, ctx context.Context, address string, status int) {
	t.Helper()
	client := &http.Client{Timeout: 250 * time.Millisecond}
	for ctx.Err() == nil {
		response, err := client.Get(address)
		if err == nil {
			response.Body.Close()
			if response.StatusCode == status {
				return
			}
		}
		waitFor(ctx, 10*time.Millisecond)
	}
	t.Fatalf("did not receive HTTP %d from %s", status, address)
}

type fixtureLog struct {
	bytes.Buffer
	migration chan struct{}
}

func (log *fixtureLog) Write(p []byte) (int, error) {
	n, err := log.Buffer.Write(p)
	if bytes.Contains(p, []byte("stage=migration")) {
		select {
		case log.migration <- struct{}{}:
		default:
		}
	}
	return n, err
}
