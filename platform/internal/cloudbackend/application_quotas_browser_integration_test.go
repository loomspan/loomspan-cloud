package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/workspace"
)

func TestPostgresApplicationQuotasChromium(t *testing.T) {
	if os.Getenv("LOOMSPAN_TEST_QUOTAS_CHROMIUM") != "1" {
		t.Skip("set LOOMSPAN_TEST_QUOTAS_CHROMIUM=1 with current embedded web assets and Chromium")
	}
	if os.Getenv("LOOMSPAN_TEST_PGPORT") == "" {
		t.Fatal("the enabled quota browser workflow requires the disposable PostgreSQL fixture")
	}
	fixture := startQuotaIntegration(t, "application_quotas_browser", true)
	namespace := fixture.app.Namespace
	original := savedUploadFixtureBytes(t)
	smaller := bytes.TrimSuffix(original, []byte("\n"))
	item := "/" + savedupload.IDForTrace(savedFixtureTraceID)
	report := quotaTestReport()
	current := expectedQuotaRows(0, quotaDefault, quotaDefault, quotaDefault, nil)
	fixture.check(t, namespace, current)
	withOverride := "{manual-upload-bytes: 0, engine-trace-bytes: " + quotaHigh + "}"
	steps := map[string]func(){
		"save-and-report": func() {
			fixture.save(original, savedFixtureTraceID, false).want(t, 200)
			fixture.report(t, report)
			current = expectedQuotaRows(len(original), quotaDefault, quotaDefault, quotaDefault, &report)
		},
		"lower-limit": func() {
			fixture.reload(quotaReloadFields(namespace, withOverride, 21))
			current = expectedQuotaRows(len(original), "0", quotaHigh, "303", &report)
		},
		"invalid": func() {
			fixture.reload(quotaReloadFields(namespace, "{pack-history-bytes: -1}", 22))
			assertQuotaProblems(t, readQuotaREST(t, fixture.retentionIntegration, namespace, fixture.manager), fixture.callMCP(t, namespace))
			fixture.check(t, fixture.other.Namespace, expectedQuotaRows(0, "101", "202", "303", nil))
			current = nil
		},
		"correct": func() {
			fixture.reload(quotaReloadFields(namespace, withOverride, 23))
			current = expectedQuotaRows(len(original), "0", quotaHigh, "303", &report)
		},
		"overwrite": func() {
			fixture.save(smaller, savedFixtureTraceID, true).want(t, 200)
			current = expectedQuotaRows(len(smaller), "0", quotaHigh, "303", &report)
		},
		"restart": func() {
			_, fixture.client = fixture.restart()
			fixture.session = fixture.openMCP(t)
			current = expectedQuotaRows(len(smaller), "0", quotaHigh, "303", nil)
		},
		"report-after-restart": func() {
			report.Engine = retentionObservation{42, report.Packs.MeasuredAt.Add(time.Minute)}
			fixture.report(t, report)
			current = expectedQuotaRows(len(smaller), "0", quotaHigh, "303", &report)
		},
		"delete-upload": func() {
			fixture.sendUpload(http.MethodDelete, item, nil).want(t, 204)
			current = expectedQuotaRows(0, "0", quotaHigh, "303", &report)
		},
		"downgrade": func() {
			fixture.setRole(t, namespace, quotaManager, CallerRole)
			readQuotaREST(t, fixture.retentionIntegration, namespace, fixture.manager).want(t, 403, "You do not have permission")
			mcpExpectError(t, fixture.callMCP(t, namespace), "You do not have permission")
			current = nil
		},
	}

	ctx, cancel := context.WithCancel(fixture.ctx)
	type transition struct {
		name string
		done chan struct{}
	}
	transitions := make(chan transition)
	controller := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if r.Method != http.MethodPost || steps[name] == nil {
			http.NotFound(w, r)
			return
		}
		step := transition{name, make(chan struct{})}
		select {
		case transitions <- step:
		case <-ctx.Done():
			return
		}
		select {
		case <-step.done:
			w.WriteHeader(http.StatusNoContent)
		case <-ctx.Done():
		}
	}))
	t.Cleanup(controller.Close)
	defer cancel()

	descriptor, err := json.Marshal(map[string]string{
		"origin": fixture.origin, "issuer": fixture.issuer.url, "controller": controller.URL,
		"application": namespace, "otherApplication": fixture.other.Namespace,
		"managerToken": strings.TrimPrefix(fixture.manager, "Bearer "), "callerToken": strings.TrimPrefix(fixture.caller, "Bearer "),
		"originalBytes": strconv.Itoa(len(original)), "replacementBytes": strconv.Itoa(len(smaller)),
	})
	if err != nil {
		t.Fatal("could not encode signed quota fixture")
	}
	work, err := workspace.Open(filepath.Join(t.TempDir(), "quota-browser"))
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
		"--config", "web/playwright.config.ts", "--workers=1", "--trace", "off", "cloud-application-quotas.spec.ts")
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "LOOMSPAN_BROWSER_QUOTAS_FIXTURE="+path)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var browserErr error
	go func() {
		browserErr = cmd.Wait()
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()
	for {
		select {
		case step := <-transitions:
			steps[step.name]()
			if current != nil {
				fixture.check(t, namespace, current)
			}
			close(step.done)
		case <-done:
			if browserErr != nil || !strings.Contains(output.String(), "1 passed") {
				t.Fatalf("signed Chromium quota workflow failed: %v\n%s", browserErr, &output)
			}
			t.Logf("Signed Chromium quota workflow:\n%s", &output)
			return
		}
	}
}
