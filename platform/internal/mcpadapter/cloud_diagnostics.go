package mcpadapter

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/live"
	"github.com/loomspan/loomspan-cloud/platform/internal/observability"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type ApplicationDiagnosticReads struct {
	Scope  string
	List   func(context.Context, observability.ListRequest) (observability.ActivePage, *consolecore.Error)
	Get    func(context.Context, string) (observability.ActiveExecution, *consolecore.Error)
	Recent func(live.RecentRequest) (live.RecentResponse, *consolecore.Error)
}

type applicationExecutionListInput struct {
	ApplicationID string `json:"applicationId" jsonschema:"Application namespace"`
	listExecutionsInput
}

type applicationExecutionDetailInput struct {
	ApplicationID string `json:"applicationId" jsonschema:"Application namespace"`
	getExecutionInput
}

type applicationExecutionActivityInput struct {
	ApplicationID string `json:"applicationId" jsonschema:"Application namespace"`
	getExecutionActivityInput
}

func applicationDiagnosticSchema(schema *jsonschema.Schema) *jsonschema.Schema {
	minimum := 1
	schema.Properties["applicationId"].MinLength = &minimum
	schema.Properties["applicationId"].Pattern = `.*\S.*`
	return schema
}

func (server *CloudServer) AddApplicationDiagnosticTools(authorize func(context.Context, string) (ApplicationDiagnosticReads, *consolecore.Error)) {
	var continuations diagnosticContinuationKey
	rand.Read(continuations[:])
	addValidatedTool(server.sdk, &mcp.Tool{
		Name: ListExecutionsToolName, Description: "List compact active execution facts for one application.",
		Annotations: readOnlyAnnotations, InputSchema: applicationDiagnosticSchema(pageInputSchema[applicationExecutionListInput]()),
	}, executionListOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input applicationExecutionListInput) (*mcp.CallToolResult, toolEnvelope[executionListResult], error) {
		reads, domain := authorize(ctx, input.ApplicationID)
		if domain != nil {
			return domainFailure[executionListResult](domain)
		}
		cursor, domain := continuations.open(input.Continuation, continuationExecutions, reads.Scope, "")
		if domain != nil {
			return domainFailure[executionListResult](domain)
		}
		limit := input.PageSize
		if limit == 0 {
			limit = defaultMCPListPageSize
		}
		page, domain := reads.List(ctx, observability.ListRequest{Cursor: cursor, PageSize: limit})
		if domain != nil {
			return domainFailure[executionListResult](domain)
		}
		result, domain := projectExecutionList(page, reads.Scope)
		if domain != nil {
			return domainFailure[executionListResult](domain)
		}
		result.Continuation = continuations.seal(result.Continuation)
		return successResult(result, executionListText(result))
	})
	addValidatedTool(server.sdk, &mcp.Tool{
		Name: GetExecutionToolName, Description: "Return active branches and Framework-accounted usage for an execution in one application.",
		Annotations: readOnlyAnnotations, InputSchema: applicationDiagnosticSchema(nonblankInputSchema[applicationExecutionDetailInput]("sessionId")),
	}, executionDetailOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input applicationExecutionDetailInput) (*mcp.CallToolResult, toolEnvelope[executionDetailResult], error) {
		reads, domain := authorize(ctx, input.ApplicationID)
		if domain != nil {
			return domainFailure[executionDetailResult](domain)
		}
		execution, domain := reads.Get(ctx, input.SessionID)
		if domain != nil {
			return domainFailure[executionDetailResult](domain)
		}
		result, fallback, domain := projectExecutionDetail(execution, time.Now(), "")
		if domain != nil {
			return domainFailure[executionDetailResult](domain)
		}
		return successResult(result, fallback)
	})
	addValidatedTool(server.sdk, &mcp.Tool{
		Name: GetExecutionActivityToolName, Description: "Read untrusted activity for a session in one application. Continue paging while hasMore is true.",
		Annotations: readOnlyAnnotations, InputSchema: applicationDiagnosticSchema(pageInputSchema[applicationExecutionActivityInput]()),
	}, applicationActivityOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input applicationExecutionActivityInput) (*mcp.CallToolResult, toolEnvelope[activityResult], error) {
		reads, domain := authorize(ctx, input.ApplicationID)
		if domain != nil {
			return domainFailure[activityResult](domain)
		}
		cursor, domain := continuations.open(input.Continuation, continuationActivity, reads.Scope, input.SessionID)
		if domain != nil {
			return domainFailure[activityResult](domain)
		}
		recent, domain := reads.Recent(live.RecentRequest{Cursor: cursor, SessionID: input.SessionID, Limit: input.PageSize})
		if domain != nil {
			return domainFailure[activityResult](domain)
		}
		result, domain := projectActivity(recent, reads.Scope, input.SessionID)
		if domain != nil {
			return domainFailure[activityResult](domain)
		}
		result.Continuation = continuations.seal(result.Continuation)
		return successResult(result, activityText(result))
	})
}

type diagnosticContinuationKey [sha256.Size]byte

func (key *diagnosticContinuationKey) seal(payload string) string {
	if payload == "" {
		return ""
	}
	return payload + "." + base64.RawURLEncoding.EncodeToString(key.signature(payload))
}

func (key *diagnosticContinuationKey) signature(payload string) []byte {
	sum := hmac.New(sha256.New, key[:])
	sum.Write([]byte(payload))
	return sum.Sum(nil)
}

func (key *diagnosticContinuationKey) open(token string, kind continuationKind, scope, sessionID string) (string, *consolecore.Error) {
	if token == "" {
		return "", nil
	}
	payload, signature, found := strings.Cut(token, ".")
	if found && len(payload) <= maxContinuationLength && len(signature) == base64.RawURLEncoding.EncodedLen(sha256.Size) {
		decoded, err := base64.RawURLEncoding.Strict().DecodeString(signature)
		if err == nil && hmac.Equal(decoded, key.signature(payload)) {
			cursor, domain := decodeContinuation(payload, kind, scope, sessionID)
			if domain == nil {
				return cursor, nil
			}
		}
	}
	return "", consolecore.NewError(consolecore.CodeInvalidCursor, "Diagnostic position is unavailable. Refresh diagnostics.", "", consolecore.Details{}, nil)
}
