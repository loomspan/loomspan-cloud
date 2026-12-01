package cloudbackend

import (
	"context"
	"database/sql"
	"errors"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

type latestOperationView struct {
	LatestOperation *publicationReceipt `json:"latestOperation"`
}

type restoreFailureView struct {
	Message string `json:"message"`
}

type tracePersistenceView struct {
	Saved  string  `json:"saved"`
	Active *string `json:"active"`
}

type applicationStatusView struct {
	ApplicationID    string                   `json:"applicationId"`
	RequestsEnabled  bool                     `json:"requestsEnabled"`
	ServingStatus    string                   `json:"servingStatus"`
	LatestOperation  *publicationReceipt      `json:"latestOperation"`
	LastConfirmation *publicationConfirmation `json:"lastConfirmation"`
	RestoreFailure   *restoreFailureView      `json:"restoreFailure"`
	MissionTimeout   missionTimeoutStatus     `json:"missionTimeout"`
	TracePersistence tracePersistenceView     `json:"tracePersistencePolicy"`
}

func readApplicationLifecycle(ctx context.Context, db *sql.DB, namespace string) (
	Application, string, *publicationReceipt, *publicationConfirmation, error,
) {
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return Application{}, "", nil, nil, err
	}
	defer tx.Rollback()
	app, err := findApplication(ctx, tx, namespace)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrApplicationNotFound
	}
	if err != nil {
		return Application{}, "", nil, nil, err
	}
	current, err := currentConfirmedPublication(ctx, tx, namespace)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Application{}, "", nil, nil, err
	}
	latest, err := readLatestPublication(ctx, tx, namespace)
	if err != nil {
		return Application{}, "", nil, nil, err
	}
	confirmation, err := lastPublicationConfirmation(ctx, tx, namespace)
	var last *publicationConfirmation
	switch {
	case err == nil:
		last = &confirmation
	case !errors.Is(err, sql.ErrNoRows):
		return Application{}, "", nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Application{}, "", nil, nil, err
	}
	return app, current.Version, latest, last, nil
}

func readLatestPublication(ctx context.Context, query stagingQuery, namespace string) (*publicationReceipt, error) {
	receipt, err := latestPublicationReceipt(ctx, query, namespace)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (backend *Backend) ApplicationStatus(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string) (applicationStatusView, error) {
	if _, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission); err != nil {
		return applicationStatusView{}, err
	}
	app, currentVersion, latest, last, err := readApplicationLifecycle(ctx, state.DB, namespace)
	if err != nil {
		return applicationStatusView{}, err
	}
	active := backend.freshNamespacePublication(ctx, namespace)
	status := applicationStatusView{
		ApplicationID:    namespace,
		RequestsEnabled:  app.RequestsEnabled,
		ServingStatus:    backend.applicationServingStatus(app, currentVersion),
		LatestOperation:  latest,
		LastConfirmation: last,
		MissionTimeout:   applicationMissionTimeoutStatus(app, state.Startup.MissionTimeout, active),
		TracePersistence: tracePersistenceView{Saved: app.TracePersistence},
	}
	if active != nil {
		status.TracePersistence.Active = &active.TracePersistencePolicy
	}
	if message := backend.placement.restoreDiagnostic(namespace, currentVersion); message != nil {
		status.RestoreFailure = &restoreFailureView{Message: *message}
	}
	return status, nil
}

func (backend *Backend) applicationServingStatus(app Application, currentVersion string) string {
	switch {
	case !app.RequestsEnabled:
		return "requests_disabled"
	case currentVersion == "":
		return "not_yet_published"
	case app.State == ApplicationDeleting:
		return "temporarily_unavailable"
	}
	if _, eligible := backend.InvokeTarget(app.Namespace); eligible {
		return "serving"
	}
	return "temporarily_unavailable"
}
