package cloudbackend

import "net/http"

const operationsLogPath = createApplicationPath + "/{applicationId}/operations-log"

func (backend *Backend) readApplicationOperationsLog(writer http.ResponseWriter, request *http.Request) {
	state, _, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	entries, err := state.operationsLog.read(app.Namespace)
	if err != nil {
		state.logger.Warn("Cloud application operations log read unavailable", "namespace", app.Namespace, "error", err)
		writeMessage(writer, http.StatusServiceUnavailable, "Could not read the application operations log. Retry the request.")
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Entries []operationLogEntry `json:"entries"`
	}{Entries: entries})
}
