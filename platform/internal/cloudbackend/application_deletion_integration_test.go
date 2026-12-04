package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationDeletionCleanupRequiresWriterProof(t *testing.T) {
	exerciseApplicationDeletionWithStub(t, "drain")
}

func TestApplicationDeletionWriterAttribution(t *testing.T) {
	exerciseApplicationDeletionWithStub(t, "predecessor")
}

func TestApplicationDeletionWriterExitAfterUnavailablePublish(t *testing.T) {
	for _, scenario := range []string{"listener_closed", "engine_stopping"} {
		t.Run(scenario, func(t *testing.T) { exerciseApplicationDeletionWithStub(t, scenario) })
	}
}

func TestApplicationDeletionConfinesDirectoryRemoval(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	const app, sibling = "u1-app", "u1-sibling"
	for _, directory := range []string{filepath.Join(root, app), filepath.Join(root, sibling), outside} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "trace"), []byte(directory), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, app, "outside")); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, sibling), filepath.Join(root, app, "sibling")); err != nil {
		t.Fatal(err)
	}
	const unsafe = "u1-unsafe"
	if err := os.Symlink(outside, filepath.Join(root, unsafe)); err != nil {
		t.Fatal(err)
	}
	if err := removeDeletionDirectory(root, unsafe); err == nil {
		t.Fatal("unsafe namespace leaf was accepted")
	}
	if err := removeDeletionDirectory(root, app); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, app)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("original subtree still present: %v", err)
	}
	for _, directory := range []string{filepath.Join(root, sibling), outside} {
		if got, err := os.ReadFile(filepath.Join(directory, "trace")); err != nil || string(got) != directory {
			t.Fatalf("removal followed an application subtree symlink: %v", err)
		}
	}
}

func exerciseApplicationDeletionWithStub(t *testing.T, scenario string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_proof")
	issuer, backend := newRESTIssuer(t), New()
	const instance = "781d96ac-f876-4982-bf84-a073b10886fb"
	const generation = "aa3cb1ac-425a-417b-ac78-c206e0a3a9d6"
	const uid, container = "stage-fixture", "containerd://writer"
	var log retentionLogBuffer
	var peerState struct {
		sync.Mutex
		version, namespace           string
		proof, activeReadUnavailable bool
	}
	publication := make(chan struct{}, 1)
	peerTLS := makeStageTLS(t)
	peer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(applicationclient.InstanceIDHeader, instance)
		switch r.URL.Path {
		case drainConsoleRoot + "/instance":
			peerState.Lock()
			rows := "[]"
			if peerState.version != "" {
				rows = drainRow(peerState.namespace, peerState.version, generation, peerState.proof)
			}
			if probe := r.Header.Get(applicationclient.DeletionProbeHeader); peerState.proof && probe != "" {
				w.Header().Set(applicationclient.DeletionReadyHeader, probe)
				w.Header().Set(applicationclient.DeletionActivityTailHeader, "0")
			}
			peerState.Unlock()
			writeInstance(w, backend.proxy.expectedVersion, instance, rows)
		case drainConsoleRoot + "/active-executions":
			peerState.Lock()
			blocked := peerState.activeReadUnavailable
			peerState.Unlock()
			if blocked {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprint(w, `{"items":[],"resumeCursor":"0"}`)
		case drainConsoleRoot + "/activity":
			writeHandshake(w, instance, "0")
			<-r.Context().Done()
		case "/internal/v1/publish":
			if scenario == "engine_stopping" {
				w.Header().Set("Content-Type", "text/plain;charset=UTF-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			var request applicationclient.PublicationRequest
			if err := json.Unmarshal([]byte(r.FormValue("metadata")), &request); err != nil || !request.Deletion ||
				request.CreationID == "" || request.VariableValues == nil || len(request.VariableValues) != 0 ||
				r.Header.Get(applicationclient.ExpectedInstanceIDHeader) != instance {
				t.Errorf("invalid empty publication: %+v, %v", request, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			file, _, err := r.FormFile("pack")
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			data, err := io.ReadAll(file)
			file.Close()
			if _, inspectErr := publicationpack.Inspect(request.Namespace, data); err != nil || inspectErr != nil {
				t.Errorf("read empty publication archive: %v / %v", err, inspectErr)
			}
			peerState.Lock()
			if peerState.version != "" {
				t.Error("empty publication was dispatched more than once")
			}
			peerState.namespace, peerState.version = request.Namespace, request.PublicationVersion
			peerState.Unlock()
			select {
			case publication <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected deletion fixture request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	peer.TLS = &tls.Config{Certificates: []tls.Certificate{peerTLS.server}, ClientCAs: peerTLS.roots, ClientAuth: tls.RequireAndVerifyClientCert}
	peer.StartTLS()
	t.Cleanup(peer.Close)
	source := controlledStagePodSource()
	setStageObserver(backend, peerTLS.client(t, peer.URL, backend.proxy.expectedVersion), source.run)
	packRoot, uploadRoot, traceRoot := t.TempDir(), t.TempDir(), t.TempDir()
	ready, stop, configPath := serveFixtureWithConfigPath(t, ctx, backend, fixture, StartupDependencies{
		IssuerTransport: issuer.server.Client().Transport, PackRoot: packRoot, ManualUploadsRoot: uploadRoot, EngineTraceRoot: traceRoot,
	}, slog.New(slog.NewTextHandler(&log, nil)), issuer.url)
	defer stop()
	waitForStatus(t, ctx, ready, http.StatusOK)
	base := strings.TrimSuffix(ready, ReadinessPath)
	state := stateOf(t, backend)
	source.update(t, true)
	waitStagePlacement(t, backend)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, bearer)
	namespace := createStageApplication(t, ctx, base, bearer, "proof")
	sibling := createStageApplication(t, ctx, base, bearer, "sibling")
	write := func(root, leaf string) string {
		t.Helper()
		dir := filepath.Join(root, leaf)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "data"), []byte(leaf), 0600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	uploadLeaf, _ := savedupload.NamespaceDirectory(namespace)
	siblingLeaf, _ := savedupload.NamespaceDirectory(sibling)
	// The original never created a trace directory. The sibling's trace data
	// makes it possible to distinguish a missing leaf from a shared-root deletion.
	removed := []string{write(packRoot, namespace), write(uploadRoot, uploadLeaf)}
	kept := []string{write(packRoot, sibling), write(uploadRoot, siblingLeaf), write(traceRoot, sibling)}
	app, err := findApplication(ctx, state.DB, namespace)
	if err != nil {
		t.Fatal(err)
	}
	var predecessor EngineIdentity
	if scenario == "predecessor" {
		predecessor = EngineIdentity{PodUID: "disconnected-predecessor", InstanceID: jvmOne}
		tx, err := state.DB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		for _, writer := range []EngineIdentity{predecessor, {PodUID: uid, InstanceID: instance}} {
			if err := recordApplicationWriter(ctx, tx, app.historyID, writer); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	replaceConfig(t, configPath, string(config)+fmt.Sprintf("reloadable:\n  application-overrides:\n    %s: {pack-history-bytes: -1}\n", namespace))
	eventually(t, "invalid per-application quota excluded from retention", func() bool {
		current := stateOf(t, backend)
		_, ok := current.Reloadable.QuotasFor(namespace)
		return !ok
	})
	releaseHistory := sync.OnceFunc(state.Applications.admissions.holdHistory(app.historyID))
	defer releaseHistory()
	if scenario == "listener_closed" {
		// Keep the established Console activity stream alive but refuse the new
		// mTLS connection used by Publish, before the watch learns of the exit.
		if err := peer.Listener.Close(); err != nil {
			t.Fatal(err)
		}
	}
	ownerContext, cancelOwner := context.WithCancel(ctx)
	accepted, err := state.DeleteApplication(ownerContext, owner, namespace)
	cancelOwner()
	if err != nil {
		t.Fatal(err)
	}
	unavailable := scenario == "listener_closed" || scenario == "engine_stopping"
	if unavailable {
		eventually(t, "deletion worker processed its unavailable exchange", func() bool {
			logged := log.String()
			return strings.Contains(logged, "Application deletion failed") || strings.Contains(logged, "awaiting a reconnect or engine exit") ||
				strings.Contains(logged, "awaiting engine exit")
		})
	} else {
		select {
		case <-publication:
		case <-time.After(3 * time.Second):
			t.Fatal("admitted deletion never dispatched an empty publication")
		}
	}
	assertDeletionRow(t, ctx, state.DB, accepted)
	for _, path := range removed {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("204 cleared %s without proof: %v", path, err)
		}
	}
	peerState.Lock()
	peerState.proof = true
	// An already established observer can still fetch the exact instance proof
	// when the independent active-executions endpoint becomes unavailable.
	peerState.activeReadUnavailable = scenario == "drain"
	peerState.Unlock()
	time.Sleep(350 * time.Millisecond)
	assertDeletionRow(t, ctx, state.DB, accepted)
	releaseHistory()
	if scenario == "predecessor" || unavailable {
		assertDeletionRow(t, ctx, state.DB, accepted)
		writer, stoppedContainer := predecessor, "containerd://predecessor"
		if unavailable {
			writer, stoppedContainer = EngineIdentity{PodUID: uid, InstanceID: instance}, container
		}
		terminal := drainTerminated(stoppedContainer, "\n"+instanceMarker+writer.InstanceID+"\n", wireStamp)
		var document podDocument
		if err := json.Unmarshal([]byte(drainPodDocument(writer.PodUID, stoppedContainer, true, terminal, "{}")), &document); err != nil {
			t.Fatal(err)
		}
		observer := &backend.proxy.observer
		observer.mu.Lock()
		pods := map[string]EnginePod{uid: observer.pods[uid]}
		observer.mu.Unlock()
		if unavailable {
			delete(pods, uid)
		}
		observer.updatePods(ctx, state.logger, pods, true, document.engineExits()...)
	}
	eventually(t, "application deletion after proof and final history ref", func() bool {
		_, err := findApplication(ctx, state.DB, namespace)
		return errors.Is(err, sql.ErrNoRows)
	})
	if unavailable && (!strings.Contains(log.String(), "in-flight work may have been interrupted") ||
		strings.Contains(log.String(), "Application deletion failed")) {
		t.Fatal("late engine-exit proof did not complete without a cleanup failure")
	}
	for _, path := range removed {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("application directory remains: %s: %v", path, err)
		}
	}
	for _, path := range kept {
		if data, err := os.ReadFile(filepath.Join(path, "data")); err != nil || string(data) != filepath.Base(path) {
			t.Fatalf("sibling data changed: %s: %v", path, err)
		}
	}
}

func TestApplicationDeletionHistoryAndFailure(t *testing.T) {
	for _, scenario := range []string{"producers", "packs", "history", "history_unavailable", "release"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "del_"+scenario)
			issuer, backend := newRESTIssuer(t), New()
			packs, uploads, traces := t.TempDir(), t.TempDir(), t.TempDir()
			var log retentionLogBuffer
			deps := StartupDependencies{
				IssuerTransport: issuer.server.Client().Transport, PackRoot: packs, ManualUploadsRoot: uploads, EngineTraceRoot: traces,
			}
			if scenario == "history_unavailable" {
				deps.ApplicationHistoryPath = filepath.Join(t.TempDir(), "absent.sqlite")
			}
			ready, stop := serveFixture(t, ctx, backend, fixture, deps, slog.New(slog.NewTextHandler(&log, nil)), issuer.url)
			defer stop()
			waitForStatus(t, ctx, ready, http.StatusOK)
			state := stateOf(t, backend)
			base := strings.TrimSuffix(ready, ReadinessPath)
			bearer := issuer.bearer(t, testissuer.OwnerEmail)
			owner := verifiedDeletionCaller(t, ctx, state, bearer)
			namespace := createStageApplication(t, ctx, base, bearer, "failure-"+strings.ReplaceAll(scenario, "_", "-"))
			app, err := findApplication(ctx, state.DB, namespace)
			if err != nil {
				t.Fatal(err)
			}
			sibling := createStageApplication(t, ctx, base, bearer, "sibling")
			other, err := findApplication(ctx, state.DB, sibling)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			if scenario == "history_unavailable" {
				if state.history.db != nil {
					t.Fatal("fixture unexpectedly initialized history storage")
				}
			} else {
				seedRetentionHistory(t, state.history, app.historyID, now)
				seedRetentionHistory(t, state.history, other.historyID, now)
			}
			siblingLeaf := filepath.Join(traces, sibling)
			if err := os.Mkdir(siblingLeaf, 0700); err != nil {
				t.Fatal(err)
			}
			data := filepath.Join(siblingLeaf, "trace")
			if err := os.WriteFile(data, []byte("untouched"), 0600); err != nil {
				t.Fatal(err)
			}
			writer := EngineIdentity{PodUID: "retired-writer", InstanceID: jvmOne}
			tx, err := state.DB.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if err := recordApplicationWriter(ctx, tx, app.historyID, writer); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			terminal := drainTerminated("containerd://retired", "\n"+instanceMarker+jvmOne+"\n", wireStamp)
			var document podDocument
			if err := json.Unmarshal([]byte(drainPodDocument(writer.PodUID, "containerd://retired", true, terminal, "{}")), &document); err != nil {
				t.Fatal(err)
			}
			backend.proxy.observer.updatePods(ctx, state.logger, nil, true, document.engineExits()...)
			eventually(t, "pre-admission writer exit persisted", func() bool {
				exited, err := writerExited(ctx, state.DB, writer)
				return exited && err == nil
			})
			if scenario == "producers" {
				assertDeletionWaitsForHistoryProducers(t, ctx, backend, &state, base, bearer, owner, app, &log)
				assertRetentionHistory(t, state.history, other.historyID, now)
				return
			}
			stage := scenario
			switch scenario {
			case "packs":
				if err := os.WriteFile(filepath.Join(packs, namespace), []byte("unexpected file"), 0600); err != nil {
					t.Fatal(err)
				}
			case "history":
				if _, err := state.history.db.ExecContext(ctx, `CREATE TRIGGER block_operations_purge BEFORE DELETE ON operations
					BEGIN SELECT RAISE(ABORT, 'disposable test operations purge failure'); END`); err != nil {
					t.Fatal(err)
				}
			case "release":
				sqlExec(t, state.DB, `CREATE FUNCTION reject_application_release() RETURNS trigger LANGUAGE plpgsql AS $$
					BEGIN RAISE EXCEPTION 'disposable test application release failure'; END $$`)
				sqlExec(t, state.DB, `CREATE TRIGGER reject_application_release BEFORE DELETE ON cloud_applications
					FOR EACH ROW EXECUTE FUNCTION reject_application_release()`)
			case "history_unavailable":
				stage = "history"
			}
			accepted, err := state.DeleteApplication(ctx, owner, namespace)
			if err != nil {
				t.Fatal(err)
			}
			eventually(t, "classified application cleanup failure", func() bool {
				return strings.Contains(log.String(), "Application deletion failed") && strings.Contains(log.String(), "stage="+stage)
			})
			assertDeletionRow(t, ctx, state.DB, accepted)
			if scenario == "release" {
				assertRetentionHistory(t, state.history, app.historyID)
			} else if scenario != "history_unavailable" {
				assertRetentionHistory(t, state.history, app.historyID, now)
			}
			if scenario != "history_unavailable" {
				assertRetentionHistory(t, state.history, other.historyID, now)
			}
			if content, err := os.ReadFile(data); err != nil || string(content) != "untouched" {
				t.Fatalf("sibling content changed: %q, %v", content, err)
			}
			if strings.Contains(log.String(), "Application deletion completed") ||
				!strings.Contains(log.String(), "in-flight work may have been interrupted") {
				t.Fatal("failure log lacks writer exit or incorrectly indicates completion")
			}
		})
	}
}

func assertDeletionWaitsForHistoryProducers(t *testing.T, ctx context.Context, backend *Backend, state *RuntimeState,
	base, bearer string, owner cloudauth.Caller, app Application, log *retentionLogBuffer,
) {
	t.Helper()
	pack := stageArchive(t, app.Namespace, "loomspan: {}\n", stageEntry{"asset", "history barrier"})
	staged := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, app.Namespace), bearer, bytes.NewReader(pack))).revision(t, "unavailable")
	seedConfirmedPublication(t, state.DB, app.Namespace, staged.RevisionID, "producer-base")
	exchange, finish := make(chan publicationIntent, 1), make(chan struct{})
	resumeExchange := sync.OnceFunc(func() { close(finish) })
	defer resumeExchange()
	state.publications.exchange = func(intent publicationIntent) publicationOutcome {
		exchange <- intent
		waitSignal(ctx, finish)
		return publicationOutcome{status: publicationFailed, failureCode: http.StatusServiceUnavailable, message: "fixture outcome"}
	}
	terminal := make(chan error, 1)
	go func() {
		_, err := state.Restart(ctx, owner, app.Namespace, inputValue(struct{}{}))
		terminal <- err
	}()
	var intent publicationIntent
	select {
	case intent = <-exchange:
	case err := <-terminal:
		t.Fatalf("Restart returned before its fixture exchange: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	state.history.writer <- struct{}{}
	releaseWriter := sync.OnceFunc(func() { <-state.history.writer })
	defer releaseWriter()
	invoked := make(chan error, 1)
	go func() {
		arrival := state.history.arrival(ctx, invocationREST)
		_, _, err := backend.Invoke(ctx, state, owner, app.Namespace, arrival,
			inputValue(invocationBody{"application/json", strings.NewReader(`{"skill":"example","input":{}}`)}))
		invoked <- err
	}()
	eventually(t, "separate routing and terminal history producers", func() bool {
		registry := &state.Applications.admissions
		registry.mu.Lock()
		defer registry.mu.Unlock()
		group := registry.producers[app.historyID]
		return group != nil && group.count == 2
	})
	resumeExchange()
	eventually(t, "terminal PostgreSQL outcome while SQLite writer held", func() bool {
		row, err := readPublicationReceipt(ctx, state.DB, app.Namespace, intent.receipt.RequestID)
		return err == nil && row.Status == publicationFailed
	})
	accepted, err := state.DeleteApplication(ctx, owner, app.Namespace)
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "writer proof before history producer release", func() bool {
		return strings.Contains(log.String(), "in-flight work may have been interrupted")
	})
	assertDeletionRow(t, ctx, state.DB, accepted)
	for _, pending := range []<-chan error{invoked, terminal} {
		select {
		case err := <-pending:
			t.Fatalf("producer released while SQLite writer held: %v", err)
		default:
		}
	}
	releaseWriter()
	for _, pending := range []<-chan error{invoked, terminal} {
		select {
		case err := <-pending:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	eventually(t, "cleanup after both admitted producers finished", func() bool {
		_, err := findApplication(ctx, state.DB, app.Namespace)
		return errors.Is(err, sql.ErrNoRows)
	})
	assertRetentionHistory(t, state.history, app.historyID)
}

type deletionGatedReader struct {
	ctx     context.Context
	reader  io.Reader
	entered chan struct{}
	release chan struct{}
}

func (reader *deletionGatedReader) Read(data []byte) (int, error) {
	select {
	case <-reader.entered:
	default:
		close(reader.entered)
	}
	select {
	case <-reader.release:
		return reader.reader.Read(data)
	case <-reader.ctx.Done():
		return 0, reader.ctx.Err()
	}
}

func TestApplicationDeletionAdmissionUploadOrdering(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_upload")
	issuer := newRESTIssuer(t)
	backend := New()
	root := t.TempDir()
	base, stop := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	defer stop()
	state := stateOf(t, backend)
	ownerBearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, ownerBearer)
	first := createStageApplication(t, ctx, base, ownerBearer, "upload-first")
	second := createStageApplication(t, ctx, base, ownerBearer, "delete-first")
	const managerEmail = "deletion-manager@example.test"
	sqlExec(t, state.DB, "INSERT INTO cloud_application_memberships (namespace,email,role) VALUES ($1,$2,'Manager'), ($3,$2,'Manager')", first, managerEmail, second)
	bearer := issuer.bearer(t, managerEmail)
	pack := stageArchive(t, first, "loomspan: {}\n", stageEntry{"asset", "upload-first"})
	reader := &deletionGatedReader{ctx: ctx, reader: bytes.NewReader(pack), entered: make(chan struct{}), release: make(chan struct{})}
	serveStage := func(namespace string, reader io.Reader) *httptest.ResponseRecorder {
		req := stageRequest(ctx, stageURL(base, namespace), bearer, reader)
		req.SetPathValue("applicationId", namespace)
		response := httptest.NewRecorder()
		backend.stageApplication(response, req)
		return response
	}
	staged := make(chan *httptest.ResponseRecorder, 1)
	go func() { staged <- serveStage(first, reader) }()
	select {
	case <-reader.entered:
	case <-ctx.Done():
		t.Fatal("Stage did not reach the ZIP reader")
	}
	if _, err := state.DeleteApplication(ctx, owner, first); !errors.Is(err, errApplicationDeletionBusy) {
		t.Fatalf("Delete while reading ZIP = %v", err)
	}
	observed := openFixture(t, ctx, fixture)
	defer observed.Close()
	if app, err := findApplication(ctx, observed, first); err != nil || app.State != ApplicationActive {
		t.Fatalf("upload-first row = %+v, %v", app, err)
	}
	accepted, err := state.DeleteApplication(ctx, owner, second)
	if err != nil || accepted.State != ApplicationDeleting {
		t.Fatalf("independent Delete = %+v, %v", accepted, err)
	}
	assertDeletionRow(t, ctx, observed, accepted)
	close(reader.release)
	select {
	case result := <-staged:
		if result.Code != http.StatusOK || currentStage(t, observed, first) == "" {
			t.Fatalf("Stage = %d %s", result.Code, result.Body)
		}
	case <-ctx.Done():
		t.Fatal("admitted Stage did not finish")
	}
	stored, err := (packStore{root}).read(first, sha256.Sum256(pack))
	if err != nil || !bytes.Equal(stored, pack) {
		t.Fatalf("admitted Stage did not persist its ZIP: %v", err)
	}
	blocked := &deletionGatedReader{ctx: ctx, entered: make(chan struct{}), release: make(chan struct{})}
	if result := serveStage(second, blocked); result.Code != http.StatusConflict || !strings.Contains(result.Body.String(), `"reason":"Deleting"`) {
		t.Fatalf("later Stage = %d %s", result.Code, result.Body)
	}
	select {
	case <-blocked.entered:
		t.Fatal("later Stage read the ZIP")
	default:
	}
	if _, err := state.Publish(ctx, owner, second, func() (publishSelection, error) {
		t.Error("later Publish read the selection")
		return publishSelection{}, nil
	}); !errors.Is(err, errApplicationDeleting) {
		t.Fatalf("later Publish = %v", err)
	}
	assertCount(t, observed, "SELECT count(*) FROM cloud_staged_revisions WHERE namespace = '"+second+"'", 0)
	assertCount(t, observed, "SELECT count(*) FROM cloud_publication_requests WHERE namespace = '"+second+"'", 0)
	if _, err := os.Stat(filepath.Join(root, second)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("later Stage touched the pack directory: %v", err)
	}
}

func verifiedDeletionCaller(t *testing.T, ctx context.Context, state RuntimeState, bearer string) cloudauth.Caller {
	t.Helper()
	caller, err := state.Verifier.VerifyBearer(ctx, bearer, cloudauth.RESTAudience)
	if err != nil {
		t.Fatal(err)
	}
	return caller
}

func assertDeletionRow(t *testing.T, ctx context.Context, db *sql.DB, accepted Application) {
	t.Helper()
	current, err := findApplication(ctx, db, accepted.Namespace)
	if err != nil || current.State != ApplicationDeleting || current.historyID == "" || current.historyID != accepted.historyID || current.OwnerID != accepted.OwnerID {
		t.Fatalf("durable Delete = %+v, %v; accepted %+v", current, err, accepted)
	}
}

// The admission-only fixtures assert management ordering before a worker can
// run. End-to-end fixtures exercise the production service stored on RuntimeState.
func deletionAdmissionState(t *testing.T, backend *Backend) RuntimeState {
	t.Helper()
	state := stateOf(t, backend)
	state.deletions = nil
	return state
}

type deletionAccessStore struct {
	applicationStore
	afterAccess func(email string)
}

func (store deletionAccessStore) findAccessible(ctx context.Context, email, namespace string, skillRoles bool) (applicationAccess, error) {
	access, err := store.applicationStore.findAccessible(ctx, email, namespace, skillRoles)
	if err == nil {
		store.afterAccess(email)
	}
	return access, err
}

func TestApplicationDeletionAdmissionAccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_access")
	issuer, backend := newRESTIssuer(t), New()
	base, stop := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	defer stop()
	state := stateOf(t, backend)
	observed := openFixture(t, ctx, fixture)
	defer observed.Close()
	ownerBearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, ownerBearer)
	namespace := createStageApplication(t, ctx, base, ownerBearer, "roles")
	roles := []struct {
		email string
		role  ApplicationRole
		err   error
	}{
		{fixtureMemberEmail, ManagerRole, ErrApplicationForbidden},
		{fixtureCallerEmail, CallerRole, ErrApplicationForbidden},
		{"unrelated@example.test", "", ErrApplicationNotFound},
		{"owner-of-another-app@example.test", "", ErrApplicationNotFound},
	}
	for _, item := range roles {
		if item.role != "" {
			membershipCall(t, ctx, base, namespace, ownerBearer, http.MethodPut, "/members", memberBody(item.email, item.role)).want(t, 204)
		}
	}
	_ = createStageApplication(t, ctx, base, issuer.bearer(t, roles[3].email), "roles")
	checkDenials := func() {
		t.Helper()
		for _, item := range roles {
			caller := verifiedDeletionCaller(t, ctx, state, issuer.bearer(t, item.email))
			if _, err := state.DeleteApplication(ctx, caller, namespace); !errors.Is(err, item.err) {
				t.Errorf("Delete for role %q = %v, want %v", item.role, err, item.err)
			}
		}
		if _, err := state.DeleteApplication(ctx, owner, "u1-nonexistent"); !errors.Is(err, ErrApplicationNotFound) {
			t.Errorf("Delete nonexistent = %v", err)
		}
		if _, err := state.DeleteApplication(ctx, cloudauth.Caller{}, namespace); !errors.Is(err, cloudauth.ErrInvalidCredential) {
			t.Errorf("Delete with zero caller = %v", err)
		}
	}
	wrongAudience := issuer.claims(testissuer.OwnerEmail)
	wrongAudience["aud"] = "not-this-service"
	for _, bearer := range []string{signREST(t, issuer.key, wrongAudience), "Bearer invalid"} {
		if _, err := state.Verifier.VerifyBearer(ctx, bearer, cloudauth.RESTAudience); !errors.Is(err, cloudauth.ErrInvalidCredential) {
			t.Errorf("bad bearer verification = %v", err)
		}
	}
	checkDenials()
	closed := openFixture(t, ctx, fixture)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	failing := state
	failing.Applications = &ApplicationOperations{store: postgresApplicationStore{db: closed}}
	if _, err := failing.DeleteApplication(ctx, owner, namespace); !errors.Is(err, ErrApplicationAccess) {
		t.Fatalf("unverifiable access = %v", err)
	}
	_, _, release, err := state.Applications.admitWrite(ctx, owner, namespace, ManagerPermission)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	checkDenials()
	t.Run("busy while another admission owns the gate", func(t *testing.T) {
		_, unlock := state.Applications.admissions.lock(namespace)
		defer unlock()
		result := make(chan error, 1)
		go func() {
			_, err := state.DeleteApplication(ctx, owner, namespace)
			result <- err
		}()
		bounded, stop := context.WithTimeout(ctx, reportSQLTimeout)
		defer stop()
		if err := awaitDeletion(t, bounded, result); !errors.Is(err, errApplicationDeletionBusy) {
			t.Fatalf("occupied Delete = %v", err)
		}
	})
	release()
	gate, err := observed.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback()
	if _, err := lockApplication(ctx, gate, namespace); err != nil {
		t.Fatal(err)
	}
	if _, err := state.DeleteApplication(ctx, owner, namespace); !errors.Is(err, errApplicationDeletionUnavailable) {
		t.Fatalf("independently locked row Delete = %v", err)
	}
	if err := gate.Rollback(); err != nil {
		t.Fatal(err)
	}
	if app, err := findApplication(ctx, observed, namespace); err != nil || app.State != ApplicationActive {
		t.Fatalf("row after refusals = %+v, %v", app, err)
	}
	type deletionResult struct {
		app Application
		err error
	}
	results := make(chan deletionResult, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			app, err := state.DeleteApplication(ctx, owner, namespace)
			results <- deletionResult{app, err}
		}()
	}
	close(start)
	var successes, alreadyDeleting int
	for range 2 {
		result := awaitDeletion(t, ctx, results)
		switch {
		case result.err == nil:
			successes++
			assertDeletionRow(t, ctx, observed, result.app)
		case errors.Is(result.err, errApplicationDeleting):
			alreadyDeleting++
		default:
			t.Fatalf("concurrent owner Delete: %v", result.err)
		}
	}
	if successes != 1 || alreadyDeleting != 1 {
		t.Fatalf("concurrent Delete = %d accepted and %d already deleting", successes, alreadyDeleting)
	}
	checkDenials()

	const staleSlug = "authorization-race"
	stale := createStageApplication(t, ctx, base, ownerBearer, staleSlug)
	membershipCall(t, ctx, base, stale, ownerBearer, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	manager := verifiedDeletionCaller(t, ctx, state, issuer.bearer(t, fixtureMemberEmail))
	entered, proceed := make(chan struct{}), make(chan struct{})
	state.Applications = &ApplicationOperations{store: deletionAccessStore{state.Applications.store, func(email string) {
		if email == manager.Email() {
			close(entered)
			select {
			case <-proceed:
			case <-ctx.Done():
			}
		}
	}}}
	write := make(chan error, 1)
	go func() {
		write <- state.SetApplicationRequests(ctx, manager, stale, func() (bool, error) {
			t.Error("write with stale authorization reached the operation input")
			return false, nil
		})
	}()
	awaitDeletion(t, ctx, entered)
	accepted, err := state.DeleteApplication(ctx, owner, stale)
	if err != nil {
		t.Fatal(err)
	}
	assertDeletionRow(t, ctx, observed, accepted)
	close(proceed)
	if err := awaitDeletion(t, ctx, write); !errors.Is(err, errApplicationDeleting) {
		t.Fatalf("stale admission = %v", err)
	}
}

func awaitDeletion[T any](t *testing.T, ctx context.Context, messages <-chan T) T {
	t.Helper()
	select {
	case result := <-messages:
		return result
	case <-ctx.Done():
		t.Fatalf("deletion test barrier timed out: %v", ctx.Err())
		var zero T
		return zero
	}
}

func deletionMustSkip[T any](t *testing.T, value T) operationInput[T] {
	t.Helper()
	return func() (T, error) {
		t.Error("a management operation read its input while Deleting")
		return value, nil
	}
}

func requireDeletionBusy(t *testing.T, ctx context.Context, state RuntimeState, owner cloudauth.Caller, namespace string) {
	t.Helper()
	app, err := state.DeleteApplication(ctx, owner, namespace)
	if !errors.Is(err, errApplicationDeletionBusy) || app.Namespace != "" || !strings.Contains(err.Error(), "Retry deletion later") {
		t.Fatalf("busy Delete = %+v, %v", app, err)
	}
}

func TestApplicationDeletionManagementWriteOrdering(t *testing.T) {
	fixture := startReviewedPackFixtureWithStartup(t, "deletion_writes", func() string { return "[]" }, nil,
		StartupDependencies{ManualUploadsRoot: t.TempDir()}, slog.New(slog.DiscardHandler))
	ctx, namespace := fixture.ctx, fixture.namespace
	state := deletionAdmissionState(t, fixture.backend)
	owner := verifiedDeletionCaller(t, ctx, state, fixture.owner)
	manager := verifiedDeletionCaller(t, ctx, state, fixture.issuer.bearer(t, fixtureMemberEmail))
	setFixtureMember(t, fixture, fixtureMemberEmail, ManagerRole)
	pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "confirmed"})
	staged := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
	currentID := seedConfirmedPublication(t, fixture.db, namespace, staged.RevisionID, "before-deletion")
	candidate := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "candidate"})
	latest := fixture.stage(t, candidate, validEngineReport).revision(t, "completed")
	integration, err := state.Applications.CreateIntegration(ctx, owner, namespace, inputValue("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := state.Applications.IssueIntegrationKey(ctx, owner, namespace, integration.ID)
	if err != nil {
		t.Fatal(err)
	}
	const role = "Dispatch"
	if err := state.Applications.DefineSkillRole(ctx, owner, namespace, inputValue(role)); err != nil {
		t.Fatal(err)
	}
	uploadID := savedupload.IDForTrace(savedFixtureTraceID)
	sendSavedCloud(ctx, fixture.base, http.MethodPost, namespace, savedConfirmation(namespace, "default", savedFixtureTraceID, false), fixture.owner,
		bytes.NewReader(savedUploadFixtureBytes(t))).want(t, 200)
	accepted, err := state.DeleteApplication(ctx, owner, namespace)
	if err != nil {
		t.Fatal(err)
	}
	assertDeletionRow(t, ctx, fixture.db, accepted)
	for _, tc := range []struct {
		name string
		call func(*testing.T) error
	}{
		{"stage", func(t *testing.T) error {
			_, err := state.Stage(ctx, manager, namespace, deletionMustSkip(t, candidate))
			return err
		}},
		{"validate", func(t *testing.T) error {
			_, err := state.Validate(ctx, manager, namespace, deletionMustSkip(t, latest.RevisionID))
			return err
		}},
		{"promote", func(t *testing.T) error {
			_, err := state.Promote(ctx, manager, namespace, deletionMustSkip(t, promotionSelection{namespace, "before-deletion"}))
			return err
		}},
		{"publish", func(t *testing.T) error {
			_, err := state.Publish(ctx, manager, namespace, deletionMustSkip(t, publishSelection{selectedRevisionID: latest.RevisionID}))
			return err
		}},
		{"restart", func(t *testing.T) error {
			_, err := state.Restart(ctx, manager, namespace, deletionMustSkip(t, struct{}{}))
			return err
		}},
		{"set variable", func(t *testing.T) error {
			return state.SetApplicationVariable(ctx, manager, namespace, deletionMustSkip(t, variableEdit{"region", "west"}))
		}},
		{"remove variable", func(t *testing.T) error {
			return state.RemoveApplicationVariable(ctx, manager, namespace, deletionMustSkip(t, "region"))
		}},
		{"requests", func(t *testing.T) error {
			return state.SetApplicationRequests(ctx, manager, namespace, deletionMustSkip(t, false))
		}},
		{"trace policy", func(t *testing.T) error {
			return state.SetApplicationTracePolicy(ctx, manager, namespace, deletionMustSkip(t, "ALWAYS"))
		}},
		{"mission timeout", func(t *testing.T) error {
			return state.SetApplicationMissionTimeout(ctx, manager, namespace, deletionMustSkip(t, new("42s")))
		}},
		{"execution views", func(t *testing.T) error {
			return state.SetApplicationExecutionViews(ctx, manager, namespace, deletionMustSkip(t, true))
		}},
		{"set membership", func(t *testing.T) error {
			return state.Applications.SetMemberRole(ctx, owner, namespace, deletionMustSkip(t, applicationMember{Email: fixtureMemberEmail, Role: CallerRole}))
		}},
		{"remove membership", func(t *testing.T) error {
			return state.Applications.RemoveMember(ctx, owner, namespace, deletionMustSkip(t, fixtureMemberEmail))
		}},
		{"define role", func(t *testing.T) error {
			return state.Applications.DefineSkillRole(ctx, owner, namespace, deletionMustSkip(t, "Another"))
		}},
		{"delete role", func(t *testing.T) error {
			return state.Applications.DeleteSkillRole(ctx, owner, namespace, deletionMustSkip(t, role))
		}},
		{"grant role", func(t *testing.T) error {
			return state.Applications.GrantSkillRole(ctx, owner, namespace, deletionMustSkip(t, skillRoleGrant{Email: fixtureMemberEmail, Name: role}))
		}},
		{"revoke role", func(t *testing.T) error {
			return state.Applications.RevokeSkillRole(ctx, owner, namespace, deletionMustSkip(t, skillRoleGrant{Email: fixtureMemberEmail, Name: role}))
		}},
		{"create integration", func(t *testing.T) error {
			_, err := state.Applications.CreateIntegration(ctx, owner, namespace, deletionMustSkip(t, "Another"))
			return err
		}},
		{"issue key", func(*testing.T) error {
			_, err := state.Applications.IssueIntegrationKey(ctx, owner, namespace, integration.ID)
			return err
		}},
		{"revoke key", func(*testing.T) error {
			return state.Applications.RevokeIntegrationKey(ctx, owner, namespace, integration.ID, key.ID)
		}},
		{"remove upload", func(*testing.T) error { return state.DeleteSavedUpload(ctx, manager, namespace, uploadID) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(t); !errors.Is(err, errApplicationDeleting) {
				t.Fatalf("write after Delete = %v", err)
			}
		})
	}
	managerBearer := fixture.issuer.bearer(t, fixtureMemberEmail)
	settingRequest(t, ctx, fixture.base, namespace, managerBearer, "/settings/trace-policy", "invalid").want(t, 409, `"reason":"Deleting"`)
	mcp := fixtureMCP(t, fixture, fixtureMemberEmail)
	mcpExpectError(t, mcpTool(t, fixture, mcp, "set_execution_views", mcpArgs{"applicationId": namespace, "executionViewsEnabled": true}), "Application is deleting.")
	mcpExpectError(t, mcpTool(t, fixture, mcp, mcpadapter.DeleteSavedUploadToolName,
		mcpArgs{"applicationId": namespace, "uploadId": uploadID, "source": string(evidence.SourceSavedUpload)}), "Application is deleting.")
	sendSavedCloud(ctx, fixture.base, http.MethodGet, namespace, "/"+uploadID+"/raw", fixture.owner, nil).want(t, 200)
	if current, err := findApplication(ctx, fixture.db, namespace); err != nil || current.CurrentStagedRevision == nil || *current.CurrentStagedRevision != latest.RevisionID ||
		current.CurrentPublicationRequestID == nil || *current.CurrentPublicationRequestID != currentID || current.TracePersistence != accepted.TracePersistence || current.ExecutionViewsEnabled {
		t.Fatalf("write effects on deleting row = %+v, %v; accepted %+v", current, err, accepted)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_staged_revisions", 2)
	select {
	case exchange := <-fixture.exchanges:
		t.Fatalf("unexpected engine exchange %s", exchange.path)
	default:
	}

	t.Run("subordinate writes finish", func(t *testing.T) {
		for _, kind := range []string{"settings", "integration"} {
			app := createStageApplication(t, ctx, fixture.base, fixture.owner, kind)
			entered, proceed := make(chan struct{}), make(chan struct{})
			finished := make(chan error, 1)
			go func() {
				if kind == "settings" {
					finished <- state.SetApplicationRequests(ctx, owner, app, func() (bool, error) { close(entered); return awaitDeletionInput(ctx, proceed, false) })
				} else {
					_, err := state.Applications.CreateIntegration(ctx, owner, app, func() (string, error) {
						close(entered)
						return awaitDeletionInput(ctx, proceed, "accepted integration")
					})
					finished <- err
				}
			}()
			awaitDeletion(t, ctx, entered)
			requireDeletionBusy(t, ctx, state, owner, app)
			close(proceed)
			if err := awaitDeletion(t, ctx, finished); err != nil {
				t.Fatal(err)
			}
			accepted, err := state.DeleteApplication(ctx, owner, app)
			if err != nil {
				t.Fatal(err)
			}
			assertDeletionRow(t, ctx, fixture.db, accepted)
			if kind == "settings" && accepted.RequestsEnabled {
				t.Fatal("settings write did not complete")
			}
		}
	})

	t.Run("promotion holds only destination", func(t *testing.T) {
		source := createStageApplication(t, ctx, fixture.base, fixture.owner, "promotion-source")
		destination := createStageApplication(t, ctx, fixture.base, fixture.owner, "promotion-dest")
		data := stageArchive(t, source, "loomspan: {}\n", stageEntry{"asset", "from source"})
		storage := postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}, log: state.history}
		revision, _, err := storage.accept(ctx, Application{Namespace: source}, owner.Email(), sha256.Sum256(data), data)
		if err != nil {
			t.Fatal(err)
		}
		seedConfirmedPublication(t, fixture.db, source, revision.ID, "source-version")
		entered, proceed := make(chan struct{}), make(chan struct{})
		finished := make(chan error, 1)
		go func() {
			_, err := state.Promote(ctx, owner, destination, func() (promotionSelection, error) {
				close(entered)
				return awaitDeletionInput(ctx, proceed, promotionSelection{source, "source-version"})
			})
			finished <- err
		}()
		awaitDeletion(t, ctx, entered)
		requireDeletionBusy(t, ctx, state, owner, destination)
		sourceDeletion, err := state.DeleteApplication(ctx, owner, source)
		if err != nil {
			t.Fatal(err)
		}
		assertDeletionRow(t, ctx, fixture.db, sourceDeletion)
		close(proceed)
		exchange := awaitDeletion(t, ctx, fixture.exchanges)
		if exchange.path != "/internal/v1/validate" || exchange.metadata.Namespace != destination {
			t.Fatalf("promotion sent %s for %s", exchange.path, exchange.metadata.Namespace)
		}
		exchange.reply <- reviewedPackReply{200, strings.ReplaceAll(validEngineReport, stageNamespace, destination)}
		if err := awaitDeletion(t, ctx, finished); err != nil {
			t.Fatal(err)
		}
		if _, err := state.DeleteApplication(ctx, owner, destination); err != nil {
			t.Fatal(err)
		}
	})

	for _, explicit := range []bool{false, true} {
		slug := "detached-stage"
		if explicit {
			slug = "detached-validate"
		}
		t.Run(slug, func(t *testing.T) {
			worker := fixture
			worker.namespace = createStageApplication(t, ctx, fixture.base, fixture.owner, slug)
			data := stageArchive(t, worker.namespace, "loomspan: {}\n", stageEntry{"asset", slug})
			report := strings.ReplaceAll(validEngineReport, stageNamespace, worker.namespace)
			requestCtx, disconnect := context.WithCancel(ctx)
			defer disconnect()
			request := stageRequest(requestCtx, stageURL(fixture.base, worker.namespace), fixture.owner, bytes.NewReader(data))
			if explicit {
				cached := worker.stage(t, data, invalidEngineReport).revision(t, "completed")
				request = worker.explicit(requestCtx, worker.namespace, cached.RevisionID)
			}
			response := startReviewedRequest(request)
			exchange := worker.next(t, "/internal/v1/validate", data)
			disconnect()
			if result := awaitDeletion(t, ctx, response); !errors.Is(result.err, context.Canceled) {
				t.Fatalf("detached request = %+v", result)
			}
			id := currentStage(t, fixture.db, worker.namespace)
			listed, err := state.ListRetainedPacks(ctx, owner, worker.namespace, inputValue(false))
			if err != nil || len(listed.Staged) != 1 {
				t.Fatalf("retained read while worker held = %+v, %v", listed, err)
			}
			requireDeletionBusy(t, ctx, state, owner, worker.namespace)
			exchange.reply <- reviewedPackReply{200, report}
			eventually(t, "detached report saved and hold released", func() bool {
				entry := worker.revision(t, id)
				if entry.Report == nil || !entry.Report.EngineReport.Valid {
					return false
				}
				app, err := state.DeleteApplication(ctx, owner, worker.namespace)
				if errors.Is(err, errApplicationDeletionBusy) {
					return false
				}
				if err != nil {
					t.Fatal(err)
				}
				assertDeletionRow(t, ctx, fixture.db, app)
				return true
			})
		})
	}

	failed := createStageApplication(t, ctx, fixture.base, fixture.owner, "failed-input")
	if _, err := state.Stage(ctx, owner, failed, inputValue([]byte("invalid ZIP"))); err == nil {
		t.Fatal("invalid ZIP unexpectedly staged")
	}
	if _, err := state.DeleteApplication(ctx, owner, failed); err != nil {
		t.Fatalf("failed Stage retained a hold: %v", err)
	}
}

func awaitDeletionInput[T any](ctx context.Context, release <-chan struct{}, value T) (T, error) {
	select {
	case <-release:
		return value, nil
	case <-ctx.Done():
		return value, ctx.Err()
	}
}

type deletionPublicationTail struct {
	publicationStore
	committed chan publicationReceipt
	release   <-chan struct{}
}

func (tail deletionPublicationTail) record(ctx context.Context, intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	receipt, err := tail.publicationStore.record(ctx, intent, outcome)
	if err != nil {
		return receipt, err
	}
	select {
	case tail.committed <- receipt:
	case <-ctx.Done():
		return receipt, ctx.Err()
	}
	return awaitDeletionInput(ctx, tail.release, receipt)
}

type deletionRestoreLog struct {
	slog.Handler
	started chan struct{}
	release <-chan struct{}
}

func (handler deletionRestoreLog) Handle(_ context.Context, _ slog.Record) error {
	close(handler.started)
	<-handler.release
	return nil
}

func TestApplicationDeletionPublicationAndRestore(t *testing.T) {
	for _, tc := range []struct {
		status  publicationStatus
		reply   reviewedPackReply
		restart bool
	}{
		{publicationSucceeded, reviewedPackReply{204, ""}, false},
		{publicationFailed, reviewedPackReply{422, `{"message":"fixture rejected"}`}, true},
		{publicationUnknown, reviewedPackReply{}, true},
	} {
		t.Run(string(tc.status), func(t *testing.T) {
			fixture, engineObservation := startRestartFixture(t, "deletion_receipt")
			ctx, namespace := fixture.ctx, fixture.namespace
			state := deletionAdmissionState(t, fixture.backend)
			owner := verifiedDeletionCaller(t, ctx, state, fixture.owner)
			observed := openFixture(t, ctx, fixture.config)
			defer observed.Close()
			originalZip := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "original"})
			staged := fixture.stage(t, originalZip, validEngineReport).revision(t, "completed")
			original := publishRetainedFixturePack(t, fixture, staged.RevisionID, originalZip, 204)
			engineObservation.Store(&restartObservation{original.TargetVersion, "original"})
			candidateZip := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "different staged candidate"})
			candidate := fixture.stage(t, candidateZip, validEngineReport).revision(t, "completed")
			if _, err := state.Publish(ctx, owner, namespace, inputValue(publishSelection{selectedRevisionID: "invalid"})); err == nil {
				t.Fatal("invalid selection succeeded")
			}
			assertCount(t, observed, "SELECT count(*) FROM cloud_publication_requests", 1)
			entry, unlock := state.Applications.admissions.lock(namespace)
			if entry.writers.Load() != 0 {
				t.Error("rejected publication selection retained a hold")
			}
			unlock()

			// Hold the response after the real terminal commit, without changing
			// the production SQL, dispatch, or shared runtime admission paths.
			releaseTail := make(chan struct{})
			dismissTail := sync.OnceFunc(func() { close(releaseTail) })
			tail := deletionPublicationTail{state.publications.store, make(chan publicationReceipt, 1), releaseTail}
			ops := state.publications
			opsCtx, stopOps := context.WithCancel(ops.ctx)
			state.publications = newPublicationOperations(opsCtx, tail, ops.readValues, ops.placement, ops.refresh, ops.logger)
			defer state.publications.waitForShutdown()
			defer stopOps()
			defer dismissTail()
			entered, proceed := make(chan struct{}), make(chan struct{})
			result := make(chan error, 1)
			go func() {
				var err error
				if tc.restart {
					_, err = state.Restart(ctx, owner, namespace, func() (struct{}, error) {
						close(entered)
						return awaitDeletionInput(ctx, proceed, struct{}{})
					})
				} else {
					_, err = state.Publish(ctx, owner, namespace, func() (publishSelection, error) {
						close(entered)
						return awaitDeletionInput(ctx, proceed, publishSelection{selectedRevisionID: candidate.RevisionID})
					})
				}
				result <- err
			}()
			awaitDeletion(t, ctx, entered)
			requireDeletionBusy(t, ctx, state, owner, namespace)
			assertCount(t, observed, "SELECT count(*) FROM cloud_publication_requests", 1)
			close(proceed)
			pack := originalZip
			if !tc.restart {
				pack = candidateZip
				fixture.next(t, "/internal/v1/validate", pack).reply <- reviewedPackReply{200, validEngineReport}
			}
			exchange := fixture.next(t, "/internal/v1/publish", pack)
			pending, err := latestPublicationReceipt(ctx, observed, namespace)
			if err != nil || pending.Status != publicationPending || pending.TargetVersion == "" || pending.RequestID == original.RequestID ||
				(tc.restart && pending.TargetVersion != original.TargetVersion) || (!tc.restart && pending.TargetVersion == original.TargetVersion) {
				t.Fatalf("durable pending receipt = %+v, %v", pending, err)
			}
			entry, unlock = state.Applications.admissions.lock(namespace)
			if entry.writers.Load() != 0 {
				t.Error("pending receipt still depended on the process admission hold")
			}
			unlock()
			rowGate, err := observed.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer rowGate.Rollback()
			if _, err := lockApplication(ctx, rowGate, namespace); err != nil {
				t.Fatal(err)
			}
			requireDeletionBusy(t, ctx, state, owner, namespace)
			if err := rowGate.Rollback(); err != nil {
				t.Fatal(err)
			}
			exchange.reply <- tc.reply
			terminal := awaitDeletion(t, ctx, tail.committed)
			saved, err := readPublicationReceipt(ctx, observed, namespace, pending.RequestID)
			if err != nil || terminal.RequestID != pending.RequestID || terminal.Status != tc.status || saved.Status != tc.status || saved.TargetVersion != pending.TargetVersion {
				t.Fatalf("terminal receipt = %+v, response %+v, %v", saved, terminal, err)
			}
			current, err := currentConfirmedPublication(ctx, observed, namespace)
			wantVersion := original.TargetVersion
			if !tc.restart {
				wantVersion = pending.TargetVersion
			}
			if err != nil || current.Version != wantVersion {
				t.Fatalf("current version = %+v, %v", current, err)
			}
			select {
			case err := <-result:
				t.Fatalf("publication returned before response tail was released: %v", err)
			default:
			}
			accepted, err := state.DeleteApplication(ctx, owner, namespace)
			if err != nil {
				t.Fatalf("terminal receipt still blocked Delete: %v", err)
			}
			assertDeletionRow(t, ctx, observed, accepted)
			dismissTail()
			if err := awaitDeletion(t, ctx, result); err != nil {
				t.Fatalf("admitted publication did not return its terminal receipt: %v", err)
			}
		})
	}

	t.Run("restore ordering", func(t *testing.T) {
		fixture := startReviewedPackFixture(t, "deletion_restore")
		ctx, state := fixture.ctx, deletionAdmissionState(t, fixture.backend)
		owner := verifiedDeletionCaller(t, ctx, state, fixture.owner)
		observer := &fixture.backend.proxy.observer
		var priorTarget EngineTarget
		eventually(t, "initial authenticated restore session", func() bool {
			var eligible bool
			priorTarget, eligible = observer.recoveryTarget()
			return eligible
		})
		fixture.source.update(t, false)
		eventually(t, "old engine session is gone", func() bool { _, eligible := observer.recoveryTarget(); return !eligible })
		store := state.publications.store.(postgresPublicationStore)
		recovery := publicationRecovery{ops: state.publications, store: store, observer: observer,
			controller: fixture.backend.placement, admissions: &state.Applications.admissions}
		seed := func(namespace string) []byte {
			t.Helper()
			data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", namespace})
			storage := postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}, log: state.history}
			revision, _, err := storage.accept(ctx, Application{Namespace: namespace}, owner.Email(), sha256.Sum256(data), data)
			if err != nil {
				t.Fatal(err)
			}
			seedConfirmedPublication(t, fixture.db, namespace, revision.ID, namespace+"-current")
			return data
		}
		stale := fixture.namespace
		stalePack := seed(stale)
		selected, err := recovery.selection(stale)
		if err != nil {
			t.Fatal(err)
		}
		accepted, err := state.DeleteApplication(ctx, owner, stale)
		if err != nil {
			t.Fatal(err)
		}
		assertDeletionRow(t, ctx, fixture.db, accepted)
		if _, err := recovery.selection(stale); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("Deleting restore selection = %v", err)
		}
		if needed, err := store.hasRestoreWork(ctx, stale); needed || err != nil {
			t.Fatalf("Deleting restore work = %t, %v", needed, err)
		}
		active := createStageApplication(t, ctx, fixture.base, fixture.owner, "restore-first")
		data := seed(active)
		planned, err := recovery.namespaces()
		if err != nil || len(planned) != 1 || planned[0] != active {
			t.Fatalf("fresh session restore plan = %v, %v", planned, err)
		}
		fixture.source.update(t, true)
		activeFixture := fixture
		activeFixture.namespace = active
		exchange := activeFixture.next(t, "/internal/v1/publish", data)
		if exchange.metadata.PublicationVersion != active+"-current" {
			t.Fatalf("restore publication version = %+v", exchange.metadata)
		}
		currentTarget, eligible := observer.recoveryTarget()
		if !eligible || currentTarget.session == priorTarget.session {
			t.Fatal("expected a fresh authenticated restore target")
		}
		if settled, err := recovery.claim(stale, currentTarget, selected, false, stalePack, nil, ""); !settled || err != nil {
			t.Fatalf("stale ordinary restore was not settled after Delete: %t, %v", settled, err)
		}
		requireDeletionBusy(t, ctx, state, owner, active)
		assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests WHERE status = 'pending'", 0)
		state.publications.mu.Lock()
		done := state.publications.restoring[active]
		staleHold := state.publications.restoring[stale]
		state.publications.mu.Unlock()
		if done == nil || staleHold != nil {
			t.Fatal("unexpected restore reservations")
		}
		exchange.reply <- reviewedPackReply{204, ""}
		awaitDeletion(t, ctx, done)
		eventually(t, "restore releases Delete admission", func() bool {
			app, err := state.DeleteApplication(ctx, owner, active)
			if errors.Is(err, errApplicationDeletionBusy) {
				return false
			}
			if err != nil {
				t.Fatal(err)
			}
			assertDeletionRow(t, ctx, fixture.db, app)
			return true
		})
		if len(fixture.exchanges) != 0 {
			t.Fatal("unexpected restore exchange for the Deleting namespace")
		}
		for _, diagnostic := range []struct {
			slug        string
			preparation string
		}{{"restore-preparation-warning", "fixture restore preparation failed"}, {"restore-exchange-warning", ""}} {
			t.Run(diagnostic.slug, func(t *testing.T) {
				namespace := createStageApplication(t, ctx, fixture.base, fixture.owner, diagnostic.slug)
				data := seed(namespace)
				selected, err := recovery.selection(namespace)
				if err != nil {
					t.Fatal(err)
				}
				started, release := make(chan struct{}), make(chan struct{})
				unblockLog := sync.OnceFunc(func() { close(release) })
				defer unblockLog()
				// Use an enabled handler and gate its output without replacing the
				// live observer, durable store or application admission registry.
				logger := slog.New(deletionRestoreLog{slog.NewTextHandler(io.Discard, nil), started, release})
				loggingRecovery := recovery
				ops := recovery.ops
				loggingRecovery.ops = newPublicationOperations(ops.ctx, store, ops.readValues, ops.placement, ops.refresh, logger)
				result := make(chan error, 1)
				go func() {
					_, err := loggingRecovery.claim(namespace, currentTarget, selected, false, data, nil, diagnostic.preparation)
					result <- err
				}()
				if diagnostic.preparation == "" {
					exchange := awaitDeletion(t, ctx, fixture.exchanges)
					if exchange.path != "/internal/v1/publish" || exchange.metadata.Namespace != namespace {
						t.Fatalf("restore sent %s for %s", exchange.path, exchange.metadata.Namespace)
					}
					requireDeletionBusy(t, ctx, state, owner, namespace)
					exchange.reply <- reviewedPackReply{422, `{"message":"fixture restore exchange failed"}`}
				}
				awaitDeletion(t, ctx, started)
				deleted := make(chan error, 1)
				go func() {
					_, err := state.DeleteApplication(ctx, owner, namespace)
					deleted <- err
				}()
				bounded, cancel := context.WithTimeout(ctx, reportSQLTimeout)
				defer cancel()
				if err := awaitDeletion(t, bounded, deleted); err != nil {
					t.Fatalf("Delete while the restore diagnostic log is blocked: %v", err)
				}
				unblockLog()
				if err := awaitDeletion(t, ctx, result); err != nil {
					t.Fatalf("restore claim could not finish reporting its diagnostic: %v", err)
				}
			})
		}
		// This synthetic receipt cannot be created after normal Delete
		// admission. Startup must still leave it alone if it encounters it.
		sqlExec(t, fixture.db, `INSERT INTO cloud_publication_requests (namespace,request_id,target_version,operation,actor,revision_id,digest)
			SELECT namespace,'deleting-pending','synthetic','publish',actor,revision_id,digest FROM cloud_publication_requests WHERE namespace=$1`, stale)
		if err := store.classifyInterrupted(ctx); err != nil {
			t.Fatal(err)
		}
		if receipt, err := store.readReceipt(ctx, stale, "deleting-pending"); err != nil || receipt.Status != publicationPending {
			t.Fatalf("ordinary startup classified Deleting receipt: %v, %v", receipt.Status, err)
		}
	})
}
