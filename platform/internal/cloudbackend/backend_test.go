package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
)

func TestFullCloudWiresSharedProxyWithoutStandaloneRoutes(t *testing.T) {
	backend := New()
	if backend.api.proxy != backend.proxy || backend.placement.proxy != backend.proxy || backend.router.proxy != backend.proxy {
		t.Fatal("Full Cloud components must share one Console proxy")
	}
	if backend.api.placement != backend.placement || backend.api.router != backend.router {
		t.Fatal("Cloud API must share the composed placement controller and router")
	}
	if backend.proxy.expectedVersion != release.FrameworkCompatibilityVersion() {
		t.Fatal("Console proxy must use the linked compatibility version")
	}
	address, err := applicationclient.NormalizeAddress("https://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	policy := applicationclient.NetworkPolicy{
		ConnectTimeout: time.Second, ResponseHeaderTimeout: time.Second, RequestTimeout: time.Second,
		CABundlePEM: []byte("invalid"),
	}
	if _, err := backend.proxy.newClient(address, policy); err == nil {
		t.Fatal("shared application client did not enforce the supplied trust policy")
	}
	policy.CABundlePEM = nil
	client, err := backend.proxy.newClient(address, policy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/"},
		{http.MethodPost, "/api/console/v1/bootstrap"},
		{http.MethodPost, "/api/console/v1/pairing/exchange"},
		{http.MethodPost, "/api/console/v1/observability/instance"},
	} {
		recorder := httptest.NewRecorder()
		backend.Handler().ServeHTTP(recorder, httptest.NewRequest(route.method, route.path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404", route.method, route.path, recorder.Code)
		}
	}
}

func TestFullCloudProxyRequiresFrameworkCompatibility(t *testing.T) {
	const instanceID = "11111111-1111-4111-8111-111111111111"
	frameworkVersion := release.FrameworkCompatibilityVersion()
	wrongVersion := release.ProductVersion()
	if wrongVersion == frameworkVersion {
		wrongVersion += "-different"
	}
	for _, tc := range []struct {
		name, version string
		compatible    bool
	}{
		{"pinned Framework", frameworkVersion, true},
		{"Cloud product or differing version", wrongVersion, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				if request.URL.Path != "/_loomspan/observability/v1/instance" || request.Header.Get(applicationclient.APIKeyHeader) != "local-probe-credential" {
					http.Error(response, "unexpected probe", http.StatusBadRequest)
					return
				}
				response.Header().Set(applicationclient.InstanceIDHeader, instanceID)
				response.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(response).Encode(map[string]any{
					"instanceId": instanceID, "consoleCompatibilityVersion": tc.version, "observedAt": "2026-01-01T00:00:00Z",
					"liveMonitoringAvailable": true, "namespaces": []any{},
				})
			}))
			t.Cleanup(server.Close)
			address, err := applicationclient.NormalizeAddress(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client, err := New().proxy.newClient(address, applicationclient.NetworkPolicy{
				ConnectTimeout: time.Second, ResponseHeaderTimeout: time.Second, RequestTimeout: time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)
			instance, err := client.Probe(t.Context(), consoleKey("local-probe-credential"))
			if tc.compatible {
				if err != nil || instance.ConsoleCompatibilityVersion != frameworkVersion {
					t.Fatalf("pinned instance = %+v, %v", instance, err)
				}
				return
			}
			var failure *applicationclient.Failure
			if !errors.As(err, &failure) || failure.Kind != applicationclient.FailureIncompatible ||
				failure.Expected != frameworkVersion || failure.Observed != wrongVersion {
				t.Fatalf("unexpected compatibility result: %v", err)
			}
		})
	}
}

func TestEngineWorkerFailureLeavesDatabaseReadinessIndependent(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	replaceConfig(t, path, startupConfig)
	backend := New()
	observer := &backend.proxy.observer
	exiting, retrying, discover := make(chan struct{}), make(chan struct{}), make(chan struct{})
	observer.source = func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		if waitSignal(ctx, discover) {
			update(map[string]EnginePod{"pod": {Namespace: engineNamespace, Name: engineName, UID: "pod", IP: "127.0.0.1"}}, true)
		}
		<-ctx.Done()
	}
	observer.newClient = func(EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
		return nil, nil, errors.New("local fixture does not have engine TLS")
	}
	observer.wait = func(ctx context.Context, _ time.Duration) bool {
		close(retrying)
		<-ctx.Done()
		close(exiting)
		return false
	}
	listener := loopback(t)
	done := make(chan error, 1)
	go func() {
		done <- backend.Serve(ctx, listener, path, slog.New(slog.NewTextHandler(io.Discard, nil)), StartupDependencies{
			Connect:               func(context.Context, cloudconfig.Postgres) (*sql.DB, error) { return sql.Open("pgx", "") },
			Migrate:               func(context.Context, *sql.DB) error { return nil },
			InitializeVariableKey: fakeVariableKey,
			ClassifyPublications:  func(context.Context, *sql.DB) error { return nil },
		})
	}()
	endpoint := "http://" + listener.Addr().String() + ReadinessPath
	waitForStatus(t, ctx, endpoint, http.StatusOK)
	close(discover)
	awaitSignal(t, retrying)
	waitForStatus(t, ctx, endpoint, http.StatusOK)
	assertNoDispatch(t, backend)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("backend shutdown did not join engine observation")
	}
	select {
	case <-exiting:
	default:
		t.Fatal("engine observer was still active when Serve returned")
	}
}
