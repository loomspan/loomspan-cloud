package artifact

import (
	"context"
	"io"
	"os"
	"sync"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/diagnostics"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
)

// HardImportLimit bounds original trace files in both import workflows.
const HardImportLimit int64 = 4 << 30

func ImportLimitError(scope string, limit int64) *consolecore.Error {
	return consolecore.NewError(consolecore.CodeLimitExceeded,
		"The trace file exceeds the import limit.", scope,
		consolecore.Details{LimitName: "traceImportBytes", LimitValue: limit}, nil)
}

// Import admits one untrusted canonical NDJSON stream under the process-local
// imported-evidence owner. Identity and metadata come only from processor
// validation; declaredLength is used solely as an admission bound.
func (service *Service) Import(ctx context.Context, reader io.Reader, declaredLength int64) (resultArtifact AcquiredArtifact, resultDomain *consolecore.Error) {
	if ctx != nil {
		ctx = diagnostics.WithScope(diagnostics.Operation(ctx, "artifact.import"), "")
		defer func() {
			if resultDomain != nil {
				diagnostics.Report(ctx, diagnostics.Annotate(resultDomain, diagnostics.Facts{Expected: resultDomain.Code == consolecore.CodeInvalidArtifact || resultDomain.Code == consolecore.CodeIncompatibleArtifact}))
			}
		}()
	}
	if ctx == nil || reader == nil || declaredLength < -1 {
		return AcquiredArtifact{}, consolecore.NewError(consolecore.CodeInvalidArgument,
			"A valid trace stream is required.", service.importedOwner.ID(), consolecore.Details{}, nil)
	}
	if err := ctx.Err(); err != nil {
		return AcquiredArtifact{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The trace import was canceled.", service.importedOwner.ID(), consolecore.Details{}, err)
	}
	limit := service.effectiveImportLimit()
	if declaredLength > limit {
		return AcquiredArtifact{}, ImportLimitError(service.importedOwner.ID(), limit)
	}
	processor, ok := service.processor.(ImportProcessor)
	if !ok {
		return AcquiredArtifact{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The trace processor does not support imports.", service.importedOwner.ID(), consolecore.Details{}, nil)
	}
	preflight, domain := processor.PreflightImport(ctx, reader)
	if domain != nil {
		markImportError(domain)
		return AcquiredArtifact{}, domain
	}
	if err := ctx.Err(); err != nil {
		return AcquiredArtifact{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The trace import was canceled.", service.importedOwner.ID(), consolecore.Details{}, err)
	}

	service.mu.Lock()
	if service.closed {
		service.mu.Unlock()
		return AcquiredArtifact{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The Console is shutting down.", service.importedOwner.ID(), consolecore.Details{}, nil)
	}
	key := entryKey{owner: service.importedOwner, traceID: preflight.Header.TraceID}
	if _, exists := service.entries[key]; exists {
		service.mu.Unlock()
		return AcquiredArtifact{}, consolecore.NewError(consolecore.CodeArtifactAlreadyExists,
			"An imported trace with this identity is already installed.", service.importedOwner.ID(),
			consolecore.Details{}, nil)
	}
	handle, err := newHandle(service.entropy)
	if err != nil {
		service.mu.Unlock()
		return AcquiredArtifact{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The artifact handle could not be generated.", service.importedOwner.ID(), consolecore.Details{}, err)
	}
	acquireCtx, cancel := context.WithCancel(service.lifetime)
	acquireCtx = diagnostics.WithScope(diagnostics.Detach(acquireCtx, ctx, "artifact.import"), "")
	requestStop := context.AfterFunc(ctx, cancel)
	now := service.clock()
	entry := &entry{
		key: key, handle: handle, state: stateAcquiring,
		metadata:        TraceMetadata{TraceID: preflight.Header.TraceID, SessionID: preflight.Header.SessionID},
		acquisitionTime: now, acquireCtx: acquireCtx, acquireCancel: cancel, scopeStop: requestStop,
		acquireDone: make(chan struct{}), acquireFinished: make(chan struct{}), waiters: 1,
	}
	service.entries[key] = entry
	service.handles[handle] = entry
	service.mu.Unlock()
	defer close(entry.acquireFinished)

	return service.installImport(entry, preflight, declaredLength)
}

func (service *Service) installImport(entry *entry, preflight ImportPreflight, declaredLength int64) (AcquiredArtifact, *consolecore.Error) {
	stream := &readerInput{reader: preflight.Raw, declaredLength: declaredLength}
	metadata := TraceMetadata{TraceID: preflight.Header.TraceID, SessionID: preflight.Header.SessionID}
	installed, domain := service.installStream(entry, stream, metadata, service.effectiveImportLimit())
	if domain != nil {
		if entry.key.owner.Source() == evidence.SourceImported {
			markImportError(domain)
		}
		service.failAcquisition(entry, domain)
		return AcquiredArtifact{}, domain
	}
	service.publishAcquisitionSuccess(entry, installed)
	service.mu.Lock()
	result := entry.acquireResult
	service.mu.Unlock()
	result.artifact.Metadata = result.artifact.Metadata.Clone()
	return result.artifact, result.err
}

// ResolveSaved owns the authorized open file and selects its derived bundle.
func (service *Service) ResolveSaved(ctx context.Context, ref evidence.Reference, traceID string, raw io.ReadCloser, info os.FileInfo) (Handle, *consolecore.Error) {
	defer func() {
		if raw != nil {
			raw.Close()
		}
	}()
	if ctx == nil || !ref.Valid() || ref.Source != evidence.SourceSavedUpload || traceID == "" || raw == nil || info == nil {
		return "", consolecore.NewError(consolecore.CodeInvalidArgument, "A saved trace selection is required.", "", consolecore.Details{}, nil)
	}
	if err := ctx.Err(); err != nil {
		return "", consolecore.NewError(consolecore.CodeConsoleError, "Trace analysis was canceled.", "", consolecore.Details{}, err)
	}
	processor, ok := service.processor.(ImportProcessor)
	if !ok {
		return "", consolecore.NewError(consolecore.CodeConsoleError, "The trace processor does not support imports.", "", consolecore.Details{}, nil)
	}
	owner := evidence.SavedUpload(ref.SavedNamespace)
	service.mu.Lock()
	if service.closed {
		service.mu.Unlock()
		return "", consolecore.NewError(consolecore.CodeConsoleError, "The Console is shutting down.", "", consolecore.Details{}, nil)
	}
	for key, candidate := range service.entries {
		if key.owner != owner || key.traceID != traceID || candidate.savedFile == nil ||
			candidate.savedFile.Size() != info.Size() || !candidate.savedFile.ModTime().Equal(info.ModTime()) ||
			!os.SameFile(candidate.savedFile, info) {
			continue
		}
		switch candidate.state {
		case stateInstalled:
			expired, domain := service.expireOnAccessLocked(candidate)
			if domain != nil || !expired {
				service.mu.Unlock()
				return candidate.handle, domain
			}
		case stateAcquiring:
			if candidate.acquireCtx.Err() != nil {
				continue
			}
			candidate.waiters++
			service.mu.Unlock()
			raw.Close()
			raw = nil
			return service.awaitSaved(ctx, candidate)
		}
	}
	handle, err := newHandle(service.entropy)
	if err != nil {
		service.mu.Unlock()
		return "", consolecore.NewError(consolecore.CodeConsoleError, "The artifact handle could not be generated.", "", consolecore.Details{}, err)
	}
	acquireCtx, cancel := context.WithCancel(service.lifetime)
	acquireCtx = diagnostics.Detach(acquireCtx, ctx, "artifact.saved")
	key := entryKey{owner: owner, traceID: traceID, snapshot: handle}
	entry := &entry{
		key: key, handle: handle, state: stateAcquiring, savedFile: info, acquisitionTime: service.clock(),
		acquireCtx: acquireCtx, acquireCancel: cancel,
		acquireDone: make(chan struct{}), acquireFinished: make(chan struct{}), waiters: 1,
	}
	service.entries[key] = entry
	service.handles[handle] = entry
	go service.installSaved(entry, processor, raw, info.Size())
	raw = nil
	service.mu.Unlock()
	return service.awaitSaved(ctx, entry)
}

func (service *Service) awaitSaved(ctx context.Context, entry *entry) (Handle, *consolecore.Error) {
	select {
	case <-entry.acquireDone:
		service.mu.Lock()
		result := entry.acquireResult
		service.mu.Unlock()
		return result.artifact.Handle, result.err
	case <-ctx.Done():
		service.mu.Lock()
		entry.waiters--
		if entry.waiters == 0 && entry.state == stateAcquiring {
			entry.acquireCancel()
		}
		service.mu.Unlock()
		return "", consolecore.NewError(consolecore.CodeConsoleError, "Trace analysis was canceled.", "", consolecore.Details{}, ctx.Err())
	}
}

func (service *Service) installSaved(entry *entry, processor ImportProcessor, raw io.ReadCloser, size int64) {
	defer close(entry.acquireFinished)
	closeRaw := sync.OnceFunc(func() { _ = raw.Close() })
	defer closeRaw()
	stop := context.AfterFunc(entry.acquireCtx, closeRaw)
	defer stop()

	preflight, domain := processor.PreflightImport(entry.acquireCtx, struct{ io.Reader }{raw})
	if domain == nil && preflight.Header.TraceID != entry.key.traceID {
		domain = consolecore.NewError(consolecore.CodeInvalidArtifact, "The saved file has a different trace identity.", "", consolecore.Details{}, nil)
	}
	if domain != nil {
		service.failAcquisition(entry, domain)
		return
	}
	service.installImport(entry, preflight, size)
}

func (service *Service) effectiveImportLimit() int64 {
	if !service.capacity.unlimited && service.capacity.maxBytes > 0 && service.capacity.maxBytes < HardImportLimit {
		return service.capacity.maxBytes
	}
	return HardImportLimit
}

func (service *Service) ImportLimit() int64 { return service.effectiveImportLimit() }

func markImportError(domain *consolecore.Error) {
	if domain != nil && domain.Code == consolecore.CodeInvalidArtifact {
		available := false
		domain.Details.RawDownloadAvailable = &available
	}
}

type readerInput struct {
	reader         io.Reader
	declaredLength int64
}

func (stream *readerInput) Body() io.Reader       { return stream.reader }
func (stream *readerInput) DeclaredLength() int64 { return stream.declaredLength }
func (stream *readerInput) Close() error {
	if closer, ok := stream.reader.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}
