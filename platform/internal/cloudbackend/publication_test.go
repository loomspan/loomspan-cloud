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
	mu       sync.Mutex
	receipts map[string]publicationReceipt
	restarts int
}

func (store *memoryPublicationJournal) accept(_, _ context.Context, namespace, _ string, selection publishSelection) (publicationIntent, error) {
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

func (store *memoryPublicationJournal) acceptRestart(_, _ context.Context, namespace, _ string) (publicationIntent, error) {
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
	store.mu.Lock()
	defer store.mu.Unlock()
	id := intent.receipt.RequestID
	receipt := store.receipts[id]
	if receipt.Status != publicationPending {
		return receipt, nil
	}
	receipt.Status = outcome.status
	switch outcome.status {
	case publicationSucceeded:
		receipt.ConfirmedAt, receipt.Message = &outcome.confirmedAt, nil
	case publicationUnknown:
		message := outcome.message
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

func (store *memoryPublicationJournal) activeRequest(context.Context, string) error { return nil }

func TestPublicationLostReplyEndsImmediately(t *testing.T) {
	for _, operation := range []string{publicationOperationPublish, publicationOperationRestart} {
		t.Run(operation, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ops, store := memoryPublicationOps(t, func(context.Context, EngineIdentity) (applicationclient.Instance, error) {
					t.Error("lost reply triggered a confirmation snapshot")
					return applicationclient.Instance{}, nil
				})
				calls := 0
				ops.exchange = func(publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
					calls++
					return ambiguousPublication()
				}
				start := time.Now()
				var receipt publicationReceipt
				var err error
				if operation == publicationOperationPublish {
					receipt, err = ops.publish(t.Context(), stageNamespace, "manager", publishSelection{selectedRevisionID: "A"})
				} else {
					receipt, err = ops.restart(t.Context(), stageNamespace, "manager")
				}
				saved, readErr := store.readReceipt(t.Context(), stageNamespace, receipt.RequestID)
				if err != nil || readErr != nil || time.Since(start) != 0 || calls != 1 || saved.Status != publicationUnknown ||
					receipt.Status != publicationUnknown || receipt.Message == nil || *receipt.Message != publicationReplyLostMessage {
					t.Fatalf("lost reply yielded %+v (%v), stored %+v (%v), elapsed %s and %d writes", receipt, err, saved, readErr, time.Since(start), calls)
				}
			})
		})
	}
}

func TestPublicationRetriesOnlyOutcomePersistence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ops, store := memoryPublicationOps(t, func(context.Context, EngineIdentity) (applicationclient.Instance, error) {
			return applicationclient.Instance{}, nil
		})
		journal := &retryPublicationJournal{memoryPublicationJournal: store}
		ops.store = journal
		calls := 0
		ops.exchange = func(publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
			calls++
			return acknowledgedPublication()
		}
		receipt, err := ops.publish(t.Context(), stageNamespace, "manager", publishSelection{selectedRevisionID: "A"})
		if err != nil || receipt.Status != publicationSucceeded || calls != 1 || len(journal.outcomes) != 2 ||
			journal.outcomes[0] != journal.outcomes[1] || receipt.ConfirmedAt == nil ||
			!receipt.ConfirmedAt.Equal(journal.outcomes[0].confirmedAt) {
			t.Fatalf("durable retry receipt=%+v err=%v engine=%d persistence=%+v", receipt, err, calls, journal.outcomes)
		}
	})
}

type retryPublicationJournal struct {
	*memoryPublicationJournal
	outcomes []publicationOutcome
}

func (store *retryPublicationJournal) record(ctx context.Context, intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	store.outcomes = append(store.outcomes, outcome)
	if len(store.outcomes) == 1 {
		return publicationReceipt{}, errors.New("transient database error")
	}
	return store.memoryPublicationJournal.record(ctx, intent, outcome)
}
