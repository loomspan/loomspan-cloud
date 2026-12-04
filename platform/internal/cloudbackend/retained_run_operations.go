package cloudbackend

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

type retainedRunView struct {
	ApplicationID string          `json:"applicationId"`
	SessionID     string          `json:"sessionId"`
	TraceID       string          `json:"traceId"`
	Source        evidence.Source `json:"source"`
	EntrySkill    string          `json:"entrySkill"`
	StartedAt     time.Time       `json:"startedAt"`
	ElapsedMillis float64         `json:"elapsedMillis"`
	Outcome       string          `json:"outcome"`
}

func (run retainedRun) view() retainedRunView {
	return retainedRunView{
		ApplicationID: run.namespace, SessionID: run.sessionID, TraceID: run.traceID, Source: evidence.SourceRetainedRun,
		EntrySkill: run.EntrySkill, StartedAt: run.StartedAt, ElapsedMillis: float64(run.Elapsed) / float64(time.Millisecond), Outcome: run.Outcome,
	}
}

type retainedRunList struct {
	Runs    []retainedRunView `json:"runs"`
	Loading bool              `json:"loading"`
}

type retainedAccess struct {
	app        Application
	index      *retainedRuns
	operations *ApplicationOperations
}

func (backend *Backend) authorizeRetained(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string) (retainedAccess, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return retainedAccess{}, err
	}
	if app.State == ApplicationDeleting {
		return retainedAccess{}, errApplicationDeleting
	}
	index := backend.proxy.retained.Load()
	if index == nil {
		return retainedAccess{}, retainedLookupError(retainedLoading)
	}
	return retainedAccess{app, index, state.Applications}, nil
}

func (access retainedAccess) snapshot(ctx context.Context) (retainedSnapshot, error) {
	return scopedApplicationRead(ctx, access.operations, access.app, access.index.snapshot(access.app.Namespace), nil)
}

func (access retainedAccess) list(ctx context.Context) (retainedRunList, error) {
	snapshot, err := access.snapshot(ctx)
	if err != nil {
		return retainedRunList{}, err
	}
	items := make([]retainedRunView, 0, len(snapshot.runs))
	for _, run := range snapshot.runs {
		items = append(items, run.view())
	}
	return retainedRunList{items, snapshot.loading}, nil
}

func (access retainedAccess) selectSession(ctx context.Context, id string) (retainedRun, error) {
	if !retainedUUID.MatchString(id) {
		return retainedRun{}, consolecore.NewError(consolecore.CodeInvalidArgument, "Supply a canonical root session ID.", "", consolecore.Details{}, nil)
	}
	run, status := access.index.lookup(access.app.Namespace, id)
	return scopedApplicationRead(ctx, access.operations, access.app, run, uploadDomain(retainedLookupError(status)))
}

func (access retainedAccess) selectTrace(ctx context.Context, id string) (retainedRun, error) {
	if !retainedUUID.MatchString(id) {
		return retainedRun{}, consolecore.NewError(consolecore.CodeInvalidArgument, "Supply a canonical retained trace ID.", "", consolecore.Details{}, nil)
	}
	run, status := access.index.lookupTrace(access.app.Namespace, id)
	return scopedApplicationRead(ctx, access.operations, access.app, run, uploadDomain(retainedLookupError(status)))
}

func retainedLookupError(status retainedLookupStatus) *consolecore.Error {
	switch status {
	case retainedLoading:
		return consolecore.NewError(consolecore.CodeRunHistoryLoading, "Run history is still loading. Try again shortly.", "", consolecore.Details{}, nil)
	case retainedAbsent:
		return consolecore.NewError(consolecore.CodeNotFound, "No retained trace found for this session.", "", consolecore.Details{}, nil)
	default:
		return nil
	}
}

func retainedOpenError(err error) *consolecore.Error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, os.ErrNotExist), errors.Is(err, errRetainedChanged), errors.Is(err, errRetainedNonCanonical):
		return consolecore.NewError(consolecore.CodeTraceNoLongerAvailable, "This trace is no longer available.", "", consolecore.Details{}, err)
	default:
		return consolecore.TraceUnreadable(err)
	}
}

func (access retainedAccess) reference(run retainedRun) evidence.Reference {
	return evidence.ForRetainedRun(evidence.RetainedSelection{
		Namespace: run.namespace, CreatedAt: access.app.CreatedAt, SessionID: run.sessionID, TraceID: run.traceID,
	})
}

func (access retainedAccess) resolve(ctx context.Context, state *RuntimeState, run retainedRun, explicit bool) (evidence.Reference, artifact.Handle, *consolecore.Error) {
	ref := access.reference(run)
	original, domain := access.index.openOriginal(run)
	if domain != nil {
		return ref, "", domain
	}
	if state.savedAnalysis.artifacts == nil {
		original.Close()
		return ref, "", retainedAnalysisUnavailable()
	}
	handle, domain := state.savedAnalysis.artifacts.ResolvePersistent(ctx, ref, artifact.PersistentOriginal{
		Raw: original, Info: original.info, TraceID: run.traceID, Explicit: explicit, Check: original.check,
		Boundaries: func(ctx context.Context) *consolecore.Error {
			_, eligibility, _, err := traceanalysis.ReadRetainedSummary(ctx, original, original.info.Size(), run.namespace, run.sessionID, run.traceID)
			if err != nil || eligibility != traceanalysis.RetainedEligible {
				return consolecore.TraceUnreadable(err)
			}
			return nil
		},
	})
	return ref, handle, domain
}

func retainedAnalysisUnavailable() *consolecore.Error {
	return consolecore.NewError(consolecore.CodeLocalStorageUnavailable, "Trace analysis is unavailable.", "", consolecore.Details{}, nil)
}

type retainedReader interface {
	io.ReadSeeker
	io.ReaderAt
}

type retainedOriginal struct {
	retainedReader
	file      *os.File
	info      os.FileInfo
	root      *os.Root
	app       *os.Root
	confirm   func() error
	closeOnce sync.Once
	closeErr  error
}

func (original *retainedOriginal) Close() error {
	original.closeOnce.Do(func() {
		original.closeErr = errors.Join(original.file.Close(), original.app.Close(), original.root.Close())
	})
	return original.closeErr
}

func (original *retainedOriginal) check() *consolecore.Error {
	if err := original.confirm(); err != nil {
		return retainedOpenError(err)
	}
	current, err := original.file.Stat()
	if err != nil {
		return consolecore.TraceUnreadable(err)
	}
	if !sameRetainedFile(original.info, current) {
		return consolecore.TraceUnreadable(nil)
	}
	return nil
}
