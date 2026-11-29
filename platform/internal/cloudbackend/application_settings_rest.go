package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const tracePolicyPath = createApplicationPath + "/{applicationId}/settings/trace-policy"
const tracePolicyBodyLimit = 64 << 10

func (backend *Backend) setApplicationTracePolicy(writer http.ResponseWriter, request *http.Request) {
	state, caller, app, ok := backend.authorizeManager(writer, request)
	if !ok {
		return
	}
	if app.State == ApplicationDeleting {
		writeApplicationDeleting(writer)
		return
	}
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		writeMessage(writer, http.StatusBadRequest, "Send the trace policy as application/json.")
		return
	}
	var body struct {
		TracePersistencePolicy string `json:"tracePersistencePolicy"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, tracePolicyBodyLimit))
	if err := decoder.Decode(&body); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		writeMessage(writer, http.StatusBadRequest, "Send one JSON object with a tracePersistencePolicy string.")
		return
	}
	err = setTracePersistencePolicy(request.Context(), state.DB, app.Namespace, caller.Email(), body.TracePersistencePolicy)
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errInvalidTracePolicy):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
	case request.Context().Err() != nil:
		return
	case errors.Is(err, ErrApplicationNotFound), errors.Is(err, ErrApplicationAccess):
		writeApplicationError(writer, state.logger, err)
	default:
		state.logger.Warn("Could not save the application trace policy", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not save the application trace policy. Retry the request.")
	}
}
