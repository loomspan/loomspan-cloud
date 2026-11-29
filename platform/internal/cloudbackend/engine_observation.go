package cloudbackend

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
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
	engineTLSDirectory = "/etc/loomspan/engine-tls"
	engineConsoleKey   = "/etc/loomspan/console/api-key"
	engineServerName   = "execution-engine.loomspan-engine.svc"
)

type engineWorker struct {
	pod     EnginePod
	cancel  context.CancelFunc
	session *engineSession
}

type engineSession struct {
	ctx        context.Context
	cancel     context.CancelFunc
	client     *applicationclient.Client
	credential applicationclient.Credential
	snapshot   applicationclient.Instance
	refresh    chan struct{}
	requests   sync.WaitGroup
}

type engineClientFactory func(EnginePod) (*applicationclient.Client, applicationclient.Credential, error)

type engineObserver struct {
	source    podSource
	newClient engineClientFactory
	wait      func(context.Context, time.Duration) bool

	mu           sync.Mutex
	synchronized bool
	pods         map[string]EnginePod
	worker       *engineWorker
	last         *EngineObservation
	workers      sync.WaitGroup
}

type EngineIdentity struct {
	PodUID     string
	InstanceID string
}

// EngineTarget captures one dispatch decision. Its client does not inherit the
// observation context, so a subsequent watch or stream failure cannot cancel
// a request the caller has already admitted.
type EngineTarget struct {
	Identity   EngineIdentity
	Pod        EnginePod
	Client     *applicationclient.Client
	Credential applicationclient.Credential
	session    *engineSession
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
	instance, err := backend.RefreshEngine(ctx, target.Identity)
	if err != nil {
		return nil
	}
	current, eligible, _ := backend.publicationTarget()
	if !eligible || current.Identity != target.Identity {
		return nil
	}
	for _, row := range instance.Namespaces {
		if row.Namespace == namespace {
			return &row
		}
	}
	return nil
}

func (observer *engineObserver) target(invoke bool, namespace string) (target EngineTarget, admitted, shuttingDown bool) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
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
		Pod:      pod, Client: session.client, Credential: session.credential, session: session,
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
		session.cancel()
		return applicationclient.Instance{}, ErrEngineObservationUnavailable
	}
	session.snapshot = instance
	return cloneInstance(instance), nil
}

func (observer *engineObserver) run(ctx context.Context, logger *slog.Logger) {
	observer.source(ctx, logger, func(pods map[string]EnginePod, synchronized bool) {
		observer.updatePods(ctx, logger, pods, synchronized)
	})
	observer.mu.Lock()
	observer.synchronized = false
	observer.retireWorker()
	observer.mu.Unlock()
	observer.workers.Wait()
}

func (observer *engineObserver) updatePods(ctx context.Context, logger *slog.Logger, pods map[string]EnginePod, synchronized bool) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if observer.synchronized != synchronized || synchronized && len(observer.pods) != len(pods) {
		logger.Info("Engine Pod discovery changed", "watchSynchronized", synchronized, "matches", len(pods))
	}
	observer.synchronized = synchronized
	if !synchronized {
		return
	}
	if worker := observer.worker; worker != nil && !worker.pod.samePeer(pods[worker.pod.UID]) {
		observer.retireWorker()
	}
	observer.pods = make(map[string]EnginePod, len(pods))
	for uid, pod := range pods {
		observer.pods[uid] = pod
	}
	if observer.worker != nil || len(pods) != 1 || ctx.Err() != nil {
		return
	}
	for _, pod := range pods {
		if pod.IP == "" {
			return
		}
		workerCtx, cancel := context.WithCancel(ctx)
		worker := &engineWorker{pod: pod, cancel: cancel}
		observer.worker = worker
		observer.workers.Go(func() { observer.observe(workerCtx, logger, worker) })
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
	if observer.worker != worker || attemptCtx.Err() != nil {
		observer.mu.Unlock()
		return false
	}
	worker.session = session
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
		}
		observer.mu.Unlock()
		cancel()
		session.requests.Wait()
		logger.Info("Engine Console disconnected", "podUID", worker.pod.UID, "instanceID", snapshot.InstanceID)
	}()
	return consumeEngineActivity(session, snapshot.InstanceID)
}

func consumeEngineActivity(session *engineSession, instanceID string) bool {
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
	for {
		if _, err := stream.Next(); err != nil {
			return true
		}
	}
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
		ConnectTimeout: 5 * time.Second, ResponseHeaderTimeout: 10 * time.Second, RequestTimeout: 10 * time.Second,
		CABundlePEM: ca, CloudTLS: &applicationclient.CloudTLS{ServerName: engineServerName, Certificate: leaf},
	})
	return client, consoleKey(key), err
}

type consoleKey []byte

func (key consoleKey) Apply(request *http.Request) error {
	request.Header.Set(applicationclient.APIKeyHeader, string(key))
	return nil
}
