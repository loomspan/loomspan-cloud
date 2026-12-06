package cloudbackend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
)

const fixtureCloudOrigin = "https://cloud.example.test"

func TestCloudMCPMetadata(t *testing.T) {
	issuer := newRESTIssuer(t)
	backend := New()
	store := &applicationSpy{}
	state := routeRuntime(backend, issuer, store)
	state.Startup.Issuer = issuer.url
	state.setPublicOrigin(fixtureCloudOrigin)
	recorder := cloudPostMCP(backend, "")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("missing MCP credential returned HTTP %d, want 401", recorder.Code)
	}
	if want := `Bearer resource_metadata="https://cloud.example.test/.well-known/oauth-protected-resource/mcp"`; recorder.Header().Get("WWW-Authenticate") != want {
		t.Fatal("MCP challenge did not advertise canonical metadata")
	}
	for _, path := range []string{protectedResourcePath, mcpMetadataPath} {
		request := httptest.NewRequest(http.MethodGet, "http://wrong.example.test"+path, nil)
		request.Header.Set("X-Forwarded-Host", "other.example.test")
		response := httptest.NewRecorder()
		backend.Handler().ServeHTTP(response, request)
		var metadata struct {
			Resource             string   `json:"resource"`
			AuthorizationServers []string `json:"authorization_servers"`
			BearerMethods        []string `json:"bearer_methods_supported"`
		}
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
			json.Unmarshal(response.Body.Bytes(), &metadata) != nil || metadata.Resource != fixtureCloudOrigin+mcpPath ||
			len(metadata.AuthorizationServers) != 1 || metadata.AuthorizationServers[0] != issuer.url ||
			len(metadata.BearerMethods) != 1 || metadata.BearerMethods[0] != "header" {
			t.Fatalf("incorrect protected-resource metadata: %d %s", response.Code, response.Body)
		}
	}
	for _, values := range [][]string{{"https://other.example.test"}, {fixtureCloudOrigin, fixtureCloudOrigin}, {"null"}} {
		request := httptest.NewRequest(http.MethodPost, mcpPath, nil)
		request.Header["Origin"] = values
		response := httptest.NewRecorder()
		backend.Handler().ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("untrusted origin returned %d", response.Code)
		}
	}
	if issuer.fetches.Load() != 0 || store.discoveries != 0 {
		t.Fatal("metadata or preverification exercised issuer or application storage")
	}
}

func TestCloudMCPAuthentication(t *testing.T) {
	issuer := newRESTIssuer(t)
	backend, store := New(), &applicationSpy{}
	state := routeRuntime(backend, issuer, store)
	state.setPublicOrigin(fixtureCloudOrigin)
	for _, tc := range []struct {
		name, claim string
		value       any
	}{
		{"REST audience", "aud", "authenticated"},
		{"missing audience", "aud", nil},
		{"wrong MCP audience", "aud", "https://elsewhere.example.test/mcp"},
		{"foreign issuer", "iss", "https://other.example.test/auth/v1"},
		{"expired", "exp", time.Now().Add(-time.Minute).Unix()},
		{"anonymous", "is_anonymous", true},
		{"nonboolean anonymous", "is_anonymous", "false"},
		{"missing anonymous", "is_anonymous", nil},
		{"blank email", "email", " "},
		{"missing email", "email", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := issuer.claims("caller@example.test")
			claims["aud"] = state.mcpResource
			claims[tc.claim] = tc.value
			response := cloudPostMCP(backend, signREST(t, issuer.key, claims))
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("credential status = %d", response.Code)
			}
		})
	}
	claims := issuer.claims(" CALLER@EXAMPLE.TEST ")
	claims["aud"] = state.mcpResource
	claims["user_metadata"] = map[string]any{"email": "owner@example.test"}
	good := signREST(t, issuer.key, claims)
	if cloudPostMCP(backend, tamperSignature(t, good)).Code != http.StatusUnauthorized ||
		cloudPostMCP(backend, "Basic invalid").Code != http.StatusUnauthorized {
		t.Fatal("malformed or tampered credential was accepted")
	}
	duplicate := httptest.NewRequest(http.MethodPost, mcpPath, nil)
	duplicate.Header["Authorization"] = []string{good, good}
	response := httptest.NewRecorder()
	backend.Handler().ServeHTTP(response, duplicate)
	if response.Code != http.StatusUnauthorized || store.discoveries != 0 {
		t.Fatal("invalid credentials reached the application store")
	}
	issuer.handler.Store(nil)
	fresh := signREST(t, restKey(t), claims)
	response = cloudPostMCP(backend, fresh)
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("key outage status = %d", response.Code)
	}
	readiness := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(readiness, httptest.NewRequest(http.MethodGet, ReadinessPath, nil))
	if readiness.Code != http.StatusOK {
		t.Fatal("issuer outage changed Cloud readiness")
	}
	issuer.publish(t, issuer.key)
	if got := cloudPostMCP(backend, fresh).Code; got != http.StatusUnauthorized {
		t.Fatalf("issuer key set without the kid returned %d", got)
	}
	response = cloudPostMCP(backend, good)
	if cache := response.Result().Header.Get("Cache-Control"); response.Code != http.StatusOK || cache != "no-store" {
		t.Fatalf("authenticated MCP response status = %d, cache policy = %q", response.Code, cache)
	}

	httpServer := httptest.NewServer(backend.servingHandler())
	t.Cleanup(httpServer.Close)
	session := cloudMCPSession(t, httpServer.URL, good)
	if info := session.ServerInfo(); info.Name != "loomspan-cloud" || info.Version != release.ProductVersion() {
		t.Fatalf("server metadata = %+v", info)
	}
	tools, err := session.Tools(t.Context())
	if err != nil {
		t.Fatal("Full Cloud MCP discovery tools unavailable")
	}
	var schema json.RawMessage
	for _, tool := range tools {
		if tool.Name == "list_applications" {
			schema = tool.InputSchema
		}
	}
	if string(schema) != `{"additionalProperties":false,"type":"object"}` {
		t.Fatalf("unexpected application discovery schema: %s", schema)
	}
	if apps := discoverMCP(t, session); apps == nil || len(apps) != 0 {
		t.Fatal("empty discovery must include an empty array")
	}
	claims["aud"] = []string{"unrelated", state.mcpResource}
	discoverMCP(t, cloudMCPSession(t, httpServer.URL, signREST(t, issuer.key, claims)))
	if store.discoveries != 2 {
		t.Fatalf("joined discoveries = %d, want two authenticated calls only", store.discoveries)
	}
}

func cloudPostMCP(backend *Backend, bearer string) *httptest.ResponseRecorder {
	request := createRequest(http.MethodPost, mcpPath, bearer, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	request.Header.Set("Accept", "application/json, text/event-stream")
	response := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(response, request)
	return response
}

func cloudMCPSession(t *testing.T, endpoint, bearer string) *mcptest.Session {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	session, err := mcptest.Connect(ctx, strings.TrimSuffix(endpoint, "/")+mcpPath, bearer)
	if err != nil {
		t.Fatalf("connect Cloud MCP: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func discoverMCP(t *testing.T, session *mcptest.Session) []applicationDiscovery {
	t.Helper()
	raw, toolError, err := session.Call(t.Context(), "list_applications", map[string]any{})
	if err != nil || toolError {
		t.Fatalf("Cloud application discovery failed: %v", err)
	}
	var discovery applicationDiscoveryResult
	if json.Unmarshal(raw, &discovery) != nil || discovery.Applications == nil {
		t.Fatal("Invalid structured application discovery response")
	}
	return discovery.Applications
}
