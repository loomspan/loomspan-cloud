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
	fullCloudMCPBodyLimit = 1 << 20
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
	state  *RuntimeState
	caller cloudauth.Caller
}

type applicationDiscoveryResult struct {
	Applications []applicationDiscovery `json:"applications"`
}

func (backend *Backend) newFullCloudMCP() http.Handler {
	streamable := mcpadapter.NewCloudDiscoveryServer(fullCloudMCPBodyLimit, func(ctx context.Context) (applicationDiscoveryResult, error) {
		request := ctx.Value(cloudMCPContextKey{}).(cloudMCPAdmission)
		apps, err := request.state.Applications.ListApplications(ctx, request.caller)
		if err != nil {
			request.state.logger.Warn("Cloud application discovery failed", "reason", databaseReason(err))
			return applicationDiscoveryResult{}, errors.New("Could not list the applications. Retry the request.")
		}
		return applicationDiscoveryResult{apps}, nil
	})
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		state := backend.runtime.Load()
		if state == nil || state.mcpResource == "" {
			writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
			return
		}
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
			ctx := context.WithValue(request.Context(), cloudMCPContextKey{}, cloudMCPAdmission{state, caller})
			streamable.ServeHTTP(writer, request.WithContext(ctx))
		}
	})
}
