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

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

const (
	publishApplicationPath = createApplicationPath + "/{applicationId}/publish"
	restartApplicationPath = createApplicationPath + "/{applicationId}/restart"
	publicationRequestPath = createApplicationPath + "/{applicationId}/requests/{requestId}"
	publicationBodyLimit   = 64 << 10
)

func (backend *Backend) authorizeManager(writer http.ResponseWriter, request *http.Request) (*RuntimeState, cloudauth.Caller, Application, bool) {
	state := backend.runtime.Load()
	if state == nil {
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
		return nil, cloudauth.Caller{}, Application{}, false
	}
	caller, err := verifyRESTCaller(state.Verifier, request)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return nil, cloudauth.Caller{}, Application{}, false
	}
	app, err := state.Applications.RequireApplication(request.Context(), caller, request.PathValue("applicationId"), ManagerPermission)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return nil, cloudauth.Caller{}, Application{}, false
	}
	return state, caller, app, true
}

func (backend *Backend) publishApplication(writer http.ResponseWriter, request *http.Request) {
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
		writeMessage(writer, http.StatusBadRequest, "Send the selected revision ID as application/json.")
		return
	}
	var body struct {
		SelectedRevisionID      string          `json:"selectedRevisionId"`
		CurrentStagedRevisionID json.RawMessage `json:"currentStagedRevisionId"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, publicationBodyLimit))
	if err := decoder.Decode(&body); err != nil || strings.TrimSpace(body.SelectedRevisionID) == "" ||
		decoder.Decode(new(json.RawMessage)) != io.EOF {
		writeMessage(writer, http.StatusBadRequest, "Send one JSON object with a selectedRevisionId string.")
		return
	}
	input := publishSelection{selectedRevisionID: body.SelectedRevisionID}
	if body.CurrentStagedRevisionID != nil &&
		(json.Unmarshal(body.CurrentStagedRevisionID, &input.currentStagedRevisionID) != nil ||
			strings.TrimSpace(input.currentStagedRevisionID) == "") {
		writeMessage(writer, http.StatusBadRequest, "Send currentStagedRevisionId as a nonblank string when confirming a selection.")
		return
	}
	receipt, err := state.publications.publish(request.Context(), app.Namespace, caller.Email(), input)
	writePublicationResult(writer, request, state, receipt, err, "Publish")
}

func (backend *Backend) restartApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	if app.State == ApplicationDeleting {
		writeApplicationDeleting(writer)
		return
	}
	if _, err := io.ReadFull(request.Body, make([]byte, 1)); err != io.EOF {
		writeMessage(writer, http.StatusBadRequest, "Send the Restart request with no body.")
		return
	}
	receipt, err := state.publications.restart(request.Context(), app.Namespace, caller.Email())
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
		writeJSON(writer, status, selection)
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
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
	state, _, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), reportSQLTimeout)
	defer cancel()
	receipt, err := state.publications.store.readReceipt(ctx, app.Namespace, request.PathValue("requestId"))
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, receipt)
	case errors.Is(err, sql.ErrNoRows):
		writeMessage(writer, http.StatusNotFound, "Publication request not found.")
	case request.Context().Err() != nil:
		return
	default:
		state.logger.Warn("Cloud publication request lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not look up the publication request. Retry the request.")
	}
}
