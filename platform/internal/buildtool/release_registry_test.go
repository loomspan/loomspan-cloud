package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReleaseRegistryChecksExactIndexAndAnonymousAudience(t *testing.T) {
	for _, check := range []struct {
		name      string
		mode      string
		anonymous bool
		missing   bool
	}{
		{name: "authenticated baseline"},
		{name: "anonymous scoped token", anonymous: true},
		{name: "anonymous private", mode: "private", anonymous: true},
		{name: "invalid token audience", mode: "foreign", anonymous: true},
		{name: "different index bytes", mode: "different"},
		{name: "missing authenticated tag", mode: "missing", missing: true},
		{name: "unstructured HTTP 404", mode: "unstructured"},
		{name: "transport failure", mode: "failure"},
	} {
		t.Run(check.name, func(t *testing.T) {
			directory := t.TempDir()
			workload := bundleFixtureReceipt(t, directory, "")
			image := releaseImage{Reference: publicWorkloads + backendImageName + "@" + workload.Backend.IndexDigest, Archive: workload.Backend.Archive, Platforms: workload.Backend.Platforms}
			file, err := os.Open(filepath.Join(directory, image.Archive))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			entries, err := indexOCIArchive(file)
			if err != nil {
				t.Fatal(err)
			}
			var server *httptest.Server
			prefix := "/v2/loomspan/" + backendImageName + "/manifests/"
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/token" {
					if check.anonymous && r.Header.Get("Authorization") != "" {
						t.Error("anonymous registry token request sent credentials")
					}
					if !check.anonymous {
						user, password, ok := r.BasicAuth()
						if !ok || user != "test-user" || password != "test-password" {
							t.Error("wrong authenticated token request")
						}
					}
					if r.URL.Query().Get("scope") != "repository:loomspan/"+backendImageName+":pull" {
						t.Error("wrong token scope")
					}
					if check.mode == "private" {
						w.WriteHeader(http.StatusForbidden)
						return
					}
					_, _ = w.Write([]byte("{\"token\":\"fixture-bearer\"}"))
					return
				}
				if !strings.HasPrefix(r.URL.Path, prefix) {
					http.NotFound(w, r)
					return
				}
				if r.Header.Get("Authorization") != "Bearer fixture-bearer" {
					realm := server.URL + "/token"
					if check.mode == "foreign" {
						realm = "https://example.invalid/token"
					}
					w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer realm=%q,service=%q,scope=%q", realm, "loopback", "repository:loomspan/"+backendImageName+":pull"))
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				locator := strings.TrimPrefix(r.URL.Path, prefix)
				if locator == bundleFixtureProduct {
					switch check.mode {
					case "missing":
						w.WriteHeader(http.StatusNotFound)
						_, _ = w.Write([]byte("{\"errors\":[{\"code\":\"MANIFEST_UNKNOWN\"}]}"))
						return
					case "unstructured":
						http.NotFound(w, r)
						return
					case "failure":
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					locator = workload.Backend.IndexDigest
				}
				hash := strings.TrimPrefix(locator, "sha256:")
				payload, err := readArchiveMetadata(file, entries, "blobs/sha256/"+hash)
				if err != nil {
					t.Errorf("read expected OCI blob: %v", err)
					http.NotFound(w, r)
					return
				}
				if check.mode == "different" {
					payload = append(payload, ' ')
				}
				mediaType := ociManifest
				if locator == workload.Backend.IndexDigest {
					mediaType = ociIndex
				}
				w.Header().Set("Content-Type", mediaType)
				w.Header().Set("Docker-Content-Digest", "sha256:"+digestBytes(payload))
				_, _ = w.Write(payload)
			}))
			defer server.Close()
			registry := newWorkloadReleaseRegistry("test-user", "test-password")
			registry.origin, registry.tokenURL, registry.service = server.URL, server.URL+"/token", "loopback"
			missing, err := registry.verify(context.Background(), image, bundleFixtureProduct, check.anonymous)
			wantError := check.mode != "" && check.mode != "missing"
			if missing != check.missing || (err != nil) != wantError {
				t.Fatalf("registry verification missing=%v err=%v", missing, err)
			}
		})
	}
}

func TestReleaseRegistryRetainedLoopbackCopy(t *testing.T) {
	address, directory := os.Getenv("LOOMSPAN_TEST_RELEASE_REGISTRY"), os.Getenv("LOOMSPAN_TEST_RELEASE_OCI_DIR")
	if address == "" || directory == "" {
		t.Skip("set disposable loopback registry and retained OCI inputs for real skopeo copy")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() || port == "" {
		t.Fatal("real copy is limited to a disposable literal loopback registry with a port")
	}
	executable := os.Getenv("LOOMSPAN_TEST_SKOPEO")
	if executable == "" {
		executable = "skopeo"
	}
	executable, err = exec.LookPath(executable)
	if err != nil {
		t.Fatal(err)
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(directory, workloadReceiptName)
	data, err := readReleaseMetadata(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	var receipt workloadImageReceipt
	if err := decodeReleaseJSON(data, &receipt); err != nil {
		t.Fatal(err)
	}
	refs, err := verifyInstallerReceipt(receiptPath, receipt.CloudVersion, receipt.FrameworkCommit, receipt.FrameworkVersion)
	if err != nil {
		t.Fatal(err)
	}
	registry := newWorkloadReleaseRegistry("", "")
	registry.origin, registry.tokenURL, registry.executable = "http://"+address, "", executable
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	for _, image := range []releaseImage{{refs.Backend, receipt.Backend.Archive, receipt.Backend.Platforms}, {refs.Engine, receipt.Engine.Archive, receipt.Engine.Platforms}} {
		missing, err := registry.verify(ctx, image, receipt.CloudVersion, false)
		if err != nil || !missing {
			t.Fatalf("fixture must start without version tags: missing=%t err=%v", missing, err)
		}
		if err := registry.copy(ctx, image, receipt.CloudVersion, filepath.Join(directory, image.Archive)); err != nil {
			t.Fatal(err)
		}
		missing, err = registry.verify(ctx, image, receipt.CloudVersion, true)
		if err != nil || missing {
			t.Fatalf("anonymous tag/index/platform manifest verification: missing=%t err=%v", missing, err)
		}
		t.Logf("anonymous index %s and both children match retained OCI archive", image.Reference)
	}
}
