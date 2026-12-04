package cloudbackend

import (
	"context"
	"net/http"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

const executionViewsPath = createApplicationPath + "/{applicationId}/settings/execution-views"

type executionViewsSetting struct {
	Enabled bool `json:"executionViewsEnabled"`
}

func (state *RuntimeState) GetApplicationExecutionViews(ctx context.Context, caller cloudauth.Caller, namespace string) (executionViewsSetting, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	return executionViewsSetting{Enabled: app.ExecutionViewsEnabled}, err
}

func (state *RuntimeState) SetApplicationExecutionViews(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[bool]) error {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	defer release()
	enabled, err := read()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := state.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := lockAdmittedApplication(ctx, tx, app); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET execution_views_enabled = $2 WHERE namespace = $1", namespace, enabled); err != nil {
		return err
	}
	return tx.Commit()
}

func (backend *Backend) getApplicationExecutionViews(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	setting, err := state.GetApplicationExecutionViews(request.Context(), caller, request.PathValue("applicationId"))
	if err != nil {
		writeOperationError(writer, state.logger, err)
		return
	}
	writeJSON(writer, http.StatusOK, setting)
}

func (backend *Backend) setApplicationExecutionViews(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.SetApplicationExecutionViews(request.Context(), caller, request.PathValue("applicationId"), func() (bool, error) {
		var body struct {
			Enabled *bool `json:"executionViewsEnabled"`
		}
		const malformed = invalidApplicationInput("Send one JSON object with an executionViewsEnabled boolean.")
		if err := decodeSetting(writer, request, &body, "Send the execution views setting as application/json.", malformed); err != nil {
			return false, err
		}
		if body.Enabled == nil {
			return false, malformed
		}
		return *body.Enabled, nil
	})
	writeSettingResult(writer, request, state, err, "application execution views setting")
}
