package cloudbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

const drainConsoleRoot = "/_loomspan/observability/v1"

func drainRow(namespace, version, generation string, drained bool) string {
	return fmt.Sprintf(`[{"namespace":%q,"publicationVersion":%q,"generationId":%q,
		"tracePersistencePolicy":"ALWAYS","missionTimeout":"60s","priorGenerationsDrained":%t}]`, namespace, version, generation, drained)
}

type drainReply struct {
	instance, header, rows string
	status                 int
	started, release       chan struct{}
	witness                string
	activityTail           string
}

func newDrainPeer(t *testing.T, backend *Backend, reply *atomic.Pointer[drainReply], probes *atomic.Int32,
	streams chan<- chan struct{}, rejectProbe *atomic.Bool) *applicationclient.Client {
	t.Helper()
	tls := makeStageTLS(t)
	address := tls.peer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
			t.Error("drain probe did not authenticate")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		current := reply.Load()
		w.Header().Set(applicationclient.InstanceIDHeader, current.header)
		switch r.URL.Path {
		case drainConsoleRoot + "/instance":
			probes.Add(1)
			if rejectProbe.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if current.started != nil {
				close(current.started)
				if !waitSignal(r.Context(), current.release) {
					return
				}
			}
			if current.status != 0 {
				w.WriteHeader(current.status)
				return
			}
			if probe := r.Header.Get(applicationclient.DeletionProbeHeader); probe != "" {
				if current.witness == "" {
					w.Header().Set(applicationclient.DeletionReadyHeader, probe)
				} else if current.witness != "absent" {
					w.Header().Set(applicationclient.DeletionReadyHeader, current.witness)
				}
				if current.activityTail == "" {
					w.Header().Set(applicationclient.DeletionActivityTailHeader, "73")
				} else if current.activityTail != "absent" {
					w.Header().Set(applicationclient.DeletionActivityTailHeader, current.activityTail)
				}
			}
			writeInstance(w, backend.proxy.expectedVersion, current.instance, current.rows)
		case drainConsoleRoot + "/active-executions":
			fmt.Fprint(w, `{"items":[],"resumeCursor":"0"}`)
		case drainConsoleRoot + "/activity":
			writeHandshake(w, current.instance, "0")
			closed := make(chan struct{})
			if streams != nil {
				select {
				case streams <- closed:
				case <-r.Context().Done():
					return
				}
			}
			waitSignal(r.Context(), closed)
		default:
			t.Errorf("unexpected drain request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	return tls.client(t, address, backend.proxy.expectedVersion)
}

func drainTarget(t *testing.T, backend *Backend, identity EngineIdentity) EngineTarget {
	t.Helper()
	var target EngineTarget
	eventually(t, "requested authenticated writer", func() bool {
		var eligible bool
		target, eligible = backend.PlacementTarget()
		return eligible && target.Identity == identity
	})
	return target
}

func registerDrain(t *testing.T, ctx context.Context, backend *Backend, target EngineTarget, namespace, version string) *namespaceDrainGate {
	t.Helper()
	gate, ok := backend.beginNamespaceDrain(ctx, target, namespace, "aa3cb1ac-425a-417b-ac78-c206e0a3a9d6", version)
	if !ok {
		t.Fatal("register deletion drain")
	}
	t.Cleanup(gate.close)
	return gate
}

func startDrainObserver(t *testing.T, backend *Backend, peer *applicationclient.Client, source podSource) {
	t.Helper()
	setStageObserver(backend, peer, source)
	observer := &backend.proxy.observer
	observer.wait = func(ctx context.Context, _ time.Duration) bool { return waitFor(ctx, 10*time.Millisecond) }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		observer.run(ctx, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); awaitSignal(t, done) })
}

func takeDrainStream(t *testing.T, streams <-chan chan struct{}) chan struct{} {
	t.Helper()
	select {
	case stream := <-streams:
		return stream
	case <-time.After(5 * time.Second):
		t.Fatal("no authenticated observation stream")
		return nil
	}
}

func TestNamespaceDrainRequiresFreshMatchingSnapshotAfterReconnect(t *testing.T) {
	backend := New()
	backend.proxy.expectedVersion = "drain-fixture"
	var reply atomic.Pointer[drainReply]
	var probes atomic.Int32
	var unavailable atomic.Bool
	const version, generation = "empty-version", "empty-generation"
	row := func(wire string) { reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: wire}) }
	row(drainRow("sales", version, generation, true))
	streams := make(chan chan struct{}, 6)
	peer := newDrainPeer(t, backend, &reply, &probes, streams, &unavailable)
	pod := publicationPod("drain-original", false)
	startDrainObserver(t, backend, peer, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	})
	firstStream := takeDrainStream(t, streams)
	target := drainTarget(t, backend, EngineIdentity{PodUID: pod.UID, InstanceID: jvmOne})
	gate := registerDrain(t, t.Context(), backend, target, "sales", version)
	before := probes.Load()
	if got := gate.check(t.Context()).result; got != namespaceDrainPending || probes.Load() != before {
		t.Fatalf("unattempted version used a cached truth or started a probe: %v", got)
	}
	if !gate.claimEmptyPublication(target) || gate.claimEmptyPublication(target) {
		t.Fatal("dispatch can be claimed more than once")
	}
	unsent := registerDrain(t, t.Context(), backend, target, "sales", "unsent-version")
	if !unsent.claimEmptyPublication(target) {
		t.Fatal("could not claim the initial dispatch that will fail before handoff")
	}
	unsent.publicationUnsent(target)
	if unsent.claimEmptyPublication(target) {
		t.Fatal("retry used the same session after a failed connection")
	}
	row(drainRow("sales", version, generation, false))
	if got := gate.check(t.Context()).result; got != namespaceDrainPending || gate.generation != generation || probes.Load() != before+1 {
		t.Fatalf("first matching false failed to bind with a fresh request: %v, %s", got, gate.generation)
	}
	for _, wire := range []string{
		"[]", drainRow("other", version, generation, true), drainRow("sales", "other-version", generation, true),
		drainRow("sales", version, "other-generation", true),
	} {
		row(wire)
		if got := gate.check(t.Context()).result; got != namespaceDrainPending || gate.generation != generation {
			t.Fatalf("nonmatching compatible snapshot %s cleared or rebound gate: %v", wire, got)
		}
	}
	for _, witness := range []string{"absent", "sales 32a83995-6705-466c-81c8-9512bf0aa796 empty-version"} {
		reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: drainRow("sales", version, generation, true), witness: witness})
		if got := gate.check(t.Context()).result; got != namespaceDrainPending {
			t.Fatalf("invalid wrapper witness %q cleared gate: %v", witness, got)
		}
	}
	for _, tail := range []string{"absent", "-1", "073", "18446744073709551616"} {
		reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: drainRow("sales", version, generation, true), activityTail: tail})
		if got := gate.check(t.Context()); got.result != namespaceDrainPending {
			t.Fatalf("invalid activity tail %q cleared gate: %v", tail, got)
		}
	}
	unavailable.Store(true)
	if got := gate.check(t.Context()).result; got != namespaceDrainPending {
		t.Fatalf("unavailable refresh cleared the gate: %v", got)
	}
	close(firstStream)
	eventually(t, "a disconnected producer snapshot", func() bool { return backend.EngineObservations().Current == nil })
	if got := gate.check(t.Context()).result; got != namespaceDrainPending {
		t.Fatalf("disconnected snapshot cleared the gate: %v", got)
	}
	row(drainRow("sales", version, generation, true))
	unavailable.Store(false)
	takeDrainStream(t, streams)
	current := drainTarget(t, backend, target.Identity)
	before = probes.Load()
	fresh := gate.check(t.Context())
	if current.session == target.session || fresh.result != namespaceDrainMatched || fresh.activityTail != 73 || probes.Load() != before+1 {
		t.Fatal("same writer did not clear the exact bound generation with a fresh reconnect probe")
	}
	if gate.claimEmptyPublication(current) || !unsent.claimEmptyPublication(current) || unsent.claimEmptyPublication(current) {
		t.Fatal("only the unsent exchange should be able to dispatch on a new same-writer session")
	}
}

func TestNamespaceDrainMalformedOrWrongAuthenticationCannotClear(t *testing.T) {
	const version, generation = "empty-version", "empty-generation"
	good := drainRow("sales", version, generation, true)
	for _, tc := range []struct {
		name string
		spec drainReply
	}{
		{"empty version", drainReply{rows: drainRow("sales", "", generation, true)}},
		{"empty generation", drainReply{rows: drainRow("sales", version, "", true)}},
		{"missing boolean", drainReply{rows: strings.Replace(good, `,"priorGenerationsDrained":true`, "", 1)}},
		{"null boolean", drainReply{rows: strings.Replace(good, `:true`, `:null`, 1)}},
		{"string boolean", drainReply{rows: strings.Replace(good, `:true`, `:"true"`, 1)}},
		{"authentication", drainReply{rows: good, status: http.StatusForbidden}},
		{"header body mismatch", drainReply{header: jvmTwo, rows: good}},
		{"different JVM", drainReply{instance: jvmTwo, header: jvmTwo, rows: good}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := New()
			backend.proxy.expectedVersion = "drain-fixture"
			var reply atomic.Pointer[drainReply]
			var probes atomic.Int32
			var unavailable atomic.Bool
			reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: good})
			peer := newDrainPeer(t, backend, &reply, &probes, nil, &unavailable)
			pod := publicationPod("drain-original", false)
			startDrainObserver(t, backend, peer, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
				update(map[string]EnginePod{pod.UID: pod}, true)
				<-ctx.Done()
			})
			target := drainTarget(t, backend, EngineIdentity{PodUID: pod.UID, InstanceID: jvmOne})
			gate := registerDrain(t, t.Context(), backend, target, "sales", version)
			if !gate.claimEmptyPublication(target) {
				t.Fatal("dispatch claim failed")
			}
			if tc.spec.instance == "" {
				tc.spec.instance = jvmOne
			}
			if tc.spec.header == "" {
				tc.spec.header = jvmOne
			}
			reply.Store(&tc.spec)
			if got := gate.check(t.Context()).result; got != namespaceDrainPending || gate.generation != "" {
				t.Fatalf("untrusted observation cleared or bound the gate: %v, %q", got, gate.generation)
			}
		})
	}
}

func TestNamespaceDrainRejectsRefreshAcrossWatchGapOrSessionReplacement(t *testing.T) {
	for _, gap := range []bool{true, false} {
		t.Run(fmt.Sprintf("watch-gap-%t", gap), func(t *testing.T) {
			backend := New()
			backend.proxy.expectedVersion = "drain-fixture"
			const version = "empty"
			started, release := make(chan struct{}), make(chan struct{})
			var reply atomic.Pointer[drainReply]
			var probes atomic.Int32
			var unavailable atomic.Bool
			reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: drainRow("sales", version, "g1", true)})
			streams := make(chan chan struct{}, 4)
			peer := newDrainPeer(t, backend, &reply, &probes, streams, &unavailable)
			pod := publicationPod("drain-original", false)
			pods := map[string]EnginePod{pod.UID: pod}
			startDrainObserver(t, backend, peer, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
				update(pods, true)
				<-ctx.Done()
			})
			stream := takeDrainStream(t, streams)
			target := drainTarget(t, backend, EngineIdentity{PodUID: pod.UID, InstanceID: jvmOne})
			gate := registerDrain(t, t.Context(), backend, target, "sales", version)
			if !gate.claimEmptyPublication(target) {
				t.Fatal("dispatch claim failed")
			}
			generation := drainRow("sales", version, "g1", true)
			reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: generation, started: started, release: release})
			result := make(chan namespaceDrainResult, 1)
			go func() { result <- gate.check(t.Context()).result }()
			awaitSignal(t, started)
			reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: generation})
			observer := &backend.proxy.observer
			if gap {
				observer.updatePods(t.Context(), slog.Default(), nil, false)
				observer.updatePods(t.Context(), slog.Default(), pods, true)
			} else {
				close(stream)
				takeDrainStream(t, streams)
			}
			close(release)
			select {
			case got := <-result:
				if got != namespaceDrainPending || gate.generation != "" {
					t.Fatalf("refresh crossed an authority discontinuity: %v, %q", got, gate.generation)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("old refresh did not stop")
			}
			if got := gate.check(t.Context()).result; got != namespaceDrainMatched {
				t.Fatalf("a subsequent authenticated refresh could not recover: %v", got)
			}
		})
	}
}

func drainPodDocument(uid, containerID string, terminating bool, current, last string) string {
	return strings.TrimSuffix(podJSON(uid, "True", terminating, "127.0.0.1"), "}}") +
		fmt.Sprintf(`,"containerStatuses":[{"name":%q,"containerID":%q,"state":%s,"lastState":%s}]}}`, engineName, containerID, current, last)
}

func drainTerminated(containerID, message, finished string) string {
	return fmt.Sprintf(`{"terminated":{"containerID":%q,"message":%q,"finishedAt":%q}}`, containerID, message, finished)
}

func waitDrainWatchEvent(t *testing.T, applied <-chan struct{}) {
	t.Helper()
	select {
	case <-applied:
	case <-time.After(5 * time.Second):
		t.Fatal("watch event was not applied by the observer")
	}
}

func TestNamespaceDrainKubernetesConfirmedExits(t *testing.T) {
	for _, scenario := range []string{"same pod restart", "restart relist", "replacement terminal delete", "replacement only", "stale first bind"} {
		t.Run(scenario, func(t *testing.T) {
			backend := New()
			backend.proxy.expectedVersion = "drain-fixture"
			var reply atomic.Pointer[drainReply]
			var probes atomic.Int32
			var unavailable atomic.Bool
			oldJVM, newJVM := jvmOne, jvmTwo
			if scenario == "stale first bind" {
				oldJVM, newJVM = jvmTwo, jvmOne
			}
			reply.Store(&drainReply{instance: oldJVM, header: oldJVM, rows: "[]"})
			peer := newDrainPeer(t, backend, &reply, &probes, nil, &unavailable)
			const oldUID, replacementUID = "writer-pod", "replacement-pod"
			const predecessorID, successorID = "containerd://first", "containerd://second"
			running := `{"running":{}}`
			oldPod := drainPodDocument(oldUID, predecessorID, false, running, "{}")
			var listedPod atomic.Pointer[string]
			listedPod.Store(&oldPod)
			events := make(chan string)
			applied := make(chan struct{}, 12)
			kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer fixture-token" || r.URL.Path != podCollection {
					t.Error("Kubernetes evidence lacked authenticated Pod authority")
				}
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Query().Get("watch") == "" {
					fmt.Fprintf(w, `{"kind":"PodList","metadata":{"resourceVersion":"drain-list"},"items":[%s]}`, *listedPod.Load())
					return
				}
				if r.URL.Query().Get("resourceVersion") != "drain-list" {
					t.Error("watch did not continue the authorized list")
				}
				w.(http.Flusher).Flush()
				for {
					select {
					case event := <-events:
						fmt.Fprintln(w, event)
						w.(http.Flusher).Flush()
					case <-r.Context().Done():
						return
					}
				}
			}))
			t.Cleanup(kube.Close)
			watcher := testPodWatcher(t, kube)
			startDrainObserver(t, backend, peer, func(ctx context.Context, logger *slog.Logger, update podUpdate) {
				watcher.run(ctx, logger, func(pods map[string]EnginePod, synchronized bool, exits ...engineExit) {
					update(pods, synchronized, exits...)
					applied <- struct{}{}
				})
			})
			send := func(kind, pod string) {
				t.Helper()
				sendPodEvent(t, events, kind, pod)
				waitDrainWatchEvent(t, applied)
			}
			waitDrainWatchEvent(t, applied)
			target := drainTarget(t, backend, EngineIdentity{PodUID: oldUID, InstanceID: oldJVM})
			if target.containerID != predecessorID {
				t.Fatal("fixture did not correlate its cached running container")
			}
			gate := registerDrain(t, t.Context(), backend, target, "sales", "empty")
			also := registerDrain(t, t.Context(), backend, target, "other", "also-empty")
			cancelCtx, cancel := context.WithCancel(t.Context())
			cancelled := registerDrain(t, cancelCtx, backend, target, "other", "cancelled-empty")
			cancel()
			observer := &backend.proxy.observer
			eventually(t, "cancelled gate unregistered", func() bool {
				observer.mu.Lock()
				defer observer.mu.Unlock()
				_, exists := observer.drainGates[cancelled]
				return !exists
			})
			matchMarker := "CRI prefix\n" + instanceMarker + oldJVM + "\n"
			var newGate *namespaceDrainGate
			switch scenario {
			case "same pod restart", "restart relist":
				reply.Store(&drainReply{instance: newJVM, header: newJVM, rows: "[]"})
				send("MODIFIED", drainPodDocument(oldUID, successorID, false, running, "{}"))
				newTarget := drainTarget(t, backend, EngineIdentity{PodUID: oldUID, InstanceID: newJVM})
				newGate = registerDrain(t, t.Context(), backend, newTarget, "sales", "another-empty")
			case "replacement terminal delete", "replacement only":
				send("MODIFIED", drainPodDocument(oldUID, predecessorID, true, running, "{}"))
				send("ADDED", drainPodDocument(replacementUID, successorID, false, running, "{}"))
				// The selection may reuse pod name, IP and the observed endpoint.
				assertNoDispatch(t, backend)
			case "stale first bind":
				// No prior Go binding existed. The cached predecessor ID had
				// been assigned to the new authenticated JVM on its first probe.
				stale := drainTerminated(predecessorID, "\n"+instanceMarker+newJVM+"\n", wireStamp)
				send("MODIFIED", drainPodDocument(oldUID, successorID, false, running, stale))
				drainTarget(t, backend, target.Identity)
			}
			before := probes.Load()
			if got := gate.check(t.Context()).result; got != namespaceDrainPending || probes.Load() != before {
				t.Fatalf("unconfirmed process exit unexpectedly qualified or probed: %v", got)
			}
			finishID := predecessorID
			if scenario == "stale first bind" {
				finishID = successorID
			}
			terminal := drainTerminated(finishID, matchMarker, wireStamp)
			switch scenario {
			case "same pod restart":
				send("MODIFIED", drainPodDocument(oldUID, successorID, false, running, terminal))
			case "restart relist":
				relisted := drainPodDocument(oldUID, successorID, false, running, terminal)
				listedPod.Store(&relisted)
				send("ERROR", `{"kind":"Status","code":410}`)
				waitDrainWatchEvent(t, applied)
			case "replacement terminal delete":
				send("DELETED", drainPodDocument(oldUID, finishID, true, terminal, "{}"))
				reply.Store(&drainReply{instance: newJVM, header: newJVM, rows: "[]"})
				// Change the replacement's running identity to force its own probe.
				send("MODIFIED", drainPodDocument(replacementUID, "containerd://replacement", false, running, "{}"))
				newTarget := drainTarget(t, backend, EngineIdentity{PodUID: replacementUID, InstanceID: newJVM})
				newGate = registerDrain(t, t.Context(), backend, newTarget, "sales", "another-empty")
			case "replacement only":
				reply.Store(&drainReply{instance: newJVM, header: newJVM, rows: "[]"})
				send("DELETED", drainPodDocument(oldUID, predecessorID, true, running, "{}"))
				drainTarget(t, backend, EngineIdentity{PodUID: replacementUID, InstanceID: newJVM})
				relisted := drainPodDocument(replacementUID, successorID, false, running, "{}")
				listedPod.Store(&relisted)
				send("ERROR", `{"kind":"Status","code":410}`)
				waitDrainWatchEvent(t, applied)
				if gate.check(t.Context()).result != namespaceDrainPending || also.check(t.Context()).result != namespaceDrainPending {
					t.Fatal("removal and a replacement-only relist supplied no positive exit evidence")
				}
				return
			case "stale first bind":
				send("MODIFIED", drainPodDocument(oldUID, finishID, false, terminal, "{}"))
			}
			// These are terminal facts already acquired from the synchronized
			// watch. Later loss of watch authority cannot revoke them.
			observer.updatePods(t.Context(), slog.Default(), nil, false)
			if got := gate.check(t.Context()).result; got != namespaceDrainWriterExited ||
				also.check(t.Context()).result != namespaceDrainWriterExited || cancelled.check(t.Context()).result != namespaceDrainPending {
				t.Fatalf("terminal evidence did not match exactly the active original writer gates: %v", got)
			}
			if newGate != nil && newGate.check(t.Context()).result != namespaceDrainPending {
				t.Fatal("one writer's exit cleared the successor's gate")
			}
		})
	}
}

func TestNamespaceDrainIgnoresWeakOrUnsynchronizedExitEvidence(t *testing.T) {
	backend := New()
	backend.proxy.expectedVersion = "drain-fixture"
	var reply atomic.Pointer[drainReply]
	var probes atomic.Int32
	var unavailable atomic.Bool
	reply.Store(&drainReply{instance: jvmOne, header: jvmOne, rows: "[]"})
	peer := newDrainPeer(t, backend, &reply, &probes, nil, &unavailable)
	pod := publicationPod("writer-pod", false)
	startDrainObserver(t, backend, peer, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	})
	target := drainTarget(t, backend, EngineIdentity{PodUID: pod.UID, InstanceID: jvmOne})
	gate := registerDrain(t, t.Context(), backend, target, "sales", "empty")
	marker := "\n" + instanceMarker + jvmOne + "\n"
	terminal := drainTerminated("containerd://writer", marker, wireStamp)
	document := func(uid, container, state, previous string) []engineExit {
		t.Helper()
		var item podDocument
		wire := strings.Replace(drainPodDocument(uid, "containerd://writer", true, state, previous),
			`"name":"execution-engine","containerID"`, fmt.Sprintf(`"name":%q,"containerID"`, container), 1)
		if err := json.Unmarshal([]byte(wire), &item); err != nil {
			t.Fatal(err)
		}
		if _, err := item.pod(); err != nil {
			t.Fatal(err)
		}
		return item.engineExits()
	}
	observer := &backend.proxy.observer
	for name, exits := range map[string][]engineExit{
		"wrong UID":        document("wrong", engineName, terminal, "{}"),
		"sidecar":          document("writer-pod", "sidecar", terminal, "{}"),
		"not terminated":   document("writer-pod", engineName, `{"running":{}}`, "{}"),
		"current and last": document("writer-pod", engineName, terminal, terminal),
		"conflicting state": document("writer-pod", engineName,
			strings.Replace(terminal, `{"terminated"`, `{"running":{},"terminated"`, 1), "{}"),
		"missing marker":    document("writer-pod", engineName, drainTerminated("containerd://writer", "", wireStamp), "{}"),
		"truncated marker":  document("writer-pod", engineName, drainTerminated("containerd://writer", strings.TrimSuffix(marker, "\n"), wireStamp), "{}"),
		"ambiguous marker":  document("writer-pod", engineName, drainTerminated("containerd://writer", marker+marker, wireStamp), "{}"),
		"forged prefix":     document("writer-pod", engineName, drainTerminated("containerd://writer", instanceMarker+jvmOne+"\n", wireStamp), "{}"),
		"invalid finish":    document("writer-pod", engineName, drainTerminated("containerd://writer", marker, "bad-time"), "{}"),
		"zero finish":       document("writer-pod", engineName, drainTerminated("containerd://writer", marker, "0001-01-01T00:00:00Z"), "{}"),
		"missing container": document("writer-pod", engineName, drainTerminated("", marker, wireStamp), "{}"),
	} {
		observer.updatePods(t.Context(), slog.New(slog.DiscardHandler), map[string]EnginePod{pod.UID: pod}, true, exits...)
		if got := gate.check(t.Context()).result; got != namespaceDrainPending {
			t.Fatalf("%s unexpectedly cleared the gate: %v", name, got)
		}
	}
	observer.updatePods(t.Context(), slog.Default(), nil, false, document("writer-pod", engineName, terminal, "{}")...)
	// A subsequent empty LIST cannot fill the lost watch interval.
	observer.updatePods(t.Context(), slog.Default(), nil, true)
	if got := gate.check(t.Context()).result; got != namespaceDrainPending {
		t.Fatalf("an unsynchronized report or empty relist cleared the gate: %v", got)
	}
}
