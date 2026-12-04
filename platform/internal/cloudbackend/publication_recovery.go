package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"strings"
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

type publicationRecovery struct {
	ops        *publicationOperations
	store      postgresPublicationStore
	observer   *engineObserver
	controller *placementController
	admissions *applicationAdmissions
}

type restoreReservation struct {
	done    chan struct{}
	release func()
}

func (recovery *publicationRecovery) run() {
	ctx := recovery.ops.ctx
	var session *engineSession
	var planned []string
	for ctx.Err() == nil {
		changed := recovery.observer.changesChannel()
		target, eligible := recovery.observer.recoveryTarget()
		if eligible && session != target.session {
			namespaces, err := recovery.namespaces()
			if err != nil {
				recovery.warn(err)
				eligible = false
			} else {
				session, planned = target.session, namespaces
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

func (recovery *publicationRecovery) namespaces() ([]string, error) {
	ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
	defer cancel()
	return recovery.store.restoreNamespaces(ctx)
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
	selected, err := recovery.selection(namespace)
	if errors.Is(err, sql.ErrNoRows) {
		// The first Publish may still be pending, or it may have committed
		// between the selection and this check. Keep it in this session's plan.
		ctx, cancel := context.WithTimeout(recovery.ops.ctx, reportSQLTimeout)
		defer cancel()
		needed, err := recovery.store.hasRestoreWork(ctx, namespace)
		if err != nil || needed {
			return false, err
		}
		recovery.controller.setRestoreDiagnostic(namespace, "", "")
		return true, nil
	}
	if err != nil {
		return false, err
	}
	snapshot, err := recovery.ops.refresh(recovery.ops.ctx, target.Identity)
	if err != nil || snapshot.InstanceID != target.Identity.InstanceID {
		return false, nil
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
	settled, reservation, err := recovery.reserve(namespace, target, selected, matching, diagnostic)
	if reservation == nil {
		return settled, err
	}
	version := selected.intent.receipt.TargetVersion
	// Finish the reservation before emitting an operator warning. Logging can
	// block after the exchange and its diagnostic state have already settled.
	defer func() {
		recovery.logRestoreFailure(namespace, version, diagnostic)
	}()
	defer func() {
		ops.mu.Lock()
		delete(ops.restoring, namespace)
		close(reservation.done)
		ops.mu.Unlock()
		reservation.release()
	}()
	latest, eligible := recovery.observer.recoveryTarget()
	if !eligible || latest.session != target.session {
		return false, nil
	}

	exchange := latest.Client.Publish(ops.ctx, applicationclient.PublicationRequest{
		Namespace: namespace, PublicationVersion: version, RuntimeSettings: selected.intent.settings,
		VariableValues: values, CreationID: selected.intent.historyID, ExpectedInstanceID: latest.Identity.InstanceID,
	}, data)
	switch exchange.Disposition {
	case applicationclient.PublishAcknowledged, applicationclient.PublishAmbiguous:
		snapshot, err := ops.refresh(ops.ctx, latest.Identity)
		if err != nil || !observesVersion(snapshot, namespace, version) {
			diagnostic = restoreUnconfirmed
		}
	case applicationclient.PublishRejected, applicationclient.PublishWrongInstance:
		diagnostic = exchange.Message
	case applicationclient.PublishUnsent:
		diagnostic = "Could not connect to the execution engine for restore."
	}
	recovery.controller.setRestoreDiagnostic(namespace, version, diagnostic)
	return true, nil
}

func (recovery *publicationRecovery) reserve(namespace string, target EngineTarget,
	selected restoreSelection, matching bool, diagnostic string,
) (bool, *restoreReservation, error) {
	// Apply the diagnostic while its selection is current, but write to the
	// operator log only after releasing the row lock and admission gate.
	var logFailure bool
	defer func() {
		if logFailure {
			recovery.logRestoreFailure(namespace, selected.intent.receipt.TargetVersion, diagnostic)
		}
	}()
	ops := recovery.ops
	ctx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
	defer cancel()
	tx, err := recovery.store.db.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, err
	}
	defer tx.Rollback()
	app, err := lockApplication(ctx, tx, namespace)
	if errors.Is(err, errApplicationDeleting) || errors.Is(err, ErrApplicationNotFound) {
		return true, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	if app.historyID != selected.intent.historyID {
		return false, nil, nil
	}
	// Take the row lock before the process gate. Delete uses NOWAIT for the
	// row lock, so it cannot wait on a restore claim that is entering the gate.
	entry, unlock := recovery.admissions.lock(namespace)
	defer unlock()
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
	if err := checkPublicationSlot(ctx, tx, namespace); err != nil {
		var busy publicationSelection
		if errors.As(err, &busy) {
			return false, nil, nil
		}
		return false, nil, err
	}
	if matching || diagnostic != "" {
		recovery.controller.setRestoreDiagnostic(namespace, selected.intent.receipt.TargetVersion, diagnostic)
		logFailure = diagnostic != ""
		return true, nil, nil
	}
	ops.mu.Lock()
	defer ops.mu.Unlock()
	if ops.restoring[namespace] != nil {
		return false, nil, nil
	}
	if err := recordApplicationWriter(ctx, tx, app.historyID, target.Identity); err != nil {
		return false, nil, err
	}
	if err := tx.Commit(); err != nil {
		return false, nil, err
	}
	done := make(chan struct{})
	ops.restoring[namespace] = done
	return true, &restoreReservation{done: done, release: entry.hold()}, nil
}

func (recovery *publicationRecovery) logRestoreFailure(namespace, version, message string) {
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
