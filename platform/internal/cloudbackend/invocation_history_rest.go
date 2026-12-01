package cloudbackend

import (
	"net/http"
	"net/url"
)

const invocationHistoryPath = createApplicationPath + "/{applicationId}/invocation-history"

func (backend *Backend) readApplicationInvocationHistory(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	page, err := state.ApplicationInvocationHistory(request.Context(), caller, request.PathValue("applicationId"), func() (*string, error) {
		query, err := url.ParseQuery(request.URL.RawQuery)
		if err != nil || len(query["cursor"]) > 1 {
			return nil, errInvocationHistoryCursor
		}
		if cursors := query["cursor"]; len(cursors) == 1 {
			return &cursors[0], nil
		}
		return nil, nil
	})
	if err != nil {
		if !writeOperationError(writer, state.logger, err) {
			writeMessage(writer, http.StatusServiceUnavailable, errInvocationHistoryUnavailable.Error())
		}
		return
	}
	writeJSON(writer, http.StatusOK, page)
}
