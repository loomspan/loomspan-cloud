package cloudbackend

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
	"github.com/loomspan/loomspan-cloud/platform/internal/workspace"
)

func TestPostgresApplicationDeletionChromium(t *testing.T) {
	if os.Getenv("LOOMSPAN_TEST_DELETION_CHROMIUM") != "1" {
		t.Skip("set LOOMSPAN_TEST_DELETION_CHROMIUM=1 with current embedded web assets and Chromium")
	}
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if os.Getenv("LOOMSPAN_TEST_PGPORT") == "" || jar == "" {
		t.Fatal("the enabled deletion browser workflow requires disposable PostgreSQL and the pinned JVM")
	}
	t.Run("success", func(t *testing.T) { exerciseDeletionBrowserSuccess(t, jar) })
	t.Run("failure_and_interruption", exerciseDeletionBrowserReservations)
}

func exerciseDeletionBrowserSuccess(t *testing.T, jar string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	address, armTrace, marker, releaseTrace := startFinalTraceWriteGate(t, ctx)
	tls := makeStageTLS(t)
	var direct *applicationclient.Client
	var pause func(bool)
	var dropPublishReply atomic.Bool
	var engineInstance string
	fixture := startRetentionIntegrationWithBackend(t, "deletion_browser", nil, true, func(backend *Backend, traceRoot string) {
		backend.proxy.expectedVersion = stageFrameworkVersion(t)
		locked := struct{ Commit string }{}
		readDrainTestJSON(t, filepath.Join("..", "..", "framework-inputs.lock"), &locked)
		verifyDrainTestJar(t, jar, locked.Commit, backend.proxy.expectedVersion, "")
		peer, _, stop := launchStageJava(t, ctx, jar, tls, traceRoot,
			"-agentlib:jdwp=transport=dt_socket,server=n,suspend=n,address="+address)
		t.Cleanup(stop)
		direct = tls.client(t, peer, backend.proxy.expectedVersion)
		probe, err := direct.Probe(ctx, consoleKey(stageKey))
		if err != nil {
			t.Fatal(err)
		}
		engineInstance = probe.InstanceID
		observed, disconnect := drainObservationPeer(t, tls, peer, &dropPublishReply)
		pause = disconnect
		source, _ := deletionPodWatch(t, drainPodDocument("chromium-writer", "containerd://chromium-writer", false, `{"running":{}}`, "{}"))
		setStageObserver(backend, tls.client(t, observed, backend.proxy.expectedVersion), source)
	})
	waitStagePlacement(t, fixture.backend)
	wires := deletionBrowserInterfaces(t, ctx, fixture)
	owner := wires.connect(t, testissuer.OwnerEmail)
	manager := wires.connect(t, fixtureMemberEmail)
	managerBearer := signREST(t, fixture.issuer.key, testissuer.Claims(fixture.issuer.url, fixtureMemberEmail, time.Now(), 5*time.Minute))
	namespace := createStageApplication(t, ctx, wires.base, wires.owner, "browser-writer")
	sibling := createStageApplication(t, ctx, wires.base, wires.owner, "browser-sibling")
	membershipCall(t, ctx, wires.base, namespace, wires.owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	reviewedPublicationResponse(wires.rest(t, http.MethodPut, namespace, "/settings/trace-policy", wires.owner,
		`{"tracePersistencePolicy":"ALWAYS"}`)).want(t, 204)
	reviewedPublicationResponse(wires.rest(t, http.MethodPut, namespace, "/settings/execution-views", wires.owner,
		`{"executionViewsEnabled":true}`)).want(t, 204)
	app, err := findApplication(ctx, fixture.state.DB, namespace)
	if err != nil {
		t.Fatal(err)
	}
	args := mcpArgs{"applicationId": namespace}
	const denied = "You do not have permission for this application operation."
	reviewedPublicationResponse(wires.rest(t, http.MethodDelete, namespace, "", managerBearer, "")).want(t, 403, denied)
	mcpExpectError(t, wires.mcp(t, manager, "delete_application", args), denied)

	uploadContext, cancelUpload := context.WithCancel(ctx)
	var actions sync.WaitGroup
	defer func() {
		cancelUpload()
		cancel()
		actions.Wait()
	}()
	upload := &deletionGatedReader{ctx: uploadContext, reader: bytes.NewReader(authoredStageSample(t, namespace)),
		entered: make(chan struct{}), release: make(chan struct{})}
	uploadResult := make(chan stageHTTPResult, 1)
	invoked := make(chan publishHTTPResult, 1)
	var publicationVersion, rootSession, traceFile string
	steps := map[string]func(){
		"begin-upload": func() {
			wires.checkLifecycle(t, owner, namespace, ApplicationActive, "not_yet_published")
			request := stageRequest(uploadContext, stageURL(wires.base, namespace), managerBearer, upload)
			request.Header.Set("Expect", "100-continue")
			actions.Go(func() { uploadResult <- sendStage(http.DefaultClient, request) })
			awaitSignal(t, upload.entered)
			eventually(t, "pack upload has acquired admission", func() bool {
				entry := fixture.state.Applications.admissions.acquire(namespace)
				defer entry.releaseReference()
				return entry.writers.Load() != 0
			})
			reviewedPublicationResponse(wires.rest(t, http.MethodDelete, namespace, "", wires.owner, "")).
				want(t, 409, "Application management work is in progress. Retry deletion later.")
			mcpExpectError(t, wires.mcp(t, owner, "delete_application", args), "Application management work is in progress. Retry deletion later.")
		},
		"hold-invocation": func() {
			wires.checkLifecycle(t, owner, namespace, ApplicationActive, "not_yet_published")
			close(upload.release)
			staged := awaitDeletion(t, ctx, uploadResult).revision(t, "completed")
			receipt := publicationCall(ctx, http.MethodPost, wires.base, namespace, wires.owner, staged.RevisionID).
				receipt(t, 200, publicationSucceeded)
			publicationVersion = receipt.TargetVersion
			eventually(t, "published application is eligible", func() bool {
				target, ok := fixture.backend.InvokeTarget(namespace)
				return ok && target.Identity.InstanceID == engineInstance
			})
			armTrace()
			actions.Go(func() {
				invoked <- invokeCall(ctx, wires.base, namespace, wires.owner,
					strings.NewReader(`{"skill":"echo","input":{"text":"browser-held-trace"}}`))
			})
			line := marker()
			session, ok := strings.CutPrefix(line, "TRACE_COMPLETED ")
			if !ok || !retainedUUID.MatchString(session) {
				t.Fatalf("unexpected final trace writer marker: %q", line)
			}
			rootSession = session
			files, err := filepath.Glob(filepath.Join(fixture.engineRoot, namespace, rootSession+".*.execution-trace.ndjson.in-progress"))
			if err != nil || len(files) != 1 {
				t.Fatalf("held invocation trace count = %d, %v", len(files), err)
			}
			traceFile = files[0]
			t.Logf("Pinned JVM held final trace for %s at %s, root session %s", namespace, publicationVersion, rootSession)
		},
		"read-accepted": func() {
			assertDeletionRow(t, ctx, fixture.state.DB, app)
			wires.checkLifecycle(t, owner, namespace, ApplicationDeleting, "temporarily_unavailable")
			wires.checkDiscovery(t, owner, namespace, true)
			eventually(t, "empty generation still waiting on final trace", func() bool {
				snapshot, err := direct.Probe(ctx, consoleKey(stageKey))
				if err != nil || snapshot.InstanceID != engineInstance {
					return false
				}
				for _, row := range snapshot.Namespaces {
					if row.Namespace == namespace && row.PublicationVersion != nil &&
						*row.PublicationVersion != publicationVersion && !row.PriorGenerationsDrained {
						return true
					}
				}
				return false
			})
			pause(true)
			eventually(t, "Go observer disconnected", func() bool { return fixture.backend.EngineObservations().Current == nil })
			wires.checkLifecycle(t, owner, namespace, ApplicationDeleting, "temporarily_unavailable")
			if _, err := os.Stat(traceFile); err != nil {
				t.Fatalf("pending trace disappeared during disconnect: %v", err)
			}
		},
		"finish": func() {
			pause(false)
			eventually(t, "Go observer reconnected to the same JVM", func() bool {
				current := fixture.backend.EngineObservations().Current
				return current != nil && current.Connected && current.Instance.InstanceID == engineInstance
			})
			releaseTrace()
			awaitDeletion(t, ctx, invoked).want(t, 200, `"sessionId":"`+rootSession+`"`, "staged/browser-held-trace")
			eventually(t, "application row released after the final trace", func() bool {
				_, err := findApplication(ctx, fixture.state.DB, namespace)
				return errors.Is(err, sql.ErrNoRows)
			})
			wires.checkDiscovery(t, owner, namespace, false)
			wires.checkDiscovery(t, owner, sibling, true)
			reviewedPublicationResponse(wires.rest(t, http.MethodGet, namespace, "/status", wires.owner, "")).want(t, 404)
			mcpExpectError(t, wires.mcp(t, owner, "get_application_status", args), "Application not found.")
		},
	}
	runDeletionChromium(t, ctx, "success", wires, map[string]string{
		"application": namespace, "sibling": sibling, "managerToken": strings.TrimPrefix(managerBearer, "Bearer "),
	}, steps)
}

func exerciseDeletionBrowserReservations(t *testing.T) {
	fixture := startRetentionIntegration(t, "deletion_browser_stops", nil, true)
	ctx := fixture.ctx
	wires := deletionBrowserInterfaces(t, ctx, fixture)
	owner := wires.connect(t, testissuer.OwnerEmail)
	const failureSlug, interruptionSlug = "browser-failure", "browser-interruption"
	failed, interrupted := fixture.create(t, failureSlug), fixture.create(t, interruptionSlug)
	failedDir := filepath.Join(fixture.engineRoot, failed.Namespace)
	interruptedDir := filepath.Join(fixture.engineRoot, interrupted.Namespace)
	for _, dir := range []string{failedDir, interruptedDir} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "fixture-trace"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	sqlExec(t, fixture.state.DB, `INSERT INTO cloud_application_writers (history_id, pod_uid, instance_id)
		VALUES ($1, 'browser-finished-writer', $2), ($3, 'browser-unconfirmed-writer', $2)`, failed.historyID, jvmOne, interrupted.historyID)
	finished := EngineIdentity{PodUID: "browser-finished-writer", InstanceID: jvmOne}
	fixture.backend.proxy.observer.updatePods(ctx, fixture.logger, nil, true, engineExit{
		identity: finished, containerID: "containerd://browser-finished-writer", finishedAt: time.Now(),
	})
	eventually(t, "failure fixture writer exit persisted", func() bool {
		exited, err := writerExited(ctx, fixture.state.DB, finished)
		return exited && err == nil
	})
	sqlExec(t, fixture.state.DB, `CREATE FUNCTION reject_browser_release() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'disposable browser fixture release failure'; END $$`)
	sqlExec(t, fixture.state.DB, `CREATE TRIGGER reject_browser_release BEFORE DELETE ON cloud_applications
		FOR EACH ROW WHEN (OLD.slug = 'browser-failure') EXECUTE FUNCTION reject_browser_release()`)
	steps := map[string]func(){
		"fail-cleanup": func() {
			result := wires.rest(t, http.MethodDelete, failed.Namespace, "", wires.owner, "")
			reviewedPublicationResponse(result).want(t, 202)
			assertDeletionReceipt(t, result.body, failed.Namespace)
			eventually(t, "late release failure after file cleanup", func() bool {
				log := fixture.logs.String()
				return strings.Contains(log, "Application deletion failed") &&
					strings.Contains(log, `"stage":"release"`) && strings.Contains(log, failed.Namespace)
			})
			if _, err := os.Stat(failedDir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failed deletion should already have removed files: %v", err)
			}
			assertDeletionRow(t, ctx, fixture.state.DB, failed)
			wires.checkLifecycle(t, owner, failed.Namespace, ApplicationDeleting, "not_yet_published")
			wires.checkReserved(t, owner, failed.Namespace, failureSlug)
			wires.checkDiscovery(t, owner, failed.Namespace, true)
		},
		"interrupt-cleanup": func() {
			result := wires.mcp(t, owner, "delete_application", mcpArgs{"applicationId": interrupted.Namespace})
			if result.IsError {
				t.Fatalf("MCP deletion error: %s", result.Text)
			}
			assertDeletionReceipt(t, result.Structured, interrupted.Namespace)
			assertDeletionRow(t, ctx, fixture.state.DB, interrupted)
			restarted, _ := fixture.restart()
			owner = wires.connect(t, testissuer.OwnerEmail)
			assertDeletionRow(t, ctx, stateOf(t, restarted).DB, interrupted)
			wires.checkLifecycle(t, owner, interrupted.Namespace, ApplicationDeleting, "not_yet_published")
			wires.checkReserved(t, owner, interrupted.Namespace, interruptionSlug)
			wires.checkDiscovery(t, owner, interrupted.Namespace, true)
			if _, err := os.Stat(filepath.Join(interruptedDir, "fixture-trace")); err != nil {
				t.Fatalf("cleanup occurred without writer proof: %v", err)
			}
		},
	}
	runDeletionChromium(t, ctx, "failure and interruption", wires,
		map[string]string{"failed": failed.Namespace, "interrupted": interrupted.Namespace}, steps)
}

func deletionBrowserInterfaces(t *testing.T, ctx context.Context, fixture retentionIntegration) deletionInterfaces {
	t.Helper()
	bearer := signREST(t, fixture.issuer.key, testissuer.Claims(fixture.issuer.url, testissuer.OwnerEmail, time.Now(), 5*time.Minute))
	return deletionInterfaces{ctx, fixture.origin, fixture.origin, bearer, fixture.issuer}
}

func runDeletionChromium(t *testing.T, parent context.Context, scenario string, wires deletionInterfaces,
	fields map[string]string, steps map[string]func(),
) {
	t.Helper()
	ctx, cancel := context.WithCancel(parent)
	type checkpoint struct {
		name string
		done chan struct{}
	}
	checkpoints := make(chan checkpoint)
	controller := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := strings.TrimPrefix(request.URL.Path, "/")
		if request.Method != http.MethodPost || steps[name] == nil {
			http.NotFound(writer, request)
			return
		}
		step := checkpoint{name, make(chan struct{})}
		select {
		case checkpoints <- step:
		case <-ctx.Done():
			return
		}
		select {
		case <-step.done:
			writer.WriteHeader(http.StatusNoContent)
		case <-ctx.Done():
		}
	}))
	defer controller.Close()
	defer cancel()
	fields["origin"], fields["issuer"], fields["controller"] = wires.origin, wires.issuer.url, controller.URL
	fields["ownerToken"] = strings.TrimPrefix(wires.owner, "Bearer ")
	descriptor, err := json.Marshal(fields)
	if err != nil {
		t.Fatal("could not encode signed deletion browser fixture")
	}
	work, err := workspace.Open(filepath.Join(t.TempDir(), "deletion-browser"))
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
		"--config", "web/playwright.config.ts", "--workers=1", "--trace", "off", "cloud-application-deletion.spec.ts", "--grep", scenario)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "LOOMSPAN_BROWSER_DELETION_FIXTURE="+path)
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
	completed := make(map[string]bool)
	for {
		select {
		case step := <-checkpoints:
			if completed[step.name] {
				t.Fatalf("repeated browser checkpoint %s", step.name)
			}
			t.Logf("Signed Chromium deletion checkpoint %s", step.name)
			steps[step.name]()
			completed[step.name] = true
			close(step.done)
		case <-done:
			t.Logf("Signed Chromium deletion %s\n%s", scenario, output.String())
			if browserErr != nil || !strings.Contains(output.String(), "1 passed") || len(completed) != len(steps) {
				t.Fatalf("Chromium deletion %s did not complete all checkpoints: %v", scenario, browserErr)
			}
			return
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
