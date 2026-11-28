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

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/applicationclient"
)

type publicationStatus string

const (
	publicationPending     publicationStatus = "pending"
	publicationUnconfirmed publicationStatus = "unconfirmed"
	publicationSucceeded   publicationStatus = "succeeded"
	publicationFailed      publicationStatus = "failed"
)

const unconfirmedMessage = "Installation is unconfirmed and may still complete."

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

func (receipt publicationReceipt) asUnconfirmed() publicationReceipt {
	message := unconfirmedMessage
	receipt.Status, receipt.Message = publicationUnconfirmed, &message
	return receipt
}

func (receipt publicationReceipt) postStatus() int {
	switch receipt.Status {
	case publicationPending, publicationUnconfirmed:
		return http.StatusAccepted
	case publicationFailed:
		return receipt.failureStatus
	default:
		return http.StatusOK
	}
}

type publicationSelection struct {
	Code                    string `json:"code,omitempty"`
	Message                 string `json:"message"`
	SelectedRevisionID      string `json:"selectedRevisionId,omitempty"`
	CurrentStagedRevisionID string `json:"currentStagedRevisionId,omitempty"`
}

func (selection publicationSelection) Error() string { return selection.Message }

type publicationIntent struct {
	key      revisionKey
	digest   [sha256.Size]byte
	receipt  publicationReceipt
	settings applicationclient.RuntimeSettings
}

type publicationOutcome struct {
	status      publicationStatus
	identity    EngineIdentity
	failureCode int
	message     string
	confirmedAt time.Time
}

type publicationStore interface {
	accept(context.Context, string, string, string) (publicationIntent, error)
	readPack(publicationIntent) ([]byte, error)
	readReceipt(context.Context, string, string) (publicationReceipt, error)
	record(context.Context, publicationIntent, publicationOutcome) (publicationReceipt, error)
}

type postgresPublicationStore struct {
	db    *sql.DB
	packs packStore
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

func currentConfirmedPublication(ctx context.Context, query stagingQuery, namespace string) (ConfirmedPublication, error) {
	var current ConfirmedPublication
	var digest storedDigest
	err := query.QueryRowContext(ctx, `SELECT p.target_version, p.revision_id, p.digest
		FROM cloud_applications a JOIN cloud_publication_requests p
		ON p.namespace = a.namespace AND p.target_version = a.current_publication
		WHERE a.namespace = $1 AND p.status = 'succeeded'`, namespace).Scan(&current.Version, &current.RevisionID, &digest)
	current.Digest = [sha256.Size]byte(digest)
	return current, err
}

func (store postgresPublicationStore) readPack(intent publicationIntent) ([]byte, error) {
	return store.packs.read(intent.key.namespace, intent.digest)
}

func (store postgresPublicationStore) accept(ctx context.Context, namespace, actor, selected string) (publicationIntent, error) {
	intent, err := store.admit(ctx, namespace, actor, selected)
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

func (store postgresPublicationStore) admit(ctx context.Context, namespace, actor, selected string) (publicationIntent, error) {
	attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := store.db.BeginTx(attempt, nil)
	if err != nil {
		return publicationIntent{}, err
	}
	defer tx.Rollback()
	app, err := lockOwnedApplication(attempt, tx, namespace, actor)
	if err != nil {
		return publicationIntent{}, err
	}
	if app.CurrentStagedRevision == nil {
		return publicationIntent{}, publicationSelection{Code: "no_staged_revision", Message: "Stage a pack first."}
	}
	if staged := *app.CurrentStagedRevision; staged != selected {
		return publicationIntent{}, publicationSelection{
			Code: "stale_selection", SelectedRevisionID: selected, CurrentStagedRevisionID: staged,
			Message: fmt.Sprintf("Selected revision %q differs from the current staged revision %q.", selected, staged),
		}
	}
	if app.CurrentPublication != nil {
		current, err := currentConfirmedPublication(attempt, tx, namespace)
		if err != nil {
			return publicationIntent{}, err
		}
		if current.RevisionID == selected {
			return publicationIntent{}, publicationSelection{Code: "already_published", Message: "This revision is already published."}
		}
	}
	intent := publicationIntent{key: revisionKey{namespace, selected}, settings: effectivePublicationSettings(app)}
	var digest storedDigest
	if err := tx.QueryRowContext(attempt, `SELECT digest FROM cloud_staged_revisions
		WHERE namespace = $1 AND revision_id = $2`, namespace, selected).Scan(&digest); err != nil {
		return publicationIntent{}, err
	}
	intent.digest = [sha256.Size]byte(digest)
	if _, err := store.readPack(intent); err != nil {
		if errors.Is(err, errPackMissing) {
			return publicationIntent{}, publicationSelection{Message: "Re-upload the selected ZIP before publishing."}
		}
		return publicationIntent{}, err
	}
	intent.receipt = publicationReceipt{RequestID: rand.Text(), Operation: "publish", TargetVersion: rand.Text(), Status: publicationPending}
	if _, err := tx.ExecContext(attempt, `INSERT INTO cloud_publication_requests
		(namespace, request_id, target_version, operation, actor, revision_id, digest) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		namespace, intent.receipt.RequestID, intent.receipt.TargetVersion, intent.receipt.Operation, actor, selected,
		hex.EncodeToString(intent.digest[:])); err != nil {
		return publicationIntent{}, err
	}
	if err := tx.Commit(); err != nil {
		cancel()
		// Keep the namespace admission gate held until a fresh transaction
		// determines whether the original request exists.
		if resolveErr := store.resolveAdmission(ctx, intent); resolveErr != nil {
			return publicationIntent{}, errors.Join(err, resolveErr)
		}
	}
	return intent, nil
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

func lockPublicationApplication(ctx context.Context, tx *sql.Tx, namespace string) error {
	var locked string
	return tx.QueryRowContext(ctx, "SELECT namespace FROM cloud_applications WHERE namespace = $1 FOR UPDATE", namespace).Scan(&locked)
}

func (store postgresPublicationStore) resolveAdmissionOnce(ctx context.Context, intent publicationIntent) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockPublicationApplication(ctx, tx, intent.key.namespace); err != nil {
		return err
	}
	_, err = readPublicationReceipt(ctx, tx, intent.key.namespace, intent.receipt.RequestID)
	return err
}

func (store postgresPublicationStore) readReceipt(ctx context.Context, namespace, id string) (publicationReceipt, error) {
	return readPublicationReceipt(ctx, store.db, namespace, id)
}

func readPublicationReceipt(ctx context.Context, query stagingQuery, namespace, id string) (publicationReceipt, error) {
	// Invalid PostgreSQL text cannot name a durable request.
	if strings.ContainsRune(id, 0) || !utf8.ValidString(id) {
		return publicationReceipt{}, sql.ErrNoRows
	}
	var receipt publicationReceipt
	var diagnostic []byte
	var failureStatus sql.NullInt64
	err := query.QueryRowContext(ctx, `SELECT request_id, operation, target_version, status, diagnostic, confirmed_at, failure_status
		FROM cloud_publication_requests WHERE namespace = $1 AND request_id = $2`, namespace, id).
		Scan(&receipt.RequestID, &receipt.Operation, &receipt.TargetVersion, &receipt.Status, &diagnostic, &receipt.ConfirmedAt, &failureStatus)
	switch receipt.Status {
	case publicationFailed:
		message := string(diagnostic)
		receipt.Message = &message
		receipt.failureStatus = int(failureStatus.Int64)
	case publicationUnconfirmed:
		receipt = receipt.asUnconfirmed()
	}
	return receipt, err
}

func (store postgresPublicationStore) record(ctx context.Context, intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return publicationReceipt{}, err
	}
	defer tx.Rollback()
	namespace, id := intent.key.namespace, intent.receipt.RequestID
	// Unconfirmed progress only changes its own request row. Keeping it
	// independent of the application lock lets it commit during admission.
	if outcome.status != publicationUnconfirmed {
		if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
			return publicationReceipt{}, err
		}
	}
	var confirmation any
	if outcome.status == publicationSucceeded {
		confirmation = outcome.confirmedAt
	}
	var failure, diagnostic any
	if outcome.status == publicationFailed {
		failure, diagnostic = outcome.failureCode, []byte(outcome.message)
	}
	result, err := tx.ExecContext(ctx, `UPDATE cloud_publication_requests
		SET status = $3, pod_uid = NULLIF($4,''), instance_id = NULLIF($5,''),
		confirmed_at = $6, failure_status = $7, diagnostic = $8
		WHERE namespace = $1 AND request_id = $2
		AND (status = 'pending' OR (status = 'unconfirmed' AND $3 = 'succeeded'))`,
		namespace, id, outcome.status, outcome.identity.PodUID, outcome.identity.InstanceID, confirmation, failure, diagnostic)
	if err != nil {
		return publicationReceipt{}, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return publicationReceipt{}, err
	}
	if count == 1 && outcome.status == publicationSucceeded {
		if _, err := tx.ExecContext(ctx, `UPDATE cloud_applications a SET current_publication = p.target_version
			FROM cloud_publication_requests p WHERE a.namespace = $1 AND p.namespace = a.namespace AND p.request_id = $2
			AND NOT EXISTS (SELECT 1 FROM cloud_publication_requests newer
				WHERE newer.namespace = p.namespace AND newer.acceptance_order > p.acceptance_order)`, namespace, id); err != nil {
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
	return receipt, nil
}
