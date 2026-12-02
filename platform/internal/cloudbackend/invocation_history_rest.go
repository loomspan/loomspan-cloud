package cloudbackend

import (
	"net/http"
	"net/url"
	"unicode/utf8"
)

const invocationHistoryPath = createApplicationPath + "/{applicationId}/invocation-history"

func (backend *Backend) readApplicationInvocationHistory(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	page, err := state.ApplicationInvocationHistory(request.Context(), caller, request.PathValue("applicationId"), func() (invocationSearch, error) {
		var search invocationSearch
		err := readHistoryQuery(request, map[string]**string{
			"from": &search.From, "to": &search.To, "cursor": &search.Cursor,
			"skill": &search.Skill, "caller": &search.Caller, "interface": &search.Interface,
			"routingDecision": &search.RoutingDecision,
		})
		return search, err
	})
	writeHistoryResponse(writer, state, page, err)
}

func readHistoryQuery(request *http.Request, fields map[string]**string) error {
	query, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil {
		return errHistoryFilters
	}
	for name, values := range query {
		field, ok := fields[name]
		if !ok || len(values) != 1 || !utf8.ValidString(values[0]) {
			return errHistoryFilters
		}
		*field = &values[0]
	}
	return nil
}

func writeHistoryResponse(writer http.ResponseWriter, state *RuntimeState, page any, err error) {
	if err != nil {
		if !writeOperationError(writer, state.logger, err) {
			writeMessage(writer, http.StatusServiceUnavailable, errHistoryUnavailable.Error())
		}
		return
	}
	writeJSON(writer, http.StatusOK, page)
}
