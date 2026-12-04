package cloudbackend

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

func TestRestartAcknowledgementCompletesWithoutObservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ops, store := memoryPublicationOps(t, func(context.Context, EngineIdentity) (applicationclient.Instance, error) {
			return applicationclient.Instance{}, errors.New("Console disconnected")
		})
		at := time.Now()
		ops.exchange = func(publicationIntent) publicationOutcome {
			return acknowledgedPublication()
		}
		receipt, err := ops.restart(t.Context(), Application{Namespace: stageNamespace}, "manager", func() {})
		saved, readErr := store.readReceipt(t.Context(), stageNamespace, receipt.RequestID)
		if err != nil || readErr != nil || time.Since(at) != 0 || receipt.Status != publicationSucceeded ||
			receipt.TargetVersion != "P-version" || receipt.ConfirmedAt == nil || !receipt.ConfirmedAt.Equal(at) ||
			saved.Status != receipt.Status || saved.TargetVersion != receipt.TargetVersion ||
			saved.ConfirmedAt == nil || !saved.ConfirmedAt.Equal(at) {
			t.Fatalf("acknowledged Restart yielded %+v (%v), saved %+v (%v), after %s", receipt, err, saved, readErr, time.Since(at))
		}
	})
}
