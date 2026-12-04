package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func lifecycleGET(ctx context.Context, base, namespace, bearer, path string) stageHTTPResult {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+createApplicationPath+"/"+namespace+path, nil)
	if err != nil {
		return stageHTTPResult{err: err}
	}
	request.Header.Set("Authorization", bearer)
	return sendStage(http.DefaultClient, request)
}

func readLifecycleStatus(t *testing.T, ctx context.Context, base, namespace, bearer string) applicationStatusView {
	t.Helper()
	response := lifecycleGET(ctx, base, namespace, bearer, "/status")
	reviewedPublicationResponse(response).want(t, 200)
	var status applicationStatusView
	if err := json.Unmarshal(response.body, &status); err != nil || status.ApplicationID != namespace {
		t.Fatalf("invalid application status %s: %v", response.body, err)
	}
	return status
}

func TestApplicationLifecycleHistoryIntegration(t *testing.T) {
	var observed atomic.Pointer[restartObservation]
	var probes, invokes atomic.Int32
	fixture := startReviewedPackFixtureWithInvoke(t, "lifecycle_history", func() string {
		probes.Add(1)
		return restartObservationRows(observed.Load())
	}, func(w http.ResponseWriter, _ *http.Request) {
		invokes.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"result":%q,"sessionId":"history"}`, observed.Load().version)
	})
	ctx, base, namespace, bearer := fixture.ctx, fixture.base, fixture.namespace, fixture.owner
	otherNamespace := createStageApplication(t, ctx, base, fixture.foreign, "other")
	latest := func() *publicationReceipt {
		t.Helper()
		response := lifecycleGET(ctx, base, namespace, bearer, "/latest-operation")
		reviewedPublicationResponse(response).want(t, 200)
		var view latestOperationView
		if err := json.Unmarshal(response.body, &view); err != nil {
			t.Fatal(err)
		}
		return view.LatestOperation
	}
	status := func() applicationStatusView { return readLifecycleStatus(t, ctx, base, namespace, bearer) }
	data := func(label string) []byte {
		return stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
	}
	poll := func(id string) publishHTTPResult {
		return publicationCall(ctx, http.MethodGet, base, namespace, bearer, id)
	}
	for _, route := range []string{"/latest-operation", "/status"} {
		foreign := lifecycleGET(ctx, base, namespace, fixture.foreign, route)
		absent := lifecycleGET(ctx, base, "u99-absent", fixture.foreign, route)
		reviewedPublicationResponse(foreign).want(t, 404)
		if string(foreign.body) != string(absent.body) || absent.status != 404 {
			t.Fatal("missing and foreign applications are distinguishable")
		}
		reviewedPublicationResponse(lifecycleGET(ctx, base, namespace, "Bearer invalid", route)).want(t, 401)
	}
	reviewedPublicationResponse(lifecycleGET(ctx, base, namespace, bearer, "/latest-operation")).want(t, 200, `"latestOperation":null`)
	reviewedPublicationResponse(lifecycleGET(ctx, base, namespace, bearer, "/status")).
		want(t, 200, `"latestOperation":null`, `"lastConfirmation":null`)

	packP := data("prior")
	priorRevision := fixture.stage(t, packP, validEngineReport).revision(t, "completed")
	prior := publishRetainedFixturePack(t, fixture, priorRevision.RevisionID, packP, 204)
	observed.Store(&restartObservation{prior.TargetVersion, "prior-live"})
	if got := status(); got.ServingStatus != "serving" {
		t.Fatalf("confirmed observation was not serving: %+v", got)
	}
	packA := data("late")
	aRevision := fixture.stage(t, packA, validEngineReport).revision(t, "completed")
	caller, cancel := context.WithCancel(ctx)
	defer cancel()
	resultA := startReviewedRequest(fixture.publish(aRevision.RevisionID, "").WithContext(caller))
	fixture.next(t, "/internal/v1/validate", packA).reply <- reviewedPackReply{200, validEngineReport}
	dispatchedA := fixture.next(t, "/internal/v1/publish", packA)
	cancel()
	select {
	case result := <-resultA:
		if result.err == nil || len(result.body) != 0 {
			t.Fatalf("caller received a receipt: %+v", result)
		}
	case <-ctx.Done():
		t.Fatal("caller cancellation did not return")
	}
	lost := latest()
	if lost == nil || lost.Status != publicationPending || lost.TargetVersion != dispatchedA.metadata.PublicationVersion {
		t.Fatalf("lost receipt lookup = %+v", lost)
	}
	poll(lost.RequestID).receipt(t, 200, publicationPending)
	if got := status(); got.ServingStatus != "serving" || got.LatestOperation == nil || got.LatestOperation.RequestID != lost.RequestID {
		t.Fatalf("pending receipt changed serving: %+v", got)
	}
	dispatchedA.reply <- reviewedPackReply{}
	unknown := awaitFixtureReceipt(t, fixture, lost.RequestID, publicationUnknown)
	if got := status(); got.LatestOperation == nil || got.LatestOperation.RequestID != unknown.RequestID ||
		got.LatestOperation.Status != publicationUnknown || got.LatestOperation.Message == nil ||
		*got.LatestOperation.Message != publicationReplyLostMessage || got.LastConfirmation == nil ||
		!got.LastConfirmation.ConfirmedAt.Equal(*prior.ConfirmedAt) {
		t.Fatalf("unknown outcome status = %+v", got)
	}

	packB := data("newer rejected")
	bRevision := fixture.stage(t, packB, validEngineReport).revision(t, "completed")
	resultB := startReviewedRequest(fixture.publish(bRevision.RevisionID, ""))
	fixture.next(t, "/internal/v1/validate", packB).reply <- reviewedPackReply{200, validEngineReport}
	fixture.next(t, "/internal/v1/publish", packB).reply <- reviewedPackReply{422, "Candidate was rejected."}
	failed := reviewedPublicationResponse(readStageResponse(t, resultB)).receipt(t, 422, publicationFailed)
	observed.Store(&restartObservation{lost.TargetVersion, "late-live"})
	target, eligible := fixture.backend.PlacementTarget()
	if !eligible {
		t.Fatal("fixture lost its current engine")
	}
	snapshot, err := stateOf(t, fixture.backend).publications.refresh(ctx, target.Identity)
	if err != nil || !observesVersion(snapshot, namespace, lost.TargetVersion) {
		t.Fatalf("late version was not observed: %+v (%v)", snapshot, err)
	}
	awaitFixtureReceipt(t, fixture, lost.RequestID, publicationUnknown)
	got := status()
	if got.LatestOperation == nil || got.LastConfirmation == nil || got.LatestOperation.RequestID != failed.RequestID || got.LatestOperation.Message == nil ||
		*got.LatestOperation.Message != "Candidate was rejected." ||
		got.LastConfirmation.Operation != publicationOperationPublish ||
		!got.LastConfirmation.ConfirmedAt.Equal(*prior.ConfirmedAt) || got.ServingStatus != "serving" {
		t.Fatalf("late observation changed receipt status: %+v", got)
	}
	if found := latest(); found == nil || found.RequestID != failed.RequestID {
		t.Fatal("latest route returned last confirmation")
	}
	assertFixtureVersion(t, fixture, prior.TargetVersion)
	invokeCall(ctx, base, namespace, bearer, strings.NewReader(`{"skill":"echo","input":{}}`)).want(t, 200, lost.TargetVersion)
	history := readRetainedHistory(t, fixture, "").Published
	if len(history) != 1 || history[0].Version != prior.TargetVersion || !history[0].Current {
		t.Fatalf("published provenance changed: %+v", history)
	}

	restart := startReviewedRequest(restartRequest(fixture))
	replacement := fixture.next(t, "/internal/v1/publish", packP)
	observed.Store(&restartObservation{prior.TargetVersion, "restarted"})
	replacement.reply <- reviewedPackReply{204, ""}
	restarted := reviewedPublicationResponse(readStageResponse(t, restart)).operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	if got := status(); got.LastConfirmation == nil || got.LastConfirmation.Operation != publicationOperationRestart ||
		!got.LastConfirmation.ConfirmedAt.Equal(*restarted.ConfirmedAt) {
		t.Fatalf("Restart confirmation absent from status: %+v", got.LastConfirmation)
	}
	if got := readRetainedHistory(t, fixture, "").Published; len(got) != 1 ||
		!got[0].FirstConfirmedAt.Equal(*prior.ConfirmedAt) {
		t.Fatalf("Restart changed pack history: %+v", got)
	}

	foreignPack := stageArchive(t, otherNamespace, "loomspan: {}\n", stageEntry{"asset", "foreign"})
	stopPackFixturePlacement(t, fixture)
	request := stageRequest(ctx, stageURL(base, otherNamespace), fixture.foreign, bytes.NewReader(foreignPack))
	foreignRevision := sendStage(http.DefaultClient, request).revision(t, "unavailable")
	foreignID := seedConfirmedPublication(t, fixture.db, otherNamespace, foreignRevision.RevisionID, "foreign-version")
	beforeProbes, beforeInvokes := probes.Load(), invokes.Load()
	poll(lost.RequestID).receipt(t, 200, publicationUnknown)
	poll(failed.RequestID).receipt(t, 200, publicationFailed)
	missing, foreign := poll("missing"), poll(foreignID)
	missing.want(t, 404)
	foreign.want(t, 404)
	if found := latest(); string(missing.body) != string(foreign.body) || found == nil || found.RequestID != restarted.RequestID ||
		probes.Load() != beforeProbes || invokes.Load() != beforeInvokes || len(fixture.exchanges) != 0 {
		t.Fatal("offline receipt polling changed behavior or contacted Java")
	}
	if got := status(); got.ServingStatus != "temporarily_unavailable" || got.MissionTimeout.Active != nil || got.TracePersistence.Active != nil {
		t.Fatalf("offline status = %+v", got)
	}
}

func TestApplicationLifecycleStatusFirstPublicationReplyLost(t *testing.T) {
	fixture, observed := startRestartFixture(t, "first_publish_reply_lost")
	ctx, base, namespace, bearer := fixture.ctx, fixture.base, fixture.namespace, fixture.owner
	pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "first publication"})
	revision := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
	result := startReviewedRequest(fixture.publish(revision.RevisionID, ""))
	fixture.next(t, "/internal/v1/validate", pack).reply <- reviewedPackReply{200, validEngineReport}
	dispatched := fixture.next(t, "/internal/v1/publish", pack)
	observed.Store(&restartObservation{dispatched.metadata.PublicationVersion, "first-generation"})
	dispatched.reply <- reviewedPackReply{}
	reviewedPublicationResponse(readStageResponse(t, result)).receipt(t, http.StatusBadGateway, publicationUnknown)
	status := readLifecycleStatus(t, ctx, base, namespace, bearer)
	if status.ServingStatus != "not_yet_published" || status.LastConfirmation != nil ||
		status.TracePersistence.Active == nil || *status.TracePersistence.Active != "ONERROR" ||
		status.MissionTimeout.Active == nil || *status.MissionTimeout.Active != "60s" {
		t.Fatalf("status after the first activated publication lost its reply = %+v", status)
	}
	observed.Store(&restartObservation{"unrelated-version", "other-generation"})
	status = readLifecycleStatus(t, ctx, base, namespace, bearer)
	if status.TracePersistence.Active != nil || status.MissionTimeout.Active != nil {
		t.Fatalf("status reported active settings for a version this creation never dispatched: %+v", status)
	}
}

func TestApplicationLifecycleStatusIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	dbFixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "lifecycle_status")
	backend, issuer, tls := New(), newRESTIssuer(t), makeStageTLS(t)
	const version = "durable"
	var rows atomic.Value
	rows.Store(restartObservationRows(&restartObservation{"another-version", "generation"}))
	var failProbe atomic.Bool
	observe := publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(503)
	}, func() string { return rows.Load().(string) })
	peer := tls.peer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_loomspan/observability/v1/instance" && failProbe.Load() {
			w.WriteHeader(500)
			return
		}
		observe(w, r)
	}))
	source := make(publicationPodSource)
	setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), source.run)
	base, _ := stageSQLBackend(t, ctx, backend, dbFixture, t.TempDir(), issuer)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	db := stateOf(t, backend).DB
	status := func() applicationStatusView { return readLifecycleStatus(t, ctx, base, namespace, bearer) }
	write := func(route, body string) {
		t.Helper()
		settingRequest(t, ctx, base, namespace, bearer, route, body).want(t, 204)
	}
	pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "current pack"})
	staged := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(pack))).
		revision(t, "unavailable")
	pod := publicationPod("status-peer", false)
	source.update(t, pod)
	waitStagePlacement(t, backend)
	unpublished := status()
	if unpublished.State != ApplicationActive || unpublished.ServingStatus != "not_yet_published" || unpublished.MissionTimeout.Override != nil ||
		unpublished.MissionTimeout.Effective != "60s" || unpublished.MissionTimeout.Maximum != "120s" {
		t.Fatalf("unpublished status = %+v", unpublished)
	}
	seedConfirmedPublication(t, db, namespace, staged.RevisionID, version)
	sqlExec(t, db, `INSERT INTO cloud_publication_requests
		(namespace, request_id, target_version, operation, actor, revision_id, digest, status, dispatch_possible, diagnostic)
		SELECT namespace, 'unconfirmed-request', 'another-version', 'publish', staged_by, revision_id, digest,
		'outcome_unknown', true, convert_to('Publish reply lost', 'UTF8')
		FROM cloud_staged_revisions WHERE namespace=$1 AND revision_id=$2`, namespace, staged.RevisionID)
	rows.Store(fmt.Sprintf(`[{"namespace":"u99-other","generationId":"other","publicationVersion":"other","tracePersistencePolicy":"NEVER","missionTimeout":"10s","priorGenerationsDrained":true},
		{"namespace":%q,"generationId":"generation","publicationVersion":"another-version","tracePersistencePolicy":"ONERROR","missionTimeout":"73s","priorGenerationsDrained":true}]`, namespace))
	write("/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`)
	write("/settings/mission-timeout", `{"override":"70.125s"}`)
	readyFalse := status()
	if readyFalse.ServingStatus != "temporarily_unavailable" || readyFalse.TracePersistence.Saved != "ALWAYS" ||
		readyFalse.TracePersistence.Active == nil || *readyFalse.TracePersistence.Active != "ONERROR" ||
		readyFalse.MissionTimeout.Active == nil || *readyFalse.MissionTimeout.Active != "73s" ||
		readyFalse.MissionTimeout.Override == nil || *readyFalse.MissionTimeout.Override != "70125ms" ||
		readyFalse.MissionTimeout.Effective != "70125ms" || readyFalse.MissionTimeout.AboveMaximum {
		t.Fatalf("Ready=False saved/active settings = %+v", readyFalse)
	}
	sqlExec(t, db, "UPDATE cloud_applications SET mission_timeout_override_ns=$2 WHERE namespace=$1", namespace, (150 * time.Second).Nanoseconds())
	pod.Ready = true
	source.update(t, pod)
	eventually(t, "observed namespace can invoke", func() bool { _, ok := backend.InvokeTarget(namespace); return ok })
	if capped := status(); capped.ServingStatus != "serving" || capped.MissionTimeout.Override == nil ||
		*capped.MissionTimeout.Override != "150s" || !capped.MissionTimeout.AboveMaximum || capped.MissionTimeout.Effective != "120s" {
		t.Fatalf("above maximum status = %+v", capped)
	}
	failProbe.Store(true)
	if failed := status(); failed.ServingStatus != "serving" || failed.MissionTimeout.Active != nil || failed.TracePersistence.Active != nil {
		t.Fatalf("transient probe status = %+v", failed)
	}
	failProbe.Store(false)
	backend.placement.setRestoreDiagnostic(namespace, "prior-version", "older failure")
	if got := status(); got.RestoreFailure != nil {
		t.Fatalf("superseded diagnostic was visible: %+v", got.RestoreFailure)
	}
	for _, message := range []string{"original failure", "later failure"} {
		backend.placement.setRestoreDiagnostic(namespace, version, message)
		if got := status(); got.RestoreFailure == nil || got.RestoreFailure.Message != message {
			t.Fatalf("restore diagnostic for current version = %+v", got.RestoreFailure)
		}
	}
	rows.Store(restartObservationRows(&restartObservation{version, "matching"}))
	if got := status(); got.RestoreFailure != nil {
		t.Fatalf("matching authenticated row did not clear diagnostic: %+v", got.RestoreFailure)
	}
	source.update(t)
	eventually(t, "status fixture disconnected", func() bool { _, ok := backend.PlacementTarget(); return !ok })
	if got := status(); got.RestoreFailure != nil || got.MissionTimeout.Active != nil || got.TracePersistence.Active != nil {
		t.Fatalf("disconnect restored stale fields: %+v", got)
	}
	source.update(t, pod)
	waitStagePlacement(t, backend)
	sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
	if got := status(); got.State != ApplicationDeleting || got.ServingStatus != "temporarily_unavailable" {
		t.Fatalf("Deleting publication shown as eligible: %+v", got)
	}
	sqlExec(t, db, "UPDATE cloud_applications SET requests_enabled=false WHERE namespace=$1", namespace)
	if got := status(); got.State != ApplicationDeleting || got.ServingStatus != "requests_disabled" {
		t.Fatalf("disabled state has wrong precedence: %+v", got)
	}
	sqlExec(t, db, "ALTER TABLE cloud_publication_requests RENAME TO temporarily_unavailable_receipts")
	defer sqlExec(t, db, "ALTER TABLE temporarily_unavailable_receipts RENAME TO cloud_publication_requests")
	for _, route := range []string{"/latest-operation", "/status"} {
		result := lifecycleGET(ctx, base, namespace, bearer, route)
		assertMessage(t, result.status, result.header.Get("Content-Type"), result.body, 503)
	}
}
