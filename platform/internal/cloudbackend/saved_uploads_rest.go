package cloudbackend

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/browserapi"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
)

const (
	savedUploadsPath        = createApplicationPath + "/{applicationId}/uploads"
	savedUploadItemPath     = savedUploadsPath + "/{traceId}"
	savedUploadRawPath      = savedUploadItemPath + "/raw"
	savedUploadAnalysisPath = savedUploadItemPath + "/analysis/{operation}"
)

func (backend *Backend) importSavedUpload(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	namespace := r.PathValue("applicationId")
	input, invalid := browserapi.ParseSavedUploadImport(r)
	if input.Save {
		result, err := backend.SaveUpload(r.Context(), state, caller, namespace, func() (savedUploadInput, error) {
			if invalid != nil {
				return savedUploadInput{}, invalid
			}
			if domain := input.Confirmation.Validate(namespace); domain != nil {
				return savedUploadInput{}, domain
			}
			return savedUploadInput{stream: input.Stream, confirmation: input.Confirmation}, nil
		})
		writeSavedUploadRESTResult(w, state.logger, result.Result(), err)
		return
	}
	result, err := state.PreviewSavedUpload(r.Context(), caller, namespace, func() (savedupload.Stream, error) {
		return input.Stream, uploadDomain(invalid)
	})
	writeSavedUploadRESTResult(w, state.logger, result, err)
}

func (backend *Backend) listSavedUploads(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	result, err := state.ListSavedUploads(r.Context(), caller, r.PathValue("applicationId"))
	writeSavedUploadRESTResult(w, state.logger, map[string][]savedupload.Entry{"uploads": result}, err)
}

func (backend *Backend) inspectSavedUpload(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	result, err := state.InspectSavedUpload(r.Context(), caller, r.PathValue("applicationId"), r.PathValue("traceId"))
	writeSavedUploadRESTResult(w, state.logger, result.Result(), err)
}

func (backend *Backend) downloadSavedUpload(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	file, entry, err := state.OpenSavedUpload(r.Context(), caller, r.PathValue("applicationId"), r.PathValue("traceId"))
	if err != nil {
		writeSavedUploadRESTError(w, state.logger, err)
		return
	}
	if domain := browserapi.ValidateSavedRawRequest(r); domain != nil {
		file.Close()
		writeSavedUploadRESTError(w, state.logger, domain)
		return
	}
	browserapi.StreamSavedRaw(w, r, file, entry.SizeBytes)
}

func (backend *Backend) deleteSavedUpload(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	if err := state.DeleteSavedUpload(r.Context(), caller, r.PathValue("applicationId"), r.PathValue("traceId")); err != nil {
		writeSavedUploadRESTError(w, state.logger, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (backend *Backend) savedUploadAnalysis(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	namespace, traceID := r.PathValue("applicationId"), r.PathValue("traceId")
	resolve, err := state.authorizeSavedUploadAnalysis(r.Context(), caller, namespace)
	if err != nil {
		writeSavedUploadRESTError(w, state.logger, err)
		return
	}
	browserapi.ServeSavedAnalysis(w, r, r.PathValue("operation"), traceID, state.savedAnalysis.queries,
		func(w http.ResponseWriter, _ *http.Request) (evidence.Reference, artifact.Handle, bool) {
			ref, handle, domain := resolve(traceID)
			if domain != nil {
				writeSavedUploadRESTError(w, state.logger, domain)
			}
			return ref, handle, domain == nil
		},
		func(w http.ResponseWriter, domain *consolecore.Error) {
			writeSavedUploadRESTError(w, state.logger, domain)
		})
}

func writeSavedUploadRESTResult(w http.ResponseWriter, logger *slog.Logger, result any, err error) {
	if err != nil {
		writeSavedUploadRESTError(w, logger, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeSavedUploadRESTError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var quota *manualUploadQuotaError
	var domain *consolecore.Error
	switch {
	case errors.As(err, &quota):
		writeJSON(w, http.StatusConflict, struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			*manualUploadQuotaError
		}{"manual_upload_quota_exceeded", quota.Error(), quota})
	case errors.Is(err, errManualUploadQuotaUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"code": string(consolecore.CodeLocalStorageUnavailable), "message": "The application's manual upload quota is unavailable.",
		})
	case errors.As(err, &domain):
		if cause := domain.Unwrap(); domain.Code == consolecore.CodeLocalStorageUnavailable && cause != nil {
			logger.Warn("Cloud saved upload storage unavailable", "error", cause)
		}
		var details *consolecore.Details
		if domain.Details != (consolecore.Details{}) {
			details = &domain.Details
		}
		writeJSON(w, savedUploadRESTStatus(domain), struct {
			Code    consolecore.Code     `json:"code"`
			Message string               `json:"message"`
			Details *consolecore.Details `json:"details,omitempty"`
		}{domain.Code, domain.Message, details})
	default:
		if !writeOperationError(w, logger, err) {
			writeApplicationError(w, logger, err)
		}
	}
}

func savedUploadRESTStatus(domain *consolecore.Error) int {
	switch domain.Code {
	case consolecore.CodeInvalidArgument, consolecore.CodeInvalidCursor:
		return http.StatusBadRequest
	case consolecore.CodeNotFound:
		return http.StatusNotFound
	case consolecore.CodeIncompatibleArtifact, consolecore.CodeArtifactAlreadyExists, consolecore.CodeArtifactExpired,
		consolecore.CodeStaleCursor, consolecore.CodeTargetChanged, consolecore.CodeArtifactInUse:
		return http.StatusConflict
	case consolecore.CodeInvalidArtifact:
		return http.StatusUnprocessableEntity
	case consolecore.CodeLimitExceeded:
		if domain.Details.LimitName == "traceImportBytes" {
			return http.StatusRequestEntityTooLarge
		}
		return http.StatusTooManyRequests
	case consolecore.CodeLocalStorageUnavailable, consolecore.CodeTargetUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
