package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestRestartRealJavaIntegration(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restart_java")
	tls := makeStageTLS(t)
	peer, logDir, _ := launchStageJava(t, ctx, jar, tls, "")
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	engine := tls.client(t, peer, backend.proxy.expectedVersion)
	source := make(publicationPodSource)
	setStageObserver(backend, engine, source.run)
	issuer := newRESTIssuer(t)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	pod := publicationPod("restart-java", false)
	pod.Ready = true
	source.update(t, pod)
	waitStagePlacement(t, backend)
	snapshot := func(namespace string) applicationclient.NamespacePublication {
		t.Helper()
		instance, err := engine.Probe(ctx, consoleKey(stageKey))
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range instance.Namespaces {
			if row.Namespace == namespace {
				return row
			}
		}
		t.Fatalf("no active namespace %s", namespace)
		return applicationclient.NamespacePublication{}
	}
	setRelease := func(namespace, value string) {
		t.Helper()
		settingRequest(t, ctx, base, namespace, bearer, "/variables", `{"name":"release","value":"`+value+`"}`).want(t, 204)
	}
	leaf, err := os.ReadFile(filepath.Join("testdata", "staging", "echo-authored.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	setup := func(slug, value string) (string, []byte, string, publicationReceipt) {
		t.Helper()
		namespace := createStageApplication(t, ctx, base, bearer, slug)
		setRelease(namespace, value)
		authored := strings.Replace(string(leaf), "release: staged", "release: {$var: release}", 1)
		pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/echo-authored.yaml", authored})
		stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(pack))).revision(t, "completed")
		if !stage.Validation.EngineReport.Valid || len(stage.Validation.MissingVariables) != 0 {
			t.Fatalf("variable-bearing pack validation: %+v", stage.Validation)
		}
		published := publicationCall(ctx, http.MethodPost, base, namespace, bearer, stage.RevisionID).receipt(t, 200, publicationSucceeded)
		eventually(t, "Java publication is routed", func() bool { _, ok := backend.InvokeTarget(namespace); return ok })
		return namespace, pack, stage.RevisionID, published
	}
	first, pack, revision, published := setup("sales", "original")
	other, _, _, _ := setup("records", "independent")
	firstBefore, otherBefore := snapshot(first), snapshot(other)
	historyFixture := reviewedPackFixture{ctx: ctx, base: base, owner: bearer, namespace: first}
	history := readRetainedHistory(t, historyFixture, "").Published
	if len(history) != 1 || !history[0].Current {
		t.Fatalf("initial history = %+v", history)
	}
	markerCount := func() int {
		data, _ := os.ReadFile(filepath.Join(logDir, "java.log"))
		return bytes.Count(data, []byte("MILESTONE_EXECUTOR_STARTED slow"))
	}
	invoke := func(namespace, input string) publishHTTPResult {
		return invokeCall(ctx, base, namespace, bearer, strings.NewReader(`{"skill":"echo","input":{"text":"`+input+`"}}`))
	}
	assertResult := func(result publishHTTPResult, want string) {
		t.Helper()
		result.want(t, http.StatusOK)
		var body struct{ Result, SessionID string }
		if err := json.Unmarshal(result.body, &body); err != nil || body.Result != want || body.SessionID == "" {
			t.Fatalf("Invoke = %s, want %s with session: %v", result.body, want, err)
		}
	}
	count := markerCount()
	admitted := make(chan publishHTTPResult, 1)
	go func() { admitted <- invoke(first, "slow") }()
	eventually(t, "Java admitted the original slow invocation", func() bool { return markerCount() == count+1 })
	setRelease(first, "replacement")
	settingRequest(t, ctx, base, first, bearer, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`).want(t, 204)
	settingRequest(t, ctx, base, first, bearer, "/settings/mission-timeout", `{"override":"20s"}`).want(t, 204)
	result := reviewedPublicationResponse(sendStage(http.DefaultClient, historyFixture.request(ctx, first, "/restart", "")))
	restarted := result.operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	if restarted.RequestID == published.RequestID || restarted.Operation != publicationOperationRestart || restarted.TargetVersion != published.TargetVersion {
		t.Fatalf("same-version Restart = %+v", restarted)
	}
	byID := publicationCall(ctx, http.MethodGet, base, first, bearer, restarted.RequestID).
		operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	if byID.RequestID != restarted.RequestID || byID.Operation != restarted.Operation || byID.TargetVersion != restarted.TargetVersion {
		t.Fatalf("Restart GET = %+v", byID)
	}
	current := snapshot(first)
	if current.GenerationID == firstBefore.GenerationID || current.PublicationVersion == nil ||
		*current.PublicationVersion != published.TargetVersion || current.MissionTimeout != "20s" || current.TracePersistencePolicy != "ALWAYS" ||
		snapshot(other).GenerationID != otherBefore.GenerationID {
		t.Fatal("Restart did not replace only the requested generation with saved settings")
	}
	assertResult(invoke(first, "new"), "replacement/new")
	assertResult(invoke(other, "other"), "independent/other")
	select {
	case result := <-admitted:
		assertResult(result, "original/slow")
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if javaValidateCalls(logDir) != 4 || javaPublishCalls(logDir) != 3 {
		t.Fatalf("Java calls after Restart: Validate %d, Publish %d", javaValidateCalls(logDir), javaPublishCalls(logDir))
	}
	source.update(t)
	eventually(t, "offline Java pack reads", func() bool { _, ok := backend.PlacementTarget(); return !ok })
	after := readRetainedHistory(t, historyFixture, "").Published
	if len(after) != 1 || after[0] != history[0] {
		t.Fatalf("Restart changed original publication history: %+v, before %+v", after, history)
	}
	verifyPackDownload(t, historyFixture, "stagedRevisionId", revision, pack)
	verifyPackDownload(t, historyFixture, "publicationVersion", published.TargetVersion, pack)
}
