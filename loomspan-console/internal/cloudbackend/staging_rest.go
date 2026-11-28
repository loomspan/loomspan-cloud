package cloudbackend

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/publicationpack"
)

const stageApplicationPath = createApplicationPath + "/{applicationId}/staging"

func (backend *Backend) stageApplication(writer http.ResponseWriter, request *http.Request) {
	state := backend.runtime.Load()
	if state == nil {
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
		return
	}
	caller, err := verifyRESTCaller(state.Verifier, request)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return
	}
	app, err := state.Applications.RequireApplication(request.Context(), caller, request.PathValue("applicationId"), ManagerPermission)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return
	}
	if app.State == ApplicationDeleting {
		writeApplicationDeleting(writer)
		return
	}
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/zip" {
		writeMessage(writer, http.StatusBadRequest, "Send the original ZIP as application/zip.")
		return
	}
	if request.ContentLength > publicationpack.MaxZIPBytes {
		writeStageTooLarge(writer)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, publicationpack.MaxZIPBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeStageTooLarge(writer)
		} else {
			writeMessage(writer, http.StatusBadRequest, "Could not read the ZIP body.")
		}
		return
	}
	result, err := state.staging.stage(request.Context(), app, caller, data)
	var preflight *publicationpack.PreflightError
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, result)
	case errors.As(err, &preflight):
		writeJSON(writer, http.StatusBadRequest, preflight)
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
	case errors.Is(err, errStageUnavailable):
		state.logger.Warn("Cloud staging unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not stage the ZIP. Retry the request.")
	case request.Context().Err() != nil:
		return
	default:
		writeApplicationError(writer, state.logger, err)
	}
}

func writeStageTooLarge(writer http.ResponseWriter) {
	writeMessage(writer, http.StatusRequestEntityTooLarge, "The ZIP exceeds 1,000,000 bytes.")
}

func writeApplicationDeleting(writer http.ResponseWriter) {
	writeJSON(writer, http.StatusConflict, struct {
		Reason  ApplicationState `json:"reason"`
		Message string           `json:"message"`
	}{ApplicationDeleting, "Application is deleting."})
}
