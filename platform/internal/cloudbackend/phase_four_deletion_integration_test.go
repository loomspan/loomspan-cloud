package cloudbackend

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPostgresPhaseFourDeletionAcrossPendingWork(t *testing.T) {
	jar, version := phaseFourPinnedEngine(t)
	fixture := startRetentionIntegrationWithBackend(t, "phase_four_deletion", nil, false,
		func(backend *Backend, traceRoot string) {
			phaseFourStartEngine(t, t.Context(), backend, jar, version, traceRoot)
		})
	ctx := fixture.ctx
	owner := fixture.issuer.bearer(t, testissuer.OwnerEmail)
	manager := fixture.issuer.bearer(t, fixtureMemberEmail)
	public := deletionInterfaces{ctx: ctx, base: fixture.origin, origin: fixture.origin, owner: owner, issuer: fixture.issuer}
	const slug = "pending-work"
	const slow = "3m"
	const fast = "100ms"
	reload := func(interval string) {
		t.Helper()
		fixture.reload("  subscription-permission-check-interval: " + interval + "\n  quota-defaults: {engine-trace-bytes: 0}\n")
	}
	reload(slow)
	namespace := phaseFourCreate(t, public, slug)
	membershipCall(t, ctx, public.base, namespace, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, http.StatusNoContent)
	waitStagePlacement(t, fixture.backend)
	publish := func() publicationReceipt {
		t.Helper()
		phaseFourSetTracePolicy(t, public, namespace)
		stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(public.base, namespace), owner,
			bytes.NewReader(authoredStageSample(t, namespace)))).revision(t, "completed")
		return phaseFourPublish(t, public, fixture.backend, namespace, stage.RevisionID)
	}
	oldVersion := publish().TargetVersion
	creation := func() retentionSelection {
		t.Helper()
		app, err := findApplication(ctx, fixture.state.DB, namespace)
		if err != nil || app.Namespace != namespace || !retainedUUID.MatchString(app.historyID) {
			t.Fatalf("could not observe the application's creation: %v", err)
		}
		return selectionFor(app)
	}
	original := creation()
	diagnostics := public.base + createApplicationPath + "/" + namespace + "/diagnostics"
	ownerReader, closeOwner := openDiagnosticFixtureRelayContext(t, ctx, diagnostics, owner, "owner-original", "")
	defer closeOwner()
	managerReader, closeManager := openDiagnosticFixtureRelayContext(t, ctx, diagnostics, manager, "manager-original", "")
	defer closeManager()
	for _, reader := range []*bufio.Reader{ownerReader, managerReader} {
		connection := readDiagnosticFrame[live.ConnectionFact](t, reader, "console.connection")
		if !connection.Connected {
			t.Fatalf("initial relay did not see the pinned JVM: %+v", connection)
		}
		readDiagnosticFrame[live.Continuity](t, reader, "console.continuity")
	}
	oldRoot := phaseFourReadInvoke(t, phaseFourInvoke(t, public, namespace, owner, "before-delete").body, "before-delete", false)
	index := fixture.backend.proxy.retained.Load()
	oldRun := waitRetainedLookup(t, index, namespace, oldRoot, retainedHit)
	readActivity := func(reader *bufio.Reader, run retainedRun) {
		t.Helper()
		for {
			event := readDiagnosticFrame[live.Activity](t, reader, "loomspan.activity")
			if event.SessionID == run.sessionID && event.TraceID == run.traceID {
				return
			}
		}
	}
	for _, reader := range []*bufio.Reader{ownerReader, managerReader} {
		readActivity(reader, oldRun)
	}
	oldPath := filepath.Join(fixture.engineRoot, oldRun.location.relative)
	oldBytes, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}

	pass := newRetentionPass(fixture.engineRoot, fixture.client, fixture.logger)
	root, err := os.OpenRoot(fixture.engineRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	measure := func(selection retentionSelection, expectedFiles int) retentionUsage {
		t.Helper()
		traces, err := pass.traces.inventory(ctx, root, namespace)
		if err != nil || len(traces.files) != expectedFiles || traces.bytes <= 0 {
			t.Fatalf("could not measure %d retained files: %v", expectedFiles, err)
		}
		packs, err := fixture.client.trimPacks(ctx, selection, 100_000_000)
		if err != nil {
			t.Fatal(err)
		}
		return retentionUsage{retentionObservation{traces.bytes, time.Now().UTC()}, packs}
	}
	checkQuotas := func(usage *retentionUsage) {
		t.Helper()
		assertQuotaRows(t, readQuotaREST(t, fixture, namespace, owner), expectedQuotaRows(0, quotaDefault, "0", quotaDefault, usage))
	}
	prior := measure(original, 1)
	if err := fixture.client.report(ctx, original, prior); err != nil {
		t.Fatal(err)
	}
	checkQuotas(&prior)

	waiting, release := make(chan string, 1), make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	done := make(chan struct{})
	var held bool
	var passErr error
	pass.traces.beforeRemove = func(ctx context.Context, _ *os.Root, name string) error {
		waiting <- name
		waitSignal(ctx, release)
		return ctx.Err()
	}
	go func() {
		defer close(done)
		held, passErr = pass.run(ctx)
	}()
	defer func() { resume(); <-done }()
	select {
	case selected := <-waiting:
		if selected != filepath.Base(oldPath) {
			t.Fatalf("retention selected %q, want the original JVM trace", selected)
		}
	case <-done:
		t.Fatalf("retention ended before the selected unlink: %v\n%s", passErr, fixture.logs.String())
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	deleteAndWait := func() {
		t.Helper()
		response := public.rest(t, http.MethodDelete, namespace, "", owner, "")
		if response.err != nil || response.status != http.StatusAccepted {
			t.Fatalf("public Owner Delete status %d: %v; %s", response.status, response.err, response.body)
		}
		assertDeletionReceipt(t, response.body, namespace)
		eventually(t, "public status reports the namespace absent after cleanup", func() bool {
			status := public.rest(t, http.MethodGet, namespace, "/status", owner, "")
			return status.err == nil && status.status == http.StatusNotFound
		})
	}
	deleteAndWait()
	requireRetentionMissing(t, oldPath)
	if recreated := phaseFourCreate(t, public, slug); recreated != namespace {
		t.Fatalf("recreated namespace = %q, want %q", recreated, namespace)
	}
	replacement := creation()
	if replacement == original {
		t.Fatal("same-slug Create reused the original creation ID")
	}
	publicRead := membershipCall(t, ctx, public.base, namespace, manager, http.MethodGet, "/status", "")
	publicRead.want(t, http.StatusNotFound)
	checkQuotas(nil)
	newVersion := publish().TargetVersion
	if newVersion == oldVersion {
		t.Fatal("replacement publication reused the original version")
	}

	// Check both original HTTP responses, without admitting new viewer sessions.
	reload(fast)
	phaseFourExpectRelayEnd(t, managerReader)
	newRoot := phaseFourReadInvoke(t, phaseFourInvoke(t, public, namespace, owner, "after-recreate").body, "after-recreate", false)
	if newRoot == oldRoot {
		t.Fatal("replacement run reused the removed root")
	}
	newRun := waitRetainedLookup(t, index, namespace, newRoot, retainedHit)
	readActivity(ownerReader, newRun)
	recent := diagnosticHTTP(t, diagnostics+"/activity", http.MethodGet, owner, "", "")
	recent.want(t, http.StatusOK, newRoot)
	if bytes.Contains(recent.body, []byte(oldRoot)) {
		t.Fatal("replacement activity included the deleted creation's root")
	}
	newPath := filepath.Join(fixture.engineRoot, newRun.location.relative)
	newBytes, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	samePath := retainedTestBytes(namespace, oldRoot, oldRun.traceID, "ALWAYS", false)
	if bytes.Equal([]byte(samePath), oldBytes) {
		t.Fatal("same-path fixture must have different valid bytes")
	}
	retainedTestWrite(t, fixture.engineRoot, namespace, filepath.Base(oldPath), samePath)
	current := measure(replacement, 2)
	if err := fixture.client.report(ctx, replacement, current); err != nil {
		t.Fatal(err)
	}
	checkQuotas(&current)
	resume()
	<-done
	if !held || passErr != nil {
		t.Fatalf("authenticated retention pass did not finish with the lock: %t, %v", held, passErr)
	}
	assertRetentionLog(t, fixture.logs.String(), "Application retention failed", namespace, "retention trim-packs returned HTTP 409")
	delayed := prior
	delayed.Engine.MeasuredAt = current.Engine.MeasuredAt.Add(time.Minute)
	delayed.Packs.MeasuredAt = current.Packs.MeasuredAt.Add(time.Minute)
	if err := fixture.client.report(ctx, original, delayed); err == nil || !strings.Contains(err.Error(), "HTTP 409") {
		t.Fatalf("later timestamp for old-creation report did not yield HTTP 409: %v", err)
	}
	checkQuotas(&current)
	requireRetentionContents(t, oldPath, samePath)
	requireRetentionContents(t, newPath, string(newBytes))
	verifyRetainedDetail(t, retainedREST(ctx, public.base, owner, namespace, "/"+newRoot, http.MethodGet, ""), namespace, newRoot, newRun.traceID)

	reload(slow)
	deleteAndWait()
	reload(fast)
	phaseFourExpectRelayEnd(t, ownerReader)
	t.Logf("Public Delete/Create advanced %s from publication %s to %s; original SSE responses reached both permission outcomes and stale mTLS retention preserved replacement trace bytes and quotas", namespace, oldVersion, newVersion)
}

func phaseFourExpectRelayEnd(t *testing.T, reader *bufio.Reader) {
	t.Helper()
	if fact := readDiagnosticConnectionReason(t, reader, "application_access_lost"); fact.Connected {
		t.Fatal("relay reported access loss while still connected")
	}
	remaining, err := io.ReadAll(reader)
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("relay did not reach EOF after loss of access: %v", err)
	}
	if len(bytes.TrimSpace(remaining)) != 0 {
		t.Fatal("relay sent more events after reporting access loss")
	}
}
