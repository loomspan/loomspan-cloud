package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const (
	publishApplicationPath = createApplicationPath + "/{applicationId}/publish"
	restartApplicationPath = createApplicationPath + "/{applicationId}/restart"
	publicationRequestPath = createApplicationPath + "/{applicationId}/requests/{requestId}"
	publicationBodyLimit   = 64 << 10
)

func (backend *Backend) publishApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	receipt, err := state.Publish(request.Context(), caller, request.PathValue("applicationId"), func() (publishSelection, error) {
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" {
			return publishSelection{}, invalidApplicationInput("Send the selected revision ID as application/json.")
		}
		var body struct {
			SelectedRevisionID      string          `json:"selectedRevisionId"`
			CurrentStagedRevisionID json.RawMessage `json:"currentStagedRevisionId"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, publicationBodyLimit))
		if err := decoder.Decode(&body); err != nil || strings.TrimSpace(body.SelectedRevisionID) == "" ||
			decoder.Decode(new(json.RawMessage)) != io.EOF {
			return publishSelection{}, invalidApplicationInput("Send one JSON object with a selectedRevisionId string.")
		}
		input := publishSelection{selectedRevisionID: body.SelectedRevisionID}
		if body.CurrentStagedRevisionID != nil &&
			(json.Unmarshal(body.CurrentStagedRevisionID, &input.currentStagedRevisionID) != nil ||
				strings.TrimSpace(input.currentStagedRevisionID) == "") {
			return publishSelection{}, invalidApplicationInput("Send currentStagedRevisionId as a nonblank string when confirming a selection.")
		}
		return input, nil
	})
	writePublicationResult(writer, request, state, receipt, err, "Publish")
}

func (backend *Backend) restartApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	receipt, err := state.Restart(request.Context(), caller, request.PathValue("applicationId"), func() (struct{}, error) {
		if _, err := io.ReadFull(request.Body, make([]byte, 1)); err != io.EOF {
			return struct{}{}, invalidApplicationInput("Send the Restart request with no body.")
		}
		return struct{}{}, nil
	})
	writePublicationResult(writer, request, state, receipt, err, "Restart")
}

func writePublicationResult(writer http.ResponseWriter, request *http.Request, state *RuntimeState,
	receipt publicationReceipt, err error, operation string,
) {
	var selection publicationSelection
	switch {
	case err == nil:
		writeJSON(writer, receipt.postStatus(), receipt)
	case errors.As(err, &selection):
		status := http.StatusConflict
		if selection.Code == "already_published" {
			status = http.StatusOK
		}
		if selection.Code == "publication_in_progress" && request.ProtoMajor == 1 && request.ContentLength != 0 {
			// Prevent net/http from draining a possibly unread body before sending the conflict.
			writer.Header().Set("Connection", "close")
		}
		writeJSON(writer, status, selection)
	case writeOperationError(writer, state.logger, err):
	case state.publications.ctx.Err() != nil &&
		(errors.Is(err, context.Canceled) || errors.Is(err, errPublicationUnavailable)):
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud stopped before it could return a publication receipt.")
	case request.Context().Err() != nil:
		return
	case errors.Is(err, errPublicationUnavailable):
		state.logger.Warn("Cloud publication admission unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not accept the "+operation+" request. Retry the request.")
	default:
		writeApplicationError(writer, state.logger, err)
	}
}

func (backend *Backend) publicationRequest(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	receipt, err := state.PublicationRequest(request.Context(), caller, request.PathValue("applicationId"), request.PathValue("requestId"))
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, receipt)
	case errors.Is(err, sql.ErrNoRows):
		writeMessage(writer, http.StatusNotFound, "Publication request not found.")
	case writeOperationError(writer, state.logger, err):
	case request.Context().Err() != nil:
		return
	default:
		state.logger.Warn("Cloud publication request lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not look up the publication request. Retry the request.")
	}
}
