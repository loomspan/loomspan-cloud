package cloudbackend

import (
	"context"
	"crypto/sha256"
	"time"
)

func (store postgresPublicationStore) publicationCutoff(ctx context.Context) (int64, error) {
	var cutoff int64
	err := store.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(acceptance_order), 0) FROM cloud_publication_requests").Scan(&cutoff)
	return cutoff, err
}

func (store postgresPublicationStore) recoveryNamespaces(ctx context.Context, cutoff int64, restore bool) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT a.namespace FROM cloud_applications a
		WHERE a.lifecycle_state = 'Active' AND (($2 AND a.current_publication_request_id IS NOT NULL) OR EXISTS (
			SELECT 1 FROM cloud_publication_requests WHERE namespace = a.namespace AND acceptance_order <= $1
			AND `+outstandingPublication+`)) ORDER BY a.namespace`, cutoff, restore)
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

func (store postgresPublicationStore) classifyInterrupted(ctx context.Context, namespace string, cutoff int64) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `WITH classified AS (UPDATE cloud_publication_requests p SET
		status = CASE WHEN pod_uid IS NULL THEN 'failed' ELSE 'unconfirmed' END,
		failure_status = CASE WHEN pod_uid IS NULL THEN 503 END,
		diagnostic = CASE WHEN pod_uid IS NULL THEN convert_to('Interrupted before dispatch','UTF8') END
		FROM cloud_applications a WHERE a.namespace = p.namespace AND a.lifecycle_state = 'Active'
			AND p.namespace = $1 AND p.acceptance_order <= $2 AND p.status = 'pending'
		RETURNING p.request_id, p.actor, p.operation, p.target_version, p.status, p.acceptance_order)
		SELECT request_id, actor, operation, target_version FROM classified WHERE status = 'failed'
		ORDER BY acceptance_order`, namespace, cutoff)
	if err != nil {
		return err
	}
	defer rows.Close()
	var events []operationLogEntry
	for rows.Next() {
		entry := operationLogEntry{Event: "outcome", Status: publicationFailed}
		if err := rows.Scan(&entry.RequestID, &entry.Actor, &entry.Action, &entry.TargetVersion); err != nil {
			return err
		}
		events = append(events, entry)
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
	at := time.Now()
	for _, entry := range events {
		entry.At = at
		store.log.append(namespace, entry)
	}
	return nil
}

type recoveryRequest struct {
	intent   publicationIntent
	dispatch publicationDispatch
}

func (store postgresPublicationStore) outstandingRequests(ctx context.Context, namespace string, cutoff int64) ([]recoveryRequest, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT request_id, operation, target_version, status,
		pod_uid, instance_id, COALESCE(engine_container_id, ''), engine_container_observed_at,
		pre_restart_generation_id, pre_restart_namespace_absent
		FROM cloud_publication_requests WHERE namespace = $1 AND acceptance_order <= $2
		AND pod_uid IS NOT NULL AND `+outstandingPublication+` ORDER BY acceptance_order`, namespace, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var requests []recoveryRequest
	for rows.Next() {
		r := recoveryRequest{intent: publicationIntent{key: revisionKey{namespace: namespace}}}
		receipt, dispatch := &r.intent.receipt, &r.dispatch
		var observedAt *time.Time
		if err := rows.Scan(&receipt.RequestID, &receipt.Operation, &receipt.TargetVersion, &receipt.Status, &dispatch.identity.PodUID,
			&dispatch.identity.InstanceID, &dispatch.containerID, &observedAt, &dispatch.preRestartGeneration, &dispatch.preRestartAbsent); err != nil {
			return nil, err
		}
		if observedAt != nil {
			dispatch.containerObservedAt = *observedAt
		}
		requests = append(requests, r)
	}
	return requests, rows.Err()
}

func (store postgresPublicationStore) closeExitedPublication(ctx context.Context, request publicationIntent) (publicationReceipt, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return publicationReceipt{}, err
	}
	defer tx.Rollback()
	namespace, id := request.key.namespace, request.receipt.RequestID
	if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
		return publicationReceipt{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cloud_publication_requests
		SET status = 'unconfirmed', original_jvm_exited_at = clock_timestamp() WHERE namespace = $1 AND request_id = $2
		AND pod_uid IS NOT NULL AND `+outstandingPublication, namespace, id); err != nil {
		return publicationReceipt{}, err
	}
	receipt, err := readPublicationReceipt(ctx, tx, namespace, id)
	if err != nil {
		return publicationReceipt{}, err
	}
	return receipt, tx.Commit()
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
		a.trace_persistence, a.mission_timeout_override_ns,
		(SELECT acceptance_order FROM cloud_publication_requests WHERE namespace = a.namespace ORDER BY acceptance_order DESC LIMIT 1)`+
		confirmedPublicationOrigin+` AND a.lifecycle_state = 'Active'`, namespace).
		Scan(&selected.requestID, &intent.receipt.TargetVersion, &intent.key.id, &digest,
			&app.TracePersistence, &override, &selected.order)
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
