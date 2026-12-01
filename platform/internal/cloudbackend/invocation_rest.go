package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

const (
	invokeApplicationPath = createApplicationPath + "/{applicationId}/invoke"
	invokeBodyLimit       = 20 << 20
)

func (backend *Backend) invokeApplication(writer http.ResponseWriter, request *http.Request) {
	state := backend.runtime.Load()
	if state == nil {
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
		return
	}
	token, integration, err := classifyInvokeCredential(request.Header)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return
	}
	read := func() (invocationInput, error) {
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
	}
	var result applicationclient.InvokeResult
	var rejection *invocationRejection
	namespace := request.PathValue("applicationId")
	if integration {
		result, rejection, err = backend.invokeIntegration(request.Context(), state, namespace, token, read)
	} else {
		caller, verifyErr := verifyRESTCaller(state.Verifier, request)
		if verifyErr != nil {
			writeApplicationError(writer, state.logger, verifyErr)
			return
		}
		result, rejection, err = backend.Invoke(request.Context(), state, caller, namespace, read)
	}
	var tooLarge *http.MaxBytesError
	switch {
	case rejection != nil:
		writeInvocationRejection(writer, *rejection)
	case err == nil:
		writeInvocationResult(writer, result)
	case errors.As(err, &tooLarge):
		writeInvokeTooLarge(writer)
	case integration && errors.Is(err, cloudauth.ErrInvalidCredential):
		writer.Header().Set("WWW-Authenticate", "Bearer")
		writeMessage(writer, http.StatusUnauthorized, "Send a valid application integration key.")
	case writeOperationError(writer, state.logger, err):
	case request.Context().Err() == nil:
		state.logger.Warn("Cloud current publication lookup unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not check the current publication. Retry the request.")
	}
}

func classifyInvokeCredential(header http.Header) (token string, integration bool, err error) {
	values := header.Values("Authorization")
	if len(values) != 1 {
		return "", false, cloudauth.ErrInvalidCredential
	}
	token, ok := cloudauth.BearerToken(values[0])
	if !ok {
		return "", false, cloudauth.ErrInvalidCredential
	}
	return token, strings.HasPrefix(token, integrationKeyPrefix), nil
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
