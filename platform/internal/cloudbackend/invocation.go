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
	app, rejection, err := admitInvocation(ctx, state.Applications, caller, namespace)
	if err != nil || rejection != nil {
		return applicationclient.InvokeResult{}, rejection, err
	}
	input, err := read()
	if err != nil {
		return applicationclient.InvokeResult{}, nil, err
	}
	object := bytes.TrimSpace(input.Input)
	if strings.TrimSpace(input.Skill) == "" || !utf8.ValidString(input.Skill) ||
		len(object) == 0 || object[0] != '{' || !utf8.Valid(object) || !json.Valid(object) {
		return applicationclient.InvokeResult{}, nil, errInvalidInvocation
	}
	return backend.dispatchInvocation(ctx, state, app, caller, input)
}

func admitInvocation(ctx context.Context, operations *ApplicationOperations, caller cloudauth.Caller, namespace string) (Application, *invocationRejection, error) {
	app, err := operations.RequireApplication(ctx, caller, namespace, CallerPermission)
	switch {
	case err != nil:
		return Application{}, nil, err
	case app.State == ApplicationDeleting:
		return Application{}, &invocationRejection{http.StatusConflict, string(ApplicationDeleting), "Application is deleting."}, nil
	case !app.RequestsEnabled:
		return Application{}, &invocationRejection{http.StatusServiceUnavailable, "requests_disabled", "Requests are disabled for this application."}, nil
	default:
		return app, nil, nil
	}
}

func (backend *Backend) dispatchInvocation(ctx context.Context, state *RuntimeState, app Application, caller cloudauth.Caller,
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
		Caller:    applicationclient.InvokeCaller{Issuer: "loomspan-cloud", Subject: caller.Email(), Roles: []string{}},
	}, state.Startup.MissionTimeout.EngineInvokeBudget())
	return result, nil, nil
}
