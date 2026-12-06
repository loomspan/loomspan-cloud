package main

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudbackend"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/webassets"
)

func TestPrintVerifiedAssetVersions(t *testing.T) {
	const cloud = "1.0.0-beta.11"
	const framework = "1.0.0-beta.10"
	for _, test := range []string{"valid", "missing", "wrong Cloud version", "modified asset", "invalid Framework version"} {
		t.Run(test, func(t *testing.T) {
			files := fstest.MapFS{
				webassets.DefaultEntry:        {Data: []byte(`<script type="module" src="/assets/app-12345678.js"></script>`)},
				webassets.DefaultViteManifest: {Data: []byte(`{"index.html":{"file":"assets/app-12345678.js","isEntry":true}}`)},
				"assets/app-12345678.js":      {Data: []byte("export {};")},
			}
			inventory, err := webassets.Inventory(files)
			if err != nil {
				t.Fatal(err)
			}
			manifestCloud := cloud
			if test == "wrong Cloud version" {
				manifestCloud = framework
			}
			manifest, err := json.Marshal(webassets.Manifest{
				SchemaVersion: webassets.CurrentSchema, ProductVersion: manifestCloud, EntryDocument: webassets.DefaultEntry,
				ViteManifest: webassets.ViteFile{
					Path: webassets.DefaultViteManifest, SHA256: fmt.Sprintf("%x", sha256.Sum256(files[webassets.DefaultViteManifest].Data)),
				},
				Assets: inventory,
			})
			if err != nil {
				t.Fatal(err)
			}
			if test != "missing" {
				files[webassets.ManifestName] = &fstest.MapFile{Data: manifest}
			}
			if test == "modified asset" {
				files["assets/app-12345678.js"].Data = []byte("modified")
			}
			frameworkVersion := framework
			if test == "invalid Framework version" {
				frameworkVersion = "${project.version}"
			}
			var output bytes.Buffer
			err = printVerifiedAssetVersions(&output, func() (fs.FS, error) { return files, nil }, cloud, frameworkVersion)
			if test == "valid" {
				if err != nil || strings.TrimSpace(output.String()) != `{"productVersion":"1.0.0-beta.11","frameworkCompatibilityVersion":"1.0.0-beta.10"}` {
					t.Fatalf("verification output %q: %v", output.String(), err)
				}
			} else if err == nil || output.Len() != 0 {
				t.Fatalf("unexpected verification output %q: %v", output.String(), err)
			}
		})
	}
}

func TestReadInvokeBudgets(t *testing.T) {
	for _, tc := range []struct {
		name, settings, want string
	}{
		{"implicit", "", `{"default":"60s","maximum":"120s","engine":"135s","public":"150s","publicNanoseconds":"150000000000"}`},
		{"phase one", "  mission-timeout-maximum: 60s\n", `{"default":"60s","maximum":"60s","engine":"75s","public":"90s","publicNanoseconds":"90000000000"}`},
		{"fraction", "  mission-timeout-default: 15s\n  mission-timeout-maximum: 20.5s\n", `{"default":"15s","maximum":"20500000000ns","engine":"35500000000ns","public":"50500000000ns","publicNanoseconds":"50500000000"}`},
		{"largest", "  mission-timeout-maximum: 9223372006854775807ns\n", `{"default":"60s","maximum":"9223372006854775807ns","engine":"9223372021854775807ns","public":"9223372036854775807ns","publicNanoseconds":"9223372036854775807"}`},
		{"overflow", "  mission-timeout-maximum: 9223372006854775808ns\n", ""},
		{"duplicate", "  mission-timeout-maximum: 60s\n  mission-timeout-maximum: 75s\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cloud.yaml")
			if err := os.WriteFile(path, []byte("startup:\n  issuer: offline-fixture\n  postgres: not-needed\n"+tc.settings+"reloadable: ignored\n"), 0600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err := printInvokeBudgets(&output, path)
			if tc.want == "" {
				if err == nil || !strings.Contains(err.Error(), "startup.mission-timeout-maximum") || output.Len() != 0 {
					t.Fatalf("invalid output: %q, %v", output.Bytes(), err)
				}
			} else if err != nil || strings.TrimSpace(output.String()) != tc.want {
				t.Fatalf("output = %q, %v", output.Bytes(), err)
			}
		})
	}
}

func fakeVariableKey(context.Context, *sql.DB, string) (cipher.AEAD, error) { return nil, nil }

func TestCreateApplicationRouteRequiresBearer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	if err := os.WriteFile(path, []byte(`startup:
  issuer: https://issuer.invalid/auth/v1
  supabase-publishable-key: sb_publishable_fixture
  postgres:
    host: 127.0.0.1
    port: 5432
    database: fixture
    user: fixture
    password-file: /etc/loomspan/postgres/password
    tls: {mode: disable}
`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan error, 1)
	go func() {
		done <- cloudbackend.New().Serve(ctx, listener, path, slog.Default(), cloudbackend.StartupDependencies{
			Connect:               func(context.Context, cloudconfig.Postgres) (*sql.DB, error) { return sql.Open("pgx", "") },
			Migrate:               func(context.Context, *sql.DB) error { return nil },
			InitializeVariableKey: fakeVariableKey,
			ClassifyPublications:  func(context.Context, *sql.DB) error { return nil },
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	client := &http.Client{Timeout: time.Second}
	base := "http://" + listener.Addr().String()
	for ctx.Err() == nil {
		res, err := client.Get(base + "/readyz")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if ctx.Err() != nil {
		t.Fatal("backend did not become ready")
	}
	res, err := client.Post(base+"/api/cloud/v1/applications", "application/json", strings.NewReader(`{"slug":"sales"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct{ Message string }
	if res.StatusCode != http.StatusUnauthorized || json.NewDecoder(res.Body).Decode(&body) != nil || body.Message == "" {
		t.Fatalf("Create returned %d, want 401 with a JSON message", res.StatusCode)
	}
}

func TestFullCloudReadinessRecoversOnSameListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	write := func(contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := func(issuer, postgresHost string) string {
		return fmt.Sprintf(`startup:
  issuer: %s
  supabase-publishable-key: sb_publishable_fixture
  postgres:
    host: %s
    port: 5432
    database: fixture
    user: fixture
    password-file: /etc/loomspan/postgres/password
    tls:
      mode: disable
`, issuer, postgresHost)
	}
	pause, advance := make(chan time.Duration), make(chan struct{})
	migrating, finishMigration := make(chan struct{}), make(chan struct{})
	var dialOK atomic.Bool
	done := make(chan error, 1)
	write("startup: [")
	go func() {
		done <- cloudbackend.New().Serve(ctx, listener, path, slog.Default(), cloudbackend.StartupDependencies{
			InitializeVariableKey: fakeVariableKey,
			ClassifyPublications:  func(context.Context, *sql.DB) error { return nil },
			Wait: func(ctx context.Context, delay time.Duration) bool {
				select {
				case pause <- delay:
				case <-ctx.Done():
					return false
				}
				select {
				case <-advance:
					return true
				case <-ctx.Done():
					return false
				}
			},
			Connect: func(context.Context, cloudconfig.Postgres) (*sql.DB, error) {
				if !dialOK.Load() {
					return nil, errors.New("fixture offline")
				}
				return sql.Open("pgx", "")
			},
			Migrate: func(ctx context.Context, _ *sql.DB) error {
				close(migrating)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-finishMigration:
					return nil
				}
			},
		})
	}()
	expectPause := func(want time.Duration) {
		t.Helper()
		select {
		case delay := <-pause:
			if delay != want {
				t.Fatalf("retry delay = %v, want %v", delay, want)
			}
		case <-ctx.Done():
			t.Fatal("startup did not reach next retry")
		}
	}
	client := &http.Client{Timeout: time.Second}
	check := func(route string, want int) {
		t.Helper()
		response, err := client.Get("http://" + listener.Addr().String() + route)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("%s = %d, want %d", route, response.StatusCode, want)
		}
	}
	expectPause(2 * time.Second)
	check("/readyz", 503)
	check("/standalone-route", 503)
	for _, invalidConfig := range []string{
		config("https://", "localhost"),
		config("http://issuer.invalid", "localhost"),
		config("https://issuer.invalid/auth/v1", "localhost:5432"),
		config("https://issuer.invalid/auth/v1", "db..invalid"),
	} {
		write(invalidConfig)
		advance <- struct{}{}
		expectPause(2 * time.Second)
		check("/readyz", 503)
	}
	write(config("https://issuer.invalid/auth/v1", "localhost"))
	advance <- struct{}{}
	for index, delay := range []time.Duration{1, 2, 4, 8, 15, 15} {
		expectPause(delay * time.Second)
		check("/readyz", 503)
		if index == 5 {
			dialOK.Store(true)
		}
		advance <- struct{}{}
	}
	select {
	case <-migrating:
	case <-ctx.Done():
		t.Fatal("startup did not reach migrations")
	}
	check("/readyz", 503)
	close(finishMigration)
	expectPause(2 * time.Second)
	check("/readyz", 200)
	check("/standalone-route", 404)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestFullCloudStartupStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	path := filepath.Join(t.TempDir(), "missing.yaml")
	go func() {
		done <- run(ctx, cloudbackend.New(), "127.0.0.1:0", path, cloudbackend.StartupDependencies{})
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Full Cloud startup did not stop after cancellation")
	}
}

func TestFullCloudStartupReportsBindFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := run(context.Background(), cloudbackend.New(), listener.Addr().String(), "", cloudbackend.StartupDependencies{}); err == nil {
		t.Fatal("expected bind failure")
	}
}
