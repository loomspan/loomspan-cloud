package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"
)

const applicationVariablesPath = createApplicationPath + "/{applicationId}/variables"
const variableEditBodyLimit = 64 << 10

func (backend *Backend) listApplicationVariables(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	variables, err := state.ListApplicationVariables(request.Context(), caller, request.PathValue("applicationId"))
	if err != nil {
		writeVariableError(writer, request, state, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Variables []configuredVariable `json:"variables"`
	}{variables})
}

func (backend *Backend) setApplicationVariable(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.SetApplicationVariable(request.Context(), caller, request.PathValue("applicationId"), func() (variableEdit, error) {
		const tooLargeErrorMessage = "The variable edit body must be at most 65,536 bytes."
		if request.ContentLength > variableEditBodyLimit {
			return variableEdit{}, restInputError{http.StatusRequestEntityTooLarge, tooLargeErrorMessage}
		}
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" {
			return variableEdit{}, invalidApplicationInput("Send the variable edit as application/json.")
		}
		data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, variableEditBodyLimit))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return variableEdit{}, restInputError{http.StatusRequestEntityTooLarge, tooLargeErrorMessage}
		}
		var body struct {
			Name  *string `json:"name"`
			Value *string `json:"value"`
		}
		if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &body) != nil ||
			body.Name == nil || body.Value == nil || !validVariableJSONEscapes(data) {
			return variableEdit{}, invalidApplicationInput("Send one JSON object with name and value strings.")
		}
		return variableEdit{name: *body.Name, value: *body.Value}, nil
	})
	writeVariableError(writer, request, state, err)
}

// encoding/json replaces unpaired surrogate escapes with U+FFFD.
// Check the validated JSON before using the decoded strings.
func validVariableJSONEscapes(data []byte) bool {
	for index := 0; index < len(data); index++ {
		if data[index] != '\\' {
			continue
		}
		index++
		if data[index] != 'u' {
			continue
		}
		code, _ := strconv.ParseUint(string(data[index+1:index+5]), 16, 16)
		index += 4
		if code < 0xd800 || code > 0xdfff {
			continue
		}
		if code >= 0xdc00 || len(data)-index <= 6 || data[index+1] != '\\' || data[index+2] != 'u' {
			return false
		}
		low, _ := strconv.ParseUint(string(data[index+3:index+7]), 16, 16)
		if low < 0xdc00 || low > 0xdfff {
			return false
		}
		index += 6
	}
	return true
}

func (backend *Backend) removeApplicationVariable(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.RemoveApplicationVariable(request.Context(), caller, request.PathValue("applicationId"), func() (string, error) {
		query, err := url.ParseQuery(request.URL.RawQuery)
		if err != nil || len(query) != 1 || len(query["name"]) != 1 {
			return "", invalidApplicationInput("Supply exactly one URL-encoded name query parameter.")
		}
		return query.Get("name"), nil
	})
	writeVariableError(writer, request, state, err)
}

func writeVariableError(writer http.ResponseWriter, request *http.Request, state *RuntimeState, err error) {
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errInvalidVariableName), errors.Is(err, errInvalidVariableValue):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case writeOperationError(writer, state.logger, err):
	case request.Context().Err() != nil:
		return
	default:
		state.logger.Warn("Cloud variable settings unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not access the application variable settings. Retry the request.")
	}
}
