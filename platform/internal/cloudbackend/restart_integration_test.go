package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	return fmt.Sprintf(`[{"namespace":%q,"generationId":%q,"publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`,
		stageNamespace, row.generation, row.version)
}

func restartRequest(fixture reviewedPackFixture) *http.Request {
	return fixture.request(fixture.ctx, fixture.namespace, "/restart", "")
}

func assertRestartDispatch(t *testing.T, fixture reviewedPackFixture, expectedVersion, expectedGeneration string) string {
	t.Helper()
	var requestID, version, pod, jvm string
	var generation sql.NullString
	var absent bool
	err := fixture.db.QueryRowContext(fixture.ctx, `SELECT request_id, target_version, pod_uid, instance_id,
		pre_restart_generation_id, pre_restart_namespace_absent FROM cloud_publication_requests
		WHERE namespace=$1 AND operation='restart' ORDER BY acceptance_order DESC LIMIT 1`, fixture.namespace).
		Scan(&requestID, &version, &pod, &jvm, &generation, &absent)
	if err != nil || version != expectedVersion || pod != "stage-fixture" || jvm != jvmOne ||
		generation.String != expectedGeneration || generation.Valid == absent || absent != (expectedGeneration == "") {
		t.Fatalf("durable Restart marker = %s %s %s %q/%t absent=%t, %v", version, pod, jvm, generation.String, generation.Valid, absent, err)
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
			name, prior, next, diagnostic string
			engineStatus, httpStatus      int
			receiptStatus                 publicationStatus
		}{
			{"acknowledged", "origin", "edited", "", 204, 200, publicationSucceeded},
			{"preparation rejection", "edited", "", "fixture: preparation rejected exactly\n", 422, 422, publicationFailed},
			{"lost reply with generation", "edited", "", "", 0, 502, publicationUnknown},
			{"acknowledged after absence on sole Ready=False pod", "", "restored", "", 204, 200, publicationSucceeded},
		} {
			t.Run(test.name, func(t *testing.T) {
				if test.prior == "" {
					observed.Store(nil)
					pod, ok := fixture.backend.PlacementTarget()
					if !ok || pod.Pod.Ready {
						t.Fatal("test requires an eligible Ready=False Pod with no namespace row")
					}
				}
				pending := startReviewedRequest(restartRequest(fixture))
				exchange := fixture.next(t, "/internal/v1/publish", pack)
				id := assertRestartDispatch(t, fixture, original.TargetVersion, test.prior)
				if exchange.metadata.PublicationVersion != original.TargetVersion || exchange.metadata.VariableValues["region"] != "east" ||
					len(exchange.metadata.VariableValues) != 1 || exchange.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ALWAYS" {
					t.Fatal("Restart did not use the original target with saved settings and values")
				}
				exchange.reply <- reviewedPackReply{test.engineStatus, test.diagnostic}
				if test.next != "" {
					awaitFixtureReceipt(t, fixture, id, publicationPending)
					if len(pending) != 0 {
						t.Fatal("Restart returned before a new generation was observed")
					}
					observed.Store(&restartObservation{original.TargetVersion, test.next})
				}
				result := reviewedPublicationResponse(readStageResponse(t, pending)).
					operationReceipt(t, test.httpStatus, test.receiptStatus, publicationOperationRestart)
				if result.RequestID != id || result.Operation != publicationOperationRestart || result.TargetVersion != original.TargetVersion ||
					(test.diagnostic != "" && (result.Message == nil || *result.Message != test.diagnostic)) {
					t.Fatalf("Restart receipt = %+v", result)
				}
				if byID := awaitFixtureReceipt(t, fixture, id, test.receiptStatus); byID.Operation != result.Operation ||
					byID.TargetVersion != result.TargetVersion || (test.diagnostic != "" && (byID.Message == nil || *byID.Message != test.diagnostic)) {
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

func (gate restartMarkerGate) recordDispatch(ctx context.Context, intent publicationIntent, dispatch publicationDispatch) error {
	if err := gate.publicationStore.recordDispatch(ctx, intent, dispatch); err != nil {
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
			id := assertRestartDispatch(t, fixture, published.TargetVersion, "original")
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
			failed := reviewedPublicationResponse(readStageResponse(t, pending)).operationReceipt(t, 503, publicationFailed, publicationOperationRestart)
			if failed.RequestID != id || len(fixture.exchanges) != 0 {
				t.Fatalf("invalid placement dispatched or returned a different receipt: %+v", failed)
			}
			assertFixtureVersion(t, fixture, published.TargetVersion)
		})
	}
	t.Run("unavailable pre-dispatch probe is not observed absence", func(t *testing.T) {
		fixture, observed := startRestartFixture(t, "restart_probe")
		pack := stageArchive(t, fixture.namespace, "loomspan: {}\n")
		stage := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
		published := publishRetainedFixturePack(t, fixture, stage.RevisionID, pack, 204)
		// A namespace row with missing generation evidence invalidates the fresh snapshot.
		observed.Store(&restartObservation{published.TargetVersion, ""})
		receipt := reviewedPublicationResponse(sendStage(http.DefaultClient, restartRequest(fixture))).
			operationReceipt(t, 503, publicationFailed, publicationOperationRestart)
		assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests WHERE operation='restart' AND pod_uid IS NULL AND NOT pre_restart_namespace_absent", 1)
		if receipt.Operation != publicationOperationRestart || len(fixture.exchanges) != 0 {
			t.Fatal("Restart dispatched after an unavailable snapshot")
		}
		assertFixtureVersion(t, fixture, published.TargetVersion)
	})
}
