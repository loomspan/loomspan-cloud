package cloudbackend

import (
	"context"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
)

func (backend *Backend) addInvocationDocumentationMCPTool(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{
		Name:        "get_invocation_documentation",
		Description: "Read the invocation documentation for the application's serving generation.",
		ReadOnly:    true,
	}, func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
		return backend.InvocationDocumentation(ctx, call.state, call.caller, input.ApplicationID)
	})
}
