package cloudbackend

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type unimplementedIntegrationStore struct{}

func (unimplementedIntegrationStore) listIntegrations(context.Context, string) ([]applicationIntegration, error) {
	panic("unexpected integration listing")
}

func (unimplementedIntegrationStore) createIntegration(context.Context, Application, applicationIntegration) error {
	panic("unexpected integration creation")
}

func (unimplementedIntegrationStore) issueIntegrationKey(context.Context, Application, string, string, [sha256.Size]byte) (integrationKey, error) {
	panic("unexpected integration key issuance")
}

func (unimplementedIntegrationStore) revokeIntegrationKey(context.Context, Application, string, string) error {
	panic("unexpected integration key revocation")
}

func (unimplementedIntegrationStore) admitIntegration(context.Context, string, [sha256.Size]byte) (admittedIntegration, error) {
	panic("unexpected integration credential lookup")
}

type unavailableIntegrationStore struct{ applicationStore }

func (unavailableIntegrationStore) admitIntegration(context.Context, string, [sha256.Size]byte) (admittedIntegration, error) {
	return admittedIntegration{}, errors.New("fixture store unavailable")
}

func TestIntegrationKeyREST(t *testing.T) {
	t.Run("management_route_requires_user", func(t *testing.T) {
		backend := New()
		store := &applicationSpy{app: Application{Namespace: "u1-sales"}}
		routeRuntime(backend, newRESTIssuer(t), store)
		response := httptest.NewRecorder()
		backend.Handler().ServeHTTP(response, createRequest(http.MethodGet, createApplicationPath+"/u1-sales/integrations", "", ""))
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusUnauthorized)
		if response.Header().Get("WWW-Authenticate") != "Bearer" || store.lookups != 0 {
			t.Fatal("unsigned integration request was not challenged before lookup")
		}
	})
	const base = createApplicationPath + "/u1-sales"
	t.Run("startup_methods", func(t *testing.T) {
		backend := New()
		for _, route := range []struct{ method, path string }{
			{http.MethodGet, base + "/integrations"},
			{http.MethodPost, base + "/integrations"},
			{http.MethodPost, base + "/integrations/integration/keys"},
			{http.MethodDelete, base + "/integrations/integration/keys/key"},
		} {
			response := httptest.NewRecorder()
			backend.servingHandler().ServeHTTP(response, createRequest(route.method, route.path, "", ""))
			assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusServiceUnavailable)
			if !strings.Contains(response.Body.String(), "Cloud is starting. Retry the request.") {
				t.Errorf("unexpected startup response for %s %s", route.method, route.path)
			}
		}
	})
	t.Run("invoke_credential_selection", func(t *testing.T) {
		backend, issuer := New(), newRESTIssuer(t)
		store := &applicationSpy{app: Application{Namespace: "u1-sales"}}
		state := routeRuntime(backend, issuer, store)
		state.Applications.store = unavailableIntegrationStore{store}
		token := integrationKeyPrefix + strings.Repeat("A", 43)
		issuer.handler.Store(nil)
		for _, test := range []struct {
			name    string
			headers []string
			want    int
		}{
			{"missing", nil, 401},
			{"wrong_scheme", []string{"Basic " + token}, 401},
			{"extra_header", []string{"Bearer " + token, "Bearer " + token}, 401},
			{"leading_space", []string{" Bearer " + token}, 401},
			{"trailing_space", []string{"Bearer " + token + " "}, 401},
			{"tab", []string{"Bearer\t" + token}, 401},
			{"bad_key", []string{"Bearer lsk_invalid"}, 401},
			{"noncanonical_key", []string{"Bearer " + token[:len(token)-1] + "B"}, 401},
			{"valid_key_uses_admission_store", []string{"bEaReR   " + token}, 503},
			{"signed_user_uses_issuer", []string{issuer.bearer(t, testissuer.OwnerEmail)}, 503},
		} {
			t.Run(test.name, func(t *testing.T) {
				req := createRequest(http.MethodPost, base+"/invoke", "", "")
				req.Header["Authorization"] = test.headers
				req.Body = &invokeUnreadBody{t}
				response := httptest.NewRecorder()
				backend.Handler().ServeHTTP(response, req)
				assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), test.want)
				if test.want == http.StatusUnauthorized && response.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Error("missing bearer challenge")
				}
				if test.name == "valid_key_uses_admission_store" && issuer.fetches.Load() != 0 {
					t.Fatal("integration key reached the signed issuer")
				}
			})
		}
		if _, _, err := classifyInvokeCredential(http.Header{"Authorization": {"Bearer abc xyz"}}); !errors.Is(err, cloudauth.ErrInvalidCredential) {
			t.Fatalf("ambiguous bearer classified as credential, error %v", err)
		}
		if issuer.fetches.Load() != 1 || store.lookups != 0 {
			t.Fatal("credential rejection did not stop before application lookup")
		}
	})
}
