package cloudbackend

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type reviewedPackReply struct {
	status int
	body   string
}

type reviewedPackExchange struct {
	publicationWireInputs
	reply chan reviewedPackReply
}

type reviewedPackFixture struct {
	ctx               context.Context
	backend           *Backend
	db                *sql.DB
	base, owner, root string
	foreign           string
	namespace         string
	source            stagePodSource
	exchanges         chan reviewedPackExchange
	observerSource    podSource
	engineClient      *applicationclient.Client
	config            cloudconfig.Postgres
	issuer            *restIssuer
	stop              func()
}

func startReviewedPackFixture(t *testing.T, suffix string) reviewedPackFixture {
	t.Helper()
	return startReviewedPackFixtureWithObservation(t, suffix, func() string { return "[]" })
}

func startReviewedPackFixtureWithObservation(t *testing.T, suffix string, namespaces func() string) reviewedPackFixture {
	t.Helper()
	return startReviewedPackFixtureWithInvoke(t, suffix, namespaces, nil)
}

func startReviewedPackFixtureWithInvoke(t *testing.T, suffix string, namespaces func() string, invoke http.HandlerFunc) reviewedPackFixture {
	t.Helper()
	return startReviewedPackFixtureWithStartup(t, suffix, namespaces, invoke, StartupDependencies{}, slog.New(slog.DiscardHandler))
}

func startReviewedPackFixtureWithStartup(t *testing.T, suffix string, namespaces func() string, invoke http.HandlerFunc,
	deps StartupDependencies, logger *slog.Logger,
) reviewedPackFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	t.Cleanup(cancel)
	backend, issuer, tls := New(), newRESTIssuer(t), makeStageTLS(t)
	exchanges := make(chan reviewedPackExchange, 8)
	observe := publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, req *http.Request) {
		exchange := reviewedPackExchange{reply: make(chan reviewedPackReply, 1)}
		exchange.path = req.URL.Path
		if err := req.ParseMultipartForm(2 << 20); err != nil {
			t.Error(err)
			return
		}
		pack, _, err := req.FormFile("pack")
		if err != nil {
			t.Error(err)
			return
		}
		defer pack.Close()
		exchange.pack, err = io.ReadAll(pack)
		metadata := []byte(req.FormValue("metadata"))
		if err != nil || json.Unmarshal(metadata, &exchange.keys) != nil || json.Unmarshal(metadata, &exchange.metadata) != nil {
			t.Error("invalid engine multipart metadata")
			return
		}
		exchanges <- exchange
		select {
		case reply := <-exchange.reply:
			if reply.status == 0 {
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				conn.Close()
				return
			}
			w.WriteHeader(reply.status)
			fmt.Fprint(w, reply.body)
		case <-req.Context().Done():
		}
	}, namespaces)
	peer := tls.peer(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if invoke != nil && req.URL.Path == "/internal/v1/invoke" {
			invoke(w, req)
			return
		}
		observe(w, req)
	}))
	source := controlledStagePodSource()
	engineClient := tls.client(t, peer, backend.proxy.expectedVersion)
	observerSource := func(ctx context.Context, logger *slog.Logger, update podUpdate) {
		source.run(ctx, logger, func(pods map[string]EnginePod, synchronized bool, deleted ...EnginePod) {
			if invoke != nil {
				for uid, pod := range pods {
					pod.Ready = true
					pods[uid] = pod
				}
			}
			update(pods, synchronized, deleted...)
		})
	}
	setStageObserver(backend, engineClient, observerSource)
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, suffix)
	root := t.TempDir()
	deps.IssuerTransport, deps.PackRoot = issuer.server.Client().Transport, root
	address, stop := serveFixture(t, ctx, backend, fixture, deps, logger, issuer.url)
	waitForStatus(t, ctx, address, http.StatusOK)
	base := strings.TrimSuffix(address, ReadinessPath)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, owner, "sales")
	source.update(t, true)
	waitStagePlacement(t, backend)
	return reviewedPackFixture{
		ctx: ctx, backend: backend, db: stateOf(t, backend).DB, base: base, owner: owner,
		root: root, foreign: issuer.bearer(t, "other@example.test"), namespace: namespace, source: source, exchanges: exchanges,
		observerSource: observerSource, engineClient: engineClient, config: fixture, issuer: issuer, stop: stop,
	}
}

func (fixture reviewedPackFixture) request(ctx context.Context, namespace, endpoint, body string) *http.Request {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fixture.base+createApplicationPath+"/"+namespace+endpoint, strings.NewReader(body))
	if err != nil {
		panic(err)
	}
	req.Header.Set("Authorization", fixture.owner)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func (fixture reviewedPackFixture) explicit(ctx context.Context, namespace, id string) *http.Request {
	return fixture.request(ctx, namespace, "/validate", fmt.Sprintf(`{"stagedRevisionId":%q}`, id))
}

func (fixture reviewedPackFixture) upload(data []byte) *http.Request {
	return stageRequest(fixture.ctx, stageURL(fixture.base, fixture.namespace), fixture.owner, bytes.NewReader(data))
}

func startReviewedRequest(req *http.Request) <-chan stageHTTPResult {
	result := make(chan stageHTTPResult, 1)
	go func() { result <- sendStage(http.DefaultClient, req) }()
	return result
}

func (fixture reviewedPackFixture) next(t *testing.T, path string, data []byte) reviewedPackExchange {
	t.Helper()
	select {
	case got := <-fixture.exchanges:
		if got.path != path || got.metadata.Namespace != fixture.namespace || !bytes.Equal(got.pack, data) ||
			got.keys["runtimeSettings"] == nil || (got.keys["variableValues"] != nil) != (path == "/internal/v1/publish") {
			t.Fatalf("wrong engine exchange for %s: %s %+v", path, got.path, got.keys)
		}
		return got
	case <-time.After(6 * time.Second):
		t.Fatalf("expected engine request %s", path)
		return reviewedPackExchange{}
	}
}

func (fixture reviewedPackFixture) stage(t *testing.T, data []byte, report string) stageHTTPResult {
	t.Helper()
	out := startReviewedRequest(fixture.upload(data))
	fixture.next(t, "/internal/v1/validate", data).reply <- reviewedPackReply{200, report}
	return readStageResponse(t, out)
}

func (fixture reviewedPackFixture) revision(t *testing.T, id string) stagedRevision {
	t.Helper()
	saved, err := lookupStagedRevision(fixture.ctx, fixture.db, revisionKey{fixture.namespace, id})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func (fixture reviewedPackFixture) set(t *testing.T, route, body string) {
	t.Helper()
	settingRequest(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, route, body).want(t, 204)
}

func TestPostgresExplicitValidationIntegration(t *testing.T) {
	fixture := startReviewedPackFixture(t, "explicit_validation")
	namespace, ctx := fixture.namespace, fixture.ctx
	fixture.set(t, "/variables", `{"name":"region","value":"west"}`)
	packA := stageArchive(t, namespace, "loomspan: {}\n",
		stageEntry{"loomspan/skills/file.yaml", "name: echo\nexecutor: echo\nconfig: {configured: [{$var: region}, {$var: region}], missing: [{$var: endpoint}, {$var: endpoint}]}\n"})
	initial := fixture.stage(t, packA, invalidEngineReport)
	a := initial.revision(t, "completed")
	initialSaved := fixture.revision(t, a.RevisionID)
	initialMissing := []publicationpack.VariableOccurrence{
		{Name: "endpoint", Source: "loomspan/skills/file.yaml", Path: "config.missing[0]"},
		{Name: "endpoint", Source: "loomspan/skills/file.yaml", Path: "config.missing[1]"},
	}
	if initialSaved.CheckedAt == nil || a.Validation.CompletedAt == nil ||
		!initialSaved.CheckedAt.Equal(*a.Validation.CompletedAt) ||
		!slices.Equal(a.Validation.MissingVariables, initialMissing) {
		t.Fatalf("original validation metadata = %+v", a.Validation)
	}
	if replay := sendStage(http.DefaultClient, fixture.upload(packA)); !bytes.Equal(initial.body, replay.body) {
		t.Fatalf("saved invalid advice was not replayed: %s", replay.body)
	}
	packB := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "B"})
	b := fixture.stage(t, packB, validEngineReport).revision(t, "completed")
	bSaved := fixture.revision(t, b.RevisionID)
	fixture.set(t, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`)
	fixture.set(t, "/variables", `{"name":"endpoint","value":"configured-now"}`)
	fixture.removeRegion(t)
	recheck := startReviewedRequest(fixture.explicit(ctx, namespace, a.RevisionID))
	exchange := fixture.next(t, "/internal/v1/validate", packA)
	if exchange.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ALWAYS" {
		t.Fatal("explicit check did not use the current saved settings")
	}
	packC := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "C"})
	c := fixture.stage(t, packC, validEngineReport).revision(t, "completed")
	exchange.reply <- reviewedPackReply{200, invalidEngineReport}
	checked := readStageResponse(t, recheck).revision(t, "completed")
	updated := fixture.revision(t, a.RevisionID)
	want := []publicationpack.VariableOccurrence{
		{Name: "region", Source: "loomspan/skills/file.yaml", Path: "config.configured[0]"},
		{Name: "region", Source: "loomspan/skills/file.yaml", Path: "config.configured[1]"},
	}
	if checked.RevisionID != a.RevisionID || checked.Validation.EngineReport.Valid ||
		len(checked.Validation.EngineReport.Issues) != 1 || !slices.Equal(checked.Validation.MissingVariables, want) ||
		checked.Validation.CompletedAt == nil || !checked.Validation.CompletedAt.After(*a.Validation.CompletedAt) ||
		updated.CheckedAt == nil || !updated.CheckedAt.Equal(*checked.Validation.CompletedAt) ||
		updated.Actor != initialSaved.Actor || !updated.StagedAt.Equal(initialSaved.StagedAt) ||
		currentStage(t, fixture.db, namespace) != c.RevisionID ||
		!fixture.revision(t, b.RevisionID).CheckedAt.Equal(*bSaved.CheckedAt) {
		t.Fatalf("the fresh historical check changed another revision or lost advice: %+v", checked)
	}
	interrupted := startReviewedRequest(fixture.explicit(ctx, namespace, a.RevisionID))
	fixture.next(t, "/internal/v1/validate", packA).reply <- reviewedPackReply{200, `{"valid":false,"issues":[`}
	raw := readStageResponse(t, interrupted)
	var unavailable stageResult
	if raw.status != 200 || json.Unmarshal(raw.body, &unavailable) != nil ||
		unavailable.RevisionID != a.RevisionID || unavailable.Validation.Status != "unavailable" ||
		unavailable.Validation.CompletedValidation != nil || unavailable.Validation.CompletedAt != nil ||
		!strings.Contains(unavailable.Validation.Message, "Retry validation") {
		t.Fatalf("interrupted explicit response = %d %s", raw.status, raw.body)
	}
	preserved := fixture.revision(t, a.RevisionID)
	if !preserved.CheckedAt.Equal(*updated.CheckedAt) || !slices.Equal(preserved.Report.MissingVariables, want) {
		t.Fatal("interrupted recheck replaced the last completed advice")
	}
	nextA := fixture.stage(t, packA, validEngineReport).revision(t, "completed")
	if nextA.RevisionID == a.RevisionID || fixture.revision(t, nextA.RevisionID).Digest != updated.Digest {
		t.Fatal("reupload of historical bytes failed to create a new revision on the same digest")
	}
	other := createStageApplication(t, ctx, fixture.base, fixture.owner, "other")
	if err := os.Remove(filepath.Join(fixture.root, namespace, packFilename(bSaved.Digest))); err != nil {
		t.Fatal(err)
	}
	for _, selector := range []struct{ namespace, id string }{
		{namespace, "unknown"}, {other, a.RevisionID}, {namespace, b.RevisionID},
	} {
		response := sendStage(http.DefaultClient, fixture.explicit(ctx, selector.namespace, selector.id))
		assertMessage(t, response.status, response.header.Get("Content-Type"), response.body, 404)
	}
	packPath := filepath.Join(fixture.root, namespace, packFilename(updated.Digest))
	if err := os.WriteFile(packPath, []byte("corrupt fixture ZIP"), 0600); err != nil {
		t.Fatal(err)
	}
	integrity := sendStage(http.DefaultClient, fixture.explicit(ctx, namespace, a.RevisionID))
	assertMessage(t, integrity.status, integrity.header.Get("Content-Type"), integrity.body, 503)

	gate, err := fixture.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback()
	if _, err := gate.ExecContext(ctx, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace); err != nil {
		t.Fatal(err)
	}
	waiting := startReviewedRequest(fixture.explicit(ctx, namespace, a.RevisionID))
	awaitStagingRowWait(t, ctx, fixture.db, 1)
	if err := gate.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, deleting := range []stageHTTPResult{
		readStageResponse(t, waiting),
		sendStage(http.DefaultClient, fixture.explicit(ctx, namespace, a.RevisionID)),
	} {
		assertMessage(t, deleting.status, deleting.header.Get("Content-Type"), deleting.body, 409)
		if !strings.Contains(string(deleting.body), `"reason":"Deleting"`) {
			t.Fatalf("deleting revalidation response = %s", deleting.body)
		}
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 0)
	if len(fixture.exchanges) != 0 {
		t.Fatal("selection rejection started an engine check")
	}
}

func (fixture reviewedPackFixture) removeRegion(t *testing.T) {
	t.Helper()
	req := fixture.request(fixture.ctx, fixture.namespace, "/variables?name=region", "")
	req.Method = http.MethodDelete
	reviewedPublicationResponse(sendStage(http.DefaultClient, req)).want(t, 204)
}

func TestPostgresExplicitValidationOverlap(t *testing.T) {
	fixture := startReviewedPackFixture(t, "explicit_overlap")
	ctx, namespace := fixture.ctx, fixture.namespace
	staging := stateOf(t, fixture.backend).staging
	staging.store = stageWaitStore{staging.store}
	attached := make(chan struct{}, 1)
	handler := fixture.backend.servingHandler()
	waiter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req = req.WithContext(&stageWaitContext{Context: req.Context(), attached: attached})
		handler.ServeHTTP(w, req)
	}))
	t.Cleanup(waiter.Close)
	pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "uncached"})
	unavailable := fixture.stage(t, pack, `{"valid":`).revision(t, "unavailable")
	id := unavailable.RevisionID
	caller, disconnect := context.WithCancel(ctx)
	defer disconnect()
	first := startReviewedRequest(fixture.explicit(caller, namespace, id))
	firstExchange := fixture.next(t, "/internal/v1/validate", pack)

	duplicate := startReviewedRequest(stageRequest(ctx, stageURL(waiter.URL, namespace), fixture.owner, bytes.NewReader(pack)))
	awaitSignal(t, attached)
	fixture.set(t, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`)
	second := startReviewedRequest(fixture.explicit(ctx, namespace, id))
	secondExchange := fixture.next(t, "/internal/v1/validate", pack)
	if firstExchange.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ONERROR" ||
		secondExchange.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ALWAYS" {
		t.Fatal("explicit checks did not use separate snapshots of settings")
	}
	disconnect()
	if disconnected := readStageResponse(t, first); !errors.Is(disconnected.err, context.Canceled) {
		t.Fatalf("disconnected validation caller = %v", disconnected.err)
	}
	secondExchange.reply <- reviewedPackReply{200, validEngineReport}
	secondReport := readStageResponse(t, second).revision(t, "completed")
	firstExchange.reply <- reviewedPackReply{200, invalidEngineReport}
	firstReport := readStageResponse(t, duplicate).revision(t, "completed")
	if firstReport.RevisionID != id || firstReport.Validation.EngineReport.Valid ||
		secondReport.RevisionID != id || !secondReport.Validation.EngineReport.Valid ||
		firstReport.Validation.CompletedAt == nil || secondReport.Validation.CompletedAt == nil ||
		!firstReport.Validation.CompletedAt.After(*secondReport.Validation.CompletedAt) {
		t.Fatal("automatic Stage did not join the explicit check or completion order was lost")
	}
	replay := sendStage(http.DefaultClient, fixture.upload(pack)).revision(t, "completed")
	if replay.Validation.EngineReport.Valid || !replay.Validation.CompletedAt.Equal(*firstReport.Validation.CompletedAt) ||
		len(fixture.exchanges) != 0 {
		t.Fatal("last completed attempt did not win the saved advisory report")
	}
}

func (fixture reviewedPackFixture) publish(selected, confirmation string) *http.Request {
	body := fmt.Sprintf(`{"selectedRevisionId":%q}`, selected)
	if confirmation != "" {
		body = fmt.Sprintf(`{"selectedRevisionId":%q,"currentStagedRevisionId":%q}`, selected, confirmation)
	}
	return fixture.request(fixture.ctx, fixture.namespace, "/publish", body)
}

func reviewedPublicationResponse(result stageHTTPResult) publishHTTPResult {
	return publishHTTPResult{result.status, result.body, result.err}
}

func TestReviewedPublicationIntegration(t *testing.T) {
	fixture := startReviewedPackFixture(t, "reviewed_publish")
	namespace := fixture.namespace
	placement, admitted, _ := fixture.backend.publicationTarget()
	if !admitted || placement.Pod.Ready {
		t.Fatal("the empty Ready=False engine is not eligible for a first publication")
	}
	otherPack := func(label string) []byte {
		return stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
	}
	reviewedPack := func(label string) []byte {
		return stageArchive(t, namespace, "loomspan: {}\n",
			stageEntry{"loomspan/skills/file.yaml", "name: echo\nexecutor: echo\nconfig: {configured: {$var: region}}\n"},
			stageEntry{"asset", label})
	}
	fixture.set(t, "/variables", `{"name":"region","value":"west"}`)
	packA := reviewedPack("A")
	a := fixture.stage(t, packA, validEngineReport).revision(t, "completed")
	aSaved := fixture.revision(t, a.RevisionID)
	b := fixture.stage(t, otherPack("B"), validEngineReport).revision(t, "completed")
	warn := func(selected, confirmation, current string) {
		t.Helper()
		result := reviewedPublicationResponse(sendStage(http.DefaultClient, fixture.publish(selected, confirmation)))
		result.want(t, 409, `"code":"stale_selection"`, fmt.Sprintf(`"selectedRevisionId":%q`, selected),
			fmt.Sprintf(`"currentStagedRevisionId":%q`, current))
		if bytes.Contains(result.body, []byte("requestId")) || bytes.Contains(result.body, []byte("targetVersion")) {
			t.Fatal("stale selection allocated a receipt")
		}
	}
	warn(a.RevisionID, "", b.RevisionID)
	c := fixture.stage(t, otherPack("C"), validEngineReport).revision(t, "completed")
	warn(a.RevisionID, b.RevisionID, c.RevisionID)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 0)
	fixture.set(t, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`)
	accept := startReviewedRequest(fixture.publish(a.RevisionID, c.RevisionID))
	validate := fixture.next(t, "/internal/v1/validate", packA)
	if validate.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ALWAYS" {
		t.Fatal("fresh review did not use captured settings")
	}
	validate.reply <- reviewedPackReply{200, validEngineReport}
	dispatch := fixture.next(t, "/internal/v1/publish", packA)
	if len(dispatch.metadata.VariableValues) != 1 || dispatch.metadata.VariableValues["region"] != "west" ||
		dispatch.metadata.RuntimeSettings != validate.metadata.RuntimeSettings {
		t.Fatal("Publish did not reuse the captured settings and values")
	}
	dispatch.reply <- reviewedPackReply{204, ""}
	receipt := reviewedPublicationResponse(readStageResponse(t, accept)).receipt(t, 200, publicationSucceeded)
	publicationCall(fixture.ctx, http.MethodGet, fixture.base, namespace, fixture.owner, receipt.RequestID).
		receipt(t, 200, publicationSucceeded)
	current, err := fixture.backend.CurrentConfirmedPublication(fixture.ctx, namespace)
	if err != nil || current.RevisionID != a.RevisionID || current.Version != receipt.TargetVersion ||
		currentStage(t, fixture.db, namespace) != c.RevisionID ||
		!fixture.revision(t, a.RevisionID).CheckedAt.Equal(*aSaved.CheckedAt) {
		t.Fatalf("reviewed publication changed stage or advice: %+v, %v", current, err)
	}
	fixture.removeRegion(t)
	fixture.source.update(t, false)
	eventually(t, "engine offline", func() bool {
		_, admitted, _ := fixture.backend.publicationTarget()
		return !admitted
	})
	warn(a.RevisionID, "", c.RevisionID)
	repeat := reviewedPublicationResponse(sendStage(http.DefaultClient, fixture.publish(a.RevisionID, c.RevisionID)))
	repeat.want(t, 200, `"code":"already_published"`)
	bPath := filepath.Join(fixture.root, namespace, packFilename(fixture.revision(t, b.RevisionID).Digest))
	if err := os.Remove(bPath); err != nil {
		t.Fatal(err)
	}
	removed := reviewedPublicationResponse(sendStage(http.DefaultClient, fixture.publish(b.RevisionID, c.RevisionID)))
	removed.want(t, 409, "Re-upload")
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)
	if len(fixture.exchanges) != 0 {
		t.Fatal("review warning, already published, or removed ZIP dispatched engine work")
	}

	fixture.source.update(t, true)
	waitStagePlacement(t, fixture.backend)
	packD := reviewedPack("D")
	d := fixture.stage(t, packD, validEngineReport).revision(t, "completed")
	e := fixture.stage(t, otherPack("E"), validEngineReport).revision(t, "completed")
	assertFailure := func(result stageHTTPResult, status int, message string) {
		t.Helper()
		post := reviewedPublicationResponse(result)
		failed := post.receipt(t, status, publicationFailed)
		if failed.Message == nil || !strings.Contains(*failed.Message, message) {
			t.Fatalf("failed receipt = %+v", failed)
		}
		byID := publicationCall(fixture.ctx, http.MethodGet, fixture.base, namespace, fixture.owner, failed.RequestID)
		if fetched := byID.receipt(t, 200, publicationFailed); fetched.Message == nil || *fetched.Message != *failed.Message {
			t.Fatal("failed receipt diagnostic was not retained")
		}
	}
	missing := startReviewedRequest(fixture.publish(d.RevisionID, e.RevisionID))
	fixture.next(t, "/internal/v1/validate", packD).reply <- reviewedPackReply{200, validEngineReport}
	assertFailure(readStageResponse(t, missing), 422, "region")
	fixture.set(t, "/variables", `{"name":"region","value":"east"}`)
	unavailable := startReviewedRequest(fixture.publish(d.RevisionID, e.RevisionID))
	fixture.next(t, "/internal/v1/validate", packD).reply <- reviewedPackReply{503, ""}
	assertFailure(readStageResponse(t, unavailable), 503, "unavailable")
	rejected := startReviewedRequest(fixture.publish(d.RevisionID, e.RevisionID))
	fixture.next(t, "/internal/v1/validate", packD).reply <- reviewedPackReply{200, validEngineReport}
	const diagnostic = "  Engine rejected this review.\r\n"
	fixture.next(t, "/internal/v1/publish", packD).reply <- reviewedPackReply{409, diagnostic}
	rejection := reviewedPublicationResponse(readStageResponse(t, rejected)).receipt(t, 409, publicationFailed)
	if rejection.Message == nil || *rejection.Message != diagnostic {
		t.Fatalf("engine rejection diagnostic changed: %+v", rejection)
	}
	current, err = fixture.backend.CurrentConfirmedPublication(fixture.ctx, namespace)
	if err != nil || current.Version != receipt.TargetVersion || currentStage(t, fixture.db, namespace) != e.RevisionID ||
		len(fixture.exchanges) != 0 {
		t.Fatalf("historical failure changed selection or dispatched extra work: %+v, %v", current, err)
	}
}
