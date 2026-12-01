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
	CallerPermission ApplicationPermission = iota + 1
	ManagerPermission
	OwnerPermission
)

type ApplicationRole string

const (
	OwnerRole   ApplicationRole = "Owner"
	ManagerRole ApplicationRole = "Manager"
	CallerRole  ApplicationRole = "Caller"
)

func (role ApplicationRole) permission() ApplicationPermission {
	switch role {
	case OwnerRole:
		return OwnerPermission
	case ManagerRole:
		return ManagerPermission
	case CallerRole:
		return CallerPermission
	default:
		return 0
	}
}

var (
	ErrApplicationNotFound  = errors.New("application not found")
	ErrApplicationAccess    = errors.New("could not verify access to the application")
	ErrApplicationForbidden = errors.New("application permission denied")
	errApplicationData      = errors.New("application data unavailable")
)

type slugError string

func (err slugError) Error() string { return string(err) }

type applicationStore interface {
	create(context.Context, string, string) (Application, bool, error)
	findAccessible(context.Context, string, string) (Application, ApplicationRole, error)
	discover(context.Context, string) ([]applicationDiscovery, error)
	listMembers(context.Context, string) ([]applicationMember, error)
	changeMember(context.Context, string, string, *ApplicationRole) (*ApplicationRole, bool, error)
}

// ApplicationOperations is the shared application authorization boundary.
type ApplicationOperations struct {
	store        applicationStore
	publicOrigin string
	log          *operationsLog
}

func (operations *ApplicationOperations) CreateApplication(ctx context.Context, caller cloudauth.Caller, slug string) (Application, bool, error) {
	if caller.Email() == "" {
		return Application{}, false, cloudauth.ErrInvalidCredential
	}
	app, existing, err := operations.store.create(ctx, caller.Email(), slug)
	if err == nil && app.State == ApplicationDeleting {
		return app, existing, errApplicationDeleting
	}
	return app, existing, err
}

// RequireApplication reads current permission and returns the application
// snapshot, including lifecycle state, only to an authorized caller.
func (operations *ApplicationOperations) RequireApplication(ctx context.Context, caller cloudauth.Caller, namespace string, permission ApplicationPermission) (Application, error) {
	if caller.Email() == "" {
		return Application{}, cloudauth.ErrInvalidCredential
	}
	if permission < CallerPermission || permission > OwnerPermission {
		return Application{}, fmt.Errorf("unsupported application permission %d", permission)
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	app, role, err := operations.store.findAccessible(ctx, caller.Email(), namespace)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Application{}, ErrApplicationNotFound
	case err != nil:
		return Application{}, fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	case role.permission() == 0:
		return Application{}, fmt.Errorf("%w: invalid application role", ErrApplicationAccess)
	case role.permission() < permission:
		return Application{}, ErrApplicationForbidden
	default:
		return app, nil
	}
}

type postgresApplicationStore struct{ db *sql.DB }

const applicationColumns = `a.namespace, a.owner_id, a.slug, a.created_at, a.lifecycle_state,
	a.requests_enabled, a.current_publication_request_id, a.current_staged_revision, a.execution_views_enabled, a.trace_persistence,
	a.mission_timeout_override_ns`

const accessibleApplicationRole = "CASE WHEN o.email = $2 THEN 'Owner' ELSE m.role END"
const accessibleApplicationJoin = ` FROM cloud_applications AS a JOIN cloud_owners AS o ON a.owner_id = o.id
	LEFT JOIN cloud_application_memberships AS m ON m.namespace = a.namespace AND m.email = $2 `

func (store postgresApplicationStore) findAccessible(ctx context.Context, email, namespace string) (Application, ApplicationRole, error) {
	var role ApplicationRole
	app, err := scanApplicationWithRole(store.db.QueryRowContext(ctx, "SELECT "+applicationColumns+", "+accessibleApplicationRole+
		accessibleApplicationJoin+"WHERE a.namespace = $1 AND (o.email = $2 OR m.email IS NOT NULL)", namespace, email), &role)
	return app, role, err
}

func findApplication(ctx context.Context, query stagingQuery, namespace string) (Application, error) {
	return scanApplication(query.QueryRowContext(ctx, `SELECT `+applicationColumns+`
		FROM cloud_applications AS a WHERE a.namespace = $1`, namespace))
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
	return scanApplicationWithRole(row, nil)
}

func scanApplicationWithRole(row *sql.Row, role *ApplicationRole) (Application, error) {
	var app Application
	fields := []any{&app.Namespace, &app.OwnerID, &app.Slug, &app.CreatedAt, &app.State,
		&app.RequestsEnabled, &app.CurrentPublicationRequestID, &app.CurrentStagedRevision, &app.ExecutionViewsEnabled, &app.TracePersistence,
		&app.MissionTimeoutOverride}
	if role != nil {
		fields = append(fields, role)
	}
	return app, row.Scan(fields...)
}
