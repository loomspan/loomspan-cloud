package mcpadapter

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/diagnostics"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/target"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceinventory"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceresolution"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Server struct {
	sdk     *mcp.Server
	handler http.Handler
}

type ServerOptions struct {
	Port           int
	Credentials    authenticator
	Tracker        *Tracker
	Status         StatusProvider
	Target         *target.Context
	Observability  *observability.Service
	Live           *live.Service
	TraceResolver  TraceResolver
	TraceAnalysis  TraceAnalysisService
	TraceInventory TraceInventoryService
	SavedUploads   LocalSavedUploadService
	Now            func() time.Time
	cloud          bool
	persistent     PersistentTraceOperations
}

type TraceInventoryService interface {
	List(context.Context, traceinventory.Query) (traceinventory.Result, *consolecore.Error)
}
type TraceResolver interface {
	Resolve(context.Context, string) (traceresolution.Resolved, *consolecore.Error)
}
type TraceAnalysisService interface {
	GetSummary(context.Context, evidence.Reference, traceanalysis.SummaryRequest) (traceanalysis.TraceSummary, *consolecore.Error)
	QueryPlans(context.Context, evidence.Reference, traceanalysis.PlanQuery) (traceanalysis.Page[traceanalysis.PlanSummary], *consolecore.Error)
	QueryFrames(context.Context, evidence.Reference, traceanalysis.FrameQuery) (traceanalysis.Page[traceanalysis.FrameSummary], *consolecore.Error)
	QueryRecords(context.Context, evidence.Reference, traceanalysis.RecordQuery) (traceanalysis.Page[traceanalysis.RecordSummary], *consolecore.Error)
	ReadContentRange(context.Context, evidence.Reference, traceanalysis.RangeRequest) (traceanalysis.ByteRangeResult, *consolecore.Error)
	ReadRawArtifactRange(context.Context, evidence.Reference, traceanalysis.RangeRequest) (traceanalysis.ByteRangeResult, *consolecore.Error)
}

func NewServer(options ServerOptions) *Server {
	if options.Now == nil {
		options.Now = time.Now
	}
	sdk := mcp.NewServer(&mcp.Implementation{Name: "loomspan-console", Version: release.ProductVersion()}, nil)
	addRuntimeTool(sdk, options.Status, options.Credentials)
	addInstanceTool(sdk, options)
	addSkillTools(sdk, options)
	addExecutionTools(sdk, options)
	addActivityTool(sdk, options)
	options.persistent = localSavedOperations(options.SavedUploads)
	traceOptions := func(context.Context) ServerOptions { return options }
	addTraceTools(sdk, false, traceOptions)
	addSavedUploadTools(sdk, false, traceOptions)
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxRequestBody, PropagateRequestCancellation: true,
	})
	return &Server{sdk: sdk, handler: SecurityHandler(options.Port, options.Credentials, options.Tracker, streamable)}
}

func (server *Server) Handler() http.Handler { return server.handler }

func (server *Server) CloseSessions() {
	if server == nil {
		return
	}
	for session := range server.sdk.Sessions() {
		_ = session.Close()
	}
}

func captureScope(options ServerOptions) (target.Scope, *consolecore.Error) {
	if options.Target == nil {
		return target.Scope{}, consolecore.NewError(consolecore.CodeConsoleError, "Runtime inspection is unavailable.", "", consolecore.Details{}, nil)
	}
	return options.Target.Capture()
}

func publicationDomain(options ServerOptions, scope target.Scope) *consolecore.Error {
	if options.Target == nil {
		return consolecore.NewError(consolecore.CodeConsoleError, "Runtime inspection is unavailable.", string(scope.ID), consolecore.Details{}, nil)
	}
	return options.Target.RequireCurrent(scope.ID)
}

func authenticationGenerationError(ctx context.Context, options ServerOptions) error {
	if options.cloud {
		return nil
	}
	if options.Credentials == nil {
		return fmt.Errorf("INTERNAL: MCP authentication is unavailable")
	}
	if generation, ok := admittedGeneration(ctx); ok && options.Credentials.Snapshot().Generation != generation {
		return diagnostics.Annotate(fmt.Errorf("INTERNAL: MCP authentication generation changed"), diagnostics.Facts{Expected: true, Cause: "authentication_generation"})
	}
	return nil
}

func checkedDomainFailure[T any](ctx context.Context, options ServerOptions, domain *consolecore.Error) (*mcp.CallToolResult, toolEnvelope[T], error) {
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[T]{}, err
	}
	diagnostics.Report(ctx, domain)
	return domainFailure[T](domain)
}

func unavailableInspectionError(scopeID string) *consolecore.Error {
	return consolecore.NewError(consolecore.CodeConsoleError, "Runtime inspection is unavailable.", scopeID, consolecore.Details{}, nil)
}
