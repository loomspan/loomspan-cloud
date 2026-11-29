package cloudbackend

import (
	"context"
	"errors"
	"net/http"
)

const applicationStatusPath = createApplicationPath + "/{applicationId}/status"
const latestOperationPath = createApplicationPath + "/{applicationId}/latest-operation"

func (backend *Backend) readApplicationStatus(writer http.ResponseWriter, request *http.Request) {
	state, caller, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	status, err := backend.applicationStatus(request.Context(), state, app.Namespace, caller.Email())
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, status)
	case errors.Is(err, ErrApplicationNotFound):
		writeApplicationError(writer, state.logger, err)
	default:
		state.logger.Warn("Cloud application status lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not look up the application status. Retry the request.")
	}
}

func (backend *Backend) readLatestOperation(writer http.ResponseWriter, request *http.Request) {
	state, _, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), reportSQLTimeout)
	defer cancel()
	latest, err := readLatestPublication(ctx, state.DB, app.Namespace)
	if err != nil {
		state.logger.Warn("Cloud application latest operation lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not look up the latest publication operation. Retry the request.")
		return
	}
	writeJSON(writer, http.StatusOK, latestOperationView{LatestOperation: latest})
}
