package cloudbackend

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func writeRetentionTestTLS(t *testing.T, ca []byte, leaf tls.Certificate) string {
	t.Helper()
	directory := t.TempDir()
	key, err := x509.MarshalPKCS8PrivateKey(leaf.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"ca.crt":  ca,
		"tls.crt": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Certificate[0]}),
		"tls.key": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}),
	} {
		if err := os.WriteFile(filepath.Join(directory, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func serveRetentionTestPeer(t *testing.T, handler http.Handler) (retentionClient, *httptest.Server, stageFixtureTLS, string) {
	t.Helper()
	identity := makePeerFixtureTLS(t, retentionServerName, retentionClientURI)
	serverTLS := writeRetentionTestTLS(t, identity.caPEM, identity.server)
	server := httptest.NewUnstartedServer(handler)
	server.TLS = retentionServerTLS(serverTLS)
	server.StartTLS()
	t.Cleanup(server.Close)
	workerTLS := writeRetentionTestTLS(t, identity.caPEM, identity.management)
	client, err := newRetentionClient(server.URL, workerTLS)
	if err != nil {
		t.Fatal(err)
	}
	return client, server, identity, serverTLS
}

func TestRetentionAPI(t *testing.T) {
	backend := New()
	backend.browser = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "browser")
	})
	inner := backend.retentionHandler(slog.New(slog.DiscardHandler))
	var admitted atomic.Int32
	peer, server, identity, projection := serveRetentionTestPeer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admitted.Add(1)
		inner.ServeHTTP(w, r)
	}))
	if _, err := peer.snapshot(t.Context()); err == nil || !strings.Contains(err.Error(), "503") || admitted.Load() != 1 {
		t.Fatalf("unready snapshot: %v, reached handlers %d times", err, admitted.Load())
	}
	other := makePeerFixtureTLS(t, retentionServerName, retentionClientURI)
	for _, tc := range []struct {
		name, serverName string
		chain            []tls.Certificate
	}{
		{"app bearer without TLS identity", retentionServerName, nil},
		{"trusted wrong workload identity", retentionServerName, []tls.Certificate{identity.issueClient(4, "spiffe://loomspan-cloud/management/backend")}},
		{"unrelated issuer", retentionServerName, []tls.Certificate{other.management}},
		{"wrong hostname", "wrong.fixture.invalid", []tls.Certificate{identity.management}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := &http.Transport{TLSClientConfig: &tls.Config{
				RootCAs: identity.roots, Certificates: tc.chain, ServerName: tc.serverName,
				MinVersion: tls.VersionTLS12,
			}}
			defer transport.CloseIdleConnections()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+retentionPrefix+"/snapshot", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer application-fixture")
			if res, err := (&http.Client{Transport: transport}).Do(req); err == nil {
				res.Body.Close()
				t.Fatalf("wrong workload reached private HTTP, status %d", res.StatusCode)
			}
			if admitted.Load() != 1 {
				t.Fatal("invalid authentication reached the private handler")
			}
		})
	}
	for _, handler := range []http.Handler{backend.Handler(), backend.servingHandler()} {
		for _, path := range []string{retentionPrefix, retentionPrefix + "/snapshot", retentionPrefix + "/unknown"} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "browser") {
				t.Fatalf("public retention path %s: %d %s", path, response.Code, response.Body)
			}
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, server.URL+retentionPrefix+"/snapshot", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := peer.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("wrong method served: %d", res.StatusCode)
	}
	backend.runtime.Store(&RuntimeState{})
	for _, body := range []string{"{", "null", "{}", strings.Repeat(" ", retentionMutationLimit) + "{}",
		fmt.Sprintf(`{"namespace":%q,"creationId":%q,"limit":null}`, retainedTestNamespace, retainedTestID(121))} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+retentionPrefix+"/trim-packs", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res, err := peer.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("malformed mutation returned %d", res.StatusCode)
		}
	}

	// A new handshake reloads the projection and fails closed if its required
	// CA vanishes. No request reaches the mux until valid projection returns.
	before := admitted.Load()
	if err := os.Remove(filepath.Join(projection, "ca.crt")); err != nil {
		t.Fatal(err)
	}
	if _, err := peer.snapshot(t.Context()); err == nil || admitted.Load() != before {
		t.Fatal("unusable projection permitted private HTTP")
	}
	if err := os.WriteFile(filepath.Join(projection, "ca.crt"), identity.caPEM, 0600); err != nil {
		t.Fatal(err)
	}
	backend.runtime.Store(nil)
	if _, err := peer.snapshot(t.Context()); err == nil || admitted.Load() != before+1 {
		t.Fatal("new connections did not see the restored certificate projection")
	}
}

func TestRetentionClientSnapshotValidation(t *testing.T) {
	var response atomic.Pointer[string]
	var redirected atomic.Int32
	client, _, _, _ := serveRetentionTestPeer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != retentionPrefix+"/snapshot" {
			redirected.Add(1)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		body := *response.Load()
		if body == "redirect" {
			http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	const defaults = `"defaults":{"engineTraceBytes":0,"packHistoryBytes":20}`
	const empty = `{` + defaults + `,"overrides":{},"skips":[],"creations":[]}`
	valid := fmt.Sprintf(`{"namespace":%q,"creationId":%q}`, retainedTestNamespace, retainedTestID(121))
	invalid := fmt.Sprintf(`{"namespace":"u2-other","creationId":%q}`, "not-a-uuid")
	for name, value := range map[string]string{
		"truncated":              empty[:len(empty)-2],
		"missing defaults":       `{"overrides":{},"skips":[],"creations":[]}`,
		"missing zeros":          strings.Replace(empty, `"engineTraceBytes":0,`, "", 1),
		"null skips":             strings.Replace(empty, `"skips":[]`, `"skips":null`, 1),
		"null creations":         strings.Replace(empty, `"creations":[]`, `"creations":null`, 1),
		"null overrides":         strings.Replace(empty, `"overrides":{}`, `"overrides":null`, 1),
		"null override":          strings.Replace(empty, `"overrides":{}`, `"overrides":{"u2-other":null}`, 1),
		"missing override quota": strings.Replace(empty, `"overrides":{}`, `"overrides":{"u2-other":{"engineTraceBytes":0}}`, 1),
		"negative":               strings.Replace(empty, "Bytes\":0", "Bytes\":-1", 1),
		"bad shape":              strings.Replace(empty, `"overrides":{}`, `"overrides":[]`, 1),
		"duplicate rows":         strings.Replace(empty, `"creations":[]`, `"creations":[`+valid+","+valid+`]`, 1),
		"duplicate UUID":         strings.Replace(empty, `"creations":[]`, `"creations":[`+valid+","+strings.Replace(valid, retainedTestNamespace, "u3-other", 1)+`]`, 1),
		"contradictory":          strings.Replace(empty, `"skips":[],"creations":[]`, fmt.Sprintf(`"skips":[%q],"creations":[%s]`, retainedTestNamespace, valid), 1),
		"invalid second row":     strings.Replace(empty, `"creations":[]`, `"creations":[`+valid+","+invalid+`]`, 1),
		"trailing JSON":          empty + "{}",
		"redirect refused":       "redirect",
	} {
		t.Run(name, func(t *testing.T) {
			response.Store(&value)
			if held, err := newRetentionPass(t.TempDir(), client, slog.New(slog.DiscardHandler)).run(t.Context()); !held || err != nil {
				t.Fatalf("invalid response did not produce a safe skip: %v, %v", held, err)
			}
			if _, err := client.snapshot(t.Context()); err == nil {
				t.Fatal("invalid snapshot was accepted")
			}
		})
	}
	response.Store(new(string))
	body := empty
	response.Store(&body)
	if snapshot, err := client.snapshot(context.Background()); err != nil || len(snapshot.Creations) != 0 || snapshot.Defaults.EngineTraceBytes != 0 {
		t.Fatalf("complete empty snapshot = %+v %v", snapshot, err)
	}
	if redirected.Load() != 0 {
		t.Fatal("a redirect or incomplete snapshot caused an application request")
	}
}
