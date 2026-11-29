package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

type ApplicationState string

const (
	ApplicationActive   ApplicationState = "Active"
	ApplicationDeleting ApplicationState = "Deleting"
)

type Application struct {
	Namespace                   string
	OwnerID                     int64
	Slug                        string
	CreatedAt                   time.Time
	State                       ApplicationState
	RequestsEnabled             bool
	CurrentPublicationRequestID *string
	CurrentStagedRevision       *string
	ExecutionViewsEnabled       bool
	TracePersistence            string
	MissionTimeoutOverride      *time.Duration
}

type ApplicationPermission uint8

const (
	ManagerPermission ApplicationPermission = iota + 1
	CallerPermission
)

var (
	ErrApplicationNotFound = errors.New("application not found")
	ErrApplicationAccess   = errors.New("could not verify access to the application")
	errApplicationData     = errors.New("application data unavailable")
)

type slugError string

func (err slugError) Error() string { return string(err) }

type applicationStore interface {
	create(context.Context, string, string) (Application, bool, error)
	findOwned(context.Context, string, string) (Application, error)
}

// ApplicationOperations is the shared application authorization boundary.
type ApplicationOperations struct{ store applicationStore }

func (operations *ApplicationOperations) CreateApplication(ctx context.Context, caller cloudauth.Caller, slug string) (Application, bool, error) {
	if caller.Email() == "" {
		return Application{}, false, cloudauth.ErrInvalidCredential
	}
	return operations.store.create(ctx, caller.Email(), slug)
}

// RequireApplication reads current permission and returns the application
// snapshot, including lifecycle state, only to an authorized caller.
func (operations *ApplicationOperations) RequireApplication(ctx context.Context, caller cloudauth.Caller, namespace string, permission ApplicationPermission) (Application, error) {
	if caller.Email() == "" {
		return Application{}, cloudauth.ErrInvalidCredential
	}
	if permission != ManagerPermission && permission != CallerPermission {
		return Application{}, fmt.Errorf("unsupported application permission %d", permission)
	}
	app, err := operations.store.findOwned(ctx, caller.Email(), namespace)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Application{}, ErrApplicationNotFound
	case err != nil:
		return Application{}, fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	default:
		return app, nil
	}
}

type postgresApplicationStore struct{ db *sql.DB }

const applicationColumns = `a.namespace, a.owner_id, a.slug, a.created_at, a.lifecycle_state,
	a.requests_enabled, a.current_publication_request_id, a.current_staged_revision, a.execution_views_enabled, a.trace_persistence,
	a.mission_timeout_override_ns`

func (store postgresApplicationStore) findOwned(ctx context.Context, email, namespace string) (Application, error) {
	return findOwnedApplication(ctx, store.db, email, namespace)
}

func findOwnedApplication(ctx context.Context, query stagingQuery, email, namespace string) (Application, error) {
	return scanApplication(query.QueryRowContext(ctx, `SELECT `+applicationColumns+`
		FROM cloud_applications AS a JOIN cloud_owners AS o ON a.owner_id = o.id
		WHERE a.namespace = $1 AND o.email = $2`, namespace, email))
}

func (store postgresApplicationStore) create(ctx context.Context, email, slug string) (Application, bool, error) {
	tx, err := store.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Application{}, false, fmt.Errorf("%w: begin creation: %w", errApplicationData, err)
	}
	defer tx.Rollback()

	ownerID, err := getOrCreateOwner(ctx, tx, email)
	if err != nil {
		return Application{}, false, fmt.Errorf("%w: get or create owner: %w", errApplicationData, err)
	}
	prefix := "u" + strconv.FormatInt(ownerID, 10) + "-"
	namespace := prefix + slug
	if limit := cloudidentity.MaxApplicationNamespaceLength; len(namespace) > limit {
		return Application{}, false, slugError(fmt.Sprintf("Slug must contain at most %d characters for this owner.", limit-len(prefix)))
	}
	if !cloudidentity.ValidApplicationNamespace(namespace) {
		return Application{}, false, slugError("Slug does not produce a valid application namespace.")
	}

	const lookup = `SELECT ` + applicationColumns + ` FROM cloud_applications AS a WHERE a.owner_id = $1 AND a.slug = $2`
	app, err := scanApplication(tx.QueryRowContext(ctx, lookup, ownerID, slug))
	existing := err == nil
	if errors.Is(err, sql.ErrNoRows) {
		app, err = scanApplication(tx.QueryRowContext(ctx, `INSERT INTO cloud_applications AS a (namespace, owner_id, slug)
			VALUES ($1, $2, $3) ON CONFLICT (owner_id, slug) DO NOTHING RETURNING `+applicationColumns, namespace, ownerID, slug))
		if errors.Is(err, sql.ErrNoRows) {
			// A separate statement gets a snapshot that sees the concurrent commit.
			app, err = scanApplication(tx.QueryRowContext(ctx, lookup, ownerID, slug))
			existing = true
		}
	}
	if err != nil {
		return Application{}, false, fmt.Errorf("%w: get or create application: %w", errApplicationData, err)
	}
	if err := tx.Commit(); err != nil {
		return Application{}, false, fmt.Errorf("%w: commit creation: %w", errApplicationData, err)
	}
	return app, existing, nil
}

func getOrCreateOwner(ctx context.Context, tx *sql.Tx, email string) (int64, error) {
	const lookup = `SELECT id FROM cloud_owners WHERE email = $1`
	var id int64
	err := tx.QueryRowContext(ctx, lookup, email).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `INSERT INTO cloud_owners (email) VALUES ($1)
			ON CONFLICT (email) DO NOTHING RETURNING id`, email).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.QueryRowContext(ctx, lookup, email).Scan(&id)
		}
	}
	return id, err
}

func scanApplication(row *sql.Row) (Application, error) {
	var app Application
	err := row.Scan(&app.Namespace, &app.OwnerID, &app.Slug, &app.CreatedAt, &app.State,
		&app.RequestsEnabled, &app.CurrentPublicationRequestID, &app.CurrentStagedRevision, &app.ExecutionViewsEnabled, &app.TracePersistence,
		&app.MissionTimeoutOverride)
	return app, err
}
