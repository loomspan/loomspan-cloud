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
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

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
