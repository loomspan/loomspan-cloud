package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"unicode/utf8"
)

const (
	applicationIntegrationsPath    = createApplicationPath + "/{applicationId}/integrations"
	applicationIntegrationKeysPath = applicationIntegrationsPath + "/{integrationId}/keys"
	applicationIntegrationKeyPath  = applicationIntegrationKeysPath + "/{keyId}"
)

func (backend *Backend) listApplicationIntegrations(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	list, err := state.Applications.ListIntegrations(request.Context(), caller, request.PathValue("applicationId"))
	if err != nil {
		writeIntegrationError(writer, state, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Integrations []applicationIntegration `json:"integrations"`
	}{list})
}

func (backend *Backend) createApplicationIntegration(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	integration, err := state.Applications.CreateIntegration(request.Context(), caller, request.PathValue("applicationId"), func() (string, error) {
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" {
			return "", invalidApplicationInput("Send the integration name as application/json.")
		}
		var body struct {
			Name string `json:"name"`
		}
		data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, createApplicationBodyLimit))
		if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &body) != nil || !validJSONUnicodeEscapes(data) {
			return "", invalidApplicationInput("Send one JSON object with a string integration name.")
		}
		return body.Name, nil
	})
	if err != nil {
		writeIntegrationError(writer, state, err)
		return
	}
	writeJSON(writer, http.StatusCreated, integration)
}

func (backend *Backend) issueApplicationIntegrationKey(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	key, err := state.Applications.IssueIntegrationKey(request.Context(), caller, request.PathValue("applicationId"), request.PathValue("integrationId"))
	if err != nil {
		writeIntegrationError(writer, state, err)
		return
	}
	writeJSON(writer, http.StatusCreated, key)
}

func (backend *Backend) revokeApplicationIntegrationKey(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.Applications.RevokeIntegrationKey(request.Context(), caller, request.PathValue("applicationId"), request.PathValue("integrationId"), request.PathValue("keyId"))
	if err != nil {
		writeIntegrationError(writer, state, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func writeIntegrationError(writer http.ResponseWriter, state *RuntimeState, err error) {
	switch {
	case errors.Is(err, errIntegrationNotFound):
		writeMessage(writer, http.StatusNotFound, "Application integration not found.")
	case errors.Is(err, errIntegrationKeyNotFound):
		writeMessage(writer, http.StatusNotFound, "Application integration key not found.")
	case errors.Is(err, errIntegrationKeyLimit):
		writeMessage(writer, http.StatusConflict, "This integration has two active keys. Revoke one before issuing another.")
	case writeOperationError(writer, state.logger, err):
	default:
		state.logger.Warn("Cloud integration operation unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not access application integrations. Retry the request.")
	}
}
