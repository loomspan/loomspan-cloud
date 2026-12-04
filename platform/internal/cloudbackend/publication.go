package cloudbackend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const publicationRetryInterval = time.Second

type publicationOperations struct {
	ctx        context.Context
	store      publicationStore
	readValues func(context.Context, string, []string) (map[string]string, error)
	placement  func() (EngineTarget, bool, bool)
	refresh    func(context.Context, EngineIdentity) (applicationclient.Instance, error)
	exchange   func(publicationIntent) publicationOutcome
	logger     *slog.Logger

	mu        sync.Mutex
	restoring map[string]chan struct{}
	closed    bool
	workers   sync.WaitGroup
}

func newPublicationOperations(ctx context.Context, store publicationStore,
	readValues func(context.Context, string, []string) (map[string]string, error),
	placement func() (EngineTarget, bool, bool),
	refresh func(context.Context, EngineIdentity) (applicationclient.Instance, error), logger *slog.Logger,
) *publicationOperations {
	ops := &publicationOperations{
		ctx: ctx, store: store, readValues: readValues, placement: placement, refresh: refresh, logger: logger,
		restoring: make(map[string]chan struct{}),
	}
	ops.exchange = ops.dispatchPublish
	return ops
}

func (ops *publicationOperations) publish(ctx context.Context, app Application, actor string, selection publishSelection, release func()) (publicationReceipt, error) {
	return ops.runAttempt(ctx, app.Namespace, release, func(admission context.Context) (publicationIntent, error) {
		return ops.store.accept(admission, ops.ctx, app, actor, selection)
	})
}

func (ops *publicationOperations) restart(ctx context.Context, app Application, actor string, release func()) (publicationReceipt, error) {
	return ops.runAttempt(ctx, app.Namespace, release, func(admission context.Context) (publicationIntent, error) {
		return ops.store.acceptRestart(admission, ops.ctx, app, actor)
	})
}

func (ops *publicationOperations) runAttempt(ctx context.Context, namespace string, release func(), accept func(context.Context) (publicationIntent, error)) (publicationReceipt, error) {
	ops.mu.Lock()
	if ops.closed || ops.ctx.Err() != nil {
		ops.mu.Unlock()
		return publicationReceipt{}, errPublicationUnavailable
	}
	ops.workers.Add(1)
	ops.mu.Unlock()
	defer ops.workers.Done()
	if err := ctx.Err(); err != nil {
		return publicationReceipt{}, err
	}

	admission, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(ops.ctx, cancel)
	// The caller can cancel the transaction until acceptance. The store
	// resolves a lost commit response against the longer backend lifetime.
	intent, err := accept(admission)
	stop()
	cancel()
	if err != nil {
		return publicationReceipt{}, err
	}
	// The committed receipt now owns the hold until its terminal update.
	release()
	ops.mu.Lock()
	restoring := ops.restoring[namespace]
	ops.mu.Unlock()
	if restoring != nil {
		select {
		case <-restoring:
		case <-ops.ctx.Done():
			return publicationReceipt{}, ops.ctx.Err()
		}
	}
	if err := ops.ctx.Err(); err != nil {
		return publicationReceipt{}, err
	}
	return ops.persist(intent, ops.exchange(intent))
}

func (ops *publicationOperations) dispatchPublish(intent publicationIntent) publicationOutcome {
	restart := intent.receipt.Operation == publicationOperationRestart
	fail := func(code int, message string) publicationOutcome {
		return publicationOutcome{status: publicationFailed, failureCode: code, message: message}
	}
	noPlacement := func(shutdown bool) publicationOutcome {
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
	if restart {
		if missing := missingVariables(pack.Variables, configured); len(missing) != 0 {
			var message strings.Builder
			message.WriteString("The accepted ZIP requires application variables before Restart.")
			writeMissingVariables(&message, missing)
			return fail(http.StatusUnprocessableEntity, message.String())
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
	markerCtx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
	err = ops.store.recordDispatch(markerCtx, intent, target.Identity)
	cancel()
	if err != nil {
		ops.logger.Warn("Could not record publication dispatch", "reason", databaseReason(err))
		return fail(http.StatusServiceUnavailable, "Could not record publication dispatch. No Publish request was sent.")
	}
	current, admitted, shutdown := ops.placement()
	if !admitted {
		return noPlacement(shutdown)
	}
	if current.Identity != target.Identity || current.containerID != target.containerID {
		return fail(http.StatusServiceUnavailable, "The execution engine changed before dispatch. No Publish request was sent.")
	}
	result := current.Client.Publish(ops.ctx, applicationclient.PublicationRequest{
		Namespace: intent.key.namespace, PublicationVersion: intent.receipt.TargetVersion, RuntimeSettings: intent.settings,
		VariableValues: values, CreationID: intent.historyID, ExpectedInstanceID: current.Identity.InstanceID,
	}, data)
	switch result.Disposition {
	case applicationclient.PublishAcknowledged:
		// Refresh serving state independently of the durable operation receipt.
		ops.workers.Go(func() { _, _ = ops.refresh(ops.ctx, current.Identity) })
		return publicationOutcome{status: publicationSucceeded, confirmedAt: result.ObservedAt}
	case applicationclient.PublishRejected, applicationclient.PublishWrongInstance:
		return fail(result.Status, result.Message)
	case applicationclient.PublishUnsent:
		return fail(http.StatusServiceUnavailable, "Could not connect to the execution engine. No Publish request was sent.")
	default:
		return publicationOutcome{status: publicationUnknown, message: publicationReplyLostMessage}
	}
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

func (ops *publicationOperations) persist(intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	for ops.ctx.Err() == nil {
		ctx, cancel := context.WithTimeout(ops.ctx, reportSQLTimeout)
		receipt, err := ops.store.record(ctx, intent, outcome)
		cancel()
		if err == nil {
			return receipt, nil
		}
		ops.logger.Warn("Could not record publication outcome", "reason", databaseReason(err))
		if !waitFor(ops.ctx, publicationRetryInterval) {
			break
		}
	}
	return publicationReceipt{}, ops.ctx.Err()
}
func (ops *publicationOperations) waitForShutdown() {
	ops.mu.Lock()
	ops.closed = true
	ops.mu.Unlock()
	ops.workers.Wait()
}
