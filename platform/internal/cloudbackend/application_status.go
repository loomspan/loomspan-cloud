package cloudbackend

import (
	"context"
	"database/sql"
	"errors"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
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
	State            ApplicationState         `json:"state"`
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
	admitted, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return applicationStatusView{}, err
	}
	app, currentVersion, latest, last, err := readApplicationLifecycle(ctx, state.DB, namespace)
	if err != nil {
		return applicationStatusView{}, err
	}
	if app.historyID != admitted.historyID {
		return applicationStatusView{}, ErrApplicationNotFound
	}
	var active *applicationclient.NamespacePublication
	if latest != nil && app.State == ApplicationActive {
		active = backend.freshNamespacePublication(ctx, namespace)
		if active != nil && !ownsObservedPublication(ctx, state.DB, app, active.PublicationVersion) {
			active = nil
		}
	}
	status := applicationStatusView{
		ApplicationID:    namespace,
		State:            app.State,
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
	return scopedApplicationRead(ctx, state.Applications, app, status, nil)
}

// The engine can activate a first publication before Go confirms its receipt.
// Only show observed settings for versions this creation could have dispatched.
func ownsObservedPublication(ctx context.Context, db *sql.DB, app Application, version *string) bool {
	if version == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	var owned bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cloud_applications a
		JOIN cloud_publication_requests p ON p.namespace = a.namespace
		WHERE a.namespace = $1 AND a.history_id = $2 AND a.lifecycle_state = 'Active'
		AND p.target_version = $3 AND p.dispatch_possible)`, app.Namespace, app.historyID, *version).Scan(&owned)
	return err == nil && owned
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
