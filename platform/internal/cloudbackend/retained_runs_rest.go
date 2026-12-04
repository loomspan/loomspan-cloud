package cloudbackend

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/browserapi"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

const (
	retainedRunsPath        = createApplicationPath + "/{applicationId}/runs"
	retainedRunPath         = retainedRunsPath + "/{sessionId}"
	retainedRunRawPath      = retainedRunPath + "/raw"
	retainedRunAnalysisPath = retainedRunPath + "/analysis/{operation}"
	retainedCopyBufferSize  = 64 * 1024
)

func (backend *Backend) retainedRESTAccess(w http.ResponseWriter, r *http.Request) (*RuntimeState, retainedAccess, bool) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return nil, retainedAccess{}, false
	}
	access, err := backend.authorizeRetained(r.Context(), state, caller, r.PathValue("applicationId"))
	if err != nil {
		writeRetainedRESTError(w, state.logger, err)
	}
	return state, access, err == nil
}

func (backend *Backend) listRetainedRuns(w http.ResponseWriter, r *http.Request) {
	state, access, ok := backend.retainedRESTAccess(w, r)
	if ok {
		list, err := access.list(r.Context())
		if err != nil {
			writeRetainedRESTError(w, state.logger, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

func (backend *Backend) inspectRetainedRun(w http.ResponseWriter, r *http.Request) {
	state, access, ok := backend.retainedRESTAccess(w, r)
	if !ok {
		return
	}
	run, err := access.selectSession(r.Context(), r.PathValue("sessionId"))
	if err != nil {
		writeRetainedRESTError(w, state.logger, err)
		return
	}
	ref, handle, domain := access.resolve(r.Context(), state, run, true)
	if domain != nil {
		writeRetainedRESTError(w, state.logger, domain)
		return
	}
	summary, domain := state.savedAnalysis.queries.GetSummary(r.Context(), ref, traceanalysis.SummaryRequest{Handle: handle})
	if domain != nil {
		writeRetainedRESTError(w, state.logger, domain)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		retainedRunView
		Summary any `json:"summary"`
	}{run.view(), browserapi.ProjectTraceSummary(ref, summary)})
}

func (backend *Backend) retainedRunAnalysis(w http.ResponseWriter, r *http.Request) {
	state, access, ok := backend.retainedRESTAccess(w, r)
	if !ok {
		return
	}
	run, err := access.selectSession(r.Context(), r.PathValue("sessionId"))
	if err != nil {
		writeRetainedRESTError(w, state.logger, err)
		return
	}
	if state.savedAnalysis.queries == nil {
		writeRetainedRESTError(w, state.logger, retainedAnalysisUnavailable())
		return
	}
	browserapi.ServePersistentAnalysis(w, r, r.PathValue("operation"), state.savedAnalysis.queries, evidence.SourceRetainedRun,
		func(w http.ResponseWriter, _ *http.Request, traceID string) (evidence.Reference, artifact.Handle, bool) {
			if traceID != "" && traceID != run.traceID {
				writeRetainedRESTError(w, state.logger, consolecore.NewError(consolecore.CodeInvalidArgument,
					"Select the trace identified by the request path.", "", consolecore.Details{}, nil))
				return evidence.Reference{}, "", false
			}
			ref, handle, domain := access.resolve(r.Context(), state, run, false)
			if domain != nil {
				writeRetainedRESTError(w, state.logger, domain)
			}
			return ref, handle, domain == nil
		},
		func(w http.ResponseWriter, domain *consolecore.Error) {
			writeRetainedRESTError(w, state.logger, domain)
		})
}

func (backend *Backend) downloadRetainedRun(w http.ResponseWriter, r *http.Request) {
	state, access, ok := backend.retainedRESTAccess(w, r)
	if !ok {
		return
	}
	if domain := browserapi.ValidateOriginalRequest(r); domain != nil {
		writeRetainedRESTError(w, state.logger, domain)
		return
	}
	run, err := access.selectSession(r.Context(), r.PathValue("sessionId"))
	if err != nil {
		writeRetainedRESTError(w, state.logger, err)
		return
	}
	original, domain := access.index.openOriginal(run)
	if domain != nil {
		writeRetainedRESTError(w, state.logger, domain)
		return
	}
	defer original.Close()
	stop := context.AfterFunc(r.Context(), func() { _ = original.Close() })
	defer stop()

	work := state.savedAnalysis.workspace
	if work == nil {
		writeRetainedRESTError(w, state.logger, retainedSpoolError(nil))
		return
	}
	if err := work.Check(); err != nil {
		writeRetainedRESTError(w, state.logger, retainedSpoolError(err))
		return
	}
	spool, err := os.CreateTemp(work.Transient, "retained-original-*")
	if err != nil {
		writeRetainedRESTError(w, state.logger, retainedSpoolError(err))
		return
	}
	defer func() {
		spool.Close()
		os.Remove(spool.Name())
	}()
	size := original.info.Size()
	domain = prepareRetainedCopy(r.Context(), original, spool, size, original.check)
	stop()
	original.Close()
	if r.Context().Err() != nil {
		return
	}
	if domain != nil {
		writeRetainedRESTError(w, state.logger, domain)
		return
	}
	browserapi.StreamOriginal(w, r, spool, size)
}

type retainedSpool interface {
	io.WriteSeeker
	Sync() error
}

func prepareRetainedCopy(ctx context.Context, original io.Reader, spool retainedSpool, size int64, check func() *consolecore.Error) *consolecore.Error {
	buffer := make([]byte, retainedCopyBufferSize)
	for remaining := size; remaining > 0; {
		if ctx.Err() != nil {
			return nil
		}
		n, err := original.Read(buffer[:min(int64(len(buffer)), remaining)])
		remaining -= int64(n)
		if err != nil && !(errors.Is(err, io.EOF) && remaining == 0) {
			return consolecore.TraceUnreadable(err)
		}
		if n == 0 {
			return consolecore.TraceUnreadable(io.ErrNoProgress)
		}
		written, err := spool.Write(buffer[:n])
		if err != nil || written != n {
			return retainedSpoolError(errors.Join(io.ErrShortWrite, err))
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	if err := spool.Sync(); err != nil {
		return retainedSpoolError(err)
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return retainedSpoolError(err)
	}
	return check()
}

func retainedSpoolError(err error) *consolecore.Error {
	return consolecore.NewError(consolecore.CodeLocalStorageUnavailable, "Trace download is temporarily unavailable.", "", consolecore.Details{}, err)
}

func writeRetainedRESTError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var domain *consolecore.Error
	if !errors.As(err, &domain) {
		if !writeOperationError(w, logger, err) {
			writeApplicationError(w, logger, err)
		}
		return
	}
	status := savedUploadRESTStatus(domain)
	switch domain.Code {
	case consolecore.CodeRunHistoryLoading:
		status = http.StatusServiceUnavailable
	case consolecore.CodeTraceNoLongerAvailable:
		status = http.StatusNotFound
	case consolecore.CodeTraceUnreadable:
		status = http.StatusUnprocessableEntity
	}
	var details *consolecore.Details
	if domain.Details != (consolecore.Details{}) {
		details = &domain.Details
	}
	writeJSON(w, status, struct {
		Code    consolecore.Code     `json:"code"`
		Message string               `json:"message"`
		Details *consolecore.Details `json:"details,omitempty"`
	}{domain.Code, domain.Message, details})
}
