package cloudbackend

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const variableKeyPath = "/etc/loomspan/variable-encryption/key"
const variableKeyCheckText = "loomspan variable encryption key check v1"
const variableKeyCheckContext = "loomspan variable key check v1"

var (
	errInvalidVariableName  = errors.New("Use a nonblank variable name with no surrounding whitespace and at most 256 UTF-8 bytes.")
	errInvalidVariableValue = errors.New("Supply a nonblank variable value.")
	errVariableCiphertext   = errors.New("could not authenticate stored application variable")
)

type variableSettingsStore interface {
	configuredNames(context.Context, string) ([]string, error)
	readValues(context.Context, string, []string) (map[string]string, error)
	set(context.Context, Application, string, string, string) error
	remove(context.Context, Application, string, string) error
}

type postgresVariableStore struct {
	db  *sql.DB
	key cipher.AEAD
	log *applicationHistory
}

func initializeVariableKey(ctx context.Context, db *sql.DB, path string) (cipher.AEAD, error) {
	aead, err := readVariableKey(path)
	if err != nil {
		return nil, err
	}
	if err := verifyVariableKey(ctx, db, aead); err != nil {
		return nil, err
	}
	return aead, nil
}

func readVariableKey(path string) (cipher.AEAD, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot read the mounted application variable key")
	}
	defer file.Close()
	keyLength := base64.StdEncoding.EncodedLen(32)
	encoded, err := io.ReadAll(io.LimitReader(file, int64(keyLength+1)))
	defer clear(encoded)
	if err != nil || len(encoded) != keyLength {
		return nil, errors.New("mounted application variable key must contain a canonical base64-encoded 32-byte key")
	}
	key, err := base64.StdEncoding.Strict().DecodeString(string(encoded))
	defer clear(key)
	if err != nil || len(key) != 32 || base64.StdEncoding.EncodeToString(key) != string(encoded) {
		return nil, errors.New("mounted application variable key must contain a canonical base64-encoded 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errors.New("cannot initialize application variable encryption")
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, errors.New("cannot initialize application variable encryption")
	}
	return aead, nil
}

func verifyVariableKey(ctx context.Context, db *sql.DB, aead cipher.AEAD) error {
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	authentication := []byte(variableKeyCheckContext)
	sealed := aead.Seal(nil, nil, []byte(variableKeyCheckText), authentication)
	if _, err := db.ExecContext(ctx, `INSERT INTO cloud_variable_key_check (singleton, ciphertext)
		SELECT TRUE, $1 WHERE NOT EXISTS (SELECT 1 FROM cloud_application_variables)
		ON CONFLICT (singleton) DO NOTHING`, sealed); err != nil {
		return errors.New("cannot initialize the application variable key check: " + databaseReason(err))
	}
	return authenticateVariableKey(ctx, db, aead)
}

type keyCheckQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func authenticateVariableKey(ctx context.Context, db keyCheckQuery, aead cipher.AEAD) error {
	var existing []byte
	err := db.QueryRowContext(ctx, "SELECT ciphertext FROM cloud_variable_key_check WHERE singleton").Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("application variable key check is missing from initialized data")
	}
	if err != nil {
		return errors.New("cannot read the application variable key check: " + databaseReason(err))
	}
	plain, err := aead.Open(nil, nil, existing, []byte(variableKeyCheckContext))
	defer clear(plain)
	if err != nil || string(plain) != variableKeyCheckText {
		return errors.New("mounted application variable key does not match PostgreSQL; restore the original key")
	}
	return nil
}

// CheckRestoredVariableKey authenticates a database restored with an existing
// check value, without allowing the normal startup initialization path.
func CheckRestoredVariableKey(ctx context.Context, configPath string) error {
	settings, _, err := cloudconfig.ReadStartup(configPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := connectPostgres(ctx, settings.Postgres)
	if err != nil {
		return errors.New("cannot connect to restored PostgreSQL: " + databaseReason(err))
	}
	defer db.Close()
	return checkExistingVariableKey(ctx, db, variableKeyPath)
}

func checkExistingVariableKey(ctx context.Context, db *sql.DB, path string) error {
	aead, err := readVariableKey(path)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return errors.New("cannot start restored application variable key check: " + databaseReason(err))
	}
	defer tx.Rollback()
	return authenticateVariableKey(ctx, tx, aead)
}

func variableContext(namespace, name string) []byte {
	return []byte("loomspan application variable v1\x00" + namespace + "\x00" + name)
}

func (store postgresVariableStore) configuredNames(ctx context.Context, namespace string) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, "SELECT name FROM cloud_application_variables WHERE namespace = $1 ORDER BY name", namespace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name []byte
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, string(name))
	}
	return names, rows.Err()
}

func (store postgresVariableStore) readValues(ctx context.Context, namespace string, names []string) (map[string]string, error) {
	values := make(map[string]string, len(names))
	if len(names) == 0 {
		return values, nil
	}
	keys := make([][]byte, len(names))
	for i, name := range names {
		keys[i] = []byte(name)
	}
	rows, err := store.db.QueryContext(ctx, `SELECT name, ciphertext FROM cloud_application_variables
		WHERE namespace = $1 AND name = ANY($2::bytea[])`, namespace, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, sealed []byte
		if err := rows.Scan(&name, &sealed); err != nil {
			return nil, err
		}
		plain, err := store.key.Open(nil, nil, sealed, variableContext(namespace, string(name)))
		if err != nil {
			return nil, errVariableCiphertext
		}
		values[string(name)] = string(plain)
	}
	return values, rows.Err()
}

func (store postgresVariableStore) set(ctx context.Context, app Application, actor, name, value string) error {
	if publicationpack.VariableNameError(name) != "" {
		return errInvalidVariableName
	}
	if publicationpack.BlankValue(value) {
		return errInvalidVariableValue
	}
	sealed := store.key.Seal(nil, nil, []byte(value), variableContext(app.Namespace, name))
	return store.edit(ctx, app, actor, name, sealed)
}

func (store postgresVariableStore) remove(ctx context.Context, app Application, actor, name string) error {
	if publicationpack.VariableNameError(name) != "" {
		return errInvalidVariableName
	}
	return store.edit(ctx, app, actor, name, nil)
}

func (store postgresVariableStore) edit(ctx context.Context, admitted Application, actor, name string, sealed []byte) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	app, err := lockAdmittedApplication(ctx, tx, admitted)
	if err != nil {
		return err
	}
	namespace := app.Namespace
	key := []byte(name)
	action := "variable_set"
	if sealed == nil {
		result, err := tx.ExecContext(ctx, "DELETE FROM cloud_application_variables WHERE namespace = $1 AND name = $2", namespace, key)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return tx.Commit()
		}
		action = "variable_remove"
	} else {
		var configured bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cloud_application_variables
			WHERE namespace = $1 AND name = $2)`, namespace, key).Scan(&configured); err != nil {
			return err
		}
		if configured {
			action = "variable_replace"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO cloud_application_variables (namespace, name, ciphertext)
			VALUES ($1, $2, $3) ON CONFLICT (namespace, name) DO UPDATE SET ciphertext = EXCLUDED.ciphertext`,
			namespace, key, sealed); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	store.log.appendOperation(ctx, app, operationLogEntry{Actor: actor, At: time.Now(), Action: action, Name: name})
	return nil
}
