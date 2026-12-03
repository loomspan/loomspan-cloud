package console

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	consoleprofile "github.com/loomspan/loomspan-cloud/platform/internal/profile"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
)

type pairedSavedConsole struct {
	ctx       context.Context
	origin    string
	cookie    *http.Cookie
	tab, csrf string
	stop      func()
}

func startPairedSavedConsole(t *testing.T, profile, workspace string) pairedSavedConsole {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	output := &lineWriter{lines: make(chan string, 16)}
	closed := make(chan struct{})
	var runErr error
	go func() {
		defer close(closed)
		runErr = Run(ctx, Options{
			ConfigPath: profile, WorkDirectory: workspace, ListenOverride: "127.0.0.1:0", NoOpenBrowser: true,
		}, Dependencies{Files: fstest.MapFS{"index.html": {Data: []byte("<main>loomspan</main>")}}, Output: output})
	}()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case <-closed:
			if runErr != nil {
				t.Error(runErr)
			}
		case <-time.After(5 * time.Second):
			t.Error("Console did not shut down")
		}
	})
	t.Cleanup(stop)
	timeout := time.After(5 * time.Second)
	for {
		select {
		case <-closed:
			t.Fatalf("Console exited before pairing: %v", runErr)
		case <-timeout:
			t.Fatal("Console did not announce a pairing URL")
		case line := <-output.lines:
			if text, ok := strings.CutPrefix(line, "Pairing URL: "); ok {
				pairing, err := url.Parse(strings.TrimSpace(text))
				if err != nil {
					t.Fatal("invalid Console pairing URL")
				}
				client := pairedSavedConsole{ctx: ctx, origin: "http://" + pairing.Host, stop: stop}
				response, _ := client.call(t, "POST", "/pairing/exchange", []byte(fmt.Sprintf(`{"secret":%q}`, strings.TrimPrefix(pairing.Fragment, "/pair/"))), "application/json", 200)
				if cookies := response.Cookies(); len(cookies) == 1 {
					client.cookie = cookies[0]
				} else {
					t.Fatal("pairing omitted session cookie")
				}
				_, boot := client.call(t, "POST", "/bootstrap", []byte("{}"), "application/json", 200)
				var security struct {
					TabID     string `json:"tabId"`
					CSRFToken string `json:"csrfToken"`
				}
				if err := json.Unmarshal(boot, &security); err != nil || security.TabID == "" || security.CSRFToken == "" {
					t.Fatal("bootstrap omitted tab authorization")
				}
				client.tab, client.csrf = security.TabID, security.CSRFToken
				return client
			}
		}
	}
}

func (console pairedSavedConsole) call(t *testing.T, method, route string, body []byte, media string, status int, fragments ...string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(console.ctx, method, console.origin+"/api/console/v1"+route, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", media)
	if method != http.MethodGet {
		req.Header.Set("Origin", console.origin)
	}
	if console.cookie != nil {
		req.AddCookie(console.cookie)
		req.Header.Set("X-loomspan-Console-Tab", console.tab)
		req.Header.Set("X-loomspan-Console-CSRF", console.csrf)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != status {
		t.Fatalf("Console %s response = %d %s (%v), want %d", route, response.StatusCode, content, err, status)
	}
	for _, part := range fragments {
		if !bytes.Contains(content, []byte(part)) {
			t.Fatalf("Console %s response lacks %q: %s", route, part, content)
		}
	}
	return response, content
}

func TestConsoleSavedUploadsOfflineAndAcrossTargets(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "profile", "config.yaml")
	work := filepath.Join(t.TempDir(), "work")
	owned, err := consoleprofile.Open(profile)
	if err != nil {
		t.Fatal(err)
	}
	contents := []byte("version: 1\nlistener: {address: '127.0.0.1:0'}\ntrace-workspace: {max-bytes: 128KiB, idle-ttl: 1h}\n")
	writeErr := os.WriteFile(owned.ConfigPath, contents, 0600)
	closeErr := owned.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "traces", "single-attempt-success.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte(`"consoleCompatibilityVersion":"1.0.0-beta.10-SNAPSHOT"`),
		[]byte(`"consoleCompatibilityVersion":`+strconv.Quote(release.ProductVersion())), 1)
	const traceID = "trace-single-attempt-success"
	const ndjson = "application/x-ndjson"
	const jsonMedia = "application/json"
	path := func(namespace string) string { return "/uploads/" + namespace }
	save := func(namespace string, overwrite bool) string {
		query := url.Values{"mode": {"save"}, "destination": {namespace}, "traceId": {traceID}, "recordedNamespace": {"default"}}
		if overwrite {
			query.Set("overwrite", "true")
		}
		return path(namespace) + "/import?" + query.Encode()
	}
	targetServer := func(instance *atomic.Value, key string, namespaces ...string) (*httptest.Server, *atomic.Int64) {
		rows := []string{}
		for _, namespace := range namespaces {
			rows = append(rows, fmt.Sprintf(`{"namespace":%q,"generationId":"generation","publicationVersion":null,"tracePersistencePolicy":"ALWAYS","missionTimeout":"5s"}`, namespace))
		}
		var probeCount atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(applicationclient.APIKeyHeader) != key {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if !strings.HasSuffix(r.URL.Path, "/instance") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			probeCount.Add(1)
			id := instance.Load().(string)
			w.Header().Set(applicationclient.InstanceIDHeader, id)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"instanceId":%q,"consoleCompatibilityVersion":%q,"observedAt":"2026-07-25T12:00:00Z","liveMonitoringAvailable":false,"namespaces":[%s]}`,
				id, release.ProductVersion(), strings.Join(rows, ","))
		}))
		t.Cleanup(server.Close)
		return server, &probeCount
	}
	var firstID, secondID atomic.Value
	firstID.Store(javaInstanceID)
	secondID.Store("22222222-2222-4222-8222-222222222222")
	keyA, keyB := strings.Repeat("a", 32), strings.Repeat("b", 32)
	first, firstProbes := targetServer(&firstID, keyA, "default", "alternate")
	second, _ := targetServer(&secondID, keyB, "default")
	local := startPairedSavedConsole(t, profile, work)
	connect := func(server, key string) {
		t.Helper()
		payload := []byte(fmt.Sprintf(`{"targetAddress":%q,"applicationKey":%q}`, server, key))
		local.call(t, "POST", "/target/connect", payload, jsonMedia, 200)
	}
	local.call(t, "POST", "/artifacts/import", raw, ndjson, 200, "IMPORTED")
	local.call(t, "POST", save("default", false), raw, ndjson, 503, "TARGET_UNAVAILABLE")
	connect(first.URL, keyA)
	local.call(t, "POST", path("default")+"/list", nil, jsonMedia, 200, `"uploads":[]`)
	before := firstProbes.Load()
	local.call(t, "POST", path("alternate")+"/import?mode=preview", raw, ndjson, 200, `"proposedDestination":"default"`, "alternate")
	local.call(t, "POST", save("default", false), raw, ndjson, 200, "SAVED_UPLOAD")
	if firstProbes.Load() < before+2 {
		t.Fatal("preview and Save did not each freshly probe the authenticated target")
	}
	local.call(t, "POST", save("alternate", false), raw, ndjson, 200)
	local.call(t, "POST", path("default")+"/import?mode=preview", bytes.Repeat([]byte("a"), 129<<10), ndjson, 413, "LIMIT_EXCEEDED")
	firstID.Store("33333333-3333-4333-8333-333333333333")
	local.call(t, "POST", save("default", true), raw, ndjson, 409, "TARGET_CHANGED")
	connect(second.URL, keyB)
	local.call(t, "POST", path("default")+"/list", nil, jsonMedia, 200, traceID)
	local.call(t, "POST", save("default", false), raw, ndjson, 409, "ARTIFACT_ALREADY_EXISTS")
	local.call(t, "POST", path("alternate")+"/list", nil, jsonMedia, 200, traceID)
	local.call(t, "POST", save("alternate", true), raw, ndjson, 403, "TARGET_ACCESS_BLOCKED")
	second.Close()
	local.call(t, "POST", save("default", true), raw, ndjson, 503, "TARGET_UNAVAILABLE")
	local.stop()
	local = startPairedSavedConsole(t, profile, work)
	local.call(t, "POST", "/uploads/namespaces", nil, jsonMedia, 200, `"namespaces":["alternate","default"]`)
	local.call(t, "POST", path("default")+"/list", nil, jsonMedia, 200, traceID)
	item := "/" + traceID
	local.call(t, "POST", path("default")+item+"/inspect", nil, jsonMedia, 200, "SAVED_UPLOAD", `"entryNamespace":"default"`)
	local.call(t, "POST", path("default")+item+"/analysis/records", []byte(`{"pageSize":1}`), jsonMedia, 200, "SAVED_UPLOAD", `"hasMore":true`)
	local.call(t, "POST", "/traces/analysis/summary", []byte(fmt.Sprintf(`{"source":"IMPORTED","traceId":%q}`, traceID)), jsonMedia, 404)
	response, actual := local.call(t, "GET", path("default")+item+"/raw", nil, "", 200)
	if !bytes.Equal(actual, raw) || response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("Content-Disposition") != `attachment; filename="trace.ndjson"` {
		t.Fatal("offline raw download changed bytes or safe attachment headers")
	}
	local.call(t, "POST", save("default", true), raw, ndjson, 503, "TARGET_UNAVAILABLE")
	local.call(t, "POST", "/uploads/delete-all", []byte(`{"confirmed":false}`), jsonMedia, 400)
	local.call(t, "POST", "/uploads/delete-all", []byte(`{}`), jsonMedia, 400)
	withoutCSRF := local
	withoutCSRF.csrf = ""
	withoutCSRF.call(t, "POST", "/uploads/delete-all", []byte(`{"confirmed":true}`), jsonMedia, 403)
	local.call(t, "POST", path("default")+item+"/delete", nil, jsonMedia, 204)
	local.call(t, "GET", path("default")+item+"/raw", nil, "", 404)
	local.call(t, "POST", "/uploads/delete-all", []byte(`{"confirmed":true}`), jsonMedia, 200, `"deletedCount":1`, `"failedCount":0`)
	local.call(t, "POST", "/uploads/namespaces", nil, jsonMedia, 200, `"namespaces":[]`)
}
