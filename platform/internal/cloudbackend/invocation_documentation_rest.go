package cloudbackend

import (
	"errors"
	"net/http"
)

const applicationDocumentationPath = createApplicationPath + "/{applicationId}" + applicationDocumentationSuffix

func (backend *Backend) readInvocationDocumentation(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	document, err := backend.InvocationDocumentation(request.Context(), state, caller, request.PathValue("applicationId"))
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, document)
	case errors.Is(err, errInvocationDocumentationUnavailable):
		writeMessage(writer, http.StatusServiceUnavailable, err.Error())
	default:
		writeApplicationError(writer, state.logger, err)
	}
}
