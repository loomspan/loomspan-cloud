package cloudbackend

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationDeletionCleanupRealPinnedJava(t *testing.T) {
	exerciseRealApplicationDeletion(t, "drain")
}

func TestApplicationDeletionKubernetesWriterExit(t *testing.T) {
	for _, mode := range []string{"same pod", "replacement"} {
		t.Run(mode, func(t *testing.T) { exerciseRealApplicationDeletion(t, mode) })
	}
}

func TestApplicationDeletionBackendRestart(t *testing.T) {
	exerciseRealApplicationDeletion(t, "backend restart")
}

func exerciseRealApplicationDeletion(t *testing.T, mode string) {
	t.Helper()
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_java")
	traceRoot, packRoot, uploadRoot := t.TempDir(), t.TempDir(), t.TempDir()
	terminationFile := filepath.Join(t.TempDir(), "termination")
	if err := os.WriteFile(terminationFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	address, arm, marker, release := startFinalTraceWriteGate(t, ctx)
	tls := makeStageTLS(t)
	peer, logDir, stopEngine := launchStageJava(t, ctx, jar, tls, traceRoot,
		"-agentlib:jdwp=transport=dt_socket,server=n,suspend=n,address="+address,
		"-Dloomspan.cloud.engine.termination-message-path="+terminationFile)
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	locked := struct{ Commit string }{}
	readDrainTestJSON(t, filepath.Join("..", "..", "framework-inputs.lock"), &locked)
	verifyDrainTestJar(t, jar, locked.Commit, backend.proxy.expectedVersion, "")
	direct := tls.client(t, peer, backend.proxy.expectedVersion)
	identity, err := direct.Probe(ctx, consoleKey(stageKey))
	if err != nil {
		t.Fatal(err)
	}
	markerBytes, err := os.ReadFile(terminationFile)
	if err != nil || string(markerBytes) != "\n"+instanceMarker+identity.InstanceID+"\n" {
		t.Fatalf("incorrect engine termination marker: %q, %v", markerBytes, err)
	}
	var dropNextPublishReply atomic.Bool
	observerPeer, pause := drainObservationPeer(t, tls, peer, &dropNextPublishReply)
	const oldUID, replacementUID = "deletion-java", "deletion-replacement"
	const oldContainer, newContainer = "containerd://deleted-writer", "containerd://successor"
	const running = `{"running":{}}`
	source, sendPod := deletionPodWatch(t, drainPodDocument(oldUID, oldContainer, false, running, "{}"))
	setStageObserver(backend, tls.client(t, observerPeer, backend.proxy.expectedVersion), source)
	issuer := newRESTIssuer(t)
	var log retentionLogBuffer
	deps := StartupDependencies{
		IssuerTransport: issuer.server.Client().Transport, PackRoot: packRoot, ManualUploadsRoot: uploadRoot, EngineTraceRoot: traceRoot,
		ApplicationHistoryPath: newHistoryFixturePath(t, t.TempDir()), VariableKeyFile: filepath.Join(t.TempDir(), "key"),
	}
	writeFixtureVariableKey(t, deps.VariableKeyFile, 1)
	logger := slog.New(slog.NewTextHandler(&log, nil))
	ready, stop, configPath := serveFixtureWithConfigPath(t, ctx, backend, fixture, deps, logger, issuer.url)
	defer stop()
	waitForStatus(t, ctx, ready, http.StatusOK)
	base := strings.TrimSuffix(ready, ReadinessPath)
	state := stateOf(t, backend)
	ownerBearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, ownerBearer)
	namespace := createStageApplication(t, ctx, base, ownerBearer, "trace-writer")
	sibling := createStageApplication(t, ctx, base, ownerBearer, "preserved")
	callerBearer := issuer.bearer(t, fixtureCallerEmail)
	rawUpload := savedUploadFixtureBytesForVersion(t, backend.proxy.expectedVersion)
	for _, application := range []string{namespace, sibling} {
		membershipCall(t, ctx, base, application, ownerBearer, http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, 204)
		if err := state.SetApplicationTracePolicy(ctx, owner, application, inputValue("ALWAYS")); err != nil {
			t.Fatal(err)
		}
		query := savedConfirmation(application, "default", savedFixtureTraceID, false)
		sendSavedCloud(ctx, base, http.MethodPost, application, query, ownerBearer, bytes.NewReader(rawUpload)).want(t, 200)
	}
	waitStagePlacement(t, backend)
	publish := func(application string) publicationReceipt {
		t.Helper()
		stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, application), ownerBearer,
			bytes.NewReader(authoredStageSample(t, application)))).revision(t, "completed")
		receipt := publicationCall(ctx, http.MethodPost, base, application, ownerBearer, stage.RevisionID).receipt(t, 200, publicationSucceeded)
		eventually(t, "authenticated publication for "+application, func() bool {
			current := backend.EngineObservations().Current
			return current != nil && current.Instance.InstanceID == identity.InstanceID &&
				observesVersion(current.Instance, application, receipt.TargetVersion)
		})
		return receipt
	}
	publish(sibling)
	invokeCall(ctx, base, sibling, callerBearer, strings.NewReader(`{"skill":"echo","input":{"text":"sibling"}}`)).want(t, 200, "staged/sibling")
	receipt := publish(namespace)
	oldPacks, err := state.retention.packs.inventory(ctx, namespace)
	if err != nil || len(oldPacks) == 0 {
		t.Fatalf("inventory original packs: %+v, %v", oldPacks, err)
	}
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
	siblingApp, err := findApplication(ctx, state.DB, sibling)
	if err != nil {
		t.Fatal(err)
	}
	siblingUpload, _ := savedupload.NamespaceDirectory(sibling)
	siblingFiles := make(map[string][]byte)
	for _, root := range []string{filepath.Join(packRoot, sibling), filepath.Join(traceRoot, sibling), filepath.Join(uploadRoot, siblingUpload)} {
		files, err := os.ReadDir(root)
		if err != nil || len(files) == 0 {
			t.Fatalf("empty sibling fixture at %s: %v", root, err)
		}
		for _, file := range files {
			path := filepath.Join(root, file.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			siblingFiles[path] = data
		}
	}
	countHistory := func(table, id string) int {
		t.Helper()
		var count int
		if err := state.history.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table+" WHERE application_id = ?", id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	siblingInvocations := historyFixturePayloads(t, state.history, invocationsHistory, siblingApp.historyID)
	siblingOperations := historyFixturePayloads(t, state.history, operationsHistory, siblingApp.historyID)
	var oldTraceName string
	var oldTraceBytes []byte
	var pendingOldTrace []<-chan error
	resumeRetention := make(chan struct{})
	resumeOld := sync.OnceFunc(func() { close(resumeRetention) })
	defer resumeOld()
	var earlierInvocations int
	var resumeOldInvocations func()
	var oldInvocations []<-chan error
	var resumeOldPackRead func()
	var oldPackResult <-chan error
	var finishOldSaves func()
	var oldPublication applicationclient.PublicationRequest
	if mode == "drain" {
		invokeCall(ctx, base, namespace, callerBearer, strings.NewReader(`{"skill":"echo","input":{"text":"previous"}}`)).want(t, 200, "staged/previous")
		earlierInvocations++
		backend.proxy.observer.diagnostics.publishFrom(namespace,
			diagnosticTestActivity(identity.InstanceID, "1", "previous-creation-activity"), EngineIdentity{PodUID: oldUID, InstanceID: identity.InstanceID})
		diagnosticHTTP(t, base+createApplicationPath+"/"+namespace+"/diagnostics/activity", http.MethodGet, ownerBearer, "", "").
			want(t, http.StatusOK, "previous-creation-activity")
		current, err := findApplication(ctx, state.DB, namespace)
		if err != nil {
			t.Fatal(err)
		}
		oldPublication = applicationclient.PublicationRequest{Namespace: namespace, PublicationVersion: "old-outcome-unknown",
			CreationID: current.historyID, ExpectedInstanceID: jvmTwo, RuntimeSettings: effectivePublicationSettings(current, state.Startup.MissionTimeout)}
		wrongPeer := direct.Publish(ctx, oldPublication, authoredStageSample(t, namespace))
		if wrongPeer.Disposition != applicationclient.PublishWrongInstance {
			t.Fatalf("different authenticated JVM accepted publication: %+v", wrongPeer)
		}
		oldPublication.ExpectedInstanceID = identity.InstanceID
		root, err := os.OpenRoot(traceRoot)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		oldTraceName, oldTraceBytes, pendingOldTrace = pauseDeletionRetention(t, ctx, root, &state, current, resumeRetention)
		resumeOldInvocations, oldInvocations = pauseDeletionInvocationBodies(t, ctx, backend, &state,
			verifiedDeletionCaller(t, ctx, state, callerBearer), owner, namespace)
		managerBearer := issuer.bearer(t, fixtureMemberEmail)
		membershipCall(t, ctx, base, namespace, ownerBearer, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
		resumeOldPackRead, oldPackResult = pauseDeletionPackRead(t, ctx, &state, verifiedDeletionCaller(t, ctx, state, managerBearer), namespace)
		finishOldSaves = pauseDeletionSaves(t, ctx, backend, &state, owner, namespace, rawUpload)
	}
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
	ownerContext, cancelOwner := context.WithCancel(ctx)
	dropNextPublishReply.Store(mode == "drain")
	accepted, err := state.DeleteApplication(ownerContext, owner, namespace)
	cancelOwner()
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
	if err := state.history.db.QueryRowContext(ctx, "SELECT count(*) FROM invocations WHERE application_id = ?", accepted.historyID).Scan(&entries); err != nil || entries != 1+earlierInvocations {
		t.Fatalf("invocation history while writer held = %d, %v", entries, err)
	}
	var emptyVersion string
	eventually(t, "empty generation while the original trace is pinned", func() bool {
		snapshot, err := direct.Probe(ctx, consoleKey(stageKey))
		if err != nil {
			return false
		}
		for _, row := range snapshot.Namespaces {
			if row.Namespace == namespace && row.GenerationID != original.GenerationID && row.PublicationVersion != nil && !row.PriorGenerationsDrained {
				emptyVersion = *row.PublicationVersion
				return true
			}
		}
		return false
	})
	catalog, err := direct.NamespaceCatalog(ctx, consoleKey(stageKey), namespace)
	if err != nil || catalog.PublicationVersion == nil || *catalog.PublicationVersion != emptyVersion || len(catalog.Entries) != 0 {
		t.Fatalf("unexpected empty catalog: %+v, %v", catalog, err)
	}
	if mode == "drain" {
		if dropNextPublishReply.Load() {
			t.Fatal("deletion publication response was not lost after Java activation")
		}
		late := direct.Publish(ctx, oldPublication, authoredStageSample(t, namespace))
		if late.Disposition != applicationclient.PublishRejected || !strings.Contains(late.Message, "sealed") {
			t.Fatalf("late original publication activated after the seal: %+v", late)
		}
	}
	pause(true)
	eventually(t, "disconnected backend with live writer", func() bool { return backend.EngineObservations().Current == nil })
	assertDeletionRow(t, ctx, observed, accepted)
	if _, err := os.Stat(activeFiles[0]); err != nil {
		t.Fatalf("in-progress trace changed before proof: %v", err)
	}
	readEngineLog := func() []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(logDir, "java.log"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if got := bytes.Count(readEngineLog(), []byte("MILESTONE_INVOKE_STARTED ")); got != 2+earlierInvocations {
		t.Fatalf("Java started %d invocations before release", got)
	}
	if mode == "drain" || mode == "backend restart" {
		if mode == "backend restart" {
			stop()
		}
		release()
		select {
		case result := <-invoked:
			if mode == "drain" {
				result.want(t, 200, `"sessionId":"`+session+`"`, `"result":"staged/held-final-trace"`)
			}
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
		eventually(t, "independent authenticated proof on the sealed creation", func() bool {
			snapshot, witness, err := direct.ProbeDeletion(ctx, consoleKey(stageKey), namespace, accepted.historyID, emptyVersion)
			return err == nil && witness.IngressIdle && witness.ActivityTail != nil && *witness.ActivityTail > 0 &&
				slices.ContainsFunc(snapshot.Namespaces, func(row applicationclient.NamespacePublication) bool {
					return row.Namespace == namespace && row.PublicationVersion != nil && *row.PublicationVersion == emptyVersion && row.PriorGenerationsDrained
				})
		})
		assertDeletionRow(t, ctx, observed, accepted)
		pause(false)
		if mode == "backend restart" {
			restarted := New()
			restarted.proxy.expectedVersion = backend.proxy.expectedVersion
			setStageObserver(restarted, tls.client(t, observerPeer, restarted.proxy.expectedVersion), source)
			ready, stop := serveFixtureFromConfig(t, ctx, restarted, configPath, deps, logger)
			defer stop()
			waitForStatus(t, ctx, ready, http.StatusOK)
			waitStagePlacement(t, restarted)
			newState := stateOf(t, restarted)
			for i := 0; i < 3; i++ {
				assertDeletionRow(t, ctx, observed, accepted)
				snapshot, err := direct.Probe(ctx, consoleKey(stageKey))
				if err != nil || !observesVersion(snapshot, namespace, emptyVersion) || snapshot.InstanceID != identity.InstanceID {
					t.Fatalf("restart reissued deletion or restored original publication: %+v, %v", snapshot, err)
				}
				if !waitFor(ctx, 250*time.Millisecond) {
					t.Fatal(ctx.Err())
				}
			}
			if _, err := os.Stat(files[0]); err != nil {
				t.Fatalf("restarted backend cleaned finalized trace: %v", err)
			}
			if _, exists, err := newState.Applications.store.create(ctx, testissuer.OwnerEmail, "trace-writer"); err != nil || !exists {
				t.Fatalf("restart released the slug: %t, %v", exists, err)
			}
			if strings.Contains(log.String(), "Application deletion completed") || strings.Contains(log.String(), "in-flight work may have been interrupted") {
				t.Fatal("backend restart was logged as completed deletion or JVM interruption")
			}
			return
		}
	} else {
		if mode == "same pod" {
			sendPod("MODIFIED", drainPodDocument(oldUID, newContainer, false, running, "{}"))
		} else {
			sendPod("MODIFIED", drainPodDocument(oldUID, oldContainer, true, running, "{}"))
			sendPod("ADDED", drainPodDocument(replacementUID, newContainer, false, running, "{}"))
		}
		assertDeletionRow(t, ctx, observed, accepted)
		stopEngine()
		if _, err := os.Stat(activeFiles[0]); err != nil {
			t.Fatalf("old partial trace disappeared before positive Kubernetes proof: %v", err)
		}
		wrong := drainTerminated(oldContainer, "\n"+instanceMarker+jvmTwo+"\n", wireStamp)
		sendPod("MODIFIED", drainPodDocument(oldUID, newContainer, false, running, wrong))
		assertDeletionRow(t, ctx, observed, accepted)
		terminal := drainTerminated(oldContainer, string(markerBytes), wireStamp)
		if mode == "same pod" {
			sendPod("MODIFIED", drainPodDocument(oldUID, newContainer, false, running, terminal))
		} else {
			sendPod("DELETED", drainPodDocument(oldUID, oldContainer, true, terminal, "{}"))
		}
	}
	eventually(t, "fresh proof and cleanup of the original creation", func() bool {
		_, err := findApplication(ctx, observed, namespace)
		return errors.Is(err, sql.ErrNoRows)
	})
	eventually(t, "application completion log", func() bool { return strings.Contains(log.String(), "Application deletion completed") })
	if warned := strings.Contains(log.String(), "in-flight work may have been interrupted"); warned != (mode != "drain") {
		t.Fatalf("engine interruption warning = %t in %s case", warned, mode)
	}
	leaf, _ := savedupload.NamespaceDirectory(namespace)
	for _, dir := range []string{filepath.Join(packRoot, namespace), filepath.Join(uploadRoot, leaf), filepath.Join(traceRoot, namespace)} {
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("removed creation left %s: %v", dir, err)
		}
	}
	if countHistory("invocations", accepted.historyID) != 0 || countHistory("operations", accepted.historyID) != 0 ||
		!bytes.Equal(historyFixturePayloads(t, state.history, invocationsHistory, siblingApp.historyID), siblingInvocations) ||
		!bytes.Equal(historyFixturePayloads(t, state.history, operationsHistory, siblingApp.historyID), siblingOperations) {
		t.Fatal("cleanup did not isolate both history tables by creation")
	}
	for _, table := range []string{"cloud_staged_revisions", "cloud_publication_requests", "cloud_application_memberships", "cloud_application_integrations"} {
		assertCount(t, observed, "SELECT count(*) FROM "+table+" WHERE namespace = '"+namespace+"'", 0)
	}
	assertCount(t, observed, "SELECT count(*) FROM cloud_application_writers WHERE history_id = '"+accepted.historyID+"'", 0)
	assertCount(t, observed, "SELECT count(*) FROM cloud_owners WHERE id = "+fmt.Sprint(accepted.OwnerID), 1)
	for path, before := range siblingFiles {
		if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
			t.Fatalf("sibling bytes changed at %s: %v", path, err)
		}
	}
	if mode != "drain" {
		eventually(t, "terminal writer evidence persisted", func() bool {
			exited, err := writerExited(ctx, observed, EngineIdentity{PodUID: oldUID, InstanceID: identity.InstanceID})
			return err == nil && exited
		})
		return
	}
	if recreated := createStageApplication(t, ctx, base, ownerBearer, "trace-writer"); recreated != namespace {
		t.Fatalf("recreated namespace %s differs from %s", recreated, namespace)
	}
	fresh, err := findApplication(ctx, state.DB, namespace)
	if err != nil || fresh.historyID == accepted.historyID || fresh.TracePersistence == accepted.TracePersistence {
		t.Fatalf("recreated application did not get fresh identity/defaults: %+v, %v", fresh, err)
	}
	status, err := backend.ApplicationStatus(ctx, &state, owner, namespace)
	if err != nil || status.ServingStatus != "not_yet_published" || status.TracePersistence.Active != nil {
		t.Fatalf("fresh application picked up previous empty generation: %+v, %v", status, err)
	}
	doc, err := backend.InvocationDocumentation(ctx, &state, owner, namespace)
	if err != nil || len(doc.Paths) != 0 || doc.PublicationVersion != nil {
		t.Fatalf("fresh connected documentation = %+v, %v", doc, err)
	}
	invokeCall(ctx, base, namespace, ownerBearer, strings.NewReader(body)).want(t, 409, "not_yet_published")
	newReceipt := publish(namespace)
	backend.proxy.observer.diagnostics.publishFrom(namespace,
		diagnosticTestActivity(identity.InstanceID, "1", "delayed-previous-creation-activity"), EngineIdentity{PodUID: oldUID, InstanceID: identity.InstanceID})
	replacementRecent := diagnosticHTTP(t, base+createApplicationPath+"/"+namespace+"/diagnostics/activity", http.MethodGet, ownerBearer, "", "")
	replacementRecent.want(t, http.StatusOK)
	if bytes.Contains(replacementRecent.body, []byte("previous-creation-activity")) {
		t.Fatal("replacement recent activity contains an event from the deleted creation")
	}
	resumeOldPackRead()
	select {
	case err := <-oldPackResult:
		if !errors.Is(err, ErrApplicationNotFound) {
			t.Fatalf("delayed pack read crossed application creations: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	invokeCall(ctx, base, namespace, ownerBearer, strings.NewReader(body)).want(t, 200, "staged/held-final-trace")
	staleRequest := applicationclient.InvokeRequest{Namespace: namespace, Skill: "echo", CreationID: accepted.historyID,
		ExpectedInstanceID: identity.InstanceID, Input: json.RawMessage(`{"text":"stale"}`),
		Caller: applicationclient.InvokeCaller{Issuer: "fixture", Subject: "stale", Roles: []string{}}}
	staleWire := direct.Invoke(ctx, staleRequest, 5*time.Second)
	if staleWire.Disposition != applicationclient.InvokeRejected {
		t.Fatalf("stale internal Invoke request routed to the replacement: %+v", staleWire)
	}
	staleRequest.CreationID = fresh.historyID
	staleRequest.ExpectedInstanceID = jvmTwo
	wrongWire := direct.Invoke(ctx, staleRequest, 5*time.Second)
	if wrongWire.Disposition != applicationclient.InvokeRejected || wrongWire.Message == nil ||
		*wrongWire.Message != "The execution engine instance changed before dispatch" {
		t.Fatalf("wrong JVM Invoke lost its rejection diagnostic: %+v", wrongWire)
	}
	resumeOldInvocations()
	for _, result := range oldInvocations {
		select {
		case err := <-result:
			if !errors.Is(err, ErrApplicationNotFound) {
				t.Fatalf("delayed Invoke reached the replacement: %v", err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if got := countHistory("invocations", fresh.historyID); got != 1 {
		t.Fatalf("delayed original invocation recreated history: replacement has %d invocations", got)
	}
	finishOldSaves()
	returned := sendSavedCloud(ctx, base, http.MethodGet, namespace, "/"+savedupload.IDForTrace(savedFixtureTraceID)+"/raw", ownerBearer, nil)
	returned.want(t, http.StatusOK)
	if !bytes.Equal(returned.body, rawUpload) {
		t.Fatal("late admitted save did not retain its original bytes after recreation")
	}
	doc, err = backend.InvocationDocumentation(ctx, &state, owner, namespace)
	if err != nil || len(doc.Paths) == 0 || doc.PublicationVersion == nil || *doc.PublicationVersion != newReceipt.TargetVersion {
		t.Fatalf("first publication did not restore catalog: %+v, %v", doc, err)
	}
	tracePath := filepath.Join(traceRoot, namespace, oldTraceName)
	if err := os.MkdirAll(filepath.Dir(tracePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tracePath, oldTraceBytes, 0600); err != nil {
		t.Fatal(err)
	}
	resumeOld()
	for _, result := range pendingOldTrace {
		select {
		case err := <-result:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if data, err := os.ReadFile(tracePath); err != nil || !bytes.Equal(data, oldTraceBytes) {
		t.Fatalf("old retention affected replacement trace at the same path: %v", err)
	}
	oldCreation := retentionCreation{namespace, accepted.historyID}
	if _, err := state.retention.trimPackInventory(ctx, oldCreation, 0, oldPacks); !errors.Is(err, errRetentionIneligible) {
		t.Fatalf("old pack inventory accepted for the replacement: %v", err)
	}
	if err := state.retention.expireHistory(ctx, oldCreation); !errors.Is(err, errRetentionIneligible) || countHistory("invocations", fresh.historyID) == 0 {
		t.Fatalf("stale history expiry affected the replacement: %v", err)
	}
	report := func(id string, bytesUsed int64, at time.Time) error {
		t.Helper()
		request, err := json.Marshal(retentionReportInput{retentionSelection{namespace, id},
			retentionObservationInput{&bytesUsed, at}, retentionObservationInput{&bytesUsed, at}})
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = runRetentionMutation(ctx, &state, logger, "report", bytes.NewReader(request))
		return err
	}
	measured := time.Now().UTC()
	if err := report(fresh.historyID, 13, measured); err != nil {
		t.Fatal(err)
	}
	if err := report(accepted.historyID, 999, measured.Add(time.Hour)); !errors.Is(err, errRetentionIneligible) {
		t.Fatalf("stale measurement was accepted: %v", err)
	}
	if usage, ok := state.retentionUsage.get(retentionCreation{namespace, fresh.historyID}); !ok || usage.Engine.Bytes != 13 || usage.Packs.Bytes != 13 {
		t.Fatalf("replacement usage changed: %+v, %t", usage, ok)
	}
}

func pauseDeletionPackRead(t *testing.T, ctx context.Context, state *RuntimeState, manager cloudauth.Caller, namespace string) (func(), <-chan error) {
	t.Helper()
	admitted, release := make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	t.Cleanup(resume)
	result := make(chan error, 1)
	go func() {
		history, err := state.ListRetainedPacks(ctx, manager, namespace, func() (bool, error) {
			close(admitted)
			waitSignal(ctx, release)
			return true, ctx.Err()
		})
		if err == nil && len(history.Published) != 0 {
			err = fmt.Errorf("returned %d published packs without access to the new creation", len(history.Published))
		}
		result <- err
	}()
	select {
	case <-admitted:
	case err := <-result:
		t.Fatalf("pack read stopped before its authorized decode boundary: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return resume, result
}

func pauseDeletionInvocationBodies(t *testing.T, ctx context.Context, backend *Backend, state *RuntimeState,
	caller, owner cloudauth.Caller, namespace string,
) (func(), []<-chan error) {
	t.Helper()
	integration, err := state.Applications.CreateIntegration(ctx, owner, namespace, inputValue("old application only"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := state.Applications.IssueIntegrationKey(ctx, owner, namespace, integration.ID)
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	t.Cleanup(resume)
	var results []<-chan error
	for _, integrated := range []bool{false, true} {
		entered := make(chan struct{})
		result := make(chan error, 1)
		go func() {
			read := func() (invocationBody, error) {
				close(entered)
				if !waitSignal(ctx, release) {
					return invocationBody{}, ctx.Err()
				}
				return invocationBody{"application/json", strings.NewReader(`{"skill":"echo","input":{"text":"stale"},"caller":{"subject":"stale-user","roles":[]}}`)}, nil
			}
			arrival := state.history.arrival(ctx, invocationREST)
			if integrated {
				_, rejection, err := backend.invokeIntegration(ctx, state, namespace, key.Secret, arrival, read)
				if rejection != nil {
					err = rejection
				}
				result <- err
			} else {
				_, rejection, err := backend.Invoke(ctx, state, caller, namespace, arrival, read)
				if rejection != nil {
					err = rejection
				}
				result <- err
			}
		}()
		select {
		case <-entered:
		case err := <-result:
			t.Fatalf("Invoke stopped before its admitted body: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		results = append(results, result)
	}
	return resume, results
}

func pauseDeletionSaves(t *testing.T, ctx context.Context, backend *Backend, state *RuntimeState,
	owner cloudauth.Caller, namespace string, raw []byte,
) func() {
	t.Helper()
	input := func(overwrite bool) savedUploadInput {
		return savedUploadInput{
			stream: savedupload.Stream{Raw: bytes.NewReader(raw), DeclaredLength: int64(len(raw))},
			confirmation: savedupload.Confirmation{Destination: namespace, Overwrite: overwrite,
				RecordedFacts: savedupload.RecordedFacts{UploadID: savedupload.IDForTrace(savedFixtureTraceID), RecordedNamespace: "default"}},
		}
	}
	opened, unopened := make(chan struct{}), make(chan struct{})
	releaseOpened, releaseUnopened := make(chan struct{}), make(chan struct{})
	resumeOpened := sync.OnceFunc(func() { close(releaseOpened) })
	resumeUnopened := sync.OnceFunc(func() { close(releaseUnopened) })
	t.Cleanup(resumeOpened)
	t.Cleanup(resumeUnopened)
	openedResult, unopenedResult := make(chan error, 1), make(chan error, 1)
	go func() {
		quota := backend.checkManualUploadQuota(state.SavedUploads, namespace)
		_, err := backend.saveUpload(ctx, state, owner, namespace, inputValue(input(true)),
			func(ctx context.Context, observation savedupload.SaveObservation) *consolecore.Error {
				if domain := quota(ctx, observation); domain != nil {
					return domain
				}
				close(opened)
				waitSignal(ctx, releaseOpened)
				return nil
			})
		openedResult <- err
	}()
	go func() {
		_, err := backend.SaveUpload(ctx, state, owner, namespace, func() (savedUploadInput, error) {
			close(unopened)
			waitSignal(ctx, releaseUnopened)
			return input(false), ctx.Err()
		})
		unopenedResult <- err
	}()
	for _, signal := range []<-chan struct{}{opened, unopened} {
		select {
		case <-signal:
		case err := <-openedResult:
			t.Fatalf("opened save stopped before its pause: %v", err)
		case err := <-unopenedResult:
			t.Fatalf("unopened save stopped before its pause: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	return func() {
		t.Helper()
		resumeOpened()
		select {
		case err := <-openedResult:
			if err == nil {
				t.Fatal("save using removed collection unexpectedly completed")
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		resumeUnopened()
		select {
		case err := <-unopenedResult:
			if err != nil {
				t.Fatalf("admitted save could not create replacement collection: %v", err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func pauseDeletionRetention(t *testing.T, ctx context.Context, root *os.Root, state *RuntimeState, app Application,
	resume <-chan struct{},
) (string, []byte, []<-chan error) {
	t.Helper()
	traces := retentionTraces{reader: state.deletions.retained, logger: state.logger}
	inventory, err := traces.inventory(ctx, root, app.Namespace)
	if err != nil || len(inventory.files) != 1 {
		t.Fatalf("original trace inventory: %+v, %v", inventory, err)
	}
	candidate := inventory.files[0]
	data, err := root.ReadFile(filepath.Join(app.Namespace, candidate.name))
	if err != nil {
		t.Fatal(err)
	}
	selection := retentionSelection{app.Namespace, app.historyID}
	var results []<-chan error
	for _, pauseBeforeRecheck := range []bool{true, false} {
		entered := make(chan struct{})
		pause := func(ctx context.Context) error {
			close(entered)
			waitSignal(ctx, resume)
			return ctx.Err()
		}
		pass := traces
		if !pauseBeforeRecheck {
			pass.beforeRemove = func(ctx context.Context, _ *os.Root, _ string) error { return pause(ctx) }
		}
		result := make(chan error, 1)
		go func() {
			removed, err := pass.unlink(ctx, root, selection, inventory.directory, candidate, func(ctx context.Context, selection retentionSelection) error {
				if pauseBeforeRecheck {
					if err := pause(ctx); err != nil {
						return err
					}
				}
				return checkRetentionCreation(ctx, state.DB, selection.creation())
			})
			if removed || pauseBeforeRecheck && !errors.Is(err, errRetentionIneligible) || !pauseBeforeRecheck && err != nil {
				result <- fmt.Errorf("stale trace candidate at pause-before-recheck=%t: removed=%t, %v", pauseBeforeRecheck, removed, err)
				return
			}
			result <- nil
		}()
		select {
		case <-entered:
		case err := <-result:
			t.Fatalf("retention returned before reaching its pause: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		results = append(results, result)
	}
	return candidate.name, data, results
}

func deletionPodWatch(t *testing.T, listedPod string) (podSource, func(kind, pod string)) {
	t.Helper()
	events := make(chan string)
	applied := make(chan struct{}, 16)
	kube := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-token" || r.URL.Path != podCollection {
			t.Error("Kubernetes fixture lacked authenticated Pod authority")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("watch") == "" {
			fmt.Fprintf(w, `{"kind":"PodList","metadata":{"resourceVersion":"deletion-list"},"items":[%s]}`, listedPod)
			return
		}
		if r.URL.Query().Get("resourceVersion") != "deletion-list" {
			t.Error("watch did not continue the authenticated list")
		}
		w.(http.Flusher).Flush()
		for {
			select {
			case event := <-events:
				fmt.Fprintln(w, event)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	t.Cleanup(kube.Close)
	watcher := testPodWatcher(t, kube)
	source := func(ctx context.Context, logger *slog.Logger, update podUpdate) {
		watcher.run(ctx, logger, func(pods map[string]EnginePod, synchronized bool, exits ...engineExit) {
			update(pods, synchronized, exits...)
			select {
			case applied <- struct{}{}:
			case <-ctx.Done():
			}
		})
	}
	initial := sync.OnceFunc(func() { waitDrainWatchEvent(t, applied) })
	return source, func(kind, pod string) {
		t.Helper()
		initial()
		sendPodEvent(t, events, kind, pod)
		waitDrainWatchEvent(t, applied)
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
