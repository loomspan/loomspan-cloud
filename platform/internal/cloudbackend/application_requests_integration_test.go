package cloudbackend

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
)

func TestApplicationRequestsAdmissionIntegration(t *testing.T) {
	var observed atomic.Pointer[restartObservation]
	var invokeCalls atomic.Int32
	admitted, release := make(chan struct{}), make(chan struct{})
	fixture := startReviewedPackFixtureWithInvoke(t, "requests_admission", func() string {
		return restartObservationRows(observed.Load())
	}, func(writer http.ResponseWriter, request *http.Request) {
		if invokeCalls.Add(1) == 1 {
			close(admitted)
			if !waitSignal(request.Context(), release) {
				return
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		fmt.Fprint(writer, `{"result":"admitted","sessionId":"requests-test"}`)
	})
	ctx, base, namespace, bearer := fixture.ctx, fixture.base, fixture.namespace, fixture.owner
	inspect := func() applicationStatusView { return readLifecycleStatus(t, ctx, base, namespace, bearer) }
	invoke := func() *http.Request { return fixture.request(ctx, namespace, "/invoke", `{"skill":"echo","input":{}}`) }
	deny := func(want string, expectedCalls int32) {
		t.Helper()
		result := sendStage(http.DefaultClient, invoke())
		reviewedPublicationResponse(result).want(t, 503, want, `"outcome":"rejected_before_execution"`)
		if result.header.Get("Retry-After") != "" || invokeCalls.Load() != expectedCalls {
			t.Fatal("rejected invocation produced a retry delay or reached Java")
		}
	}
	publish := func(label, generation string) ([]byte, publicationReceipt) {
		t.Helper()
		pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
		staged := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
		receipt := publishRetainedFixturePack(t, fixture, staged.RevisionID, pack, 204)
		observed.Store(&restartObservation{receipt.TargetVersion, generation})
		return pack, receipt
	}
	publish("first", "first")
	if got := inspect(); got.ServingStatus != "serving" {
		t.Fatalf("initial status = %+v", got)
	}
	running := startReviewedRequest(invoke())
	awaitSignal(t, admitted)
	fixture.set(t, "/settings/requests", `{"requestsEnabled":false}`)
	if got := inspect(); got.RequestsEnabled || got.ServingStatus != "requests_disabled" {
		t.Fatalf("disable did not take precedence: %+v", got)
	}
	deny("requests_disabled", 1)
	close(release)
	reviewedPublicationResponse(readStageResponse(t, running)).want(t, 200, "admitted", "requests-test")
	pack, confirmed := publish("second", "second")
	restart := startReviewedRequest(restartRequest(fixture))
	dispatch := fixture.next(t, "/internal/v1/publish", pack)
	observed.Store(&restartObservation{confirmed.TargetVersion, "replacement"})
	dispatch.reply <- reviewedPackReply{204, ""}
	restarted := reviewedPublicationResponse(readStageResponse(t, restart)).operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	if got := inspect(); got.RequestsEnabled || got.ServingStatus != "requests_disabled" ||
		got.LatestOperation == nil || got.LatestOperation.RequestID != restarted.RequestID {
		t.Fatalf("management writes did not preserve disabled state: %+v", got)
	}
	deny("requests_disabled", 1)
	fixture.stop()

	reopened := New()
	setStageObserver(reopened, fixture.engineClient, fixture.observerSource)
	fixture.base, _ = stageSQLBackend(t, ctx, reopened, fixture.config, fixture.root, fixture.issuer)
	base = fixture.base
	if got := inspect(); got.RequestsEnabled || got.ServingStatus != "requests_disabled" {
		t.Fatalf("new Go process lost disabled setting: %+v", got)
	}
	deny("requests_disabled", 1)
	fixture.set(t, "/settings/requests", `{"requestsEnabled":true}`)
	deny("no_eligible_engine", 1)
	fixture.source.update(t, true)
	eventually(t, "ordinary placement restored after enabling", func() bool { _, ok := reopened.InvokeTarget(namespace); return ok })
	reviewedPublicationResponse(sendStage(http.DefaultClient, invoke())).want(t, 200, "admitted", "requests-test")
	if invokeCalls.Load() != 2 || len(fixture.exchanges) != 0 {
		t.Fatal("enabling produced an unexpected engine call")
	}
}
