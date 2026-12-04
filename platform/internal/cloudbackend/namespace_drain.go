package cloudbackend

import (
	"context"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
)

type namespaceDrainResult uint8

const (
	namespaceDrainPending namespaceDrainResult = iota
	namespaceDrainMatched
	namespaceDrainWriterExited
)

// namespaceDrainGate belongs to a single deletion attempt and the actual writer
// it captured before dispatch. Mutable state is guarded by the observer lock.
type namespaceDrainGate struct {
	backend         *Backend
	lifetime        context.Context
	stop            func() bool
	writer          EngineIdentity
	dispatchSession *engineSession
	namespace       string
	emptyVersion    string
	generation      string
	attempted       bool
	exited          bool
	checking        bool
}

// beginNamespaceDrain registers proof collection before the caller can lose the
// selected writer. The caller allocates a unique empty-pack publication version.
func (backend *Backend) beginNamespaceDrain(lifetime context.Context, target EngineTarget, namespace, emptyVersion string) (*namespaceDrainGate, bool) {
	if !skillidentity.ValidNamespace(namespace) || strings.TrimSpace(emptyVersion) == "" {
		return nil, false
	}
	observer := &backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	current, eligible, _ := observer.targetLocked(false, "")
	if lifetime.Err() != nil || !eligible || current.session != target.session || current.Identity != target.Identity {
		return nil, false
	}
	gate := &namespaceDrainGate{
		backend: backend, lifetime: lifetime, writer: target.Identity, dispatchSession: current.session,
		namespace: namespace, emptyVersion: emptyVersion,
	}
	if observer.drainGates == nil {
		observer.drainGates = make(map[*namespaceDrainGate]struct{})
	}
	observer.drainGates[gate] = struct{}{}
	gate.stop = context.AfterFunc(lifetime, gate.close)
	return gate, true
}

// claimEmptyPublication admits at most one dispatch, to the original target.
// Once claimed, a fresh probe can confirm installation even if the response
// to Publish was lost.
func (gate *namespaceDrainGate) claimEmptyPublication() bool {
	observer := &gate.backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	_, registered := observer.drainGates[gate]
	target, eligible, _ := observer.targetLocked(false, "")
	if !registered || gate.lifetime.Err() != nil || gate.attempted || gate.exited || !eligible ||
		target.session != gate.dispatchSession || target.Identity != gate.writer {
		return false
	}
	gate.attempted = true
	gate.dispatchSession = nil
	return true
}

func (gate *namespaceDrainGate) close() {
	observer := &gate.backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	delete(observer.drainGates, gate)
	gate.stop()
}

// check returns one bounded observation. Future calls may use a new session for
// the same JVM. No cached snapshot is sufficient evidence of namespace drain.
func (gate *namespaceDrainGate) check(ctx context.Context) namespaceDrainResult {
	observer := &gate.backend.proxy.observer
	observer.mu.Lock()
	_, registered := observer.drainGates[gate]
	if !registered || gate.lifetime.Err() != nil || ctx.Err() != nil {
		observer.mu.Unlock()
		return namespaceDrainPending
	}
	if gate.exited {
		observer.mu.Unlock()
		return namespaceDrainWriterExited
	}
	worker := observer.worker
	if !gate.attempted || gate.checking || !observer.synchronized || len(observer.pods) != 1 ||
		worker == nil || worker.session == nil || worker.session.ctx.Err() != nil ||
		worker.pod.UID != gate.writer.PodUID || worker.session.snapshot.InstanceID != gate.writer.InstanceID ||
		!worker.pod.samePeer(observer.pods[gate.writer.PodUID]) {
		observer.mu.Unlock()
		return namespaceDrainPending
	}
	session, epoch := worker.session, observer.watchEpoch
	gate.checking = true
	observer.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, engineObservationTimeout)
	stop := context.AfterFunc(gate.lifetime, cancel)
	defer func() { stop(); cancel() }()
	fresh, err := gate.backend.refreshEngine(probeCtx, gate.writer, session)

	observer.mu.Lock()
	defer observer.mu.Unlock()
	gate.checking = false
	if _, registered := observer.drainGates[gate]; !registered || gate.lifetime.Err() != nil || ctx.Err() != nil {
		return namespaceDrainPending
	}
	if gate.exited {
		return namespaceDrainWriterExited
	}
	if err != nil || !observer.synchronized || observer.watchEpoch != epoch ||
		observer.worker != worker || worker.session != session || session.ctx.Err() != nil ||
		!worker.pod.samePeer(observer.pods[gate.writer.PodUID]) {
		return namespaceDrainPending
	}
	for _, row := range fresh.Namespaces {
		if row.Namespace != gate.namespace || row.PublicationVersion == nil || *row.PublicationVersion != gate.emptyVersion {
			continue
		}
		if gate.generation == "" {
			gate.generation = row.GenerationID
		}
		if row.GenerationID == gate.generation && row.PriorGenerationsDrained {
			return namespaceDrainMatched
		}
	}
	return namespaceDrainPending
}
