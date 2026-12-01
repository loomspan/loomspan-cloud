package cloudbackend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationMembershipStartupResponse(t *testing.T) {
	backend := New()
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, createApplicationPath},
		{http.MethodGet, createApplicationPath + "/u1-shared/members"},
		{http.MethodPut, createApplicationPath + "/u1-shared/members"},
		{http.MethodDelete, createApplicationPath + "/u1-shared/members"},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			backend.servingHandler().ServeHTTP(response, httptest.NewRequest(route.method, route.path, nil))
			assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusServiceUnavailable)
			if !strings.Contains(response.Body.String(), "Cloud is starting. Retry the request.") {
				t.Errorf("unexpected startup response: %s", response.Body)
			}
		})
	}
}

func TestApplicationMembershipREST(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	store := &applicationSpy{
		app:   Application{Namespace: "u1-shared"},
		roles: map[string]ApplicationRole{fixtureMemberEmail: ManagerRole, fixtureCallerEmail: CallerRole},
	}
	state := routeRuntime(backend, issuer, store)
	ownerToken := issuer.bearer(t, testissuer.OwnerEmail)
	for _, token := range []string{"", tamperSignature(t, ownerToken)} {
		response := httptest.NewRecorder()
		backend.Handler().ServeHTTP(response, createRequest(http.MethodGet, createApplicationPath, token, ""))
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), http.StatusUnauthorized)
	}
	if store.discoveries != 0 {
		t.Fatal("invalid credentials reached discovery storage")
	}
	for _, test := range []struct {
		email   string
		maximum ApplicationPermission
	}{
		{testissuer.OwnerEmail, OwnerPermission},
		{fixtureMemberEmail, ManagerPermission},
		{fixtureCallerEmail, CallerPermission},
		{"outside@example.test", 0},
	} {
		t.Run(test.email, func(t *testing.T) {
			ctx := context.Background()
			caller := verifiedFixtureMember(t, ctx, *state, issuer.bearer(t, test.email))
			for minimum := CallerPermission; minimum <= OwnerPermission; minimum++ {
				before := store.lookups
				_, err := state.Applications.RequireApplication(ctx, caller, store.app.Namespace, minimum)
				switch {
				case test.maximum == 0 && !errors.Is(err, ErrApplicationNotFound),
					test.maximum != 0 && minimum > test.maximum && !errors.Is(err, ErrApplicationForbidden),
					minimum <= test.maximum && err != nil:
					t.Errorf("role %d with required %d: %v", test.maximum, minimum, err)
				}
				if store.lookups != before+1 {
					t.Fatal("an ordinary request must check access exactly once")
				}
			}
		})
	}
	response := httptest.NewRecorder()
	backend.Handler().ServeHTTP(response, createRequest(http.MethodGet, createApplicationPath, ownerToken, ""))
	if store.discoveries != 1 || response.Code != http.StatusOK || response.Body.String() != "{\"applications\":[]}\n" {
		t.Fatalf("empty discovery = %d %s", response.Code, response.Body.String())
	}
}

func TestApplicationMembershipPublicOrigin(t *testing.T) {
	for _, input := range []string{"https://cloud.example.test", "http://127.0.0.1:4321", "https://[::1]:443"} {
		if got, err := normalizePublicOrigin(input); err != nil || got != input {
			t.Errorf("origin %q = %q, %v", input, got, err)
		}
	}
	for _, input := range []string{"", "https://", "ftp://cloud.example.test", "/relative", "https://user@cloud.example.test",
		"https://cloud.example.test/", "https://cloud.example.test/path", "https://cloud.example.test?test=1", "https://cloud.example.test#part"} {
		if _, err := normalizePublicOrigin(input); err == nil {
			t.Errorf("accepted invalid origin %q", input)
		}
	}
}
