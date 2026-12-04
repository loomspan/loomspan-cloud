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
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func (state *diagnosticState) publish(namespace string, item live.Activity) {
	state.publishFrom(namespace, item, EngineIdentity{})
}

func TestCloudLiveDiagnosticsDeletionClearsReplayWithoutClosingRelay(t *testing.T) {
	state := diagnosticState{}
	const namespace, sibling = "u1-sales", "u1-support"
	writer := EngineIdentity{PodUID: "fixture", InstanceID: jvmOne}
	window := state.window(namespace, time.Now())
	_, _, stream, _, _, _, unsubscribe := window.SubscribeSnapshotAfter("")
	defer unsubscribe()
	state.publishFrom(namespace, diagnosticTestActivity(jvmOne, "10", "old-first"), writer)
	state.publishFrom(namespace, diagnosticTestActivity(jvmOne, "11", "old-last"), writer)
	old, domain := window.Recent(live.RecentRequest{Limit: 1, SessionID: "old-first"})
	if domain != nil || len(old.Items) != 1 {
		t.Fatalf("missing previous creation's recent event: %+v, %v", old, domain)
	}
	for range 2 {
		select {
		case <-stream:
		default:
			t.Fatal("original relay missed its old event")
		}
	}
	state.clearDeletedCreation(Application{Namespace: namespace, historyID: diagnosticFixtureCreation}, map[EngineIdentity]uint64{writer: 12})
	state.publishFrom(namespace, diagnosticTestActivity(jvmOne, "12", "old-delayed"), writer)
	state.publishFrom(sibling, diagnosticTestActivity(jvmOne, "13", "sibling"), writer)
	got, domain := window.Recent(live.RecentRequest{})
	if domain != nil || len(got.Items) != 0 {
		t.Fatalf("previous creation's replay survived deletion: %+v, %v", got, domain)
	}
	if _, domain := window.Recent(live.RecentRequest{Cursor: old.Items[0].Cursor}); domain == nil {
		t.Fatal("discarded older cursor remained usable")
	}
	state.publishFrom(namespace, diagnosticTestActivity(jvmOne, "14", "replacement"), writer)
	select {
	case event := <-stream:
		if event.SessionID != "replacement" {
			t.Fatalf("existing relay picked up delayed old activity or closed: %+v", event)
		}
	default:
		t.Fatal("existing relay did not receive the replacement event")
	}
	got, domain = window.Recent(live.RecentRequest{})
	if domain != nil || len(got.Items) != 1 || got.Items[0].SessionID != "replacement" {
		t.Fatalf("replacement replay = %+v, %v", got, domain)
	}
	_, _, opened, _, _, _, disconnect := window.SubscribeSnapshotAfter("")
	defer disconnect()
	select {
	case event := <-opened:
		if event.SessionID != "replacement" {
			t.Fatalf("new relay replayed another creation: %+v", event)
		}
	default:
		t.Fatal("new relay did not replay the replacement event")
	}
	other, domain := state.window(sibling, time.Now()).Recent(live.RecentRequest{})
	if domain != nil || len(other.Items) != 1 || other.Items[0].SessionID != "sibling" {
		t.Fatalf("unrelated application replay = %+v, %v", other, domain)
	}
}

func TestCloudLiveDiagnosticsReloadSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		interval, changed := 60*time.Second, make(chan struct{})
		var scheduleMu sync.Mutex
		reload := func(next time.Duration) {
			scheduleMu.Lock()
			defer scheduleMu.Unlock()
			interval = next
			close(changed)
			changed = make(chan struct{})
		}
		checked := make(chan time.Time, 4)
		release := make(chan struct{})
		finished := make(chan error)
		origin := time.Now()
		go func() {
			finished <- watchDiagnosticPermission(ctx, origin, func() (time.Duration, <-chan struct{}) {
				scheduleMu.Lock()
				defer scheduleMu.Unlock()
				return interval, changed
			}, func(ctx context.Context) error {
				checked <- time.Now()
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
		}()
		time.Sleep(30 * time.Second)
		reload(10 * time.Second)
		synctest.Wait()
		if got := (<-checked).Sub(origin); got != 30*time.Second {
			t.Fatalf("shorter interval scheduled at %v", got)
		}
		reload(100 * time.Second)
		time.Sleep(10 * time.Second)
		select {
		case <-checked:
			t.Fatal("permission checks overlapped")
		default:
		}
		release <- struct{}{}
		time.Sleep(89 * time.Second)
		select {
		case <-checked:
			t.Fatal("old deadline survived a longer interval")
		default:
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if got := (<-checked).Sub(origin); got != 130*time.Second {
			t.Fatalf("longer interval scheduled at %v", got)
		}
		cancel()
		<-finished
	})
}

type diagnosticPermissionStore struct {
	applicationStore
	check func(context.Context, string, string) (applicationAccess, error)
}

const diagnosticFixtureCreation = "aa3cb1ac-425a-417b-ac78-c206e0a3a9d6"

func (store diagnosticPermissionStore) findAccessible(ctx context.Context, email, namespace string, _ bool) (applicationAccess, error) {
	access, err := store.check(ctx, email, namespace)
	access.app.historyID = diagnosticFixtureCreation
	return access, err
}

func (diagnosticPermissionStore) findCurrent(_ context.Context, namespace string) (Application, error) {
	return Application{Namespace: namespace, historyID: diagnosticFixtureCreation}, nil
}

func TestCloudLiveRelayReloadAndOverflow(t *testing.T) {
	t.Run("role_verification_does_not_pause_relay", func(t *testing.T) {
		backend, issuer := New(), newRESTIssuer(t)
		waiting, release := make(chan struct{}), make(chan struct{})
		var checked atomic.Int32
		store := diagnosticPermissionStore{check: func(ctx context.Context, email, namespace string) (applicationAccess, error) {
			if email == fixtureMemberEmail && checked.Add(1) > 1 {
				close(waiting)
				if waitSignal(ctx, release) {
					return applicationAccess{}, errors.New("fixture verification unavailable")
				}
				return applicationAccess{}, ctx.Err()
			}
			return applicationAccess{app: Application{Namespace: namespace}, role: ManagerRole}, nil
		}}
		state := routeRuntime(backend, issuer, store)
		var logs operationsLogWarnings
		state.logger = slog.New(slog.NewTextHandler(&logs, nil))
		state.Reloadable = diagnosticReloadable(t, time.Hour)
		state.reloadChanged = make(chan struct{})
		server := httptest.NewServer(backend.Handler())
		t.Cleanup(server.Close)
		path := server.URL + createApplicationPath + "/" + stageNamespace + "/diagnostics"
		manager, stopManager := openDiagnosticFixtureRelay(t, path, issuer.bearer(t, fixtureMemberEmail), "manager", "")
		defer stopManager()
		peer, stopPeer := openDiagnosticFixtureRelay(t, path, issuer.bearer(t, testissuer.OwnerEmail), "owner", "")
		defer stopPeer()
		next := *state
		next.Reloadable = diagnosticReloadable(t, 10*time.Millisecond)
		next.reloadChanged = make(chan struct{})
		backend.runtime.Store(&next)
		close(state.reloadChanged)
		awaitSignal(t, waiting)
		diagnostics := &backend.proxy.observer.diagnostics
		diagnostics.publish(stageNamespace, diagnosticTestActivity(jvmOne, "10", "session-a1"))
		readDiagnosticFrame[live.Activity](t, manager, "loomspan.activity")
		readDiagnosticFrame[live.Activity](t, peer, "loomspan.activity")
		close(release)
		readDiagnosticConnectionReason(t, manager, "application_access_unavailable")
		if remaining, err := io.ReadAll(manager); err != nil || string(remaining) != "\n" {
			t.Fatalf("failed viewer did not close after its terminal frame: %v", err)
		}
		logs.mu.Lock()
		logged := bytes.Contains(logs.data.Bytes(), []byte("Cloud diagnostic subscription access lookup failed"))
		logs.mu.Unlock()
		if !logged {
			t.Fatal("failed access verification did not write the diagnostic to the platform log")
		}
		diagnostics.publish(stageNamespace, diagnosticTestActivity(jvmOne, "11", "session-a2"))
		if item := readDiagnosticFrame[live.Activity](t, peer, "loomspan.activity"); item.SessionID != "session-a2" {
			t.Fatal("the second relay failed after the first viewer's verification became unavailable")
		}
	})
	t.Run("blocked_writer_overflows_only_one_viewer", func(t *testing.T) {
		backend, issuer := New(), newRESTIssuer(t)
		waiting, release := make(chan struct{}), make(chan struct{})
		var blocked atomic.Bool
		store := diagnosticPermissionStore{check: func(_ context.Context, _, namespace string) (applicationAccess, error) {
			return applicationAccess{app: Application{Namespace: namespace}, role: ManagerRole}, nil
		}}
		state := routeRuntime(backend, issuer, store)
		state.Reloadable = diagnosticReloadable(t, time.Hour)
		handler := backend.Handler()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(diagnosticTabHeader) == "slow" {
				w = diagnosticBlockingWriter{w, r.Context(), &blocked, waiting, release}
			}
			handler.ServeHTTP(w, r)
		}))
		t.Cleanup(server.Close)
		path := server.URL + createApplicationPath + "/" + stageNamespace + "/diagnostics"
		bearer := issuer.bearer(t, testissuer.OwnerEmail)
		slow, stopSlow := openDiagnosticFixtureRelay(t, path, bearer, "slow", "")
		defer stopSlow()
		peer, stopPeer := openDiagnosticFixtureRelay(t, path, bearer, "peer", "")
		defer stopPeer()
		diagnostics := &backend.proxy.observer.diagnostics
		item := diagnosticTestActivity(jvmOne, "10", "session-a1")
		diagnostics.publish(stageNamespace, item)
		awaitSignal(t, waiting)
		readDiagnosticFrame[live.Activity](t, peer, "loomspan.activity")
		for index := range 264 {
			item.Summary = fmt.Sprintf("Ordered activity %d", index)
			diagnostics.publish(stageNamespace, item)
			if got := readDiagnosticFrame[live.Activity](t, peer, "loomspan.activity"); got.Summary != item.Summary {
				t.Fatal("healthy peer lost ordered activity")
			}
		}
		close(release)
		gap := readDiagnosticFrame[struct{ Reason string }](t, slow, "console.replay_gap")
		if gap.Reason != "subscriber_overflow" {
			t.Fatalf("expected slow viewer overflow, got %s", gap.Reason)
		}
		stopSlow()
		eventually(t, "relay admission released", func() bool {
			admissions := &backend.diagnosticRelays
			admissions.mu.Lock()
			defer admissions.mu.Unlock()
			_, exists := admissions.relays[diagnosticRelayKey{stageNamespace, testissuer.OwnerEmail, "slow"}]
			return !exists
		})
		recent := decodeIntegrationResponse[live.RecentResponse](t, diagnosticHTTP(t, path+"/activity", "GET", bearer, "", ""), 200)
		item.Summary = "After the authorized recovery checkpoint"
		diagnostics.publish(stageNamespace, item)
		reopened, stopReopened := openDiagnosticFixtureRelay(t, path, bearer, "slow", recent.ResumeCursor)
		defer stopReopened()
		for _, got := range []live.Activity{
			readDiagnosticFrame[live.Activity](t, reopened, "loomspan.activity"),
			readDiagnosticFrame[live.Activity](t, peer, "loomspan.activity"),
		} {
			if got.Summary != item.Summary {
				t.Fatal("reopening the slow viewer lost its atomic recovery position")
			}
		}
	})
}

type diagnosticBlockingWriter struct {
	http.ResponseWriter
	ctx     context.Context
	blocked *atomic.Bool
	waiting chan struct{}
	release chan struct{}
}

func (writer diagnosticBlockingWriter) Unwrap() http.ResponseWriter { return writer.ResponseWriter }

func (writer diagnosticBlockingWriter) Write(data []byte) (int, error) {
	if bytes.HasPrefix(data, []byte("event: loomspan.activity")) && writer.blocked.CompareAndSwap(false, true) {
		close(writer.waiting)
		if !waitSignal(writer.ctx, writer.release) {
			return 0, writer.ctx.Err()
		}
	}
	return writer.ResponseWriter.Write(data)
}

func TestCloudLiveDiagnosticsExpiredActiveContinuation(t *testing.T) {
	backend, issuer := New(), newRESTIssuer(t)
	app := Application{Namespace: stageNamespace, historyID: "fixture-creation"}
	store := diagnosticPermissionStore{check: func(_ context.Context, _, _ string) (applicationAccess, error) {
		return applicationAccess{app: app, role: ManagerRole}, nil
	}}
	routeRuntime(backend, issuer, store)
	observer := &backend.proxy.observer
	pod := EnginePod{UID: "fixture", IP: "127.0.0.1"}
	session := &engineSession{ctx: t.Context()}
	observer.synchronized = true
	observer.pods = map[string]EnginePod{pod.UID: pod}
	observer.worker = &engineWorker{pod: pod, session: session}
	diagnostics := &observer.diagnostics
	token := diagnostics.rememberPage(diagnosticPagePosition{snapshot: &diagnosticSnapshot{app: app, session: session, expires: time.Now().Add(-time.Second)}})
	for _, cursor := range []string{token, "malformed"} {
		path := createApplicationPath + "/" + app.Namespace + "/diagnostics/executions?cursor=" + cursor + "&pageSize=" + strconv.Itoa(1)
		request := httptest.NewRequest("GET", path, nil)
		request.Header.Set("Authorization", issuer.bearer(t, fixtureMemberEmail))
		response := httptest.NewRecorder()
		backend.Handler().ServeHTTP(response, request)
		if response.Code != 400 || !bytes.Contains(response.Body.Bytes(), []byte(errDiagnosticCursor.Error())) {
			t.Fatalf("invalid or expired continuation response: %d %s", response.Code, response.Body.String())
		}
	}
}

func TestCloudLiveDiagnosticsProvenanceQueueBound(t *testing.T) {
	pod := EnginePod{UID: "fixture", IP: "127.0.0.1"}
	session := &engineSession{ctx: t.Context()}
	observer := &engineObserver{
		synchronized: true, pods: map[string]EnginePod{pod.UID: pod}, worker: &engineWorker{pod: pod, session: session},
	}
	// Hold the consumer so the unresolved queue is fully occupied, independent
	// of the host's HTTP scheduling speed.
	dispatch := &diagnosticDispatcher{
		observer: observer, session: session, queue: make(chan pendingDiagnosticActivity, diagnosticProvenanceQueue),
		seen: make(map[uint64][sha256.Size]byte),
	}
	for index := range diagnosticProvenanceQueue + 10 {
		item := diagnosticTestActivity(jvmOne, strconv.Itoa(index+1), "unknown")
		frame := applicationclient.ActivityFrame{Event: "activity", ID: item.Cursor, Data: []byte(mustDiagnosticJSON(item))}
		if !dispatch.offer(frame) {
			t.Fatal("a full provenance queue interrupted the engine reader")
		}
	}
	if len(dispatch.queue) != diagnosticProvenanceQueue {
		t.Fatal("pending unverified activity exceeded its queue limit")
	}
	for index := range diagnosticProvenanceQueue {
		if got := (<-dispatch.queue).item.Cursor; got != strconv.Itoa(index+1) {
			t.Fatalf("queue changed the order of pending frames at %s", got)
		}
	}
	if len(observer.diagnostics.windows) != 0 {
		t.Fatal("unresolved activity created application diagnostic state")
	}
}

func TestCloudLiveDiagnosticsIdleWindowsExpireWithoutDisruptingViewers(t *testing.T) {
	var diagnostics diagnosticState
	now := time.Now()
	idle := diagnostics.window("u1-sales", now)
	viewed := diagnostics.window("u1-support", now)
	_, _, _, unsubscribe := viewed.Subscribe()
	defer unsubscribe()
	if reopened := diagnostics.window("u1-sales", now.Add(diagnosticWindowIdle)); reopened.ID() == idle.ID() {
		t.Fatal("requesting an expired namespace reused its stale window")
	}
	if active := diagnostics.window("u1-support", now.Add(diagnosticWindowIdle)); active.ID() != viewed.ID() {
		t.Fatal("idle retention expired a window with a subscriber")
	}
}
