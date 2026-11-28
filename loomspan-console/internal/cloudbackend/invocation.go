package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudauth"
)

type invocationRejection struct {
	status  int
	reason  string
	message string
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

func (backend *Backend) invoke(ctx context.Context, db *sql.DB, app Application, caller cloudauth.Caller,
	skill string, input json.RawMessage,
) (applicationclient.InvokeResult, *invocationRejection, error) {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	_, err := currentConfirmedPublication(query, db, app.Namespace)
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
		Skill:     skill,
		Input:     input,
		Caller:    applicationclient.InvokeCaller{Issuer: "loomspan-cloud", Subject: caller.Email(), Roles: []string{}},
	})
	return result, nil, nil
}
