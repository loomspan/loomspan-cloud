package webhost

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/browserapi"
)

const ProfilePath = "/api/browser/profile"

func Routes(policy browserapi.Policy, api, mcp http.Handler, files fs.FS) http.Handler {
	static := StaticHandler(files, nil)
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/mcp" {
			mcp.ServeHTTP(response, request)
			return
		}
		if strings.HasPrefix(request.URL.Path, "/api/console/v1/") {
			api.ServeHTTP(response, request)
			return
		}
		if !policy.ValidateHost(request) {
			ApplyBrowserHeaders(response.Header())
			response.Header().Set("Cache-Control", "no-store")
			http.Error(response, "browser request rejected", http.StatusBadRequest)
			return
		}
		if request.URL.Path == ProfilePath {
			ApplyBrowserHeaders(response.Header())
			response.Header().Set("Cache-Control", "no-store")
			if request.Method != http.MethodGet && request.Method != http.MethodHead {
				response.Header().Set("Allow", "GET, HEAD")
				response.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			response.Header().Set("Content-Type", "application/json")
			if request.Method == http.MethodGet {
				_ = json.NewEncoder(response).Encode(struct {
					Profile string `json:"profile"`
				}{"console-only"})
			}
			return
		}
		static.ServeHTTP(response, request)
	})
}
