package cloudbackend

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
)

const (
	diagnosticWindowLimit   = 128
	diagnosticWindowIdle    = 15 * time.Minute
	diagnosticPageSize      = 128
	diagnosticScanLimit     = 256
	diagnosticScanTimeout   = 5 * time.Second
	diagnosticSnapshotItems = 4096
	diagnosticSnapshotBytes = 4 << 20
	diagnosticSnapshotLimit = 64
	diagnosticSnapshotTTL   = time.Minute
)

var (
	errDiagnosticsUnavailable  = errors.New("Execution diagnostics are temporarily unavailable. Retry the request.")
	errDiagnosticCursor        = errors.New("Diagnostic position is unavailable. Refresh diagnostics.")
	errActiveExecutionNotFound = errors.New("Active execution not found.")
	errDiagnosticRelayAdmitted = errors.New("A diagnostic relay is already active for this tab.")
)

type diagnosticState struct {
	mu        sync.Mutex
	windows   map[string]diagnosticWindow
	pages     map[string]diagnosticPagePosition
	connected bool
	cutoffs   map[string]map[EngineIdentity]uint64
}

type diagnosticWindow struct {
	window  *live.Window
	touched time.Time
}

type diagnosticSnapshot struct {
	app     Application
	session *engineSession
	page    observability.ActivePage
	expires time.Time
}

type diagnosticPagePosition struct {
	snapshot *diagnosticSnapshot
	start    int
}

func (state *diagnosticState) window(namespace string, now time.Time) *live.Window {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.windowLocked(namespace, now)
}

func (state *diagnosticState) windowLocked(namespace string, now time.Time) *live.Window {
	if state.windows == nil {
		state.windows = make(map[string]diagnosticWindow)
	}
	for name, entry := range state.windows {
		if now.Sub(entry.touched) >= diagnosticWindowIdle && !entry.window.HasSubscribers() {
			delete(state.windows, name)
		}
	}
	if entry, found := state.windows[namespace]; found {
		state.windows[namespace] = diagnosticWindow{entry.window, now}
		return entry.window
	}
	if len(state.windows) >= diagnosticWindowLimit {
		return nil
	}
	window := live.NewWindow(state.connected)
	state.windows[namespace] = diagnosticWindow{window, now}
	return window
}

func (state *diagnosticState) setConnected(connected bool) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.connected == connected {
		return
	}
	state.connected = connected
	for _, entry := range state.windows {
		entry.window.SetUpstreamConnected(connected)
	}
}

type diagnosticEngineRead struct {
	observer *engineObserver
	target   EngineTarget
	scopeID  string
}

func (read diagnosticEngineRead) ObservationAddress() applicationclient.Address {
	return read.target.Client.Address()
}

func (read diagnosticEngineRead) ObservationScopeID() string { return read.scopeID }

func (read diagnosticEngineRead) RequireCurrent() *consolecore.Error {
	current, ok, _ := read.observer.target(false, "")
	if !ok || current.session != read.target.session {
		return consolecore.NewError(consolecore.CodeTargetChanged, errDiagnosticsUnavailable.Error(), read.scopeID, consolecore.Details{}, nil)
	}
	return nil
}

func (read diagnosticEngineRead) Upstream(ctx context.Context, endpoint string, limit int64) ([]byte, *consolecore.Error) {
	if domain := read.RequireCurrent(); domain != nil {
		return nil, domain
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(read.target.session.ctx, cancel)
	defer stop()
	defer cancel()
	body, instance, err := read.target.Client.Get(ctx, endpoint, limit, read.target.Credential)
	if ctx.Err() != nil || instance != "" && instance != read.target.Identity.InstanceID {
		return nil, consolecore.NewError(consolecore.CodeTargetUnavailable, errDiagnosticsUnavailable.Error(), read.scopeID, consolecore.Details{}, err)
	}
	var failure *applicationclient.Failure
	if errors.As(err, &failure) {
		if domain := read.RequireCurrent(); domain != nil {
			return nil, domain
		}
		return nil, failure.ConsoleError(read.scopeID)
	}
	if err != nil || instance != read.target.Identity.InstanceID {
		return nil, consolecore.NewError(consolecore.CodeTargetUnavailable, errDiagnosticsUnavailable.Error(), read.scopeID, consolecore.Details{}, err)
	}
	return body, nil
}

func (backend *Backend) diagnosticExecutions(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string, request observability.ListRequest) (observability.ActivePage, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return observability.ActivePage{}, err
	}
	return backend.authorizedDiagnosticExecutions(ctx, state, app, request)
}

func (backend *Backend) authorizedDiagnosticExecutions(ctx context.Context, state *RuntimeState, app Application, request observability.ListRequest) (observability.ActivePage, error) {
	namespace := app.Namespace
	if request.PageSize < 0 || len(request.Cursor) > 128 {
		return observability.ActivePage{}, errDiagnosticCursor
	}
	observer := &backend.proxy.observer
	target, ok, _ := observer.target(false, "")
	now := time.Now()
	diagnostics := &observer.diagnostics
	if request.Cursor != "" {
		diagnostics.mu.Lock()
		position, found := diagnostics.pages[request.Cursor]
		diagnostics.mu.Unlock()
		if !ok || !found || !now.Before(position.snapshot.expires) ||
			position.snapshot.app.Namespace != namespace || position.snapshot.app.historyID != app.historyID ||
			position.snapshot.session != target.session {
			return observability.ActivePage{}, errDiagnosticCursor
		}
		return scopedApplicationRead(ctx, state.Applications, app, diagnostics.executionPage(position, request.PageSize), nil)
	}
	if !ok {
		return observability.ActivePage{}, errDiagnosticsUnavailable
	}
	window := diagnostics.window(namespace, now)
	if window == nil {
		return observability.ActivePage{}, errDiagnosticsUnavailable
	}
	baseline, _ := window.Recent(live.RecentRequest{Limit: 1})
	ctx, cancel := context.WithTimeout(ctx, diagnosticScanTimeout)
	defer cancel()
	read := diagnosticEngineRead{observer: observer, target: target, scopeID: window.ID()}
	page, domain := scanDiagnosticExecutions(ctx, read, namespace, baseline.ResumeCursor)
	if domain != nil {
		state.logger.Debug("Cloud active execution scan failed", "namespace", namespace, "error", domain)
		return observability.ActivePage{}, errDiagnosticsUnavailable
	}
	if err := state.Applications.requireSameCreation(ctx, app); err != nil {
		return observability.ActivePage{}, err
	}
	snapshot := &diagnosticSnapshot{app: app, session: target.session, page: page, expires: time.Now().Add(diagnosticSnapshotTTL)}
	return diagnostics.executionPage(diagnosticPagePosition{snapshot: snapshot}, request.PageSize), nil
}

func scanDiagnosticExecutions(ctx context.Context, read diagnosticEngineRead, namespace, checkpoint string) (observability.ActivePage, error) {
	result := observability.ActivePage{
		Page:         observability.Page[observability.ActiveExecution]{TargetScopeID: read.scopeID, Items: []observability.ActiveExecution{}},
		ResumeCursor: &checkpoint,
	}
	service := observability.New()
	cursor := ""
	visited := map[string]bool{}
	size := 0
	for range diagnosticScanLimit {
		page, domain := service.ListActiveExecutions(ctx, read, observability.ListRequest{PageSize: diagnosticPageSize, Cursor: cursor})
		if domain != nil {
			return observability.ActivePage{}, domain
		}
		if result.ObservedAt.IsZero() {
			result.ObservedAt = time.Now().UTC()
		}
		for _, item := range page.Items {
			if item.EntryNamespace != namespace {
				continue
			}
			encoded, err := json.Marshal(item)
			size += len(encoded)
			if err != nil || size > diagnosticSnapshotBytes || len(result.Items) >= diagnosticSnapshotItems {
				return observability.ActivePage{}, errDiagnosticsUnavailable
			}
			result.Items = append(result.Items, item)
		}
		if !page.HasMore {
			return result, nil
		}
		cursor = *page.NextCursor
		if len(cursor) > 4096 || visited[cursor] {
			return observability.ActivePage{}, errDiagnosticsUnavailable
		}
		visited[cursor] = true
	}
	return observability.ActivePage{}, errDiagnosticsUnavailable
}

func (state *diagnosticState) executionPage(position diagnosticPagePosition, pageSize int) observability.ActivePage {
	snapshot := position.snapshot
	page := snapshot.page
	if pageSize == 0 {
		pageSize = diagnosticPageSize
	}
	end := min(position.start+min(pageSize, diagnosticPageSize), len(page.Items))
	page.Items = page.Items[position.start:end]
	if position.start != 0 {
		page.ResumeCursor = nil
	}
	if end < len(snapshot.page.Items) {
		next := state.rememberPage(diagnosticPagePosition{snapshot: snapshot, start: end})
		page.NextCursor = &next
		page.HasMore = true
	}
	return page
}

func (state *diagnosticState) rememberPage(position diagnosticPagePosition) string {
	state.mu.Lock()
	defer state.mu.Unlock()
	now := time.Now()
	maps.DeleteFunc(state.pages, func(_ string, page diagnosticPagePosition) bool { return !now.Before(page.snapshot.expires) })
	var oldest string
	for token, existing := range state.pages {
		if existing == position {
			return token
		}
		if oldest == "" || existing.snapshot.expires.Before(state.pages[oldest].snapshot.expires) {
			oldest = token
		}
	}
	if len(state.pages) >= diagnosticSnapshotLimit {
		delete(state.pages, oldest)
	}
	if state.pages == nil {
		state.pages = make(map[string]diagnosticPagePosition)
	}
	token := rand.Text()
	state.pages[token] = position
	return token
}

func (backend *Backend) diagnosticExecution(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace, sessionID string) (observability.ActiveExecution, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return observability.ActiveExecution{}, err
	}
	return backend.authorizedDiagnosticExecution(ctx, state, app, sessionID)
}

func (backend *Backend) authorizedDiagnosticExecution(ctx context.Context, state *RuntimeState, app Application, sessionID string) (observability.ActiveExecution, error) {
	if sessionID == "" || len(sessionID) > 512 {
		return observability.ActiveExecution{}, errActiveExecutionNotFound
	}
	observer := &backend.proxy.observer
	target, ok, _ := observer.target(false, "")
	window := observer.diagnostics.window(app.Namespace, time.Now())
	if !ok || window == nil {
		return observability.ActiveExecution{}, errDiagnosticsUnavailable
	}
	read := diagnosticEngineRead{observer: observer, target: target, scopeID: window.ID()}
	item, domain := observability.New().GetActiveExecution(ctx, read, sessionID)
	if domain != nil {
		if domain.Code == consolecore.CodeNotFound {
			return observability.ActiveExecution{}, errActiveExecutionNotFound
		}
		state.logger.Debug("Cloud active execution read failed", "namespace", app.Namespace, "error", domain)
		return observability.ActiveExecution{}, errDiagnosticsUnavailable
	}
	if item.EntryNamespace != app.Namespace {
		return observability.ActiveExecution{}, errActiveExecutionNotFound
	}
	return scopedApplicationRead(ctx, state.Applications, app, item, nil)
}

func (backend *Backend) diagnosticRecent(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string, request live.RecentRequest) (live.RecentResponse, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return live.RecentResponse{}, err
	}
	return backend.authorizedDiagnosticRecent(ctx, state, app, request)
}

func (backend *Backend) authorizedDiagnosticRecent(ctx context.Context, state *RuntimeState, app Application, request live.RecentRequest) (live.RecentResponse, error) {
	if len(request.SessionID) > 512 || len(request.Cursor) > 128 || request.Limit < 0 {
		return live.RecentResponse{}, errDiagnosticCursor
	}
	window := backend.proxy.observer.diagnostics.window(app.Namespace, time.Now())
	if window == nil {
		return live.RecentResponse{}, errDiagnosticsUnavailable
	}
	recent, domain := window.Recent(request)
	if domain != nil {
		return live.RecentResponse{}, errDiagnosticCursor
	}
	return scopedApplicationRead(ctx, state.Applications, app, recent, nil)
}

func parseDiagnosticLimit(raw string) int {
	if raw == "" {
		return 0
	}
	limit, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}
	return limit
}
