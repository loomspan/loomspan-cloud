package cloudbackend

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestNamespaceDrainPinnedBaselineMissingField(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_DRAIN_BASELINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_DRAIN_BASELINE_JAR to the identified baseline wrapper")
	}
	const commit = "982497f6868dc3a2b5e12346116fca16b028afc0"
	const version = "1.0.0-beta.10-SNAPSHOT"
	verifyDrainTestJar(t, jar, commit, version, "73835da1b78331a6952742e8b44ea51ad017c73c0a4d65b16b623585cb779e6d")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	tls := makeStageTLS(t)
	peer, _, _ := launchStageJavaApplication(t, ctx, jar, tls, "", false)
	engine := tls.client(t, peer, version)
	settings := effectivePublicationSettings(Application{TracePersistence: "ALWAYS"}, cloudconfig.DefaultMissionTimeoutPolicy())
	namespace, publication := "baseline-drain", "first-publication"
	data := stageArchive(t, namespace, "loomspan: {}\n")
	if result := engine.Publish(ctx, namespace, publication, data, settings, nil); result.Disposition != applicationclient.PublishAcknowledged {
		t.Fatalf("baseline Publish = %+v", result)
	}
	_, row := rawDrainInstance(t, ctx, engine, namespace)
	var versionField, generation string
	if err := json.Unmarshal(row["publicationVersion"], &versionField); err != nil || versionField != publication {
		t.Fatalf("baseline did not emit the installed publication: %v", err)
	}
	if err := json.Unmarshal(row["generationId"], &generation); err != nil || generation == "" {
		t.Fatalf("baseline did not emit the generation: %v", err)
	}
	if _, present := row["priorGenerationsDrained"]; present {
		t.Fatal("baseline unexpectedly emits priorGenerationsDrained")
	}
}

func TestNamespaceDrainRealPinnedJava(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the exact packaged drain candidate")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	version := stageFrameworkVersion(t)
	locked := struct{ Commit string }{}
	readDrainTestJSON(t, filepath.Join("..", "..", "framework-inputs.lock"), &locked)
	verifyDrainTestJar(t, jar, locked.Commit, version, "")
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "namespace_drain_java")
	traceRoot, packRoot := t.TempDir(), t.TempDir()
	terminationFile := filepath.Join(t.TempDir(), "termination-message")
	if err := os.WriteFile(terminationFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	debugAddress, command, event, debuggerDone := startInvocationDebugger(t, ctx, "drain")
	tls := makeStageTLS(t)
	peer, logDir, _ := launchStageJava(t, ctx, jar, tls, traceRoot,
		"-agentlib:jdwp=transport=dt_socket,server=n,suspend=n,address="+debugAddress,
		"-Dloomspan.cloud.engine.termination-message-path="+terminationFile)
	direct := tls.client(t, peer, version)
	initial, err := direct.Probe(ctx, consoleKey(stageKey))
	if err != nil {
		t.Fatalf("authenticate real JVM on its configured marker mount: %v", err)
	}
	marker, err := os.ReadFile(terminationFile)
	if err != nil || string(marker) != "\n"+instanceMarker+initial.InstanceID+"\n" {
		t.Fatalf("mounted marker differs from authenticated JVM %q: %q, %v", initial.InstanceID, marker, err)
	}

	observerPeer, pause := drainObservationPeer(t, tls, peer)
	backend := New()
	backend.proxy.expectedVersion = version
	observedEngine := tls.client(t, observerPeer, version)
	pod := publicationPod("java-drain", false)
	pod.Ready = true
	setStageObserver(backend, observedEngine, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	})
	issuer := newRESTIssuer(t)
	base, stop := stageSQLBackend(t, ctx, backend, fixture, packRoot, issuer)
	defer stop()
	state := stateOf(t, backend)
	ownerBearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, ownerBearer)
	callerBearer := issuer.bearer(t, fixtureCallerEmail)
	sales := createStageApplication(t, ctx, base, ownerBearer, "drain-sales")
	other := createStageApplication(t, ctx, base, ownerBearer, "drain-other")
	for _, namespace := range []string{sales, other} {
		membershipCall(t, ctx, base, namespace, ownerBearer, http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, 204)
		if err := state.SetApplicationTracePolicy(ctx, owner, namespace, inputValue("ALWAYS")); err != nil {
			t.Fatal(err)
		}
	}
	publish := func(namespace string, data []byte) string {
		t.Helper()
		revision := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), ownerBearer, bytes.NewReader(data))).revision(t, "completed")
		return publicationCall(ctx, http.MethodPost, base, namespace, ownerBearer, revision.RevisionID).receipt(t, 200, publicationSucceeded).TargetVersion
	}
	waitStagePlacement(t, backend)
	originalData := authoredStageSample(t, sales)
	first := publish(sales, originalData)
	publish(other, authoredStageSample(t, other))
	readRow := func(namespace, publication string, drained bool) applicationclient.NamespacePublication {
		t.Helper()
		snapshot, err := direct.Probe(ctx, consoleKey(stageKey))
		if err == nil && snapshot.InstanceID == initial.InstanceID {
			for _, row := range snapshot.Namespaces {
				if row.Namespace == namespace && row.PublicationVersion != nil && *row.PublicationVersion == publication &&
					row.GenerationID != "" && row.PriorGenerationsDrained == drained {
					return row
				}
			}
		}
		t.Fatalf("expected %s version %s drained=%t on original JVM, got %+v, %v", namespace, publication, drained, snapshot, err)
		return applicationclient.NamespacePublication{}
	}
	original := readRow(sales, first, true)
	command("arm " + sales + ":echo " + other + ":echo")
	if line := event(); line != "ARMED" {
		t.Fatalf("unexpected debugger response: %q", line)
	}
	invoke := func(namespace, value string) <-chan publishHTTPResult {
		response := make(chan publishHTTPResult, 1)
		go func() {
			response <- invokeCall(ctx, base, namespace, callerBearer, strings.NewReader(fmt.Sprintf(`{"skill":"echo","input":{"text":%q}}`, value)))
		}()
		return response
	}
	active := func(session, namespace string, want bool) {
		t.Helper()
		data, jvm, err := direct.Get(ctx, direct.Address().ActiveExecutionsEndpoint(), 1<<20, consoleKey(stageKey))
		if err != nil || jvm != initial.InstanceID {
			t.Fatalf("read authenticated active executions: %v", err)
		}
		var page struct {
			Items []struct{ SessionID, EntryNamespace string }
		}
		if err := json.Unmarshal(data, &page); err != nil {
			t.Fatal(err)
		}
		found := slices.ContainsFunc(page.Items, func(row struct{ SessionID, EntryNamespace string }) bool {
			return row.EntryNamespace == namespace && (!want || row.SessionID == session)
		})
		if found != want {
			t.Fatalf("session %s active=%t, expected %t for namespace %s", session, found, want, namespace)
		}
	}
	bInvocation := invoke(other, "unrelated")
	bSession, ok := strings.CutPrefix(event(), "FINAL_B ")
	if !ok || !retainedUUID.MatchString(bSession) {
		t.Fatalf("B did not reach its final writer: %s", bSession)
	}
	active(bSession, other, true)
	aInvocation := invoke(sales, "captured")
	before := strings.Fields(event())
	if len(before) != 3 || before[0] != "BEFORE_A" || !retainedUUID.MatchString(before[1]) || before[2] != original.GenerationID {
		t.Fatalf("A did not enter the session constructor with the admitted generation %s: %v", original.GenerationID, before)
	}
	aSession := before[1]
	active(aSession, sales, false)
	active(bSession, other, true)

	alternateLeaf, err := os.ReadFile(filepath.Join("testdata", "staging", "echo-authored.yaml"))
	if err != nil || !bytes.Contains(alternateLeaf, []byte("release: staged")) {
		t.Fatalf("load distinct staged behavior: %v", err)
	}
	alternate := stageArchive(t, sales, "loomspan: {}\n", stageEntry{"loomspan/skills/echo-authored.yaml",
		strings.Replace(string(alternateLeaf), "release: staged", "release: intermediate", 1)})
	intermediate := readRow(sales, publish(sales, alternate), false)
	if intermediate.GenerationID == original.GenerationID {
		t.Fatal("intermediate publication reused the original generation")
	}
	accepted, err := state.DeleteApplication(ctx, owner, sales)
	if err != nil || accepted.State != ApplicationDeleting {
		t.Fatalf("durably admit Owner Delete: %+v, %v", accepted, err)
	}
	externalDB := openFixture(t, ctx, fixture)
	defer externalDB.Close()
	checkPreserved := func() {
		t.Helper()
		assertDeletionRow(t, ctx, externalDB, accepted)
		for _, bytes := range [][]byte{originalData, alternate} {
			if _, err := os.Stat(filepath.Join(packRoot, sales, packFilename(sha256.Sum256(bytes)))); err != nil {
				t.Fatalf("published ZIP was not preserved while awaiting proof: %v", err)
			}
		}
	}
	target, ok := backend.PlacementTarget()
	if !ok || target.Identity != (EngineIdentity{PodUID: pod.UID, InstanceID: initial.InstanceID}) {
		t.Fatalf("deletion did not capture the authenticated writer: %+v", target.Identity)
	}
	emptyVersion := "deletion-empty-" + rand.Text()
	gate, ok := backend.beginNamespaceDrain(ctx, target, sales, emptyVersion)
	if !ok {
		t.Fatal("could not register the captured deletion writer")
	}
	defer gate.close()
	if got := gate.check(ctx); got != namespaceDrainPending {
		t.Fatalf("unattempted empty publication resolved the gate: %v", got)
	}
	if !gate.claimEmptyPublication() || gate.claimEmptyPublication() {
		t.Fatal("empty publication dispatch was not admitted exactly once")
	}
	result := target.Client.Publish(ctx, sales, emptyVersion, stageArchive(t, sales, "loomspan: {}\n"),
		effectivePublicationSettings(accepted, state.Startup.MissionTimeout), nil)
	if result.Disposition != applicationclient.PublishAcknowledged {
		t.Fatalf("authenticated empty publication failed: %+v", result)
	}
	empty := readRow(sales, emptyVersion, false)
	if empty.GenerationID == original.GenerationID || empty.GenerationID == intermediate.GenerationID {
		t.Fatal("empty publication reused an earlier generation")
	}
	catalog, err := direct.NamespaceCatalog(ctx, consoleKey(stageKey), sales)
	if err != nil || catalog.GenerationID != empty.GenerationID || len(catalog.Entries) != 0 {
		t.Fatalf("empty generation has unexpected catalog: %+v, %v", catalog, err)
	}
	if got := gate.check(ctx); got != namespaceDrainPending || gate.generation != empty.GenerationID {
		t.Fatalf("false empty generation did not bind without clearing: %v %q", got, gate.generation)
	}
	active(aSession, sales, false)
	active(bSession, other, true)
	checkPreserved()
	invokeCall(ctx, base, sales, callerBearer, strings.NewReader(`{"skill":"echo","input":{"text":"new"}}`)).
		want(t, 409, `"reason":"Deleting"`, `"outcome":"rejected_before_execution"`)
	command("BEFORE_A")
	if line := event(); line != "FINAL_A "+aSession {
		t.Fatalf("A did not reach its exact final trace write: %q", line)
	}
	active(bSession, other, true)
	pattern := filepath.Join(traceRoot, sales, aSession+".*.execution-trace.ndjson")
	matchTrace := func(wantFinal, wantActive int) []string {
		t.Helper()
		completed, completedErr := filepath.Glob(pattern)
		inProgress, activeErr := filepath.Glob(pattern + ".in-progress")
		if completedErr != nil || activeErr != nil || len(completed) != wantFinal || len(inProgress) != wantActive {
			t.Fatalf("trace names final=%v active=%v, expected final=%d active=%d", completed, inProgress, wantFinal, wantActive)
		}
		return completed
	}
	matchTrace(0, 1)
	readRow(sales, emptyVersion, false)
	if got := gate.check(ctx); got != namespaceDrainPending {
		t.Fatalf("gate cleared before final IO returned: %v", got)
	}
	pause(true)
	eventually(t, "the observer loses its original stream/session", func() bool {
		return backend.EngineObservations().Current == nil
	})
	if got := gate.check(ctx); got != namespaceDrainPending {
		t.Fatalf("gate cleared from a disconnected snapshot: %v", got)
	}
	matchTrace(0, 1)
	checkPreserved()
	command("FINAL_A")
	select {
	case result := <-aInvocation:
		result.want(t, 200, `"sessionId":"`+aSession+`"`, `"result":"staged/captured"`)
	case <-ctx.Done():
		t.Fatal("A did not return after release")
	}
	completed := matchTrace(1, 0)
	final, err := os.ReadFile(completed[0])
	if err != nil || !bytes.Contains(final, []byte(`"recordType":"TRACE_COMPLETED"`)) || !bytes.Contains(final, []byte(aSession)) {
		t.Fatalf("completion record missing after the trace rename: %v", err)
	}
	actualJVM, raw := rawDrainInstance(t, ctx, direct, sales)
	if actualJVM != initial.InstanceID || string(raw["priorGenerationsDrained"]) != "true" ||
		string(raw["generationId"]) != fmt.Sprintf("%q", empty.GenerationID) || string(raw["publicationVersion"]) != fmt.Sprintf("%q", emptyVersion) {
		t.Fatalf("raw Framework response after append and rename: %s, %+v", actualJVM, raw)
	}
	active(bSession, other, true)
	if got := gate.check(ctx); got != namespaceDrainPending {
		t.Fatalf("disconnected Go observer used JVM-local truth as proof: %v", got)
	}
	checkPreserved()
	observer := &backend.proxy.observer
	pause(false)
	eventually(t, "a new authenticated stream for the original pod and JVM", func() bool {
		observer.mu.Lock()
		defer observer.mu.Unlock()
		current, eligible, _ := observer.targetLocked(false, "")
		return eligible && current.Identity == target.Identity && current.session != target.session && current.session.streamConnected
	})
	probes := drainInstanceRequests(logDir)
	if got := gate.check(ctx); got != namespaceDrainMatched {
		t.Fatalf("fresh authenticated reconnect did not clear the exact generation: %v", got)
	}
	eventually(t, "JVM received the gate's fresh authenticated instance request", func() bool {
		return drainInstanceRequests(logDir) > probes
	})
	active(bSession, other, true)
	checkPreserved()
	t.Logf("A generation %s stayed undrained through %s and %s until trace append and rename and a fresh reconnect probe, while B remained active",
		original.GenerationID, intermediate.GenerationID, empty.GenerationID)
	command("FINAL_B")
	select {
	case result := <-bInvocation:
		result.want(t, 200, `"sessionId":"`+bSession+`"`)
	case <-ctx.Done():
		t.Fatal("B did not return after release")
	}
	command("stop")
	debuggerDone()

	t.Run("invalid termination mount", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		peer, _, _ := launchStageJavaApplication(t, ctx, jar, tls, "", false, "-Dloomspan.cloud.engine.termination-message-path="+missing)
		transport := drainJavaTransport(tls)
		defer transport.CloseIdleConnections()
		authenticated := &http.Client{Transport: transport, Timeout: 5 * time.Second}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, peer+"/_loomspan/observability/v1/instance", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set(applicationclient.APIKeyHeader, stageKey)
		response, err := authenticated.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusServiceUnavailable || response.Header.Get(applicationclient.InstanceIDHeader) != "" {
			t.Fatalf("authenticated request unexpectedly passed absent marker mount: HTTP %d", response.StatusCode)
		}
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatalf("configured marker path was created or unverifiable: %v", err)
		}
	})
}

func rawDrainInstance(t *testing.T, ctx context.Context, engine *applicationclient.Client, namespace string) (string, map[string]json.RawMessage) {
	t.Helper()
	body, instance, err := engine.Get(ctx, engine.Address().InstanceEndpoint(), 1<<20, consoleKey(stageKey))
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		InstanceID string
		Namespaces []map[string]json.RawMessage
	}
	if err := json.Unmarshal(body, &wire); err != nil || wire.InstanceID == "" || wire.InstanceID != instance {
		t.Fatalf("raw authenticated instance did not match its header: %v", err)
	}
	for _, row := range wire.Namespaces {
		if string(row["namespace"]) == fmt.Sprintf("%q", namespace) {
			return instance, row
		}
	}
	t.Fatalf("missing namespace %q from raw authenticated snapshot", namespace)
	return "", nil
}

func drainInstanceRequests(logDir string) int {
	logs, _ := filepath.Glob(filepath.Join(logDir, "access_log*"))
	count := 0
	for _, name := range logs {
		data, _ := os.ReadFile(name)
		count += bytes.Count(data, []byte("GET /_loomspan/observability/v1/instance 200"))
	}
	return count
}

func readDrainTestJSON(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func verifyDrainTestJar(t *testing.T, jar, commit, version, knownDigest string) {
	t.Helper()
	var receipt struct {
		FrameworkCommit, FrameworkVersion, StarterSHA256, WrapperSHA256 string
	}
	readDrainTestJSON(t, filepath.Join(filepath.Dir(jar), "pinned-framework.json"), &receipt)
	if commit == "" || receipt.FrameworkCommit != commit || receipt.FrameworkVersion != version ||
		knownDigest != "" && receipt.WrapperSHA256 != knownDigest {
		t.Fatalf("pinned build receipt does not match the requested candidate: %+v", receipt)
	}
	checkDigest := func(reader io.Reader, expected string) {
		t.Helper()
		digest := sha256.New()
		if _, err := io.Copy(digest, reader); err != nil || fmt.Sprintf("%x", digest.Sum(nil)) != expected {
			t.Fatalf("pinned artifact digest mismatch for %s: %v", expected, err)
		}
	}
	file, err := os.Open(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	checkDigest(file, receipt.WrapperSHA256)
	wrapper, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer wrapper.Close()
	var starter int
	for _, entry := range wrapper.File {
		if !strings.HasPrefix(entry.Name, "BOOT-INF/lib/loomspan-spring-boot-starter-") {
			continue
		}
		starter++
		if entry.Name != "BOOT-INF/lib/loomspan-spring-boot-starter-"+version+".jar" {
			t.Fatalf("unexpected embedded Framework starter %s", entry.Name)
		}
		nested, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer nested.Close()
		checkDigest(nested, receipt.StarterSHA256)
	}
	if starter != 1 {
		t.Fatalf("expected a single pinned starter, found %d", starter)
	}
	t.Logf("pinned Framework %s, starter SHA-256 %s, wrapper SHA-256 %s", commit, receipt.StarterSHA256, receipt.WrapperSHA256)
}

// The observer's loopback proxy forwards to the real JVM with the management
// leaf and the original Console key. Interrupting its Console traffic leaves
// admitted invocation exchanges and the test's independent producer probe live.
func drainObservationPeer(t *testing.T, fixture stageFixtureTLS, upstream string) (string, func(bool)) {
	t.Helper()
	target, err := url.Parse(upstream)
	if err != nil {
		t.Fatal(err)
	}
	transport := drainJavaTransport(fixture)
	t.Cleanup(transport.CloseIdleConnections)
	proxy := &httputil.ReverseProxy{
		Rewrite:   func(request *httputil.ProxyRequest) { request.SetURL(target) },
		Transport: transport,
	}
	var mu sync.Mutex
	var paused bool
	observerCtx, stop := context.WithCancel(t.Context())
	t.Cleanup(func() { mu.Lock(); stop(); mu.Unlock() })
	address := fixture.peer(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/_loomspan/observability/v1/") {
			proxy.ServeHTTP(w, r)
			return
		}
		mu.Lock()
		available, phase := !paused, observerCtx
		mu.Unlock()
		if !available {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		requestCtx, cancel := context.WithCancel(r.Context())
		unlink := context.AfterFunc(phase, cancel)
		defer func() { unlink(); cancel() }()
		proxy.ServeHTTP(w, r.WithContext(requestCtx))
	})
	return address, func(value bool) {
		mu.Lock()
		defer mu.Unlock()
		if paused == value {
			return
		}
		paused = value
		if value {
			stop()
		} else {
			observerCtx, stop = context.WithCancel(t.Context())
		}
	}
}

func drainJavaTransport(fixture stageFixtureTLS) *http.Transport {
	return &http.Transport{DisableCompression: true, TLSClientConfig: &tls.Config{
		MinVersion: tls.VersionTLS12, ServerName: engineServerName, RootCAs: fixture.roots,
		Certificates: []tls.Certificate{fixture.management},
	}}
}

func TestApplicationDeletionFinalTraceWriteRealJava(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_java")
	traceRoot := t.TempDir()
	address, arm, marker, release := startFinalTraceWriteGate(t, ctx)
	tls := makeStageTLS(t)
	peer, logDir, _ := launchStageJava(t, ctx, jar, tls, traceRoot, "-agentlib:jdwp=transport=dt_socket,server=n,suspend=n,address="+address)
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		pod := publicationPod("deletion-java", false)
		pod.Ready = true
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	})
	issuer := newRESTIssuer(t)
	base, stop := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	defer stop()
	state := stateOf(t, backend)
	ownerBearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, ownerBearer)
	namespace := createStageApplication(t, ctx, base, ownerBearer, "trace-writer")
	membershipCall(t, ctx, base, namespace, ownerBearer, http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, 204)
	if err := state.SetApplicationTracePolicy(ctx, owner, namespace, inputValue("ALWAYS")); err != nil {
		t.Fatal(err)
	}
	waitStagePlacement(t, backend)
	stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), ownerBearer, bytes.NewReader(authoredStageSample(t, namespace)))).revision(t, "completed")
	receipt := publicationCall(ctx, http.MethodPost, base, namespace, ownerBearer, stage.RevisionID).receipt(t, 200, publicationSucceeded)
	var original applicationclient.NamespacePublication
	eventually(t, "old authenticated deployment", func() bool {
		observation := backend.EngineObservations().Current
		if observation != nil && observation.Connected {
			for _, row := range observation.Instance.Namespaces {
				if row.Namespace == namespace && row.PublicationVersion != nil && *row.PublicationVersion == receipt.TargetVersion &&
					row.TracePersistencePolicy == "ALWAYS" && row.GenerationID != "" {
					original = row
					return true
				}
			}
		}
		return false
	})
	callerBearer := issuer.bearer(t, fixtureCallerEmail)
	arm()
	const body = `{"skill":"echo","input":{"text":"held-final-trace"}}`
	invoked := make(chan publishHTTPResult, 1)
	go func() { invoked <- invokeCall(ctx, base, namespace, callerBearer, strings.NewReader(body)) }()
	line := marker()
	session, ok := strings.CutPrefix(line, "TRACE_COMPLETED ")
	if !ok || !retainedUUID.MatchString(session) {
		t.Fatalf("unexpected final writer marker: %q", line)
	}
	t.Logf("Pinned Framework completion append suspended for the invoking root session %s", session)
	pattern := filepath.Join(traceRoot, namespace, session+".*.execution-trace.ndjson")
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) != 0 {
		t.Fatalf("final trace already visible at writer entry: %v, %v", files, err)
	}
	activeFiles, err := filepath.Glob(pattern + ".in-progress")
	if err != nil || len(activeFiles) != 1 {
		t.Fatalf("expected one in-progress trace for the writer session, got %d, %v", len(activeFiles), err)
	}
	accepted, err := state.DeleteApplication(ctx, owner, namespace)
	if err != nil || accepted.State != ApplicationDeleting {
		t.Fatalf("deletion while the final trace append is suspended: %+v, %v", accepted, err)
	}
	observed := openFixture(t, ctx, fixture)
	defer observed.Close()
	assertDeletionRow(t, ctx, observed, accepted)
	for _, input := range []string{body, `{"skill":`} {
		invokeCall(ctx, base, namespace, callerBearer, strings.NewReader(input)).want(t, 409, `"reason":"Deleting"`, `"outcome":"rejected_before_execution"`)
	}
	mcp := fixtureMCP(t, reviewedPackFixture{ctx: ctx, base: base, issuer: issuer}, fixtureCallerEmail)
	for _, arguments := range []mcpArgs{
		{"applicationId": namespace, "skill": "echo", "arguments": map[string]string{"text": "new"}},
		{"applicationId": namespace, "skill": "echo", "arguments": map[string]any{}, "files": []mcpArgs{{"path": "unused", "filename": "unused", "contentType": "text/plain", "dataBase64": "!"}}},
	} {
		result, err := mcp.CallResult(ctx, "invoke_skill", arguments)
		if err != nil || !result.IsError || !bytes.Contains(result.Structured, []byte(`"reason":"Deleting"`)) ||
			!bytes.Contains(result.Structured, []byte(`"outcome":"rejected_before_execution"`)) {
			t.Fatalf("later MCP Invoke = %+v, %v", result, err)
		}
	}
	var entries int
	if err := state.history.db.QueryRowContext(ctx, "SELECT count(*) FROM invocations WHERE application_id = ?", accepted.historyID).Scan(&entries); err != nil || entries != 1 {
		t.Fatalf("invocation history while writer held = %d, %v", entries, err)
	}
	target, ok := backend.InvokeTarget(namespace)
	if !ok {
		t.Fatal("old engine is no longer observable while the trace is held")
	}
	snapshot, err := state.publications.refresh(ctx, target.Identity)
	if err != nil || !slices.ContainsFunc(snapshot.Namespaces, func(row applicationclient.NamespacePublication) bool { return reflect.DeepEqual(row, original) }) {
		t.Fatalf("old namespace generation changed while the trace was held: %v, %v", snapshot.Namespaces, err)
	}
	readEngineLog := func() []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(logDir, "java.log"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if got := bytes.Count(readEngineLog(), []byte("MILESTONE_INVOKE_STARTED ")); got != 1 {
		t.Fatalf("Java started %d invocations before release", got)
	}
	release()
	select {
	case result := <-invoked:
		result.want(t, 200, `"sessionId":"`+session+`"`, `"result":"staged/held-final-trace"`)
	case <-ctx.Done():
		t.Fatal("original invocation did not finish after releasing the trace writer")
	}
	files, err = filepath.Glob(pattern)
	if err != nil || len(files) != 1 {
		t.Fatalf("finished trace count = %d, %v", len(files), err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil || !bytes.Contains(data, []byte(`"recordType":"TRACE_COMPLETED"`)) || !bytes.Contains(data, []byte(session)) {
		t.Fatalf("finished trace missing its completion record or session: %v", err)
	}
	if got := bytes.Count(readEngineLog(), []byte("MILESTONE_INVOKE_STARTED ")); got != 1 {
		t.Fatalf("Java started %d invocations after release", got)
	}
}

func startFinalTraceWriteGate(t *testing.T, ctx context.Context) (string, func(), func() string, func()) {
	t.Helper()
	address, send, read, wait := startInvocationDebugger(t, ctx)
	arm := func() {
		t.Helper()
		send("arm")
		if line := read(); line != "ARMED" {
			t.Fatalf("unexpected JDI arm response: %q", line)
		}
	}
	return address, arm, read, func() {
		t.Helper()
		send("release")
		wait()
	}
}

func startInvocationDebugger(t *testing.T, ctx context.Context, mode ...string) (string, func(string), func() string, func()) {
	t.Helper()
	gateCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	args := append([]string{"--add-modules", "jdk.jdi", "testdata/deletion/FinalTraceWriteGate.java"}, mode...)
	cmd := exec.CommandContext(gateCtx, stageJavaLauncher(), args...)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 4)
	done := make(chan struct{})
	var processErr error
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-gateCtx.Done():
			}
		}
		close(lines)
		processErr = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() { cancel(); _ = input.Close(); <-done })
	read := func() string {
		t.Helper()
		select {
		case line, ok := <-lines:
			if ok {
				return line
			}
			<-done
			t.Fatalf("JDI gate exited: %v\n%s", processErr, stderr.String())
		case <-gateCtx.Done():
			t.Fatal("timed out waiting for the JDI gate")
		}
		return ""
	}
	line := read()
	address, ok := strings.CutPrefix(line, "LISTENING ")
	if !ok || !strings.HasPrefix(address, "127.0.0.1:") {
		t.Fatalf("unexpected JDI listener: %q", line)
	}
	send := func(command string) {
		t.Helper()
		if _, err := fmt.Fprintln(input, command); err != nil {
			t.Fatal(err)
		}
	}
	return address, send, read, func() {
		t.Helper()
		select {
		case <-done:
			if processErr != nil {
				t.Fatalf("JDI gate failed to detach: %v\n%s", processErr, stderr.String())
			}
		case <-gateCtx.Done():
			t.Fatal("JDI gate did not detach")
		}
	}
}

func TestInvokeRealJavaIntegration(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "invoke_java")
	tls := makeStageTLS(t)
	peer, logDir, _ := launchStageJava(t, ctx, jar, tls, "")
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	engine := tls.client(t, peer, backend.proxy.expectedVersion)
	setStageObserver(backend, engine, func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		pod := publicationPod("java-fixture", false)
		pod.Ready = true
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	})
	issuer, root := newRESTIssuer(t), t.TempDir()
	base, stop := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	defer stop()
	bearer := issuer.bearer(t, "Owner@Example.com")
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	eventually(t, "authenticated Java placement", func() bool {
		_, ok := backend.PlacementTarget()
		return ok
	})
	sample := authoredStageSample(t, namespace)
	stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(sample))).revision(t, "completed")
	if report := stage.Validation.EngineReport; !report.Valid || len(report.Skills) != 1 ||
		report.Skills[0].Namespace != namespace || report.Skills[0].LocalName != "echo" || len(stage.Validation.MissingVariables) != 0 {
		t.Fatalf("Java validation = %+v", stage.Validation)
	}
	receipt := publicationCall(ctx, http.MethodPost, base, namespace, bearer, stage.RevisionID).receipt(t, 200, publicationSucceeded)
	saved := publicationCall(ctx, http.MethodGet, base, namespace, bearer, receipt.RequestID).receipt(t, 200, publicationSucceeded)
	current, err := backend.CurrentConfirmedPublication(ctx, namespace)
	if err != nil || current.Digest != sha256.Sum256(sample) || current.RevisionID != stage.RevisionID ||
		current.Version != receipt.TargetVersion || current.Version != saved.TargetVersion {
		t.Fatalf("current publication = %+v, %v", current, err)
	}
	if retained, err := (packStore{root}).read(namespace, current.Digest); err != nil || !bytes.Equal(retained, sample) {
		t.Fatal("staged ZIP changed")
	}
	eventually(t, "ready Java with authenticated published namespace", func() bool {
		target, eligible := backend.InvokeTarget(namespace)
		observation := backend.EngineObservations().Current
		return eligible && observation != nil && observation.Connected && target.Identity.PodUID == "java-fixture" &&
			target.Identity.InstanceID == observation.Instance.InstanceID &&
			slices.ContainsFunc(observation.Instance.Namespaces, func(row applicationclient.NamespacePublication) bool {
				return matchesJavaPublication(row, namespace, current.Version)
			})
	})
	t.Logf("Published %s version %s revision %s request %s ZIP SHA-256 %x", namespace,
		current.Version, current.RevisionID, receipt.RequestID, current.Digest)
	readLog := func() []byte {
		log, err := os.ReadFile(filepath.Join(logDir, "java.log"))
		if err != nil {
			t.Fatal(err)
		}
		return log
	}
	readEvidence := func(count int) map[string]json.RawMessage {
		t.Helper()
		var evidence map[string]json.RawMessage
		eventually(t, "actual Java Invoke response", func() bool {
			for _, line := range bytes.Split(readLog(), []byte("\n")) {
				raw, ok := bytes.CutPrefix(line, []byte("MILESTONE_INVOKE_RESULT "))
				if !ok {
					continue
				}
				var entry map[string]json.RawMessage
				var sequence int
				if json.Unmarshal(raw, &entry) == nil && json.Unmarshal(entry["count"], &sequence) == nil && sequence == count {
					evidence = entry
					return true
				}
			}
			return false
		})
		return evidence
	}
	for i, tc := range []struct {
		input  string
		status int
		fields []string
	}{
		{`{"text":"hello"}`, 200, []string{"sessionId", "result"}},
		{`{"text":"fail"}`, 500, []string{"sessionId", "message"}},
		{`{}`, 400, []string{"issues", "message"}},
	} {
		result := invokeCall(ctx, base, namespace, bearer, strings.NewReader(`{"skill":"echo","input":`+tc.input+`}`))
		result.want(t, tc.status)
		var got map[string]json.RawMessage
		if err := json.Unmarshal(result.body, &got); err != nil || len(got) != len(tc.fields) {
			t.Fatalf("unexpected public projection %s, %v", result.body, err)
		}
		evidence := readEvidence(i + 1)
		evidenceStatus := 0
		if json.Unmarshal(evidence["status"], &evidenceStatus) != nil || evidenceStatus != tc.status ||
			string(evidence["namespace"]) != `"`+namespace+`"` ||
			string(evidence["caller"]) != `{"issuer":"loomspan-cloud","subject":"owner@example.com","roles":[]}` {
			t.Fatalf("Java status, namespace or caller differed: %v", evidence)
		}
		for _, field := range tc.fields {
			var publicValue, javaValue any
			if json.Unmarshal(got[field], &publicValue) != nil || json.Unmarshal(evidence[field], &javaValue) != nil ||
				!reflect.DeepEqual(publicValue, javaValue) {
				t.Fatalf("Java and public %s differ: %q / %q", field, evidence[field], got[field])
			}
		}
		var session string
		if tc.status == 400 {
			if evidence["sessionId"] != nil || len(evidence["issues"]) <= 2 {
				t.Fatalf("pre-session Java response = %v", evidence)
			}
		} else if json.Unmarshal(got["sessionId"], &session) != nil || strings.TrimSpace(session) == "" {
			t.Fatalf("missing usable Java session ID: %s", got["sessionId"])
		}
		if tc.status == 200 && string(got["result"]) != `"staged/hello"` {
			t.Fatalf("unexpected result %s", got["result"])
		}
		t.Logf("Java and REST HTTP %d, session %q", tc.status, session)
	}
	caller, leave := context.WithCancel(ctx)
	done := make(chan publishHTTPResult, 1)
	go func() {
		done <- invokeCall(caller, base, namespace, bearer, strings.NewReader(`{"skill":"echo","input":{"text":"cancel-caller"}}`))
	}()
	defer leave()
	eventually(t, "Java accepted the fourth request", func() bool {
		return bytes.Contains(readLog(), []byte("MILESTONE_EXECUTOR_STARTED cancel-caller"))
	})
	leave()
	if result := <-done; result.err == nil {
		t.Fatal("cancelled public caller received a result")
	}
	evidence := readEvidence(4)
	log := readLog()
	if string(evidence["result"]) != `"staged/cancel-caller"` || len(evidence["sessionId"]) <= 2 ||
		bytes.Count(log, []byte("MILESTONE_INVOKE_STARTED ")) != 4 ||
		bytes.Count(log, []byte("MILESTONE_EXECUTOR_COMPLETED cancel-caller")) != 1 {
		t.Fatalf("caller cancellation affected admitted Java work or replayed it: %v", evidence)
	}
	t.Log("Java completed the admitted fourth Invoke once after the Go caller disconnected")
}

func authoredStageSample(t *testing.T, namespace string, extra ...stageEntry) []byte {
	t.Helper()
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("testdata", "staging", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	entries := []stageEntry{
		{"SKILL.md", strings.Replace(read("SKILL.md"), "APPLICATION_NAMESPACE", namespace, 1)},
		{"loomspan/execution.yaml", read("execution.yaml")},
		{"loomspan/skills/echo-authored.yaml", read("echo-authored.yaml")},
	}
	return stageZIPEntries(t, namespace, append(entries, extra...))
}

func TestInvokeMultipartRealJavaIntegration(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "invoke_files_java")
	tls := makeStageTLS(t)
	peer, logDir, _ := launchStageJava(t, ctx, jar, tls, "")
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		pod := publicationPod("java-files-fixture", false)
		pod.Ready = true
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	})
	issuer := newRESTIssuer(t)
	base, stop := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	defer stop()
	owner := issuer.bearer(t, "Owner@Example.com")
	namespace := createStageApplication(t, ctx, base, owner, "files")
	waitStagePlacement(t, backend)
	const fileSkill = `name: inspect-files
description: Read a multipart file twice
executor: milestone-host:inspect-files
input_schema:
  type: object
  properties:
    documents:
      type: [array, 'null']
      items:
        type: object
        properties:
          attachment:
            type: string
            x-loomspan-attachment: {media_type: file, allowed_content_types: [application/octet-stream]}
`
	sample := authoredStageSample(t, namespace, stageEntry{"loomspan/skills/inspect-files.yaml", fileSkill})
	revision := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), owner, bytes.NewReader(sample))).revision(t, "completed")
	if !revision.Validation.EngineReport.Valid {
		t.Fatalf("Java did not accept the fixture skill: %+v", revision.Validation.EngineReport)
	}
	publicationCall(ctx, http.MethodPost, base, namespace, owner, revision.RevisionID).receipt(t, 200, publicationSucceeded)
	eventually(t, "eligible real Java multipart target", func() bool { _, ok := backend.InvokeTarget(namespace); return ok })
	const filename = "résumé.bin"
	const contentType = "application/octet-stream"
	payload := bytes.Repeat([]byte{0x42}, 1_000_001)
	invoke := func(input, path string) publishHTTPResult {
		metadata := fmt.Sprintf(`{"skill":"inspect-files","input":%s,"files":[{"part":"part-01","path":%q}]}`, input, path)
		media, body := restInvokeMultipart(t, metadata, []applicationclient.InvokeFile{
			{Filename: filename, ContentType: contentType, Data: payload},
		})
		return invokeHTTPBody(ctx, base, namespace, owner, media, body)
	}
	success := invoke("{}", "/documents/0/attachment")
	success.want(t, 200)
	var reply struct{ Result, SessionID string }
	hash := sha256.Sum256(payload)
	if err := json.Unmarshal(success.body, &reply); err != nil || reply.SessionID == "" ||
		reply.Result != fmt.Sprintf("%s|1000001|%x|1000001|%x", filename, hash, hash) {
		t.Fatalf("real Java resource content did not match the original: %s, %v", success.body, err)
	}
	for _, tc := range []struct{ input, path, message string }{
		{`{"documents":42}`, "/documents/0/attachment", "requires an object or array parent"},
		{`{"documents":[{"attachment":null}]}`, "/documents/0/attachment", "overwrites supplied input"},
		{`{"documents":[{"attachment":"supplied"}]}`, "/documents/0/attachment", "overwrites supplied input"},
		{"{}", "/documents/1/attachment", "leaves an array gap"},
	} {
		failure := invoke(tc.input, tc.path)
		failure.want(t, 400, tc.message)
		if bytes.Contains(failure.body, []byte("sessionId")) {
			t.Fatalf("Java started a session for an invalid file mapping: %s", failure.body)
		}
	}
	evidence, err := os.ReadFile(filepath.Join(logDir, "java.log"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(evidence, []byte("MILESTONE_INVOKE_STARTED ")) != 5 ||
		bytes.Count(evidence, []byte("MILESTONE_FILE_EXECUTED ")) != 1 {
		t.Fatal("A shape rejection started a skill or caused another dispatch")
	}
	var multipartEvidence []json.RawMessage
	for _, line := range bytes.Split(evidence, []byte("\n")) {
		raw, ok := bytes.CutPrefix(line, []byte("MILESTONE_INVOKE_RESULT "))
		if !ok {
			continue
		}
		multipartEvidence = append(multipartEvidence, json.RawMessage(raw))
		var record struct {
			Status         int
			MultipartFiles []struct {
				Filename, ContentType string
				ByteCount             int
			}
		}
		if json.Unmarshal(raw, &record) == nil && record.Status == 200 &&
			len(record.MultipartFiles) == 1 && record.MultipartFiles[0].Filename == filename &&
			record.MultipartFiles[0].ContentType == contentType && record.MultipartFiles[0].ByteCount == len(payload) {
			t.Log("Java recorded the original filename, content type and byte count at its authenticated multipart ingress")
			return
		}
	}
	t.Fatalf("Real Java ingress did not record original file headers and bytes: %s", multipartEvidence)
}
