package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

const applicationDocumentationSuffix = "/openapi.json"

type applicationDiscovery struct {
	ApplicationID    string          `json:"applicationId"`
	Namespace        string          `json:"namespace"`
	Role             ApplicationRole `json:"role"`
	DocumentationURL string          `json:"documentationUrl"`
}

type discoverableApplication struct {
	namespace string
	role      ApplicationRole
	state     ApplicationState
}

type applicationMember struct {
	Email string          `json:"email"`
	Role  ApplicationRole `json:"role"`
}

type invalidApplicationInput string

func (err invalidApplicationInput) Error() string { return string(err) }

const errInvalidMember = invalidApplicationInput("Supply a nonblank email and an assignable role of Manager or Caller.")
const errOwnerImmutable = invalidApplicationInput("The application owner cannot be changed or removed.")

func normalizePublicOrigin(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Hostname() == "" || parsed.User != nil || parsed.Path != "" ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
		parsed.String() != raw {
		return "", errors.New("public origin must be an absolute HTTP(S) origin")
	}
	return parsed.String(), nil
}

func (operations *ApplicationOperations) ListApplications(ctx context.Context, caller cloudauth.Caller) ([]applicationDiscovery, error) {
	rows, err := operations.discoverApplications(ctx, caller)
	if err != nil {
		return nil, err
	}
	apps := make([]applicationDiscovery, 0, len(rows))
	for _, row := range rows {
		if operations.publicOrigin == "" {
			return nil, fmt.Errorf("%w: public origin unavailable", ErrApplicationAccess)
		}
		apps = append(apps, applicationDiscovery{
			ApplicationID: row.namespace, Namespace: row.namespace, Role: row.role,
			DocumentationURL: operations.publicOrigin + createApplicationPath + "/" +
				url.PathEscape(row.namespace) + applicationDocumentationSuffix,
		})
	}
	return apps, nil
}

func (operations *ApplicationOperations) discoverApplications(ctx context.Context, caller cloudauth.Caller) ([]discoverableApplication, error) {
	if caller.Email() == "" {
		return nil, cloudauth.ErrInvalidCredential
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	apps, err := operations.store.discover(ctx, caller.Email())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	}
	return apps, nil
}

func (operations *ApplicationOperations) ListMembers(ctx context.Context, caller cloudauth.Caller, namespace string) ([]applicationMember, error) {
	if _, err := operations.RequireApplication(ctx, caller, namespace, OwnerPermission); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	members, err := operations.store.listMembers(ctx, namespace)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errMembershipUnavailable, err)
	}
	return members, nil
}

func (operations *ApplicationOperations) SetMemberRole(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[applicationMember]) error {
	return operations.editMember(ctx, caller, namespace, read, false)
}

func (operations *ApplicationOperations) RemoveMember(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) error {
	return operations.editMember(ctx, caller, namespace, func() (applicationMember, error) {
		email, err := read()
		return applicationMember{Email: email}, err
	}, true)
}

var errMembershipUnavailable = errors.New("could not access application memberships")

func (operations *ApplicationOperations) editMember(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[applicationMember], remove bool) error {
	app, _, release, err := operations.admitWrite(ctx, caller, namespace, OwnerPermission)
	if err != nil {
		return err
	}
	defer release()
	member, err := read()
	if err != nil {
		return err
	}
	email := cloudidentity.NormalizeEmail(member.Email)
	if email == "" || !remove && member.Role != ManagerRole && member.Role != CallerRole {
		return errInvalidMember
	}
	var next *ApplicationRole
	if !remove {
		next = &member.Role
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	change, err := operations.store.changeMember(ctx, app, email, next)
	var invalid invalidApplicationInput
	switch {
	case errors.As(err, &invalid), errors.Is(err, errApplicationDeleting), errors.Is(err, ErrApplicationNotFound):
		return err
	case err != nil:
		return fmt.Errorf("%w: %w", errMembershipUnavailable, err)
	case !change.changed:
		return nil
	}
	action := "member_role_changed"
	switch {
	case change.previous == nil:
		action = "member_added"
	case next == nil:
		action = "member_removed"
	}
	at := time.Now().UTC()
	events := make([]operationHistoryEvent, 0, 1+len(change.revokedRoles))
	events = append(events, operationHistoryEvent{app: app, entry: operationLogEntry{
		Actor: caller.Email(), At: at, Action: action,
		Email: email, PreviousRole: change.previous, NewRole: next,
	}})
	for _, name := range change.revokedRoles {
		events = append(events, operationHistoryEvent{app: app, entry: operationLogEntry{
			Actor: caller.Email(), At: at, Action: "skill_role_revoked", Email: email, Name: name,
		}})
	}
	operations.log.appendOperations(ctx, events)
	return nil
}

func (store postgresApplicationStore) discover(ctx context.Context, email string) ([]discoverableApplication, error) {
	rows, err := store.db.QueryContext(ctx, `
		SELECT a.namespace, 'Owner' AS role, a.lifecycle_state FROM cloud_owners AS o
		JOIN cloud_applications AS a ON a.owner_id = o.id WHERE o.email = $1
		UNION ALL
		SELECT a.namespace, m.role, a.lifecycle_state FROM cloud_application_memberships AS m
		JOIN cloud_applications AS a ON a.namespace = m.namespace WHERE m.email = $1
		ORDER BY namespace`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := []discoverableApplication{}
	for rows.Next() {
		var app discoverableApplication
		if err := rows.Scan(&app.namespace, &app.role, &app.state); err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	return apps, rows.Err()
}

func (store postgresApplicationStore) listMembers(ctx context.Context, namespace string) ([]applicationMember, error) {
	rows, err := store.db.QueryContext(ctx, `
		SELECT o.email, 'Owner' AS role FROM cloud_applications AS a
		JOIN cloud_owners AS o ON o.id = a.owner_id WHERE a.namespace = $1
		UNION ALL
		SELECT email, role FROM cloud_application_memberships WHERE namespace = $1
		ORDER BY email`, namespace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []applicationMember{}
	for rows.Next() {
		var member applicationMember
		if err := rows.Scan(&member.Email, &member.Role); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

type membershipChange struct {
	previous     *ApplicationRole
	changed      bool
	revokedRoles []string
}

func (store postgresApplicationStore) changeMember(ctx context.Context, admitted Application, email string, next *ApplicationRole) (membershipChange, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return membershipChange{}, err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	app, err := lockAdmittedApplication(ctx, tx, admitted)
	if err != nil {
		return membershipChange{}, err
	}
	var ownerEmail string
	if err := tx.QueryRowContext(ctx, "SELECT email FROM cloud_owners WHERE id = $1", app.OwnerID).Scan(&ownerEmail); err != nil {
		return membershipChange{}, err
	}
	if email == ownerEmail {
		return membershipChange{}, errOwnerImmutable
	}
	var old ApplicationRole
	var change membershipChange
	switch err := tx.QueryRowContext(ctx, "SELECT role FROM cloud_application_memberships WHERE namespace = $1 AND email = $2", namespace, email).Scan(&old); {
	case err == nil:
		change.previous = &old
	case !errors.Is(err, sql.ErrNoRows):
		return membershipChange{}, err
	}
	switch {
	case next == nil && change.previous == nil, next != nil && change.previous != nil && *next == *change.previous:
		return change, nil
	case next == nil:
		change.revokedRoles, err = readSkillRoleStrings(tx.QueryContext(ctx,
			"DELETE FROM cloud_application_skill_role_grants WHERE namespace = $1 AND email = $2 RETURNING name", namespace, email))
		if err != nil {
			return membershipChange{}, err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM cloud_application_memberships WHERE namespace = $1 AND email = $2", namespace, email)
	default:
		_, err = tx.ExecContext(ctx, `INSERT INTO cloud_application_memberships (namespace, email, role) VALUES ($1, $2, $3)
			ON CONFLICT (namespace, email) DO UPDATE SET role = EXCLUDED.role`, namespace, email, *next)
	}
	if err != nil {
		return membershipChange{}, err
	}
	if err := tx.Commit(); err != nil {
		return membershipChange{}, err
	}
	change.changed = true
	return change, nil
}
