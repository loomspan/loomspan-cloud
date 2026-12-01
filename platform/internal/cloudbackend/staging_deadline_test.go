package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestStageOutboundDeadline(t *testing.T) {
	if os.Getenv("LOOMSPAN_TEST_STAGE_DEADLINE") != "1" {
		t.Skip("set LOOMSPAN_TEST_STAGE_DEADLINE=1 to exercise the full 30-second production exchange")
	}
	for _, kind := range []string{"delayed_headers", "silent", "partial_report"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			started := make(chan struct{})
			retryStarted, completeRetry := make(chan struct{}), make(chan struct{})
			attached := make(chan struct{}, 2)
			var calls atomic.Int32
			tls := makeStageTLS(t)
			address := tls.peer(t, func(w http.ResponseWriter, r *http.Request) {
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					t.Errorf("read Validate upload: %v", err)
					return
				}
				switch calls.Add(1) {
				case 1:
					close(started)
					switch kind {
					case "delayed_headers":
						if waitFor(r.Context(), 11*time.Second) {
							fmt.Fprint(w, validEngineReport)
						}
					case "silent":
						<-r.Context().Done()
					case "partial_report":
						fmt.Fprint(w, "{\"valid\":false,\"issues\":[")
						w.(http.Flusher).Flush()
						<-r.Context().Done()
					}
				case 2:
					close(retryStarted)
					if waitSignal(r.Context(), completeRetry) {
						fmt.Fprint(w, invalidEngineReport)
					}
				default:
					t.Error("duplicate outbound Validate")
					fmt.Fprint(w, invalidEngineReport)
				}
			})
			issuer := newRESTIssuer(t)
			backend := New()
			state := routeRuntime(backend, issuer, immutableStageApplication{app: Application{Namespace: stageNamespace, State: ApplicationActive}})
			engine := tls.client(t, address, backend.proxy.expectedVersion)
			state.staging = newStagingOperations(t.Context(), stageWaitStore{makeMemoryStagingStore()}, cloudconfig.DefaultMissionTimeoutPolicy(), emptyFixtureVariableNames,
				func() (EngineTarget, bool, bool) { return EngineTarget{Client: engine}, true, false }, state.logger)
			t.Cleanup(state.staging.waitForShutdown)
			handler := backend.servingHandler()
			listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Fixture-Wait") == "true" {
					r = r.WithContext(&stageWaitContext{Context: r.Context(), attached: attached})
				}
				handler.ServeHTTP(w, r)
			}))
			t.Cleanup(listener.Close)
			bearer := issuer.bearer(t, testissuer.OwnerEmail)
			data := stageArchive(t, stageNamespace, "loomspan: {}\n")
			request := func(wait bool) stageHTTPResult {
				r := stageRequest(t.Context(), stageURL(listener.URL, stageNamespace), bearer, bytes.NewReader(data))
				if wait {
					r.Header.Set("X-Fixture-Wait", "true")
				}
				return sendStage(listener.Client(), r)
			}
			out := make(chan stageHTTPResult, 2)
			begin := time.Now()
			go func() { out <- request(false) }()
			awaitSignal(t, started)
			go func() { out <- request(true) }()
			awaitSignal(t, attached)
			first, second := <-out, <-out
			age := time.Since(begin)
			want := "unavailable"
			if kind == "delayed_headers" {
				want = "completed"
				if age < 11*time.Second || age > 25*time.Second {
					t.Fatalf("delayed-header exchange took %s", age)
				}
			} else if age < 29*time.Second || age > 38*time.Second {
				t.Fatalf("production deadline took %s", age)
			}
			revision := first.revision(t, want)
			if other := second.revision(t, want); revision.RevisionID != other.RevisionID ||
				!bytes.Equal(first.body, second.body) || calls.Load() != 1 {
				t.Fatalf("concurrent Stage did not share one attempt: %s, %s, %d calls", first.body, second.body, calls.Load())
			}
			t.Logf("%s exchange returned %s after %s with %d Validate call", kind, want, age.Round(time.Millisecond), calls.Load())
			if kind == "delayed_headers" {
				return
			}
			go func() { out <- request(false) }()
			awaitSignal(t, retryStarted)
			go func() { out <- request(true) }()
			awaitSignal(t, attached)
			close(completeRetry)
			first, second = <-out, <-out
			if got := first.revision(t, "completed"); got.RevisionID != revision.RevisionID || got.Validation.EngineReport.Valid ||
				!bytes.Equal(first.body, second.body) || calls.Load() != 2 {
				t.Fatalf("retry did not share one new attempt for the same staged revision: %s / %s", first.body, second.body)
			}
		})
	}
}

// The handler checks Done when it starts waiting for the shared attempt.
// Notify the fixture only after the test store has returned the revision.
type stageWaitContext struct {
	context.Context
	attached chan<- struct{}
	accepted atomic.Bool
	once     sync.Once
}

func (ctx *stageWaitContext) Done() <-chan struct{} {
	if ctx.accepted.Load() {
		ctx.once.Do(func() { ctx.attached <- struct{}{} })
	}
	return ctx.Context.Done()
}

type stageWaitStore struct{ stagingStore }

func (store stageWaitStore) accept(ctx context.Context, app Application, actor string, hash [sha256.Size]byte, data []byte) (stagedRevision, Application, error) {
	revision, current, err := store.stagingStore.accept(ctx, app, actor, hash, data)
	if tracked, ok := ctx.(*stageWaitContext); ok && err == nil {
		tracked.accepted.Store(true)
	}
	return revision, current, err
}
