package cloudbackend

import (
	"context"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPodWatchUsesNamespacedListResourceVersion(t *testing.T) {
	var projection atomic.Pointer[string]
	kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != podCollection || query.Get("labelSelector") != engineLabel+"="+engineName || r.Method != http.MethodGet {
			t.Error("unexpected Kubernetes API operation")
		}
		w.Header().Set("Content-Type", "application/json")
		if query.Get("watch") == "" {
			if r.Header.Get("Authorization") != "Bearer fixture-token" {
				t.Error("Pod list did not authenticate")
			}
			if err := os.WriteFile(filepath.Join(*projection.Load(), "token"), []byte("new-fixture-token"), 0600); err != nil {
				t.Error(err)
			}
			fmt.Fprintf(w, `{"kind":"PodList","metadata":{"resourceVersion":"rv-123"},"items":[%s,%s]}`,
				podJSON("old", "Unknown", true, "127.0.0.1"), podJSON("pending", "False", false, ""))
			return
		}
		if query.Get("watch") != "true" || query.Get("resourceVersion") != "rv-123" ||
			query.Get("allowWatchBookmarks") != "true" || r.Header.Get("Authorization") != "Bearer new-fixture-token" {
			t.Error("watch did not use the complete list version or current projected token")
		}
		fmt.Fprintln(w, `{"type":"BOOKMARK","object":{"metadata":{"resourceVersion":"rv-124"}}}`)
		fmt.Fprintln(w, fmt.Sprintf(`{"type":"DELETED","object":%s}`, podJSON("old", "Unknown", true, "127.0.0.1")))
		fmt.Fprintln(w, fmt.Sprintf(`{"type":"MODIFIED","object":%s}`, podJSON("pending", "True", false, "192.0.2.1")))
	}))
	defer kube.Close()
	watcher := testPodWatcher(t, kube)
	projection.Store(&watcher.projection)
	pods, rv, err := watcher.list(t.Context())
	if err != nil || len(pods) != 2 || !pods["old"].Terminating || pods["old"].Ready || pods["pending"].IP != "" {
		t.Fatalf("Pod list lost a terminating or pending match: %v", err)
	}
	var updates []map[string]EnginePod
	err = watcher.watch(t.Context(), pods, rv, func(pods map[string]EnginePod, synced bool, _ ...EnginePod) {
		if !synced {
			t.Error("accepted list/watch did not establish authority")
		}
		updates = append(updates, maps.Clone(pods))
	})
	if err == nil || len(updates) != 3 || len(updates[0]) != 2 || len(updates[1]) != 1 ||
		!updates[2]["pending"].Ready || updates[2]["pending"].IP != "192.0.2.1" {
		t.Fatalf("watch did not apply events in UID order: %#v, %v", updates, err)
	}
}

func TestPodWatchPropagatesExactEngineTermination(t *testing.T) {
	const document = `{"metadata":{"namespace":"loomspan-engine","name":"engine","uid":"fixture","labels":{"app.kubernetes.io/name":"execution-engine"}},
		"status":{"podIP":"127.0.0.1","containerStatuses":[
			{"name":"sidecar","state":{"terminated":{"containerID":"containerd://sidecar","finishedAt":"2026-11-28T12:00:00Z"}}},
			{"name":"execution-engine","containerID":"containerd://running","state":{"running":{}},
			"lastState":{"terminated":{"containerID":"containerd://previous","finishedAt":"2026-11-28T12:00:00Z"}}}]}}`
	kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"type":"DELETED","object":%s}`+"\n", strings.ReplaceAll(document, "\n", ""))
	}))
	defer kube.Close()
	watcher := testPodWatcher(t, kube)
	observer := engineObserver{}
	var deleted []EnginePod
	_ = watcher.watch(t.Context(), map[string]EnginePod{}, "1", func(_ map[string]EnginePod, _ bool, pods ...EnginePod) {
		deleted = append(deleted, pods...)
		for _, pod := range pods {
			observer.recordTermination(pod)
		}
	})
	if len(deleted) != 1 || deleted[0].ContainerID != "containerd://running" {
		t.Fatalf("lost DELETED observation: %+v", deleted)
	}
	finishedAt, err := time.Parse(time.RFC3339, wireStamp)
	if err != nil {
		t.Fatal(err)
	}
	dispatch := publicationDispatch{identity: EngineIdentity{"fixture", jvmOne}, containerID: "containerd://previous",
		containerObservedAt: finishedAt.Add(-time.Second)}
	if !observer.provesExit(dispatch) {
		t.Fatal("missed exact previous engine termination")
	}
	// A Go process starting with stale Running status may first pair the
	// old container ID with a snapshot from its already running replacement.
	for _, observedAt := range []time.Time{{}, finishedAt, finishedAt.Add(time.Second)} {
		misattributed := dispatch
		misattributed.containerObservedAt = observedAt
		if observer.provesExit(misattributed) {
			t.Fatalf("ambiguous observation %s let an older termination prove exit", observedAt)
		}
	}
	for _, id := range []string{"", "containerd://running", "containerd://sidecar"} {
		dispatch.containerID = id
		if observer.provesExit(dispatch) {
			t.Fatalf("unrelated evidence proved an exit: %q", id)
		}
	}
	dispatch.containerID, dispatch.identity.PodUID = "containerd://previous", "replacement"
	if observer.provesExit(dispatch) {
		t.Fatal("another Pod's evidence proved an exit")
	}
	observer.recordInstance("replacement", jvmTwo)
	if !observer.provesExit(dispatch) {
		t.Fatal("authenticated different instance on the same Pod did not prove exit")
	}
}

func TestPodWatchRelistsOnEndOrError(t *testing.T) {
	for _, end := range []string{"", `{"type":"ERROR","object":{"kind":"Status","code":410}}`,
		`{"type":"MODIFIED","object":{"metadata":{"name":"no-identity"}}}`, strings.Repeat("x", podEventLimit+1)} {
		t.Run(fmt.Sprintf("frame length %d", len(end)), func(t *testing.T) {
			var lists atomic.Int32
			kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Query().Get("watch") == "" {
					version := lists.Add(1)
					fmt.Fprintf(w, `{"kind":"PodList","metadata":{"resourceVersion":"%d"},"items":[]}`, version)
					return
				}
				if r.URL.Query().Get("resourceVersion") == "1" && end != "" {
					fmt.Fprintln(w, end)
				}
			}))
			defer kube.Close()
			watcher := testPodWatcher(t, kube)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var sequence []bool
			watcher.run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), func(_ map[string]EnginePod, synced bool, _ ...EnginePod) {
				sequence = append(sequence, synced)
				if lists.Load() == 2 {
					cancel()
				}
			})
			if len(sequence) < 3 || !sequence[0] || sequence[1] || !sequence[2] {
				t.Fatalf("watch did not revoke and reestablish authority: %v", sequence)
			}
		})
	}
}

func TestPodListRejectsInvalidAuthority(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"forbidden", 403, ""},
		{"redirect", 307, ""},
		{"oversize", 200, strings.Repeat(" ", podListLimit+1)},
		{"paginated", 200, `{"kind":"PodList","metadata":{"resourceVersion":"1","continue":"opaque"},"items":[]}`},
		{"missing version", 200, `{"kind":"PodList","metadata":{},"items":[]}`},
		{"null items", 200, `{"kind":"PodList","metadata":{"resourceVersion":"1"},"items":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Location", "/unexpected")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer kube.Close()
			watcher := testPodWatcher(t, kube)
			if _, _, err := watcher.list(t.Context()); err == nil {
				t.Fatal("invalid Pod list acquired authority")
			}
			if calls.Load() != 1 {
				t.Fatal("redirect followed")
			}
		})
	}
}

func testPodWatcher(t *testing.T, kube *httptest.Server) *podWatcher {
	t.Helper()
	projection := t.TempDir()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: kube.Certificate().Raw})
	if err := os.WriteFile(filepath.Join(projection, "ca.crt"), ca, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projection, "token"), []byte("fixture-token"), 0600); err != nil {
		t.Fatal(err)
	}
	watcher, err := newPodWatcher(kube.URL, projection)
	if err != nil {
		t.Fatal(err)
	}
	watcher.wait = func(ctx context.Context, _ time.Duration) bool { return waitFor(ctx, time.Millisecond) }
	return watcher
}
