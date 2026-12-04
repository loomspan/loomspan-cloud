package cloudbackend

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

type publicationStatus string

const (
	publicationPending   publicationStatus = "pending"
	publicationUnknown   publicationStatus = "outcome_unknown"
	publicationSucceeded publicationStatus = "succeeded"
	publicationFailed    publicationStatus = "failed"
)

const (
	publicationOperationPublish = "publish"
	publicationOperationRestart = "restart"
)

const publicationReplyLostMessage = "The execution engine did not return a definitive reply. The publication may have been applied."

const outstandingPublication = `status = 'pending'`

var errPublicationUnavailable = errors.New("publication storage unavailable")

type publicationReceipt struct {
	RequestID     string            `json:"requestId"`
	Operation     string            `json:"operation"`
	TargetVersion string            `json:"targetVersion"`
	Status        publicationStatus `json:"status"`
	Message       *string           `json:"message,omitempty"`
	ConfirmedAt   *time.Time        `json:"confirmedAt,omitempty"`
	failureStatus int
}

func (receipt publicationReceipt) postStatus() int {
	switch receipt.Status {
	case publicationUnknown:
		return http.StatusBadGateway
	case publicationFailed:
		return receipt.failureStatus
	default:
		return http.StatusOK
	}
}

type publicationSelection struct {
	Code                    string `json:"code,omitempty"`
	RequestID               string `json:"requestId,omitempty"`
	Message                 string `json:"message"`
	SelectedRevisionID      string `json:"selectedRevisionId,omitempty"`
	CurrentStagedRevisionID string `json:"currentStagedRevisionId,omitempty"`
}

type publishSelection struct {
	selectedRevisionID      string
	currentStagedRevisionID string
}

func (selection publicationSelection) Error() string { return selection.Message }

type publicationIntent struct {
	key       revisionKey
	historyID string
	digest    [sha256.Size]byte
	receipt   publicationReceipt
	settings  applicationclient.RuntimeSettings
}

type publicationOutcome struct {
	status      publicationStatus
	failureCode int
	message     string
	confirmedAt time.Time
}

type publicationStore interface {
	activeRequest(context.Context, string) error
	accept(context.Context, context.Context, Application, string, publishSelection) (publicationIntent, error)
	acceptRestart(context.Context, context.Context, Application, string) (publicationIntent, error)
	readPack(publicationIntent) ([]byte, error)
	readReceipt(context.Context, string, string) (publicationReceipt, error)
	recordDispatch(context.Context, publicationIntent, EngineIdentity) error
	record(context.Context, publicationIntent, publicationOutcome) (publicationReceipt, error)
}

type postgresPublicationStore struct {
	db             *sql.DB
	packs          packStore
	missionTimeout cloudconfig.MissionTimeoutPolicy
	log            *applicationHistory
}

// ConfirmedPublication ties the current version to its original staged pack.
type ConfirmedPublication struct {
	Version    string
	RevisionID string
	Digest     [sha256.Size]byte
}

// CurrentConfirmedPublication returns sql.ErrNoRows when the namespace has no
// confirmed current publication. Its caller must check application access.
func (backend *Backend) CurrentConfirmedPublication(ctx context.Context, namespace string) (ConfirmedPublication, error) {
	state := backend.runtime.Load()
	if state == nil {
		return ConfirmedPublication{}, errPublicationUnavailable
	}
	return currentConfirmedPublication(ctx, state.DB, namespace)
}

const confirmedPublicationOrigin = ` FROM cloud_applications a JOIN cloud_publication_requests p
	ON p.namespace = a.namespace AND p.request_id = a.current_publication_request_id
	WHERE a.namespace = $1 AND p.operation = 'publish' AND p.status = 'succeeded'`

func currentConfirmedPublication(ctx context.Context, query stagingQuery, namespace string) (ConfirmedPublication, error) {
	var current ConfirmedPublication
	var digest storedDigest
	err := query.QueryRowContext(ctx, `SELECT p.target_version, p.revision_id, p.digest`+confirmedPublicationOrigin, namespace).
		Scan(&current.Version, &current.RevisionID, &digest)
	current.Digest = [sha256.Size]byte(digest)
	return current, err
}

func (store postgresPublicationStore) readPack(intent publicationIntent) ([]byte, error) {
	return store.packs.read(intent.key.namespace, intent.digest)
}

func (store postgresPublicationStore) activeRequest(ctx context.Context, namespace string) error {
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	err := checkPublicationSlot(ctx, store.db, namespace)
	var busy publicationSelection
	if err != nil && !errors.As(err, &busy) {
		return fmt.Errorf("%w: %w", errPublicationUnavailable, err)
	}
	return err
}

func checkPublicationSlot(ctx context.Context, query stagingQuery, namespace string) error {
	var id string
	err := query.QueryRowContext(ctx, `SELECT request_id FROM cloud_publication_requests
		WHERE namespace = $1 AND `+outstandingPublication+` ORDER BY acceptance_order LIMIT 1`, namespace).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	default:
		return publicationSelection{Code: "publication_in_progress", RequestID: id, Message: "A publication attempt is already in progress."}
	}
}

func (store postgresPublicationStore) accept(ctx, process context.Context, app Application, actor string, selection publishSelection) (publicationIntent, error) {
	return store.acceptOperation(ctx, process, app, actor, publicationOperationPublish, selection)
}

func (store postgresPublicationStore) acceptRestart(ctx, process context.Context, app Application, actor string) (publicationIntent, error) {
	return store.acceptOperation(ctx, process, app, actor, publicationOperationRestart, publishSelection{})
}

func (store postgresPublicationStore) acceptOperation(ctx, process context.Context, app Application, actor, operation string, selectionInput publishSelection) (publicationIntent, error) {
	intent, err := store.admit(ctx, process, app, actor, operation, selectionInput)
	if err == nil {
		return intent, err
	}
	var selection publicationSelection
	if errors.As(err, &selection) || errors.Is(err, ErrApplicationNotFound) ||
		errors.Is(err, ErrApplicationAccess) || errors.Is(err, errApplicationDeleting) {
		return publicationIntent{}, err
	}
	return publicationIntent{}, fmt.Errorf("%w: %w", errPublicationUnavailable, err)
}

func (store postgresPublicationStore) admit(ctx, process context.Context, admitted Application, actor, operation string, selection publishSelection) (publicationIntent, error) {
	attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := store.db.BeginTx(attempt, nil)
	if err != nil {
		return publicationIntent{}, err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	app, err := lockAdmittedApplication(attempt, tx, admitted)
	if err != nil {
		return publicationIntent{}, err
	}
	if err := checkPublicationSlot(attempt, tx, namespace); err != nil {
		return publicationIntent{}, err
	}
	var pack ConfirmedPublication
	if operation == publicationOperationRestart {
		if app.CurrentPublicationRequestID == nil {
			return publicationIntent{}, publicationSelection{Code: "not_yet_published", Message: "Publish a pack first."}
		}
		pack, err = currentConfirmedPublication(attempt, tx, namespace)
	} else {
		pack, err = selectPublicationPack(attempt, tx, app, selection)
	}
	if err != nil {
		return publicationIntent{}, err
	}
	if err := store.packs.retained(namespace, pack.Digest); err != nil {
		if errors.Is(err, errPackMissing) {
			if operation == publicationOperationRestart {
				return publicationIntent{}, publicationSelection{Message: "Re-upload the published ZIP before restarting."}
			}
			return publicationIntent{}, reuploadPublicationPack()
		}
		return publicationIntent{}, err
	}
	if operation == publicationOperationPublish {
		pack.Version = rand.Text()
	}
	intent := publicationIntent{
		key: revisionKey{namespace, pack.RevisionID}, historyID: app.historyID, digest: pack.Digest, settings: effectivePublicationSettings(app, store.missionTimeout),
		receipt: publicationReceipt{RequestID: rand.Text(), Operation: operation, TargetVersion: pack.Version, Status: publicationPending},
	}
	var acceptedAt time.Time
	if err := tx.QueryRowContext(attempt, `INSERT INTO cloud_publication_requests
		(namespace, request_id, target_version, operation, actor, revision_id, digest) VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING accepted_at`,
		namespace, intent.receipt.RequestID, intent.receipt.TargetVersion, intent.receipt.Operation, actor, pack.RevisionID,
		hex.EncodeToString(intent.digest[:])).Scan(&acceptedAt); err != nil {
		return publicationIntent{}, err
	}
	if err := tx.Commit(); err != nil {
		cancel()
		// The durable receipt occupies the slot if the commit succeeded.
		// Resolve its identity before deciding whether to dispatch.
		if resolveErr := store.resolveAdmission(process, intent); resolveErr != nil {
			return publicationIntent{}, errors.Join(err, resolveErr)
		}
	}
	store.log.appendOperation(ctx, app, operationLogEntry{Actor: actor, At: acceptedAt, Action: intent.receipt.Operation,
		RequestID: intent.receipt.RequestID, TargetVersion: intent.receipt.TargetVersion, Event: "accepted"})
	return intent, nil
}

func selectPublicationPack(ctx context.Context, query stagingQuery, app Application, selection publishSelection) (ConfirmedPublication, error) {
	if app.CurrentStagedRevision == nil {
		return ConfirmedPublication{}, publicationSelection{Code: "no_staged_revision", Message: "Stage a pack first."}
	}
	selected := selection.selectedRevisionID
	expected := selection.currentStagedRevisionID
	if expected == "" {
		expected = selected
	}
	if staged := *app.CurrentStagedRevision; staged != expected {
		return ConfirmedPublication{}, publicationSelection{
			Code: "stale_selection", SelectedRevisionID: selected, CurrentStagedRevisionID: staged,
			Message: fmt.Sprintf("Confirm selected revision %q against current staged revision %q.", selected, staged),
		}
	}
	if app.CurrentPublicationRequestID != nil {
		current, err := currentConfirmedPublication(ctx, query, app.Namespace)
		if err != nil {
			return ConfirmedPublication{}, err
		}
		if current.RevisionID == selected {
			return ConfirmedPublication{}, publicationSelection{Code: "already_published", Message: "This revision is already published."}
		}
	}
	digest, err := lookupStagedDigest(ctx, query, revisionKey{app.Namespace, selected})
	if errors.Is(err, sql.ErrNoRows) {
		return ConfirmedPublication{}, reuploadPublicationPack()
	}
	return ConfirmedPublication{RevisionID: selected, Digest: digest}, err
}

func reuploadPublicationPack() publicationSelection {
	return publicationSelection{Message: "Re-upload the selected ZIP before publishing."}
}

// protectedPackDigests requires the caller to hold the application's row lock
// through any removal. All references are checked by the physical ZIP digest.
func protectedPackDigests(ctx context.Context, tx *sql.Tx, namespace string) (map[[sha256.Size]byte]struct{}, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT s.digest FROM cloud_applications a JOIN cloud_staged_revisions s
			ON s.namespace = a.namespace AND s.revision_id = a.current_staged_revision
			WHERE a.namespace = $1
		UNION ALL
		SELECT p.digest FROM cloud_applications a JOIN cloud_publication_requests p
			ON p.namespace = a.namespace AND p.request_id = a.current_publication_request_id
			WHERE a.namespace = $1
		UNION ALL
		SELECT digest FROM cloud_publication_requests
			WHERE namespace = $1 AND `+outstandingPublication, namespace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	protected := make(map[[sha256.Size]byte]struct{})
	for rows.Next() {
		var digest storedDigest
		if err := rows.Scan(&digest); err != nil {
			return nil, err
		}
		protected[[sha256.Size]byte(digest)] = struct{}{}
	}
	return protected, rows.Err()
}

func packDigestProtected(ctx context.Context, tx *sql.Tx, namespace string, digest [sha256.Size]byte) (bool, error) {
	digests, err := protectedPackDigests(ctx, tx, namespace)
	_, protected := digests[digest]
	return protected, err
}

func (store postgresPublicationStore) resolveAdmission(ctx context.Context, intent publicationIntent) error {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
		err := store.resolveAdmissionOnce(attempt, intent)
		cancel()
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			return err
		}
		waitFor(ctx, publicationRetryInterval)
	}
	return ctx.Err()
}

func lockPublicationApplication(ctx context.Context, tx *sql.Tx, intent publicationIntent) error {
	var historyID string
	err := tx.QueryRowContext(ctx, "SELECT history_id::text FROM cloud_applications WHERE namespace = $1 FOR UPDATE", intent.key.namespace).Scan(&historyID)
	if err == nil && historyID != intent.historyID {
		return sql.ErrNoRows
	}
	return err
}

func (store postgresPublicationStore) resolveAdmissionOnce(ctx context.Context, intent publicationIntent) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockPublicationApplication(ctx, tx, intent); err != nil {
		return err
	}
	_, err = readPublicationReceipt(ctx, tx, intent.key.namespace, intent.receipt.RequestID)
	return err
}

func (store postgresPublicationStore) readReceipt(ctx context.Context, namespace, id string) (publicationReceipt, error) {
	return readPublicationReceipt(ctx, store.db, namespace, id)
}

const publicationReceiptColumns = `request_id, operation, target_version, status, diagnostic, confirmed_at, failure_status`

func readPublicationReceipt(ctx context.Context, query stagingQuery, namespace, id string) (publicationReceipt, error) {
	// Invalid PostgreSQL text cannot name a durable request.
	if strings.ContainsRune(id, 0) || !utf8.ValidString(id) {
		return publicationReceipt{}, sql.ErrNoRows
	}
	return scanPublicationReceipt(query.QueryRowContext(ctx, `SELECT `+publicationReceiptColumns+`
		FROM cloud_publication_requests WHERE namespace = $1 AND request_id = $2`, namespace, id))
}

func (store postgresPublicationStore) latestReceipt(ctx context.Context, namespace string) (publicationReceipt, error) {
	return latestPublicationReceipt(ctx, store.db, namespace)
}

func latestPublicationReceipt(ctx context.Context, query stagingQuery, namespace string) (publicationReceipt, error) {
	return scanPublicationReceipt(query.QueryRowContext(ctx, `SELECT `+publicationReceiptColumns+`
		FROM cloud_publication_requests WHERE namespace = $1 ORDER BY acceptance_order DESC LIMIT 1`, namespace))
}

type publicationConfirmation struct {
	Operation   string    `json:"operation"`
	ConfirmedAt time.Time `json:"confirmedAt"`
}

func (store postgresPublicationStore) lastConfirmation(ctx context.Context, namespace string) (publicationConfirmation, error) {
	return lastPublicationConfirmation(ctx, store.db, namespace)
}

func lastPublicationConfirmation(ctx context.Context, query stagingQuery, namespace string) (publicationConfirmation, error) {
	var confirmation publicationConfirmation
	err := query.QueryRowContext(ctx, `SELECT operation, confirmed_at FROM cloud_publication_requests
		WHERE namespace = $1 AND confirmed_at IS NOT NULL ORDER BY confirmed_at DESC, acceptance_order DESC LIMIT 1`, namespace).
		Scan(&confirmation.Operation, &confirmation.ConfirmedAt)
	return confirmation, err
}

func scanPublicationReceipt(row *sql.Row) (publicationReceipt, error) {
	var receipt publicationReceipt
	var diagnostic []byte
	var failureStatus sql.NullInt64
	if err := row.Scan(&receipt.RequestID, &receipt.Operation, &receipt.TargetVersion, &receipt.Status, &diagnostic, &receipt.ConfirmedAt, &failureStatus); err != nil {
		return publicationReceipt{}, err
	}
	switch receipt.Status {
	case publicationFailed, publicationUnknown:
		message := string(diagnostic)
		receipt.Message = &message
		receipt.failureStatus = int(failureStatus.Int64)
	}
	return receipt, nil
}

func (store postgresPublicationStore) recordDispatch(ctx context.Context, intent publicationIntent, writer EngineIdentity) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockPublicationApplication(ctx, tx, intent); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE cloud_publication_requests
		SET dispatch_possible = true
		WHERE namespace = $1 AND request_id = $2 AND status = 'pending' AND NOT dispatch_possible`,
		intent.key.namespace, intent.receipt.RequestID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("publication receipt has no pending dispatch to record")
	}
	if err := recordApplicationWriter(ctx, tx, intent.historyID, writer); err != nil {
		return err
	}
	return tx.Commit()
}

func (store postgresPublicationStore) record(ctx context.Context, intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return publicationReceipt{}, err
	}
	defer tx.Rollback()
	namespace, id := intent.key.namespace, intent.receipt.RequestID
	if err := lockPublicationApplication(ctx, tx, intent); err != nil {
		return publicationReceipt{}, err
	}
	var confirmation any
	if outcome.status == publicationSucceeded {
		confirmation = outcome.confirmedAt
	}
	var failure, diagnostic any
	if outcome.status == publicationFailed {
		failure = outcome.failureCode
	}
	if outcome.status == publicationFailed || outcome.status == publicationUnknown {
		diagnostic = []byte(outcome.message)
	}
	var actor, operation string
	err = tx.QueryRowContext(ctx, `UPDATE cloud_publication_requests
		SET status = $3, confirmed_at = $4, failure_status = $5, diagnostic = $6
		WHERE namespace = $1 AND request_id = $2 AND status = 'pending' RETURNING actor, operation`,
		namespace, id, outcome.status, confirmation, failure, diagnostic).Scan(&actor, &operation)
	changed := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return publicationReceipt{}, err
	}
	if changed && outcome.status == publicationSucceeded && operation == publicationOperationPublish {
		if _, err := tx.ExecContext(ctx, `UPDATE cloud_applications SET current_publication_request_id = $2
			WHERE namespace = $1`, namespace, id); err != nil {
			return publicationReceipt{}, err
		}
	}
	receipt, err := readPublicationReceipt(ctx, tx, namespace, id)
	if err != nil {
		return publicationReceipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return publicationReceipt{}, err
	}
	if changed {
		at := time.Now()
		if receipt.ConfirmedAt != nil {
			at = *receipt.ConfirmedAt
		}
		store.log.appendOperation(ctx, Application{Namespace: namespace, historyID: intent.historyID}, operationLogEntry{Actor: actor, At: at, Action: receipt.Operation,
			RequestID: id, TargetVersion: receipt.TargetVersion, Event: "outcome", Status: receipt.Status})
	}
	return receipt, nil
}
