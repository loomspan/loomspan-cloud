package savedupload

import (
	"context"
	"io"
	"os"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

func (store *Store) ResolveAnalysis(ctx context.Context, artifacts *artifact.Service, namespace, traceID string) (evidence.Reference, artifact.Handle, Entry, *consolecore.Error) {
	if artifacts == nil {
		return unavailableAnalysisCache()
	}
	file, info, domain := store.openSnapshot(namespace, traceID)
	if domain != nil {
		return evidence.Reference{}, "", Entry{}, domain
	}
	return resolveAnalysis(ctx, artifacts, namespace, traceID, file, info)
}

func (store *Store) ResolveAnalysisByID(ctx context.Context, artifacts *artifact.Service, namespace, uploadID string) (evidence.Reference, artifact.Handle, Entry, *consolecore.Error) {
	if artifacts == nil {
		return unavailableAnalysisCache()
	}
	file, info, domain := store.openSnapshotByID(namespace, uploadID)
	if domain != nil {
		return evidence.Reference{}, "", Entry{}, domain
	}
	identity, domain := traceanalysis.ReadSavedIdentity(file)
	if domain != nil {
		file.Close()
		return evidence.Reference{}, "", Entry{}, domain
	}
	if IDForTrace(identity.TraceID) != uploadID {
		file.Close()
		return evidence.Reference{}, "", Entry{}, storageError(namespace, errUnsafeStorage)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		file.Close()
		return evidence.Reference{}, "", Entry{}, storageError(namespace, err)
	}
	return resolveAnalysis(ctx, artifacts, namespace, identity.TraceID, file, info)
}

func resolveAnalysis(ctx context.Context, artifacts *artifact.Service, namespace, traceID string, file *os.File, info os.FileInfo) (evidence.Reference, artifact.Handle, Entry, *consolecore.Error) {
	ref := evidence.ForSavedUpload(namespace)
	handle, domain := artifacts.ResolveSaved(ctx, ref, traceID, file, info)
	return ref, handle, entryFromInfo(namespace, traceID, info), domain
}

func unavailableAnalysisCache() (evidence.Reference, artifact.Handle, Entry, *consolecore.Error) {
	return evidence.Reference{}, "", Entry{}, consolecore.NewError(consolecore.CodeLocalStorageUnavailable,
		"The saved trace analysis cache is unavailable.", "", consolecore.Details{}, nil)
}
