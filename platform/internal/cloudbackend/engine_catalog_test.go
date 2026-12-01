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
			namespaces = fmt.Sprintf(`[{"namespace":%q,"generationId":%q,"publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`,
				current.namespace, current.generation, current.version)
		}
		writeInstance(w, "1.0.0-beta.10-SNAPSHOT", current.instance, namespaces)
	case "/_loomspan/observability/v1/active-executions":
		fmt.Fprint(w, `{"resumeCursor":"9"}`)
	case "/_loomspan/observability/v1/activity":
		writeHandshake(w, current.instance, "9")
		<-r.Context().Done()
	default:
		if r.URL.Path != "/_loomspan/observability/v1/namespaces/"+current.namespace+"/catalog" || r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		peer.requests.Add(1)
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
			source.run(ctx, logger, func(pods map[string]EnginePod, synchronized bool, deleted ...EnginePod) {
				for uid, pod := range pods {
					pod.Ready = true
					pods[uid] = pod
				}
				update(pods, synchronized, deleted...)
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

func readCatalogPeer(ctx context.Context, backend *Backend, store catalogStore, namespace string) (applicationclient.NamespaceCatalog, error) {
	observed, err := backend.observeCatalogNamespace(ctx, namespace)
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	return backend.readServingCatalog(ctx, store, namespace, observed)
}

func savedCatalogBytes(t *testing.T, store catalogStore, namespace string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(store.root, namespace+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEngineCatalogReuseAndGenerationChange(t *testing.T) {
	peer, backend := newCatalogTestPeer(t, nil), New()
	peer.publish("sales", jvmOne, "P1", "generation-A")
	source := connectCatalogPeer(t, peer, backend)
	store := catalogStore{root: t.TempDir()}
	check := func(generation string, count int32) {
		t.Helper()
		catalog, err := readCatalogPeer(t.Context(), backend, store, "sales")
		if err != nil || catalog.GenerationID != generation || catalog.PublicationVersion == nil ||
			*catalog.PublicationVersion != "P1" || peer.requests.Load() != count {
			t.Fatalf("read %+v, requests=%d, error=%v", catalog, peer.requests.Load(), err)
		}
	}
	check("generation-A", 1)
	probes := peer.probes.Load()
	check("generation-A", 1)
	if peer.probes.Load() != probes+1 {
		t.Fatal("cache hit skipped the fresh authenticated probe")
	}
	peer.publish("sales", jvmOne, "P1", "generation-B")
	check("generation-B", 2)
	source.update(t, false)
	eventually(t, "catalog disconnect", func() bool {
		_, ok := backend.proxy.observer.recoveryTarget()
		return !ok
	})
	if _, err := readCatalogPeer(t.Context(), backend, store, "sales"); !errors.Is(err, ErrEngineObservationUnavailable) {
		t.Fatalf("offline read used a saved catalog: %v", err)
	}
	source.update(t, true)
	waitCatalogPeer(t, backend, jvmOne)
	check("generation-B", 2)
	source.update(t, false)
	eventually(t, "catalog disconnect", func() bool {
		_, ok := backend.proxy.observer.recoveryTarget()
		return !ok
	})
	peer.publish("sales", jvmTwo, "P1", "generation-B")
	source.update(t, true)
	waitCatalogPeer(t, backend, jvmTwo)
	check("generation-B", 3)
	if !bytes.Equal(savedCatalogBytes(t, store, "sales"), peer.state.Load().body) {
		t.Fatal("catalog from replacement JVM was not saved")
	}
}

func TestEngineCatalogRejectsStaleRefresh(t *testing.T) {
	for _, scenario := range []string{"newer read", "unobserved cutover", "session replacement"} {
		t.Run(scenario, func(t *testing.T) {
			peer, backend := newCatalogTestPeer(t, nil), New()
			peer.publish("sales", jvmOne, "P1", "generation-old")
			source := connectCatalogPeer(t, peer, backend)
			store := catalogStore{root: t.TempDir()}
			if _, err := readCatalogPeer(t.Context(), backend, store, "sales"); err != nil {
				t.Fatal(err)
			}
			original := savedCatalogBytes(t, store, "sales")
			peer.publish("sales", jvmOne, "P1", "generation-A")
			gate := &catalogPeerGate{arrived: make(chan struct{}, 1), release: make(chan struct{})}
			peer.wireOverride(func(state *catalogPeerState) { state.gate = gate })
			stale := make(chan error, 1)
			go func() {
				_, err := readCatalogPeer(t.Context(), backend, store, "sales")
				stale <- err
			}()
			awaitSignal(t, gate.arrived)
			peer.publish("sales", jvmOne, "P1", "generation-B")
			want := original
			switch scenario {
			case "newer read":
				current, err := readCatalogPeer(t.Context(), backend, store, "sales")
				if err != nil || current.GenerationID != "generation-B" {
					t.Fatalf("new read did not save generation B: %+v, %v", current, err)
				}
				want = peer.state.Load().body
			case "session replacement":
				source.update(t, false)
				eventually(t, "old session retired", func() bool {
					_, ok := backend.proxy.observer.recoveryTarget()
					return !ok
				})
				source.update(t, true)
				waitCatalogPeer(t, backend, jvmOne)
			}
			close(gate.release)
			select {
			case err := <-stale:
				if err == nil {
					t.Fatal("obsolete catalog refresh succeeded")
				}
			case <-t.Context().Done():
				t.Fatal(t.Context().Err())
			}
			if got := savedCatalogBytes(t, store, "sales"); !bytes.Equal(got, want) {
				t.Fatal("obsolete refresh replaced the complete catalog bytes")
			}
			files, err := os.ReadDir(store.root)
			if err != nil || len(files) != 1 || files[0].Name() != "sales.json" {
				t.Fatalf("unexpected cache files: %v, %v", files, err)
			}
		})
	}
}
