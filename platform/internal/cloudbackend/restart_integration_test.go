package cloudbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type restartObservation struct {
	version, generation string
}

func startRestartFixture(t *testing.T, suffix string) (reviewedPackFixture, *atomic.Pointer[restartObservation]) {
	t.Helper()
	var observed atomic.Pointer[restartObservation]
	fixture := startReviewedPackFixtureWithObservation(t, suffix, func() string { return restartObservationRows(observed.Load()) })
	return fixture, &observed
}

func restartObservationRows(row *restartObservation) string {
	if row == nil {
		return `[]`
	}
	return fmt.Sprintf(`[{"namespace":%q,"generationId":%q,"publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`,
		stageNamespace, row.generation, row.version)
}

func restartRequest(fixture reviewedPackFixture) *http.Request {
	return fixture.request(fixture.ctx, fixture.namespace, "/restart", "")
}

func assertRestartDispatch(t *testing.T, fixture reviewedPackFixture, expectedVersion string) string {
	t.Helper()
	var requestID, version string
	var marked bool
	err := fixture.db.QueryRowContext(fixture.ctx, `SELECT request_id, target_version, dispatch_possible
		FROM cloud_publication_requests WHERE namespace=$1 AND operation='restart' ORDER BY acceptance_order DESC LIMIT 1`, fixture.namespace).
		Scan(&requestID, &version, &marked)
	if err != nil || version != expectedVersion || !marked {
		t.Fatalf("durable Restart marker = %s, %t, %v", version, marked, err)
	}
	return requestID
}

func assertFixtureVersion(t *testing.T, fixture reviewedPackFixture, expectedVersion string) {
	t.Helper()
	current, err := fixture.backend.CurrentConfirmedPublication(fixture.ctx, fixture.namespace)
	if err != nil || current.Version != expectedVersion {
		t.Fatalf("durable current = %+v, %v, want %s", current, err, expectedVersion)
	}
}

func awaitFixtureReceipt(t *testing.T, fixture reviewedPackFixture, id string, status publicationStatus) publicationReceipt {
	t.Helper()
	var receipt publicationReceipt
	eventually(t, "durable "+string(status)+" receipt", func() bool {
		response := publicationCall(fixture.ctx, http.MethodGet, fixture.base, fixture.namespace, fixture.owner, id)
		return response.err == nil && response.status == http.StatusOK && json.Unmarshal(response.body, &receipt) == nil &&
			receipt.RequestID == id && receipt.Status == status
	})
	return receipt
}

func TestRestartPublicationIntegration(t *testing.T) {
	t.Run("prerequisite edited inputs rejection and lost replies", func(t *testing.T) {
		fixture, observed := startRestartFixture(t, "restart_dispatch")
		fixture.set(t, "/variables", `{"name":"region","value":"west"}`)
		pack := stageArchive(t, fixture.namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/echo.yaml", "name: echo\nexecutor: echo\nconfig: {regions: [{$var: region}, {$var: region}]}\n"})
		staged := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
		before := reviewedPublicationResponse(sendStage(http.DefaultClient, restartRequest(fixture)))
		before.want(t, 409, "not_yet_published")
		assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 0)

		original := publishRetainedFixturePack(t, fixture, staged.RevisionID, pack, 204)
		observed.Store(&restartObservation{original.TargetVersion, "origin"})
		fixture.set(t, "/variables", `{"name":"region","value":"east"}`)
		fixture.set(t, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`)
		for _, test := range []struct {
			name, diagnostic         string
			withoutNamespace         bool
			engineStatus, httpStatus int
			receiptStatus            publicationStatus
		}{
			{"acknowledged with unchanged generation", "", false, 204, 200, publicationSucceeded},
			{"preparation rejection", "fixture: preparation rejected exactly\n", false, 422, 422, publicationFailed},
			{"lost reply with generation", "", false, 0, 502, publicationUnknown},
			{"acknowledged after absence on sole Ready=False pod", "", true, 204, 200, publicationSucceeded},
		} {
			t.Run(test.name, func(t *testing.T) {
				if test.withoutNamespace {
					observed.Store(nil)
					pod, ok := fixture.backend.PlacementTarget()
					if !ok || pod.Pod.Ready {
						t.Fatal("test requires an eligible Ready=False Pod with no namespace row")
					}
				}
				pending := startReviewedRequest(restartRequest(fixture))
				exchange := fixture.next(t, "/internal/v1/publish", pack)
				id := assertRestartDispatch(t, fixture, original.TargetVersion)
				if exchange.metadata.PublicationVersion != original.TargetVersion || exchange.metadata.VariableValues["region"] != "east" ||
					len(exchange.metadata.VariableValues) != 1 || exchange.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ALWAYS" {
					t.Fatal("Restart did not use the original target with saved settings and values")
				}
				exchange.reply <- reviewedPackReply{test.engineStatus, test.diagnostic}
				result := reviewedPublicationResponse(readStageResponse(t, pending)).
					operationReceipt(t, test.httpStatus, test.receiptStatus, publicationOperationRestart)
				if result.RequestID != id || result.Operation != publicationOperationRestart || result.TargetVersion != original.TargetVersion ||
					(test.diagnostic != "" && (result.Message == nil || *result.Message != test.diagnostic)) {
					t.Fatalf("Restart receipt = %+v", result)
				}
				if byID := awaitFixtureReceipt(t, fixture, id, test.receiptStatus); byID.Operation != result.Operation ||
					byID.TargetVersion != result.TargetVersion ||
					(result.ConfirmedAt != nil && (byID.ConfirmedAt == nil || !byID.ConfirmedAt.Equal(*result.ConfirmedAt))) || (test.diagnostic != "" && (byID.Message == nil || *byID.Message != test.diagnostic)) {
					t.Fatalf("Restart receipt GET = %+v", byID)
				}
				assertFixtureVersion(t, fixture, original.TargetVersion)
				if len(fixture.exchanges) != 0 {
					t.Fatal("Restart dispatched an extra engine request")
				}
			})
		}
		fixture.removeRegion(t)
		missing := reviewedPublicationResponse(sendStage(http.DefaultClient, restartRequest(fixture))).
			operationReceipt(t, 422, publicationFailed, publicationOperationRestart)
		if missing.Message == nil || !strings.Contains(*missing.Message, "config.regions[0]") ||
			!strings.Contains(*missing.Message, "config.regions[1]") || len(fixture.exchanges) != 0 {
			t.Fatalf("Restart missing-variable diagnostics = %+v", missing)
		}
	})
	t.Run("late Publish after rejected successor serves observed version without re-publish", func(t *testing.T) {
		var observed atomic.Pointer[restartObservation]
		fixture := startReviewedPackFixtureWithInvoke(t, "late_publish_routing", func() string {
			return restartObservationRows(observed.Load())
		}, func(w http.ResponseWriter, req *http.Request) {
			if _, err := io.Copy(io.Discard, req.Body); err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"result":%q,"sessionId":"fixture-session"}`, observed.Load().version)
		})
		pack := func(asset string) []byte {
			return stageArchive(t, fixture.namespace, "loomspan: {}\n", stageEntry{"asset", asset})
		}
		packP, packA, packB := pack("P"), pack("A"), pack("B")
		stageP := fixture.stage(t, packP, validEngineReport).revision(t, "completed")
		p := publishRetainedFixturePack(t, fixture, stageP.RevisionID, packP, 204)
		observed.Store(&restartObservation{p.TargetVersion, "origin-P"})
		stageA := fixture.stage(t, packA, validEngineReport).revision(t, "completed")
		a := publishRetainedFixturePack(t, fixture, stageA.RevisionID, packA, 0)
		awaitFixtureReceipt(t, fixture, a.RequestID, publicationUnknown)
		stageB := fixture.stage(t, packB, validEngineReport).revision(t, "completed")
		pendingB := startReviewedRequest(fixture.publish(stageB.RevisionID, ""))
		fixture.next(t, "/internal/v1/validate", packB).reply <- reviewedPackReply{200, validEngineReport}
		fixture.next(t, "/internal/v1/publish", packB).reply <- reviewedPackReply{409, "B rejected"}
		b := reviewedPublicationResponse(readStageResponse(t, pendingB)).receipt(t, 409, publicationFailed)
		observed.Store(&restartObservation{a.TargetVersion, "late-A"})
		target, eligible := fixture.backend.PlacementTarget()
		if !eligible {
			t.Fatal("fixture lost its engine")
		}
		snapshot, err := stateOf(t, fixture.backend).publications.refresh(fixture.ctx, target.Identity)
		if err != nil || !observesVersion(snapshot, fixture.namespace, a.TargetVersion) {
			t.Fatalf("late A was not observed: %+v (%v)", snapshot, err)
		}
		awaitFixtureReceipt(t, fixture, a.RequestID, publicationUnknown)
		assertFixtureVersion(t, fixture, p.TargetVersion)
		latest, err := (postgresPublicationStore{db: fixture.db}).latestReceipt(fixture.ctx, fixture.namespace)
		if err != nil || latest.RequestID != b.RequestID || latest.Status != publicationFailed {
			t.Fatalf("late A rewrote latest receipt: %+v, %v", latest, err)
		}
		invokeCall(fixture.ctx, fixture.base, fixture.namespace, fixture.owner, strings.NewReader(`{"skill":"echo","input":{}}`)).
			want(t, 200, `"result":"`+a.TargetVersion+`"`)
		if len(fixture.exchanges) != 0 {
			t.Fatal("late match issued a corrective engine exchange")
		}
	})
}

type restartMarkerGate struct {
	publicationStore
	persisted chan struct{}
	release   chan struct{}
}

func (gate restartMarkerGate) recordDispatch(ctx context.Context, intent publicationIntent, writer EngineIdentity) error {
	if err := gate.publicationStore.recordDispatch(ctx, intent, writer); err != nil {
		return err
	}
	close(gate.persisted)
	if !waitSignal(ctx, gate.release) {
		return ctx.Err()
	}
	return nil
}

func TestRestartPlacement(t *testing.T) {
	for _, condition := range []string{"watch has not resynchronized", "terminating Pod overlaps replacement", "replacement session of same JVM"} {
		t.Run(condition, func(t *testing.T) {
			fixture, observed := startRestartFixture(t, "restart_placement")
			pack := stageArchive(t, fixture.namespace, "loomspan: {}\n")
			stage := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
			published := publishRetainedFixturePack(t, fixture, stage.RevisionID, pack, 204)
			observed.Store(&restartObservation{published.TargetVersion, "original"})
			state := stateOf(t, fixture.backend)
			gate := restartMarkerGate{state.publications.store, make(chan struct{}), make(chan struct{})}
			state.publications.store = gate
			initial, ok := fixture.backend.PlacementTarget()
			if !ok {
				t.Fatal("original placement is unavailable")
			}
			pending := startReviewedRequest(restartRequest(fixture))
			awaitSignal(t, gate.persisted)
			id := assertRestartDispatch(t, fixture, published.TargetVersion)
			observer := &fixture.backend.proxy.observer
			switch condition {
			case "watch has not resynchronized":
				observer.updatePods(fixture.ctx, state.logger, nil, false)
			case "terminating Pod overlaps replacement":
				old := initial.Pod
				old.Terminating = true
				replacement := publicationPod("replacement", false)
				observer.updatePods(fixture.ctx, state.logger, map[string]EnginePod{old.UID: old, replacement.UID: replacement}, true)
			case "replacement session of same JVM":
				initial.session.cancel()
				eventually(t, "same JVM has a new authenticated placement session", func() bool {
					current, ok := fixture.backend.PlacementTarget()
					return ok && current.Identity == initial.Identity && current.session != initial.session
				})
			}
			close(gate.release)
			wantHTTP, wantStatus := http.StatusServiceUnavailable, publicationFailed
			if condition == "replacement session of same JVM" {
				exchange := fixture.next(t, "/internal/v1/publish", pack)
				exchange.reply <- reviewedPackReply{http.StatusNoContent, ""}
				wantHTTP, wantStatus = http.StatusOK, publicationSucceeded
			}
			receipt := reviewedPublicationResponse(readStageResponse(t, pending)).operationReceipt(t, wantHTTP, wantStatus, publicationOperationRestart)
			if receipt.RequestID != id || receipt.TargetVersion != published.TargetVersion || len(fixture.exchanges) != 0 {
				t.Fatalf("unexpected receipt or extra engine call: %+v", receipt)
			}
			assertFixtureVersion(t, fixture, published.TargetVersion)
		})
	}
}

type restartOutcomeGate struct {
	publicationStore
	entered chan publicationOutcome
	release chan struct{}
}

func (gate restartOutcomeGate) record(ctx context.Context, intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	select {
	case gate.entered <- outcome:
	case <-ctx.Done():
		return publicationReceipt{}, ctx.Err()
	}
	if !waitSignal(ctx, gate.release) {
		return publicationReceipt{}, ctx.Err()
	}
	return gate.publicationStore.record(ctx, intent, outcome)
}

func TestRestartAcknowledgementSurvivesConsoleDisconnect(t *testing.T) {
	fixture, observed := startRestartFixture(t, "restart_disconnect")
	pack := stageArchive(t, fixture.namespace, "loomspan: {}\n")
	stage := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
	original := publishRetainedFixturePack(t, fixture, stage.RevisionID, pack, 204)
	observed.Store(&restartObservation{original.TargetVersion, "origin"})
	ops := stateOf(t, fixture.backend).publications
	gate := restartOutcomeGate{ops.store, make(chan publicationOutcome, 1), make(chan struct{})}
	ops.store = gate
	target, eligible := fixture.backend.PlacementTarget()
	if !eligible {
		t.Fatal("fixture lost the authenticated engine before Restart")
	}
	pending := startReviewedRequest(restartRequest(fixture))
	exchange := fixture.next(t, "/internal/v1/publish", pack)
	id := assertRestartDispatch(t, fixture, original.TargetVersion)
	exchange.reply <- reviewedPackReply{204, ""}
	select {
	case outcome := <-gate.entered:
		if outcome.status != publicationSucceeded || outcome.confirmedAt.IsZero() {
			t.Fatalf("engine acknowledgement decided %+v", outcome)
		}
	case <-fixture.ctx.Done():
		t.Fatal("engine acknowledgement never reached the write boundary")
	}
	stopPackFixturePlacement(t, fixture)
	target.session.cancel()
	awaitFixtureReceipt(t, fixture, id, publicationPending)
	select {
	case response := <-pending:
		t.Fatalf("Restart returned before commit: %+v", response)
	default:
	}
	close(gate.release)
	receipt := reviewedPublicationResponse(readStageResponse(t, pending)).operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	byID := awaitFixtureReceipt(t, fixture, id, publicationSucceeded)
	status := readLifecycleStatus(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner)
	if receipt.RequestID != id || receipt.TargetVersion != original.TargetVersion ||
		byID.ConfirmedAt == nil || !byID.ConfirmedAt.Equal(*receipt.ConfirmedAt) ||
		status.ServingStatus != "temporarily_unavailable" || status.LatestOperation == nil ||
		status.LatestOperation.RequestID != id || status.LatestOperation.Status != publicationSucceeded ||
		status.LastConfirmation == nil || status.LastConfirmation.Operation != publicationOperationRestart ||
		!status.LastConfirmation.ConfirmedAt.Equal(*receipt.ConfirmedAt) || len(fixture.exchanges) != 0 {
		t.Fatalf("Restart receipt %+v, saved %+v, status %+v", receipt, byID, status)
	}
	assertFixtureVersion(t, fixture, original.TargetVersion)
}

func TestRestartKnownUnsentKeepsDiagnostic(t *testing.T) {
	fixture := startReviewedPackFixture(t, "restart_unsent")
	pack := stageArchive(t, fixture.namespace, "loomspan: {}\n")
	stage := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
	original := publishRetainedFixturePack(t, fixture, stage.RevisionID, pack, 204)
	untrusted := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("untrusted peer received HTTP request bytes")
	}))
	defer untrusted.Close()
	client := makeStageTLS(t).client(t, untrusted.URL, fixture.backend.proxy.expectedVersion)
	ops := stateOf(t, fixture.backend).publications
	placement := ops.placement
	ops.placement = func() (EngineTarget, bool, bool) {
		target, eligible, shuttingDown := placement()
		target.Client = client
		return target, eligible, shuttingDown
	}
	result := reviewedPublicationResponse(sendStage(http.DefaultClient, restartRequest(fixture))).
		operationReceipt(t, 503, publicationFailed, publicationOperationRestart)
	id := assertRestartDispatch(t, fixture, original.TargetVersion)
	saved := awaitFixtureReceipt(t, fixture, id, publicationFailed)
	const diagnostic = "Could not connect to the execution engine. No Publish request was sent."
	if result.RequestID != id || result.TargetVersion != original.TargetVersion || result.Message == nil ||
		*result.Message != diagnostic || saved.Message == nil || *saved.Message != diagnostic || len(fixture.exchanges) != 0 {
		t.Fatalf("known-unsent Restart returned %+v, saved %+v", result, saved)
	}
	assertFixtureVersion(t, fixture, original.TargetVersion)
}
