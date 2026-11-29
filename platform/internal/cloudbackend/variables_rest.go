package cloudbackend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const applicationVariablesPath = createApplicationPath + "/{applicationId}/variables"
const variableEditBodyLimit = 64 << 10

type configuredVariable struct {
	Name       string `json:"name"`
	Configured bool   `json:"configured"`
}

func (backend *Backend) listApplicationVariables(writer http.ResponseWriter, request *http.Request) {
	state, _, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), reportSQLTimeout)
	defer cancel()
	names, err := state.variables.configuredNames(ctx, app.Namespace)
	if err != nil {
		writeVariableError(writer, request, state, err)
		return
	}
	variables := make([]configuredVariable, 0, len(names))
	for _, name := range names {
		variables = append(variables, configuredVariable{Name: name, Configured: true})
	}
	writeJSON(writer, http.StatusOK, struct {
		Variables []configuredVariable `json:"variables"`
	}{variables})
}

func (backend *Backend) setApplicationVariable(writer http.ResponseWriter, request *http.Request) {
	state, caller, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	if app.State == ApplicationDeleting {
		writeApplicationDeleting(writer)
		return
	}
	if request.ContentLength > variableEditBodyLimit {
		writeMessage(writer, http.StatusRequestEntityTooLarge, "The variable edit body must be at most 65,536 bytes.")
		return
	}
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		writeMessage(writer, http.StatusBadRequest, "Send the variable edit as application/json.")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, variableEditBodyLimit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeMessage(writer, http.StatusRequestEntityTooLarge, "The variable edit body must be at most 65,536 bytes.")
		return
	}
	var body struct {
		Name  *string `json:"name"`
		Value *string `json:"value"`
	}
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &body) != nil ||
		body.Name == nil || body.Value == nil || !validVariableJSONEscapes(data) {
		writeMessage(writer, http.StatusBadRequest, "Send one JSON object with name and value strings.")
		return
	}
	if publicationpack.VariableNameError(*body.Name) != "" {
		writeVariableError(writer, request, state, errInvalidVariableName)
		return
	}
	if publicationpack.BlankValue(*body.Value) {
		writeVariableError(writer, request, state, errInvalidVariableValue)
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), reportSQLTimeout)
	defer cancel()
	err = state.variables.set(ctx, app.Namespace, caller.Email(), *body.Name, *body.Value)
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
	state, caller, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	if app.State == ApplicationDeleting {
		writeApplicationDeleting(writer)
		return
	}
	query, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil || len(query) != 1 || len(query["name"]) != 1 {
		writeMessage(writer, http.StatusBadRequest, "Supply exactly one URL-encoded name query parameter.")
		return
	}
	name := query.Get("name")
	if publicationpack.VariableNameError(name) != "" {
		writeVariableError(writer, request, state, errInvalidVariableName)
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), reportSQLTimeout)
	defer cancel()
	err = state.variables.remove(ctx, app.Namespace, caller.Email(), name)
	writeVariableError(writer, request, state, err)
}

func writeVariableError(writer http.ResponseWriter, request *http.Request, state *RuntimeState, err error) {
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errInvalidVariableName), errors.Is(err, errInvalidVariableValue):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
	case request.Context().Err() != nil:
		return
	case errors.Is(err, ErrApplicationNotFound), errors.Is(err, ErrApplicationAccess):
		writeApplicationError(writer, state.logger, err)
	default:
		state.logger.Warn("Cloud variable settings unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not access the application variable settings. Retry the request.")
	}
}
