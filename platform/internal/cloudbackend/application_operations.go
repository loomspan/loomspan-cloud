package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

func (operations *ApplicationOperations) requireActiveApplication(ctx context.Context, caller cloudauth.Caller, namespace string, permission ApplicationPermission) (Application, error) {
	app, err := operations.RequireApplication(ctx, caller, namespace, permission)
	if err == nil && app.State == ApplicationDeleting {
		return Application{}, errApplicationDeleting
	}
	return app, err
}

func (operations *ApplicationOperations) admitWrite(ctx context.Context, caller cloudauth.Caller, namespace string, permission ApplicationPermission) (Application, *applicationAdmission, func(), error) {
	app, err := operations.requireActiveApplication(ctx, caller, namespace, permission)
	if err != nil {
		return Application{}, nil, nil, err
	}
	entry, unlock := operations.admissions.lock(namespace)
	defer unlock()
	attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	current, err := operations.store.findCurrent(attempt, namespace)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Application{}, nil, nil, ErrApplicationNotFound
	case err != nil:
		return Application{}, nil, nil, fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	case current.historyID != app.historyID || current.OwnerID != app.OwnerID:
		return Application{}, nil, nil, ErrApplicationNotFound
	case current.State == ApplicationDeleting:
		return Application{}, nil, nil, errApplicationDeleting
	default:
		return current, entry, entry.hold(), nil
	}
}

func (state *RuntimeState) Stage(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[[]byte]) (stageResult, error) {
	app, admission, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return stageResult{}, err
	}
	defer release()
	data, err := read()
	if err != nil {
		return stageResult{}, err
	}
	return state.staging.stage(ctx, app, caller, data, admission)
}

type promotionSelection struct {
	SourceApplicationID string `json:"sourceApplicationId"`
	PublicationVersion  string `json:"publicationVersion"`
}

type promotionSourceError struct{ error }

func (err promotionSourceError) Unwrap() error { return err.error }

func (state *RuntimeState) Promote(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[promotionSelection]) (stageResult, error) {
	destination, admission, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return stageResult{}, err
	}
	defer release()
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
	if source.Namespace != destination.Namespace {
		if err := state.Applications.requireSameCreation(ctx, source); err != nil {
			return stageResult{}, err
		}
	}
	data, err := publicationpack.RewriteNamespace(source.Namespace, destination.Namespace, pack.data)
	if err != nil {
		return stageResult{}, err
	}
	return state.staging.stage(ctx, destination, caller, data, admission)
}

func (state *RuntimeState) Validate(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) (stageResult, error) {
	app, admission, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return stageResult{}, err
	}
	defer release()
	id, err := read()
	if err != nil {
		return stageResult{}, err
	}
	if strings.TrimSpace(id) == "" {
		return stageResult{}, invalidApplicationInput("Send one JSON object with a stagedRevisionId string.")
	}
	return state.staging.revalidate(ctx, app, id, admission)
}

func (state *RuntimeState) Publish(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[publishSelection]) (publicationReceipt, error) {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return publicationReceipt{}, err
	}
	defer release()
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
	defer state.Applications.admissions.holdHistory(app.historyID)()
	return state.publications.publish(ctx, app, caller.Email(), selection, release)
}

func (state *RuntimeState) Restart(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[struct{}]) (publicationReceipt, error) {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return publicationReceipt{}, err
	}
	defer release()
	if err := state.publications.store.activeRequest(ctx, namespace); err != nil {
		return publicationReceipt{}, err
	}
	if _, err := read(); err != nil {
		return publicationReceipt{}, err
	}
	defer state.Applications.admissions.holdHistory(app.historyID)()
	return state.publications.restart(ctx, app, caller.Email(), release)
}

func (state *RuntimeState) PublicationRequest(ctx context.Context, caller cloudauth.Caller, namespace, id string) (publicationReceipt, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return publicationReceipt{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	receipt, err := state.publications.store.readReceipt(ctx, namespace, id)
	return scopedApplicationRead(ctx, state.Applications, app, receipt, err)
}

func (state *RuntimeState) LatestOperation(ctx context.Context, caller cloudauth.Caller, namespace string) (latestOperationView, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return latestOperationView{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	latest, err := readLatestPublication(ctx, state.DB, namespace)
	return scopedApplicationRead(ctx, state.Applications, app, latestOperationView{LatestOperation: latest}, err)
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
	history, err := state.packHistory.list(ctx, app, includeValidation)
	return scopedApplicationRead(ctx, state.Applications, app, history, err)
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
	file, err := state.packHistory.download(ctx, app, selector)
	return scopedApplicationRead(ctx, state.Applications, app, file, err)
}

var errHistoryUnavailable = errors.New("Could not read the application history. Retry the request.")

func (state *RuntimeState) ApplicationOperationsLog(ctx context.Context, caller cloudauth.Caller, namespace string,
	read operationInput[operationsSearch],
) (historyPage[operationLogEntry], error) {
	return authorizedHistoryPage(ctx, state, caller, namespace, operationsHistory, read, state.history.operationsPage)
}

func (state *RuntimeState) ApplicationInvocationHistory(ctx context.Context, caller cloudauth.Caller, namespace string,
	read operationInput[invocationSearch],
) (invocationHistoryPage, error) {
	return authorizedHistoryPage(ctx, state, caller, namespace, invocationsHistory, read, state.history.invocationPage)
}

func authorizedHistoryPage[Search, Entry any](ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string,
	kind historyKind, read operationInput[Search], load func(context.Context, string, Search) (historyPage[Entry], error),
) (historyPage[Entry], error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return historyPage[Entry]{}, err
	}
	search, err := read()
	if err != nil {
		return historyPage[Entry]{}, err
	}
	page, err := load(ctx, app.historyID, search)
	var invalid invalidApplicationInput
	if err != nil && !errors.As(err, &invalid) {
		state.logger.Warn("Cloud application history read unavailable", "namespace", app.Namespace, "history", kind, "error", err)
		return historyPage[Entry]{}, errHistoryUnavailable
	}
	return page, err
}

type configuredVariable struct {
	Name       string `json:"name"`
	Configured bool   `json:"configured"`
}

type variableEdit struct{ name, value string }

func (state *RuntimeState) ListApplicationVariables(ctx context.Context, caller cloudauth.Caller, namespace string) ([]configuredVariable, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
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
	return scopedApplicationRead(ctx, state.Applications, app, variables, nil)
}

func (state *RuntimeState) SetApplicationVariable(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[variableEdit]) error {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	defer release()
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
	return state.variables.set(ctx, app, caller.Email(), edit.name, edit.value)
}

func (state *RuntimeState) RemoveApplicationVariable(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) error {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	defer release()
	name, err := read()
	if err != nil {
		return err
	}
	if publicationpack.VariableNameError(name) != "" {
		return errInvalidVariableName
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	return state.variables.remove(ctx, app, caller.Email(), name)
}

func (state *RuntimeState) SetApplicationRequests(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[bool]) error {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	defer release()
	enabled, err := read()
	if err != nil {
		return err
	}
	changed, err := setRequestsEnabled(ctx, state.DB, app, enabled)
	if err == nil && changed {
		action := "requests_disabled"
		if enabled {
			action = "requests_enabled"
		}
		state.history.appendOperation(ctx, app, operationLogEntry{Actor: caller.Email(), At: time.Now(), Action: action})
	}
	return err
}

func (state *RuntimeState) SetApplicationTracePolicy(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) error {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	defer release()
	policy, err := read()
	if err != nil {
		return err
	}
	return setTracePersistencePolicy(ctx, state.DB, app, policy)
}

func (state *RuntimeState) SetApplicationMissionTimeout(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[*string]) error {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	defer release()
	override, err := read()
	if err != nil {
		return err
	}
	return setMissionTimeoutOverride(ctx, state.DB, app, state.Startup.MissionTimeout, override)
}
