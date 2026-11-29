package cloudbackend

import (
	"context"
	"sync/atomic"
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
	for _, release := range []time.Duration{45 * time.Second, 60 * time.Second} {
		t.Run(release.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				prior, version := "original-generation", "P-version"
				firstRefresh := make(chan time.Duration, 1)
				reconnected := make(chan struct{})
				qualifying := make(chan struct{})
				refreshes := 0
				ops, store := memoryPublicationOps(t, func(ctx context.Context, identity EngineIdentity) (applicationclient.Instance, error) {
					if identity != originalPublicationEngine {
						t.Errorf("refreshed different engine: %+v", identity)
					}
					if refreshes == 0 {
						refreshes++
						firstRefresh <- time.Since(start)
						return restartSnapshot(jvmOne, stageNamespace, version, prior), nil
					}
					select {
					case <-reconnected:
					case <-ctx.Done():
						return applicationclient.Instance{}, ctx.Err()
					}
					select {
					case <-qualifying:
						return restartSnapshot(jvmOne, stageNamespace, version, "replacement"), nil
					case <-ctx.Done():
						return applicationclient.Instance{}, ctx.Err()
					}
				})
				allowCommit := make(chan struct{})
				store.firstSuccess = allowCommit
				store.firstSuccessID = "R1"
				exchanges := make(chan string, 3)
				replyDelay := 4 * time.Second
				ops.exchange = func(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
					exchanges <- intent.receipt.RequestID
					if intent.receipt.Operation == publicationOperationRestart {
						time.Sleep(replyDelay)
						outcome, reply := acknowledgedPublication()
						outcome.dispatch.preRestartGeneration = &prior
						return outcome, reply
					}
					return publicationOutcome{status: publicationFailed, failureCode: 409, message: "fixture rejection"},
						applicationclient.PublishResult{Disposition: applicationclient.PublishRejected}
				}
				queue, restart, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationRestart, publishSelection{})
				if err != nil {
					t.Fatal(err)
				}
				_, successor, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationPublish, publishSelection{selectedRevisionID: "B"})
				if err != nil {
					t.Fatal(err)
				}
				if first := <-exchanges; first != restart.intent.receipt.RequestID || <-firstRefresh != replyDelay {
					t.Fatal("Restart did not dispatch once and refresh immediately at 204")
				}
				receipt, err := ops.await(t.Context(), queue, restart)
				if err != nil || receipt.RequestID != restart.intent.receipt.RequestID || receipt.TargetVersion != version ||
					receipt.Operation != publicationOperationRestart || receipt.Status != publicationUnconfirmed ||
					receipt.postStatus() != 202 || time.Since(start) != replyDelay+30*time.Second || len(exchanges) != 0 {
					t.Fatalf("caller receipt %+v, error %v, time %v, successor calls %d", receipt, err, time.Since(start), len(exchanges))
				}
				time.Sleep(10 * time.Second)
				close(reconnected)
				time.Sleep(release - 40*time.Second)
				if release < publicationDispatchHold {
					close(qualifying)
				}
				if got := <-exchanges; got != "B" || time.Since(start) != replyDelay+release {
					t.Fatalf("successor %q dispatched at %v", got, time.Since(start))
				}
				<-successor.done
				if release < publicationDispatchHold {
					if durable, err := store.readReceipt(t.Context(), stageNamespace, receipt.RequestID); err != nil || durable.Status != publicationUnconfirmed {
						t.Fatalf("Restart receipt during the blocked success write: %+v, %v", durable, err)
					}
					select {
					case <-restart.done:
						t.Fatal("Restart returned durable success before the gated transaction committed")
					default:
					}
					close(allowCommit)
					<-restart.done
				}
				stored, err := store.readReceipt(t.Context(), stageNamespace, receipt.RequestID)
				want := publicationUnconfirmed
				if release < publicationDispatchHold {
					want = publicationSucceeded
					if stored.ConfirmedAt == nil || stored.ConfirmedAt.Sub(start) != replyDelay+release {
						t.Fatalf("stored confirmation time: %+v", stored)
					}
				}
				if err != nil || stored.Status != want || stored.RequestID != receipt.RequestID || len(exchanges) != 0 {
					t.Fatalf("stored Restart = %+v, %v", stored, err)
				}
			})
		})
	}
	t.Run("each lost reply keeps its own baseline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			var observed atomic.Pointer[string]
			version := "P-version"
			ops, store := memoryPublicationOps(t, func(context.Context, EngineIdentity) (applicationclient.Instance, error) {
				generation := ""
				if current := observed.Load(); current != nil {
					generation = *current
				}
				return restartSnapshot(jvmOne, stageNamespace, version, generation), nil
			})
			exchanges := make(chan string, 3)
			ops.exchange = func(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
				exchanges <- intent.receipt.RequestID
				outcome, reply := ambiguousPublication()
				prior := intent.receipt.RequestID + "-generation"
				outcome.dispatch.preRestartGeneration = &prior
				return outcome, reply
			}
			firstQueue, first, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationRestart, publishSelection{})
			if err != nil {
				t.Fatal(err)
			}
			secondQueue, second, err := ops.submit(t.Context(), stageNamespace, "fixture", publicationOperationRestart, publishSelection{})
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range []struct {
				queue   *publicationQueue
				attempt *publicationAttempt
				elapsed time.Duration
			}{{firstQueue, first, 30 * time.Second}, {secondQueue, second, 90 * time.Second}} {
				r, err := ops.await(t.Context(), item.queue, item.attempt)
				if err != nil || r.Status != publicationUnconfirmed || r.RequestID != item.attempt.intent.receipt.RequestID ||
					r.TargetVersion != version || time.Since(start) != item.elapsed || <-exchanges != r.RequestID {
					t.Fatalf("late response %+v, %v, time %v", r, err, time.Since(start))
				}
			}
			synctest.Wait()
			secondBaseline := "R2-generation"
			observed.Store(&secondBaseline)
			time.Sleep(publicationRetryInterval)
			<-first.done
			r, err := store.readReceipt(t.Context(), stageNamespace, "R2")
			if err != nil || r.Status != publicationUnconfirmed {
				t.Fatalf("second attempt confirmed its own original generation: %+v %v", r, err)
			}
			synctest.Wait()
			newGeneration := "new-generation"
			observed.Store(&newGeneration)
			<-second.done
			if first.result.Status != publicationSucceeded || second.result.Status != publicationSucceeded || len(exchanges) != 0 {
				t.Fatalf("late results: %+v %+v", first.result, second.result)
			}
		})
	})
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
			if got := matchesPublicationObservation(publicationOperationRestart, stageNamespace, version, tc.dispatch, tc.instance); got != tc.want {
				t.Fatalf("confirmation = %v, want %v", got, tc.want)
			}
		})
	}
}
