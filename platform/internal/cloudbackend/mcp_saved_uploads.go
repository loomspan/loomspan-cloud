package cloudbackend

import (
	"context"
	"errors"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/diagnostics"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

func (backend *Backend) addSavedUploadMCPTools(server *mcpadapter.CloudServer) {
	server.AddPersistentTraceTools(func(ctx context.Context) (mcpadapter.PersistentTraceOperations, mcpadapter.TraceAnalysisService) {
		admission := ctx.Value(cloudMCPContextKey{}).(cloudMCPAdmission)
		state, caller := admission.state, admission.caller
		return mcpadapter.PersistentTraceOperations{
			List: func(ctx context.Context, namespace string) ([]savedupload.Entry, error) {
				entries, err := state.ListSavedUploads(ctx, caller, namespace)
				return entries, savedUploadMCPError(state, mcpadapter.ListTracesToolName, err)
			},
			Resolve: func(ctx context.Context, namespace, uploadID string) (evidence.Reference, artifact.Handle, savedupload.Entry, error) {
				resolve, err := state.authorizeSavedUploadAnalysis(ctx, caller, namespace, state.SavedUploads.ResolveAnalysisByID)
				if err != nil {
					return evidence.Reference{}, "", savedupload.Entry{}, savedUploadMCPError(state, mcpadapter.GetTraceToolName, err)
				}
				ref, handle, entry, domain := resolve(uploadID)
				return ref, handle, entry, savedUploadMCPError(state, mcpadapter.GetTraceToolName, uploadDomain(domain))
			},
			OpenRaw: func(ctx context.Context, namespace, uploadID string) (traceanalysis.RawSnapshot, error) {
				snapshot, err := state.openSavedUploadRange(ctx, caller, namespace, uploadID)
				return snapshot, savedUploadMCPError(state, mcpadapter.ReadTraceArtifactToolName, err)
			},
			Preview: func(ctx context.Context, namespace string, read func() (savedupload.Stream, error)) (savedupload.PreviewResult, error) {
				preview, err := state.PreviewSavedUpload(ctx, caller, namespace, read)
				return preview, savedUploadMCPError(state, mcpadapter.ImportTraceToolName, err)
			},
			Save: func(ctx context.Context, namespace string, read func() (savedupload.Stream, savedupload.Confirmation, error)) (savedupload.Upload, error) {
				upload, err := backend.SaveUpload(ctx, state, caller, namespace, func() (savedUploadInput, error) {
					stream, confirmation, err := read()
					return savedUploadInput{stream: stream, confirmation: confirmation}, err
				})
				return upload, savedUploadMCPError(state, mcpadapter.ImportTraceToolName, err)
			},
			Delete: func(ctx context.Context, namespace, uploadID string) error {
				return savedUploadMCPError(state, mcpadapter.DeleteSavedUploadToolName, state.deleteSavedUpload(ctx, caller, namespace, uploadID, state.SavedUploads.DeleteByID))
			},
		}, state.savedAnalysis.queries
	})
}

func savedUploadMCPError(state *RuntimeState, tool string, err error) error {
	if err == nil {
		return nil
	}
	var quota *manualUploadQuotaError
	var domain *consolecore.Error
	switch {
	case errors.As(err, &quota):
		return mcpadapter.CloudToolError{Message: quota.Error(), Data: quota.rejection()}
	case errors.Is(err, errManualUploadQuotaUnavailable):
		return mcpadapter.CloudToolError{Message: manualUploadQuotaUnavailableMessage, Data: map[string]string{
			"code": string(consolecore.CodeLocalStorageUnavailable), "message": manualUploadQuotaUnavailableMessage,
		}}
	case errors.As(err, &domain):
		return domain
	case errors.Is(err, ErrApplicationNotFound), errors.Is(err, ErrApplicationForbidden):
		return diagnostics.Annotate(cloudMCPError(state, tool, err), diagnostics.Facts{Expected: true})
	default:
		return cloudMCPError(state, tool, err)
	}
}
