package cloudbackend

import (
	"context"
	"database/sql"
	"log/slog"
	"maps"
	"time"
)

func recordApplicationWriter(ctx context.Context, tx *sql.Tx, creationID string, writer EngineIdentity) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO cloud_application_writers (history_id, pod_uid, instance_id)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, creationID, writer.PodUID, writer.InstanceID)
	return err
}

// Keep exit facts separately from writer associations. An exit can be observed
// while a dispatch marker transaction that names the same JVM is committing.
func (observer *engineObserver) persistExits(ctx context.Context, db *sql.DB, logger *slog.Logger) {
	for ctx.Err() == nil {
		change := observer.changesChannel()
		observer.mu.Lock()
		pending := maps.Clone(observer.pendingExits)
		observer.mu.Unlock()
		var retry bool
		for key, exit := range pending {
			attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
			_, err := db.ExecContext(attempt, `INSERT INTO cloud_engine_exits (pod_uid, instance_id, container_id, finished_at)
				VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, key.PodUID, key.InstanceID, exit.containerID, exit.finishedAt)
			cancel()
			if err != nil {
				if ctx.Err() == nil {
					logger.Warn("Could not record engine termination", "podUID", key.PodUID, "instanceId", key.InstanceID, "error", err)
				}
				retry = true
				continue
			}
			observer.mu.Lock()
			if observer.pendingExits[key] == exit {
				delete(observer.pendingExits, key)
			}
			observer.signalLocked()
			observer.mu.Unlock()
		}
		if retry {
			waitFor(ctx, time.Second)
			continue
		}
		select {
		case <-ctx.Done():
		case <-change:
		}
	}
}

func applicationWriters(ctx context.Context, db *sql.DB, app Application) ([]EngineIdentity, bool, error) {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	var complete bool
	if err := db.QueryRowContext(query, `SELECT writer_attribution_complete FROM cloud_applications
		WHERE history_id = $1 AND lifecycle_state = 'Deleting'`, app.historyID).Scan(&complete); err != nil {
		return nil, false, err
	}
	rows, err := db.QueryContext(query, `SELECT pod_uid, instance_id::text FROM cloud_application_writers WHERE history_id = $1`, app.historyID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var writers []EngineIdentity
	for rows.Next() {
		var writer EngineIdentity
		if err := rows.Scan(&writer.PodUID, &writer.InstanceID); err != nil {
			return nil, false, err
		}
		writers = append(writers, writer)
	}
	return writers, complete, rows.Err()
}

func writerExited(ctx context.Context, db *sql.DB, writer EngineIdentity) (bool, error) {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	var exited bool
	err := db.QueryRowContext(query, `SELECT EXISTS (SELECT 1 FROM cloud_engine_exits WHERE pod_uid = $1 AND instance_id = $2)`,
		writer.PodUID, writer.InstanceID).Scan(&exited)
	return exited, err
}
