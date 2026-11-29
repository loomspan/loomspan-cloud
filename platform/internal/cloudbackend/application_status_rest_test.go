package cloudbackend

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestApplicationLifecycleRoutes(t *testing.T) {
	backend := New()
	base := createApplicationPath + "/u1-example"
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/status"},
		{http.MethodGet, "/latest-operation"},
		{http.MethodPut, "/settings/requests"},
	} {
		t.Run(route.path, func(t *testing.T) {
			request := httptest.NewRequest(route.method, base+route.path, nil)
			response := httptest.NewRecorder()
			backend.servingHandler().ServeHTTP(response, request)
			if response.Code != http.StatusServiceUnavailable ||
				!strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") ||
				!strings.Contains(response.Body.String(), "Cloud is starting.") {
				t.Errorf("startup response = %d %q %s", response.Code, response.Header().Get("Content-Type"), response.Body)
			}
			backend.runtime.Store(&RuntimeState{})
			defer backend.runtime.Store(nil)
			request = httptest.NewRequest(route.method, base+route.path, nil)
			response = httptest.NewRecorder()
			backend.servingHandler().ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized || response.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("ready unsigned response = %d %s", response.Code, response.Body)
			}
		})
	}
}
