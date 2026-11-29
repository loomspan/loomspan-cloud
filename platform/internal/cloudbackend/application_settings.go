package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
)

var errInvalidTracePolicy = errors.New("Trace persistence policy must be NEVER, ONERROR, or ALWAYS.")

func setTracePersistencePolicy(ctx context.Context, db *sql.DB, namespace, actor, policy string) error {
	switch policy {
	case "NEVER", "ONERROR", "ALWAYS":
	default:
		return errInvalidTracePolicy
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := lockOwnedApplication(ctx, tx, namespace, actor); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET trace_persistence = $2 WHERE namespace = $1", namespace, policy); err != nil {
		return err
	}
	return tx.Commit()
}
