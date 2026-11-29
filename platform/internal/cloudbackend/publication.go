package cloudbackend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const (
	publicationQueueWait        = 90 * time.Second
	publicationConfirmationWait = 30 * time.Second
	publicationDispatchHold     = 60 * time.Second
	publicationRetryInterval    = time.Second
)

type publicationOperations struct {
	ctx        context.Context
	store      publicationStore
	readValues func(context.Context, string, []string) (map[string]string, error)
	placement  func() (EngineTarget, bool, bool)
	refresh    func(context.Context, EngineIdentity) (applicationclient.Instance, error)
	exchange   func(publicationIntent) (publicationOutcome, applicationclient.PublishResult)
	logger     *slog.Logger
	recovery   *publicationRecovery

	mu      sync.Mutex
	queues  map[string]*publicationQueue
	closed  bool
	workers sync.WaitGroup
}

type publicationQueue struct {
	admitting chan struct{}
	users     int
	items     []*publicationAttempt
	holdUntil time.Time
	restoring chan struct{}
}

type publicationAttempt struct {
	intent         publicationIntent
	enqueuedAt     time.Time
	eligibleAt     time.Time // protected by publicationOperations.mu
	eligible       chan struct{}
	confirming     chan struct{}
	confirmationAt time.Time
	snapshotMatch  chan struct{}
	snapshotAt     time.Time
	done           chan struct{}
	result         publicationReceipt
	resultAt       time.Time
}

func newPublicationOperations(ctx context.Context, store publicationStore,
	readValues func(context.Context, string, []string) (map[string]string, error),
	placement func() (EngineTarget, bool, bool),
	refresh func(context.Context, EngineIdentity) (applicationclient.Instance, error), logger *slog.Logger,
) *publicationOperations {
	ops := &publicationOperations{
		ctx: ctx, store: store, readValues: readValues, placement: placement, refresh: refresh, logger: logger,
		queues: make(map[string]*publicationQueue),
	}
	ops.exchange = ops.dispatchPublish
	return ops
}

func (ops *publicationOperations) acquire(namespace string) *publicationQueue {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	if ops.closed || ops.ctx.Err() != nil {
		return nil
	}
	queue := ops.queues[namespace]
	if queue == nil {
		queue = &publicationQueue{admitting: make(chan struct{}, 1)}
		ops.queues[namespace] = queue
	}
	queue.users++
	ops.workers.Add(1)
	return queue
}

func (ops *publicationOperations) release(namespace string, queue *publicationQueue) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	queue.users--
	ops.dropEmptyQueue(namespace, queue)
	ops.workers.Done()
}

func (ops *publicationOperations) dropEmptyQueue(namespace string, queue *publicationQueue) {
	if queue.users == 0 && len(queue.items) == 0 {
		delete(ops.queues, namespace)
	}
}

func (ops *publicationOperations) isQueued(namespace, requestID string) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	queue := ops.queues[namespace]
	return queue != nil && slices.ContainsFunc(queue.items, func(attempt *publicationAttempt) bool {
		return attempt.intent.receipt.RequestID == requestID
	})
}

func (ops *publicationOperations) publish(ctx context.Context, namespace, actor string, selection publishSelection) (publicationReceipt, error) {
	return ops.submitAndAwait(ctx, namespace, actor, publicationOperationPublish, selection)
}

func (ops *publicationOperations) restart(ctx context.Context, namespace, actor string) (publicationReceipt, error) {
	return ops.submitAndAwait(ctx, namespace, actor, publicationOperationRestart, publishSelection{})
}

func (ops *publicationOperations) submitAndAwait(ctx context.Context, namespace, actor, operation string, selection publishSelection) (publicationReceipt, error) {
	queue, attempt, err := ops.submit(ctx, namespace, actor, operation, selection)
	if err != nil {
		return publicationReceipt{}, err
	}
	receipt, err := ops.await(ctx, queue, attempt)
	if err == nil || ops.ctx.Err() == nil {
		return receipt, err
	}
	// Server shutdown cancels the HTTP handler as well as the worker. The
	// committed acceptance still supplies an addressable receipt.
	select {
	case <-attempt.done:
		return attempt.result, nil
	default:
	}
	select {
	case <-attempt.confirming:
		return attempt.intent.receipt.asUnconfirmed(), nil
	default:
		return attempt.intent.receipt, nil
	}
}

func (ops *publicationOperations) submit(ctx context.Context, namespace, actor, operation string, selection publishSelection) (*publicationQueue, *publicationAttempt, error) {
	queue := ops.acquire(namespace)
	if queue == nil {
		return nil, nil, errPublicationUnavailable
	}
	defer ops.release(namespace, queue)
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-ops.ctx.Done():
		return nil, nil, ops.ctx.Err()
	case queue.admitting <- struct{}{}:
		defer func() { <-queue.admitting }()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	// Process lifetime owns admission once it begins. Register a committed
	// intent while still holding the namespace's acceptance gate.
	var intent publicationIntent
	var err error
	if operation == publicationOperationRestart {
		intent, err = ops.store.acceptRestart(ops.ctx, namespace, actor)
	} else {
		intent, err = ops.store.accept(ops.ctx, namespace, actor, selection)
	}
	if err != nil {
		return nil, nil, err
	}
	attempt := &publicationAttempt{
		intent: intent, eligible: make(chan struct{}), confirming: make(chan struct{}),
		snapshotMatch: make(chan struct{}), done: make(chan struct{}),
	}
	ops.mu.Lock()
	attempt.enqueuedAt = time.Now()
	queue.items = append(queue.items, attempt)
	if len(queue.items) == 1 {
		if queue.restoring == nil && (ops.recovery == nil || ops.recovery.startupComplete(namespace)) {
			markPublicationEligible(attempt, attempt.enqueuedAt)
		}
		ops.workers.Go(func() { ops.run(namespace, queue) })
	}
	ops.mu.Unlock()
	return queue, attempt, nil
}

func markPublicationEligible(attempt *publicationAttempt, at time.Time) {
	if attempt.eligibleAt.IsZero() {
		attempt.eligibleAt = at
		close(attempt.eligible)
	}
}

func (ops *publicationOperations) await(ctx context.Context, queue *publicationQueue, attempt *publicationAttempt) (publicationReceipt, error) {
	deadline := attempt.enqueuedAt.Add(publicationQueueWait)
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return publicationReceipt{}, ctx.Err()
	case <-ops.ctx.Done():
		return publicationReceipt{}, ops.ctx.Err()
	case <-attempt.eligible:
	case <-timer.C:
	}
	ops.mu.Lock()
	// The next item may have become eligible before the queue worker
	// processes a completed predecessor or a scheduled hold expiry.
	if len(queue.items) > 1 && queue.items[1] == attempt {
		release := publicationRelease(queue.items[0], queue.holdUntil)
		if !release.IsZero() && !time.Now().Before(release) {
			markPublicationEligible(attempt, laterTime(release, attempt.enqueuedAt))
		}
	}
	eligibleAt := attempt.eligibleAt
	ops.mu.Unlock()
	if eligibleAt.IsZero() || eligibleAt.After(deadline) {
		return attempt.intent.receipt, nil
	}
	timer.Stop()

	select {
	case <-ctx.Done():
		return publicationReceipt{}, ctx.Err()
	case <-ops.ctx.Done():
		return publicationReceipt{}, ops.ctx.Err()
	case <-attempt.done:
	case <-attempt.confirming:
		return ops.awaitConfirmation(ctx, attempt)
	}
	select {
	case <-attempt.confirming:
		return ops.awaitConfirmation(ctx, attempt)
	default:
		return attempt.result, nil
	}
}

func publicationRelease(predecessor *publicationAttempt, holdUntil time.Time) time.Time {
	if holdUntil.IsZero() {
		select {
		case <-predecessor.done:
			return predecessor.resultAt
		default:
			return time.Time{}
		}
	}
	select {
	case <-predecessor.snapshotMatch:
		if predecessor.snapshotAt.Before(holdUntil) {
			return predecessor.snapshotAt
		}
	default:
	}
	return holdUntil
}

func laterTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (ops *publicationOperations) awaitConfirmation(ctx context.Context, attempt *publicationAttempt) (publicationReceipt, error) {
	deadline := attempt.confirmationAt.Add(publicationConfirmationWait)
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return publicationReceipt{}, ctx.Err()
	case <-ops.ctx.Done():
		return publicationReceipt{}, ops.ctx.Err()
	case <-attempt.done:
		if !attempt.resultAt.After(deadline) {
			return attempt.result, nil
		}
	case <-timer.C:
		select {
		case <-attempt.done:
			if !attempt.resultAt.After(deadline) {
				return attempt.result, nil
			}
		default:
		}
	}
	// The caller's wait ends here even if the database is slow. The
	// process-owned workers continue recording progress and confirmation.
	return attempt.intent.receipt.asUnconfirmed(), nil
}

func (ops *publicationOperations) run(namespace string, queue *publicationQueue) {
	if ops.recovery != nil {
		for ops.ctx.Err() == nil {
			if err := ops.recovery.ensureStartup(namespace); err == nil {
				break
			}
			if !waitFor(ops.ctx, publicationRetryInterval) {
				break
			}
		}
	}
	for {
		ops.mu.Lock()
		if len(queue.items) == 0 || ops.ctx.Err() != nil {
			queue.items = nil
			ops.dropEmptyQueue(namespace, queue)
			ops.mu.Unlock()
			return
		}
		attempt := queue.items[0]
		restoring := queue.restoring
		if restoring != nil {
			ops.mu.Unlock()
			select {
			case <-restoring:
			case <-ops.ctx.Done():
			}
			continue
		}
		markPublicationEligible(attempt, time.Now())
		ops.mu.Unlock()

		releasedAt := ops.execute(queue, attempt)
		ops.mu.Lock()
		queue.items[0] = nil
		queue.items = queue.items[1:]
		queue.holdUntil = time.Time{}
		if len(queue.items) != 0 {
			next := queue.items[0]
			markPublicationEligible(next, laterTime(releasedAt, next.enqueuedAt))
		} else {
			// Clear this worker's ownership before any new enqueue can
			// start a worker for the same (temporarily empty) queue.
			ops.dropEmptyQueue(namespace, queue)
			ops.mu.Unlock()
			return
		}
		ops.mu.Unlock()
	}
}

func (ops *publicationOperations) execute(queue *publicationQueue, attempt *publicationAttempt) time.Time {
	outcome, exchange := ops.exchange(attempt.intent)
	switch exchange.Disposition {
	case applicationclient.PublishAmbiguous:
		return ops.hold(queue, attempt, outcome.dispatch, exchange.ObservedAt)
	case applicationclient.PublishAcknowledged:
		if attempt.intent.receipt.Operation == publicationOperationRestart {
			return ops.hold(queue, attempt, outcome.dispatch, exchange.ObservedAt)
		}
		// Routing observes a new snapshot independently of receipt delivery.
		ops.workers.Go(func() { _, _ = ops.refresh(ops.ctx, outcome.dispatch.identity) })
	}
	ops.finish(attempt, outcome)
	return publicationRelease(attempt, time.Time{})
}

func (ops *publicationOperations) dispatchPublish(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
	restart := intent.receipt.Operation == publicationOperationRestart
	fail := func(code int, message string) (publicationOutcome, applicationclient.PublishResult) {
		return publicationOutcome{status: publicationFailed, failureCode: code, message: message}, applicationclient.PublishResult{}
	}
	noPlacement := func(shutdown bool) (publicationOutcome, applicationclient.PublishResult) {
		if shutdown {
			return fail(http.StatusServiceUnavailable, "An execution engine pod is shutting down. No Publish request was sent. Retry when the engine is available.")
		}
		return fail(http.StatusServiceUnavailable, "No current authenticated snapshot from an eligible execution engine is available.")
	}
	data, err := ops.store.readPack(intent)
	if errors.Is(err, errPackMissing) {
		return fail(http.StatusServiceUnavailable, "The accepted ZIP is missing. Re-upload the ZIP before publishing.")
	}
	if err != nil {
		return fail(http.StatusServiceUnavailable, "Could not read or verify the accepted ZIP.")
	}
	pack, err := publicationpack.Inspect(intent.key.namespace, data)
	if err != nil {
		return fail(http.StatusUnprocessableEntity, invalidPublicationPack(err))
	}
	values, valueErr := ops.resolveValues(intent.key.namespace, pack.Variables)
	target, admitted, shutdown := ops.placement()
	if !admitted {
		return noPlacement(shutdown)
	}
	if valueErr != nil {
		ops.logger.Warn("Could not resolve publication variables", "reason", databaseReason(valueErr))
		if restart {
			return fail(http.StatusServiceUnavailable, "Could not read the application variables for the accepted ZIP. Retry Restart.")
		}
		return fail(http.StatusServiceUnavailable, "Could not read the application variables for the selected ZIP. Retry Publish.")
	}
	configured := func(name string) bool { return !publicationpack.BlankValue(values[name]) }
	var dispatch publicationDispatch
	if restart {
		if missing := missingVariables(pack.Variables, configured); len(missing) != 0 {
			var message strings.Builder
			message.WriteString("The accepted ZIP requires application variables before Restart.")
			writeMissingVariables(&message, missing)
			return fail(http.StatusUnprocessableEntity, message.String())
		}
		instance, err := ops.refresh(ops.ctx, target.Identity)
		if err != nil || instance.InstanceID != target.Identity.InstanceID {
			return noPlacement(false)
		}
		dispatch.preRestartAbsent = true
		target.observedAt = instance.ObservedAt
		for _, row := range instance.Namespaces {
			if row.Namespace == intent.key.namespace {
				if strings.TrimSpace(row.GenerationID) == "" {
					return noPlacement(false)
				}
				dispatch.preRestartGeneration, dispatch.preRestartAbsent = &row.GenerationID, false
				break
			}
		}
		current, admitted, shutdown := ops.placement()
		if !admitted || current.Identity != target.Identity || current.session != target.session {
			return noPlacement(shutdown)
		}
	} else {
		report, err := validatePack(ops.ctx, target, intent.key.namespace, data, intent.settings, pack.Variables, configured)
		if err != nil {
			return fail(http.StatusServiceUnavailable, "Fresh validation was unavailable. Retry Publish.")
		}
		if !report.EngineReport.Valid || len(report.MissingVariables) != 0 || len(report.CloudIssues) != 0 {
			return fail(http.StatusUnprocessableEntity, publicationValidationMessage(report))
		}
		target, admitted, shutdown = ops.placement()
		if !admitted {
			return noPlacement(shutdown)
		}
	}
	dispatch.identity, dispatch.containerID, dispatch.containerObservedAt = target.Identity, target.containerID, target.observedAt
	markerCtx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
	err = ops.store.recordDispatch(markerCtx, intent, dispatch)
	cancel()
	if err != nil {
		ops.logger.Warn("Could not record publication dispatch", "reason", databaseReason(err))
		return fail(http.StatusServiceUnavailable, "Could not record publication dispatch. No Publish request was sent.")
	}
	current, admitted, shutdown := ops.placement()
	if !admitted {
		return noPlacement(shutdown)
	}
	if current.Identity != target.Identity || current.containerID != target.containerID || (restart && current.session != target.session) {
		return fail(http.StatusServiceUnavailable, "The execution engine changed before dispatch. No Publish request was sent.")
	}
	result := current.Client.Publish(ops.ctx, intent.key.namespace, intent.receipt.TargetVersion, data, intent.settings, values)
	outcome := publicationOutcome{dispatch: dispatch}
	switch result.Disposition {
	case applicationclient.PublishAcknowledged:
		outcome.status = publicationSucceeded
		outcome.confirmedAt = result.ObservedAt
	case applicationclient.PublishRejected:
		outcome.status = publicationFailed
		outcome.failureCode = result.Status
		outcome.message = result.Message
	case applicationclient.PublishUnsent:
		outcome.status = publicationFailed
		outcome.failureCode = http.StatusServiceUnavailable
		outcome.message = "Could not connect to the execution engine. No Publish request was sent."
	}
	return outcome, result
}

func (ops *publicationOperations) resolveValues(namespace string, variables publicationpack.Discovery) (map[string]string, error) {
	if len(variables.Names) == 0 {
		return map[string]string{}, nil
	}
	ctx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
	defer cancel()
	return ops.readValues(ctx, namespace, variables.Names)
}

func invalidPublicationPack(err error) string {
	var preflight *publicationpack.PreflightError
	if !errors.As(err, &preflight) || len(preflight.Locations) == 0 {
		return err.Error()
	}
	var message strings.Builder
	message.WriteString(preflight.Message)
	for _, location := range preflight.Locations {
		fmt.Fprintf(&message, "\n%s: %s", location.Source, location.Path)
	}
	return message.String()
}

func publicationValidationMessage(report *CompletedValidation) string {
	var message strings.Builder
	message.WriteString("The selected ZIP failed fresh validation.")
	for _, issues := range [][]applicationclient.ValidationIssue{report.EngineReport.Issues, report.CloudIssues} {
		for _, issue := range issues {
			fmt.Fprintf(&message, "\n%s", issue.SourceName)
			if issue.FieldPath != nil {
				fmt.Fprintf(&message, ": %s", *issue.FieldPath)
			}
			fmt.Fprintf(&message, ": %s", issue.Message)
		}
	}
	writeMissingVariables(&message, report.MissingVariables)
	return message.String()
}

func writeMissingVariables(message *strings.Builder, occurrences []publicationpack.VariableOccurrence) {
	for _, missing := range occurrences {
		fmt.Fprintf(message, "\n%s: %s: Variable %q requires a nonblank value.", missing.Source, missing.Path, missing.Name)
	}
}

func (ops *publicationOperations) hold(queue *publicationQueue, attempt *publicationAttempt, dispatch publicationDispatch, start time.Time) time.Time {
	end := start.Add(publicationDispatchHold)
	ops.mu.Lock()
	queue.holdUntil = end
	attempt.confirmationAt = start
	close(attempt.confirming)
	ops.mu.Unlock()

	ops.workers.Go(func() { ops.confirm(attempt, dispatch) })
	ops.workers.Go(func() {
		ops.persist(attempt, publicationOutcome{status: publicationUnconfirmed})
	})
	timer := time.NewTimer(time.Until(end))
	defer timer.Stop()
	select {
	case <-ops.ctx.Done():
		return time.Now()
	case <-attempt.snapshotMatch:
	case <-timer.C:
	}
	return publicationRelease(attempt, end)
}

func matchesPublicationObservation(operation, namespace, version string, dispatch publicationDispatch, instance applicationclient.Instance) bool {
	if dispatch.identity.PodUID == "" || dispatch.identity.InstanceID == "" || instance.InstanceID != dispatch.identity.InstanceID {
		return false
	}
	return slices.ContainsFunc(instance.Namespaces, func(row applicationclient.NamespacePublication) bool {
		if row.Namespace != namespace || row.PublicationVersion == nil || *row.PublicationVersion != version {
			return false
		}
		if operation == publicationOperationPublish {
			return true
		}
		if operation != publicationOperationRestart || strings.TrimSpace(row.GenerationID) == "" {
			return false
		}
		prior := dispatch.preRestartGeneration
		if dispatch.preRestartAbsent {
			return prior == nil
		}
		return prior != nil && strings.TrimSpace(*prior) != "" && row.GenerationID != *prior
	})
}

func (ops *publicationOperations) confirm(attempt *publicationAttempt, dispatch publicationDispatch) {
	for ops.ctx.Err() == nil {
		instance, err := ops.refresh(ops.ctx, dispatch.identity)
		if err == nil && matchesPublicationObservation(attempt.intent.receipt.Operation, attempt.intent.key.namespace,
			attempt.intent.receipt.TargetVersion, dispatch, instance) {
			// The authenticated match releases the next dispatch. The caller
			// still waits for the separate durable success transaction.
			attempt.snapshotAt = time.Now()
			close(attempt.snapshotMatch)
			ops.finish(attempt, publicationOutcome{status: publicationSucceeded, confirmedAt: attempt.snapshotAt})
			return
		}
		if ops.recovery != nil && ops.recovery.observer.provesExit(dispatch) {
			ctx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
			receipt, err := ops.recovery.store.closeExitedPublication(ctx, attempt.intent)
			cancel()
			if err == nil && receipt.Status != publicationPending {
				attempt.result, attempt.resultAt = receipt, time.Now()
				close(attempt.done)
				return
			}
		}
		if !waitFor(ops.ctx, publicationRetryInterval) {
			return
		}
	}
}

func (ops *publicationOperations) finish(attempt *publicationAttempt, outcome publicationOutcome) {
	if receipt, ok := ops.persist(attempt, outcome); ok {
		attempt.result, attempt.resultAt = receipt, time.Now()
		close(attempt.done)
	}
}

func (ops *publicationOperations) persist(attempt *publicationAttempt, outcome publicationOutcome) (publicationReceipt, bool) {
	for ops.ctx.Err() == nil {
		ctx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
		receipt, err := ops.store.record(ctx, attempt.intent, outcome)
		cancel()
		if err == nil {
			return receipt, true
		}
		ops.logger.Warn("Could not record publication progress", "reason", databaseReason(err))
		if !waitFor(ops.ctx, publicationRetryInterval) {
			break
		}
	}
	return publicationReceipt{}, false
}

func (ops *publicationOperations) waitForShutdown() {
	ops.mu.Lock()
	ops.closed = true
	ops.mu.Unlock()
	ops.workers.Wait()
}
