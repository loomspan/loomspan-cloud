package cloudbackend

import (
	"encoding/json"
	"net/http"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

type invocationResponse struct {
	Outcome       string             `json:"outcome,omitempty"`
	Reason        string             `json:"reason,omitempty"`
	Message       *string            `json:"message,omitempty"`
	Result        *string            `json:"result,omitempty"`
	SessionID     *string            `json:"sessionId,omitempty"`
	Issues        *[]json.RawMessage `json:"issues,omitempty"`
	ExecutionView json.RawMessage    `json:"executionView,omitempty"`
	Debug         json.RawMessage    `json:"debug,omitempty"`
	Diagnosis     json.RawMessage    `json:"diagnosis,omitempty"`
}

func rejectedInvocation(rejection invocationRejection) invocationResponse {
	return invocationResponse{
		Outcome: "rejected_before_execution", Reason: rejection.reason, Message: &rejection.message,
	}
}

func invocationWireResult(result applicationclient.InvokeResult) (int, invocationResponse) {
	response := invocationResponse{
		Message: result.Message, Result: result.Result, SessionID: result.SessionID,
		ExecutionView: result.ExecutionView, Debug: result.Debug, Diagnosis: result.Diagnosis,
	}
	if result.Issues != nil {
		response.Issues = &result.Issues
	}
	switch result.Disposition {
	case applicationclient.InvokeCompleted:
		return result.Status, response
	case applicationclient.InvokeUnsent:
		return http.StatusServiceUnavailable, rejectedInvocation(invocationRejection{
			http.StatusServiceUnavailable, "no_eligible_engine", "Could not reach the selected engine. The skill did not start.",
		})
	case applicationclient.InvokeRejected:
		response.Outcome, response.Reason = "rejected_before_execution", "engine_rejected"
		if response.Message == nil {
			message := "The engine rejected the request before execution."
			response.Message = &message
		}
		return http.StatusServiceUnavailable, response
	default:
		message := "The skill may have run. Retrying could repeat side effects."
		return http.StatusBadGateway, invocationResponse{Outcome: "unknown", Message: &message}
	}
}
