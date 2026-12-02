package cloudbackend

import (
	"context"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

func (backend *Backend) checkDocumentationConsole(ctx context.Context) error {
	observer := &backend.proxy.observer
	observer.mu.Lock()
	target, eligible, _ := observer.targetLocked(false, "")
	epoch := observer.watchEpoch
	connected := eligible && target.session.streamConnected
	observer.mu.Unlock()
	if !connected {
		return ErrEngineObservationUnavailable
	}
	if _, err := backend.RefreshEngine(ctx, target.Identity); err != nil {
		return err
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	current, eligible, _ := observer.targetLocked(false, "")
	if ctx.Err() != nil || !eligible || current.session != target.session ||
		!current.session.streamConnected || observer.watchEpoch != epoch {
		return ErrEngineObservationUnavailable
	}
	return nil
}

func (backend *Backend) readServingCatalog(ctx context.Context, namespace string) (applicationclient.NamespaceCatalog, error) {
	observer := &backend.proxy.observer
	observer.mu.Lock()
	target, eligible, _ := observer.targetLocked(false, "")
	if !eligible || !target.session.streamConnected {
		observer.mu.Unlock()
		return applicationclient.NamespaceCatalog{}, ErrEngineObservationUnavailable
	}
	session := target.session
	session.requests.Add(1)
	observer.mu.Unlock()
	defer session.requests.Done()

	requestCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(session.ctx, cancel)
	defer func() { stop(); cancel() }()
	return session.client.NamespaceCatalog(requestCtx, session.credential, namespace)
}
