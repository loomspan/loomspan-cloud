package cloudbackend

import (
	"context"
	"os"
	"slices"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

type catalogObservation struct {
	target EngineTarget
	epoch  uint64
	row    *applicationclient.NamespacePublication
}

func (backend *Backend) observeCatalogNamespace(ctx context.Context, namespace string) (catalogObservation, error) {
	observer := &backend.proxy.observer
	observer.mu.Lock()
	target, eligible, _ := observer.targetLocked(false, "")
	epoch := observer.watchEpoch
	connected := eligible && target.session.streamConnected
	observer.mu.Unlock()
	if !connected {
		return catalogObservation{}, ErrEngineObservationUnavailable
	}
	instance, err := backend.RefreshEngine(ctx, target.Identity)
	if err != nil {
		return catalogObservation{}, err
	}
	observed := catalogObservation{target: target, epoch: epoch, row: catalogNamespaceRow(instance, namespace)}
	if !backend.catalogObservationCurrent(ctx, namespace, observed) {
		return catalogObservation{}, ErrEngineObservationUnavailable
	}
	return observed, nil
}

func (observer *engineObserver) catalogConnectionCurrentLocked(target EngineTarget, epoch uint64) bool {
	current, eligible, _ := observer.targetLocked(false, "")
	return eligible && current.session == target.session && current.Identity == target.Identity &&
		current.session.streamConnected && observer.watchEpoch == epoch
}

func catalogNamespaceRow(instance applicationclient.Instance, namespace string) *applicationclient.NamespacePublication {
	index := slices.IndexFunc(instance.Namespaces, func(row applicationclient.NamespacePublication) bool {
		return row.Namespace == namespace
	})
	if index < 0 {
		return nil
	}
	row := instance.Namespaces[index]
	return &row
}

func sameCatalogVersion(first, second *string) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}

func sameCatalogRow(first, second *applicationclient.NamespacePublication) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return first.Namespace == second.Namespace && first.GenerationID == second.GenerationID &&
		sameCatalogVersion(first.PublicationVersion, second.PublicationVersion)
}

func (observed catalogObservation) matches(catalog applicationclient.NamespaceCatalog) bool {
	return observed.row != nil && catalog.Namespace == observed.row.Namespace &&
		catalog.InstanceID == observed.target.Identity.InstanceID && catalog.GenerationID == observed.row.GenerationID &&
		sameCatalogVersion(catalog.PublicationVersion, observed.row.PublicationVersion)
}

func (observer *engineObserver) catalogObservationCurrentLocked(ctx context.Context, namespace string, observed catalogObservation) bool {
	return ctx.Err() == nil && observer.catalogConnectionCurrentLocked(observed.target, observed.epoch) &&
		sameCatalogRow(observed.row, catalogNamespaceRow(observed.target.session.snapshot, namespace))
}

func (backend *Backend) catalogObservationCurrent(ctx context.Context, namespace string, observed catalogObservation) bool {
	observer := &backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	return observer.catalogObservationCurrentLocked(ctx, namespace, observed)
}

func (backend *Backend) readServingCatalog(ctx context.Context, store catalogStore, namespace string, observed catalogObservation) (applicationclient.NamespaceCatalog, error) {
	if cached, err := store.read(namespace); err == nil && observed.matches(cached) {
		if !backend.catalogObservationCurrent(ctx, namespace, observed) {
			return applicationclient.NamespaceCatalog{}, ErrEngineObservationUnavailable
		}
		return cached, nil
	}

	catalog, body, err := backend.fetchObservedCatalog(ctx, namespace, observed)
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	if !observed.matches(catalog) {
		return applicationclient.NamespaceCatalog{}, ErrEngineObservationUnavailable
	}
	prepared, err := store.prepare(body)
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	defer os.Remove(prepared)

	fresh, err := backend.RefreshEngine(ctx, observed.target.Identity)
	if err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	if !sameCatalogRow(observed.row, catalogNamespaceRow(fresh, namespace)) {
		return applicationclient.NamespaceCatalog{}, ErrEngineObservationUnavailable
	}
	observer := &backend.proxy.observer
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if !observer.catalogObservationCurrentLocked(ctx, namespace, observed) {
		return applicationclient.NamespaceCatalog{}, ErrEngineObservationUnavailable
	}
	if err := store.replace(namespace, prepared); err != nil {
		return applicationclient.NamespaceCatalog{}, err
	}
	return catalog, nil
}

func (backend *Backend) fetchObservedCatalog(ctx context.Context, namespace string, observed catalogObservation) (applicationclient.NamespaceCatalog, []byte, error) {
	observer := &backend.proxy.observer
	observer.mu.Lock()
	if !observer.catalogObservationCurrentLocked(ctx, namespace, observed) {
		observer.mu.Unlock()
		return applicationclient.NamespaceCatalog{}, nil, ErrEngineObservationUnavailable
	}
	session := observed.target.session
	session.requests.Add(1)
	observer.mu.Unlock()
	defer session.requests.Done()

	requestCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(session.ctx, cancel)
	defer func() { stop(); cancel() }()
	return session.client.NamespaceCatalog(requestCtx, session.credential, namespace)
}
