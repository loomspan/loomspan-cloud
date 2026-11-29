package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

type memoryPublicationJournal struct {
	publicationStore
	mu             sync.Mutex
	receipts       map[string]publicationReceipt
	progressGate   <-chan struct{}
	firstSuccess   <-chan struct{}
	firstSuccessID string
	restarts       int
}

func (store *memoryPublicationJournal) accept(_ context.Context, namespace, _ string, selection publishSelection) (publicationIntent, error) {
	selected := selection.selectedRevisionID
	intent := publicationIntent{
		key: revisionKey{namespace, selected},
		receipt: publicationReceipt{
			RequestID: selected, Operation: "publish", TargetVersion: selected + "-version", Status: publicationPending,
		},
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	store.receipts[selected] = intent.receipt
	return intent, nil
}

func (store *memoryPublicationJournal) acceptRestart(_ context.Context, namespace, _ string) (publicationIntent, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.restarts++
	id := "R" + strconv.Itoa(store.restarts)
	receipt := publicationReceipt{RequestID: id, Operation: publicationOperationRestart, TargetVersion: "P-version", Status: publicationPending}
	store.receipts[id] = receipt
	return publicationIntent{key: revisionKey{namespace, "P"}, receipt: receipt}, nil
}

func (store *memoryPublicationJournal) readReceipt(_ context.Context, _, id string) (publicationReceipt, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	receipt, ok := store.receipts[id]
	if !ok {
		return publicationReceipt{}, sql.ErrNoRows
	}
	return receipt, nil
}

func (store *memoryPublicationJournal) record(ctx context.Context, intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	if outcome.status == publicationUnconfirmed && store.progressGate != nil && !waitSignal(ctx, store.progressGate) {
		return publicationReceipt{}, ctx.Err()
	}
	if outcome.status == publicationSucceeded && intent.receipt.RequestID == store.firstSuccessID &&
		store.firstSuccess != nil && !waitSignal(ctx, store.firstSuccess) {
		return publicationReceipt{}, ctx.Err()
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	id := intent.receipt.RequestID
	receipt := store.receipts[id]
	if receipt.Status == publicationSucceeded {
		return receipt, nil
	}
	receipt.Status = outcome.status
	switch outcome.status {
	case publicationSucceeded:
		receipt.ConfirmedAt, receipt.Message = &outcome.confirmedAt, nil
	case publicationUnconfirmed:
		message := unconfirmedMessage
		receipt.Message = &message
	case publicationFailed:
		receipt.failureStatus, receipt.Message = outcome.failureCode, &outcome.message
	}
	store.receipts[id] = receipt
	return receipt, nil
}

func memoryPublicationOps(t *testing.T, refresh func(context.Context, EngineIdentity) (applicationclient.Instance, error)) (*publicationOperations, *memoryPublicationJournal) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	store := &memoryPublicationJournal{receipts: make(map[string]publicationReceipt)}
	ops := newPublicationOperations(ctx, store, nil, nil, refresh, slog.New(slog.DiscardHandler))
	t.Cleanup(func() { cancel(); ops.waitForShutdown() })
	return ops, store
}

var originalPublicationEngine = EngineIdentity{PodUID: "original", InstanceID: jvmOne}

func acknowledgedPublication() (publicationOutcome, applicationclient.PublishResult) {
	at := time.Now()
	return publicationOutcome{status: publicationSucceeded, confirmedAt: at, dispatch: publicationDispatch{identity: originalPublicationEngine}},
		applicationclient.PublishResult{Disposition: applicationclient.PublishAcknowledged, ObservedAt: at}
}

func ambiguousPublication() (publicationOutcome, applicationclient.PublishResult) {
	return publicationOutcome{dispatch: publicationDispatch{identity: originalPublicationEngine}},
		applicationclient.PublishResult{Disposition: applicationclient.PublishAmbiguous, ObservedAt: time.Now()}
}

func TestPublishQueueDeadline(t *testing.T) {
	testPublicationQueueDeadline(t, publicationOperationPublish)
}

func TestRestartPublicationQueue(t *testing.T) {
	testPublicationQueueDeadline(t, publicationOperationRestart)
}

func testPublicationQueueDeadline(t *testing.T, finalOperation string) {
	t.Helper()
	for _, tc := range []struct {
		name      string
		releaseA  time.Duration
		status    publicationStatus
		ambiguous bool
	}{
		{"eligible before 90", 29 * time.Second, publicationSucceeded, false},
		{"eligible exactly at 90", 30 * time.Second, publicationSucceeded, false},
		{"eligible exactly at 90 then loses its reply", 30 * time.Second, publicationUnconfirmed, true},
		{"still pending at 90", 31 * time.Second, publicationPending, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				finalID := "C"
				if finalOperation == publicationOperationRestart {
					finalID = "R1"
				}
				ops, store := memoryPublicationOps(t, func(context.Context, EngineIdentity) (applicationclient.Instance, error) {
					if finalOperation == publicationOperationRestart && !tc.ambiguous {
						return restartSnapshot(jvmOne, stageNamespace, "P-version", "replacement"), nil
					}
					return applicationclient.Instance{}, ErrEngineObservationUnavailable
				})
				start := time.Now()
				type dispatch struct {
					id string
					at time.Duration
				}
				dispatched := make(chan dispatch, 5)
				ops.exchange = func(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
					id := intent.receipt.RequestID
					dispatched <- dispatch{id, time.Since(start)}
					switch id {
					case "A":
						time.Sleep(tc.releaseA)
					case "B":
						return ambiguousPublication()
					case finalID:
						if tc.ambiguous {
							outcome, reply := ambiguousPublication()
							outcome.dispatch.preRestartAbsent = finalOperation == publicationOperationRestart
							return outcome, reply
						}
						time.Sleep(4 * time.Second)
						outcome, reply := acknowledgedPublication()
						outcome.dispatch.preRestartAbsent = finalOperation == publicationOperationRestart
						return outcome, reply
					}
					return acknowledgedPublication()
				}
				submit := func(namespace, operation, id string) (*publicationQueue, *publicationAttempt) {
					t.Helper()
					q, a, err := ops.submit(t.Context(), namespace, "fixture", operation, publishSelection{selectedRevisionID: id})
					if err != nil {
						t.Fatal(err)
					}
					return q, a
				}
				aQueue, a := submit(stageNamespace, publicationOperationPublish, "A")
				submit(stageNamespace, publicationOperationPublish, "B")
				cQueue, c := submit(stageNamespace, finalOperation, finalID)
				if aQueue != cQueue {
					t.Fatal("same application has independent queues")
				}
				if got := <-dispatched; got != (dispatch{"A", 0}) {
					t.Fatalf("first dispatch = %+v", got)
				}
				abandoned, cancel := context.WithCancel(t.Context())
				cancel()
				if _, err := ops.await(abandoned, aQueue, a); !errors.Is(err, context.Canceled) {
					t.Fatalf("canceled caller = %v", err)
				}
				submit("u1-independent", publicationOperationPublish, "independent")
				if got := <-dispatched; got != (dispatch{"independent", 0}) {
					t.Fatalf("other application waited = %+v", got)
				}
				result := make(chan publicationReceipt, 1)
				go func() {
					r, err := ops.await(t.Context(), cQueue, c)
					if err != nil {
						t.Error(err)
					}
					result <- r
				}()
				if got := <-dispatched; got != (dispatch{"B", tc.releaseA}) {
					t.Fatalf("B dispatch = %+v", got)
				}
				time.Sleep(89*time.Second - tc.releaseA)
				synctest.Wait()
				if len(result) != 0 {
					t.Fatal("queue returned early")
				}
				if tc.status == publicationPending {
					r := <-result
					durable, err := store.readReceipt(t.Context(), stageNamespace, r.RequestID)
					if r != c.intent.receipt || durable != r || err != nil || len(dispatched) != 0 || time.Since(start) != 90*time.Second {
						t.Fatalf("queue timeout receipt = %+v, durable %+v, elapsed %v, %v", r, durable, time.Since(start), err)
					}
				}
				wantC := tc.releaseA + publicationDispatchHold
				if got := <-dispatched; got != (dispatch{finalID, wantC}) {
					t.Fatalf("C dispatch = %+v, want %v", got, wantC)
				}
				if tc.status == publicationPending {
					<-c.done
				} else {
					r := <-result
					wantElapsed := wantC + 4*time.Second
					if tc.ambiguous {
						wantElapsed = wantC + publicationConfirmationWait
					}
					if r.Status != tc.status || r.RequestID != finalID || r.Operation != finalOperation || time.Since(start) != wantElapsed {
						t.Fatalf("C outcome = %+v at %v, want %s at %v", r, time.Since(start), tc.status, wantElapsed)
					}
				}
				if len(dispatched) != 0 {
					t.Fatal("requests dispatched more than once")
				}
			})
		})
	}
}

func TestPublishConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		silence      time.Duration
		confirmation time.Duration
	}{
		{"reply lost after four seconds and confirmation at 45", 4 * time.Second, 45 * time.Second},
		{"outbound deadline and late confirmation after hold", applicationclient.PublicationDeadline, 65 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				firstRefresh := make(chan time.Duration, 1)
				successfulSnapshot := make(chan struct{})
				attempts := 0
				version := "A-version"
				ops, store := memoryPublicationOps(t, func(ctx context.Context, identity EngineIdentity) (applicationclient.Instance, error) {
					if identity != originalPublicationEngine {
						t.Errorf("refresh used identity %+v", identity)
					}
					attempts++
					switch attempts {
					case 1:
						firstRefresh <- time.Since(start)
						time.Sleep(tc.confirmation - 3*publicationRetryInterval)
						return applicationclient.Instance{InstanceID: jvmOne}, nil
					case 2:
						return applicationclient.Instance{InstanceID: jvmTwo, Namespaces: []applicationclient.NamespacePublication{
							{Namespace: stageNamespace, PublicationVersion: &version},
						}}, nil
					case 3:
						wrongVersion := "P-version"
						return applicationclient.Instance{InstanceID: jvmOne, Namespaces: []applicationclient.NamespacePublication{
							{Namespace: stageNamespace, PublicationVersion: &wrongVersion},
							{Namespace: "u1-other", PublicationVersion: &version},
						}}, nil
					default:
						select {
						case <-successfulSnapshot:
							return applicationclient.Instance{InstanceID: jvmOne, Namespaces: []applicationclient.NamespacePublication{
								{Namespace: stageNamespace, PublicationVersion: &version},
							}}, nil
						case <-ctx.Done():
							return applicationclient.Instance{}, ctx.Err()
						}
					}
				})
				failedB := make(chan time.Duration, 1)
				aCalls := 0
				ops.exchange = func(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
					if intent.receipt.RequestID == "A" {
						aCalls++
						time.Sleep(tc.silence)
						return ambiguousPublication()
					}
					failedB <- time.Since(start)
					return publicationOutcome{status: publicationFailed, failureCode: 409, message: "fixture rejection"},
						applicationclient.PublishResult{Disposition: applicationclient.PublishRejected}
				}
				q, a, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationPublish, publishSelection{selectedRevisionID: "A"})
				if err != nil {
					t.Fatal(err)
				}
				r := make(chan publicationReceipt, 1)
				go func() {
					got, err := ops.await(t.Context(), q, a)
					if err != nil {
						t.Error(err)
					}
					r <- got
				}()
				if delta := <-firstRefresh; delta != tc.silence {
					t.Fatalf("first refresh at %v, want %v", delta, tc.silence)
				}
				receipt := <-r
				if receipt.Status != publicationUnconfirmed || time.Since(start) != tc.silence+publicationConfirmationWait {
					t.Fatalf("caller result = %+v at %v", receipt, time.Since(start))
				}
				durable, err := store.readReceipt(t.Context(), stageNamespace, receipt.RequestID)
				if err != nil || durable.Status != receipt.Status {
					t.Fatalf("queried progress = %+v, %v", durable, err)
				}
				_, b, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationPublish, publishSelection{selectedRevisionID: "B"})
				if err != nil {
					t.Fatal(err)
				}
				time.Sleep(tc.confirmation - publicationConfirmationWait)
				close(successfulSnapshot)
				<-a.done
				<-b.done
				if a.result.Status != publicationSucceeded || a.result.ConfirmedAt == nil ||
					a.result.ConfirmedAt.Sub(start) != tc.silence+tc.confirmation ||
					<-failedB != tc.silence+min(tc.confirmation, publicationDispatchHold) || aCalls != 1 {
					t.Fatalf("confirmation = %+v, A dispatches %d", a.result, aCalls)
				}
			})
		})
	}
}

func TestPublishConfirmationDeadlineWithDelayedProgress(t *testing.T) {
	testConfirmationDeadlineWithDelayedProgress(t, publicationOperationPublish)
}

func TestRestartConfirmationDeadlineWithDelayedProgress(t *testing.T) {
	testConfirmationDeadlineWithDelayedProgress(t, publicationOperationRestart)
}

func testConfirmationDeadlineWithDelayedProgress(t *testing.T, operation string) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ops, store := memoryPublicationOps(t, func(context.Context, EngineIdentity) (applicationclient.Instance, error) {
			return applicationclient.Instance{}, ErrEngineObservationUnavailable
		})
		gate := make(chan struct{})
		store.progressGate = gate
		ops.exchange = func(publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
			if operation == publicationOperationRestart {
				outcome, reply := acknowledgedPublication()
				outcome.dispatch.preRestartAbsent = true
				return outcome, reply
			}
			return ambiguousPublication()
		}
		queue, attempt, err := ops.submit(t.Context(), stageNamespace, "fixture", operation, publishSelection{selectedRevisionID: "A"})
		if err != nil {
			t.Fatal(err)
		}
		type response struct {
			receipt publicationReceipt
			err     error
		}
		result := make(chan response, 1)
		go func() {
			receipt, err := ops.await(t.Context(), queue, attempt)
			result <- response{receipt, err}
		}()
		<-attempt.confirming
		time.Sleep(publicationConfirmationWait)
		synctest.Wait()
		select {
		case got := <-result:
			if got.err != nil || got.receipt.Status != publicationUnconfirmed || got.receipt.RequestID != attempt.intent.receipt.RequestID {
				t.Fatalf("caller receipt = %+v, %v, want original request unconfirmed", got.receipt, got.err)
			}
		default:
			t.Fatal("caller is still waiting for a progress write after the confirmation deadline")
		}
		close(gate)
		time.Sleep(2 * publicationRetryInterval)
		synctest.Wait()
		stored, err := store.readReceipt(t.Context(), stageNamespace, attempt.intent.receipt.RequestID)
		if err != nil || stored.Status != publicationUnconfirmed {
			t.Fatalf("delayed durable progress = %+v, %v", stored, err)
		}
	})
}

func TestPublishConfirmationReleasesQueueBeforeDurableSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		version := "A-version"
		ops, store := memoryPublicationOps(t, func(ctx context.Context, _ EngineIdentity) (applicationclient.Instance, error) {
			if !waitFor(ctx, 5*time.Second) {
				return applicationclient.Instance{}, ctx.Err()
			}
			return applicationclient.Instance{InstanceID: jvmOne, Namespaces: []applicationclient.NamespacePublication{
				{Namespace: stageNamespace, PublicationVersion: &version},
			}}, nil
		})
		allowCommit := make(chan struct{})
		store.firstSuccess = allowCommit
		store.firstSuccessID = "A"
		secondDispatch := make(chan time.Duration, 1)
		ops.exchange = func(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
			if intent.receipt.RequestID == "A" {
				return ambiguousPublication()
			}
			secondDispatch <- time.Since(start)
			return acknowledgedPublication()
		}
		queue, a, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationPublish, publishSelection{selectedRevisionID: "A"})
		if err != nil {
			t.Fatal(err)
		}
		_, b, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationPublish, publishSelection{selectedRevisionID: "B"})
		if err != nil {
			t.Fatal(err)
		}
		caller := make(chan publicationReceipt, 1)
		go func() {
			receipt, err := ops.await(t.Context(), queue, a)
			if err != nil {
				t.Error(err)
			}
			caller <- receipt
		}()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		select {
		case elapsed := <-secondDispatch:
			if elapsed != 5*time.Second {
				t.Fatalf("B dispatched at %v, want 5s", elapsed)
			}
		default:
			t.Error("matching snapshot did not release B while A's success write was blocked")
		}
		stored, err := store.readReceipt(t.Context(), stageNamespace, "A")
		if err != nil || stored.Status != publicationUnconfirmed || len(caller) != 0 {
			t.Errorf("A returned success before commit: durable receipt %+v, error %v, responses %d", stored, err, len(caller))
		}
		close(allowCommit)
		if receipt := <-caller; receipt.Status != publicationSucceeded || receipt.ConfirmedAt == nil ||
			receipt.ConfirmedAt.Sub(start) != 5*time.Second {
			t.Errorf("A's committed receipt = %+v", receipt)
		}
		<-b.done
	})
}
