package cloudbackend

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type retainedPackOperations struct {
	db    *sql.DB
	packs retainedPackReader
}

type retainedPackReader interface {
	read(namespace string, digest [sha256.Size]byte) ([]byte, error)
}

type retainedPackHistory struct {
	Staged    []retainedStagedPack    `json:"staged"`
	Published []retainedPublishedPack `json:"published"`
}

type retainedStagedPack struct {
	RevisionID string    `json:"stagedRevisionId"`
	StagedBy   string    `json:"stagedBy"`
	StagedAt   time.Time `json:"stagedAt"`
	Current    bool      `json:"current"`
	// The outer pointer represents the requested projection. Its value is
	// nil if no validation has completed.
	Validation **stageValidation `json:"validation,omitempty"`
	digest     storedDigest
}

type retainedPublishedPack struct {
	Version          string    `json:"publicationVersion"`
	PublishedBy      string    `json:"publishedBy"`
	FirstConfirmedAt time.Time `json:"firstConfirmedAt"`
	Current          bool      `json:"current"`
	digest           storedDigest
}

type packSelectorKind uint8

const (
	stagedPackSelector packSelectorKind = iota + 1
	publishedPackSelector
)

const errInvalidPackSelector = invalidApplicationInput("Supply exactly one nonempty stagedRevisionId or publicationVersion query parameter.")

type packSelector struct {
	kind packSelectorKind
	id   string
}

type retainedPackDownload struct {
	data   []byte
	digest [sha256.Size]byte
}

var errRetainedPackStorage = errors.New("check retained pack storage availability and access")

func packUnavailable(err error) bool {
	return errors.Is(err, errPackMissing) || errors.Is(err, errPackNotRegular) || errors.Is(err, errPackDigestMismatch)
}

func (ops retainedPackOperations) readPack(namespace string, digest [sha256.Size]byte) ([]byte, error) {
	data, err := ops.packs.read(namespace, digest)
	if err != nil && !packUnavailable(err) {
		return nil, errors.Join(errRetainedPackStorage, err)
	}
	return data, err
}

// list reads only the authorized namespace. Metadata is read in one snapshot
// before checking the files, so reads establish no retention hold.
func (ops retainedPackOperations) list(ctx context.Context, app Application, includeValidation bool) (retainedPackHistory, error) {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	staged, published, err := ops.listMetadata(query, app.Namespace, includeValidation)
	cancel()
	if err != nil {
		return retainedPackHistory{}, err
	}

	verified := make(map[storedDigest]bool)
	available := func(digest storedDigest) (bool, error) {
		if found, ok := verified[digest]; ok {
			return found, nil
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		_, err := ops.readPack(app.Namespace, digest)
		if err != nil && !packUnavailable(err) {
			return false, err
		}
		verified[digest] = err == nil
		return err == nil, nil
	}

	history := retainedPackHistory{Staged: staged[:0], Published: published[:0]}
	for _, pack := range staged {
		keep, err := available(pack.digest)
		if err != nil {
			return retainedPackHistory{}, err
		}
		if keep {
			history.Staged = append(history.Staged, pack)
		}
	}
	for _, pack := range published {
		keep, err := available(pack.digest)
		if err != nil {
			return retainedPackHistory{}, err
		}
		if keep {
			history.Published = append(history.Published, pack)
		}
	}
	return history, nil
}

func (ops retainedPackOperations) listMetadata(ctx context.Context, namespace string, includeValidation bool) ([]retainedStagedPack, []retainedPublishedPack, error) {
	tx, err := ops.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	staged, err := listStagedPacks(ctx, tx, namespace, includeValidation)
	if err != nil {
		return nil, nil, err
	}
	published, err := listPublishedPacks(ctx, tx, namespace)
	if err != nil {
		return nil, nil, err
	}
	return staged, published, tx.Commit()
}

func listStagedPacks(ctx context.Context, tx *sql.Tx, namespace string, includeValidation bool) ([]retainedStagedPack, error) {
	columns := "r.revision_id, r.staged_by, r.staged_at, COALESCE(r.revision_id = a.current_staged_revision, false), r.digest"
	if includeValidation {
		columns += ", r.completed_report, r.checked_at"
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+columns+`
		FROM cloud_staged_revisions r JOIN cloud_applications a ON a.namespace = r.namespace
		WHERE r.namespace = $1 ORDER BY r.staged_at DESC, r.revision_id`, namespace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	packs := make([]retainedStagedPack, 0)
	for rows.Next() {
		var pack retainedStagedPack
		var rawReport []byte
		var checkedAt *time.Time
		dest := []any{&pack.RevisionID, &pack.StagedBy, &pack.StagedAt, &pack.Current, &pack.digest}
		if includeValidation {
			dest = append(dest, &rawReport, &checkedAt)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if includeValidation {
			report, err := decodeSavedValidation(rawReport)
			if err != nil {
				return nil, err
			}
			var validation *stageValidation
			if report != nil {
				feedback := completedFeedback(report, checkedAt)
				validation = &feedback
			}
			pack.Validation = &validation
		}
		packs = append(packs, pack)
	}
	return packs, rows.Err()
}

const confirmedOriginPredicate = "p.operation = 'publish' AND p.status = 'succeeded'"

func listPublishedPacks(ctx context.Context, tx *sql.Tx, namespace string) ([]retainedPublishedPack, error) {
	rows, err := tx.QueryContext(ctx, `SELECT p.target_version, p.actor, p.confirmed_at,
		COALESCE(p.request_id = a.current_publication_request_id, false), p.digest
		FROM cloud_publication_requests p JOIN cloud_applications a ON a.namespace = p.namespace
		WHERE p.namespace = $1 AND `+confirmedOriginPredicate+" ORDER BY p.confirmed_at DESC, p.target_version", namespace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	packs := make([]retainedPublishedPack, 0)
	for rows.Next() {
		var pack retainedPublishedPack
		if err := rows.Scan(&pack.Version, &pack.PublishedBy, &pack.FirstConfirmedAt, &pack.Current, &pack.digest); err != nil {
			return nil, err
		}
		packs = append(packs, pack)
	}
	return packs, rows.Err()
}

// download scopes the selector to the authorized application before opening a
// digest-derived path and verifying the original ZIP.
func (ops retainedPackOperations) download(ctx context.Context, app Application, selector packSelector) (retainedPackDownload, error) {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	digest, err := ops.lookupDigest(query, revisionKey{app.Namespace, selector.id}, selector.kind)
	cancel()
	if err != nil {
		return retainedPackDownload{}, err
	}
	if err := ctx.Err(); err != nil {
		return retainedPackDownload{}, err
	}
	data, err := ops.readPack(app.Namespace, digest)
	if packUnavailable(err) {
		return retainedPackDownload{}, sql.ErrNoRows
	}
	return retainedPackDownload{data: data, digest: digest}, err
}

func (ops retainedPackOperations) lookupDigest(ctx context.Context, key revisionKey, kind packSelectorKind) ([sha256.Size]byte, error) {
	switch kind {
	case stagedPackSelector:
		return lookupStagedDigest(ctx, ops.db, key)
	case publishedPackSelector:
		if strings.ContainsRune(key.id, 0) || !utf8.ValidString(key.id) {
			return [sha256.Size]byte{}, sql.ErrNoRows
		}
		var digest storedDigest
		err := ops.db.QueryRowContext(ctx, `SELECT p.digest FROM cloud_publication_requests p
			WHERE p.namespace = $1 AND p.target_version = $2 AND `+confirmedOriginPredicate, key.namespace, key.id).Scan(&digest)
		return [sha256.Size]byte(digest), err
	default:
		return [sha256.Size]byte{}, errors.New("invalid pack selector kind")
	}
}
