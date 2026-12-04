package cloudbackend

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func invokeCall(ctx context.Context, base, namespace, bearer string, body io.Reader) publishHTTPResult {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, base+createApplicationPath+"/"+namespace+"/invoke", body)
	if err != nil {
		return publishHTTPResult{err: err}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", bearer)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return publishHTTPResult{err: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	return publishHTTPResult{response.StatusCode, data, err}
}

func TestInvokePlacementIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "invoke_placement")
	const namespace = "u1-sales"
	const uid = "invoke-fixture"
	const invokePath = "/internal/v1/invoke"
	const namespaceRow = `[{"namespace":"u1-sales","generationId":"generation-old","publicationVersion":"observed-old","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`
	backend := New()
	tlsFixture := makeStageTLS(t)
	var attempts, invokes, cursors, streams atomic.Int32
	var unsent, loseResult atomic.Bool
	var reconnectOnce sync.Once
	breakStream := make(chan struct{})
	reconnectProbe := make(chan struct{})
	reconnectEntered := make(chan struct{})
	relist := make(chan struct{})
	stopWatch := make(chan struct{})
	events := make(chan string)
	var listCalls atomic.Int32
	kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("watch") != "true" {
			if listCalls.Add(1) > 1 && !waitSignal(r.Context(), relist) {
				return
			}
			fmt.Fprintf(w, `{"kind":"PodList","metadata":{"resourceVersion":"1"},"items":[%s]}`,
				podJSON(uid, "True", false, "127.0.0.1"))
			return
		}
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-stopWatch:
				return
			case event := <-events:
				fmt.Fprintln(w, event)
				w.(http.Flusher).Flush()
			}
		}
	}))
	t.Cleanup(kube.Close)
	var creation atomic.Pointer[string]
	peer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == invokePath {
			invokes.Add(1)
			var invocation map[string]json.RawMessage
			creationID := creation.Load()
			if err := json.NewDecoder(r.Body).Decode(&invocation); err != nil || len(invocation) != 5 || creationID == nil ||
				string(invocation["creationId"]) != `"`+*creationID+`"` || r.Header.Get(applicationclient.ExpectedInstanceIDHeader) != jvmOne ||
				string(invocation["namespace"]) != `"u1-sales"` ||
				string(invocation["caller"]) != `{"issuer":"loomspan-cloud","subject":"owner@example.test","roles":[]}` {
				t.Errorf("unexpected trusted engine envelope %v, %v", invocation, err)
			}
			if loseResult.Load() {
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
				} else {
					conn.Close()
				}
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"result":"","sessionId":" id ","executionView":{},"debug":"private","diagnosis":{}}`)
			return
		}
		if r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
			w.WriteHeader(401)
			return
		}
		w.Header().Set(applicationclient.InstanceIDHeader, jvmOne)
		switch r.URL.Path {
		case "/_loomspan/observability/v1/instance":
			select {
			case <-breakStream:
				reconnectOnce.Do(func() { close(reconnectEntered) })
				if !waitSignal(r.Context(), reconnectProbe) {
					return
				}
			default:
			}
			writeInstance(w, backend.proxy.expectedVersion, jvmOne, namespaceRow)
		case "/_loomspan/observability/v1/active-executions":
			cursors.Add(1)
			fmt.Fprint(w, `{"resumeCursor":"9"}`)
		case "/_loomspan/observability/v1/activity":
			first := streams.Add(1) == 1
			writeHandshake(w, jvmOne, "9")
			if first {
				waitSignal(r.Context(), breakStream)
			} else {
				<-r.Context().Done()
			}
		default:
			t.Errorf("unexpected engine request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	peer.TLS = &tls.Config{
		Certificates: []tls.Certificate{tlsFixture.server}, ClientCAs: tlsFixture.roots, ClientAuth: tls.RequireAndVerifyClientCert,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			// Invoke offers only HTTP/1.1. Console recovery probes may negotiate HTTP/2.
			if slices.Equal(hello.SupportedProtos, []string{"http/1.1"}) {
				attempts.Add(1)
				if unsent.Load() {
					return nil, fmt.Errorf("fixture refuses Invoke TLS negotiation")
				}
			}
			return nil, nil
		},
	}
	peer.StartTLS()
	t.Cleanup(peer.Close)
	engine := tlsFixture.client(t, peer.URL, backend.proxy.expectedVersion)
	watcher := testPodWatcher(t, kube)
	setStageObserver(backend, engine, watcher.run)
	issuer := newRESTIssuer(t)
	base, stop := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	defer stop()
	owner := issuer.bearer(t, " OWNER@EXAMPLE.TEST ")
	nonowner := issuer.bearer(t, testissuer.NonownerEmail)
	if created := createStageApplication(t, ctx, base, owner, "sales"); created != namespace {
		t.Fatalf("created namespace = %q", created)
	}
	db := stateOf(t, backend).DB
	app, err := findApplication(ctx, db, namespace)
	if err != nil {
		t.Fatal(err)
	}
	creation.Store(&app.historyID)
	data := stageArchive(t, namespace, "loomspan: {}\n")
	// Keep this seed ZIP outside the backend's pack root so Restore cannot
	// replace the older observed generation while this fixture tests routing.
	staged, _, err := (postgresStagingStore{db: db, packs: packStore{t.TempDir()}}).accept(ctx,
		Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
	if err != nil {
		t.Fatal(err)
	}
	const durableVersion = "version-confirmed"
	durableRequest := seedConfirmedPublication(t, db, namespace, staged.ID, durableVersion)
	targetAvailable := func() bool { _, ok := backend.InvokeTarget(namespace); return ok }
	eventually(t, "authenticated eligible namespace", func() bool { return streams.Load() == 1 && targetAvailable() })
	invoke := func(bearer, app, body string) publishHTTPResult {
		return invokeCall(ctx, base, app, bearer, strings.NewReader(body))
	}
	const input = `{"skill":"echo","input":{},"caller":{"roles":["admin"]},"namespace":"other","publicationVersion":"other","executionView":"always"}`
	call := func() publishHTTPResult { return invoke(owner, namespace, input) }
	counts := func() [2]int32 { return [2]int32{cursors.Load(), streams.Load()} }
	baseline := counts()
	stmt := func(sql string, args ...any) { sqlExec(t, db, sql, args...) }
	stmt("UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
	call().want(t, 409, `"outcome":"rejected_before_execution"`, `"reason":"Deleting"`)
	current, err := backend.CurrentConfirmedPublication(ctx, namespace)
	if err != nil || current.Version != durableVersion || !targetAvailable() {
		t.Fatalf("deletion fixture lost its otherwise valid placement/publication: %+v, %v", current, err)
	}
	stmt("UPDATE cloud_applications SET lifecycle_state='Active', requests_enabled=false WHERE namespace=$1", namespace)
	call().want(t, 503, `"reason":"requests_disabled"`)
	stmt("UPDATE cloud_applications SET requests_enabled=true, current_publication_request_id=NULL WHERE namespace=$1", namespace)
	call().want(t, 409, `"reason":"not_yet_published"`)
	stmt("UPDATE cloud_applications SET current_publication_request_id=$2 WHERE namespace=$1", namespace, durableRequest)
	denied := invoke(nonowner, namespace, input)
	missing := invoke(nonowner, "u9-missing", input)
	denied.want(t, 404)
	missing.want(t, 404)
	if string(denied.body) != string(missing.body) || invokes.Load() != 0 {
		t.Fatal("unauthorized or otherwise rejected request reached the engine or revealed application existence")
	}
	previous := attempts.Load()
	got := call()
	got.want(t, 200)
	if string(got.body) != "{\"result\":\"\",\"sessionId\":\" id \"}\n" || invokes.Load() != 1 ||
		attempts.Load()-previous != 1 || counts() != baseline {
		t.Fatalf("eligible Invoke did not go directly to the engine: %s, counts %v", got.body, counts())
	}
	for _, availability := range []struct {
		ready       string
		terminating bool
	}{{"False", false}, {"True", true}} {
		sendPodEvent(t, events, "MODIFIED", podJSON(uid, availability.ready, availability.terminating, "127.0.0.1"))
		eventually(t, "ineligible Pod transition", func() bool { return !targetAvailable() })
		call().want(t, 503, `"reason":"no_eligible_engine"`)
		sendPodEvent(t, events, "MODIFIED", podJSON(uid, "True", false, "127.0.0.1"))
		eventually(t, "restored ready Pod", targetAvailable)
	}
	stmt("UPDATE cloud_owners SET email='other@example.test' WHERE email=$1", testissuer.OwnerEmail)
	call().want(t, 404)
	stmt("UPDATE cloud_owners SET email=$1 WHERE email='other@example.test'", testissuer.OwnerEmail)
	close(breakStream)
	awaitSignal(t, reconnectEntered)
	eventually(t, "stale but disconnected namespace", func() bool {
		observed := backend.EngineObservations()
		return observed.Current == nil && observed.LastDisconnected != nil &&
			!observed.LastDisconnected.Connected && !targetAvailable()
	})
	call().want(t, 503, `"reason":"no_eligible_engine"`)
	if invokes.Load() != 1 {
		t.Fatal("ineligible requests reached the engine")
	}
	close(reconnectProbe)
	eventually(t, "fresh authenticated observation", func() bool { return targetAvailable() && streams.Load() == 2 })
	call().want(t, 200)
	if invokes.Load() != 2 {
		t.Fatal("fresh authenticated observation did not restore routing")
	}
	for _, loss := range []struct {
		beforeHandoff bool
		status        int
		calls         int32
		body          string
	}{
		{true, 503, 0, "{\"outcome\":\"rejected_before_execution\",\"reason\":\"no_eligible_engine\",\"message\":\"Could not reach the selected engine. The skill did not start.\"}\n"},
		{false, 502, 1, "{\"outcome\":\"unknown\",\"message\":\"The skill may have run. Retrying could repeat side effects.\"}\n"},
	} {
		target, eligible := backend.InvokeTarget(namespace)
		if !eligible {
			t.Fatal("fixture has no eligible placement")
		}
		unsent.Store(loss.beforeHandoff)
		loseResult.Store(!loss.beforeHandoff)
		if loss.beforeHandoff {
			engine.Close()
			beforeProbe := attempts.Load()
			if _, err := backend.RefreshEngine(ctx, target.Identity); err != nil || attempts.Load() != beforeProbe {
				t.Fatalf("Console refresh was affected by the Invoke-only TLS fixture: %v", err)
			}
		}
		previous, beforeInvokes := attempts.Load(), invokes.Load()
		result := call()
		result.want(t, loss.status)
		if string(result.body) != loss.body || attempts.Load()-previous != 1 || invokes.Load()-beforeInvokes != loss.calls {
			t.Fatalf("ambiguity result = %s, attempts %d, requests %d", result.body, attempts.Load()-previous, invokes.Load()-beforeInvokes)
		}
	}
	loseResult.Store(false)
	// An opaque io.Reader makes net/http send a real chunked request without
	// deriving a Content-Length from the underlying strings.Reader.
	type chunkedReader struct{ io.Reader }
	exact := invokeSizedBody(invokeBodyLimit)
	chunkedInvoke := func(body string) publishHTTPResult {
		return invokeCall(ctx, base, namespace, owner, chunkedReader{strings.NewReader(body)})
	}
	chunkedInvoke(exact).want(t, 200, `"result":""`)
	chunkedInvoke(invokeSizedBody(invokeBodyLimit+1)).want(t, 413, `"reason":"body_too_large"`)
	chunkedInvoke(exact+" ").want(t, 413, `"reason":"body_too_large"`)
	close(stopWatch)
	eventually(t, "unsynchronized watch", func() bool { return !backend.EngineObservations().WatchSynchronized })
	call().want(t, 503, `"reason":"no_eligible_engine"`)
	if invokes.Load() != 4 {
		t.Fatal("a rejected request dispatched or the exact chunked request failed to dispatch once")
	}
	t.Log("Direct and reconnected Invoke dispatched once each. Proven-unsent used one handshake and zero requests. Lost result used one handshake and one request.")
}
