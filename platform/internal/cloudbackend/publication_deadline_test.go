package cloudbackend

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPublishOutboundDeadline(t *testing.T) {
	if os.Getenv("LOOMSPAN_TEST_STAGE_DEADLINE") != "1" {
		t.Skip("set LOOMSPAN_TEST_STAGE_DEADLINE=1 for real exchange deadlines")
	}
	ctx := t.Context()
	isolate := postgresIsolate(t, ctx, postgresFixtureSettings(t))
	for index, tc := range []struct {
		name          string
		validateDelay time.Duration
		validateMode  string
		installDelay  time.Duration
		installMode   string
		httpStatus    int
		status        publicationStatus
	}{
		{"slow validate and 25-second Publish headers", 11 * time.Second, "complete", 25 * time.Second, "ack", 200, publicationSucceeded},
		{"silent Validate", 30 * time.Second, "silent", 0, "", 503, publicationFailed},
		{"incomplete Validate", 30 * time.Second, "incomplete", 0, "", 503, publicationFailed},
		{"Publish connection refused before sending", 0, "complete", 0, "unsent", 503, publicationFailed},
		{"Publish loses reply at four seconds", 0, "complete", 4 * time.Second, "drop", 202, publicationUnconfirmed},
		{"Publish silent through outbound deadline", 0, "complete", 30 * time.Second, "silent", 202, publicationUnconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := isolate(t, fmt.Sprintf("pub_deadline_%d", index))
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 85*time.Second)
			defer cancel()
			issuer, root := newRESTIssuer(t), t.TempDir()
			backend, tls := New(), makeStageTLS(t)
			var validates, installs atomic.Int32
			var observedVersion atomic.Pointer[string]
			dispatched := make(chan time.Time, 2)
			refreshed := make(chan time.Time, 100)
			peer := tls.peer(t, publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				switch r.URL.Path {
				case "/internal/v1/validate":
					if validates.Add(1) == 2 && tc.installMode == "drop" {
						<-r.Context().Done()
						return
					}
					switch tc.validateMode {
					case "silent":
						<-r.Context().Done()
					case "incomplete":
						w.Header().Set("Content-Type", "application/json")
						fmt.Fprint(w, `{"valid":true,`)
						w.(http.Flusher).Flush()
						<-r.Context().Done()
					default:
						if waitFor(r.Context(), tc.validateDelay) {
							fmt.Fprint(w, validEngineReport)
						}
					}
				case "/internal/v1/publish":
					installs.Add(1)
					dispatched <- time.Now()
					switch tc.installMode {
					case "silent":
						<-r.Context().Done()
					case "drop":
						if waitFor(r.Context(), tc.installDelay) {
							conn, _, err := w.(http.Hijacker).Hijack()
							if err != nil {
								t.Error(err)
								return
							}
							conn.Close()
						}
					case "ack":
						if waitFor(r.Context(), tc.installDelay) {
							w.WriteHeader(http.StatusNoContent)
						}
					}
				}
			}, func() string {
				if installs.Load() != 0 {
					select {
					case refreshed <- time.Now():
					default:
					}
				}
				if version := observedVersion.Load(); version != nil {
					return fmt.Sprintf(`[{"namespace":%q,"generationId":"installed","publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`,
						stageNamespace, *version)
				}
				return "[]"
			}))
			engine := tls.client(t, peer, backend.proxy.expectedVersion)
			source := controlledStagePodSource()
			setStageObserver(backend, engine, source.run)
			base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
			source.update(t, true)
			waitStagePlacement(t, backend)
			state := stateOf(t, backend)
			if tc.installMode == "unsent" {
				listener := loopback(t)
				address := listener.Addr().String()
				if err := listener.Close(); err != nil {
					t.Fatal(err)
				}
				disconnected := tls.client(t, "https://"+address, backend.proxy.expectedVersion)
				state.publications.placement = func() (EngineTarget, bool, bool) {
					target, admitted, shutdown := backend.publicationTarget()
					if admitted && validates.Load() != 0 {
						target.Client = disconnected
					}
					return target, admitted, shutdown
				}
			}
			bearer := signREST(t, issuer.key, testissuer.Claims(issuer.url, testissuer.OwnerEmail, time.Now(), 2*time.Minute))
			namespace := createStageApplication(t, ctx, base, bearer, "sales")
			pack := stageArchive(t, namespace, "loomspan: {}\n")
			staging := postgresStagingStore{db: state.DB, packs: packStore{root}}
			staged, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(pack), pack)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			result := publicationCall(ctx, http.MethodPost, base, namespace, bearer, staged.ID)
			elapsed := time.Since(start)
			receipt := result.receipt(t, tc.httpStatus, tc.status)
			lookedUp := publicationCall(ctx, http.MethodGet, base, namespace, bearer, receipt.RequestID).
				receipt(t, 200, tc.status)
			if lookedUp.TargetVersion != receipt.TargetVersion || validates.Load() != 1 {
				t.Fatalf("durable receipt = %+v, Validate calls %d", lookedUp, validates.Load())
			}
			expected := tc.validateDelay + tc.installDelay
			if tc.status == publicationUnconfirmed {
				expected += publicationConfirmationWait
			}
			checkWallClock(t, "Publish", elapsed, expected)
			if tc.installMode == "" {
				if installs.Load() != 0 || receipt.Message == nil || *receipt.Message != "Fresh validation was unavailable. Retry Publish." {
					t.Fatalf("timed out Validate Publish calls %d, receipt %+v", installs.Load(), receipt)
				}
				return
			}
			if tc.installMode == "unsent" {
				const want = "Could not connect to the execution engine. No Publish request was sent."
				if installs.Load() != 0 || receipt.Message == nil || *receipt.Message != want ||
					lookedUp.Message == nil || *lookedUp.Message != want {
					t.Fatalf("unsent Publish calls %d, POST receipt %+v, GET receipt %+v", installs.Load(), receipt, lookedUp)
				}
				return
			}
			if installs.Load() != 1 {
				t.Fatalf("Publish calls = %d", installs.Load())
			}
			installedAt := <-dispatched
			if tc.status == publicationUnconfirmed {
				select {
				case at := <-refreshed:
					checkWallClock(t, "first original-identity refresh", at.Sub(installedAt), tc.installDelay)
				case <-time.After(time.Second):
					t.Fatal("unconfirmed Publish did not request an immediate refresh")
				}
			}
			if tc.installMode == "drop" {
				// Keep B pending after A's caller has timed out. The same signed
				// GET must expose A's later confirmation despite B's acceptance.
				queuedCtx, stopQueued := context.WithCancel(ctx)
				queuedDone := make(chan struct{})
				defer func() { stopQueued(); <-queuedDone }()
				go func() {
					defer close(queuedDone)
					publicationCall(queuedCtx, http.MethodPost, base, namespace, bearer, staged.ID)
				}()
				var queuedID string
				eventually(t, "newer Publish has been durably accepted", func() bool {
					return staging.db.QueryRowContext(ctx, `SELECT request_id FROM cloud_publication_requests
						WHERE namespace=$1 AND request_id<>$2 AND status='pending'`, namespace, receipt.RequestID).Scan(&queuedID) == nil
				})
				observedVersion.Store(&receipt.TargetVersion)
				var confirmed publicationReceipt
				eventually(t, "same signed GET shows the late confirmation", func() bool {
					lookup := publicationCall(ctx, http.MethodGet, base, namespace, bearer, receipt.RequestID)
					return lookup.err == nil && lookup.status == http.StatusOK &&
						json.Unmarshal(lookup.body, &confirmed) == nil && confirmed.Status == publicationSucceeded
				})
				if confirmed.RequestID != receipt.RequestID || confirmed.TargetVersion != receipt.TargetVersion ||
					confirmed.ConfirmedAt == nil || installs.Load() != 1 {
					t.Fatalf("late confirmation = %+v, Publish calls %d", confirmed, installs.Load())
				}
				publicationCall(ctx, http.MethodGet, base, namespace, bearer, queuedID).receipt(t, 200, publicationPending)
				assertCount(t, staging.db, "SELECT count(*) FROM cloud_applications WHERE current_publication_request_id IS NOT NULL", 0)
			}
		})
	}
}

func checkWallClock(t *testing.T, event string, elapsed, expected time.Duration) {
	t.Helper()
	t.Logf("%s elapsed %.3f seconds, expected %.3f", event, elapsed.Seconds(), expected.Seconds())
	if elapsed < expected-time.Second || elapsed > expected+4*time.Second {
		t.Fatalf("%s outside the local timing tolerance", event)
	}
}
