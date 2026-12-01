package cloudbackend

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

func restartSnapshot(jvm, namespace, version, generation string) applicationclient.Instance {
	return applicationclient.Instance{InstanceID: jvm, Namespaces: []applicationclient.NamespacePublication{
		{Namespace: namespace, PublicationVersion: &version, GenerationID: generation},
	}}
}

func TestRestartConfirmation(t *testing.T) {
	for _, test := range []struct {
		name  string
		delay time.Duration
		want  publicationStatus
	}{
		{"matching snapshot within budget", time.Second, publicationSucceeded},
		{"matching snapshot arrives at deadline", publicationConfirmationWait, publicationUnknown},
		{"matching snapshot arrives after deadline", publicationConfirmationWait + time.Second, publicationUnknown},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				probes := 0
				ops, store := memoryPublicationOps(t, func(ctx context.Context, identity EngineIdentity) (applicationclient.Instance, error) {
					probes++
					deadline, ok := ctx.Deadline()
					if identity != originalPublicationEngine || !ok || deadline.Sub(start) != publicationConfirmationWait {
						t.Errorf("confirmation probe used the wrong engine or budget: %v %v", identity, deadline)
					}
					if time.Since(start) >= test.delay {
						return restartSnapshot(jvmOne, stageNamespace, "P-version", "new-generation"), nil
					}
					return restartSnapshot(jvmOne, stageNamespace, "P-version", "old-generation"), nil
				})
				ops.exchange = func(publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
					outcome, reply := acknowledgedPublication()
					prior := "old-generation"
					outcome.dispatch.preRestartGeneration = &prior
					return outcome, reply
				}
				receipt, err := ops.restart(t.Context(), stageNamespace, "manager")
				if elapsed := time.Since(start); err != nil || receipt.Status != test.want || elapsed != min(test.delay, publicationConfirmationWait) ||
					(receipt.ConfirmedAt != nil) != (test.want == publicationSucceeded) || probes < 2 {
					t.Fatalf("acknowledged Restart yielded %+v (%v) after %v with %d probes", receipt, err, elapsed, probes)
				}
				time.Sleep(publicationConfirmationWait)
				saved, err := store.readReceipt(t.Context(), stageNamespace, receipt.RequestID)
				if err != nil || saved.Status != test.want {
					t.Fatalf("latest observation changed the terminal Restart receipt: %+v (%v)", saved, err)
				}
			})
		})
	}
}
func TestRestartObservation(t *testing.T) {
	const version = "publication"
	prior, blank := "previous", " "
	present := publicationDispatch{identity: originalPublicationEngine, preRestartGeneration: &prior}
	absent := publicationDispatch{identity: originalPublicationEngine, preRestartAbsent: true}
	for _, tc := range []struct {
		name     string
		dispatch publicationDispatch
		instance applicationclient.Instance
		want     bool
	}{
		{"replacement", present, restartSnapshot(jvmOne, stageNamespace, version, "replacement"), true},
		{"after absence", absent, restartSnapshot(jvmOne, stageNamespace, version, "replacement"), true},
		{"unchanged", present, restartSnapshot(jvmOne, stageNamespace, version, prior), false},
		{"another JVM", present, restartSnapshot(jvmTwo, stageNamespace, version, "replacement"), false},
		{"another namespace", present, restartSnapshot(jvmOne, "other", version, "replacement"), false},
		{"another version", present, restartSnapshot(jvmOne, stageNamespace, "other", "replacement"), false},
		{"absent after dispatch", present, applicationclient.Instance{InstanceID: jvmOne}, false},
		{"blank replacement", absent, restartSnapshot(jvmOne, stageNamespace, version, blank), false},
		{"blank prior", publicationDispatch{identity: originalPublicationEngine, preRestartGeneration: &blank}, restartSnapshot(jvmOne, stageNamespace, version, "replacement"), false},
		{"no prior", publicationDispatch{identity: originalPublicationEngine}, restartSnapshot(jvmOne, stageNamespace, version, "replacement"), false},
		{"no identity", publicationDispatch{preRestartAbsent: true}, restartSnapshot(jvmOne, stageNamespace, version, "replacement"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchesRestartObservation(stageNamespace, version, tc.dispatch, tc.instance); got != tc.want {
				t.Fatalf("confirmation = %v, want %v", got, tc.want)
			}
		})
	}
}
