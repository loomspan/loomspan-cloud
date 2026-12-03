package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
	"github.com/loomspan/loomspan-cloud/platform/internal/workspace"
)

func runRetainedChromium(t *testing.T, ctx context.Context, issuer *restIssuer, base, namespace, wrongApp,
	first, second, firstTrace, secondTrace, firstPath, secondPath string, index *retainedRuns,
	resume func(), ticks chan<- time.Time, fault *atomic.Bool,
) {
	t.Helper()
	firstBytes, err := os.ReadFile(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := os.ReadFile(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Clone(firstBytes)
	damaged[bytes.IndexByte(damaged, '\n')+1] = '!'
	held := secondPath + ".fixture-held"
	defer func() {
		if _, err := os.Stat(held); err == nil {
			if err := os.Rename(held, secondPath); err != nil {
				t.Error(err)
			}
		}
	}()

	reconcile := func(ctx context.Context, status retainedLookupStatus) error {
		select {
		case ticks <- time.Now():
		case <-ctx.Done():
			return ctx.Err()
		}
		return waitRetainedBrowserState(ctx, func() bool {
			_, got := index.lookup(namespace, second)
			return got == status
		})
	}
	bearer := func(email string) string {
		return signREST(t, issuer.key, testissuer.Claims(issuer.url, email, time.Now(), 5*time.Minute))
	}
	owner := bearer("Owner@Example.com")
	controller := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		ctx, stop := context.WithTimeout(r.Context(), 5*time.Second)
		defer stop()
		var err error
		switch r.URL.Path {
		case "/resume":
			resume()
			err = waitRetainedBrowserState(ctx, func() bool { return !index.snapshot(namespace).loading })
		case "/remove-second":
			err = os.Rename(secondPath, held)
		case "/prune-second":
			err = reconcile(ctx, retainedAbsent)
		case "/restore-second":
			err = os.Rename(held, secondPath)
			if err == nil {
				err = reconcile(ctx, retainedHit)
			}
		case "/damage-first":
			err = os.WriteFile(firstPath, damaged, 0600)
		case "/restore-first":
			err = os.WriteFile(firstPath, firstBytes, 0600)
		case "/arm-read-failure":
			fault.Store(true)
		case "/disarm-read-failure":
			fault.Store(false)
		case "/revoke":
			path := base + createApplicationPath + "/" + namespace + "/members?email=" + url.QueryEscape(fixtureMemberEmail)
			req, requestErr := http.NewRequestWithContext(ctx, http.MethodDelete, path, nil)
			if requestErr == nil {
				req.Header.Set("Authorization", owner)
				result := sendStage(http.DefaultClient, req)
				if result.status != 204 || result.err != nil {
					err = fmt.Errorf("fixture revocation returned %d: %w", result.status, result.err)
				}
			} else {
				err = requestErr
			}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err != nil {
			t.Errorf("browser fixture controller %s: %v", r.URL.Path, err)
			http.Error(w, "fixture operation failed", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer controller.Close()

	descriptor, err := json.Marshal(map[string]string{
		"origin": base, "issuer": issuer.url, "controller": controller.URL, "application": namespace, "otherApplication": wrongApp,
		"first": first, "second": second, "firstTrace": firstTrace, "secondTrace": secondTrace,
		"managerToken": strings.TrimPrefix(bearer(fixtureMemberEmail), "Bearer "),
		"callerToken":  strings.TrimPrefix(bearer(fixtureCallerEmail), "Bearer "),
		"firstHash":    fmt.Sprintf("%x", sha256.Sum256(firstBytes)),
		"secondHash":   fmt.Sprintf("%x", sha256.Sum256(secondBytes)),
		"damagedHash":  fmt.Sprintf("%x", sha256.Sum256(damaged)),
	})
	if err != nil {
		t.Fatal("could not encode signed browser fixture")
	}
	// The protected transient directory gives the descriptor owner-only access
	// on both Windows and Unix. It is outside Playwright's output directory.
	work, err := workspace.Open(filepath.Join(t.TempDir(), "signed-browser"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := errors.Join(work.Cleanup(), work.Close()); err != nil {
			t.Error(err)
		}
	}()
	path := filepath.Join(work.Transient, "browser-fixture.json")
	if err := os.WriteFile(path, descriptor, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "node", "web/node_modules/@playwright/test/cli.js", "test",
		"--config", "web/playwright.config.ts", "--workers=1", "--trace", "off", "cloud-retained-runs.spec.ts")
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "LOOMSPAN_BROWSER_RETAINED_FIXTURE="+path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("signed Chromium retained-run workflow failed: %v\n%s", err, output)
	}
	t.Logf("Signed Chromium exercised the real replacement backend and retained originals:\n%s", output)
}

func waitRetainedBrowserState(ctx context.Context, ready func() bool) error {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !ready() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
	return nil
}
