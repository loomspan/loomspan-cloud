package cloudbackend

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestStagePlacement(t *testing.T) {
	initialList, loseWatch := make(chan struct{}), make(chan struct{})
	events := make(chan string)
	var lists atomic.Int32
	kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("watch") != "true" {
			if lists.Add(1) == 1 && waitSignal(r.Context(), initialList) {
				fmt.Fprint(w, `{"kind":"PodList","metadata":{"resourceVersion":"1"},"items":[]}`)
			} else {
				<-r.Context().Done()
			}
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-loseWatch:
				return
			case event := <-events:
				fmt.Fprintln(w, event)
				w.(http.Flusher).Flush()
			}
		}
	}))
	t.Cleanup(kube.Close)
	watcher := testPodWatcher(t, kube)
	backend := New()
	firstCall, firstComplete := make(chan struct{}), make(chan struct{})
	nextSnapshot := make(chan struct{})
	finalCall, finalComplete := make(chan struct{}), make(chan struct{})
	var oldCalls, newCalls atomic.Int32
	transport := makeStageTLS(t)
	first := transport.peer(t, stageObservationPeer(backend, jvmOne, nil, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Errorf("read old Validate request: %v", err)
			return
		}
		oldCalls.Add(1)
		close(firstCall)
		if waitSignal(r.Context(), firstComplete) {
			fmt.Fprint(w, validEngineReport)
		}
	}))
	replacement := transport.peer(t, stageObservationPeer(backend, jvmTwo, nextSnapshot, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Errorf("read replacement Validate request: %v", err)
			return
		}
		if newCalls.Add(1) == 2 {
			close(finalCall)
			if !waitSignal(r.Context(), finalComplete) {
				return
			}
		}
		fmt.Fprint(w, validEngineReport)
	}))
	observer := &backend.proxy.observer
	observer.source, observer.wait = watcher.run, waitFor
	oldClient := transport.client(t, first, backend.proxy.expectedVersion)
	newClient := transport.client(t, replacement, backend.proxy.expectedVersion)
	observer.newClient = func(pod EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
		client := oldClient
		if pod.UID == "replacement" {
			client = newClient
		}
		return client, consoleKey(stageKey), nil
	}
	issuer := newRESTIssuer(t)
	state := routeRuntime(backend, issuer, immutableStageApplication{app: Application{Namespace: stageNamespace, State: ApplicationActive}})
	state.staging = newStagingOperations(t.Context(), makeMemoryStagingStore(), cloudconfig.DefaultMissionTimeoutPolicy(), emptyFixtureVariableNames, backend.publicationTarget, state.logger)
	t.Cleanup(state.staging.waitForShutdown)
	server := httptest.NewServer(backend.servingHandler())
	t.Cleanup(server.Close)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		observer.run(ctx, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); awaitSignal(t, done) })
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	upload := func(pack []byte) stageHTTPResult {
		return sendStage(server.Client(), stageRequest(t.Context(), stageURL(server.URL, stageNamespace), bearer, bytes.NewReader(pack)))
	}
	data := func(name string) []byte {
		return stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"asset", name})
	}
	queued := data("queued")
	initial := upload(queued).revision(t, "unavailable")
	close(initialList)
	eventually(t, "synchronized offline watch", func() bool { return backend.EngineObservations().WatchSynchronized })
	if offline := upload(queued).revision(t, "unavailable"); offline.RevisionID != initial.RevisionID {
		t.Fatal("offline same-byte retry replaced the original revision")
	}
	sendPodEvent(t, events, "ADDED", podJSON("old", "False", false, "127.0.0.1"))
	eventually(t, "authenticated old engine", func() bool { _, ok := backend.PlacementTarget(); return ok })
	out := make(chan stageHTTPResult, 1)
	go func() { out <- upload(queued) }()
	awaitSignal(t, firstCall)

	sendPodEvent(t, events, "MODIFIED", podJSON("old", "False", true, "127.0.0.1"))
	eventually(t, "sole terminating old engine", func() bool {
		_, ok, shuttingDown := backend.publicationTarget()
		return !ok && shuttingDown
	})
	term := upload(data("terminating")).revision(t, "unavailable")
	if !strings.Contains(term.Validation.Message, "shutting down") ||
		!strings.Contains(term.Validation.Message, "no validation request was sent") ||
		!strings.Contains(term.Validation.Message, "Submit a new request when the engine is available.") {
		t.Fatalf("terminating placement feedback = %s", term.Validation.Message)
	}
	sendPodEvent(t, events, "ADDED", podJSON("replacement", "False", false, "127.0.0.1"))
	eventually(t, "old and replacement remain visible", func() bool { return len(backend.EngineObservations().Pods) == 2 })
	overlapData := data("overlap")
	overlap := upload(overlapData).revision(t, "unavailable")
	pods := backend.EngineObservations().Pods
	if len(pods) != 2 || oldCalls.Load() != 1 || newCalls.Load() != 0 ||
		!strings.Contains(overlap.Validation.Message, "no validation request was sent") {
		t.Fatal("overlapping pods did not retain staged ZIP with zero new Validate dispatch")
	}
	close(firstComplete)
	if finished := (<-out).revision(t, "completed"); finished.RevisionID != initial.RevisionID {
		t.Fatal("admitted work did not survive termination or kept the wrong revision")
	}

	sendPodEvent(t, events, "DELETED", podJSON("old", "False", true, "127.0.0.1"))
	eventually(t, "only the replacement is listed", func() bool {
		pods := backend.EngineObservations().Pods
		return len(pods) == 1 && pods[0].UID == "replacement"
	})
	if beforeSnapshot := upload(overlapData).revision(t, "unavailable"); beforeSnapshot.RevisionID != overlap.RevisionID || newCalls.Load() != 0 {
		t.Fatal("replacement dispatched without its current authenticated snapshot")
	}
	close(nextSnapshot)
	eventually(t, "fresh non-Ready replacement with no namespaces", func() bool {
		target, ok := backend.PlacementTarget()
		return ok && target.Pod.UID == "replacement" && !target.Pod.Ready
	})
	if afterSnapshot := upload(overlapData).revision(t, "completed"); afterSnapshot.RevisionID != overlap.RevisionID || newCalls.Load() != 1 {
		t.Fatal("eligible replacement did not retry the original staged revision")
	}
	admitted := data("admitted before watch loss")
	go func() { out <- upload(admitted) }()
	awaitSignal(t, finalCall)
	close(loseWatch)
	eventually(t, "watch lost while replacement observation remains", func() bool {
		state := backend.EngineObservations()
		return !state.WatchSynchronized && state.Current != nil
	})
	upload(data("watch lost")).revision(t, "unavailable")
	if newCalls.Load() != 2 {
		t.Fatal("watch loss allowed new Java dispatch")
	}
	close(finalComplete)
	(<-out).revision(t, "completed")
}

func stageObservationPeer(backend *Backend, jvm string, snapshot <-chan struct{}, validate http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/v1/validate" {
			validate(w, r)
			return
		}
		if r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set(applicationclient.InstanceIDHeader, jvm)
		switch r.URL.Path {
		case "/_loomspan/observability/v1/instance":
			if snapshot == nil || waitSignal(r.Context(), snapshot) {
				writeInstance(w, backend.proxy.expectedVersion, jvm, "[]")
			}
		case "/_loomspan/observability/v1/active-executions":
			fmt.Fprint(w, `{"resumeCursor":"9"}`)
		case "/_loomspan/observability/v1/activity":
			writeHandshake(w, jvm, "9")
			<-r.Context().Done()
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}
