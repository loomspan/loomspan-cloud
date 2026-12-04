package cloudbackend

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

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
	gateCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(gateCtx, stageJavaLauncher(), "--add-modules", "jdk.jdi", "testdata/deletion/FinalTraceWriteGate.java")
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
