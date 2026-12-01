package cloudbackend

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

// operationInput defers transport decoding until after admission. Callers with
// typed arguments use inputValue so both paths share semantic validation.
type operationInput[T any] func() (T, error)

func inputValue[T any](value T) operationInput[T] {
	return func() (T, error) { return value, nil }
}

func (operations *ApplicationOperations) admitWrite(ctx context.Context, caller cloudauth.Caller, namespace string, permission ApplicationPermission) (Application, error) {
	app, err := operations.RequireApplication(ctx, caller, namespace, permission)
	if err == nil && app.State == ApplicationDeleting {
		return Application{}, errApplicationDeleting
	}
	return app, err
}

func (state *RuntimeState) Stage(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[[]byte]) (stageResult, error) {
	app, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return stageResult{}, err
	}
	data, err := read()
	if err != nil {
		return stageResult{}, err
	}
	return state.staging.stage(ctx, app, caller, data)
}

type promotionSelection struct {
	SourceApplicationID string `json:"sourceApplicationId"`
	PublicationVersion  string `json:"publicationVersion"`
}

type promotionSourceError struct{ error }

func (err promotionSourceError) Unwrap() error { return err.error }

func (state *RuntimeState) Promote(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[promotionSelection]) (stageResult, error) {
	destination, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return stageResult{}, err
	}
	selection, err := read()
	if err != nil {
		return stageResult{}, err
	}
	if strings.TrimSpace(selection.SourceApplicationID) == "" || strings.TrimSpace(selection.PublicationVersion) == "" {
		return stageResult{}, invalidApplicationInput("Supply a nonblank sourceApplicationId and publicationVersion.")
	}
	source := destination
	if selection.SourceApplicationID != destination.Namespace {
		source, err = state.Applications.RequireApplication(ctx, caller, selection.SourceApplicationID, ManagerPermission)
		if err != nil {
			return stageResult{}, err
		}
	}
	pack, err := state.packHistory.download(ctx, source, packSelector{kind: publishedPackSelector, id: selection.PublicationVersion})
	if err != nil {
		return stageResult{}, promotionSourceError{err}
	}
	data, err := publicationpack.RewriteNamespace(source.Namespace, destination.Namespace, pack.data)
	if err != nil {
		return stageResult{}, err
	}
	return state.staging.stage(ctx, destination, caller, data)
}

func (state *RuntimeState) Validate(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) (stageResult, error) {
	app, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return stageResult{}, err
	}
	id, err := read()
	if err != nil {
		return stageResult{}, err
	}
	if strings.TrimSpace(id) == "" {
		return stageResult{}, invalidApplicationInput("Send one JSON object with a stagedRevisionId string.")
	}
	return state.staging.revalidate(ctx, app, id)
}

func (state *RuntimeState) Publish(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[publishSelection]) (publicationReceipt, error) {
	if _, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission); err != nil {
		return publicationReceipt{}, err
	}
	if err := state.publications.store.activeRequest(ctx, namespace); err != nil {
		return publicationReceipt{}, err
	}
	selection, err := read()
	if err != nil {
		return publicationReceipt{}, err
	}
	if strings.TrimSpace(selection.selectedRevisionID) == "" {
		return publicationReceipt{}, invalidApplicationInput("Send one JSON object with a selectedRevisionId string.")
	}
	if selection.currentStagedRevisionID != "" && strings.TrimSpace(selection.currentStagedRevisionID) == "" {
		return publicationReceipt{}, invalidApplicationInput("Send currentStagedRevisionId as a nonblank string when confirming a selection.")
	}
	return state.publications.publish(ctx, namespace, caller.Email(), selection)
}

func (state *RuntimeState) Restart(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[struct{}]) (publicationReceipt, error) {
	if _, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission); err != nil {
		return publicationReceipt{}, err
	}
	if err := state.publications.store.activeRequest(ctx, namespace); err != nil {
		return publicationReceipt{}, err
	}
	if _, err := read(); err != nil {
		return publicationReceipt{}, err
	}
	return state.publications.restart(ctx, namespace, caller.Email())
}

func (state *RuntimeState) PublicationRequest(ctx context.Context, caller cloudauth.Caller, namespace, id string) (publicationReceipt, error) {
	if _, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission); err != nil {
		return publicationReceipt{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	return state.publications.store.readReceipt(ctx, namespace, id)
}

func (state *RuntimeState) LatestOperation(ctx context.Context, caller cloudauth.Caller, namespace string) (latestOperationView, error) {
	if _, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission); err != nil {
		return latestOperationView{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	latest, err := readLatestPublication(ctx, state.DB, namespace)
	return latestOperationView{LatestOperation: latest}, err
}

func (state *RuntimeState) ListRetainedPacks(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[bool]) (retainedPackHistory, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return retainedPackHistory{}, err
	}
	includeValidation, err := read()
	if err != nil {
		return retainedPackHistory{}, err
	}
	return state.packHistory.list(ctx, app, includeValidation)
}

func (state *RuntimeState) DownloadRetainedPack(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[packSelector]) (retainedPackDownload, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return retainedPackDownload{}, err
	}
	selector, err := read()
	if err != nil {
		return retainedPackDownload{}, err
	}
	if selector.id == "" || (selector.kind != stagedPackSelector && selector.kind != publishedPackSelector) {
		return retainedPackDownload{}, errInvalidPackSelector
	}
	return state.packHistory.download(ctx, app, selector)
}

func (state *RuntimeState) ApplicationOperationsLog(ctx context.Context, caller cloudauth.Caller, namespace string) ([]operationLogEntry, error) {
	if _, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission); err != nil {
		return nil, err
	}
	return state.operationsLog.read(namespace)
}

func (state *RuntimeState) ApplicationInvocationHistory(ctx context.Context, caller cloudauth.Caller, namespace string,
	read operationInput[*string],
) (invocationHistoryPage, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return invocationHistoryPage{}, err
	}
	cursor, err := read()
	if err != nil {
		return invocationHistoryPage{}, err
	}
	page, err := state.invocationLog.page(app.Namespace, cursor)
	if err != nil && !errors.Is(err, errInvocationHistoryCursor) {
		state.logger.Warn("Cloud application invocation log read unavailable", "namespace", app.Namespace, "error", err)
		return invocationHistoryPage{}, errInvocationHistoryUnavailable
	}
	return page, err
}

type configuredVariable struct {
	Name       string `json:"name"`
	Configured bool   `json:"configured"`
}

type variableEdit struct{ name, value string }

func (state *RuntimeState) ListApplicationVariables(ctx context.Context, caller cloudauth.Caller, namespace string) ([]configuredVariable, error) {
	if _, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	names, err := state.variables.configuredNames(ctx, namespace)
	if err != nil {
		return nil, err
	}
	variables := make([]configuredVariable, 0, len(names))
	for _, name := range names {
		variables = append(variables, configuredVariable{Name: name, Configured: true})
	}
	return variables, nil
}

func (state *RuntimeState) SetApplicationVariable(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[variableEdit]) error {
	if _, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission); err != nil {
		return err
	}
	edit, err := read()
	if err != nil {
		return err
	}
	if publicationpack.VariableNameError(edit.name) != "" {
		return errInvalidVariableName
	}
	if publicationpack.BlankValue(edit.value) {
		return errInvalidVariableValue
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	return state.variables.set(ctx, namespace, caller.Email(), edit.name, edit.value)
}

func (state *RuntimeState) RemoveApplicationVariable(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) error {
	if _, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission); err != nil {
		return err
	}
	name, err := read()
	if err != nil {
		return err
	}
	if publicationpack.VariableNameError(name) != "" {
		return errInvalidVariableName
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	return state.variables.remove(ctx, namespace, caller.Email(), name)
}

func (state *RuntimeState) SetApplicationRequests(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[bool]) error {
	if _, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission); err != nil {
		return err
	}
	enabled, err := read()
	if err != nil {
		return err
	}
	changed, err := setRequestsEnabled(ctx, state.DB, namespace, enabled)
	if err == nil && changed {
		action := "requests_disabled"
		if enabled {
			action = "requests_enabled"
		}
		state.operationsLog.append(namespace, operationLogEntry{Actor: caller.Email(), At: time.Now(), Action: action})
	}
	return err
}

func (state *RuntimeState) SetApplicationTracePolicy(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) error {
	if _, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission); err != nil {
		return err
	}
	policy, err := read()
	if err != nil {
		return err
	}
	return setTracePersistencePolicy(ctx, state.DB, namespace, policy)
}

func (state *RuntimeState) SetApplicationMissionTimeout(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[*string]) error {
	if _, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission); err != nil {
		return err
	}
	override, err := read()
	if err != nil {
		return err
	}
	return setMissionTimeoutOverride(ctx, state.DB, namespace, state.Startup.MissionTimeout, override)
}
