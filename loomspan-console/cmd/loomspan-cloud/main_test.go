package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudbackend"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudconfig"
)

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
