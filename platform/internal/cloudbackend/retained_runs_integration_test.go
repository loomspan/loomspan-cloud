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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/webassets"
	"github.com/loomspan/loomspan-cloud/platform/internal/webhost"
)

func TestPostgresRetainedRunsRealJavaIntegration(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	chromium := os.Getenv("LOOMSPAN_TEST_RETAINED_CHROMIUM") == "1"
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "retained_runs_java")
	tls := makeStageTLS(t)
	issuer := newRESTIssuer(t)
	traceRoot := t.TempDir()
	deps := StartupDependencies{IssuerTransport: issuer.server.Client().Transport, PackRoot: t.TempDir(),
		EngineTraceRoot: traceRoot, ManualUploadsRoot: t.TempDir()}
	logger := slog.New(slog.DiscardHandler)

	startBackend := func(peer, podID string, admit <-chan struct{}, deps StartupDependencies) (*Backend, string, func()) {
		t.Helper()
		backend := New()
		if chromium {
			assets, err := webassets.Embedded()
			if err != nil {
				t.Fatal(err)
			}
			backend.browser = webhost.StaticHandler(assets, backend.browserIssuerOrigin)
		}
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
	membershipCall(t, ctx, base, namespace, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	membershipCall(t, ctx, base, namespace, owner, http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, 204)
	wrongApp := createStageApplication(t, ctx, base, owner, "retained-other")
	membershipCall(t, ctx, base, wrongApp, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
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
	verifyPublic := func(base, bearer, id string, previous retainedRun, hash [sha256.Size]byte) {
		t.Helper()
		verifyRetainedDetail(t, retainedREST(ctx, base, bearer, namespace, "/"+id, http.MethodGet, ""), namespace, id, previous.traceID)
		original := retainedREST(ctx, base, bearer, namespace, "/"+id+"/raw", http.MethodGet, "")
		original.want(t, 200)
		if sha256.Sum256(original.body) != hash {
			t.Fatal("public retained route changed original Java bytes")
		}
		mcp := fixtureMCP(t, reviewedPackFixture{ctx: ctx, base: base, issuer: issuer}, fixtureMemberEmail)
		call := retainedMCPCall(t, ctx, mcp)
		lookup := mcpDecode[savedMCPEnvelope[retainedMCPList]](t, call("LOOMSPAN_list_traces",
			mcpArgs{"applicationId": namespace, "sources": []string{"RETAINED_RUN"}, "sessionId": id})).Result
		if len(lookup.Items) != 1 || lookup.Items[0].TraceID != previous.traceID || lookup.Items[0].SessionID != id {
			t.Fatalf("public MCP lookup did not select the Java root: %+v", lookup)
		}
		requireRetainedMCPSuccess(t, call("LOOMSPAN_get_trace", mcpArgs{"applicationId": namespace, "source": "RETAINED_RUN", "traceId": previous.traceID}))
		_ = verifyRetainedRanges(t, call, mcpArgs{
			"applicationId": namespace, "source": "RETAINED_RUN", "traceId": previous.traceID, "maxBytes": max(1, len(original.body)/3),
		}, id, original.body)
	}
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
		verifyPublic(base, issuer.bearer(t, fixtureMemberEmail), session, run, sha256.Sum256(raw))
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
	firstCandidate, resume, ticks := make(chan string, 1), make(chan struct{}), make(chan time.Time, 1)
	resumeScan := sync.OnceFunc(func() { close(resume) })
	gate := make(chan struct{})
	var firstScan sync.Once
	var readFailure atomic.Bool
	deps.retainedTicks = ticks
	deps.retainedWrapOriginal = func(file *os.File) retainedReader {
		if readFailure.Load() {
			return &lateRetainedReadFailure{File: file, remaining: 85}
		}
		return file
	}
	deps.retainedAfterCandidate = func(ctx context.Context, scanned, filename string) {
		if scanned == namespace {
			firstScan.Do(func() {
				firstCandidate <- strings.SplitN(filename, ".", 2)[0]
				waitSignal(ctx, resume)
			})
		}
	}
	replacement, replacementBase, stopReplacement := startBackend(replacementPeer, "retained-second", gate, deps)
	defer stopReplacement()
	firstID = receiveRetainedCandidate(t, ctx, firstCandidate)
	for id := range observed {
		if id != firstID {
			secondID = id
		}
	}
	rebuilt := replacement.proxy.retained.Load()
	if rebuilt == index || replacement.EngineObservations().Current != nil || !rebuilt.snapshot(namespace).loading {
		t.Fatal("replacement readiness must precede scan completion and authenticated engine connection")
	}
	manager := issuer.bearer(t, fixtureMemberEmail)
	verifyPublic(replacementBase, manager, firstID, observed[firstID].run, observed[firstID].hash)
	retainedREST(ctx, replacementBase, manager, namespace, "/"+secondID, http.MethodGet, "").want(t, 503, "RUN_HISTORY_LOADING")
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
	if chromium {
		originalPath := filepath.Join(traceRoot, observed[firstID].run.location.relative)
		secondPath := filepath.Join(traceRoot, observed[secondID].run.location.relative)
		runRetainedChromium(t, ctx, issuer, replacementBase, namespace, wrongApp,
			firstID, secondID, observed[firstID].run.traceID, observed[secondID].run.traceID,
			originalPath, secondPath, rebuilt, resumeScan, ticks, &readFailure)
	}
	resumeScan()
	waitRetainedLookup(t, rebuilt, namespace, retainedTestID(1), retainedAbsent)
	verifyFiles()
	close(gate)
	eventually(t, "replacement established a different authenticated Java instance", func() bool {
		observation := replacement.EngineObservations().Current
		return observation != nil && observation.Connected && observation.Instance.InstanceID != firstInstance
	})
	verifyFiles()
	// Chromium revokes its Manager before leaving. Current Owner access still
	// opens the same originals after the new engine becomes available.
	for id, previous := range observed {
		rest := retainedREST(ctx, replacementBase, issuer.bearer(t, "Owner@Example.com"), namespace, "/"+id+"/raw", http.MethodGet, "")
		rest.want(t, 200)
		if sha256.Sum256(rest.body) != previous.hash {
			t.Fatal("replacement served different raw bytes")
		}
	}
	stopReplacement()

	shutdownScan := make(chan struct{})
	deps.retainedAfterCandidate = nil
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
