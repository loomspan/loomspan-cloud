package cloudbackend

import (
	"net/http"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/webhost"
)

const browserSessionPath = "/api/cloud/v1/browser/session"
const companionNameRPCPath = "/rest/v1/rpc/loomspan_pending_companion_name"

func (backend *Backend) route(writer http.ResponseWriter, request *http.Request) {
	path := request.URL.Path
	if isRetentionPath(path) {
		http.NotFound(writer, request)
		return
	}
	if backend.browser == nil || path == "/api" || strings.HasPrefix(path, "/api/") ||
		path == "/.well-known" || strings.HasPrefix(path, "/.well-known/") ||
		path == mcpPath || strings.HasPrefix(path, mcpPath+"/") {
		backend.api.routes.ServeHTTP(writer, request)
		return
	}
	backend.browser.ServeHTTP(writer, request)
}

func (backend *Backend) browserIssuerOrigin() string {
	if state := backend.runtime.Load(); state != nil {
		return state.Startup.IssuerOrigin
	}
	return ""
}

func (backend *Backend) browserProfile(writer http.ResponseWriter, _ *http.Request) {
	state := backend.runtime.Load()
	issuerOrigin := ""
	if state != nil {
		issuerOrigin = state.Startup.IssuerOrigin
	}
	webhost.ApplyCloudBrowserHeaders(writer.Header(), issuerOrigin)
	if issuerOrigin == "" {
		writeMessage(writer, http.StatusServiceUnavailable, "Cloud is starting. Retry the request.")
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Profile          string `json:"profile"`
		Issuer           string `json:"issuer"`
		PublishableKey   string `json:"publishableKey"`
		CompanionNameURL string `json:"companionNameUrl"`
	}{"cloud", state.Startup.Issuer, state.Startup.SupabasePublishableKey, issuerOrigin + companionNameRPCPath})
}

func (backend *Backend) browserSession(writer http.ResponseWriter, request *http.Request) {
	webhost.ApplyCloudBrowserHeaders(writer.Header(), backend.browserIssuerOrigin())
	_, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Email string `json:"email"`
	}{caller.Email()})
}
