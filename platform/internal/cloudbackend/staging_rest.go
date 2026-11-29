package cloudbackend

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const stageApplicationPath = createApplicationPath + "/{applicationId}/staging"
const validateApplicationPath = createApplicationPath + "/{applicationId}/validate"

func (backend *Backend) validateApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	if app.State == ApplicationDeleting {
		writeApplicationDeleting(writer)
		return
	}
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		writeMessage(writer, http.StatusBadRequest, "Send the staged revision ID as application/json.")
		return
	}
	var body struct {
		StagedRevisionID string `json:"stagedRevisionId"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, publicationBodyLimit))
	if err := decoder.Decode(&body); err != nil || strings.TrimSpace(body.StagedRevisionID) == "" ||
		decoder.Decode(new(json.RawMessage)) != io.EOF {
		writeMessage(writer, http.StatusBadRequest, "Send one JSON object with a stagedRevisionId string.")
		return
	}
	result, err := state.staging.revalidate(request.Context(), app, caller, body.StagedRevisionID)
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, result)
	case errors.Is(err, sql.ErrNoRows):
		writeMessage(writer, http.StatusNotFound, "Staged revision not found.")
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
	case request.Context().Err() != nil:
		return
	case errors.Is(err, errValidationUnavailable):
		state.logger.Warn("Cloud staged revision lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not read the staged ZIP. Retry the request.")
	default:
		writeApplicationError(writer, state.logger, err)
	}
}

func (backend *Backend) stageApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, app, ok := backend.authorizeManager(writer, request)
	if !ok {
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
