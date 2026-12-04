package cloudbackend

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
)

func (backend *Backend) addLiveDiagnosticsMCPTools(server *mcpadapter.CloudServer) {
	server.AddApplicationDiagnosticTools(func(ctx context.Context, namespace string) (mcpadapter.ApplicationDiagnosticReads, *consolecore.Error) {
		admission := ctx.Value(cloudMCPContextKey{}).(cloudMCPAdmission)
		state := admission.state
		app, err := state.Applications.RequireApplication(ctx, admission.caller, namespace, ManagerPermission)
		if err != nil {
			return mcpadapter.ApplicationDiagnosticReads{}, diagnosticMCPError(state, err)
		}
		return mcpadapter.ApplicationDiagnosticReads{
			Scope: fmt.Sprintf("%x", sha256.Sum256([]byte(app.Namespace+"\x00"+app.historyID))),
			List: func(ctx context.Context, request observability.ListRequest) (observability.ActivePage, *consolecore.Error) {
				page, err := backend.authorizedDiagnosticExecutions(ctx, state, app, request)
				return page, diagnosticMCPError(state, err)
			},
			Get: func(ctx context.Context, sessionID string) (observability.ActiveExecution, *consolecore.Error) {
				item, err := backend.authorizedDiagnosticExecution(ctx, state, app, sessionID)
				return item, diagnosticMCPError(state, err)
			},
			Recent: func(request live.RecentRequest) (live.RecentResponse, *consolecore.Error) {
				activity, err := backend.authorizedDiagnosticRecent(ctx, state, app, request)
				return activity, diagnosticMCPError(state, err)
			},
		}, nil
	})
}

func diagnosticMCPError(state *RuntimeState, err error) *consolecore.Error {
	if err == nil {
		return nil
	}
	code, description := consolecore.CodeTargetUnavailable, errDiagnosticsUnavailable.Error()
	switch {
	case errors.Is(err, errDiagnosticCursor):
		code, description = consolecore.CodeInvalidCursor, errDiagnosticCursor.Error()
	case errors.Is(err, errActiveExecutionNotFound):
		code, description = consolecore.CodeNotFound, errActiveExecutionNotFound.Error()
	case errors.Is(err, ErrApplicationNotFound):
		code, description = consolecore.CodeNotFound, "Application not found."
	case errors.Is(err, ErrApplicationForbidden):
		code, description = consolecore.CodeTargetAccessBlocked, "You do not have permission for this application operation."
	case errors.Is(err, ErrApplicationAccess):
		state.logger.Warn("Cloud application access lookup failed", "reason", databaseReason(err))
		description = "Could not verify access to the application. Retry the request."
	}
	return consolecore.NewError(code, description, "", consolecore.Details{}, nil)
}
