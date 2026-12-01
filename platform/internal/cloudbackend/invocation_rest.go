package cloudbackend

import (
	"errors"
	"net/http"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

const invokeApplicationPath = createApplicationPath + "/{applicationId}/invoke"

func (backend *Backend) invokeApplication(writer http.ResponseWriter, request *http.Request) {
	state := backend.runtime.Load()
	if state == nil {
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
		return
	}
	arrival := state.invocationLog.arrival(request.Context(), invocationREST)
	token, integration, err := classifyInvokeCredential(request.Header)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return
	}
	read := inputValue(invocationBody{mediaType: request.Header.Get("Content-Type"), source: request.Body})
	var result applicationclient.InvokeResult
	var rejection *invocationRejection
	namespace := request.PathValue("applicationId")
	if integration {
		result, rejection, err = backend.invokeIntegration(request.Context(), state, namespace, token, arrival, read)
	} else {
		caller, verifyErr := verifyRESTCaller(state.Verifier, request)
		if verifyErr != nil {
			writeApplicationError(writer, state.logger, verifyErr)
			return
		}
		result, rejection, err = backend.Invoke(request.Context(), state, caller, namespace, arrival, read)
	}
	var invalidSize invocationRejection
	switch {
	case rejection != nil:
		writeInvocationRejection(writer, *rejection)
	case err == nil:
		writeInvocationResult(writer, result)
	case errors.As(err, &invalidSize):
		writeInvocationRejection(writer, invalidSize)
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

func writeInvocationRejection(writer http.ResponseWriter, rejection invocationRejection) {
	writeJSON(writer, rejection.status, rejectedInvocation(rejection))
}

func writeInvocationResult(writer http.ResponseWriter, result applicationclient.InvokeResult) {
	status, response := invocationWireResult(result)
	writeJSON(writer, status, response)
}
