package cloudbackend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/browserapi"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
)

const (
	diagnosticsPath          = createApplicationPath + "/{applicationId}/diagnostics"
	diagnosticExecutionsPath = diagnosticsPath + "/executions"
	diagnosticExecutionPath  = diagnosticExecutionsPath + "/{sessionId}"
	diagnosticActivityPath   = diagnosticsPath + "/activity"
	diagnosticStreamPath     = diagnosticActivityPath + "/stream"
	diagnosticTabHeader      = "X-loomspan-Console-Tab"
	diagnosticWriteTimeout   = 3 * time.Second
	diagnosticRelayLimit     = 512
)

func (backend *Backend) listDiagnosticExecutions(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	query := diagnosticQuery(r, "pageSize", "cursor")
	page, err := backend.diagnosticExecutions(r.Context(), state, caller, r.PathValue("applicationId"),
		observability.ListRequest{PageSize: parseDiagnosticLimit(query.Get("pageSize")), Cursor: query.Get("cursor")})
	writeDiagnosticsREST(w, state, page, err)
}

func (backend *Backend) getDiagnosticExecution(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	item, err := backend.diagnosticExecution(r.Context(), state, caller, r.PathValue("applicationId"), r.PathValue("sessionId"))
	writeDiagnosticsREST(w, state, item, err)
}

func (backend *Backend) getDiagnosticActivity(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	query := diagnosticQuery(r, "limit", "cursor", "sessionId")
	response, err := backend.diagnosticRecent(r.Context(), state, caller, r.PathValue("applicationId"),
		live.RecentRequest{Limit: parseDiagnosticLimit(query.Get("limit")), SessionID: query.Get("sessionId"), Cursor: query.Get("cursor")})
	writeDiagnosticsREST(w, state, response, err)
}

func diagnosticQuery(request *http.Request, allowed ...string) url.Values {
	invalid := url.Values{"cursor": {"invalid-query"}}
	if len(request.URL.RawQuery) > 4096 {
		return invalid
	}
	query, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil {
		return invalid
	}
	for name, values := range query {
		if !slices.Contains(allowed, name) || len(values) != 1 {
			return invalid
		}
	}
	return query
}

func writeDiagnosticsREST(w http.ResponseWriter, state *RuntimeState, body any, err error) {
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, body)
	case errors.Is(err, errDiagnosticsUnavailable):
		writeMessage(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, errDiagnosticCursor):
		writeMessage(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, errActiveExecutionNotFound):
		writeJSON(w, http.StatusNotFound, struct {
			Code    consolecore.Code `json:"code"`
			Message string           `json:"message"`
		}{consolecore.CodeNotFound, err.Error()})
	case errors.Is(err, errDiagnosticRelayAdmitted):
		writeMessage(w, http.StatusConflict, err.Error())
	default:
		if !writeOperationError(w, state.logger, err) {
			writeApplicationError(w, state.logger, err)
		}
	}
}

type diagnosticRelayKey struct {
	namespace string
	email     string
	tab       string
}

type diagnosticRelayAdmissions struct {
	mu     sync.Mutex
	relays map[diagnosticRelayKey]struct{}
}

func (admissions *diagnosticRelayAdmissions) admit(key diagnosticRelayKey) (func(), error) {
	admissions.mu.Lock()
	defer admissions.mu.Unlock()
	if _, exists := admissions.relays[key]; exists {
		return nil, errDiagnosticRelayAdmitted
	}
	if len(admissions.relays) >= diagnosticRelayLimit {
		return nil, errDiagnosticsUnavailable
	}
	if admissions.relays == nil {
		admissions.relays = make(map[diagnosticRelayKey]struct{})
	}
	admissions.relays[key] = struct{}{}
	return func() {
		admissions.mu.Lock()
		defer admissions.mu.Unlock()
		delete(admissions.relays, key)
	}, nil
}

func (backend *Backend) streamDiagnosticActivity(w http.ResponseWriter, r *http.Request) {
	state, caller, ok := backend.authenticateREST(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	namespace := r.PathValue("applicationId")
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		writeDiagnosticsREST(w, state, nil, err)
		return
	}
	admittedAt := time.Now()
	var body struct {
		AfterCursor string `json:"afterCursor"`
	}
	tab := r.Header.Values(diagnosticTabHeader)
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if len(tab) != 1 || strings.TrimSpace(tab[0]) == "" || len(tab[0]) > 128 || strings.Contains(tab[0], ",") ||
		decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || len(body.AfterCursor) > 128 {
		writeDiagnosticsREST(w, state, nil, restInputError{http.StatusBadRequest, "Invalid diagnostic relay request."})
		return
	}
	key := diagnosticRelayKey{namespace, caller.Email(), tab[0]}
	release, err := backend.diagnosticRelays.admit(key)
	if err != nil {
		writeDiagnosticsREST(w, state, nil, err)
		return
	}
	defer release()

	diagnostics := &backend.proxy.observer.diagnostics
	diagnostics.mu.Lock()
	window := diagnostics.windowLocked(namespace, time.Now())
	if window == nil {
		diagnostics.mu.Unlock()
		writeDiagnosticsREST(w, state, nil, errDiagnosticsUnavailable)
		return
	}
	connection, continuity, activities, lifecycle, overflow, ack, unsubscribe := window.SubscribeSnapshotAfter(body.AfterCursor)
	diagnostics.mu.Unlock()
	defer unsubscribe()
	if err := state.Applications.requireSameCreation(ctx, app); err != nil {
		writeDiagnosticsREST(w, state, nil, err)
		return
	}

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Now().Add(diagnosticWriteTimeout)); err != nil {
		writeDiagnosticsREST(w, state, nil, errDiagnosticsUnavailable)
		return
	}
	writeStopped := make(chan struct{})
	stopWrites := context.AfterFunc(ctx, func() {
		defer close(writeStopped)
		_ = controller.SetWriteDeadline(time.Now())
	})
	defer func() {
		if !stopWrites() {
			<-writeStopped
		}
	}()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")
	send := func(event string, data any) bool {
		return streamCtx.Err() == nil && controller.SetWriteDeadline(time.Now().Add(diagnosticWriteTimeout)) == nil &&
			streamCtx.Err() == nil && browserapi.WriteSSEEvent(w, event, data) == nil && controller.Flush() == nil &&
			controller.SetWriteDeadline(time.Time{}) == nil
	}

	if !send("console.connection", connection) || !send("console.continuity", continuity) {
		return
	}
	if overflow {
		send("console.replay_gap", map[string]string{"reason": "replay_overflow"})
		return
	}
	failed := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if err := backend.checkDiagnosticViewer(streamCtx, caller, namespace, admittedAt); err != nil && streamCtx.Err() == nil {
			failed <- err
		}
	}()
	defer func() {
		cancel()
		<-finished
	}()
	sendAccessFailure := func(err error) {
		reason := "application_access_lost"
		if errors.Is(err, ErrApplicationAccess) {
			reason = "application_access_unavailable"
		}
		send("console.connection", live.ConnectionFact{Reason: reason})
	}
	accessFailed := func() bool {
		select {
		case err := <-failed:
			sendAccessFailure(err)
			return true
		default:
			return false
		}
	}
	for !accessFailed() {
		select {
		case <-streamCtx.Done():
			return
		case err := <-failed:
			sendAccessFailure(err)
			return
		case event, open := <-lifecycle:
			if !open || accessFailed() {
				return
			}
			if event.Kind == live.LifecycleSubscriberOverflow {
				send("console.replay_gap", map[string]string{"reason": "subscriber_overflow"})
				return
			}
			if event.Connection != nil && !send("console.connection", event.Connection) {
				return
			}
		case activity, open := <-activities:
			if !open || accessFailed() || !send("loomspan.activity", activity) {
				return
			}
			ack(activity)
		}
	}
}

func (backend *Backend) checkDiagnosticViewer(ctx context.Context, caller cloudauth.Caller, namespace string, last time.Time) error {
	return watchDiagnosticPermission(ctx, last, func() (time.Duration, <-chan struct{}) {
		state := backend.runtime.Load()
		if state == nil {
			return 0, nil
		}
		return state.Reloadable.SubscriptionPermissionCheckInterval(), state.reloadChanged
	}, func(ctx context.Context) error {
		state := backend.runtime.Load()
		if state == nil {
			return ErrApplicationAccess
		}
		_, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
		if ctx.Err() == nil && errors.Is(err, ErrApplicationAccess) {
			state.logger.Warn("Cloud diagnostic subscription access lookup failed", "namespace", namespace, "reason", databaseReason(err))
		}
		return err
	})
}

func watchDiagnosticPermission(ctx context.Context, last time.Time, schedule func() (time.Duration, <-chan struct{}), check func(context.Context) error) error {
	for ctx.Err() == nil {
		interval, changed := schedule()
		if interval <= 0 {
			return ErrApplicationAccess
		}
		timer := time.NewTimer(time.Until(last.Add(interval)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-changed:
			timer.Stop()
			continue
		case <-timer.C:
		}
		select {
		case <-changed:
			continue
		default:
		}
		last = time.Now()
		if err := check(ctx); err != nil {
			return err
		}
	}
	return nil
}
