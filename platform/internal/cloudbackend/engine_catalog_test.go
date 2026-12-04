package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

type catalogPeerState struct {
	instance, namespace, version, generation string
	body                                     []byte
	gate                                     *catalogPeerGate
}

type catalogPeerGate struct {
	arrived chan struct{}
	release chan struct{}
}

type catalogTestPeer struct {
	state     atomic.Pointer[catalogPeerState]
	requests  atomic.Int32
	probes    atomic.Int32
	publishes atomic.Int32
	wire      []byte
	tls       stageFixtureTLS
	address   string
	invoke    http.HandlerFunc
}

func newCatalogTestPeer(t *testing.T, invoke http.HandlerFunc) *catalogTestPeer {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest", "namespace-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	peer := &catalogTestPeer{wire: content, tls: makeStageTLS(t), invoke: invoke}
	peer.state.Store(&catalogPeerState{instance: jvmOne})
	peer.address = peer.tls.peer(t, peer.handle)
	return peer
}

func (peer *catalogTestPeer) handle(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/internal/v1/validate":
		fmt.Fprint(w, validEngineReport)
		return
	case "/internal/v1/publish":
		var metadata struct{ Namespace, PublicationVersion string }
		if r.ParseMultipartForm(2<<20) != nil || json.Unmarshal([]byte(r.FormValue("metadata")), &metadata) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer r.MultipartForm.RemoveAll()
		peer.publish(metadata.Namespace, jvmOne, metadata.PublicationVersion, fmt.Sprintf("generation-%d", peer.publishes.Add(1)))
		w.WriteHeader(http.StatusNoContent)
		return
	case "/internal/v1/invoke":
		if peer.invoke == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		peer.invoke(w, r)
		return
	}
	if r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	current := peer.state.Load()
	w.Header().Set(applicationclient.InstanceIDHeader, current.instance)
	switch r.URL.Path {
	case "/_loomspan/observability/v1/instance":
		peer.probes.Add(1)
		namespaces := "[]"
		if current.namespace != "" {
			namespaces = fmt.Sprintf(`[{"namespace":%q,"generationId":%q,"publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`,
				current.namespace, current.generation, current.version)
		}
		writeInstance(w, "1.0.0-beta.10-SNAPSHOT", current.instance, namespaces)
	case "/_loomspan/observability/v1/active-executions":
		fmt.Fprint(w, `{"resumeCursor":"9"}`)
	case "/_loomspan/observability/v1/activity":
		writeHandshake(w, current.instance, "9")
		<-r.Context().Done()
	default:
		const namespacePrefix = "/_loomspan/observability/v1/namespaces/"
		if !strings.HasPrefix(r.URL.Path, namespacePrefix) || !strings.HasSuffix(r.URL.Path, "/catalog") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		peer.requests.Add(1)
		if r.URL.Path != namespacePrefix+current.namespace+"/catalog" || r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if current.gate != nil {
			current.gate.arrived <- struct{}{}
			if !waitSignal(r.Context(), current.gate.release) {
				return
			}
		}
		if current.body == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"status":404,"code":"NOT_FOUND","message":"No active namespace"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(current.body)
	}
}

func (peer *catalogTestPeer) publish(namespace, instance, version, generation string) {
	body := strings.NewReplacer(
		`"namespace":"fixture"`, fmt.Sprintf(`"namespace":%q`, namespace),
		`"instanceId":"11111111-1111-4111-8111-111111111111"`, fmt.Sprintf(`"instanceId":%q`, instance),
		`"generationId":"generation-fixture"`, fmt.Sprintf(`"generationId":%q`, generation),
		`"publicationVersion":null`, fmt.Sprintf(`"publicationVersion":%q`, version),
		`"fixture:`, `"`+namespace+":",
	).Replace(string(peer.wire))
	peer.state.Store(&catalogPeerState{
		instance: instance, namespace: namespace, version: version, generation: generation, body: []byte(body),
	})
}

func (peer *catalogTestPeer) wireOverride(update func(*catalogPeerState)) {
	next := *peer.state.Load()
	update(&next)
	peer.state.Store(&next)
}

func (peer *catalogTestPeer) connect(t *testing.T, backend *Backend) stagePodSource {
	t.Helper()
	backend.proxy.expectedVersion = "1.0.0-beta.10-SNAPSHOT"
	source := controlledStagePodSource()
	run := source.run
	if peer.invoke != nil {
		run = func(ctx context.Context, logger *slog.Logger, update podUpdate) {
			source.run(ctx, logger, func(pods map[string]EnginePod, synchronized bool, exits ...engineExit) {
				for uid, pod := range pods {
					pod.Ready = true
					pods[uid] = pod
				}
				update(pods, synchronized, exits...)
			})
		}
	}
	setStageObserver(backend, peer.tls.client(t, peer.address, backend.proxy.expectedVersion), run)
	backend.proxy.observer.wait = waitFor
	return source
}

func connectCatalogPeer(t *testing.T, peer *catalogTestPeer, backend *Backend) stagePodSource {
	t.Helper()
	source := peer.connect(t, backend)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		backend.proxy.observer.run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	t.Cleanup(func() { cancel(); awaitSignal(t, done) })
	source.update(t, true)
	waitCatalogPeer(t, backend, peer.state.Load().instance)
	return source
}

func waitCatalogPeer(t *testing.T, backend *Backend, instance string) {
	t.Helper()
	eventually(t, "authenticated streaming catalog observation", func() bool {
		target, connected := backend.proxy.observer.recoveryTarget()
		return connected && target.Identity.InstanceID == instance
	})
}

func TestEngineCatalogReadsEveryRequest(t *testing.T) {
	peer, backend := newCatalogTestPeer(t, nil), New()
	peer.publish("sales", jvmOne, "P1", "generation-A")
	source := connectCatalogPeer(t, peer, backend)

	check := func(instance string, count int32) {
		t.Helper()
		probes := peer.probes.Load()
		catalog, err := backend.readServingCatalog(t.Context(), "sales")
		if err != nil || catalog.InstanceID != instance || catalog.GenerationID != "generation-A" ||
			catalog.PublicationVersion == nil || *catalog.PublicationVersion != "P1" {
			t.Fatalf("unexpected catalog: %+v, %v", catalog, err)
		}
		if peer.requests.Load() != count || peer.probes.Load() != probes {
			t.Fatalf("read %d: catalog GETs=%d, instance probes added=%d", count, peer.requests.Load(), peer.probes.Load()-probes)
		}
	}
	check(jvmOne, 1)
	check(jvmOne, 2)

	source.update(t, false)
	eventually(t, "catalog disconnect", func() bool {
		_, ok := backend.proxy.observer.recoveryTarget()
		return !ok
	})
	if _, err := backend.readServingCatalog(t.Context(), "sales"); !errors.Is(err, ErrEngineObservationUnavailable) {
		t.Fatalf("unexpected offline read result: %v", err)
	}
	if peer.requests.Load() != 2 {
		t.Fatalf("offline read reached the peer: %d catalog GETs", peer.requests.Load())
	}
	source.update(t, true)
	waitCatalogPeer(t, backend, jvmOne)
	check(jvmOne, 3)
}

func TestEngineCatalogChecksConsoleBeforeFirstPublication(t *testing.T) {
	peer, backend := newCatalogTestPeer(t, nil), New()
	source := connectCatalogPeer(t, peer, backend)
	probes := peer.probes.Load()
	if err := backend.checkDocumentationConsole(t.Context()); err != nil {
		t.Fatalf("connected Console was unavailable: %v", err)
	}
	if peer.probes.Load() != probes+1 || peer.requests.Load() != 0 {
		t.Fatal("pre-publication availability must probe Console without reading a catalog")
	}

	source.update(t, false)
	eventually(t, "catalog disconnect", func() bool {
		_, ok := backend.proxy.observer.recoveryTarget()
		return !ok
	})
	if err := backend.checkDocumentationConsole(t.Context()); !errors.Is(err, ErrEngineObservationUnavailable) {
		t.Fatalf("unexpected offline availability check: %v", err)
	}
}

func TestEngineCatalogReturnsCapturedGeneration(t *testing.T) {
	for _, scenario := range []struct {
		name, versionB string
	}{
		{"Publish", "P2"},
		{"Restart", "P1"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			peer, backend := newCatalogTestPeer(t, nil), New()
			peer.publish("sales", jvmOne, "P1", "generation-A")
			connectCatalogPeer(t, peer, backend)
			probes := peer.probes.Load()

			gate := &catalogPeerGate{arrived: make(chan struct{}, 1), release: make(chan struct{})}
			peer.wireOverride(func(state *catalogPeerState) { state.gate = gate })
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			type result struct {
				catalog applicationclient.NamespaceCatalog
				err     error
			}
			resultA := make(chan result, 1)
			go func() {
				catalog, err := backend.readServingCatalog(ctx, "sales")
				resultA <- result{catalog, err}
			}()
			awaitSignal(t, gate.arrived)
			peer.publish("sales", jvmOne, scenario.versionB, "generation-B")
			peer.wireOverride(func(state *catalogPeerState) {
				state.body = bytes.ReplaceAll(state.body, []byte(`\"value\"`), []byte(`\"replacement\"`))
			})
			if scenario.name == "Restart" {
				// Advance the observer while the A response is still in flight.
				target, connected := backend.proxy.observer.recoveryTarget()
				if !connected {
					t.Fatal("Console disconnected during Restart")
				}
				instance, err := backend.RefreshEngine(ctx, target.Identity)
				if err != nil || len(instance.Namespaces) != 1 || instance.Namespaces[0].GenerationID != "generation-B" {
					t.Fatalf("Restart observation: %+v, %v", instance.Namespaces, err)
				}
				probes++
			}
			close(gate.release)

			assertDocument := func(got result, generation, version, marker, otherMarker string, count int32) {
				t.Helper()
				if got.err != nil || got.catalog.GenerationID != generation {
					t.Fatalf("expected %s, got %s: %v", generation, got.catalog.GenerationID, got.err)
				}
				document := invocationOpenAPI("sales", got.catalog)
				body, err := json.Marshal(document)
				if err != nil || document.PublicationVersion == nil || *document.PublicationVersion != version ||
					!bytes.Contains(body, []byte(marker)) || bytes.Contains(body, []byte(otherMarker)) {
					t.Fatalf("unexpected document for %s: %s, %v", generation, body, err)
				}
				if peer.requests.Load() != count || peer.probes.Load() != probes {
					t.Fatalf("read %d: catalog GETs=%d, instance probes added=%d", count, peer.requests.Load(), peer.probes.Load()-probes)
				}
			}
			select {
			case got := <-resultA:
				assertDocument(got, "generation-A", "P1", `"value"`, `"replacement"`, 1)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}

			// In the Publish case the observer still describes A.
			catalog, err := backend.readServingCatalog(ctx, "sales")
			assertDocument(result{catalog, err}, "generation-B", scenario.versionB, `"replacement"`, `"value"`, 2)
		})
	}
}
