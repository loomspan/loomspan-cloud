package cloudbackend

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

type invocationRejection struct {
	status  int
	reason  string
	message string
}

type invocationInput struct {
	Skill string          `json:"skill"`
	Input json.RawMessage `json:"input"`
}

const errInvalidInvocation = invalidApplicationInput("Send one JSON object with a skill string and an input object.")

func (backend *Backend) Invoke(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string,
	read operationInput[invocationInput],
) (applicationclient.InvokeResult, *invocationRejection, error) {
	access, rejection, err := admitInvocation(ctx, state.Applications, caller, namespace)
	if err != nil || rejection != nil {
		return applicationclient.InvokeResult{}, rejection, err
	}
	trustedCaller := applicationclient.InvokeCaller{Issuer: "loomspan-cloud", Subject: caller.Email(), Roles: access.skillRoles}
	input, err := read()
	if err != nil {
		return applicationclient.InvokeResult{}, nil, err
	}
	object := bytes.TrimSpace(input.Input)
	if strings.TrimSpace(input.Skill) == "" || !utf8.ValidString(input.Skill) ||
		len(object) == 0 || object[0] != '{' || !utf8.Valid(object) || !json.Valid(object) {
		return applicationclient.InvokeResult{}, nil, errInvalidInvocation
	}
	return backend.dispatchInvocation(ctx, state, access.app, trustedCaller, input)
}

func admitInvocation(ctx context.Context, operations *ApplicationOperations, caller cloudauth.Caller, namespace string) (applicationAccess, *invocationRejection, error) {
	access, err := operations.requireAccess(ctx, caller, namespace, CallerPermission, true)
	switch {
	case err != nil:
		return applicationAccess{}, nil, err
	case access.app.State == ApplicationDeleting:
		return applicationAccess{}, &invocationRejection{http.StatusConflict, string(ApplicationDeleting), "Application is deleting."}, nil
	case !access.app.RequestsEnabled:
		return applicationAccess{}, &invocationRejection{http.StatusServiceUnavailable, "requests_disabled", "Requests are disabled for this application."}, nil
	default:
		return access, nil, nil
	}
}

func (backend *Backend) dispatchInvocation(ctx context.Context, state *RuntimeState, app Application, caller applicationclient.InvokeCaller,
	input invocationInput,
) (applicationclient.InvokeResult, *invocationRejection, error) {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	_, err := currentConfirmedPublication(query, state.DB, app.Namespace)
	cancel()
	if errors.Is(err, sql.ErrNoRows) {
		return applicationclient.InvokeResult{}, &invocationRejection{http.StatusConflict, "not_yet_published", "Application has no confirmed publication."}, nil
	}
	if err != nil {
		return applicationclient.InvokeResult{}, nil, err
	}
	target, ok := backend.InvokeTarget(app.Namespace)
	if !ok {
		return applicationclient.InvokeResult{}, &invocationRejection{http.StatusServiceUnavailable, "no_eligible_engine", "No eligible engine is available."}, nil
	}
	result := target.Client.Invoke(ctx, applicationclient.InvokeRequest{
		Namespace: app.Namespace,
		Skill:     input.Skill,
		Input:     input.Input,
		Caller:    caller,
	}, state.Startup.MissionTimeout.EngineInvokeBudget())
	return result, nil, nil
}
