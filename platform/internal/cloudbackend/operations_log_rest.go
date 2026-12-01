package cloudbackend

import "net/http"

const operationsLogPath = createApplicationPath + "/{applicationId}/operations-log"

func (backend *Backend) readApplicationOperationsLog(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	namespace := request.PathValue("applicationId")
	entries, err := state.ApplicationOperationsLog(request.Context(), caller, namespace)
	if err != nil {
		if !writeOperationError(writer, state.logger, err) {
			state.logger.Warn("Cloud application operations log read unavailable", "namespace", namespace, "error", err)
			writeMessage(writer, http.StatusServiceUnavailable, "Could not read the application operations log. Retry the request.")
		}
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Entries []operationLogEntry `json:"entries"`
	}{Entries: entries})
}
