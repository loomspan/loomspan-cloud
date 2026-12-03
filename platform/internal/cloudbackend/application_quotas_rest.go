package cloudbackend

import (
	"errors"
	"net/http"
)

const applicationQuotasPath = createApplicationPath + "/{applicationId}/quotas"

func (backend *Backend) readApplicationQuotas(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	quotas, err := state.ApplicationQuotas(request.Context(), caller, request.PathValue("applicationId"))
	switch {
	case err == nil:
		writeJSON(writer, http.StatusOK, quotas)
	case errors.Is(err, errApplicationQuotasUnavailable):
		writeJSON(writer, http.StatusServiceUnavailable, applicationQuotasProblem())
	default:
		writeApplicationError(writer, state.logger, err)
	}
}
