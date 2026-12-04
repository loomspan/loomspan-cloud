package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

type invocationPrincipal struct {
	engineCaller  applicationclient.InvokeCaller
	integrationID string
	arrival       invocationArrival
}

const errInvalidInvocation = invalidApplicationInput("Send one JSON object with a skill string and an input object.")
const errInvalidInvocationAssertions = invalidApplicationInput("Supply a nonblank caller.subject and a caller.roles array of nonblank strings.")

func (backend *Backend) Invoke(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string,
	arrival invocationArrival, read operationInput[invocationBody],
) (applicationclient.InvokeResult, *invocationRejection, error) {
	access, err := state.Applications.requireAccess(ctx, caller, namespace, CallerPermission, true)
	if err != nil {
		return applicationclient.InvokeResult{}, nil, err
	}
	principal := invocationPrincipal{
		engineCaller: applicationclient.InvokeCaller{Issuer: "loomspan-cloud", Subject: caller.Email(), Roles: access.skillRoles},
		arrival:      arrival,
	}
	return backend.invokeAdmitted(ctx, state, access.app, principal, read)
}

func (backend *Backend) invokeIntegration(ctx context.Context, state *RuntimeState, namespace, token string,
	arrival invocationArrival, read operationInput[invocationBody],
) (applicationclient.InvokeResult, *invocationRejection, error) {
	admitted, err := state.Applications.admitIntegration(ctx, namespace, token)
	if err != nil {
		return applicationclient.InvokeResult{}, nil, err
	}
	return backend.invokeAdmitted(ctx, state, admitted.application, invocationPrincipal{
		integrationID: admitted.integrationID, arrival: arrival,
	}, read)
}

func (backend *Backend) invokeAdmitted(ctx context.Context, state *RuntimeState, app Application, principal invocationPrincipal,
	read operationInput[invocationBody],
) (applicationclient.InvokeResult, *invocationRejection, error) {
	switch {
	case app.State == ApplicationDeleting:
		return applicationclient.InvokeResult{}, &invocationRejection{http.StatusConflict, string(ApplicationDeleting), "Application is deleting."}, nil
	case !app.RequestsEnabled:
		return applicationclient.InvokeResult{}, &invocationRejection{http.StatusServiceUnavailable, "requests_disabled", "Requests are disabled for this application."}, nil
	}
	body, err := read()
	if err != nil {
		return applicationclient.InvokeResult{}, nil, err
	}
	input, err := readInvocationBody(body)
	if err != nil {
		return applicationclient.InvokeResult{}, nil, err
	}
	if principal.integrationID != "" {
		principal.engineCaller, err = integrationInvocationCaller(principal.integrationID, input.Caller)
		if err != nil {
			return applicationclient.InvokeResult{}, nil, err
		}
	}
	return backend.dispatchInvocation(ctx, state, app, principal, input)
}

func integrationInvocationCaller(integrationID string, asserted json.RawMessage) (applicationclient.InvokeCaller, error) {
	var assertions struct {
		Subject json.RawMessage `json:"subject"`
		Roles   json.RawMessage `json:"roles"`
	}
	var subject string
	var assertedRoles []*string
	if json.Unmarshal(asserted, &assertions) != nil ||
		json.Unmarshal(assertions.Subject, &subject) != nil || !validJSONUnicodeEscapes(assertions.Subject) ||
		blankInvocationIdentity(subject) ||
		json.Unmarshal(assertions.Roles, &assertedRoles) != nil || !validJSONUnicodeEscapes(assertions.Roles) ||
		assertedRoles == nil {
		return applicationclient.InvokeCaller{}, errInvalidInvocationAssertions
	}
	roles := make([]string, 0, len(assertedRoles))
	for _, role := range assertedRoles {
		if role == nil || blankInvocationIdentity(*role) {
			return applicationclient.InvokeCaller{}, errInvalidInvocationAssertions
		}
		roles = append(roles, *role)
	}
	return applicationclient.InvokeCaller{
		Issuer: "loomspan-cloud-integration:" + integrationID, Subject: subject, Roles: roles,
	}, nil
}

func blankInvocationIdentity(value string) bool {
	return strings.TrimFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || r >= '\u001c' && r <= '\u001f'
	}) == ""
}

func (backend *Backend) dispatchInvocation(ctx context.Context, state *RuntimeState, app Application, principal invocationPrincipal,
	input invocationInput,
) (applicationclient.InvokeResult, *invocationRejection, error) {
	_, unlock := state.Applications.admissions.lock(app.Namespace)
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	current, err := findApplication(query, state.DB, app.Namespace)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && current.historyID != app.historyID) {
		cancel()
		unlock()
		return applicationclient.InvokeResult{}, nil, ErrApplicationNotFound
	}
	if err != nil {
		cancel()
		unlock()
		return applicationclient.InvokeResult{}, nil, err
	}
	if current.State == ApplicationDeleting {
		cancel()
		unlock()
		return applicationclient.InvokeResult{}, &invocationRejection{http.StatusConflict, string(ApplicationDeleting), "Application is deleting."}, nil
	}
	var published bool
	err = state.DB.QueryRowContext(query, `SELECT EXISTS (SELECT 1`+confirmedPublicationOrigin+
		` AND a.history_id = $2 AND a.lifecycle_state = 'Active')`, current.Namespace, current.historyID).Scan(&published)
	cancel()
	if err != nil {
		unlock()
		return applicationclient.InvokeResult{}, nil, err
	}
	if !published {
		unlock()
		return applicationclient.InvokeResult{}, &invocationRejection{http.StatusConflict, "not_yet_published", "Application has no confirmed publication."}, nil
	}
	releaseHistory := state.Applications.admissions.holdHistory(current.historyID)
	unlock()
	target, ok := backend.InvokeTarget(app.Namespace)
	state.history.appendInvocation(ctx, app, invocationHistoryEntry(principal, input, ok))
	releaseHistory()
	if !ok {
		return applicationclient.InvokeResult{}, &invocationRejection{http.StatusServiceUnavailable, "no_eligible_engine", "No eligible engine is available."}, nil
	}
	request := applicationclient.InvokeRequest{
		CreationID:         app.historyID,
		ExpectedInstanceID: target.Identity.InstanceID,
		Namespace:          app.Namespace,
		Skill:              input.Skill,
		Input:              input.Input,
		Caller:             principal.engineCaller,
		Files:              input.Files,
	}
	if app.ExecutionViewsEnabled {
		request.ExecutionView = "always"
	}
	result := target.Client.Invoke(ctx, request, state.Startup.MissionTimeout.EngineInvokeBudget())
	if !app.ExecutionViewsEnabled {
		result.ExecutionView, result.Debug, result.Diagnosis = nil, nil, nil
	} else if result.Disposition == applicationclient.InvokeCompleted || result.Disposition == applicationclient.InvokeRejected {
		if result.ExecutionView == nil {
			result.ExecutionView = json.RawMessage("null")
		}
		if result.Status < 400 {
			result.Debug, result.Diagnosis = nil, nil
		}
	}
	return result, nil, nil
}

func invocationHistoryEntry(principal invocationPrincipal, input invocationInput, selected bool) invocationLogEntry {
	entry := invocationLogEntry{
		At: principal.arrival.at, Interface: principal.arrival.source,
		Skill: input.Skill, Arguments: input.Input, Files: make([]invocationLogFile, 0, len(input.Files)),
		RoutingDecision: invocationRejectedBeforeDispatch,
	}
	if selected {
		entry.RoutingDecision = invocationEngineSelected
	}
	if principal.integrationID != "" {
		entry.IntegrationID, entry.EndUserID = principal.integrationID, principal.engineCaller.Subject
	} else {
		entry.Email = principal.engineCaller.Subject
	}
	for _, file := range input.Files {
		entry.Files = append(entry.Files, invocationLogFile{
			Path: file.Path, Filename: file.Filename, ContentType: file.ContentType, ByteCount: len(file.Data),
		})
	}
	return entry
}
