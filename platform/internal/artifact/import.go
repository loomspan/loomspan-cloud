package artifact

import (
	"context"
	"crypto/sha256"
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

	return service.installImport(entry, preflight, declaredLength, nil)
}

func (service *Service) installImport(entry *entry, preflight ImportPreflight, declaredLength int64, verify func(TraceMetadata) *consolecore.Error) (AcquiredArtifact, *consolecore.Error) {
	stream := &readerInput{reader: preflight.Raw, declaredLength: declaredLength}
	metadata := TraceMetadata{TraceID: preflight.Header.TraceID, SessionID: preflight.Header.SessionID}
	installed, domain := service.installStream(entry, stream, metadata, service.effectiveImportLimit(), verify)
	if domain != nil {
		if entry.key.owner.Source() == evidence.SourceRetainedRun {
			domain = retainedAnalysisError(entry.acquireCtx, domain)
		} else if entry.key.owner.Source() == evidence.SourceImported {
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

// PersistentOriginal is an already authorized original and its observed file
// snapshot. Retained originals provide boundary and post-read snapshot checks.
type PersistentOriginal struct {
	Raw        io.ReadCloser
	Info       os.FileInfo
	TraceID    string
	Explicit   bool
	Boundaries func(context.Context) *consolecore.Error
	Check      func() *consolecore.Error
}

// ResolvePersistent owns the authorized open file and selects its derived bundle.
func (service *Service) ResolvePersistent(ctx context.Context, ref evidence.Reference, original PersistentOriginal) (Handle, *consolecore.Error) {
	defer func() {
		if original.Raw != nil {
			original.Raw.Close()
		}
	}()
	if ctx == nil || !ref.Valid() || !ref.Source.Persistent() || original.TraceID == "" || original.Raw == nil || original.Info == nil {
		return "", consolecore.NewError(consolecore.CodeInvalidArgument, "A persistent trace selection is required.", "", consolecore.Details{}, nil)
	}
	retained := ref.Source == evidence.SourceRetainedRun
	original.Explicit = retained && original.Explicit
	if retained && (original.TraceID != ref.Retained.TraceID || original.Boundaries == nil || original.Check == nil) {
		return "", consolecore.NewError(consolecore.CodeInvalidArgument, "A retained trace snapshot is required.", "", consolecore.Details{}, nil)
	}
	processor, ok := service.processor.(ImportProcessor)
	if !ok {
		return "", consolecore.NewError(consolecore.CodeConsoleError, "The trace processor does not support imports.", "", consolecore.Details{}, nil)
	}

	owner := ref.PersistentOwner()
	var digest *[sha256.Size]byte
	for {
		if err := ctx.Err(); err != nil {
			return "", consolecore.NewError(consolecore.CodeConsoleError, "Trace analysis was canceled.", "", consolecore.Details{}, err)
		}
		service.mu.Lock()
		if service.closed {
			service.mu.Unlock()
			return "", consolecore.NewError(consolecore.CodeConsoleError, "The Console is shutting down.", "", consolecore.Details{}, nil)
		}
		candidate, domain := service.persistentCandidateLocked(owner, original)
		if domain != nil {
			service.mu.Unlock()
			return "", domain
		}
		if candidate == nil {
			handle, domain := service.startPersistentLocked(ctx, owner, ref, processor, original)
			if domain != nil {
				service.mu.Unlock()
				return "", domain
			}
			original.Raw = nil
			service.mu.Unlock()
			return service.awaitPersistent(ctx, handle)
		}
		if candidate.state == stateAcquiring {
			candidate.waiters++
			service.mu.Unlock()
			if !original.Explicit {
				original.Raw.Close()
				original.Raw = nil
			}
			handle, domain := service.awaitPersistent(ctx, candidate)
			if !original.Explicit || domain != nil {
				return handle, domain
			}
			continue
		}
		if !original.Explicit || digest != nil && *digest == candidate.originalDigest {
			handle := candidate.handle
			service.mu.Unlock()
			if retained {
				if domain := original.Check(); domain != nil {
					service.invalidatePersistent(candidate)
					return "", domain
				}
			}
			return handle, nil
		}
		service.mu.Unlock()
		if digest == nil {
			value, domain := digestPersistent(ctx, original)
			if domain != nil {
				if ctx.Err() == nil {
					service.invalidatePersistent(candidate)
				}
				return "", domain
			}
			digest = &value
			continue
		}
		service.invalidatePersistent(candidate)
	}
}

func (service *Service) persistentCandidateLocked(owner evidence.Owner, original PersistentOriginal) (*entry, *consolecore.Error) {
	for key, candidate := range service.entries {
		info := candidate.originalFile
		if key.owner != owner || key.traceID != original.TraceID || info == nil ||
			info.Size() != original.Info.Size() || !info.ModTime().Equal(original.Info.ModTime()) || !os.SameFile(info, original.Info) {
			continue
		}
		switch candidate.state {
		case stateInstalled:
			expired, domain := service.expireOnAccessLocked(candidate)
			if domain != nil || !expired {
				return candidate, domain
			}
		case stateAcquiring:
			if candidate.acquireCtx.Err() == nil {
				return candidate, nil
			}
		}
	}
	return nil, nil
}

func (service *Service) startPersistentLocked(ctx context.Context, owner evidence.Owner, ref evidence.Reference, processor ImportProcessor, original PersistentOriginal) (*entry, *consolecore.Error) {
	handle, err := newHandle(service.entropy)
	if err != nil {
		return nil, consolecore.NewError(consolecore.CodeConsoleError, "The artifact handle could not be generated.", "", consolecore.Details{}, err)
	}
	acquireCtx, cancel := context.WithCancel(service.lifetime)
	acquireCtx = diagnostics.Detach(acquireCtx, ctx, "artifact.persistent")
	key := entryKey{owner: owner, traceID: original.TraceID, snapshot: handle}
	entry := &entry{
		key: key, handle: handle, state: stateAcquiring, originalFile: original.Info, acquisitionTime: service.clock(),
		acquireCtx: acquireCtx, acquireCancel: cancel,
		acquireDone: make(chan struct{}), acquireFinished: make(chan struct{}), waiters: 1,
	}
	service.entries[key] = entry
	service.handles[handle] = entry
	go service.installPersistent(entry, ref, processor, original)
	return entry, nil
}

func (service *Service) invalidatePersistent(candidate *entry) {
	service.mu.Lock()
	defer service.mu.Unlock()
	if candidate.state != stateInstalled {
		return
	}
	if candidate.pinCount > 0 {
		candidate.state = stateDeferredRemoval
		service.rescheduleIdleTimerLocked()
	} else {
		_ = service.removeEntryLocked(candidate)
	}
}

func digestPersistent(ctx context.Context, original PersistentOriginal) ([sha256.Size]byte, *consolecore.Error) {
	var digest [sha256.Size]byte
	reader, ok := original.Raw.(io.ReadSeeker)
	if !ok {
		return digest, consolecore.TraceUnreadable(nil)
	}
	stop := context.AfterFunc(ctx, func() { _ = original.Raw.Close() })
	defer stop()
	hash := sha256.New()
	n, err := io.CopyBuffer(hash, &cancelableReader{ctx: ctx, r: reader}, make([]byte, streamBufferSize))
	if ctx.Err() != nil {
		return digest, consolecore.NewError(consolecore.CodeConsoleError, "Trace analysis was canceled.", "", consolecore.Details{}, ctx.Err())
	}
	if err != nil || n != original.Info.Size() {
		return digest, consolecore.TraceUnreadable(err)
	}
	if _, err := reader.Seek(0, io.SeekStart); err != nil {
		return digest, consolecore.TraceUnreadable(err)
	}
	if domain := original.Check(); domain != nil {
		return digest, domain
	}
	copy(digest[:], hash.Sum(nil))
	return digest, nil
}

func (service *Service) awaitPersistent(ctx context.Context, entry *entry) (Handle, *consolecore.Error) {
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

func (service *Service) installPersistent(entry *entry, ref evidence.Reference, processor ImportProcessor, original PersistentOriginal) {
	defer close(entry.acquireFinished)
	closeRaw := sync.OnceFunc(func() { _ = original.Raw.Close() })
	defer closeRaw()
	stop := context.AfterFunc(entry.acquireCtx, closeRaw)
	defer stop()

	retained := ref.Source == evidence.SourceRetainedRun
	raw := io.Reader(struct{ io.Reader }{original.Raw})
	var verify func(TraceMetadata) *consolecore.Error
	if retained {
		if domain := original.Boundaries(entry.acquireCtx); domain != nil {
			service.failAcquisition(entry, retainedAnalysisError(entry.acquireCtx, domain))
			return
		}
		hash := sha256.New()
		raw = io.TeeReader(raw, hash)
		verify = func(metadata TraceMetadata) *consolecore.Error {
			if metadata.TraceID != ref.Retained.TraceID || metadata.SessionID != ref.Retained.SessionID ||
				metadata.EntryNamespace != ref.Retained.Namespace {
				return consolecore.TraceUnreadable(nil)
			}
			if domain := original.Check(); domain != nil {
				return domain
			}
			copy(entry.originalDigest[:], hash.Sum(nil))
			return nil
		}
	}
	preflight, domain := processor.PreflightImport(entry.acquireCtx, raw)
	if domain == nil && (preflight.Header.TraceID != entry.key.traceID || retained && preflight.Header.SessionID != ref.Retained.SessionID) {
		domain = consolecore.NewError(consolecore.CodeInvalidArtifact, "The original file has a different trace identity.", "", consolecore.Details{}, nil)
	}
	if domain != nil {
		if retained {
			domain = retainedAnalysisError(entry.acquireCtx, domain)
		}
		service.failAcquisition(entry, domain)
		return
	}
	service.installImport(entry, preflight, original.Info.Size(), verify)
}

func retainedAnalysisError(ctx context.Context, domain *consolecore.Error) *consolecore.Error {
	if ctx.Err() != nil {
		return consolecore.NewError(consolecore.CodeConsoleError, "Trace analysis was canceled.", "", consolecore.Details{}, ctx.Err())
	}
	switch domain.Code {
	case consolecore.CodeInvalidArtifact, consolecore.CodeIncompatibleArtifact, consolecore.CodeTargetUnavailable:
		return consolecore.TraceUnreadable(domain)
	default:
		return domain
	}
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
