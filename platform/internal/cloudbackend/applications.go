package cloudbackend

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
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
	historyID                   string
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

type applicationAccess struct {
	app        Application
	role       ApplicationRole
	skillRoles []string
}

type applicationStore interface {
	create(context.Context, string, string) (Application, bool, error)
	findAccessible(context.Context, string, string, bool) (applicationAccess, error)
	findCurrent(context.Context, string) (Application, error)
	discover(context.Context, string) ([]discoverableApplication, error)
	listMembers(context.Context, string) ([]applicationMember, error)
	changeMember(context.Context, Application, string, *ApplicationRole) (membershipChange, error)
	listSkillRoles(context.Context, string) ([]string, error)
	listSkillRoleGrants(context.Context, string, string) ([]string, error)
	changeSkillRole(context.Context, Application, string, bool) (skillRoleChange, error)
	changeSkillRoleGrant(context.Context, Application, skillRoleGrant, bool) (bool, error)
	listIntegrations(context.Context, string) ([]applicationIntegration, error)
	createIntegration(context.Context, Application, applicationIntegration) error
	issueIntegrationKey(context.Context, Application, string, string, [sha256.Size]byte) (integrationKey, error)
	revokeIntegrationKey(context.Context, Application, string, string) error
	admitIntegration(context.Context, string, [sha256.Size]byte) (admittedIntegration, error)
}

// ApplicationOperations is the shared application authorization boundary.
type ApplicationOperations struct {
	store        applicationStore
	publicOrigin string
	log          *applicationHistory
	admissions   applicationAdmissions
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
	access, err := operations.requireAccess(ctx, caller, namespace, permission, false)
	return access.app, err
}

// Namespace-based reads need to check that the authorized creation still owns
// the namespace after selecting the data. A deleted creation cannot reappear.
func (operations *ApplicationOperations) requireSameCreation(ctx context.Context, app Application) error {
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	current, err := operations.store.findCurrent(ctx, app.Namespace)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && current.historyID != app.historyID:
		return ErrApplicationNotFound
	case err != nil:
		return fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	default:
		return nil
	}
}

func scopedApplicationRead[T any](ctx context.Context, operations *ApplicationOperations, app Application, result T, readErr error) (T, error) {
	if err := operations.requireSameCreation(ctx, app); err != nil {
		var zero T
		return zero, err
	}
	return result, readErr
}

func (operations *ApplicationOperations) requireAccess(ctx context.Context, caller cloudauth.Caller, namespace string, permission ApplicationPermission, includeSkillRoles bool) (applicationAccess, error) {
	if caller.Email() == "" {
		return applicationAccess{}, cloudauth.ErrInvalidCredential
	}
	if permission < CallerPermission || permission > OwnerPermission {
		return applicationAccess{}, fmt.Errorf("unsupported application permission %d", permission)
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	access, err := operations.store.findAccessible(ctx, caller.Email(), namespace, includeSkillRoles)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return applicationAccess{}, ErrApplicationNotFound
	case err != nil:
		return applicationAccess{}, fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	case access.role.permission() == 0:
		return applicationAccess{}, fmt.Errorf("%w: invalid application role", ErrApplicationAccess)
	case access.role.permission() < permission:
		return applicationAccess{}, ErrApplicationForbidden
	default:
		return access, nil
	}
}

type postgresApplicationStore struct{ db *sql.DB }

const applicationColumns = `a.namespace, a.owner_id, a.slug, a.created_at, a.lifecycle_state,
	a.requests_enabled, a.current_publication_request_id, a.current_staged_revision, a.execution_views_enabled, a.trace_persistence,
	a.mission_timeout_override_ns, a.history_id::text`

const accessibleApplicationRole = "CASE WHEN o.email = $2 THEN 'Owner' ELSE m.role END"
const accessibleApplicationJoin = ` FROM cloud_applications AS a JOIN cloud_owners AS o ON a.owner_id = o.id
	LEFT JOIN cloud_application_memberships AS m ON m.namespace = a.namespace AND m.email = $2 `

const accessibleApplicationFilter = "WHERE a.namespace = $1 AND (o.email = $2 OR m.email IS NOT NULL)"

func (store postgresApplicationStore) findAccessible(ctx context.Context, email, namespace string, includeSkillRoles bool) (applicationAccess, error) {
	var access applicationAccess
	columns := applicationColumns + ", " + accessibleApplicationRole
	destinations := []any{&access.role}
	var grants []byte
	if includeSkillRoles {
		columns += ", " + skillRoleGrantsJSON
		destinations = append(destinations, &grants)
	}
	app, err := scanApplication(store.db.QueryRowContext(ctx, "SELECT "+columns+
		accessibleApplicationJoin+accessibleApplicationFilter, namespace, email), destinations...)
	if err != nil {
		return applicationAccess{}, err
	}
	access.app = app
	if includeSkillRoles {
		if err := json.Unmarshal(grants, &access.skillRoles); err != nil {
			return applicationAccess{}, fmt.Errorf("decode application skill roles: %w", err)
		}
	}
	return access, nil
}

func findApplication(ctx context.Context, query stagingQuery, namespace string) (Application, error) {
	return scanApplication(query.QueryRowContext(ctx, `SELECT `+applicationColumns+`
		FROM cloud_applications AS a WHERE a.namespace = $1`, namespace))
}

func (store postgresApplicationStore) findCurrent(ctx context.Context, namespace string) (Application, error) {
	return findApplication(ctx, store.db, namespace)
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

func scanApplication(row *sql.Row, extra ...any) (Application, error) {
	var app Application
	fields := []any{&app.Namespace, &app.OwnerID, &app.Slug, &app.CreatedAt, &app.State,
		&app.RequestsEnabled, &app.CurrentPublicationRequestID, &app.CurrentStagedRevision, &app.ExecutionViewsEnabled, &app.TracePersistence,
		&app.MissionTimeoutOverride, &app.historyID}
	return app, row.Scan(append(fields, extra...)...)
}
