package mcpadapter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// CloudServer registers tools for the authenticated Full Cloud HTTP endpoint.
type CloudServer struct{ sdk *mcp.Server }

type CloudTool struct {
	Name        string
	Description string
	ReadOnly    bool
	InputSchema *jsonschema.Schema
}

// CloudToolError supplies an actionable message and optional structured outcome.
type CloudToolError struct {
	Message string
	Data    any
}

func (err CloudToolError) Error() string { return err.Message }

func NewCloudServer() *CloudServer {
	return &CloudServer{sdk: mcp.NewServer(&mcp.Implementation{Name: "loomspan-cloud", Version: release.ProductVersion()}, nil)}
}

func (server *CloudServer) AddPersistentTraceTools(selectOperations func(context.Context) (PersistentTraceOperations, TraceAnalysisService)) {
	options := func(ctx context.Context) ServerOptions {
		operations, queries := selectOperations(ctx)
		return ServerOptions{cloud: true, persistent: operations, TraceAnalysis: queries, Now: time.Now}
	}
	addTraceTools(server.sdk, true, options)
	addSavedUploadTools(server.sdk, true, options)
}

func (server *CloudServer) Handler(maxBodyBytes int64) http.Handler {
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server.sdk }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxBodyBytes, PropagateRequestCancellation: true,
	})
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		streamable.ServeHTTP(cloudNoStoreWriter{writer}, request)
	})
}

// The SDK sets its own cache policy after the Cloud HTTP handler runs. Apply
// no-store when headers are sent so issuance responses cannot be cached.
type cloudNoStoreWriter struct{ http.ResponseWriter }

func (writer cloudNoStoreWriter) WriteHeader(status int) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.ResponseWriter.WriteHeader(status)
}

func (writer cloudNoStoreWriter) Write(data []byte) (int, error) {
	writer.Header().Set("Cache-Control", "no-store")
	return writer.ResponseWriter.Write(data)
}

func (writer cloudNoStoreWriter) FlushError() error {
	writer.Header().Set("Cache-Control", "no-store")
	return http.NewResponseController(writer.ResponseWriter).Flush()
}

func (writer cloudNoStoreWriter) Unwrap() http.ResponseWriter { return writer.ResponseWriter }

type cloudArgumentsKey struct{}

// CloudArguments returns the original argument JSON before SDK normalization.
func CloudArguments(ctx context.Context) json.RawMessage {
	arguments, _ := ctx.Value(cloudArgumentsKey{}).(json.RawMessage)
	return arguments
}

func AddCloudTool[Input any](server *CloudServer, tool CloudTool, run func(context.Context, Input) (any, error)) {
	definition := &mcp.Tool{Name: tool.Name, Description: tool.Description}
	if tool.ReadOnly {
		definition.Annotations = readOnlyAnnotations
	}
	if tool.InputSchema != nil {
		definition.InputSchema = tool.InputSchema
	}
	mcp.AddTool(server.sdk, definition, func(ctx context.Context, request *mcp.CallToolRequest, input Input) (*mcp.CallToolResult, any, error) {
		ctx = context.WithValue(ctx, cloudArgumentsKey{}, request.Params.Arguments)
		data, err := run(ctx, input)
		var outcome CloudToolError
		if errors.As(err, &outcome) {
			result := &mcp.CallToolResult{StructuredContent: outcome.Data}
			result.SetError(outcome)
			return result, nil, nil
		}
		return nil, data, err
	})
}
