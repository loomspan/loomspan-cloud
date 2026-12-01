package cloudbackend

import (
	"net/http"
)

const applicationStatusPath = createApplicationPath + "/{applicationId}/status"
const latestOperationPath = createApplicationPath + "/{applicationId}/latest-operation"

func (backend *Backend) readApplicationStatus(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	status, err := backend.ApplicationStatus(request.Context(), state, caller, request.PathValue("applicationId"))
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, status)
	case writeOperationError(writer, state.logger, err):
	default:
		state.logger.Warn("Cloud application status lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not look up the application status. Retry the request.")
	}
}

func (backend *Backend) readLatestOperation(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	latest, err := state.LatestOperation(request.Context(), caller, request.PathValue("applicationId"))
	if err != nil {
		if !writeOperationError(writer, state.logger, err) {
			state.logger.Warn("Cloud application latest operation lookup unavailable", "reason", databaseReason(err))
			writeMessage(writer, http.StatusServiceUnavailable, "Could not look up the latest publication operation. Retry the request.")
		}
		return
	}
	writeJSON(writer, http.StatusOK, latest)
}
