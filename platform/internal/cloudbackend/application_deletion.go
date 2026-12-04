package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

var (
	errApplicationDeletionBusy        = errors.New("Application management work is in progress. Retry deletion later.")
	errApplicationDeletionUnavailable = errors.New("Could not confirm application deletion. Retry the request.")
)

// The shared backend runtime owns one registry. The namespace mutex orders
// admission decisions and is never held for the lifetime of admitted work.
type applicationAdmissions struct {
	mu        sync.Mutex
	entries   map[string]*applicationAdmission
	producers map[string]*historyProducers
}

type historyProducers struct {
	count int
	done  chan struct{}
}

// holdHistory is called under the namespace gate or while an admitted
// management hold still prevents deletion.
func (registry *applicationAdmissions) holdHistory(id string) func() {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.producers == nil {
		registry.producers = make(map[string]*historyProducers)
	}
	group := registry.producers[id]
	if group == nil {
		group = &historyProducers{done: make(chan struct{})}
		registry.producers[id] = group
	}
	group.count++
	return func() {
		registry.mu.Lock()
		defer registry.mu.Unlock()
		group.count--
		if group.count == 0 {
			delete(registry.producers, id)
			close(group.done)
		}
	}
}

func (registry *applicationAdmissions) waitHistory(ctx context.Context, id string) error {
	registry.mu.Lock()
	group := registry.producers[id]
	registry.mu.Unlock()
	if group == nil {
		return ctx.Err()
	}
	select {
	case <-group.done:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

type applicationAdmission struct {
	registry  *applicationAdmissions
	namespace string
	mu        sync.Mutex
	refs      int // protected by the registry mutex
	writers   atomic.Int64
}

func (registry *applicationAdmissions) acquire(namespace string) *applicationAdmission {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.entries == nil {
		registry.entries = make(map[string]*applicationAdmission)
	}
	entry := registry.entries[namespace]
	if entry == nil {
		entry = &applicationAdmission{registry: registry, namespace: namespace}
		registry.entries[namespace] = entry
	}
	entry.refs++
	return entry
}

func (registry *applicationAdmissions) lock(namespace string) (*applicationAdmission, func()) {
	entry := registry.acquire(namespace)
	entry.mu.Lock()
	return entry, func() {
		entry.mu.Unlock()
		entry.releaseReference()
	}
}

// hold is called under the admission gate or while the parent hold is live.
func (entry *applicationAdmission) hold() func() {
	entry.registry.mu.Lock()
	entry.refs++
	entry.registry.mu.Unlock()
	entry.writers.Add(1)
	return sync.OnceFunc(func() {
		entry.writers.Add(-1)
		entry.releaseReference()
	})
}

func (entry *applicationAdmission) releaseReference() {
	entry.registry.mu.Lock()
	defer entry.registry.mu.Unlock()
	entry.refs--
	if entry.refs == 0 {
		delete(entry.registry.entries, entry.namespace)
	}
}

func (state *RuntimeState) DeleteApplication(ctx context.Context, caller cloudauth.Caller, namespace string) (Application, error) {
	admitted, err := state.Applications.requireActiveApplication(ctx, caller, namespace, OwnerPermission)
	if err != nil {
		return Application{}, err
	}
	entry := state.Applications.admissions.acquire(namespace)
	defer entry.releaseReference()
	// An established hold already determines the result. A concurrent write
	// or restore admission may be using the gate to recheck PostgreSQL.
	if entry.writers.Load() != 0 {
		return Application{}, errApplicationDeletionBusy
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.writers.Load() != 0 {
		return Application{}, errApplicationDeletionBusy
	}
	app, err := deleteIdleApplication(ctx, state.DB, admitted)
	if err == nil && state.deletions != nil {
		state.deletions.start(app)
	}
	return app, err
}

func deleteIdleApplication(ctx context.Context, db *sql.DB, admitted Application) (Application, error) {
	attempt, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	// Read the pending slot without taking the row lock. Outcome processing may
	// already hold that lock, but the accepted work still owns the slot.
	if err := checkDeletionPublicationSlot(attempt, db, admitted.Namespace); err != nil {
		return Application{}, err
	}
	tx, err := db.BeginTx(attempt, nil)
	if err != nil {
		return Application{}, fmt.Errorf("%w: %w", errApplicationDeletionUnavailable, err)
	}
	defer tx.Rollback()
	app, err := lockApplicationRow(attempt, tx, admitted.Namespace, tryApplicationRow)
	if errors.Is(err, ErrApplicationNotFound) || errors.Is(err, errApplicationDeleting) {
		return Application{}, err
	}
	if err != nil {
		return Application{}, fmt.Errorf("%w: %w", errApplicationDeletionUnavailable, err)
	}
	if app.historyID != admitted.historyID || app.OwnerID != admitted.OwnerID {
		return Application{}, ErrApplicationNotFound
	}
	if err := checkDeletionPublicationSlot(attempt, tx, app.Namespace); err != nil {
		return Application{}, err
	}
	if _, err := tx.ExecContext(attempt, `UPDATE cloud_applications SET lifecycle_state = 'Deleting' WHERE namespace = $1`, app.Namespace); err != nil {
		return Application{}, fmt.Errorf("%w: %w", errApplicationDeletionUnavailable, err)
	}
	if err := tx.Commit(); err != nil {
		resolve, stop := context.WithTimeout(context.WithoutCancel(ctx), reportSQLTimeout)
		defer stop()
		current, readErr := findApplication(resolve, db, app.Namespace)
		if readErr == nil && current.historyID == app.historyID && current.OwnerID == app.OwnerID && current.State == ApplicationDeleting {
			return current, nil
		}
		return Application{}, fmt.Errorf("%w: %w", errApplicationDeletionUnavailable, errors.Join(err, readErr))
	}
	app.State = ApplicationDeleting
	return app, nil
}

func checkDeletionPublicationSlot(ctx context.Context, query stagingQuery, namespace string) error {
	var pending bool
	err := query.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cloud_publication_requests
		WHERE namespace = $1 AND `+outstandingPublication+`)`, namespace).Scan(&pending)
	if err != nil {
		return fmt.Errorf("%w: %w", errApplicationDeletionUnavailable, err)
	}
	if pending {
		return errApplicationDeletionBusy
	}
	return nil
}
