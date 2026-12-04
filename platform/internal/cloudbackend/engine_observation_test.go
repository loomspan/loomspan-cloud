package cloudbackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
)

const (
	jvmOne    = "11111111-1111-4111-8111-111111111111"
	jvmTwo    = "22222222-2222-4222-8222-222222222222"
	wireStamp = "2026-11-28T12:00:00Z"
)

func TestCloudActivityObserverProvenanceAndReconnect(t *testing.T) {
	backend := New()
	raw := diagnosticExecutionFixture(t)
	const root = "/_loomspan/observability/v1"
	var connects atomic.Int32
	var baseline atomic.Int64
	baseline.Store(9)
	var replacement, removed, moved atomic.Bool
	held, cancelled := make(chan struct{}), make(chan struct{})
	type engineFeed struct {
		after string
		items chan live.Activity
	}
	streams := make(chan engineFeed, 4)
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		instance := jvmOne
		if replacement.Load() {
			instance = jvmTwo
		}
		w.Header().Set(applicationclient.InstanceIDHeader, instance)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case root + "/instance":
			writeInstance(w, backend.proxy.expectedVersion, instance, "[]")
		case root + "/active-executions":
			fmt.Fprintf(w, `{"resumeCursor":%q}`, strconv.FormatInt(baseline.Load(), 10))
		case root + "/activity":
			after := r.URL.Query().Get("afterCursor")
			writeHandshake(w, instance, after)
			feed := engineFeed{after: after, items: make(chan live.Activity, 16)}
			streams <- feed
			for {
				select {
				case item, open := <-feed.items:
					if !open {
						return
					}
					writeDiagnosticEngineEvent(w, item)
				case <-r.Context().Done():
					return
				}
			}
		default:
			session := strings.TrimPrefix(r.URL.Path, root+"/active-executions/")
			namespace := "u1-sales"
			switch session {
			case "session-a1":
				if moved.Load() {
					namespace = "u1-support"
				} else if removed.Load() {
					w.WriteHeader(404)
					fmt.Fprint(w, `{"status":404,"code":"NOT_FOUND","message":"Not active."}`)
					return
				}
			case "session-b1":
				namespace = "u1-support"
			case "wrong-header":
				w.Header().Set(applicationclient.InstanceIDHeader, jvmTwo)
			case "held":
				close(held)
				<-r.Context().Done()
				close(cancelled)
				return
			default:
				w.WriteHeader(404)
				fmt.Fprint(w, `{"status":404,"code":"NOT_FOUND","message":"Not active."}`)
				return
			}
			w.Write(diagnosticFixtureRow(raw, namespace, session, "trace-"+session))
		}
	}))
	t.Cleanup(peer.Close)
	source := controlledStagePodSource()
	observeWithPeer(t, backend, source.run, peer.URL, &connects)
	source.update(t, true)
	nextStream := func(expected string) engineFeed {
		t.Helper()
		select {
		case feed := <-streams:
			if feed.after != expected {
				t.Fatalf("upstream request used position %s, want %s", feed.after, expected)
			}
			return feed
		case <-time.After(5 * time.Second):
			t.Fatal("engine stream did not open")
			return engineFeed{}
		}
	}
	diagnostics := &backend.proxy.observer.diagnostics
	a := diagnostics.window("u1-sales", time.Now())
	b := diagnostics.window("u1-support", time.Now())
	recent := func(window *live.Window) live.RecentResponse {
		items, domain := window.Recent(live.RecentRequest{})
		if domain != nil {
			t.Fatal(domain)
		}
		return items
	}
	first := nextStream("9")
	item := diagnosticTestActivity(jvmOne, "10", "session-a1")
	item.Details = json.RawMessage(`{"executingNamespace":"u1-support"}`)
	first.items <- item
	first.items <- diagnosticTestActivity(jvmOne, "11", "session-b1")
	first.items <- item
	first.items <- diagnosticTestActivity(jvmOne, "12", "unknown")
	first.items <- diagnosticTestActivity(jvmOne, "13", "wrong-header")
	spoofed := diagnosticTestActivity(jvmOne, "14", "session-a1")
	spoofed.TraceID = "some-other-trace"
	first.items <- spoofed
	eventually(t, "current attempt admits both verified roots", func() bool {
		return len(recent(a).Items) == 1 && len(recent(b).Items) == 1
	})
	removed.Store(true)
	terminal := diagnosticTestActivity(jvmOne, "15", "session-a1")
	terminal.Kind = live.KindTraceCompleted
	first.items <- terminal
	eventually(t, "verified root survives active registry removal", func() bool {
		return len(recent(a).Items) == 2
	})
	before := recent(a)
	if before.Items[0].Cursor == "10" || before.Items[0].InstanceID == jvmOne ||
		string(before.Items[0].Details) != string(item.Details) || before.Items[1].Kind != live.KindTraceCompleted {
		t.Fatal("scope projection leaked the engine position or changed activity contents")
	}
	first.items <- diagnosticTestActivity(jvmOne, "16", "held")
	awaitSignal(t, held)
	baseline.Store(90)
	moved.Store(true)
	close(first.items)
	awaitSignal(t, cancelled)
	second := nextStream("90")
	second.items <- diagnosticTestActivity(jvmOne, "91", "session-a1")
	eventually(t, "new attempt establishes ownership independently", func() bool {
		return len(recent(b).Items) == 2
	})
	after := recent(a)
	if len(after.Items) != 2 || before.ResumeCursor != after.ResumeCursor || len(after.Continuity.Gaps) != 1 ||
		after.Continuity.Gaps[0].AfterCursor != before.ResumeCursor || after.Continuity.Gaps[0].ResumedAt == nil ||
		recent(b).Items[1].SessionID != "session-a1" {
		t.Fatal("reconnect changed a foreign window or failed to retain the scoped gap")
	}
	source.update(t, false)
	eventually(t, "old observation retired", func() bool { return !a.Connection().Connected })
	replacement.Store(true)
	baseline.Store(100)
	source.update(t, true)
	third := nextStream("100")
	third.items <- diagnosticTestActivity(jvmTwo, "101", "session-b1")
	eventually(t, "replacement delivers from its current point", func() bool { return len(recent(b).Items) == 3 })
	if got := recent(a); len(got.Items) != 2 || len(got.Continuity.Gaps) != 2 || got.ResumeCursor != before.ResumeCursor {
		t.Fatal("engine replacement exposed a global cursor or reset app history")
	}
}

func TestCloudActivityObserverRetainedCompletion(t *testing.T) {
	const prefix = "/_loomspan/observability/v1"
	const namespace = "u1-sales"
	cached, fast := retainedTestID(101), retainedTestID(102)
	wrongSession, wrongTrace := retainedTestID(103), retainedTestID(104)
	wrongNamespace, missing := retainedTestID(105), retainedTestID(106)
	stale, held := retainedTestID(107), retainedTestID(108)
	ended, afterLoss := retainedTestID(109), retainedTestID(110)
	traceFor := func(session string) string { return strings.Replace(session, "-4000-", "-5000-", 1) }
	backend := New()
	observer := &backend.proxy.observer
	hints := make(chan retainedHint, 32)
	observer.retainedCompletion = func(hint retainedHint) { hints <- hint }
	window := observer.diagnostics.window(namespace, time.Now())
	raw := diagnosticExecutionFixture(t)
	var removed, catalogForEnded, catalogForInvalid atomic.Bool
	var connects atomic.Int32
	feeds := make(chan chan live.Activity, 4)
	holdEntered, holdExited := make(chan struct{}), make(chan struct{})
	responseTime := time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC)
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set(applicationclient.InstanceIDHeader, jvmOne)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case prefix + "/instance":
			writeInstance(w, backend.proxy.expectedVersion, jvmOne, "[]")
		case prefix + "/active-executions":
			fmt.Fprint(w, `{"resumeCursor":"9"}`)
		case prefix + "/activity":
			writeHandshake(w, jvmOne, r.URL.Query().Get("afterCursor"))
			feed := make(chan live.Activity, 16)
			feeds <- feed
			for {
				select {
				case item := <-feed:
					writeDiagnosticEngineEvent(w, item)
				case <-r.Context().Done():
					return
				}
			}
		case prefix + "/active-executions/" + cached:
			if !removed.Load() {
				w.Write(diagnosticFixtureRow(raw, namespace, cached, traceFor(cached)))
				return
			}
			fallthrough
		default:
			trace, catalog := strings.CutPrefix(r.URL.Path, prefix+"/traces/")
			if !catalog || trace == traceFor(missing) {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"status":404,"code":"NOT_FOUND","message":"No detail."}`)
				return
			}
			session := strings.Replace(trace, "-5000-", "-4000-", 1)
			entry := namespace
			switch trace {
			case traceFor(wrongSession):
				session = fast
			case traceFor(wrongTrace):
				trace = traceFor(fast)
			case traceFor(wrongNamespace):
				entry = "framework-only"
			case traceFor(stale):
				w.Header().Set(applicationclient.InstanceIDHeader, jvmTwo)
			case traceFor(held):
				close(holdEntered)
				<-r.Context().Done()
				close(holdExited)
			case traceFor(ended):
				catalogForEnded.Store(true)
			case "invalid-trace":
				catalogForInvalid.Store(true)
			}
			json.NewEncoder(w).Encode(observability.Trace{
				TraceID: trace, SessionID: session, EntryNamespace: entry, EntrySkill: entry + ":echo",
				GenerationID: "generation", NamespaceGenerationIDs: map[string]string{entry: "generation"},
				PersistencePolicy: "ALWAYS", Outcome: "SUCCEEDED", FinalizedAt: responseTime, ApplicationTraceExpiresAt: responseTime.Add(time.Hour),
			})
		}
	}))
	t.Cleanup(peer.Close)
	source := controlledStagePodSource()
	observeWithPeer(t, backend, source.run, peer.URL, &connects)
	source.update(t, true)
	nextFeed := func() chan live.Activity {
		t.Helper()
		select {
		case feed := <-feeds:
			return feed
		case <-time.After(5 * time.Second):
			t.Fatal("engine completion stream did not open")
			return nil
		}
	}
	wantHint := func(session string) {
		t.Helper()
		select {
		case got := <-hints:
			if got != (retainedHint{namespace, session, traceFor(session)}) {
				t.Fatalf("retained hint = %+v, want verified root %s", got, session)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no retained hint for %s", session)
		}
	}
	send := func(feed chan<- live.Activity, cursor, session string, kind live.ActivityKind) {
		t.Helper()
		item := diagnosticTestActivity(jvmOne, cursor, session)
		item.TraceID, item.Kind = traceFor(session), kind
		item.Details = json.RawMessage(`{"executingNamespace":"u1-support"}`)
		feed <- item
	}
	first := nextFeed()
	initial := diagnosticTestActivity(jvmOne, "10", cached)
	initial.TraceID = traceFor(cached)
	first <- initial
	eventually(t, "active detail establishes live ownership before terminal delivery", func() bool {
		result, domain := window.Recent(live.RecentRequest{})
		return domain == nil && len(result.Items) == 1
	})
	removed.Store(true)
	send(first, "11", cached, live.KindTraceCompleted)
	wantHint(cached)
	for i, session := range []string{wrongSession, wrongTrace, wrongNamespace, missing, stale, ended, "invalid-trace", fast} {
		kind := live.KindTraceCompleted
		if session == ended {
			kind = live.KindExecutionObservationEnded
		}
		send(first, strconv.Itoa(12+i), session, kind)
	}
	wantHint(fast)
	recent, domain := window.Recent(live.RecentRequest{})
	if domain != nil || len(recent.Items) != 2 || recent.Items[1].SessionID != cached ||
		catalogForEnded.Load() || catalogForInvalid.Load() {
		t.Fatal("terminal-only catalog evidence changed live visibility or caused invalid catalog lookups")
	}
	send(first, "20", held, live.KindTraceCompleted)
	awaitSignal(t, holdEntered)
	source.update(t, false)
	awaitSignal(t, holdExited)
	source.update(t, true)
	send(nextFeed(), "21", afterLoss, live.KindTraceCompleted)
	wantHint(afterLoss)
	select {
	case unexpected := <-hints:
		t.Fatalf("unexpected duplicate or unverified hint: %+v", unexpected)
	default:
	}
}

func TestEngineDispatchPausesDuringWatchLoss(t *testing.T) {
	listAgain := make(chan struct{})
	acceptWatch := make(chan struct{})
	finishWatch := make(chan struct{})
	events := make(chan string)
	var listCalls, watchCalls atomic.Int32
	kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("watch") != "true" {
			switch listCalls.Add(1) {
			case 1:
				fmt.Fprintf(w, `{"kind":"PodList","metadata":{"resourceVersion":"1"},"items":[%s]}`, podJSON("pod-one", "False", false, "127.0.0.1"))
			default:
				if waitSignal(r.Context(), listAgain) {
					fmt.Fprintf(w, `{"kind":"PodList","metadata":{"resourceVersion":"2"},"items":[%s]}`, podJSON("pod-one", "True", true, "127.0.0.1"))
				}
			}
			return
		}
		if watchCalls.Add(1) == 1 {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			waitSignal(r.Context(), finishWatch)
			return
		}
		if !waitSignal(r.Context(), acceptWatch) {
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case event := <-events:
				fmt.Fprintln(w, event)
				w.(http.Flusher).Flush()
			}
		}
	}))
	t.Cleanup(kube.Close)
	watcher := testPodWatcher(t, kube)

	finishHandshake := make(chan struct{})
	finishWork := make(chan struct{})
	workStarted := make(chan struct{})
	secondSnapshot := make(chan struct{})
	streamEnded := make(chan struct{}, 1)
	var connects, mutations atomic.Int32
	backend := New()
	root := "/_loomspan/observability/v1"
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			mutations.Add(1)
		}
		if r.Header.Get(applicationclient.APIKeyHeader) != "test-engine-console-key-0123456789" {
			http.Error(w, "key required", http.StatusUnauthorized)
			return
		}
		jvm := jvmOne
		if connects.Load() > 1 {
			jvm = jvmTwo
		}
		w.Header().Set(applicationclient.InstanceIDHeader, jvm)
		switch r.URL.Path {
		case root + "/instance":
			if jvm == jvmTwo && !waitSignal(r.Context(), secondSnapshot) {
				return
			}
			namespaces := "[]"
			if jvm == jvmTwo {
				namespaces = rowJSON("p2")
			}
			writeInstance(w, backend.proxy.expectedVersion, jvm, namespaces)
		case root + "/active-executions":
			fmt.Fprint(w, `{"resumeCursor":"9"}`)
		case root + "/activity":
			if jvm == jvmOne && !waitSignal(r.Context(), finishHandshake) {
				return
			}
			writeHandshake(w, jvm, "9")
			<-r.Context().Done()
			select {
			case streamEnded <- struct{}{}:
			default:
			}
		case "/admitted":
			close(workStarted)
			if waitSignal(r.Context(), finishWork) {
				fmt.Fprint(w, `{"finished":true}`)
			}
		default:
			t.Errorf("unexpected engine endpoint: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(peer.Close)
	observeWithPeer(t, backend, watcher.run, peer.URL, &connects)

	eventually(t, "authenticated placement before SSE handshake", func() bool {
		_, ok := backend.PlacementTarget()
		return ok
	})
	target, _ := backend.PlacementTarget()
	if target.Identity != (EngineIdentity{PodUID: "pod-one", InstanceID: jvmOne}) || target.Pod.Ready || target.Pod.Terminating {
		t.Fatal("unexpected initial dispatch target")
	}
	if _, ok := backend.InvokeTarget("sales"); ok {
		t.Fatal("an unready and empty engine admitted Invoke")
	}
	close(finishHandshake)
	work := make(chan error, 1)
	go func() {
		body, _, err := target.Client.Get(t.Context(), peer.URL+"/admitted", 1024, target.Credential)
		if err == nil && string(body) != `{"finished":true}` {
			err = fmt.Errorf("admitted request returned unexpected response")
		}
		work <- err
	}()
	awaitSignal(t, workStarted)
	close(finishWatch)
	eventually(t, "watch loss with Console still connected", func() bool {
		state := backend.EngineObservations()
		return !state.WatchSynchronized && state.Current != nil && state.Current.Connected
	})
	assertNoDispatch(t, backend)
	close(finishWork)
	select {
	case err := <-work:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watch loss delayed previously admitted work")
	}
	close(listAgain)
	eventually(t, "watch request following relist", func() bool { return watchCalls.Load() == 2 })
	assertNoDispatch(t, backend)
	close(acceptWatch)
	eventually(t, "authoritative terminating Pod known", func() bool {
		state := backend.EngineObservations()
		return state.WatchSynchronized && len(state.Pods) == 1 && state.Pods[0].Terminating
	})
	assertNoDispatch(t, backend)
	sendPodEvent(t, events, "ADDED", podJSON("pod-two", "True", false, "127.0.0.1"))
	eventually(t, "overlapping UIDs, same name and address", func() bool { return len(backend.EngineObservations().Pods) == 2 })
	assertNoDispatch(t, backend)
	select {
	case <-streamEnded:
		t.Fatal("watch loss or overlapping replacement canceled the old Console stream")
	default:
	}
	sendPodEvent(t, events, "DELETED", podJSON("pod-one", "True", true, "127.0.0.1"))
	eventually(t, "replacement connection before its own snapshot", func() bool { return connects.Load() == 2 })
	assertNoDispatch(t, backend)
	close(secondSnapshot)
	eventually(t, "replacement becomes eligible for sales", func() bool {
		next, ok := backend.InvokeTarget("sales")
		return ok && next.Identity == (EngineIdentity{PodUID: "pod-two", InstanceID: jvmTwo})
	})
	if _, err := backend.RefreshEngine(t.Context(), target.Identity); !errors.Is(err, ErrEngineObservationUnavailable) {
		t.Fatalf("confirmation crossed Pod identity: %v", err)
	}
	if _, ok := backend.InvokeTarget("other"); ok || mutations.Load() != 0 {
		t.Fatal("unexpected namespace or mutation")
	}
}

func TestEngineObservationReconnectAndRefresh(t *testing.T) {
	pod := EnginePod{Namespace: engineNamespace, Name: engineName, UID: "pod-one", IP: "127.0.0.1", Ready: true}
	backend := New()
	root := "/_loomspan/observability/v1"
	hangRefresh, refreshStarted := make(chan struct{}), make(chan struct{})
	endFirst, endSecond := make(chan struct{}), make(chan struct{})
	secondSnapshot, thirdSnapshot := make(chan struct{}), make(chan struct{})
	handshakes := make(chan string, 3)
	var connects, probes, mutations atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			mutations.Add(1)
		}
		connection := connects.Load()
		jvm := jvmOne
		if connection >= 3 {
			jvm = jvmTwo
		}
		w.Header().Set(applicationclient.InstanceIDHeader, jvm)
		switch r.URL.Path {
		case root + "/instance":
			namespaces := rowJSON("p1")
			switch n := probes.Add(1); n {
			case 2:
				namespaces = strings.Replace(rowJSON("p2"), "60s", "70.125s", 1)
			case 3:
				close(refreshStarted)
				if !waitSignal(r.Context(), hangRefresh) {
					return
				}
				namespaces = rowJSON("stale")
			case 4:
				if !waitSignal(r.Context(), secondSnapshot) {
					return
				}
				namespaces = rowJSON("p3")
			case 6:
				if !waitSignal(r.Context(), thirdSnapshot) {
					return
				}
				namespaces = "[]"
			case 7:
				namespaces = "[]"
			case 8:
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			writeInstance(w, backend.proxy.expectedVersion, jvm, namespaces)
		case root + "/active-executions":
			if r.URL.Query().Get("pageSize") != "1" {
				t.Error("unbounded active execution baseline")
			}
			fmt.Fprintf(w, `{"resumeCursor":"%d"}`, connection)
		case root + "/activity":
			cursor := fmt.Sprint(connection)
			if r.URL.Query().Get("afterCursor") != cursor {
				t.Error("stale stream cursor")
			}
			writeHandshake(w, jvm, cursor)
			handshakes <- cursor
			switch connection {
			case 1:
				waitSignal(r.Context(), endFirst)
			case 2:
				waitSignal(r.Context(), endSecond)
			default:
				<-r.Context().Done()
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(peer.Close)
	observeWithPeer(t, backend, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	}, peer.URL, &connects)

	awaitCursor := func(want string) {
		t.Helper()
		select {
		case got := <-handshakes:
			if got != want {
				t.Fatalf("activity cursor = %s, want %s", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no activity handshake")
		}
	}
	awaitCursor("1")
	target, ok := backend.InvokeTarget("sales")
	if !ok {
		t.Fatal("initial namespace absent")
	}
	updated := backend.freshNamespacePublication(t.Context(), "sales")
	if updated == nil || *updated.PublicationVersion != "p2" || updated.GenerationID != "generation-p2" ||
		updated.MissionTimeout != "70.125s" {
		t.Fatalf("fresh status did not supply the same-generation timeout and publication: %+v", updated)
	}
	*updated.PublicationVersion = "caller mutation"
	if got := backend.EngineObservations().Current.Instance.Namespaces[0]; *got.PublicationVersion != "p2" || got.TracePersistencePolicy != "ONERROR" {
		t.Fatal("caller changed the live snapshot")
	}
	pending := make(chan *applicationclient.NamespacePublication, 1)
	go func() {
		pending <- backend.freshNamespacePublication(t.Context(), "sales")
	}()
	awaitSignal(t, refreshStarted)
	close(endFirst)
	eventually(t, "disconnected observation before fresh snapshot", func() bool {
		state := backend.EngineObservations()
		return connects.Load() == 2 && state.Current == nil && state.LastDisconnected != nil && !state.LastDisconnected.Connected
	})
	assertNoDispatch(t, backend)
	if row := backend.freshNamespacePublication(t.Context(), "sales"); row != nil {
		t.Fatal("disconnected status used a cached timeout")
	}
	close(hangRefresh)
	select {
	case stale := <-pending:
		if stale != nil {
			t.Fatalf("stale pending request returned %+v", stale)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stale refresh was not canceled")
	}
	close(secondSnapshot)
	awaitCursor("2")
	if refreshed, ok := backend.InvokeTarget("sales"); !ok || refreshed.Identity != target.Identity || refreshed.Client == target.Client {
		t.Fatal("same JVM fresh snapshot did not restore namespace eligibility")
	}
	if same, err := backend.RefreshEngine(t.Context(), target.Identity); err != nil || same.InstanceID != jvmOne {
		t.Fatal("a fresh request could not confirm the same Pod/JVM after reconnecting")
	}
	close(endSecond)
	eventually(t, "same UID reconnect waits for snapshot", func() bool { return connects.Load() == 3 })
	assertNoDispatch(t, backend)
	close(thirdSnapshot)
	awaitCursor("3")
	if fresh, ok := backend.PlacementTarget(); !ok || fresh.Identity != (EngineIdentity{PodUID: pod.UID, InstanceID: jvmTwo}) || mutations.Load() != 0 {
		t.Fatal("restarted JVM failed to authenticate without mutation")
	}
	if _, ok := backend.InvokeTarget("sales"); ok {
		t.Fatal("old namespace leaked across JVM identity")
	}
	if row := backend.freshNamespacePublication(t.Context(), "sales"); row != nil {
		t.Fatal("a fresh snapshot missing the namespace yielded a timeout")
	}
	if row := backend.freshNamespacePublication(t.Context(), "sales"); row != nil {
		t.Fatal("a failed fresh probe yielded a timeout")
	}
	if _, err := backend.RefreshEngine(t.Context(), target.Identity); !errors.Is(err, ErrEngineObservationUnavailable) {
		t.Fatal("refresh changed the expected JVM identity")
	}
}

func TestEngineDispatchEligibility(t *testing.T) {
	pod := EnginePod{Namespace: engineNamespace, Name: engineName, UID: "pod", IP: "127.0.0.1", Ready: true}
	for _, tc := range []struct {
		name          string
		namespaces    []string
		pods          []EnginePod
		synced        bool
		place, invoke bool
	}{
		{"select the literal namespace", []string{"sales"}, []EnginePod{pod}, true, true, true},
		{"namespace is absent", []string{"sales-archive"}, []EnginePod{pod}, true, true, false},
		{"empty ready engine", nil, []EnginePod{pod}, true, true, false},
		{"unknown readiness", []string{"sales"}, []EnginePod{{Namespace: engineNamespace, Name: engineName, UID: "pod", IP: "127.0.0.1"}}, true, true, false},
		{"terminating", []string{"sales"}, []EnginePod{{Namespace: engineNamespace, Name: engineName, UID: "pod", IP: "127.0.0.1", Ready: true, Terminating: true}}, true, false, false},
		{"address changed", []string{"sales"}, []EnginePod{{Namespace: engineNamespace, Name: engineName, UID: "pod", IP: "127.0.0.2", Ready: true}}, true, false, false},
		{"pending Pod also counts", []string{"sales"}, []EnginePod{pod, {Namespace: engineNamespace, Name: "pending", UID: "second"}}, true, false, false},
		{"unsynchronized", []string{"sales"}, []EnginePod{pod}, false, false, false},
		{"no Pod", []string{"sales"}, nil, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := New()
			observer := &backend.proxy.observer
			observer.synchronized = tc.synced
			observer.pods = make(map[string]EnginePod)
			for _, candidate := range tc.pods {
				observer.pods[candidate.UID] = candidate
			}
			instance := applicationclient.Instance{InstanceID: jvmOne}
			for _, name := range tc.namespaces {
				instance.Namespaces = append(instance.Namespaces, applicationclient.NamespacePublication{Namespace: name})
			}
			observer.worker = &engineWorker{pod: pod, session: &engineSession{ctx: t.Context(), snapshot: instance}}
			if got, ok := backend.PlacementTarget(); ok != tc.place || ok && got.Identity.PodUID != pod.UID {
				t.Fatalf("placement %v, want %v", ok, tc.place)
			}
			if _, ok := backend.InvokeTarget("sales"); ok != tc.invoke {
				t.Fatalf("Invoke %v, want %v", ok, tc.invoke)
			}
		})
	}
}

func TestEngineObservationDifferentJVMRevokesSessionAcrossWatchChanges(t *testing.T) {
	t.Run("watch_gap", func(t *testing.T) { checkReplacedPeerDuringProbe(t, true) })
	t.Run("overlapping_address", func(t *testing.T) { checkReplacedPeerDuringProbe(t, false) })
}

func TestEngineDispatchRevokedOnCurrentContainerTermination(t *testing.T) {
	backend := New()
	observer := &backend.proxy.observer
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pod := publicationPod("engine", false)
	observer.synchronized = true
	observer.pods = map[string]EnginePod{pod.UID: pod}
	observer.worker = &engineWorker{pod: pod, cancel: cancel, session: &engineSession{
		ctx: ctx, snapshot: applicationclient.Instance{InstanceID: jvmOne},
	}}
	if _, ok := backend.PlacementTarget(); !ok {
		t.Fatal("initial engine is ineligible")
	}
	// Kubernetes can report current termination before supplying a container ID.
	pod.containerTerminated = true
	observer.updatePods(ctx, slog.Default(), map[string]EnginePod{pod.UID: pod}, true)
	if _, ok := backend.PlacementTarget(); ok || observer.worker != nil || ctx.Err() == nil {
		t.Fatal("the terminated engine remained eligible")
	}
}

func checkReplacedPeerDuringProbe(t *testing.T, gap bool) {
	t.Helper()
	backend := New()
	probeStarted, finishProbe := make(chan struct{}), make(chan struct{})
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(probeStarted)
		if waitSignal(r.Context(), finishProbe) {
			w.Header().Set(applicationclient.InstanceIDHeader, jvmTwo)
			writeInstance(w, backend.proxy.expectedVersion, jvmTwo, "[]")
		}
	}))
	defer peer.Close()
	address, err := applicationclient.NormalizeAddress(peer.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := applicationclient.New(address, applicationclient.NetworkPolicy{
		ConnectTimeout: time.Second, ResponseHeaderTimeout: 5 * time.Second, RequestTimeout: 5 * time.Second,
	}, backend.proxy.expectedVersion)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pod := EnginePod{Namespace: engineNamespace, Name: engineName, UID: "original", IP: "127.0.0.1"}
	pods := map[string]EnginePod{pod.UID: pod}
	observer := &backend.proxy.observer
	observer.synchronized, observer.pods = true, pods
	observer.worker = &engineWorker{pod: pod, cancel: cancel, session: &engineSession{
		ctx: ctx, cancel: cancel, client: client, refresh: make(chan struct{}, 1),
		credential: consoleKey("test-engine-console-key-0123456789"),
		snapshot:   applicationclient.Instance{InstanceID: jvmOne},
	}}
	identity := EngineIdentity{pod.UID, jvmOne}
	finished := make(chan error, 1)
	go func() {
		_, err := backend.RefreshEngine(t.Context(), identity)
		finished <- err
	}()
	awaitSignal(t, probeStarted)
	if gap {
		observer.updatePods(ctx, slog.Default(), nil, false)
	} else {
		replacement := pod
		replacement.UID = "replacement"
		observer.updatePods(ctx, slog.Default(), map[string]EnginePod{pod.UID: pod, replacement.UID: replacement}, true)
	}
	observer.updatePods(ctx, slog.Default(), pods, true)
	close(finishProbe)
	if err := <-finished; !errors.Is(err, ErrEngineObservationUnavailable) {
		t.Fatalf("different JVM refresh = %v", err)
	}
	if _, eligible := backend.PlacementTarget(); eligible {
		t.Fatal("the old session remained eligible after a different JVM responded")
	}
}

func TestEngineObservationRevokesOnCursorInstanceChange(t *testing.T) {
	pod := EnginePod{Namespace: engineNamespace, Name: engineName, UID: "pod", IP: "127.0.0.1", Ready: true}
	backend := New()
	var connects atomic.Int32
	baseline, newSnapshot := make(chan struct{}), make(chan struct{})
	root := "/_loomspan/observability/v1"
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jvm := jvmOne
		if connects.Load() >= 2 || r.URL.Path == root+"/active-executions" {
			jvm = jvmTwo
		}
		w.Header().Set(applicationclient.InstanceIDHeader, jvm)
		switch r.URL.Path {
		case root + "/instance":
			if jvm == jvmTwo && !waitSignal(r.Context(), newSnapshot) {
				return
			}
			writeInstance(w, backend.proxy.expectedVersion, jvm, rowJSON("p1"))
		case root + "/active-executions":
			if waitSignal(r.Context(), baseline) {
				fmt.Fprint(w, `{"resumeCursor":"0"}`)
			}
		case root + "/activity":
			writeHandshake(w, jvm, "0")
			<-r.Context().Done()
		}
	}))
	t.Cleanup(peer.Close)
	observeWithPeer(t, backend, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	}, peer.URL, &connects)
	eventually(t, "initial snapshot", func() bool {
		selected, ok := backend.InvokeTarget("sales")
		return ok && selected.Identity.InstanceID == jvmOne
	})
	close(baseline)
	eventually(t, "session lost on mismatched cursor JVM", func() bool {
		return connects.Load() == 2 && backend.EngineObservations().Current == nil
	})
	assertNoDispatch(t, backend)
	close(newSnapshot)
	eventually(t, "new independently authenticated JVM", func() bool {
		selected, ok := backend.InvokeTarget("sales")
		return ok && selected.Identity.InstanceID == jvmTwo
	})
}

func observeWithPeer(t *testing.T, backend *Backend, source podSource, peer string, connects *atomic.Int32) {
	t.Helper()
	observer := &backend.proxy.observer
	observer.source = source
	observer.wait = func(ctx context.Context, _ time.Duration) bool { return waitFor(ctx, time.Millisecond) }
	observer.newClient = func(EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
		connects.Add(1)
		address, err := applicationclient.NormalizeAddress(peer)
		if err != nil {
			return nil, nil, err
		}
		client, err := backend.proxy.newClient(address, applicationclient.NetworkPolicy{
			ConnectTimeout: time.Second, ResponseHeaderTimeout: 5 * time.Second, RequestTimeout: 5 * time.Second,
		})
		return client, consoleKey("test-engine-console-key-0123456789"), err
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		observer.run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	t.Cleanup(func() { cancel(); awaitSignal(t, done) })
}

func podJSON(uid, ready string, terminating bool, ip string) string {
	deletion := ""
	if terminating {
		deletion = `,"deletionTimestamp":"` + wireStamp + `"`
	}
	return fmt.Sprintf(`{"metadata":{"namespace":"loomspan-engine","name":"execution-engine","uid":%q,"labels":{"app.kubernetes.io/name":"execution-engine"}%s},"status":{"podIP":%q,"conditions":[{"type":"Ready","status":%q}]}}`, uid, deletion, ip, ready)
}

func writeInstance(w http.ResponseWriter, version, jvm, namespaces string) {
	fmt.Fprintf(w, `{"instanceId":%q,"consoleCompatibilityVersion":%q,"observedAt":%q,"liveMonitoringAvailable":true,"namespaces":%s}`, jvm, version, wireStamp, namespaces)
}

func rowJSON(publication string) string {
	return fmt.Sprintf(`[{"namespace":"sales","generationId":%q,"publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`, "generation-"+publication, publication)
}

func writeHandshake(w http.ResponseWriter, jvm, cursor string) {
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "event: handshake\ndata: {\"instanceId\":%q,\"afterCursor\":%q,\"observedAt\":%q}\n\n", jvm, cursor, wireStamp)
	w.(http.Flusher).Flush()
}

func sendPodEvent(t *testing.T, events chan<- string, kind, pod string) {
	t.Helper()
	message, _ := json.Marshal(map[string]any{"type": kind, "object": json.RawMessage(pod)})
	select {
	case events <- string(message):
	case <-time.After(5 * time.Second):
		t.Fatal("watch fixture did not accept event")
	}
}

func assertNoDispatch(t *testing.T, backend *Backend) {
	t.Helper()
	if _, ok := backend.PlacementTarget(); ok {
		t.Fatal("unexpected Validate/Publish dispatch")
	}
	if _, ok := backend.InvokeTarget("sales"); ok {
		t.Fatal("unexpected Invoke dispatch")
	}
}

func waitSignal(ctx context.Context, signal <-chan struct{}) bool {
	select {
	case <-ctx.Done():
		return false
	case <-signal:
		return true
	}
}

func awaitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !waitSignal(ctx, signal) {
		t.Fatal("timed out waiting for fixture transition")
	}
}

func eventually(t *testing.T, description string, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for !condition() {
		if !waitFor(ctx, time.Millisecond) {
			t.Fatalf("timed out waiting for %s", description)
		}
	}
}
