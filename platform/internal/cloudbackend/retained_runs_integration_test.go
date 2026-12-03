package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPostgresRetainedRunsRealJavaIntegration(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "retained_runs_java")
	tls := makeStageTLS(t)
	issuer := newRESTIssuer(t)
	traceRoot := t.TempDir()
	deps := StartupDependencies{IssuerTransport: issuer.server.Client().Transport, PackRoot: t.TempDir(), EngineTraceRoot: traceRoot}
	logger := slog.New(slog.DiscardHandler)

	startBackend := func(peer, podID string, admit <-chan struct{}, deps StartupDependencies) (*Backend, string, func()) {
		t.Helper()
		backend := New()
		backend.proxy.expectedVersion = stageFrameworkVersion(t)
		engine := tls.client(t, peer, backend.proxy.expectedVersion)
		setStageObserver(backend, engine, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
			if !waitSignal(ctx, admit) {
				return
			}
			pod := publicationPod(podID, false)
			pod.Ready = true
			update(map[string]EnginePod{pod.UID: pod}, true)
			<-ctx.Done()
		})
		ready, stop := serveFixture(t, ctx, backend, fixture, deps, logger, issuer.url)
		waitForStatus(t, ctx, ready, http.StatusOK)
		return backend, strings.TrimSuffix(ready, ReadinessPath), stop
	}

	peer, logDir, stopEngine := launchStageJava(t, ctx, jar, tls, traceRoot)
	admit := make(chan struct{})
	close(admit)
	backend, base, stopBackend := startBackend(peer, "retained-first", admit, deps)
	owner := issuer.bearer(t, "Owner@Example.com")
	namespace := createStageApplication(t, ctx, base, owner, "retained")
	setPolicy := func(policy string) {
		t.Helper()
		body := fmt.Sprintf(`{"tracePersistencePolicy":%q}`, policy)
		url := base + strings.Replace(tracePolicyPath, "{applicationId}", namespace, 1)
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", owner)
		req.Header.Set("Content-Type", "application/json")
		response := sendStage(http.DefaultClient, req)
		if response.err != nil || response.status != http.StatusNoContent {
			t.Fatalf("write %s trace policy got status %d: %v", policy, response.status, response.err)
		}
	}
	setPolicy("ALWAYS")
	waitStagePlacement(t, backend)
	sample := authoredStageSample(t, namespace)
	stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), owner, bytes.NewReader(sample))).revision(t, "completed")
	publicationCall(ctx, http.MethodPost, base, namespace, owner, stage.RevisionID).receipt(t, http.StatusOK, publicationSucceeded)
	var firstInstance string
	eventually(t, "authenticated real invoke placement", func() bool {
		target, ok := backend.InvokeTarget(namespace)
		if ok {
			firstInstance = target.Identity.InstanceID
		}
		return ok
	})

	invoke := func(text string) publishHTTPResult {
		return invokeCall(ctx, base, namespace, owner, strings.NewReader(fmt.Sprintf(`{"skill":"echo","input":{"text":%q}}`, text)))
	}
	first := make(chan publishHTTPResult, 1)
	go func() { first <- invoke("cancel-caller") }()
	eventually(t, "first echo entered the real Java executor", func() bool {
		log, err := os.ReadFile(filepath.Join(logDir, "java.log"))
		return err == nil && bytes.Contains(log, []byte("MILESTONE_EXECUTOR_STARTED cancel-caller"))
	})
	second := invoke("overlap")
	readID := func(response publishHTTPResult, want string) string {
		t.Helper()
		response.want(t, http.StatusOK)
		var fields map[string]json.RawMessage
		var session, result string
		if err := json.Unmarshal(response.body, &fields); err != nil || len(fields) != 2 ||
			json.Unmarshal(fields["sessionId"], &session) != nil || !retainedUUID.MatchString(session) ||
			json.Unmarshal(fields["result"], &result) != nil || result != "staged/"+want {
			t.Fatalf("invoke with execution views off returned an unexpected payload: %s", response.body)
		}
		return session
	}
	secondID := readID(second, "overlap")
	var firstID string
	select {
	case reply := <-first:
		firstID = readID(reply, "cancel-caller")
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if firstID == secondID {
		t.Fatal("concurrent Java calls returned the same root session ID")
	}

	index := backend.proxy.retained.Load()
	type storedRun struct {
		run  retainedRun
		hash [sha256.Size]byte
	}
	observed := make(map[string]storedRun)
	for _, session := range []string{firstID, secondID} {
		run := waitRetainedLookup(t, index, namespace, session, retainedHit)
		if run.sessionID != session || run.namespace != namespace || !retainedUUID.MatchString(run.traceID) ||
			run.EntrySkill != namespace+":echo" || run.Outcome != "SUCCEEDED" || run.StartedAt.IsZero() || run.Elapsed <= 0 ||
			run.location.relative != filepath.Join(namespace, retainedTestFilename(session, run.traceID)) {
			t.Fatalf("indexed Java run has the wrong identity or summary: %+v", run)
		}
		raw, err := os.ReadFile(filepath.Join(traceRoot, run.location.relative))
		if err != nil || !bytes.Contains(raw, []byte(`"persistencePolicy":"ALWAYS"`)) {
			t.Fatalf("finalized Java trace missing its original policy: %v", err)
		}
		observed[session] = storedRun{run, sha256.Sum256(raw)}
	}
	a, b := observed[firstID].run, observed[secondID].run
	if a.traceID == b.traceID || b.StartedAt.Before(a.StartedAt) || !b.StartedAt.Before(a.StartedAt.Add(a.Elapsed)) {
		t.Fatalf("Java trace evidence does not establish concurrent distinct runs: %v / %v", a.StartedAt, b.StartedAt)
	}
	setPolicy("NEVER")
	stopBackend()
	stopEngine()

	replacementPeer, _, stopReplacementEngine := launchStageJava(t, ctx, jar, tls, traceRoot)
	defer stopReplacementEngine()
	scanning, resume := make(chan struct{}), make(chan struct{})
	gate := make(chan struct{})
	deps.retainedAfterNamespace = func(ctx context.Context, scanned string) {
		if scanned == namespace {
			close(scanning)
			waitSignal(ctx, resume)
		}
	}
	replacement, _, stopReplacement := startBackend(replacementPeer, "retained-second", gate, deps)
	defer stopReplacement()
	awaitSignal(t, scanning)
	rebuilt := replacement.proxy.retained.Load()
	if rebuilt == index || replacement.EngineObservations().Current != nil || !rebuilt.snapshot(namespace).loading {
		t.Fatal("replacement readiness must precede scan completion and authenticated engine connection")
	}
	verifyFiles := func() {
		t.Helper()
		for id, previous := range observed {
			run := waitRetainedLookup(t, rebuilt, namespace, id, retainedHit)
			raw, err := os.ReadFile(filepath.Join(traceRoot, run.location.relative))
			if err != nil || run.traceID != previous.run.traceID || run.RetainedSummary != previous.run.RetainedSummary ||
				run.location.relative != previous.run.location.relative || sha256.Sum256(raw) != previous.hash {
				t.Fatalf("rebuilt Java run or durable bytes changed across process and policy change: %+v, %v", run, err)
			}
		}
	}
	verifyFiles()
	close(resume)
	waitRetainedLookup(t, rebuilt, namespace, retainedTestID(1), retainedAbsent)
	close(gate)
	eventually(t, "replacement established a different authenticated Java instance", func() bool {
		observation := replacement.EngineObservations().Current
		return observation != nil && observation.Connected && observation.Instance.InstanceID != firstInstance
	})
	verifyFiles()
	stopReplacement()

	shutdownScan := make(chan struct{})
	deps.retainedAfterNamespace = func(ctx context.Context, scanned string) {
		if scanned == namespace {
			close(shutdownScan)
			<-ctx.Done()
		}
	}
	unconnected, _, stopWhileLoading := startBackend(replacementPeer, "retained-shutdown", make(chan struct{}), deps)
	awaitSignal(t, shutdownScan)
	if retained := unconnected.proxy.retained.Load(); retained == nil || !retained.snapshot(namespace).loading {
		t.Fatal("expected shutdown to begin while the initial pass is paused")
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		stopWhileLoading()
	}()
	awaitSignal(t, stopped)
	t.Logf("Rebuilt two distinct, overlapping Java echo runs for %s after setting NEVER and replacing Go and Java", namespace)
}
