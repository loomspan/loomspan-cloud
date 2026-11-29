package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const restoreUnconfirmed = "Restore could not be confirmed"

type restoreDiagnostic struct {
	version string
	message string
}

func (controller *placementController) setRestoreDiagnostic(namespace, version, message string) {
	controller.restoreMu.Lock()
	defer controller.restoreMu.Unlock()
	if message == "" {
		delete(controller.restoreDiagnostics, namespace)
		return
	}
	if controller.restoreDiagnostics == nil {
		controller.restoreDiagnostics = make(map[string]*restoreDiagnostic)
	}
	controller.restoreDiagnostics[namespace] = &restoreDiagnostic{version, message}
}

func (controller *placementController) restoreDiagnostic(namespace, version string) *string {
	controller.restoreMu.Lock()
	defer controller.restoreMu.Unlock()
	diagnostic := controller.restoreDiagnostics[namespace]
	if diagnostic != nil && diagnostic.version == version {
		return &diagnostic.message
	}
	return nil
}

func (controller *placementController) snapshotRestoreDiagnostics() map[string]*restoreDiagnostic {
	controller.restoreMu.Lock()
	defer controller.restoreMu.Unlock()
	return maps.Clone(controller.restoreDiagnostics)
}

func (controller *placementController) clearRestoreDiagnostic(namespace string, diagnostic *restoreDiagnostic) {
	controller.restoreMu.Lock()
	defer controller.restoreMu.Unlock()
	if controller.restoreDiagnostics[namespace] == diagnostic {
		delete(controller.restoreDiagnostics, namespace)
	}
}

type startupReconciliation struct {
	busy     chan struct{}
	complete atomic.Bool
}

type publicationRecovery struct {
	ops        *publicationOperations
	store      postgresPublicationStore
	observer   *engineObserver
	controller *placementController
	cutoff     int64
	startup    sync.Map // namespace -> *startupReconciliation
}

func (recovery *publicationRecovery) startupComplete(namespace string) bool {
	if recovery.cutoff == 0 {
		return true
	}
	work, ok := recovery.startup.Load(namespace)
	return ok && work.(*startupReconciliation).complete.Load()
}

func (recovery *publicationRecovery) ensureStartup(namespace string) error {
	if recovery.startupComplete(namespace) {
		return nil
	}
	value, _ := recovery.startup.LoadOrStore(namespace, &startupReconciliation{busy: make(chan struct{}, 1)})
	work := value.(*startupReconciliation)
	select {
	case <-recovery.ops.ctx.Done():
		return recovery.ops.ctx.Err()
	case work.busy <- struct{}{}:
		defer func() { <-work.busy }()
	}
	if work.complete.Load() {
		return nil
	}
	ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
	err := recovery.store.classifyInterrupted(ctx, namespace, recovery.cutoff)
	cancel()
	if err == nil {
		err = recovery.reconcileOutstanding(namespace, recovery.cutoff)
	}
	if err == nil {
		work.complete.Store(true)
	}
	return err
}

func (recovery *publicationRecovery) outstandingRequests(namespace string, cutoff int64) ([]recoveryRequest, error) {
	ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
	defer cancel()
	return recovery.store.outstandingRequests(ctx, namespace, cutoff)
}

func (recovery *publicationRecovery) reconcileOutstanding(namespace string, cutoff int64) error {
	requests, err := recovery.outstandingRequests(namespace, cutoff)
	if err != nil {
		return err
	}
	observations := make(map[EngineIdentity]*applicationclient.Instance)
	for _, request := range requests {
		identity := request.dispatch.identity
		if _, known := observations[identity]; !known && !recovery.observer.provesExit(request.dispatch) {
			instance, err := recovery.ops.refresh(recovery.ops.ctx, identity)
			observations[identity] = nil
			if err == nil {
				observations[identity] = &instance
			}
		}
		if err := recovery.reconcileRequest(request, observations[identity]); err != nil {
			return err
		}
	}
	return nil
}

func (recovery *publicationRecovery) reconcileRestoreObservation(requests []recoveryRequest, identity EngineIdentity, snapshot applicationclient.Instance) error {
	for _, request := range requests {
		if request.dispatch.identity == identity {
			if err := recovery.reconcileRequest(request, &snapshot); err != nil {
				return err
			}
		}
	}
	return nil
}

func (recovery *publicationRecovery) reconcileRequest(request recoveryRequest, observed *applicationclient.Instance) error {
	receipt := request.intent.receipt
	// Progress persistence can lag past the dispatch hold. After the attempt
	// leaves the live queue, its committed marker still requires reconciliation.
	// A marked pending attempt still in the queue may not have sent anything.
	if receipt.Status == publicationPending && recovery.ops.isQueued(request.intent.key.namespace, receipt.RequestID) {
		return nil
	}
	if observed != nil && matchesPublicationObservation(receipt.Operation, request.intent.key.namespace, receipt.TargetVersion, request.dispatch, *observed) {
		ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
		defer cancel()
		_, err := recovery.store.record(ctx, request.intent, publicationOutcome{status: publicationSucceeded, confirmedAt: time.Now()})
		return err
	}
	if recovery.observer.provesExit(request.dispatch) {
		ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
		defer cancel()
		_, err := recovery.store.closeExitedPublication(ctx, request.intent)
		return err
	}
	return nil
}

func (recovery *publicationRecovery) run() {
	ctx := recovery.ops.ctx
	var session *engineSession
	var planned []string
	for ctx.Err() == nil {
		changed := recovery.observer.changesChannel()
		target, eligible := recovery.observer.recoveryTarget()
		if eligible && session != target.session {
			namespaces, err := recovery.namespaces(math.MaxInt64, true)
			if err != nil {
				recovery.warn(err)
				eligible = false
			} else {
				session, planned = target.session, namespaces
			}
		}
		if recovery.cutoff != 0 {
			namespaces, err := recovery.namespaces(recovery.cutoff, false)
			if err != nil {
				recovery.warn(err)
			}
			for _, namespace := range namespaces {
				if err := recovery.ensureStartup(namespace); err != nil {
					recovery.warn(err)
					continue
				}
				if err := recovery.reconcileOutstanding(namespace, recovery.cutoff); err != nil {
					recovery.warn(err)
				}
			}
		}
		if eligible {
			pending := planned[:0]
			for _, namespace := range planned {
				settled, err := recovery.restore(namespace, target)
				if err != nil {
					recovery.warn(err)
				}
				if !settled {
					pending = append(pending, namespace)
				}
			}
			planned = pending
			recovery.clearObservedDiagnostics(target)
		}
		timer := time.NewTimer(publicationRetryInterval)
		select {
		case <-ctx.Done():
		case <-changed:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (recovery *publicationRecovery) namespaces(cutoff int64, restore bool) ([]string, error) {
	ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
	defer cancel()
	return recovery.store.recoveryNamespaces(ctx, cutoff, restore)
}

func (recovery *publicationRecovery) warn(err error) {
	if recovery.ops.ctx.Err() == nil {
		recovery.ops.logger.Warn("Publication recovery could not read or update durable state", "reason", databaseReason(err))
	}
}

func (recovery *publicationRecovery) selection(namespace string) (restoreSelection, error) {
	ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
	defer cancel()
	return recovery.store.restoreSelection(ctx, recovery.store.db, namespace)
}

// restore returns settled for this Console session after a matching observation
// or one actual attempt. A changed target or accepted intent leaves it eligible
// for reevaluation without granting a second exchange in this session.
func (recovery *publicationRecovery) restore(namespace string, target EngineTarget) (bool, error) {
	if err := recovery.ensureStartup(namespace); err != nil {
		return false, err
	}
	recovery.ops.mu.Lock()
	queue := recovery.ops.queues[namespace]
	busy := queue != nil && len(queue.items) != 0
	recovery.ops.mu.Unlock()
	if busy {
		return false, nil
	}
	if err := recovery.reconcileOutstanding(namespace, math.MaxInt64); err != nil {
		return false, err
	}
	selected, err := recovery.selection(namespace)
	if errors.Is(err, sql.ErrNoRows) {
		recovery.controller.setRestoreDiagnostic(namespace, "", "")
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// Read dispatch markers before probing. An observation cannot confirm a
	// same-version Restart whose pre-dispatch generation was captured later.
	requests, err := recovery.outstandingRequests(namespace, math.MaxInt64)
	if err != nil {
		return false, err
	}
	snapshot, err := recovery.ops.refresh(recovery.ops.ctx, target.Identity)
	if err != nil || snapshot.InstanceID != target.Identity.InstanceID {
		return false, nil
	}
	// This newer observation may confirm a dispatch that was still outstanding
	// during the first probe. Commit that outcome before claiming a restore.
	// The claim will discard this selection if confirmation advanced current.
	if err := recovery.reconcileRestoreObservation(requests, target.Identity, snapshot); err != nil {
		return false, err
	}
	var data []byte
	var values map[string]string
	var diagnostic string
	matching := observesVersion(snapshot, namespace, selected.intent.receipt.TargetVersion)
	if !matching {
		data, values, diagnostic = recovery.prepare(selected.intent)
	}
	return recovery.claim(namespace, target, selected, matching, data, values, diagnostic)
}

func (recovery *publicationRecovery) clearObservedDiagnostics(target EngineTarget) {
	controller := recovery.controller
	diagnostics := controller.snapshotRestoreDiagnostics()
	if len(diagnostics) == 0 {
		return
	}
	recovery.observer.mu.Lock()
	current, eligible, _ := recovery.observer.targetLocked(false, "")
	if !eligible || current.session != target.session {
		recovery.observer.mu.Unlock()
		return
	}
	snapshot := cloneInstance(current.session.snapshot)
	recovery.observer.mu.Unlock()
	for namespace, diagnostic := range diagnostics {
		selected, err := recovery.selection(namespace)
		if !observesVersion(snapshot, namespace, diagnostic.version) && !errors.Is(err, sql.ErrNoRows) &&
			(err != nil || selected.intent.receipt.TargetVersion == diagnostic.version) {
			continue
		}
		controller.clearRestoreDiagnostic(namespace, diagnostic)
	}
}

func (recovery *publicationRecovery) prepare(intent publicationIntent) ([]byte, map[string]string, string) {
	data, err := recovery.store.readPack(intent)
	if err != nil {
		return nil, nil, "Could not read or verify the current ZIP for restore."
	}
	pack, err := publicationpack.Inspect(intent.key.namespace, data)
	if err != nil {
		return nil, nil, invalidPublicationPack(err)
	}
	values, err := recovery.ops.resolveValues(intent.key.namespace, pack.Variables)
	if err != nil {
		recovery.warn(err)
		return nil, nil, "Could not read the application variables for the current ZIP."
	}
	if missing := missingVariables(pack.Variables, func(name string) bool {
		return !publicationpack.BlankValue(values[name])
	}); len(missing) != 0 {
		var message strings.Builder
		message.WriteString("The current ZIP requires application variables before restore.")
		writeMissingVariables(&message, missing)
		return nil, nil, message.String()
	}
	return data, values, ""
}

func (recovery *publicationRecovery) claim(namespace string, target EngineTarget, selected restoreSelection, matching bool,
	data []byte, values map[string]string, diagnostic string,
) (bool, error) {
	ops := recovery.ops
	queue := ops.acquire(namespace)
	if queue == nil {
		return false, nil
	}
	defer ops.release(namespace, queue)
	claimed, done, err := recovery.reserve(namespace, queue, target, selected, matching, diagnostic != "")
	if !claimed {
		return false, err
	}
	if done == nil {
		recovery.report(namespace, selected, diagnostic)
		return true, nil
	}
	defer func() {
		ops.mu.Lock()
		queue.restoring = nil
		if len(queue.items) != 0 {
			markPublicationEligible(queue.items[0], time.Now())
		}
		close(done)
		ops.mu.Unlock()
	}()
	latest, eligible := recovery.observer.recoveryTarget()
	if !eligible || latest.session != target.session {
		return false, nil
	}

	version := selected.intent.receipt.TargetVersion
	exchange := latest.Client.Publish(ops.ctx, namespace, version, data, selected.intent.settings, values)
	switch exchange.Disposition {
	case applicationclient.PublishAcknowledged, applicationclient.PublishAmbiguous:
		snapshot, err := ops.refresh(ops.ctx, latest.Identity)
		if err != nil || !observesVersion(snapshot, namespace, version) {
			diagnostic = restoreUnconfirmed
		}
	case applicationclient.PublishRejected:
		diagnostic = exchange.Message
	case applicationclient.PublishUnsent:
		diagnostic = "Could not connect to the execution engine for restore."
	}
	recovery.report(namespace, selected, diagnostic)
	return true, nil
}

func (recovery *publicationRecovery) reserve(namespace string, queue *publicationQueue, target EngineTarget,
	selected restoreSelection, matching, failedPreparation bool,
) (bool, chan struct{}, error) {
	ops := recovery.ops
	select {
	case <-ops.ctx.Done():
		return false, nil, nil
	case queue.admitting <- struct{}{}:
	}
	defer func() { <-queue.admitting }()
	ctx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
	defer cancel()
	tx, err := recovery.store.db.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, err
	}
	defer tx.Rollback()
	// A late confirmation changes current under the application lock even
	// when its attempt has already left the dispatch queue.
	if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return false, nil, err
	}
	current, err := recovery.store.restoreSelection(ctx, tx, namespace)
	if err != nil || current.requestID != selected.requestID || current.order != selected.order {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return false, nil, err
	}
	latest, eligible := recovery.observer.recoveryTarget()
	if !eligible || latest.session != target.session {
		return false, nil, nil
	}
	ops.mu.Lock()
	defer ops.mu.Unlock()
	if len(queue.items) != 0 && !matching {
		return false, nil, nil
	}
	if matching || failedPreparation {
		return true, nil, nil
	}
	done := make(chan struct{})
	queue.restoring = done
	return true, done, nil
}

func (recovery *publicationRecovery) report(namespace string, selection restoreSelection, message string) {
	version := selection.intent.receipt.TargetVersion
	recovery.controller.setRestoreDiagnostic(namespace, version, message)
	if message != "" && recovery.ops.ctx.Err() == nil {
		recovery.ops.logger.Warn("Publication restore failed", "application", namespace, "version", version, "diagnostic", message)
	}
}

func observesVersion(snapshot applicationclient.Instance, namespace, version string) bool {
	for _, row := range snapshot.Namespaces {
		if row.Namespace == namespace && row.PublicationVersion != nil && *row.PublicationVersion == version {
			return true
		}
	}
	return false
}
