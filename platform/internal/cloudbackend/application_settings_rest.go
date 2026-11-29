package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"
)

const tracePolicyPath = createApplicationPath + "/{applicationId}/settings/trace-policy"
const missionTimeoutPath = createApplicationPath + "/{applicationId}/settings/mission-timeout"
const requestsSettingsPath = createApplicationPath + "/{applicationId}/settings/requests"
const applicationSettingsBodyLimit = 64 << 10

func (backend *Backend) setApplicationRequests(writer http.ResponseWriter, request *http.Request) {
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
		writeMessage(writer, http.StatusBadRequest, "Send the request setting as application/json.")
		return
	}
	var body struct {
		RequestsEnabled *bool `json:"requestsEnabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, applicationSettingsBodyLimit))
	if err := decoder.Decode(&body); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF || body.RequestsEnabled == nil {
		writeMessage(writer, http.StatusBadRequest, "Send one JSON object with a requestsEnabled boolean.")
		return
	}
	changed, err := setRequestsEnabled(request.Context(), state.DB, app.Namespace, caller.Email(), *body.RequestsEnabled)
	switch {
	case err == nil:
		if changed {
			action := "requests_disabled"
			if *body.RequestsEnabled {
				action = "requests_enabled"
			}
			state.operationsLog.append(app.Namespace, operationLogEntry{Actor: caller.Email(), At: time.Now(), Action: action})
		}
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
	case errors.Is(err, ErrApplicationNotFound), errors.Is(err, ErrApplicationAccess):
		writeApplicationError(writer, state.logger, err)
	default:
		state.logger.Warn("Could not save the application request setting", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not save the application request setting. Retry the request.")
	}
}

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
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, applicationSettingsBodyLimit))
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

func (backend *Backend) setApplicationMissionTimeout(writer http.ResponseWriter, request *http.Request) {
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
		writeMessage(writer, http.StatusBadRequest, "Send the mission timeout override as application/json.")
		return
	}
	var body struct {
		Override json.RawMessage `json:"override"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, applicationSettingsBodyLimit))
	if err := decoder.Decode(&body); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF || body.Override == nil {
		writeMessage(writer, http.StatusBadRequest, "Send one JSON object with an override duration string or null.")
		return
	}
	var input *string
	if err := json.Unmarshal(body.Override, &input); err != nil {
		writeMessage(writer, http.StatusBadRequest, "The override must be a duration string or null.")
		return
	}
	err = setMissionTimeoutOverride(request.Context(), state.DB, app.Namespace, caller.Email(), state.Startup.MissionTimeout, input)
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errInvalidMissionTimeout):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
	case request.Context().Err() != nil:
		return
	case errors.Is(err, ErrApplicationNotFound), errors.Is(err, ErrApplicationAccess):
		writeApplicationError(writer, state.logger, err)
	default:
		state.logger.Warn("Could not save the application mission timeout override", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not save the application mission timeout override. Retry the request.")
	}
}
