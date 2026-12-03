package cloudbackend

import (
	"context"
	"errors"
	"net/http"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
)

const (
	mcpPath               = "/mcp"
	protectedResourcePath = "/.well-known/oauth-protected-resource"
	mcpMetadataPath       = protectedResourcePath + mcpPath
	fullCloudMCPBodyLimit = 32 << 20
)

func (state *RuntimeState) setPublicOrigin(origin string) {
	state.publicOrigin = origin
	if origin != "" {
		state.mcpResource = origin + mcpPath
		state.mcpMetadata = origin + mcpMetadataPath
	}
}

func (backend *Backend) protectedResource(writer http.ResponseWriter, _ *http.Request) {
	state := backend.runtime.Load()
	if state == nil || state.mcpResource == "" {
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
		BearerMethods        []string `json:"bearer_methods_supported"`
	}{state.mcpResource, []string{state.Startup.Issuer}, []string{"header"}})
}

type cloudMCPContextKey struct{}

type cloudMCPAdmission struct {
	state   *RuntimeState
	caller  cloudauth.Caller
	arrival invocationArrival
}

type applicationDiscoveryResult struct {
	Applications []applicationDiscovery `json:"applications"`
}

func (backend *Backend) newFullCloudMCP() http.Handler {
	server := mcpadapter.NewCloudServer()
	backend.addApplicationMCPTools(server)
	addPackMCPTools(server)
	addPromotionMCPTool(server)
	backend.addInvocationDocumentationMCPTool(server)
	backend.addInvocationMCPTools(server)
	addInvocationHistoryMCPTool(server)
	backend.addPersistentTraceMCPTools(server)
	backend.addLiveDiagnosticsMCPTools(server)
	streamable := server.Handler(fullCloudMCPBodyLimit)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		state := backend.runtime.Load()
		if state == nil || state.mcpResource == "" {
			writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
			return
		}
		arrival := state.history.arrival(request.Context(), invocationMCP)
		origins := request.Header.Values("Origin")
		if len(origins) > 1 || (len(origins) == 1 && origins[0] != state.publicOrigin) {
			writeMessage(writer, http.StatusForbidden, "Origin is not allowed.")
			return
		}
		callers := request.Header.Values("Authorization")
		var caller cloudauth.Caller
		err := cloudauth.ErrInvalidCredential
		if len(callers) == 1 {
			caller, err = state.Verifier.VerifyBearer(request.Context(), callers[0], state.mcpResource)
		}
		switch {
		case errors.Is(err, cloudauth.ErrIssuerUnavailable):
			writeApplicationError(writer, state.logger, err)
		case err != nil:
			writer.Header().Set("WWW-Authenticate", "Bearer resource_metadata=\""+state.mcpMetadata+"\"")
			writeMessage(writer, http.StatusUnauthorized, "Send a valid companion bearer token.")
		default:
			ctx := context.WithValue(request.Context(), cloudMCPContextKey{}, cloudMCPAdmission{state, caller, arrival})
			streamable.ServeHTTP(writer, request.WithContext(ctx))
		}
	})
}

// addCloudTool binds the operation to the caller verified by the HTTP endpoint.
func addCloudTool[Input any](server *mcpadapter.CloudServer, tool mcpadapter.CloudTool,
	run func(context.Context, cloudMCPAdmission, Input) (any, error),
) {
	mcpadapter.AddCloudTool(server, tool, func(ctx context.Context, input Input) (any, error) {
		admission := ctx.Value(cloudMCPContextKey{}).(cloudMCPAdmission)
		result, err := run(ctx, admission, input)
		if err != nil {
			return nil, cloudMCPError(admission.state, tool.Name, err)
		}
		return result, nil
	})
}
