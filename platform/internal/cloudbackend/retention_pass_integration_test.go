package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
	"github.com/loomspan/loomspan-cloud/platform/internal/webassets"
	"github.com/loomspan/loomspan-cloud/platform/internal/webhost"
)

type retentionLogBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (logs *retentionLogBuffer) Write(p []byte) (int, error) {
	logs.mu.Lock()
	defer logs.mu.Unlock()
	return logs.buffer.Write(p)
}

func (logs *retentionLogBuffer) String() string {
	logs.mu.Lock()
	defer logs.mu.Unlock()
	return logs.buffer.String()
}

type retentionIntegration struct {
	ctx                               context.Context
	backend                           *Backend
	client                            retentionClient
	state                             RuntimeState
	engineRoot, packRoot, uploadsRoot string
	cutoff, recent                    time.Time
	logger                            *slog.Logger
	logs                              *retentionLogBuffer
	reload                            func(string)
	restart                           func() (*Backend, retentionClient)
	origin                            string
	issuer                            *restIssuer
}

func newRetentionIntegration(t *testing.T, suffix string, packRemoval func(string, packCandidate) error) retentionIntegration {
	t.Helper()
	return startRetentionIntegration(t, suffix, packRemoval, false)
}

func startRetentionIntegration(t *testing.T, suffix string, packRemoval func(string, packCandidate) error, browserAssets bool) retentionIntegration {
	t.Helper()
	return startRetentionIntegrationWithBackend(t, suffix, packRemoval, browserAssets, nil)
}

func startRetentionIntegrationWithBackend(t *testing.T, suffix string, packRemoval func(string, packCandidate) error, browserAssets bool,
	configure func(*Backend, string),
) retentionIntegration {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	t.Cleanup(cancel)
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, suffix)
	engine, packs, uploads := t.TempDir(), t.TempDir(), t.TempDir()
	history := newHistoryFixturePath(t, t.TempDir())
	variableKey := filepath.Join(t.TempDir(), "variable-key")
	writeFixtureVariableKey(t, variableKey, 1)
	now := time.Now().UTC().Truncate(time.Second)
	logs := new(retentionLogBuffer)
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	tls := makePeerFixtureTLS(t, retentionServerName, retentionClientURI)
	worker := writeRetentionTestTLS(t, tls.caPEM, tls.management)
	settingsPoll := make(chan struct{})
	issuer := newRESTIssuer(t)
	var target atomic.Pointer[httputil.ReverseProxy]
	frontend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxy := target.Load()
		if proxy == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(frontend.Close)
	pointAt := func(readyURL string) {
		t.Helper()
		destination, err := url.Parse(strings.TrimSuffix(readyURL, ReadinessPath))
		if err != nil {
			t.Fatal(err)
		}
		target.Store(httputil.NewSingleHostReverseProxy(destination))
	}
	deps := StartupDependencies{
		PublicOrigin: frontend.URL, IssuerTransport: issuer.server.Client().Transport,
		PackRoot: packs, EngineTraceRoot: engine, ManualUploadsRoot: uploads,
		VariableKeyFile: variableKey, ApplicationHistoryPath: history,
		invocationClock: func() time.Time { return now }, retentionStorageHooks: &retentionStorageHooks{beforePackRemove: packRemoval},
		retentionServerTLSDir: writeRetentionTestTLS(t, tls.caPEM, tls.server),
		Wait: func(ctx context.Context, delay time.Duration) bool {
			if delay == configPollInterval {
				return waitSignal(ctx, settingsPoll)
			}
			return waitFor(ctx, delay)
		},
	}
	newBackend := func() *Backend {
		backend := New()
		if browserAssets {
			assets, err := webassets.Embedded()
			if err != nil {
				t.Fatal(err)
			}
			backend.browser = webhost.StaticHandler(assets, backend.browserIssuerOrigin)
		} else {
			backend.browser = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "browser") })
		}
		if configure != nil {
			configure(backend, engine)
		}
		return backend
	}
	private := loopback(t)
	deps.retentionListener = private
	backend := newBackend()
	address, stop, configPath := serveFixtureWithConfigPath(t, ctx, backend, settings, deps, logger, issuer.url)
	client, err := newRetentionClient("https://"+private.Addr().String(), worker)
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, ctx, address, http.StatusOK)
	pointAt(address)
	waitForStatus(t, ctx, strings.TrimSuffix(address, ReadinessPath)+retentionPrefix+"/snapshot", http.StatusNotFound)
	base, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	active := backend
	reload := func(fields string) {
		t.Helper()
		current := active.runtime.Load().reloadChanged
		replaceConfig(t, configPath, string(base)+"reloadable:\n"+fields)
		select {
		case settingsPoll <- struct{}{}:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		awaitSignal(t, current)
	}
	restart := func() (*Backend, retentionClient) {
		t.Helper()
		stop()
		restartedPrivate := loopback(t)
		deps.retentionListener = restartedPrivate
		restarted := newBackend()
		addr, _ := serveFixtureFromConfig(t, ctx, restarted, configPath, deps, logger)
		waitForStatus(t, ctx, addr, http.StatusOK)
		pointAt(addr)
		active = restarted
		peer, err := newRetentionClient("https://"+restartedPrivate.Addr().String(), worker)
		if err != nil {
			t.Fatal(err)
		}
		return restarted, peer
	}
	return retentionIntegration{ctx, backend, client, stateOf(t, backend), engine, packs, uploads,
		now.Add(-historyRetention), now.Add(-time.Hour), logger, logs, reload, restart, frontend.URL, issuer}
}

func (fixture retentionIntegration) create(t *testing.T, slug string) Application {
	t.Helper()
	app, exists, err := (postgresApplicationStore{db: fixture.state.DB}).create(fixture.ctx, testissuer.OwnerEmail, slug)
	if err != nil || exists {
		t.Fatalf("create retention fixture %s: existing=%v, %v", slug, exists, err)
	}
	return app
}

func (fixture retentionIntegration) seedPack(t *testing.T, app Application, label string, staged bool) (string, string) {
	t.Helper()
	data := stageArchive(t, app.Namespace, "loomspan: {}\n", stageEntry{"asset", label})
	digest := sha256.Sum256(data)
	if staged {
		store := postgresStagingStore{db: fixture.state.DB, packs: fixture.state.retention.packs, log: fixture.state.history}
		if _, _, err := store.accept(fixture.ctx, app, testissuer.OwnerEmail, digest, data); err != nil {
			t.Fatal(err)
		}
	} else if err := fixture.state.retention.packs.ensure(app.Namespace, digest, data); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(fixture.packRoot, app.Namespace, packFilename(digest)), string(data)
}

func (fixture retentionIntegration) run(t *testing.T, pass retentionPass) {
	t.Helper()
	if acquired, err := pass.run(fixture.ctx); !acquired || err != nil {
		t.Fatalf("retention pass acquired=%v error=%v", acquired, err)
	}
}

func selectionFor(app Application) retentionSelection {
	return retentionSelection{app.Namespace, app.historyID}
}

type retentionRecordingPeer struct {
	retentionPeer
	afterSnapshot func()
	reportError   bool
	loseAck       bool
	calls         map[string][]string
}

func (peer *retentionRecordingPeer) snapshot(ctx context.Context) (retentionSnapshot, error) {
	snapshot, err := peer.retentionPeer.snapshot(ctx)
	if err == nil && peer.afterSnapshot != nil {
		peer.afterSnapshot()
	}
	return snapshot, err
}

func (peer *retentionRecordingPeer) check(ctx context.Context, app retentionSelection) error {
	peer.calls[app.Namespace] = append(peer.calls[app.Namespace], "check")
	return peer.retentionPeer.check(ctx, app)
}

func (peer *retentionRecordingPeer) trimPacks(ctx context.Context, app retentionSelection, limit int64) (retentionObservation, error) {
	peer.calls[app.Namespace] = append(peer.calls[app.Namespace], "trim-packs")
	return peer.retentionPeer.trimPacks(ctx, app, limit)
}

func (peer *retentionRecordingPeer) expireHistory(ctx context.Context, app retentionSelection) error {
	peer.calls[app.Namespace] = append(peer.calls[app.Namespace], "expire-history")
	return peer.retentionPeer.expireHistory(ctx, app)
}

func (peer *retentionRecordingPeer) report(ctx context.Context, app retentionSelection, usage retentionUsage) error {
	peer.calls[app.Namespace] = append(peer.calls[app.Namespace], "report")
	if strings.HasSuffix(app.Namespace, "-alpha") && peer.reportError {
		return io.ErrUnexpectedEOF
	}
	err := peer.retentionPeer.report(ctx, app, usage)
	if err == nil && strings.HasSuffix(app.Namespace, "-alpha") && peer.loseAck {
		return io.ErrUnexpectedEOF
	}
	return err
}

func TestPostgresRetentionPass(t *testing.T) {
	fixture := newRetentionIntegration(t, "retention_pass", nil)
	active := fixture.create(t, "alpha")
	skipped := fixture.create(t, "beta")
	deleting := fixture.create(t, "deleting")
	zero := fixture.create(t, "zero")
	changing := fixture.create(t, "changing")
	sqlExec(t, fixture.state.DB, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", deleting.Namespace)
	pack := make(map[string]string)
	trace := make(map[string]string)
	contents := make(map[string]string)
	for _, app := range []Application{active, skipped, deleting, zero, changing} {
		var data string
		trace[app.Namespace], data = retentionTrace(t, fixture.engineRoot, app.Namespace, 1, 24, "ALWAYS", false, "durable")
		contents[trace[app.Namespace]] = data
		pack[app.Namespace], data = fixture.seedPack(t, app, "eligible pack", false)
		contents[pack[app.Namespace]] = data
		seedRetentionHistory(t, fixture.state.history, app.historyID, fixture.cutoff.Add(-time.Nanosecond), fixture.cutoff, fixture.recent)
	}
	protected, protectedBytes := fixture.seedPack(t, zero, "current staged", true)
	var stageTime int64
	if err := fixture.state.history.db.QueryRowContext(fixture.ctx,
		"SELECT event_time FROM operations WHERE application_id = ? AND event_time > ?", zero.historyID, fixture.recent.UnixNano(),
	).Scan(&stageTime); err != nil {
		t.Fatalf("missing history from staging the protected pack: %v", err)
	}
	upload := retainedTestWrite(t, fixture.uploadsRoot, zero.Namespace, "saved.trace", "saved upload")
	disposition := func(app Application, present bool) {
		t.Helper()
		for _, path := range []string{trace[app.Namespace], pack[app.Namespace]} {
			if present {
				requireRetentionContents(t, path, contents[path])
			} else {
				requireRetentionMissing(t, path)
			}
		}
	}
	fixture.reload(fmt.Sprintf(`  subscription-permission-check-interval: 11s
  quota-defaults: {engine-trace-bytes: 10000, pack-history-bytes: 10000}
  application-overrides:
    %s: {manual-upload-bytes: -1}
    %s: {engine-trace-bytes: 0, pack-history-bytes: 0}
`, skipped.Namespace, zero.Namespace))
	worker := &retentionRecordingPeer{retentionPeer: fixture.client, calls: make(map[string][]string)}
	worker.afterSnapshot = func() {
		fixture.reload(fmt.Sprintf(`  subscription-permission-check-interval: 12s
  quota-defaults: {engine-trace-bytes: 0, pack-history-bytes: 0}
  application-overrides:
    %s: {pack-history-bytes: -1}
`, active.Namespace))
		sqlExec(t, fixture.state.DB, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", changing.Namespace)
	}
	pass := newRetentionPass(fixture.engineRoot, worker, fixture.logger)
	engineTime := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	pass.now = func() time.Time { return engineTime }
	fixture.run(t, pass)
	if !slices.Equal(worker.calls[active.Namespace], []string{"check", "trim-packs", "expire-history", "report"}) ||
		!slices.Equal(worker.calls[zero.Namespace], []string{"check", "check", "trim-packs", "expire-history", "report"}) ||
		!slices.Equal(worker.calls[changing.Namespace], []string{"check"}) ||
		worker.calls[skipped.Namespace] != nil || worker.calls[deleting.Namespace] != nil {
		t.Fatalf("unexpected calls for captured snapshot: %+v", worker.calls)
	}
	disposition(active, true)
	disposition(zero, false)
	requireRetentionContents(t, protected, protectedBytes)
	requireRetentionContents(t, upload, "saved upload")
	assertRetentionHistory(t, fixture.state.history, active.historyID, fixture.recent)
	assertRetentionHistoryKind(t, fixture.state.history, invocationsHistory, zero.historyID, fixture.recent)
	assertRetentionHistoryKind(t, fixture.state.history, operationsHistory, zero.historyID, fixture.recent, time.Unix(0, stageTime))
	for _, app := range []Application{skipped, deleting, changing} {
		disposition(app, true)
		assertRetentionHistory(t, fixture.state.history, app.historyID, fixture.cutoff.Add(-time.Nanosecond), fixture.cutoff, fixture.recent)
		if _, ok := fixture.state.retentionUsage.get(selectionFor(app).creation()); ok {
			t.Fatal("ineligible application reported usage")
		}
	}
	last := func(app Application, engineBytes, packBytes int64) retentionUsage {
		t.Helper()
		pair, ok := fixture.state.retentionUsage.get(selectionFor(app).creation())
		if !ok || pair.Engine.Bytes != engineBytes || pair.Packs.Bytes != packBytes ||
			!pair.Engine.MeasuredAt.Equal(engineTime) || pair.Packs.MeasuredAt.IsZero() || pair.Packs.MeasuredAt.Equal(engineTime) {
			t.Fatalf("usage does not describe the two measured stores: %+v, present %v", pair, ok)
		}
		return pair
	}
	prior := last(active, int64(len(contents[trace[active.Namespace]])), int64(len(contents[pack[active.Namespace]])))
	last(zero, 0, 0)
	worker.afterSnapshot, worker.calls = nil, make(map[string][]string)
	fixture.run(t, pass)
	disposition(active, true)
	disposition(skipped, false)
	assertRetentionHistory(t, fixture.state.history, skipped.historyID, fixture.recent)
	last(skipped, 0, 0)
	if later, ok := fixture.state.retentionUsage.get(selectionFor(active).creation()); !ok || later != prior || worker.calls[active.Namespace] != nil {
		t.Fatal("newly invalid namespace did not preserve prior report and files")
	}
	for _, app := range []Application{deleting, changing} {
		disposition(app, true)
	}
}

func TestPostgresRetentionSnapshotFailure(t *testing.T) {
	ctx := t.Context()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "retention_snapshot")
	db := openFixture(t, ctx, settings)
	defer db.Close()
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	replaceConfig(t, path, "reloadable: {}\n")
	reloadable, err := cloudconfig.ReadReloadable(path)
	if err != nil {
		t.Fatal(err)
	}
	backend := New()
	backend.runtime.Store(&RuntimeState{DB: db, Reloadable: reloadable})
	var calls []string
	var callMu sync.Mutex
	handler := backend.retentionHandler(slog.New(slog.DiscardHandler))
	client, _, _, _ := serveRetentionTestPeer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callMu.Lock()
		calls = append(calls, r.URL.Path)
		callMu.Unlock()
		handler.ServeHTTP(w, r)
	}))
	root := t.TempDir()
	trace, raw := retentionTrace(t, root, retainedTestNamespace, 1, 25, "ALWAYS", false, "preserve")
	pass := newRetentionPass(root, client, slog.New(slog.DiscardHandler))
	assertSkip := func() {
		t.Helper()
		if _, err := client.snapshot(ctx); err == nil || !strings.Contains(err.Error(), "503") {
			t.Fatalf("failed backend snapshot: %v", err)
		}
		if _, err := pass.run(ctx); err != nil {
			t.Fatal(err)
		}
		requireRetentionContents(t, trace, raw)
	}
	assertSkip() // Missing application table.
	sqlExec(t, db, "CREATE TABLE cloud_applications (namespace TEXT, history_id UUID, lifecycle_state TEXT)")
	sqlExec(t, db, "INSERT INTO cloud_applications VALUES ($1,$2,'Active'),($3,$4,'Active')",
		retainedTestNamespace, retainedTestID(1), "broken", retainedTestID(2))
	assertSkip() // A valid first row cannot escape when the final projection is invalid.
	callMu.Lock()
	defer callMu.Unlock()
	if !slices.Equal(calls, []string{retentionPrefix + "/snapshot", retentionPrefix + "/snapshot", retentionPrefix + "/snapshot", retentionPrefix + "/snapshot"}) {
		t.Fatalf("unavailable snapshot led to application requests: %v", calls)
	}
}

func TestPostgresRetentionPassReuse(t *testing.T) {
	fixture := newRetentionIntegration(t, "retention_pass_reuse", nil)
	original := fixture.create(t, "alpha")
	oldSelection := selectionFor(original)
	owner := fixture.issuer.bearer(t, testissuer.OwnerEmail)
	oldPath, _ := retentionTrace(t, fixture.engineRoot, original.Namespace, 1, 25, "ALWAYS", false, "old")
	oldPack, _ := fixture.seedPack(t, original, "same pack path", false)
	seedRetentionHistory(t, fixture.state.history, original.historyID, fixture.cutoff, fixture.recent)
	fixture.reload(fmt.Sprintf(`  subscription-permission-check-interval: 21s
  quota-defaults: {engine-trace-bytes: 0, pack-history-bytes: 0}
  application-overrides:
    %s: {manual-upload-bytes: 13}
`, original.Namespace))
	pass := newRetentionPass(fixture.engineRoot, fixture.client, fixture.logger)
	var newSelection retentionSelection
	var replacementTrace string
	// The pack filename is content-derived, so reuse it with a different
	// synthetic body to detect an old cleanup touching either physical file.
	const replacementPack = "replacement bytes at the original ZIP filename"
	stamp := time.Now().Add(-time.Hour).UTC()
	accepted := retentionUsage{retentionObservation{19, stamp}, retentionObservation{27, stamp.Add(time.Minute)}}
	prior := retentionUsage{retentionObservation{7, stamp}, retentionObservation{11, stamp.Add(time.Second)}}
	if err := fixture.client.report(fixture.ctx, oldSelection, prior); err != nil {
		t.Fatal(err)
	}
	quotas := func(want *retentionUsage) {
		t.Helper()
		assertQuotaRows(t, readQuotaREST(t, fixture, original.Namespace, owner), expectedQuotaRows(0, "13", "0", "0", want))
	}
	quotas(&prior)
	pass.traces.afterSelection = func(_ context.Context, selection retentionSelection) error {
		if selection != oldSelection {
			t.Fatalf("paused on the wrong creation: %+v", selection)
		}
		sqlExec(t, fixture.state.DB, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", original.Namespace)
		// Mirrors the specified ordering of the downstream owner-deletion job.
		for _, parent := range []string{fixture.engineRoot, fixture.packRoot} {
			if err := os.RemoveAll(filepath.Join(parent, original.Namespace)); err != nil {
				t.Fatal(err)
			}
		}
		sqlExec(t, fixture.state.DB, "DELETE FROM cloud_applications WHERE namespace=$1", original.Namespace)
		replacement := fixture.create(t, "alpha")
		newSelection = selectionFor(replacement)
		if newSelection.Namespace != oldSelection.Namespace || newSelection.CreationID == oldSelection.CreationID {
			t.Fatal("slug was not recreated with a fresh application creation")
		}
		quotas(nil)
		_, replacementTrace = retentionTrace(t, fixture.engineRoot, replacement.Namespace, 1, 26, "ALWAYS", false, "replacement trace")
		retainedTestWrite(t, fixture.packRoot, replacement.Namespace, filepath.Base(oldPack), replacementPack)
		seedRetentionHistory(t, fixture.state.history, replacement.historyID, fixture.cutoff, fixture.recent)
		return fixture.client.report(fixture.ctx, newSelection, accepted)
	}
	fixture.run(t, pass)
	delayed := retentionUsage{retentionObservation{0, stamp.Add(time.Hour)}, retentionObservation{0, stamp.Add(time.Hour)}}
	for _, err := range []error{
		fixture.client.report(fixture.ctx, oldSelection, delayed),
		fixture.client.expireHistory(fixture.ctx, oldSelection),
	} {
		if err == nil || !strings.Contains(err.Error(), "409") {
			t.Fatalf("stale creation request was not rejected: %v", err)
		}
	}
	if _, err := fixture.client.trimPacks(fixture.ctx, oldSelection, 0); err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatalf("stale pack trim was not rejected: %v", err)
	}
	quotas(&accepted)
	requireRetentionContents(t, oldPath, replacementTrace)
	requireRetentionContents(t, oldPack, replacementPack)
	assertRetentionHistory(t, fixture.state.history, newSelection.CreationID, fixture.cutoff, fixture.recent)
	if got, ok := fixture.state.retentionUsage.get(newSelection.creation()); !ok || got != accepted {
		t.Fatalf("old pass moved the replacement's measurements: %+v, present=%v", got, ok)
	}
	if _, ok := fixture.state.retentionUsage.get(oldSelection.creation()); ok {
		t.Fatal("old creation can see the replacement's measurements")
	}
	pass.traces.afterSelection = nil
	fixture.run(t, pass)
	requireRetentionMissing(t, oldPath)
	requireRetentionMissing(t, oldPack)
	assertRetentionHistory(t, fixture.state.history, newSelection.CreationID, fixture.recent)
	if got, ok := fixture.state.retentionUsage.get(newSelection.creation()); !ok || got.Engine.Bytes != 0 || got.Packs.Bytes != 0 ||
		!got.Engine.MeasuredAt.After(stamp) || !got.Packs.MeasuredAt.After(stamp) {
		t.Fatalf("current pass failed to operate against the new creation: %+v, present=%v", got, ok)
	}
}

func TestPostgresRetentionUsage(t *testing.T) {
	fixture := newRetentionIntegration(t, "retention_usage", nil)
	app := fixture.create(t, "alpha")
	selection := selectionFor(app)
	at := time.Date(2026, 11, 3, 4, 0, 0, 0, time.UTC)
	first := retentionUsage{retentionObservation{0, at}, retentionObservation{77, at.Add(time.Minute)}}
	if err := fixture.client.report(fixture.ctx, selection, first); err != nil {
		t.Fatal(err)
	}
	assertFirst := func() {
		t.Helper()
		if got, ok := fixture.state.retentionUsage.get(selection.creation()); !ok || got != first {
			t.Fatalf("expected original pair, got %+v present=%v", got, ok)
		}
	}
	assertFirst()
	earlier := at.Add(-time.Minute)
	for _, pair := range []retentionUsage{
		{retentionObservation{1, earlier}, retentionObservation{0, at.Add(time.Hour)}},
		{retentionObservation{1, at.Add(time.Hour)}, retentionObservation{0, earlier}},
	} {
		if err := fixture.client.report(fixture.ctx, selection, pair); err == nil || !strings.Contains(err.Error(), "409") {
			t.Fatalf("older report updated a measurement: %v", err)
		}
		assertFirst()
	}
	for _, report := range []any{
		retentionReportRequest{selection, retentionUsage{retentionObservation{-1, at}, first.Packs}},
		retentionReportRequest{selection, retentionUsage{retentionObservation{1, time.Time{}}, first.Packs}},
		retentionReportInput{retentionSelection: selection, Engine: retentionObservationInput{MeasuredAt: at}},
	} {
		if err := fixture.client.call(fixture.ctx, http.MethodPost, "report", report, nil, 0); err == nil || !strings.Contains(err.Error(), "400") {
			t.Fatalf("invalid report was accepted: %v", err)
		}
		assertFirst()
	}
	fixture.reload("  subscription-permission-check-interval: 31s\n")
	if fixture.backend.runtime.Load().retentionUsage != fixture.state.retentionUsage {
		t.Fatal("config reload replaced the measurement store")
	}
	assertFirst()
	sqlExec(t, fixture.state.DB, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", app.Namespace)
	if err := fixture.client.report(fixture.ctx, selection, first); err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatalf("Deleting creation accepted a report: %v", err)
	}
	assertFirst()
	restarted, _ := fixture.restart()
	if _, ok := restarted.runtime.Load().retentionUsage.get(selection.creation()); ok {
		t.Fatal("restarted backend carried over a pre-start observation")
	}
}

func TestPostgresRetentionPassPartialFailure(t *testing.T) {
	for _, scenario := range []struct {
		name, step                  string
		calls                       []string
		removedTraces, removedPacks int
	}{
		{"second engine unlink", "engine-traces", []string{"check", "check", "check"}, 1, 0},
		{"final engine scan", "engine-traces", []string{"check", "check", "check"}, 2, 0},
		{"second pack unlink", "trim-packs", []string{"check", "check", "check", "trim-packs"}, 2, 1},
		{"history transaction", "expire-history", []string{"check", "check", "check", "trim-packs", "expire-history"}, 2, 2},
		{"report request lost", "report", []string{"check", "check", "check", "trim-packs", "expire-history", "report"}, 2, 2},
		{"report response lost", "report", []string{"check", "check", "check", "trim-packs", "expire-history", "report"}, 2, 2},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			injected := errors.New("synthetic retention step failure")
			var failPack atomic.Bool
			var packUnlinks atomic.Int32
			failPack.Store(scenario.name == "second pack unlink")
			fixture := newRetentionIntegration(t, "retention_partial", func(namespace string, _ packCandidate) error {
				if failPack.Load() && strings.HasSuffix(namespace, "-alpha") && packUnlinks.Add(1) == 2 {
					return injected
				}
				return nil
			})
			alpha, beta := fixture.create(t, "alpha"), fixture.create(t, "beta")
			owner := fixture.issuer.bearer(t, testissuer.OwnerEmail)
			previousTime := time.Now().Add(-time.Minute).UTC()
			prior := retentionUsage{retentionObservation{91, previousTime}, retentionObservation{92, previousTime.Add(time.Second)}}
			if err := fixture.client.report(fixture.ctx, selectionFor(alpha), prior); err != nil {
				t.Fatal(err)
			}
			seedRetentionHistory(t, fixture.state.history, alpha.historyID, fixture.cutoff, fixture.recent)
			seedRetentionHistory(t, fixture.state.history, beta.historyID, fixture.cutoff, fixture.recent)
			if scenario.name == "history transaction" {
				sqlExec(t, fixture.state.history.db, fmt.Sprintf(`CREATE TRIGGER fail_expiry BEFORE DELETE ON operations
					WHEN OLD.application_id = '%s' BEGIN SELECT RAISE(ABORT, 'synthetic history failure'); END`, alpha.historyID))
			}
			alphaPacks, alphaTraces := make([]string, 2), make([]string, 2)
			packBytes, traceBytes := make([]string, 2), make([]string, 2)
			for i := range alphaPacks {
				alphaTraces[i], traceBytes[i] = retentionTrace(t, fixture.engineRoot, alpha.Namespace, i+1, 24+i, "ALWAYS", false, "trace")
				alphaPacks[i], packBytes[i] = fixture.seedPack(t, alpha, fmt.Sprintf("pack-%d", i), false)
				at := time.Unix(120+int64(i), 0)
				if err := os.Chtimes(alphaPacks[i], at, at); err != nil {
					t.Fatal(err)
				}
			}
			betaPath, _ := retentionTrace(t, fixture.engineRoot, beta.Namespace, 4, 24, "ALWAYS", false, "control")
			fixture.reload(`  subscription-permission-check-interval: 41s
  quota-defaults: {engine-trace-bytes: 0, pack-history-bytes: 0}
`)
			quotas := func(report *retentionUsage) {
				t.Helper()
				assertQuotaRows(t, readQuotaREST(t, fixture, alpha.Namespace, owner), expectedQuotaRows(0, quotaDefault, "0", "0", report))
			}
			quotas(&prior)
			peer := &retentionRecordingPeer{
				retentionPeer: fixture.client, calls: make(map[string][]string),
				reportError: scenario.name == "report request lost", loseAck: scenario.name == "report response lost",
			}
			pass := newRetentionPass(fixture.engineRoot, peer, fixture.logger)
			var unlinks int
			var failScan bool
			pass.traces.beforeRemove = func(_ context.Context, _ *os.Root, name string) error {
				if name != filepath.Base(alphaTraces[0]) && name != filepath.Base(alphaTraces[1]) {
					return nil
				}
				unlinks++
				if unlinks == 2 && scenario.name == "second engine unlink" {
					return injected
				}
				failScan = unlinks == 2 && scenario.name == "final engine scan"
				return nil
			}
			readDir := pass.traces.reader.readDir
			pass.traces.reader.readDir = func(dir *os.File, n int) ([]os.DirEntry, error) {
				if failScan {
					failScan = false
					return nil, injected
				}
				return readDir(dir, n)
			}
			fixture.run(t, pass)
			if !slices.Equal(peer.calls[alpha.Namespace], scenario.calls) ||
				!slices.Equal(peer.calls[beta.Namespace], []string{"check", "check", "trim-packs", "expire-history", "report"}) {
				t.Fatalf("partial pass called: %v", peer.calls)
			}
			if scenario.step == "report" {
				assertRetentionHistory(t, fixture.state.history, alpha.historyID, fixture.recent)
			} else {
				assertRetentionHistory(t, fixture.state.history, alpha.historyID, fixture.cutoff, fixture.recent)
			}
			assertRetentionHistory(t, fixture.state.history, beta.historyID, fixture.recent)
			for i := range alphaTraces {
				if i < scenario.removedTraces {
					requireRetentionMissing(t, alphaTraces[i])
				} else {
					requireRetentionContents(t, alphaTraces[i], traceBytes[i])
				}
				if i < scenario.removedPacks {
					requireRetentionMissing(t, alphaPacks[i])
				} else {
					requireRetentionContents(t, alphaPacks[i], packBytes[i])
				}
			}
			requireRetentionMissing(t, betaPath)
			if measured, ok := fixture.state.retentionUsage.get(selectionFor(beta).creation()); !ok || measured.Engine.Bytes != 0 || measured.Packs.Bytes != 0 {
				t.Fatalf("peer application did not finish: %+v present=%v", measured, ok)
			}
			last, ok := fixture.state.retentionUsage.get(selectionFor(alpha).creation())
			if !ok || (!peer.loseAck && last != prior) ||
				(peer.loseAck && (last.Engine.Bytes != 0 || last.Packs.Bytes != 0 || !last.Engine.MeasuredAt.After(previousTime))) {
				t.Fatalf("failed pass or lost acknowledgment produced wrong report: %+v, before %+v, present=%v", last, prior, ok)
			}
			quotas(&last)
			logs := fixture.logs.String()
			assertRetentionLog(t, logs, "Application retention failed", alpha.Namespace, fmt.Sprintf(`"step":%q`, scenario.step))
			freed := func(values []string) int {
				bytes := 0
				for _, value := range values {
					bytes += len(value)
				}
				return bytes
			}
			assertRetentionLog(t, logs, "Trimmed retained engine traces", alpha.Namespace,
				fmt.Sprintf(`"removedCount":%d,"removedBytes":%d`, scenario.removedTraces, freed(traceBytes[:scenario.removedTraces])))
			if scenario.removedPacks > 0 {
				assertRetentionLog(t, logs, "Trimmed retained packs", alpha.Namespace,
					fmt.Sprintf(`"removedCount":%d,"removedBytes":%d`, scenario.removedPacks, freed(packBytes[:scenario.removedPacks])))
			}
			if scenario.name == "history transaction" {
				sqlExec(t, fixture.state.history.db, "DROP TRIGGER fail_expiry")
			}
			failPack.Store(false)
			pass.traces.beforeRemove = nil
			pass.traces.reader.readDir = readDir
			peer.calls = make(map[string][]string)
			peer.reportError, peer.loseAck = false, false
			fixture.run(t, pass)
			for _, path := range append(alphaTraces, alphaPacks...) {
				requireRetentionMissing(t, path)
			}
			checks := 0
			for _, call := range peer.calls[alpha.Namespace] {
				if call == "check" {
					checks++
				}
			}
			if checks != 3-scenario.removedTraces {
				t.Fatalf("retry did not use fresh inventory: %v", peer.calls)
			}
			assertRetentionHistory(t, fixture.state.history, alpha.historyID, fixture.recent)
			got, ok := fixture.state.retentionUsage.get(selectionFor(alpha).creation())
			if !ok || got.Engine.Bytes != 0 || got.Packs.Bytes != 0 ||
				!got.Engine.MeasuredAt.After(last.Engine.MeasuredAt) || !got.Packs.MeasuredAt.After(last.Packs.MeasuredAt) {
				t.Fatalf("fresh retry failed to measure empty stores: %+v present=%v", got, ok)
			}
			quotas(&got)
		})
	}
}

func assertRetentionLog(t *testing.T, logs, message, namespace, details string) {
	t.Helper()
	count := 0
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, fmt.Sprintf(`"msg":%q`, message)) && strings.Contains(line, fmt.Sprintf(`"namespace":%q`, namespace)) {
			count++
			if !strings.Contains(line, details) {
				t.Fatalf("log %q missing %q: %s", message, details, line)
			}
		}
	}
	if count != 1 {
		t.Fatalf("log %q for %q has %d entries", message, namespace, count)
	}
}
