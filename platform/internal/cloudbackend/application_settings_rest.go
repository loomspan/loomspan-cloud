package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const tracePolicyPath = createApplicationPath + "/{applicationId}/settings/trace-policy"
const missionTimeoutPath = createApplicationPath + "/{applicationId}/settings/mission-timeout"
const requestsSettingsPath = createApplicationPath + "/{applicationId}/settings/requests"
const applicationSettingsBodyLimit = 64 << 10

func (backend *Backend) setApplicationRequests(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.SetApplicationRequests(request.Context(), caller, request.PathValue("applicationId"), func() (bool, error) {
		var body struct {
			RequestsEnabled *bool `json:"requestsEnabled"`
		}
		const malformed = invalidApplicationInput("Send one JSON object with a requestsEnabled boolean.")
		if err := decodeSetting(writer, request, &body, "Send the request setting as application/json.", malformed); err != nil {
			return false, err
		}
		if body.RequestsEnabled == nil {
			return false, malformed
		}
		return *body.RequestsEnabled, nil
	})
	writeSettingResult(writer, request, state, err, "application request setting")
}

func (backend *Backend) setApplicationTracePolicy(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.SetApplicationTracePolicy(request.Context(), caller, request.PathValue("applicationId"), func() (string, error) {
		var body struct {
			TracePersistencePolicy string `json:"tracePersistencePolicy"`
		}
		err := decodeSetting(writer, request, &body, "Send the trace policy as application/json.",
			"Send one JSON object with a tracePersistencePolicy string.")
		return body.TracePersistencePolicy, err
	})
	writeSettingResult(writer, request, state, err, "application trace policy")
}

func (backend *Backend) setApplicationMissionTimeout(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.SetApplicationMissionTimeout(request.Context(), caller, request.PathValue("applicationId"), func() (*string, error) {
		var body struct {
			Override json.RawMessage `json:"override"`
		}
		const malformed = invalidApplicationInput("Send one JSON object with an override duration string or null.")
		if err := decodeSetting(writer, request, &body, "Send the mission timeout override as application/json.", malformed); err != nil {
			return nil, err
		}
		if body.Override == nil {
			return nil, malformed
		}
		var input *string
		if err := json.Unmarshal(body.Override, &input); err != nil {
			return nil, invalidApplicationInput("The override must be a duration string or null.")
		}
		return input, nil
	})
	writeSettingResult(writer, request, state, err, "application mission timeout override")
}

func decodeSetting(writer http.ResponseWriter, request *http.Request, body any, wrongType, malformed invalidApplicationInput) error {
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return wrongType
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, applicationSettingsBodyLimit))
	if err := decoder.Decode(body); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		return malformed
	}
	return nil
}

func writeSettingResult(writer http.ResponseWriter, request *http.Request, state *RuntimeState, err error, setting string) {
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errInvalidTracePolicy), errors.Is(err, errInvalidMissionTimeout):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case writeOperationError(writer, state.logger, err):
	case request.Context().Err() != nil:
		return
	default:
		state.logger.Warn("Could not save the "+setting, "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not save the "+setting+". Retry the request.")
	}
}
