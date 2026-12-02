package cloudbackend

import "net/http"

const operationsLogPath = createApplicationPath + "/{applicationId}/operations-log"

func (backend *Backend) readApplicationOperationsLog(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	page, err := state.ApplicationOperationsLog(request.Context(), caller, request.PathValue("applicationId"), func() (operationsSearch, error) {
		var search operationsSearch
		err := readHistoryQuery(request, map[string]**string{
			"from": &search.From, "to": &search.To, "cursor": &search.Cursor,
			"actor": &search.Actor, "action": &search.Action, "requestId": &search.RequestID, "status": &search.Status,
		})
		return search, err
	})
	writeHistoryResponse(writer, state, page, err)
}
