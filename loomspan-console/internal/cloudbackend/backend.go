package cloudbackend

import (
	"net/http"
	"sync/atomic"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/release"
)

// Backend owns the in-process Full Cloud components. The caller owns serving
// its handler and the process lifetime.
type Backend struct {
	api       *cloudAPI
	proxy     *consoleProxy
	placement *placementController
	router    *invocationRouter
	runtime   atomic.Pointer[RuntimeState]
}

func New() *Backend {
	proxy := &consoleProxy{expectedVersion: release.ProductVersion()}
	placement := &placementController{proxy: proxy}
	router := &invocationRouter{proxy: proxy}
	return &Backend{
		api:       &cloudAPI{routes: http.NewServeMux(), proxy: proxy, placement: placement, router: router},
		proxy:     proxy,
		placement: placement,
		router:    router,
	}
}

func (backend *Backend) Handler() http.Handler {
	return backend.api.routes
}

type cloudAPI struct {
	routes    *http.ServeMux
	proxy     *consoleProxy
	placement *placementController
	router    *invocationRouter
}

type consoleProxy struct {
	expectedVersion string
}

func (proxy *consoleProxy) newClient(address applicationclient.Address, policy applicationclient.NetworkPolicy) (*applicationclient.Client, error) {
	return applicationclient.New(address, policy, proxy.expectedVersion)
}

type placementController struct {
	proxy *consoleProxy
}

type invocationRouter struct {
	proxy *consoleProxy
}
