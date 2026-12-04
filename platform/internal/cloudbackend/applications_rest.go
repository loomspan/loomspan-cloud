package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

const createApplicationPath = "/api/cloud/v1/applications"
const createApplicationBodyLimit = 64 << 10

func (backend *Backend) createApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		writeMessage(writer, http.StatusBadRequest, "Send the application slug as JSON.")
		return
	}
	var body struct {
		Slug *string `json:"slug"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, createApplicationBodyLimit))
	if err := decoder.Decode(&body); err != nil || body.Slug == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		writeMessage(writer, http.StatusBadRequest, "Send one JSON object with a string slug.")
		return
	}
	app, existing, err := state.Applications.CreateApplication(request.Context(), caller, *body.Slug)
	if errors.Is(err, errApplicationDeleting) {
		writeJSON(writer, http.StatusConflict, struct {
			ApplicationID string           `json:"applicationId"`
			State         ApplicationState `json:"state"`
			Message       string           `json:"message"`
		}{app.Namespace, app.State, "Application is deleting and its slug is reserved."})
		return
	}
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return
	}
	status := http.StatusCreated
	if existing {
		status = http.StatusOK
	}
	writeJSON(writer, status, struct {
		ApplicationID string `json:"applicationId"`
		Namespace     string `json:"namespace"`
		Existing      bool   `json:"existing"`
	}{app.Namespace, app.Namespace, existing})
}

func (backend *Backend) authenticateREST(writer http.ResponseWriter, request *http.Request) (*RuntimeState, cloudauth.Caller, bool) {
	state := backend.runtime.Load()
	if state == nil {
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
		return nil, cloudauth.Caller{}, false
	}
	caller, err := verifyRESTCaller(state.Verifier, request)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return nil, cloudauth.Caller{}, false
	}
	return state, caller, true
}

type restInputError struct {
	status  int
	message string
}

func (err restInputError) Error() string { return err.message }

func writeOperationError(writer http.ResponseWriter, logger *slog.Logger, err error) bool {
	var restError restInputError
	var invalid invalidApplicationInput
	switch {
	case errors.As(err, &restError):
		writeMessage(writer, restError.status, restError.message)
	case errors.As(err, &invalid):
		writeMessage(writer, http.StatusBadRequest, invalid.Error())
	case errors.Is(err, errApplicationDeleting):
		writeApplicationDeleting(writer)
	case errors.Is(err, errApplicationDeletionBusy):
		writeMessage(writer, http.StatusConflict, errApplicationDeletionBusy.Error())
	case errors.Is(err, errApplicationDeletionUnavailable):
		logger.Warn("Cloud application deletion admission unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, errApplicationDeletionUnavailable.Error())
	case errors.Is(err, cloudauth.ErrInvalidCredential), errors.Is(err, cloudauth.ErrIssuerUnavailable),
		errors.Is(err, ErrApplicationNotFound), errors.Is(err, ErrApplicationAccess), errors.Is(err, ErrApplicationForbidden):
		writeApplicationError(writer, logger, err)
	default:
		return false
	}
	return true
}

func verifyRESTCaller(verifier *cloudauth.Verifier, request *http.Request) (cloudauth.Caller, error) {
	headers := request.Header.Values("Authorization")
	if len(headers) != 1 {
		return cloudauth.Caller{}, cloudauth.ErrInvalidCredential
	}
	return verifier.VerifyBearer(request.Context(), headers[0], cloudauth.RESTAudience)
}

func writeApplicationError(writer http.ResponseWriter, logger *slog.Logger, err error) {
	var invalidSlug slugError
	switch {
	case errors.Is(err, cloudauth.ErrInvalidCredential):
		writer.Header().Set("WWW-Authenticate", "Bearer")
		writeMessage(writer, http.StatusUnauthorized, "Send a valid user bearer token.")
	case errors.Is(err, cloudauth.ErrIssuerUnavailable):
		logger.Warn("Cloud issuer verification unavailable", "error", err)
		writeMessage(writer, http.StatusServiceUnavailable, "Could not verify the bearer token. Retry the request.")
	case errors.Is(err, ErrApplicationNotFound):
		writeMessage(writer, http.StatusNotFound, "Application not found.")
	case errors.Is(err, ErrApplicationForbidden):
		writeMessage(writer, http.StatusForbidden, "You do not have permission for this application operation.")
	case errors.Is(err, ErrApplicationAccess):
		logger.Warn("Cloud application access lookup failed", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not verify access to the application. Retry the request.")
	case errors.Is(err, errApplicationData):
		logger.Warn("Cloud application creation unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not create or retrieve the application. Retry the request.")
	case errors.As(err, &invalidSlug):
		writeMessage(writer, http.StatusBadRequest, invalidSlug.Error())
	default:
		logger.Error("Unexpected Cloud application error", "error", err)
		writeMessage(writer, http.StatusInternalServerError, "Internal server error.")
	}
}

func writeMessage(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, struct {
		Message string `json:"message"`
	}{message})
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}
