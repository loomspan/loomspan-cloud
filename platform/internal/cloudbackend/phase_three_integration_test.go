package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPhaseThreeCallerWorkflowIntegration(t *testing.T) {
	const email = "phase-three-caller@example.test"
	const signedEmail = " Phase-Three-Caller@EXAMPLE.TEST "
	var invocations atomic.Int32
	fixture := newCatalogApplicationFixture(t, "phase_three_caller", func(w http.ResponseWriter, request *http.Request) {
		invocations.Add(1)
		call, err := observeInvoke(request)
		if err != nil || call.Skill != "model" || call.Caller.Issuer != "loomspan-cloud" || call.Caller.Subject != email {
			t.Errorf("unexpected Caller invocation envelope: %+v, error: %v", call, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"result":"phase-three-result","sessionId":"phase-three-root"}`)
	})
	revision := fixture.stage(t, "phase-three")
	receipt := fixture.publish(t, revision.RevisionID)
	createStageApplication(t, fixture.ctx, fixture.base, fixture.owner, "private")
	fixture.call(t, http.MethodPut, fixture.owner, "/members", memberBody(email, CallerRole)).want(t, http.StatusNoContent)
	eventually(t, "eligible published phase-three application", func() bool {
		_, ok := fixture.backend.InvokeTarget(fixture.namespace)
		return ok
	})

	rest := fixture.issuer.bearer(t, signedEmail)
	claims := fixture.issuer.claims(signedEmail)
	claims["aud"] = fixtureCloudOrigin + mcpPath
	mcpBearer := signREST(t, fixture.issuer.key, claims)
	catalogRequests := fixture.peer.requests.Load()
	collection := func(bearer string) publishHTTPResult {
		return membershipCall(t, fixture.ctx, fixture.base, "", bearer, http.MethodGet, "", "")
	}
	collection(mcpBearer).want(t, http.StatusUnauthorized)
	fixture.read(t, mcpBearer).want(t, http.StatusUnauthorized)
	phaseThreeMCPToolsList(t, fixture.ctx, fixture.base, rest).want(t, http.StatusUnauthorized)
	if fixture.peer.requests.Load() != catalogRequests || invocations.Load() != 0 {
		t.Fatal("an audience rejection reached the catalog or engine")
	}
	workspace := decodeIntegrationResponse[applicationDiscoveryResult](t, collection(rest), http.StatusOK)
	companion := fixture.mcp(t, signedEmail)
	discoverMCP := func() applicationDiscoveryResult {
		t.Helper()
		data, toolError, err := companion.Call(fixture.ctx, "list_applications", map[string]any{})
		if err != nil || toolError {
			t.Fatalf("Caller MCP discovery failed: %s, %v", data, err)
		}
		var got applicationDiscoveryResult
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	advertised := fixtureCloudOrigin + createApplicationPath + "/" + fixture.namespace + applicationDocumentationSuffix
	want := applicationDiscovery{fixture.namespace, fixture.namespace, CallerRole, advertised}
	for _, discovery := range []applicationDiscoveryResult{workspace, discoverMCP()} {
		if len(discovery.Applications) != 1 || discovery.Applications[0] != want {
			t.Fatalf("Caller discovered %+v, want %+v only", discovery.Applications, want)
		}
	}
	// Follow the advertised path over the fixture's actual loopback connection.
	docsPath := strings.TrimPrefix(workspace.Applications[0].DocumentationURL, fixtureCloudOrigin)
	request, err := http.NewRequestWithContext(fixture.ctx, http.MethodGet, fixture.base+docsPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", rest)
	document := readPublishHTTPResponse(http.DefaultClient.Do(request))
	document.want(t, http.StatusOK, receipt.TargetVersion, `"model"`)
	compareCatalogDocuments(t, document.body, fixture.readMCP(t, companion, fixture.namespace, false))

	fixture.call(t, http.MethodPost, rest, "/invoke", `{"skill":"model","input":{}}`).want(t, http.StatusOK, "phase-three-root", "phase-three-result")
	result, toolError, err := companion.Call(fixture.ctx, "invoke_skill", map[string]any{
		"applicationId": fixture.namespace, "skill": "model", "arguments": map[string]any{},
	})
	if err != nil || toolError || !bytes.Contains(result, []byte("phase-three-root")) || !bytes.Contains(result, []byte("phase-three-result")) {
		t.Fatalf("MCP Caller invocation returned %s, tool error=%v, transport error=%v", result, toolError, err)
	}
	history := fixture.call(t, http.MethodGet, fixture.owner, "/invocation-history", "")
	records := decodeIntegrationResponse[invocationHistoryPage](t, history, http.StatusOK).Entries
	if len(records) != 2 || bytes.Contains(history.body, []byte("local-test-companion")) {
		t.Fatalf("unexpected Caller invocation history: %s", history.body)
	}
	for i, transport := range []invocationInterface{invocationMCP, invocationREST} {
		if record := records[i]; record.Email != email || record.Interface != transport || record.Skill != "model" || record.RoutingDecision != invocationEngineSelected {
			t.Fatalf("unexpected Caller history for %s: %+v", transport, record)
		}
	}

	db := stateOf(t, fixture.backend).DB
	assertUnchanged := func() {
		t.Helper()
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 1)
		if invocations.Load() != 2 || fixture.peer.publishes.Load() != 1 {
			t.Fatal("a denied public operation changed the engine dispatch counts")
		}
	}
	assertUnchanged()
	selection := fmt.Sprintf(`{"selectedRevisionId":%q}`, revision.RevisionID)
	fixture.call(t, http.MethodPost, rest, "/publish", selection).want(t, http.StatusForbidden)
	assertUnchanged()
	fixture.call(t, http.MethodDelete, fixture.owner, "/members?email="+url.QueryEscape(email), "").want(t, http.StatusNoContent)
	removed := fixture.call(t, http.MethodPost, rest, "/publish", selection)
	missing := membershipCall(t, fixture.ctx, fixture.base, "u9-missing", rest, http.MethodPost, "/publish", selection)
	removed.want(t, http.StatusNotFound)
	missing.want(t, http.StatusNotFound)
	if !bytes.Equal(removed.body, missing.body) {
		t.Fatal("revoked Caller can distinguish the application from a missing namespace")
	}
	fixture.read(t, rest).want(t, http.StatusNotFound)
	fixture.readMCP(t, companion, fixture.namespace, true)
	if restored := decodeIntegrationResponse[applicationDiscoveryResult](t, collection(rest), http.StatusOK); len(restored.Applications) != 0 || len(discoverMCP().Applications) != 0 {
		t.Fatal("revoked application remains discoverable")
	}
	assertUnchanged()
}

func phaseThreeMCPToolsList(t *testing.T, ctx context.Context, base, bearer string) publishHTTPResult {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, base+mcpPath,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", bearer)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	return readPublishHTTPResponse(http.DefaultClient.Do(request))
}
