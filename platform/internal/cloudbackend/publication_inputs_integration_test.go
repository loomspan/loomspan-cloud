package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type publicationWireInputs struct {
	path, instance string
	pack           []byte
	keys           map[string]json.RawMessage
	metadata       applicationclient.PublicationRequest
}

func TestPublishCapturedInputsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "publish_inputs")
	backend, tls, issuer := New(), makeStageTLS(t), newRESTIssuer(t)
	source := controlledStagePodSource()
	exchanges := make(chan publicationWireInputs, 12)
	var invalid atomic.Bool
	var validateGate atomic.Pointer[chan struct{}]
	var valueGate atomic.Pointer[chan struct{}]
	peer := tls.peer(t, publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, r *http.Request) {
		wire := publicationWireInputs{path: r.URL.Path, instance: r.Header.Get(applicationclient.ExpectedInstanceIDHeader)}
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			t.Error("engine did not receive multipart data")
			return
		}
		pack, _, err := r.FormFile("pack")
		if err != nil {
			t.Error("engine did not receive a ZIP")
			return
		}
		defer pack.Close()
		wire.pack, err = io.ReadAll(pack)
		fields := []byte(r.FormValue("metadata"))
		if err != nil || json.Unmarshal(fields, &wire.keys) != nil || json.Unmarshal(fields, &wire.metadata) != nil {
			t.Error("could not read engine request metadata")
			return
		}
		exchanges <- wire
		if r.URL.Path == "/internal/v1/validate" {
			if gate := validateGate.Swap(nil); gate != nil && !waitSignal(r.Context(), *gate) {
				return
			}
			if invalid.Load() {
				fmt.Fprint(w, invalidEngineReport)
			} else {
				fmt.Fprint(w, validEngineReport)
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}, func() string { return "[]" }))
	setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), source.run)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	source.update(t, true)
	waitStagePlacement(t, backend)
	type valueRead struct {
		namespace string
		names     []string
	}
	reads := make(chan valueRead, 8)
	state := stateOf(t, backend)
	realReader := state.publications.readValues
	state.publications.readValues = func(ctx context.Context, namespace string, names []string) (map[string]string, error) {
		reads <- valueRead{namespace, slices.Clone(names)}
		if gate := valueGate.Swap(nil); gate != nil && !waitSignal(ctx, *gate) {
			return nil, ctx.Err()
		}
		return realReader(ctx, namespace, names)
	}
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, owner, "sales")
	fixtureRoot := filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-variable-fixtures", "worked")
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(fixtureRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	var expected struct {
		Names       []string
		Occurrences []publicationpack.VariableOccurrence
	}
	if err := json.Unmarshal([]byte(read("expected.json")), &expected); err != nil {
		t.Fatal(err)
	}
	execution := read("loomspan/execution.yaml")
	skill := stageEntry{"loomspan/skills/read-record.yaml", read("loomspan/skills/read-record.yaml")}
	archive := func(namespace, label string) []byte {
		return stageArchive(t, namespace, strings.Replace(execution, "    sales:", "    "+namespace+":", 1), skill, stageEntry{"asset", label})
	}
	pack := archive(namespace, "first")
	discovered, err := publicationpack.Inspect(namespace, pack)
	if err != nil || !slices.Equal(discovered.Variables.Names, expected.Names) || len(discovered.Variables.Occurrences) != 6 {
		t.Fatalf("worked pack discovery changed: %v", err)
	}
	for index, occurrence := range expected.Occurrences {
		occurrence.Path = strings.Replace(occurrence.Path, ".sales.", "."+namespace+".", 1)
		if discovered.Variables.Occurrences[index] != occurrence {
			t.Fatalf("worked occurrence %d differs from its authored fixture location", index)
		}
	}
	edit := func(namespace, bearer, name, value string) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"name": name, "value": value})
		if err != nil {
			t.Fatal(err)
		}
		settingRequest(t, ctx, base, namespace, bearer, "/variables", string(body)).want(t, http.StatusNoContent)
	}
	next := func(path, namespace string, data []byte) publicationWireInputs {
		t.Helper()
		select {
		case wire := <-exchanges:
			fieldCount := 2
			if path == "/internal/v1/publish" {
				fieldCount = 5
				app, err := findApplication(ctx, state.DB, namespace)
				if err != nil || wire.metadata.CreationID != app.historyID || wire.instance != jvmOne {
					t.Fatalf("Publish did not carry the accepted creation and selected JVM: %v", err)
				}
			} else if wire.instance != "" {
				t.Fatal("non-mutating Validate carried an instance fence")
			}
			if wire.path != path || wire.metadata.Namespace != namespace || !bytes.Equal(wire.pack, data) ||
				len(wire.keys) != fieldCount || wire.keys["namespace"] == nil || wire.keys["runtimeSettings"] == nil ||
				(path == "/internal/v1/publish" && (wire.keys["publicationVersion"] == nil || wire.keys["variableValues"] == nil)) {
				t.Fatal("engine received unexpected metadata fields or ZIP bytes")
			}
			return wire
		case <-ctx.Done():
			t.Fatalf("engine did not receive %s", path)
			return publicationWireInputs{}
		}
	}
	stage := func(namespace, bearer string, data []byte) (string, publicationWireInputs) {
		t.Helper()
		reply := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(data))).revision(t, "completed")
		return reply.RevisionID, next("/internal/v1/validate", namespace, data)
	}
	values := map[string]string{
		"provider.key": "synthetic key", "app.region": " west ", "records.url": "https://records.example.test",
		"records.lookup-path": "/v2/records/{recordId}",
	}
	for name, value := range values {
		edit(namespace, owner, name, value)
	}
	edit(namespace, owner, "unused", "unreferenced fixture value")
	assertRead := func(namespace string) {
		t.Helper()
		select {
		case read := <-reads:
			if read.namespace != namespace || !slices.Equal(read.names, expected.Names) {
				t.Fatal("publication did not read the exact distinct names for its destination")
			}
		default:
			t.Fatal("publication did not read its referenced variables")
		}
	}
	assertSettings := func(wire publicationWireInputs, policy, timeout string) {
		t.Helper()
		want := applicationclient.RuntimeSettings{
			Session: applicationclient.SessionSettings{
				MissionTimeout: timeout,
				MaxDepth:       32,
				Attachments:    applicationclient.AttachmentSettings{MaxSize: "20971520B"},
				Quotas: applicationclient.RuntimeQuotas{MaxSkillInvocations: 64, MaxToolInvocations: 128,
					MaxLinterRetries: 32, MaxModelCalls: 64, MaxProviderAttempts: 192, MaxUsageUnits: 200000},
			},
			ExecutionTrace: applicationclient.TraceSettings{Persistence: policy},
		}
		if wire.metadata.RuntimeSettings != want {
			t.Fatal("engine received unexpected runtime settings")
		}
	}
	assertPublish := func(namespace string, data []byte, response publishHTTPResult, policy, timeout string, values map[string]string) publicationReceipt {
		t.Helper()
		receipt := response.receipt(t, http.StatusOK, publicationSucceeded)
		publish := next("/internal/v1/publish", namespace, data)
		assertSettings(publish, policy, timeout)
		if publish.metadata.PublicationVersion != receipt.TargetVersion || !maps.Equal(publish.metadata.VariableValues, values) {
			t.Fatal("Publish did not reuse exact captured inputs")
		}
		return receipt
	}
	editTimeout := func(input string) {
		t.Helper()
		settingRequest(t, ctx, base, namespace, owner, "/settings/mission-timeout", input).want(t, http.StatusNoContent)
	}
	editTimeout(`{"override":"1m10.125s"}`)
	revision, staged := stage(namespace, owner, pack)
	assertSettings(staged, "ONERROR", "70125ms")
	release := make(chan struct{})
	validateGate.Store(&release)
	inFlight := make(chan publishHTTPResult, 1)
	go func() { inFlight <- publicationCall(ctx, http.MethodPost, base, namespace, owner, revision) }()
	assertSettings(next("/internal/v1/validate", namespace, pack), "ONERROR", "70125ms")
	assertRead(namespace)
	const replacement = " edited region "
	edit(namespace, owner, "app.region", replacement)
	settingRequest(t, ctx, base, namespace, owner, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`).
		want(t, http.StatusNoContent)
	editTimeout(`{"override":"80s"}`)
	close(release)
	assertPublish(namespace, pack, <-inFlight, "ONERROR", "70125ms", values)

	values["app.region"] = replacement
	pack = archive(namespace, "edited")
	revision, staged = stage(namespace, owner, pack)
	assertSettings(staged, "ALWAYS", "80s")
	response := publicationCall(ctx, http.MethodPost, base, namespace, owner, revision)
	assertSettings(next("/internal/v1/validate", namespace, pack), "ALWAYS", "80s")
	assertRead(namespace)
	current := assertPublish(namespace, pack, response, "ALWAYS", "80s", values)

	otherOwner := issuer.bearer(t, "other@example.test")
	other := createStageApplication(t, ctx, base, otherOwner, "west")
	otherValues := map[string]string{
		"provider.key": "second synthetic key", "app.region": "east", "records.url": "https://other.example.test",
		"records.lookup-path": "/other/{recordId}",
	}
	for name, value := range otherValues {
		edit(other, otherOwner, name, value)
	}
	otherPack := archive(other, "other")
	otherRevision, staged := stage(other, otherOwner, otherPack)
	assertSettings(staged, "ONERROR", "60s")
	response = publicationCall(ctx, http.MethodPost, base, other, otherOwner, otherRevision)
	assertSettings(next("/internal/v1/validate", other, otherPack), "ONERROR", "60s")
	assertRead(other)
	assertPublish(other, otherPack, response, "ONERROR", "60s", otherValues)

	pack = archive(namespace, "rejected")
	revision, staged = stage(namespace, owner, pack)
	assertSettings(staged, "ALWAYS", "80s")
	variables := state.variables.(postgresVariableStore)
	remove, err := http.NewRequestWithContext(ctx, http.MethodDelete, base+createApplicationPath+"/"+namespace+"/variables?name=app.region", nil)
	if err != nil {
		t.Fatal(err)
	}
	remove.Header.Set("Authorization", owner)
	removed := sendStage(http.DefaultClient, remove)
	(publishHTTPResult{status: removed.status, body: removed.body, err: removed.err}).want(t, http.StatusNoContent)
	invalid.Store(true)
	assertRejected := func() {
		t.Helper()
		response := publicationCall(ctx, http.MethodPost, base, namespace, owner, revision)
		receipt := response.receipt(t, http.StatusUnprocessableEntity, publicationFailed)
		assertSettings(next("/internal/v1/validate", namespace, pack), "ALWAYS", "80s")
		assertRead(namespace)
		if receipt.Message == nil {
			t.Fatal("failed receipt has no validation message")
		}
		message := *receipt.Message
		last := strings.Index(message, "loomspan/skills/file.yaml: executor: Unknown executor")
		if last < 0 {
			t.Fatal("failure receipt lost the independent engine finding")
		}
		for index, occurrence := range discovered.Variables.Occurrences {
			if occurrence.Name != "app.region" {
				continue
			}
			at := strings.Index(message, occurrence.Source+": "+occurrence.Path)
			if at <= last || at < 0 {
				t.Fatalf("missing or misplaced authored occurrence %d in rejected receipt", index)
			}
			last = at
		}
		for _, value := range values {
			if strings.Contains(message, value) {
				t.Fatal("failure receipt exposed a variable value")
			}
		}
		get := publicationCall(ctx, http.MethodGet, base, namespace, owner, receipt.RequestID)
		get.receipt(t, http.StatusOK, publicationFailed)
		if !bytes.Equal(response.body, get.body) {
			t.Fatal("failed acceptance did not retain its original receipt")
		}
	}
	assertRejected()
	blank := variables.key.Seal(nil, nil, []byte(" \t"), variableContext(namespace, "app.region"))
	sqlExec(t, state.DB, "INSERT INTO cloud_application_variables (namespace, name, ciphertext) VALUES ($1, $2, $3)",
		namespace, []byte("app.region"), blank)
	assertRejected()
	sqlExec(t, state.DB, "UPDATE cloud_application_variables SET ciphertext=$1 WHERE namespace=$2 AND name=$3",
		[]byte("corrupted synthetic ciphertext"), namespace, []byte("app.region"))
	response = publicationCall(ctx, http.MethodPost, base, namespace, owner, revision)
	response.receipt(t, http.StatusServiceUnavailable, publicationFailed)
	response.want(t, http.StatusServiceUnavailable, "Could not read the application variables")
	assertRead(namespace)
	if len(exchanges) != 0 || len(reads) != 0 {
		t.Fatal("validation failure dispatched Publish or captured values more than once")
	}
	saved, err := backend.CurrentConfirmedPublication(ctx, namespace)
	if err != nil || saved.Version != current.TargetVersion || currentStage(t, state.DB, namespace) != revision {
		t.Fatal("a rejected candidate changed the current or staged selection")
	}
	edit(namespace, owner, "app.region", replacement)
	finishRead := make(chan struct{})
	valueGate.Store(&finishRead)
	go func() { inFlight <- publicationCall(ctx, http.MethodPost, base, namespace, owner, revision) }()
	eventually(t, "value reader paused before placement selection", func() bool { return len(reads) == 1 })
	assertRead(namespace)
	source.update(t, false)
	eventually(t, "previous placement withdrawn", func() bool {
		_, admitted, _ := backend.publicationTarget()
		return !admitted
	})
	close(finishRead)
	response = <-inFlight
	response.receipt(t, http.StatusServiceUnavailable, publicationFailed)
	response.want(t, http.StatusServiceUnavailable, "No current authenticated snapshot")
	if len(exchanges) != 0 {
		t.Fatal("variable capture allowed Validate to dispatch to withdrawn placement")
	}
}

func settingRequest(t *testing.T, ctx context.Context, base, namespace, bearer, route, body string) publishHTTPResult {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, base+createApplicationPath+"/"+namespace+route, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", bearer)
	request.Header.Set("Content-Type", "application/json")
	result := sendStage(http.DefaultClient, request)
	return publishHTTPResult{status: result.status, body: result.body, err: result.err}
}
