package cloudbackend

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

var errRetentionIneligible = errors.New("application creation is no longer eligible for retention")

type retentionCreation struct {
	namespace string
	historyID string
}

type packRetentionMeasurement struct {
	EligibleBytes int64     `json:"eligibleBytes"`
	MeasuredAt    time.Time `json:"measuredAt"`
	removed       retentionRemovals
}

func (creation retentionCreation) validate() error {
	var id pgtype.UUID
	if !cloudidentity.ValidApplicationNamespace(creation.namespace) ||
		len(creation.historyID) != 36 || strings.ToLower(creation.historyID) != creation.historyID ||
		creation.historyID[8] != '-' || creation.historyID[13] != '-' ||
		creation.historyID[18] != '-' || creation.historyID[23] != '-' ||
		id.Scan(creation.historyID) != nil || id.Bytes == [16]byte{} {
		return errors.New("retention requires a valid application namespace and creation ID")
	}
	return nil
}

type applicationRetention struct {
	db      *sql.DB
	packs   packStore
	history *applicationHistory
	hooks   *retentionStorageHooks
}

type retentionStorageHooks struct {
	beforePackRemove func(string, packCandidate) error
}

func (retention applicationRetention) withCreation(ctx context.Context, creation retentionCreation,
	work func(context.Context, *sql.Tx) error,
) error {
	return withRetentionCreation(ctx, retention.db.BeginTx, creation, waitForApplicationRow, work)
}

func withRetentionCreation(ctx context.Context, begin func(context.Context, *sql.TxOptions) (*sql.Tx, error),
	creation retentionCreation, lock applicationRowLock, work func(context.Context, *sql.Tx) error,
) error {
	attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	// Bound lock acquisition and SQL work, while keeping the row locked through
	// an irreversible filesystem or SQLite operation if the caller cancels.
	txCtx, cancelTx := context.WithCancel(context.WithoutCancel(attempt))
	defer cancelTx()
	stop := context.AfterFunc(attempt, cancelTx)
	tx, err := begin(txCtx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	stop()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	app, err := lockApplicationRow(attempt, tx, creation.namespace, lock)
	if errors.Is(err, ErrApplicationNotFound) || errors.Is(err, errApplicationDeleting) ||
		(err == nil && app.historyID != creation.historyID) {
		return errRetentionIneligible
	}
	if err != nil {
		return err
	}
	if work == nil {
		return attempt.Err()
	}
	return work(attempt, tx)
}

func (retention applicationRetention) trimPacks(ctx context.Context, creation retentionCreation, limit int64) (packRetentionMeasurement, error) {
	if err := creation.validate(); err != nil {
		return packRetentionMeasurement{}, err
	}
	if limit < 0 {
		return packRetentionMeasurement{}, errors.New("pack retention limit cannot be negative")
	}
	if err := retention.withCreation(ctx, creation, nil); err != nil {
		return packRetentionMeasurement{}, err
	}
	inventory, err := retention.packs.inventory(ctx, creation.namespace)
	if err != nil {
		return packRetentionMeasurement{}, err
	}
	return retention.trimPackInventory(ctx, creation, limit, inventory)
}

func (retention applicationRetention) expireHistory(ctx context.Context, creation retentionCreation) error {
	if err := creation.validate(); err != nil {
		return err
	}
	// Reserve a Postgres connection before acquiring the shared SQLite writer.
	connectCtx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	conn, err := retention.db.Conn(connectCtx)
	cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := withRetentionCreation(ctx, conn.BeginTx, creation, waitForApplicationRow, nil); err != nil {
		return err
	}
	cutoff := retention.history.now().Add(-historyRetention)
	return retention.history.expireBefore(ctx, creation.historyID, cutoff, func(writeCtx context.Context, commit func() error) error {
		// The deletes already hold the SQLite writer. If the application row
		// is busy, roll back promptly so history appends can proceed.
		return withRetentionCreation(writeCtx, conn.BeginTx, creation, tryApplicationRow, func(attempt context.Context, _ *sql.Tx) error {
			if err := attempt.Err(); err != nil {
				return err
			}
			return commit()
		})
	})
}

type packInventorySizes struct {
	total    int64
	byDigest map[[sha256.Size]byte]int64
}

func inventorySizes(inventory []packCandidate) packInventorySizes {
	result := packInventorySizes{byDigest: make(map[[sha256.Size]byte]int64, len(inventory))}
	for _, candidate := range inventory {
		size := candidate.info.Size()
		result.total += size
		result.byDigest[candidate.digest] = size
	}
	return result
}

func (inventory packInventorySizes) eligible(protected map[[sha256.Size]byte]struct{}) int64 {
	eligible := inventory.total
	for digest := range protected {
		eligible -= inventory.byDigest[digest]
	}
	return eligible
}

type packTrimInventory struct {
	files    []packCandidate
	sizes    packInventorySizes
	deferred []packCandidate
	removed  retentionRemovals
}

func (inventory *packTrimInventory) nextEligible(protected map[[sha256.Size]byte]struct{}) (packCandidate, bool) {
	// A previously held ZIP may have become eligible since the last removal.
	for index, candidate := range inventory.deferred {
		if _, held := protected[candidate.digest]; !held {
			inventory.deferred = slices.Delete(inventory.deferred, index, index+1)
			return candidate, true
		}
	}
	for len(inventory.files) > 0 {
		candidate := inventory.files[0]
		inventory.files = inventory.files[1:]
		if _, held := protected[candidate.digest]; !held {
			return candidate, true
		}
		inventory.deferred = append(inventory.deferred, candidate)
	}
	return packCandidate{}, false
}

func (retention applicationRetention) trimNextPack(ctx context.Context, creation retentionCreation, limit int64,
	inventory *packTrimInventory,
) (bool, error) {
	var advanced bool
	err := retention.withCreation(ctx, creation, func(attempt context.Context, tx *sql.Tx) error {
		protected, err := protectedPackDigests(attempt, tx, creation.namespace)
		if err != nil {
			return err
		}
		if inventory.sizes.eligible(protected) <= limit {
			return nil
		}
		candidate, ok := inventory.nextEligible(protected)
		if !ok {
			return nil
		}
		if err := attempt.Err(); err != nil {
			return err
		}
		if retention.hooks != nil && retention.hooks.beforePackRemove != nil {
			if err := retention.hooks.beforePackRemove(creation.namespace, candidate); err != nil {
				return err
			}
		}
		removed, err := retention.packs.removeCandidate(creation.namespace, candidate)
		if err != nil {
			return err
		}
		if removed {
			inventory.removed.count++
			inventory.removed.bytes += candidate.info.Size()
		}
		// Missing or changed files are outside this observed candidate set.
		// A fresh inventory accounts for any replacements.
		inventory.sizes.total -= inventory.sizes.byDigest[candidate.digest]
		delete(inventory.sizes.byDigest, candidate.digest)
		advanced = true
		return nil
	})
	return advanced, err
}

func (retention applicationRetention) trimPackInventory(ctx context.Context, creation retentionCreation, limit int64,
	inventory []packCandidate,
) (packRetentionMeasurement, error) {
	remaining := packTrimInventory{files: inventory, sizes: inventorySizes(inventory)}
	for len(remaining.files)+len(remaining.deferred) > 0 {
		advanced, err := retention.trimNextPack(ctx, creation, limit, &remaining)
		if err != nil {
			return packRetentionMeasurement{removed: remaining.removed}, err
		}
		if !advanced {
			break
		}
	}

	fresh, err := retention.packs.inventory(ctx, creation.namespace)
	if err != nil {
		return packRetentionMeasurement{removed: remaining.removed}, err
	}
	sizes := inventorySizes(fresh)
	measurement := packRetentionMeasurement{removed: remaining.removed}
	err = retention.withCreation(ctx, creation, func(attempt context.Context, tx *sql.Tx) error {
		protected, err := protectedPackDigests(attempt, tx, creation.namespace)
		if err != nil {
			return err
		}
		measurement.EligibleBytes = sizes.eligible(protected)
		measurement.MeasuredAt = time.Now().UTC()
		return nil
	})
	return measurement, err
}
