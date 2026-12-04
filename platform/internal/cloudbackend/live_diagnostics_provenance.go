package cloudbackend

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strconv"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
)

const (
	diagnosticProvenanceQueue = 128
	diagnosticProvenanceCache = 2048
	diagnosticProvenanceWait  = 500 * time.Millisecond
)

type diagnosticExecutionKey struct {
	session string
	trace   string
}

type pendingDiagnosticActivity struct {
	item     live.Activity
	epoch    uint64
	deadline time.Time
}

// The engine reader owns cursor progression and the dispatcher owns provenance.
// Queuing keeps a stalled lookup from obstructing the engine stream reader.
type diagnosticDispatcher struct {
	observer *engineObserver
	session  *engineSession
	queue    chan pendingDiagnosticActivity
	done     chan struct{}
	cancel   context.CancelFunc
	last     uint64
	seen     map[uint64][sha256.Size]byte
	order    [diagnosticProvenanceCache]uint64
	nextSeen int
}

func newDiagnosticDispatcher(observer *engineObserver, session *engineSession) *diagnosticDispatcher {
	ctx, cancel := context.WithCancel(session.ctx)
	dispatch := &diagnosticDispatcher{
		observer: observer, session: session, cancel: cancel,
		queue: make(chan pendingDiagnosticActivity, diagnosticProvenanceQueue), done: make(chan struct{}),
		seen: make(map[uint64][sha256.Size]byte),
	}
	go dispatch.run(ctx)
	return dispatch
}

func (dispatch *diagnosticDispatcher) close() {
	dispatch.cancel()
	<-dispatch.done
}

func (dispatch *diagnosticDispatcher) offer(frame applicationclient.ActivityFrame) bool {
	if frame.Event != "activity" {
		return true
	}
	var activity live.Activity
	if json.Unmarshal(frame.Data, &activity) != nil || activity.Validate() != nil {
		return true
	}
	cursor, _ := strconv.ParseUint(activity.Cursor, 10, 64)
	hash := sha256.Sum256(frame.Data)
	if prior, found := dispatch.seen[cursor]; found {
		return hash == prior
	}
	if cursor <= dispatch.last {
		return false
	}
	dispatch.last = cursor
	delete(dispatch.seen, dispatch.order[dispatch.nextSeen])
	dispatch.order[dispatch.nextSeen] = cursor
	dispatch.seen[cursor] = hash
	dispatch.nextSeen = (dispatch.nextSeen + 1) % len(dispatch.order)
	dispatch.observer.mu.Lock()
	epoch := dispatch.observer.watchEpoch
	target, ok, _ := dispatch.observer.targetLocked(false, "")
	dispatch.observer.mu.Unlock()
	if ok && target.session == dispatch.session {
		select {
		case dispatch.queue <- pendingDiagnosticActivity{activity, epoch, time.Now().Add(diagnosticProvenanceWait)}:
		default:
		}
	}
	return true
}

func (dispatch *diagnosticDispatcher) run(ctx context.Context) {
	defer close(dispatch.done)
	observer := dispatch.observer
	evidence := make(map[diagnosticExecutionKey]string)
	var lastEpoch uint64
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case pending := <-dispatch.queue:
			if pending.epoch != lastEpoch {
				clear(evidence)
				lastEpoch = pending.epoch
			}
			observer.mu.Lock()
			target, ok, _ := observer.targetLocked(false, "")
			current := ok && target.session == dispatch.session && pending.epoch == observer.watchEpoch
			observer.mu.Unlock()
			if !current {
				continue
			}
			item := pending.item
			key := diagnosticExecutionKey{item.SessionID, item.TraceID}
			namespace, verified := evidence[key]
			completed := item.Kind == live.KindTraceCompleted && observer.retainedCompletion != nil &&
				retainedUUID.MatchString(item.SessionID) && retainedUUID.MatchString(item.TraceID)
			var retainedNamespace string
			if !verified && time.Now().Before(pending.deadline) {
				read := diagnosticEngineRead{observer: observer, target: target}
				lookup, cancel := context.WithDeadline(ctx, pending.deadline)
				service := observability.New()
				detail, domain := service.GetActiveExecution(lookup, read, item.SessionID)
				if domain == nil && lookup.Err() == nil && detail.TraceID == item.TraceID {
					namespace = detail.EntryNamespace
				}
				if completed && namespace == "" && lookup.Err() == nil {
					trace, domain := service.GetTrace(lookup, read, item.TraceID)
					if domain == nil && lookup.Err() == nil && trace.SessionID == item.SessionID &&
						cloudidentity.ValidApplicationNamespace(trace.EntryNamespace) {
						retainedNamespace = trace.EntryNamespace
					}
				}
				cancel()
			}
			if completed && cloudidentity.ValidApplicationNamespace(namespace) {
				retainedNamespace = namespace
			}
			if (namespace == "" && retainedNamespace == "") || ctx.Err() != nil {
				continue
			}
			observer.mu.Lock()
			target, ok, _ = observer.targetLocked(false, "")
			if ok && target.session == dispatch.session && pending.epoch == observer.watchEpoch && ctx.Err() == nil {
				if namespace != "" {
					if len(evidence) == diagnosticProvenanceCache && !verified {
						for old := range evidence {
							delete(evidence, old)
							break
						}
					}
					evidence[key] = namespace
					observer.diagnostics.publishFrom(namespace, item, target.Identity)
				}
				if retainedNamespace != "" {
					observer.retainedCompletion(retainedHint{retainedNamespace, item.SessionID, item.TraceID})
				}
				if item.Kind == live.KindTraceCompleted || item.Kind == live.KindExecutionObservationEnded {
					delete(evidence, key)
				}
			}
			observer.mu.Unlock()
		}
	}
}

func (state *diagnosticState) publishFrom(namespace string, item live.Activity, writer EngineIdentity) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if cutoff, found := state.cutoffs[namespace][writer]; found {
		cursor, _ := strconv.ParseUint(item.Cursor, 10, 64)
		if cursor <= cutoff {
			return
		}
		// The dispatcher handles this JVM's events in upstream cursor order.
		delete(state.cutoffs[namespace], writer)
		if len(state.cutoffs[namespace]) == 0 {
			delete(state.cutoffs, namespace)
		}
	}
	if window := state.windowLocked(namespace, time.Now()); window != nil {
		window.Publish(item)
	}
}

func (state *diagnosticState) clearDeletedCreation(app Application, cutoffs map[EngineIdentity]uint64) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if entry, ok := state.windows[app.Namespace]; ok {
		entry.window.ClearReplay()
	}
	for token, page := range state.pages {
		if page.snapshot.app.historyID == app.historyID {
			delete(state.pages, token)
		}
	}
	if len(cutoffs) != 0 {
		if state.cutoffs == nil {
			state.cutoffs = make(map[string]map[EngineIdentity]uint64)
		}
		if state.cutoffs[app.Namespace] == nil {
			state.cutoffs[app.Namespace] = cutoffs
		} else {
			for writer, cursor := range cutoffs {
				state.cutoffs[app.Namespace][writer] = max(state.cutoffs[app.Namespace][writer], cursor)
			}
		}
	}
}

func (state *diagnosticState) forgetExitedWriter(writer EngineIdentity) {
	state.mu.Lock()
	defer state.mu.Unlock()
	for namespace, cutoffs := range state.cutoffs {
		delete(cutoffs, writer)
		if len(cutoffs) == 0 {
			delete(state.cutoffs, namespace)
		}
	}
}
