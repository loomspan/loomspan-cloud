package cloudbackend

import (
	"context"
	"errors"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
)

type cloudInvocationHistoryInput struct {
	cloudApplicationInput
	Cursor *string `json:"cursor,omitempty"`
}

func addInvocationHistoryMCPTool(server *mcpadapter.CloudServer) {
	schema := cloudInputSchema[cloudInvocationHistoryInput]()
	schema.Properties["cursor"] = &jsonschema.Schema{Type: "string"}
	addCloudTool(server, mcpadapter.CloudTool{
		Name: "list_invocations", Description: "List recent invocations of the application.", ReadOnly: true, InputSchema: schema,
	}, func(ctx context.Context, call cloudMCPAdmission, input cloudInvocationHistoryInput) (any, error) {
		page, err := call.state.ApplicationInvocationHistory(ctx, call.caller, input.ApplicationID, inputValue(input.Cursor))
		if errors.Is(err, errInvocationHistoryUnavailable) {
			return nil, mcpadapter.CloudToolError{Message: err.Error()}
		}
		return page, err
	})
}
