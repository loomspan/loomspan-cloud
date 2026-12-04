package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

type skillRoleGrant struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

type skillRoleGrantList struct {
	Email      string   `json:"email"`
	SkillRoles []string `json:"skillRoles"`
}

type skillRoleChange struct {
	changed       bool
	revokedEmails []string
}

const errInvalidSkillRole = invalidApplicationInput("Supply a nonblank skill role name of at most 256 UTF-8 bytes.")
const errInvalidSkillRoleEmail = invalidApplicationInput("Supply a nonblank member email.")

var errSkillRoleMemberNotFound = errors.New("application member not found")
var errSkillRoleNotFound = errors.New("application skill role not found")

func (operations *ApplicationOperations) ListSkillRoles(ctx context.Context, caller cloudauth.Caller, namespace string) ([]string, error) {
	if _, err := operations.RequireApplication(ctx, caller, namespace, OwnerPermission); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	return operations.store.listSkillRoles(ctx, namespace)
}

func (operations *ApplicationOperations) DefineSkillRole(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) error {
	return operations.editSkillRole(ctx, caller, namespace, read, false)
}

func (operations *ApplicationOperations) DeleteSkillRole(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) error {
	return operations.editSkillRole(ctx, caller, namespace, read, true)
}

func (operations *ApplicationOperations) editSkillRole(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string], remove bool) error {
	app, _, release, err := operations.admitWrite(ctx, caller, namespace, OwnerPermission)
	if err != nil {
		return err
	}
	defer release()
	name, err := read()
	if err != nil {
		return err
	}
	if !validSkillRoleName(name) {
		return errInvalidSkillRole
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	change, err := operations.store.changeSkillRole(ctx, app, name, remove)
	if err != nil || !change.changed {
		return err
	}
	action := "skill_role_defined"
	if remove {
		action = "skill_role_deleted"
	}
	at := time.Now().UTC()
	events := make([]operationHistoryEvent, 0, 1+len(change.revokedEmails))
	events = append(events, operationHistoryEvent{app: app, entry: operationLogEntry{
		Actor: caller.Email(), At: at, Action: action, Name: name,
	}})
	for _, email := range change.revokedEmails {
		events = append(events, operationHistoryEvent{app: app, entry: operationLogEntry{
			Actor: caller.Email(), At: at, Action: "skill_role_revoked", Email: email, Name: name,
		}})
	}
	operations.log.appendOperations(ctx, events)
	return nil
}

func (operations *ApplicationOperations) ListSkillRoleGrants(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) (skillRoleGrantList, error) {
	if _, err := operations.RequireApplication(ctx, caller, namespace, OwnerPermission); err != nil {
		return skillRoleGrantList{}, err
	}
	email, err := read()
	if err != nil {
		return skillRoleGrantList{}, err
	}
	email = cloudidentity.NormalizeEmail(email)
	if !validSkillRoleEmail(email) {
		return skillRoleGrantList{}, errInvalidSkillRoleEmail
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	roles, err := operations.store.listSkillRoleGrants(ctx, namespace, email)
	return skillRoleGrantList{Email: email, SkillRoles: roles}, err
}

func (operations *ApplicationOperations) GrantSkillRole(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[skillRoleGrant]) error {
	return operations.editSkillRoleGrant(ctx, caller, namespace, read, false)
}

func (operations *ApplicationOperations) RevokeSkillRole(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[skillRoleGrant]) error {
	return operations.editSkillRoleGrant(ctx, caller, namespace, read, true)
}

func (operations *ApplicationOperations) editSkillRoleGrant(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[skillRoleGrant], remove bool) error {
	app, _, release, err := operations.admitWrite(ctx, caller, namespace, OwnerPermission)
	if err != nil {
		return err
	}
	defer release()
	grant, err := read()
	if err != nil {
		return err
	}
	grant.Email = cloudidentity.NormalizeEmail(grant.Email)
	switch {
	case !validSkillRoleEmail(grant.Email):
		return errInvalidSkillRoleEmail
	case !validSkillRoleName(grant.Name):
		return errInvalidSkillRole
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	changed, err := operations.store.changeSkillRoleGrant(ctx, app, grant, remove)
	if err != nil || !changed {
		return err
	}
	action := "skill_role_granted"
	if remove {
		action = "skill_role_revoked"
	}
	operations.log.appendOperation(ctx, app, operationLogEntry{
		Actor: caller.Email(), At: time.Now().UTC(), Action: action, Email: grant.Email, Name: grant.Name,
	})
	return nil
}

func validSkillRoleName(name string) bool {
	// Java's String.isBlank also recognizes the ASCII information separators.
	return len(name) <= 256 && utf8.ValidString(name) && !strings.ContainsRune(name, 0) &&
		strings.TrimFunc(name, func(r rune) bool {
			return unicode.IsSpace(r) || r >= '\u001c' && r <= '\u001f'
		}) != ""
}

func validSkillRoleEmail(email string) bool {
	return email != "" && utf8.ValidString(email) && !strings.ContainsRune(email, 0)
}

// Used in both Invoke admission and grant listing with the selected application's
// alias and the requested member email as the second SQL parameter.
const skillRoleGrantsJSON = `(
	SELECT COALESCE(json_agg(g.name ORDER BY g.name), '[]'::json)
	FROM cloud_application_skill_role_grants AS g WHERE g.namespace = a.namespace AND g.email = $2
)`

func (store postgresApplicationStore) listSkillRoles(ctx context.Context, namespace string) ([]string, error) {
	return readSkillRoleStrings(store.db.QueryContext(ctx,
		"SELECT name FROM cloud_application_skill_roles WHERE namespace = $1 ORDER BY name", namespace))
}

func (store postgresApplicationStore) listSkillRoleGrants(ctx context.Context, namespace, email string) ([]string, error) {
	var grants []byte
	err := store.db.QueryRowContext(ctx, "SELECT "+skillRoleGrantsJSON+
		accessibleApplicationJoin+accessibleApplicationFilter, namespace, email).Scan(&grants)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errSkillRoleMemberNotFound
	}
	if err != nil {
		return nil, err
	}
	var roles []string
	if err := json.Unmarshal(grants, &roles); err != nil {
		return nil, fmt.Errorf("decode application skill roles: %w", err)
	}
	return roles, nil
}

func (store postgresApplicationStore) changeSkillRole(ctx context.Context, admitted Application, name string, remove bool) (skillRoleChange, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return skillRoleChange{}, err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	if _, err := lockAdmittedApplication(ctx, tx, admitted); err != nil {
		return skillRoleChange{}, err
	}
	var statement string
	var change skillRoleChange
	if remove {
		change.revokedEmails, err = readSkillRoleStrings(tx.QueryContext(ctx,
			"DELETE FROM cloud_application_skill_role_grants WHERE namespace = $1 AND name = $2 RETURNING email", namespace, name))
		if err != nil {
			return skillRoleChange{}, err
		}
		statement = "DELETE FROM cloud_application_skill_roles WHERE namespace = $1 AND name = $2"
	} else {
		statement = "INSERT INTO cloud_application_skill_roles (namespace, name) VALUES ($1, $2) ON CONFLICT DO NOTHING"
	}
	change.changed, err = skillRoleRowChanged(tx.ExecContext(ctx, statement, namespace, name))
	if err != nil {
		return skillRoleChange{}, err
	}
	if err := tx.Commit(); err != nil {
		return skillRoleChange{}, err
	}
	return change, nil
}

func (store postgresApplicationStore) changeSkillRoleGrant(ctx context.Context, admitted Application, grant skillRoleGrant, remove bool) (bool, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	if _, err := lockAdmittedApplication(ctx, tx, admitted); err != nil {
		return false, err
	}
	statement := "DELETE FROM cloud_application_skill_role_grants WHERE namespace = $1 AND email = $2 AND name = $3"
	if !remove {
		if err := checkSkillRoleGrantReferences(ctx, tx, namespace, grant); err != nil {
			return false, err
		}
		statement = "INSERT INTO cloud_application_skill_role_grants (namespace, email, name) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING"
	}
	changed, err := skillRoleRowChanged(tx.ExecContext(ctx, statement, namespace, grant.Email, grant.Name))
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return changed, nil
}

func checkSkillRoleGrantReferences(ctx context.Context, tx *sql.Tx, namespace string, grant skillRoleGrant) error {
	var defined bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM cloud_application_skill_roles WHERE namespace = $1 AND name = $3
	)`+accessibleApplicationJoin+accessibleApplicationFilter, namespace, grant.Email, grant.Name).Scan(&defined)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return errSkillRoleMemberNotFound
	case err != nil:
		return err
	case !defined:
		return errSkillRoleNotFound
	default:
		return nil
	}
}

func readSkillRoleStrings(rows *sql.Rows, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func skillRoleRowChanged(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows != 0, err
}
