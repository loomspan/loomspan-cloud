package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

const (
	invokeApplicationPath = createApplicationPath + "/{applicationId}/invoke"
	invokeBodyLimit       = 20 << 20
)

func (backend *Backend) invokeApplication(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	result, rejection, err := backend.Invoke(request.Context(), state, caller, request.PathValue("applicationId"), func() (invocationInput, error) {
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" {
			return invocationInput{}, invalidApplicationInput("Send the skill and input as application/json.")
		}
		data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, invokeBodyLimit))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				return invocationInput{}, tooLarge
			}
			return invocationInput{}, invalidApplicationInput("Could not read the Invoke body.")
		}
		var body invocationInput
		if !utf8.Valid(data) || json.Unmarshal(data, &body) != nil {
			return invocationInput{}, errInvalidInvocation
		}
		return body, nil
	})
	var tooLarge *http.MaxBytesError
	switch {
	case rejection != nil:
		writeInvocationRejection(writer, *rejection)
	case err == nil:
		writeInvocationResult(writer, result)
	case errors.As(err, &tooLarge):
		writeInvokeTooLarge(writer)
	case writeOperationError(writer, state.logger, err):
	case request.Context().Err() == nil:
		state.logger.Warn("Cloud current publication lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not check the current publication. Retry the request.")
	}
}

type invocationResponse struct {
	Outcome   string             `json:"outcome,omitempty"`
	Reason    string             `json:"reason,omitempty"`
	Message   *string            `json:"message,omitempty"`
	Result    *string            `json:"result,omitempty"`
	SessionID *string            `json:"sessionId,omitempty"`
	Issues    *[]json.RawMessage `json:"issues,omitempty"`
}

func writeInvocationRejection(writer http.ResponseWriter, rejection invocationRejection) {
	writeJSON(writer, rejection.status, invocationResponse{
		Outcome: "rejected_before_execution", Reason: rejection.reason, Message: &rejection.message,
	})
}

func writeInvokeTooLarge(writer http.ResponseWriter) {
	writeInvocationRejection(writer, invocationRejection{
		http.StatusRequestEntityTooLarge, "body_too_large", "The Invoke body exceeds 20,971,520 bytes. The skill did not start.",
	})
}

func writeInvocationResult(writer http.ResponseWriter, result applicationclient.InvokeResult) {
	switch result.Disposition {
	case applicationclient.InvokeCompleted:
		response := invocationResponse{Message: result.Message, Result: result.Result, SessionID: result.SessionID}
		if result.Issues != nil {
			response.Issues = &result.Issues
		}
		writeJSON(writer, result.Status, response)
	case applicationclient.InvokeUnsent:
		writeInvocationRejection(writer, invocationRejection{
			http.StatusServiceUnavailable, "no_eligible_engine", "Could not reach the selected engine. The skill did not start.",
		})
	case applicationclient.InvokeRejected:
		message := "The engine rejected the request before execution."
		if result.Message != nil {
			message = *result.Message
		}
		writeInvocationRejection(writer, invocationRejection{http.StatusServiceUnavailable, "engine_rejected", message})
	default:
		message := "The skill may have run. Retrying could repeat side effects."
		writeJSON(writer, http.StatusBadGateway, invocationResponse{Outcome: "unknown", Message: &message})
	}
}
