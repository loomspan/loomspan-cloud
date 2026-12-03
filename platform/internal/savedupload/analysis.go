package savedupload

import (
	"context"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
)

func (store *Store) ResolveAnalysis(ctx context.Context, artifacts *artifact.Service, namespace, traceID string) (evidence.Reference, artifact.Handle, *consolecore.Error) {
	if artifacts == nil {
		return evidence.Reference{}, "", consolecore.NewError(consolecore.CodeLocalStorageUnavailable,
			"The saved trace analysis cache is unavailable.", "", consolecore.Details{}, nil)
	}
	file, info, domain := store.openSnapshot(namespace, traceID)
	if domain != nil {
		return evidence.Reference{}, "", domain
	}
	ref := evidence.ForSavedUpload(namespace)
	handle, domain := artifacts.ResolveSaved(ctx, ref, traceID, file, info)
	return ref, handle, domain
}
