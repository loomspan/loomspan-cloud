package cloudbackend

import "net/http"

const deleteApplicationPath = createApplicationPath + "/{applicationId}"

type applicationDeletionResult struct {
	ApplicationID string           `json:"applicationId"`
	Namespace     string           `json:"namespace"`
	State         ApplicationState `json:"state"`
}

func acceptedApplicationDeletion(app Application) applicationDeletionResult {
	return applicationDeletionResult{ApplicationID: app.Namespace, Namespace: app.Namespace, State: app.State}
}

func (backend *Backend) deleteApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	app, err := state.DeleteApplication(request.Context(), caller, request.PathValue("applicationId"))
	if err != nil {
		if !writeOperationError(writer, state.logger, err) {
			writeApplicationError(writer, state.logger, err)
		}
		return
	}
	writeJSON(writer, http.StatusAccepted, acceptedApplicationDeletion(app))
}
