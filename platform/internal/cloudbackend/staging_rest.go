package cloudbackend

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const stageApplicationPath = createApplicationPath + "/{applicationId}/staging"
const validateApplicationPath = createApplicationPath + "/{applicationId}/validate"

func (backend *Backend) validateApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	result, err := state.Validate(request.Context(), caller, request.PathValue("applicationId"), func() (string, error) {
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" {
			return "", invalidApplicationInput("Send the staged revision ID as application/json.")
		}
		var body struct {
			StagedRevisionID string `json:"stagedRevisionId"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, publicationBodyLimit))
		if err := decoder.Decode(&body); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
			return "", invalidApplicationInput("Send one JSON object with a stagedRevisionId string.")
		}
		return body.StagedRevisionID, nil
	})
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, result)
	case errors.Is(err, sql.ErrNoRows):
		writeMessage(writer, http.StatusNotFound, "Staged revision not found.")
	case writeOperationError(writer, state.logger, err):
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
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	result, err := state.Stage(request.Context(), caller, request.PathValue("applicationId"), func() ([]byte, error) {
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/zip" {
			return nil, invalidApplicationInput("Send the original ZIP as application/zip.")
		}
		if request.ContentLength > publicationpack.MaxZIPBytes {
			return nil, errStageTooLarge
		}
		data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, publicationpack.MaxZIPBytes))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				return nil, errStageTooLarge
			}
			return nil, invalidApplicationInput("Could not read the ZIP body.")
		}
		return data, nil
	})
	writeStageResponse(writer, request, state, result, err)
}

func writeStageResponse(writer http.ResponseWriter, request *http.Request, state *RuntimeState, result stageResult, err error) {
	var preflight *publicationpack.PreflightError
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, result)
	case errors.As(err, &preflight):
		writeJSON(writer, http.StatusBadRequest, preflight)
	case writeOperationError(writer, state.logger, err):
	case errors.Is(err, errStageUnavailable):
		state.logger.Warn("Cloud staging unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not stage the ZIP. Retry the request.")
	case request.Context().Err() != nil:
		return
	default:
		writeApplicationError(writer, state.logger, err)
	}
}

var errStageTooLarge = restInputError{http.StatusRequestEntityTooLarge, "The ZIP exceeds 1,000,000 bytes."}

func writeApplicationDeleting(writer http.ResponseWriter) {
	writeJSON(writer, http.StatusConflict, struct {
		Reason  ApplicationState `json:"reason"`
		Message string           `json:"message"`
	}{ApplicationDeleting, "Application is deleting."})
}
