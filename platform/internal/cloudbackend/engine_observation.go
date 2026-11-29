package cloudbackend

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

const (
	engineTLSDirectory       = "/etc/loomspan/engine-tls"
	engineConsoleKey         = "/etc/loomspan/console/api-key"
	engineServerName         = "execution-engine.loomspan-engine.svc"
	engineObservationTimeout = 10 * time.Second
)

type engineWorker struct {
	pod     EnginePod
	cancel  context.CancelFunc
	session *engineSession
}

type engineSession struct {
	ctx             context.Context
	cancel          context.CancelFunc
	client          *applicationclient.Client
	credential      applicationclient.Credential
	snapshot        applicationclient.Instance
	refresh         chan struct{}
	requests        sync.WaitGroup
	streamConnected bool
	containerID     string
}

type engineClientFactory func(EnginePod) (*applicationclient.Client, applicationclient.Credential, error)

type engineObserver struct {
	source    podSource
	newClient engineClientFactory
	wait      func(context.Context, time.Duration) bool

	mu           sync.Mutex
	synchronized bool
	watchEpoch   uint64
	pods         map[string]EnginePod
	worker       *engineWorker
	last         *EngineObservation
	workers      sync.WaitGroup
	changes      chan struct{}
	terminated   map[string]map[string]time.Time
	instances    map[string]string
	bindings     map[string]string
}

type EngineIdentity struct {
	PodUID     string
	InstanceID string
}

// EngineTarget captures one dispatch decision. Its client does not inherit the
// observation context, so a subsequent watch or stream failure cannot cancel
// a request the caller has already admitted.
type EngineTarget struct {
	Identity    EngineIdentity
	Pod         EnginePod
	Client      *applicationclient.Client
	Credential  applicationclient.Credential
	session     *engineSession
	containerID string
	observedAt  time.Time
}

func (observer *engineObserver) signalLocked() {
	if observer.changes != nil {
		close(observer.changes)
	}
	observer.changes = make(chan struct{})
}

func (observer *engineObserver) changesChannel() <-chan struct{} {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if observer.changes == nil {
		observer.changes = make(chan struct{})
	}
	return observer.changes
}

func (observer *engineObserver) provesExit(dispatch publicationDispatch) bool {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	instance := observer.instances[dispatch.identity.PodUID]
	finishedAt := observer.terminated[dispatch.identity.PodUID][dispatch.containerID]
	// The authenticated JVM snapshot and Kubernetes container status use
	// the engine node's clock. A fresh Go process can first see an old
	// Running status while the replacement JVM is already answering.
	containerExit := !finishedAt.IsZero() && !dispatch.containerObservedAt.IsZero() && dispatch.containerObservedAt.Before(finishedAt)
	return containerExit || instance != "" && instance != dispatch.identity.InstanceID
}

type EngineObservation struct {
	Pod       EnginePod
	Instance  applicationclient.Instance
	Connected bool
}

type EngineObservations struct {
	WatchSynchronized bool
	Pods              []EnginePod
	Current           *EngineObservation
	LastDisconnected  *EngineObservation
}

var ErrEngineObservationUnavailable = errors.New("the requested engine observation is no longer current")

func (backend *Backend) EngineObservations() EngineObservations {
	observer := &backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	state := EngineObservations{WatchSynchronized: observer.synchronized}
	for _, pod := range observer.pods {
		state.Pods = append(state.Pods, pod)
	}
	slices.SortFunc(state.Pods, func(a, b EnginePod) int { return strings.Compare(a.UID, b.UID) })
	if worker := observer.worker; worker != nil && worker.session != nil && worker.session.ctx.Err() == nil {
		state.Current = &EngineObservation{Pod: observer.pods[worker.pod.UID], Instance: cloneInstance(worker.session.snapshot), Connected: true}
	}
	if observer.last != nil {
		state.LastDisconnected = &EngineObservation{Pod: observer.last.Pod, Instance: cloneInstance(observer.last.Instance)}
	}
	return state
}

func cloneInstance(instance applicationclient.Instance) applicationclient.Instance {
	instance.Namespaces = slices.Clone(instance.Namespaces)
	for index, row := range instance.Namespaces {
		if row.PublicationVersion != nil {
			version := *row.PublicationVersion
			instance.Namespaces[index].PublicationVersion = &version
		}
	}
	return instance
}

func (backend *Backend) PlacementTarget() (EngineTarget, bool) {
	target, admitted, _ := backend.publicationTarget()
	return target, admitted
}

func (backend *Backend) publicationTarget() (EngineTarget, bool, bool) {
	return backend.placement.proxy.observer.target(false, "")
}

func (backend *Backend) InvokeTarget(namespace string) (EngineTarget, bool) {
	target, admitted, _ := backend.router.proxy.observer.target(true, namespace)
	return target, admitted
}

func (backend *Backend) freshNamespacePublication(ctx context.Context, namespace string) *applicationclient.NamespacePublication {
	target, eligible, _ := backend.publicationTarget()
	if !eligible {
		return nil
	}
	// Include waiting for another refresh in the optional settings budget.
	probeCtx, cancel := context.WithTimeout(ctx, engineObservationTimeout)
	defer cancel()
	_, err := backend.RefreshEngine(probeCtx, target.Identity)
	if err != nil {
		return nil
	}
	observer := &backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	current, eligible, _ := observer.targetLocked(false, "")
	if !eligible || current.session != target.session {
		return nil
	}
	for _, row := range current.session.snapshot.Namespaces {
		if row.Namespace == namespace {
			if row.PublicationVersion != nil {
				version := *row.PublicationVersion
				row.PublicationVersion = &version
			}
			return &row
		}
	}
	return nil
}

func (observer *engineObserver) target(invoke bool, namespace string) (target EngineTarget, admitted, shuttingDown bool) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	return observer.targetLocked(invoke, namespace)
}

func (observer *engineObserver) targetLocked(invoke bool, namespace string) (target EngineTarget, admitted, shuttingDown bool) {
	worker := observer.worker
	if observer.synchronized {
		for _, pod := range observer.pods {
			shuttingDown = shuttingDown || pod.Terminating
		}
	}
	if !observer.synchronized || len(observer.pods) != 1 || worker == nil || worker.session == nil ||
		worker.session.ctx.Err() != nil {
		return EngineTarget{}, false, shuttingDown
	}
	pod := observer.pods[worker.pod.UID]
	if !pod.samePeer(worker.pod) || pod.IP == "" || pod.Terminating {
		return EngineTarget{}, false, shuttingDown
	}
	session := worker.session
	if invoke && (!pod.Ready || !slices.ContainsFunc(session.snapshot.Namespaces, func(row applicationclient.NamespacePublication) bool {
		return row.Namespace == namespace
	})) {
		return EngineTarget{}, false, false
	}
	return EngineTarget{
		Identity: EngineIdentity{PodUID: pod.UID, InstanceID: session.snapshot.InstanceID},
		Pod:      pod, Client: session.client, Credential: session.credential, session: session, containerID: session.containerID,
		observedAt: session.snapshot.ObservedAt,
	}, true, false
}

// RefreshEngine reads an instance snapshot to confirm work on an observed
// Pod/JVM. A reconnect can serve a new refresh for that same identity. A
// refresh already in flight belongs to the session on which it began.
func (backend *Backend) RefreshEngine(ctx context.Context, identity EngineIdentity) (applicationclient.Instance, error) {
	observer := &backend.proxy.observer
	observer.mu.Lock()
	worker := observer.worker
	if worker == nil || worker.session == nil || worker.pod.UID != identity.PodUID ||
		worker.session.snapshot.InstanceID != identity.InstanceID || worker.session.ctx.Err() != nil {
		observer.mu.Unlock()
		return applicationclient.Instance{}, ErrEngineObservationUnavailable
	}
	session := worker.session
	session.requests.Add(1)
	authoritative, watchEpoch := observer.synchronized && len(observer.pods) == 1, observer.watchEpoch
	observer.mu.Unlock()
	defer session.requests.Done()

	requestCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(session.ctx, cancel)
	defer func() { stop(); cancel() }()
	select {
	case <-requestCtx.Done():
		return applicationclient.Instance{}, requestCtx.Err()
	case session.refresh <- struct{}{}:
	}
	defer func() { <-session.refresh }()
	diagnostics := backend.placement.snapshotRestoreDiagnostics()
	instance, err := session.client.Probe(requestCtx, session.credential)

	observer.mu.Lock()
	defer observer.mu.Unlock()
	if observer.worker != worker || worker.session != session || session.ctx.Err() != nil {
		return applicationclient.Instance{}, ErrEngineObservationUnavailable
	}
	if ctx.Err() != nil {
		return applicationclient.Instance{}, ctx.Err()
	}
	if err != nil {
		var failure *applicationclient.Failure
		if errors.As(err, &failure) && (failure.Kind == applicationclient.FailureAuthentication ||
			failure.Kind == applicationclient.FailureAccess || failure.Kind == applicationclient.FailureIncompatible ||
			failure.Kind == applicationclient.FailureProtocol) {
			session.cancel()
		}
		return applicationclient.Instance{}, err
	}
	if instance.InstanceID != session.snapshot.InstanceID {
		// A different JVM at this address could belong to a replacement Pod
		// if the watched peers changed or overlapped during the fresh probe.
		if authoritative && observer.watchEpoch == watchEpoch {
			observer.recordInstance(identity.PodUID, instance.InstanceID)
		}
		session.cancel()
		observer.signalLocked()
		return applicationclient.Instance{}, ErrEngineObservationUnavailable
	}
	session.snapshot = instance
	if _, eligible, _ := observer.targetLocked(false, ""); eligible && len(diagnostics) != 0 {
		for _, row := range instance.Namespaces {
			diagnostic := diagnostics[row.Namespace]
			if diagnostic != nil && row.PublicationVersion != nil && *row.PublicationVersion == diagnostic.version {
				backend.placement.clearRestoreDiagnostic(row.Namespace, diagnostic)
			}
		}
	}
	return cloneInstance(instance), nil
}

func (observer *engineObserver) run(ctx context.Context, logger *slog.Logger) {
	observer.source(ctx, logger, func(pods map[string]EnginePod, synchronized bool, deleted ...EnginePod) {
		observer.updatePods(ctx, logger, pods, synchronized, deleted...)
	})
	observer.mu.Lock()
	observer.synchronized = false
	observer.retireWorker()
	observer.mu.Unlock()
	observer.workers.Wait()
}

func (observer *engineObserver) updatePods(ctx context.Context, logger *slog.Logger, pods map[string]EnginePod, synchronized bool, deleted ...EnginePod) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if observer.synchronized != synchronized || synchronized && len(observer.pods) != len(pods) {
		logger.Info("Engine Pod discovery changed", "watchSynchronized", synchronized, "matches", len(pods))
	}
	if observer.synchronized != synchronized ||
		synchronized && !maps.EqualFunc(observer.pods, pods, EnginePod.samePeer) {
		observer.watchEpoch++
	}
	observer.synchronized = synchronized
	defer observer.signalLocked()
	if !synchronized {
		return
	}
	for _, pod := range pods {
		observer.recordTermination(pod)
	}
	for _, pod := range deleted {
		observer.recordTermination(pod)
	}
	if worker := observer.worker; worker != nil {
		current := pods[worker.pod.UID]
		if !worker.pod.samePeer(current) || worker.pod.ContainerID != current.ContainerID {
			observer.retireWorker()
		}
	}
	observer.pods = make(map[string]EnginePod, len(pods))
	for uid, pod := range pods {
		observer.pods[uid] = pod
	}
	if observer.worker != nil || len(pods) != 1 || ctx.Err() != nil {
		return
	}
	for _, pod := range pods {
		if pod.IP == "" || pod.terminatedContainers[0].ContainerID != "" {
			return
		}
		workerCtx, cancel := context.WithCancel(ctx)
		worker := &engineWorker{pod: pod, cancel: cancel}
		observer.worker = worker
		observer.workers.Go(func() { observer.observe(workerCtx, logger, worker) })
	}
}

func (observer *engineObserver) recordTermination(pod EnginePod) {
	for _, container := range pod.terminatedContainers {
		if container.ContainerID == "" || container.FinishedAt.IsZero() {
			continue
		}
		if observer.terminated == nil {
			observer.terminated = make(map[string]map[string]time.Time)
		}
		terminated := observer.terminated[pod.UID]
		if terminated == nil {
			terminated = make(map[string]time.Time)
			observer.terminated[pod.UID] = terminated
		}
		terminated[container.ContainerID] = container.FinishedAt
	}
}

func (observer *engineObserver) retireWorker() {
	if worker := observer.worker; worker != nil {
		worker.cancel()
		if worker.session != nil {
			observer.disconnect(worker)
		}
		observer.worker = nil
	}
}

func (observer *engineObserver) disconnect(worker *engineWorker) {
	observer.last = &EngineObservation{Pod: observer.pods[worker.pod.UID], Instance: worker.session.snapshot}
	worker.session = nil
}

func (observer *engineObserver) observe(ctx context.Context, logger *slog.Logger, worker *engineWorker) {
	for delay := 250 * time.Millisecond; ctx.Err() == nil; {
		connected := observer.observeOnce(ctx, logger, worker)
		if connected {
			delay = 250 * time.Millisecond
		}
		if !observer.wait(ctx, delay) {
			return
		}
		delay = min(delay*2, 15*time.Second)
	}
}

func (observer *engineObserver) observeOnce(ctx context.Context, logger *slog.Logger, worker *engineWorker) bool {
	observer.mu.Lock()
	authoritative, watchEpoch := observer.synchronized && len(observer.pods) == 1, observer.watchEpoch
	observer.mu.Unlock()
	if !authoritative {
		return false
	}
	client, credential, err := observer.newClient(worker.pod)
	if err != nil {
		return false
	}
	defer client.Close()
	attemptCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	snapshot, err := client.Probe(attemptCtx, credential)
	if err != nil {
		return false
	}
	session := &engineSession{
		ctx: attemptCtx, cancel: cancel, client: client, credential: credential,
		snapshot: snapshot, refresh: make(chan struct{}, 1),
	}
	observer.mu.Lock()
	if observer.worker != worker || observer.watchEpoch != watchEpoch || attemptCtx.Err() != nil {
		observer.mu.Unlock()
		return false
	}
	worker.session = session
	session.containerID = observer.bindContainer(worker.pod.ContainerID, snapshot.InstanceID)
	observer.recordInstance(worker.pod.UID, snapshot.InstanceID)
	observer.signalLocked()
	observer.mu.Unlock()

	publications := 0
	for _, row := range snapshot.Namespaces {
		if row.PublicationVersion != nil {
			publications++
		}
	}
	logger.Info("Engine Console connected", "pod", worker.pod.Name, "podUID", worker.pod.UID, "podIP", worker.pod.IP,
		"instanceID", snapshot.InstanceID, "compatibilityVersion", snapshot.ConsoleCompatibilityVersion, "publications", publications)
	defer func() {
		observer.mu.Lock()
		wasCurrent := observer.worker == worker && worker.session == session
		if wasCurrent {
			observer.disconnect(worker)
			observer.signalLocked()
		}
		observer.mu.Unlock()
		cancel()
		session.requests.Wait()
		logger.Info("Engine Console disconnected", "podUID", worker.pod.UID, "instanceID", snapshot.InstanceID)
	}()
	return consumeEngineActivity(session, snapshot.InstanceID, func() {
		observer.mu.Lock()
		defer observer.mu.Unlock()
		if observer.worker == worker && worker.session == session {
			session.streamConnected = true
			observer.signalLocked()
		}
	})
}

func (observer *engineObserver) recordInstance(podUID, instanceID string) {
	if observer.instances == nil {
		observer.instances = make(map[string]string)
	}
	observer.instances[podUID] = instanceID
}

// A new JVM can answer before a restarted container's status reaches the
// watch. In that window the old container ID cannot identify the new JVM.
func (observer *engineObserver) bindContainer(containerID, instanceID string) string {
	if containerID == "" {
		return ""
	}
	if previously := observer.bindings[containerID]; previously != "" && previously != instanceID {
		return ""
	}
	if observer.bindings == nil {
		observer.bindings = make(map[string]string)
	}
	observer.bindings[containerID] = instanceID
	return containerID
}

func consumeEngineActivity(session *engineSession, instanceID string, connected func()) bool {
	handshake := time.AfterFunc(15*time.Second, session.cancel)
	defer handshake.Stop()
	cursor, err := session.client.ActivityCursor(session.ctx, instanceID, session.credential)
	if err != nil {
		return false
	}
	stream, err := session.client.OpenActivity(session.ctx, instanceID, cursor, session.credential)
	if err != nil {
		return false
	}
	defer stream.Close()
	if _, err := stream.Next(); err != nil || !handshake.Stop() {
		return false
	}
	connected()
	for {
		if _, err := stream.Next(); err != nil {
			return true
		}
	}
}

func (observer *engineObserver) recoveryTarget() (EngineTarget, bool) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	target, eligible, _ := observer.targetLocked(false, "")
	return target, eligible && target.session.streamConnected
}

func (proxy *consoleProxy) newMountedClient(pod EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
	generation, err := os.Readlink(filepath.Join(engineTLSDirectory, "..data"))
	if err != nil || filepath.Base(generation) != generation || generation == "." || generation == ".." {
		return nil, nil, errors.New("invalid engine TLS Secret projection")
	}
	dir := filepath.Join(engineTLSDirectory, generation)
	certificate, certErr := readSmallFile(filepath.Join(dir, "tls.crt"))
	privateKey, keyErr := readSmallFile(filepath.Join(dir, "tls.key"))
	ca, caErr := readSmallFile(filepath.Join(dir, "ca.crt"))
	if certErr != nil || keyErr != nil || caErr != nil {
		return nil, nil, errors.New("engine TLS Secret projection is unavailable")
	}
	leaf, err := tls.X509KeyPair(certificate, privateKey)
	if err != nil {
		return nil, nil, errors.New("invalid engine TLS client key pair")
	}
	key, err := readSmallFile(engineConsoleKey)
	if err != nil || applicationclient.ValidateCredential(key) != nil {
		return nil, nil, errors.New("invalid engine Console API key projection")
	}
	address, err := applicationclient.NormalizeAddress("https://" + net.JoinHostPort(pod.IP, "8443"))
	if err != nil {
		return nil, nil, err
	}
	client, err := proxy.newClient(address, applicationclient.NetworkPolicy{
		ConnectTimeout: 5 * time.Second, ResponseHeaderTimeout: engineObservationTimeout, RequestTimeout: engineObservationTimeout,
		CABundlePEM: ca, CloudTLS: &applicationclient.CloudTLS{ServerName: engineServerName, Certificate: leaf},
	})
	return client, consoleKey(key), err
}

type consoleKey []byte

func (key consoleKey) Apply(request *http.Request) error {
	request.Header.Set(applicationclient.APIKeyHeader, string(key))
	return nil
}
