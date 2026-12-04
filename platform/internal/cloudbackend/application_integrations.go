package cloudbackend

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

const integrationKeyPrefix = "lsk_"

var (
	errIntegrationNotFound    = errors.New("application integration not found")
	errIntegrationKeyNotFound = errors.New("application integration key not found")
	errIntegrationKeyLimit    = errors.New("application integration already has two active keys")
)

type applicationIntegration struct {
	ID   string           `json:"integrationId"`
	Name string           `json:"name"`
	Keys []integrationKey `json:"keys"`
}

type integrationKey struct {
	ID         string     `json:"keyId"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

type issuedIntegrationKey struct {
	integrationKey
	Secret string `json:"secret"`
}

type admittedIntegration struct {
	application   Application
	integrationID string
}

func (operations *ApplicationOperations) ListIntegrations(ctx context.Context, caller cloudauth.Caller, namespace string) ([]applicationIntegration, error) {
	if _, err := operations.RequireApplication(ctx, caller, namespace, OwnerPermission); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	return operations.store.listIntegrations(ctx, namespace)
}

func (operations *ApplicationOperations) CreateIntegration(ctx context.Context, caller cloudauth.Caller, namespace string, read operationInput[string]) (applicationIntegration, error) {
	app, _, release, err := operations.admitWrite(ctx, caller, namespace, OwnerPermission)
	if err != nil {
		return applicationIntegration{}, err
	}
	defer release()
	name, err := read()
	if err != nil {
		return applicationIntegration{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
		return applicationIntegration{}, invalidApplicationInput("Supply a nonblank integration name.")
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	integration := applicationIntegration{ID: rand.Text(), Name: name, Keys: []integrationKey{}}
	if err := operations.store.createIntegration(ctx, app, integration); err != nil {
		return applicationIntegration{}, err
	}
	operations.log.appendOperation(ctx, app, operationLogEntry{
		Actor: caller.Email(), At: time.Now().UTC(), Action: "integration_created",
		IntegrationID: integration.ID, Name: integration.Name,
	})
	return integration, nil
}

func (operations *ApplicationOperations) IssueIntegrationKey(ctx context.Context, caller cloudauth.Caller, namespace, integrationID string) (issuedIntegrationKey, error) {
	app, _, release, err := operations.admitWrite(ctx, caller, namespace, OwnerPermission)
	if err != nil {
		return issuedIntegrationKey{}, err
	}
	defer release()
	var entropy [32]byte
	rand.Read(entropy[:])
	secret := integrationKeyPrefix + base64.RawURLEncoding.EncodeToString(entropy[:])
	digest := sha256.Sum256([]byte(secret))
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	key, err := operations.store.issueIntegrationKey(ctx, app, integrationID, rand.Text(), digest)
	if err != nil {
		return issuedIntegrationKey{}, err
	}
	operations.log.appendOperation(ctx, app, operationLogEntry{
		Actor: caller.Email(), At: key.CreatedAt, Action: "integration_key_issued",
		IntegrationID: integrationID, KeyID: key.ID,
	})
	return issuedIntegrationKey{integrationKey: key, Secret: secret}, nil
}

func (operations *ApplicationOperations) RevokeIntegrationKey(ctx context.Context, caller cloudauth.Caller, namespace, integrationID, keyID string) error {
	app, _, release, err := operations.admitWrite(ctx, caller, namespace, OwnerPermission)
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	if err := operations.store.revokeIntegrationKey(ctx, app, integrationID, keyID); err != nil {
		return err
	}
	operations.log.appendOperation(ctx, app, operationLogEntry{
		Actor: caller.Email(), At: time.Now().UTC(), Action: "integration_key_revoked",
		IntegrationID: integrationID, KeyID: keyID,
	})
	return nil
}

func (operations *ApplicationOperations) admitIntegration(ctx context.Context, namespace, token string) (admittedIntegration, error) {
	suffix, prefixed := strings.CutPrefix(token, integrationKeyPrefix)
	if !prefixed || len(suffix) != base64.RawURLEncoding.EncodedLen(32) {
		return admittedIntegration{}, cloudauth.ErrInvalidCredential
	}
	if _, err := base64.RawURLEncoding.Strict().DecodeString(suffix); err != nil || strings.ContainsAny(suffix, "\r\n") {
		return admittedIntegration{}, cloudauth.ErrInvalidCredential
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	admitted, err := operations.store.admitIntegration(ctx, namespace, sha256.Sum256([]byte(token)))
	switch {
	case err == nil, errors.Is(err, cloudauth.ErrInvalidCredential), errors.Is(err, ErrApplicationNotFound):
		return admitted, err
	default:
		return admittedIntegration{}, fmt.Errorf("%w: %w", ErrApplicationAccess, err)
	}
}

func (store postgresApplicationStore) listIntegrations(ctx context.Context, namespace string) ([]applicationIntegration, error) {
	rows, err := store.db.QueryContext(ctx, `
		SELECT i.integration_id, i.name, k.key_id, k.created_at, k.last_used_at
		FROM cloud_application_integrations AS i
		LEFT JOIN cloud_application_integration_keys AS k USING (namespace, integration_id)
		WHERE i.namespace = $1
		ORDER BY i.name, i.integration_id, k.created_at, k.key_id`, namespace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	integrations := []applicationIntegration{}
	for rows.Next() {
		var id, name string
		var keyID *string
		var createdAt, lastUsedAt *time.Time
		if err := rows.Scan(&id, &name, &keyID, &createdAt, &lastUsedAt); err != nil {
			return nil, err
		}
		if len(integrations) == 0 || integrations[len(integrations)-1].ID != id {
			integrations = append(integrations, applicationIntegration{ID: id, Name: name, Keys: []integrationKey{}})
		}
		if keyID != nil {
			current := &integrations[len(integrations)-1]
			current.Keys = append(current.Keys, integrationKey{
				ID: *keyID, CreatedAt: createdAt.UTC(), LastUsedAt: utcIntegrationTime(lastUsedAt),
			})
		}
	}
	return integrations, rows.Err()
}

func utcIntegrationTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func (store postgresApplicationStore) createIntegration(ctx context.Context, admitted Application, integration applicationIntegration) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	if _, err := lockAdmittedApplication(ctx, tx, admitted); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO cloud_application_integrations (namespace, integration_id, name)
		VALUES ($1, $2, $3)`, namespace, integration.ID, integration.Name)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (store postgresApplicationStore) issueIntegrationKey(ctx context.Context, admitted Application, integrationID, keyID string, digest [sha256.Size]byte) (integrationKey, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return integrationKey{}, err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	if _, err := lockAdmittedApplication(ctx, tx, admitted); err != nil {
		return integrationKey{}, err
	}
	var exists bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cloud_application_integrations
		WHERE namespace = $1 AND integration_id = $2)`, namespace, integrationID).Scan(&exists)
	if err != nil {
		return integrationKey{}, err
	}
	if !exists {
		return integrationKey{}, errIntegrationNotFound
	}

	var createdAt time.Time
	err = tx.QueryRowContext(ctx, `
		INSERT INTO cloud_application_integration_keys (namespace, integration_id, key_id, slot, digest, created_at)
		SELECT $1, $2, $3, slots.slot, $4, clock_timestamp()
		FROM generate_series(1, 2) AS slots(slot)
		WHERE NOT EXISTS (SELECT 1 FROM cloud_application_integration_keys AS k
			WHERE k.namespace = $1 AND k.integration_id = $2 AND k.slot = slots.slot)
		ORDER BY slots.slot
		LIMIT 1
		RETURNING created_at`, namespace, integrationID, keyID, digest[:]).Scan(&createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return integrationKey{}, errIntegrationKeyLimit
	}
	if err != nil {
		return integrationKey{}, err
	}
	if err := tx.Commit(); err != nil {
		return integrationKey{}, err
	}
	return integrationKey{ID: keyID, CreatedAt: createdAt.UTC()}, nil
}

func (store postgresApplicationStore) revokeIntegrationKey(ctx context.Context, admitted Application, integrationID, keyID string) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	if _, err := lockAdmittedApplication(ctx, tx, admitted); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		DELETE FROM cloud_application_integration_keys
		WHERE namespace = $1 AND integration_id = $2 AND key_id = $3`, namespace, integrationID, keyID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errIntegrationKeyNotFound
	}
	return tx.Commit()
}

func (store postgresApplicationStore) admitIntegration(ctx context.Context, namespace string, digest [sha256.Size]byte) (admittedIntegration, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return admittedIntegration{}, err
	}
	defer tx.Rollback()
	var keyNamespace, integrationID string
	err = tx.QueryRowContext(ctx, `SELECT namespace, integration_id FROM cloud_application_integration_keys
		WHERE digest = $1 FOR UPDATE`, digest[:]).Scan(&keyNamespace, &integrationID)
	if errors.Is(err, sql.ErrNoRows) {
		return admittedIntegration{}, cloudauth.ErrInvalidCredential
	}
	if err != nil {
		return admittedIntegration{}, err
	}
	if keyNamespace != namespace {
		return admittedIntegration{}, ErrApplicationNotFound
	}
	// Keep the key lock through the timestamp update. The application snapshot
	// takes no row lock, so revocation can lock the application before the key.
	app, err := findApplication(ctx, tx, namespace)
	if errors.Is(err, sql.ErrNoRows) {
		return admittedIntegration{}, ErrApplicationNotFound
	}
	if err != nil {
		return admittedIntegration{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE cloud_application_integration_keys
		SET last_used_at = GREATEST(last_used_at, clock_timestamp()) WHERE digest = $1`, digest[:])
	if err != nil {
		return admittedIntegration{}, err
	}
	if err := tx.Commit(); err != nil {
		return admittedIntegration{}, err
	}
	return admittedIntegration{application: app, integrationID: integrationID}, nil
}
