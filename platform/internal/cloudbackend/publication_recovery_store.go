package cloudbackend

import (
	"context"
	"crypto/sha256"
	"time"
)

const applicationWithRestoreWork = `FROM cloud_applications a
	WHERE a.lifecycle_state = 'Active' AND (a.current_publication_request_id IS NOT NULL OR EXISTS (
		SELECT 1 FROM cloud_publication_requests WHERE namespace = a.namespace AND ` + outstandingPublication + `))`

func (store postgresPublicationStore) restoreNamespaces(ctx context.Context) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT a.namespace `+applicationWithRestoreWork+` ORDER BY a.namespace`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var namespaces []string
	for rows.Next() {
		var namespace string
		if err := rows.Scan(&namespace); err != nil {
			return nil, err
		}
		namespaces = append(namespaces, namespace)
	}
	return namespaces, rows.Err()
}

func (store postgresPublicationStore) hasRestoreWork(ctx context.Context, namespace string) (bool, error) {
	var needed bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 `+applicationWithRestoreWork+` AND a.namespace = $1)`,
		namespace).Scan(&needed)
	return needed, err
}

func (store postgresPublicationStore) classifyInterrupted(ctx context.Context) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `WITH classified AS (UPDATE cloud_publication_requests SET
		status = CASE WHEN NOT dispatch_possible THEN 'failed' ELSE 'outcome_unknown' END,
		failure_status = CASE WHEN NOT dispatch_possible THEN 503 END,
		diagnostic = CASE WHEN NOT dispatch_possible THEN convert_to('Interrupted before dispatch','UTF8')
			ELSE convert_to($1,'UTF8') END
		WHERE status = 'pending' AND EXISTS (SELECT 1 FROM cloud_applications a
			WHERE a.namespace = cloud_publication_requests.namespace AND a.lifecycle_state = 'Active')
		RETURNING namespace, request_id, actor, operation, target_version, status, acceptance_order)
		SELECT c.namespace, a.history_id::text, c.request_id, c.actor, c.operation, c.target_version, c.status
		FROM classified c JOIN cloud_applications a ON a.namespace = c.namespace ORDER BY c.acceptance_order`,
		"Cloud stopped after possible dispatch. The publication may have been applied.")
	if err != nil {
		return err
	}
	defer rows.Close()
	var events []operationHistoryEvent
	at := time.Now()
	for rows.Next() {
		event := operationHistoryEvent{entry: operationLogEntry{Event: "outcome", At: at}}
		entry := &event.entry
		if err := rows.Scan(&event.app.Namespace, &event.app.historyID, &entry.RequestID, &entry.Actor, &entry.Action, &entry.TargetVersion, &entry.Status); err != nil {
			return err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	store.log.appendOperations(ctx, events)
	return nil
}

type restoreSelection struct {
	requestID string
	order     int64
	intent    publicationIntent
}

func (store postgresPublicationStore) restoreSelection(ctx context.Context, query stagingQuery, namespace string) (restoreSelection, error) {
	var selected restoreSelection
	var digest storedDigest
	var override *int64
	app := Application{Namespace: namespace}
	intent := &selected.intent
	err := query.QueryRowContext(ctx, `SELECT p.request_id, p.target_version, p.revision_id, p.digest,
		a.trace_persistence, a.mission_timeout_override_ns, a.history_id::text,
		(SELECT acceptance_order FROM cloud_publication_requests WHERE namespace = a.namespace ORDER BY acceptance_order DESC LIMIT 1)`+
		confirmedPublicationOrigin+` AND a.lifecycle_state = 'Active'`, namespace).
		Scan(&selected.requestID, &intent.receipt.TargetVersion, &intent.key.id, &digest,
			&app.TracePersistence, &override, &intent.historyID, &selected.order)
	if err != nil {
		return restoreSelection{}, err
	}
	if override != nil {
		duration := time.Duration(*override)
		app.MissionTimeoutOverride = &duration
	}
	intent.key.namespace, intent.digest = namespace, [sha256.Size]byte(digest)
	intent.settings = effectivePublicationSettings(app, store.missionTimeout)
	return selected, nil
}
