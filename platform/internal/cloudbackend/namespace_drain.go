package cloudbackend

import (
	"context"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
)

type namespaceDrainResult uint8

const (
	namespaceDrainPending namespaceDrainResult = iota
	namespaceDrainMatched
	namespaceDrainWriterExited
)

type namespaceDrainObservation struct {
	result       namespaceDrainResult
	activityTail uint64
}

// namespaceDrainGate belongs to a single deletion attempt and the actual writer
// it captured before dispatch. Mutable state is guarded by the observer lock.
type namespaceDrainGate struct {
	backend       *Backend
	lifetime      context.Context
	stop          func() bool
	writer        EngineIdentity
	namespace     string
	creationID    string
	emptyVersion  string
	generation    string
	unsentSession *engineSession
	attempted     bool
	exited        bool
	checking      bool
}

// beginNamespaceDrain registers proof collection before the caller can lose the
// selected writer. The caller allocates a unique empty-pack publication version.
func (backend *Backend) beginNamespaceDrain(lifetime context.Context, target EngineTarget, namespace, creationID, emptyVersion string) (*namespaceDrainGate, bool) {
	if !skillidentity.ValidNamespace(namespace) || creationID == "" || strings.TrimSpace(emptyVersion) == "" {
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
		backend: backend, lifetime: lifetime, writer: target.Identity,
		namespace: namespace, creationID: creationID, emptyVersion: emptyVersion,
	}
	_, gate.exited = observer.pendingExits[target.Identity]
	if observer.drainGates == nil {
		observer.drainGates = make(map[*namespaceDrainGate]struct{})
	}
	observer.drainGates[gate] = struct{}{}
	gate.stop = context.AfterFunc(lifetime, gate.close)
	return gate, true
}

// claimEmptyPublication allows at most one possibly delivered request to the
// original writer. A fresh probe can confirm activation if its reply was lost.
func (gate *namespaceDrainGate) claimEmptyPublication(selected EngineTarget) bool {
	observer := &gate.backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	_, registered := observer.drainGates[gate]
	target, eligible, _ := observer.targetLocked(false, "")
	if !registered || gate.lifetime.Err() != nil || gate.attempted || gate.exited || !eligible ||
		target.session != selected.session || target.session == gate.unsentSession ||
		target.Identity != gate.writer || target.containerID != selected.containerID {
		return false
	}
	gate.attempted = true
	return true
}

func (gate *namespaceDrainGate) publicationUnsent(target EngineTarget) {
	observer := &gate.backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	gate.unsentSession = target.session
	gate.attempted = false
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
func (gate *namespaceDrainGate) check(ctx context.Context) namespaceDrainObservation {
	observer := &gate.backend.proxy.observer
	observer.mu.Lock()
	_, registered := observer.drainGates[gate]
	if !registered || gate.lifetime.Err() != nil || ctx.Err() != nil {
		observer.mu.Unlock()
		return namespaceDrainObservation{}
	}
	if gate.exited {
		observer.mu.Unlock()
		return namespaceDrainObservation{result: namespaceDrainWriterExited}
	}
	target, eligible, _ := observer.targetLocked(false, "")
	if !gate.attempted || gate.checking || !eligible || target.Identity != gate.writer {
		observer.mu.Unlock()
		return namespaceDrainObservation{}
	}
	session, epoch := target.session, observer.watchEpoch
	gate.checking = true
	observer.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, engineObservationTimeout)
	stop := context.AfterFunc(gate.lifetime, cancel)
	defer func() { stop(); cancel() }()
	var witness applicationclient.DeletionWitness
	fresh, err := gate.backend.refreshEngine(probeCtx, gate.writer, session,
		func(client *applicationclient.Client, ctx context.Context, credential applicationclient.Credential) (applicationclient.Instance, error) {
			instance, proof, err := client.ProbeDeletion(ctx, credential, gate.namespace, gate.creationID, gate.emptyVersion)
			witness = proof
			return instance, err
		})

	observer.mu.Lock()
	defer observer.mu.Unlock()
	gate.checking = false
	if _, registered := observer.drainGates[gate]; !registered || gate.lifetime.Err() != nil || ctx.Err() != nil {
		return namespaceDrainObservation{}
	}
	if gate.exited {
		return namespaceDrainObservation{result: namespaceDrainWriterExited}
	}
	target, eligible, _ = observer.targetLocked(false, "")
	if err != nil || observer.watchEpoch != epoch || !eligible || target.session != session || target.Identity != gate.writer {
		return namespaceDrainObservation{}
	}
	for _, row := range fresh.Namespaces {
		if row.Namespace != gate.namespace || row.PublicationVersion == nil || *row.PublicationVersion != gate.emptyVersion {
			continue
		}
		if gate.generation == "" {
			gate.generation = row.GenerationID
		}
		if row.GenerationID == gate.generation && row.PriorGenerationsDrained && witness.ActivityTail != nil {
			return namespaceDrainObservation{result: namespaceDrainMatched, activityTail: *witness.ActivityTail}
		}
	}
	return namespaceDrainObservation{}
}
