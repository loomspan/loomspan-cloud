package cloudbackend

import (
	"context"
	"errors"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
)

type cloudInvocationHistoryInput struct {
	cloudApplicationInput
	invocationSearch
}

type cloudOperationsHistoryInput struct {
	cloudApplicationInput
	operationsSearch
}

func addInvocationHistoryMCPTool(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{
		Name: "list_invocations", Description: "Search recent invocations of the application, newest first.", ReadOnly: true,
		InputSchema: historyToolSchema[cloudInvocationHistoryInput]("skill", "caller", "interface", "routingDecision"),
	}, func(ctx context.Context, call cloudMCPAdmission, input cloudInvocationHistoryInput) (any, error) {
		return historyToolResult(call.state.ApplicationInvocationHistory(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.invocationSearch)))
	})
}

func addOperationsHistoryMCPTool(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{
		Name: "get_operations_log", Description: "Search recent application management history, newest first.", ReadOnly: true,
		InputSchema: historyToolSchema[cloudOperationsHistoryInput]("actor", "action", "requestId", "status"),
	}, func(ctx context.Context, call cloudMCPAdmission, input cloudOperationsHistoryInput) (any, error) {
		return historyToolResult(call.state.ApplicationOperationsLog(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.operationsSearch)))
	})
}

func historyToolSchema[Input any](filters ...string) *jsonschema.Schema {
	schema := cloudInputSchema[Input]()
	for _, key := range append([]string{"from", "to", "cursor"}, filters...) {
		schema.Properties[key] = &jsonschema.Schema{Type: "string"}
	}
	return schema
}

func historyToolResult(page any, err error) (any, error) {
	if errors.Is(err, errHistoryUnavailable) {
		return nil, mcpadapter.CloudToolError{Message: err.Error()}
	}
	return page, err
}
