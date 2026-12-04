package cloudbackend

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type deletionInterfaces struct {
	ctx                 context.Context
	base, origin, owner string
	issuer              *restIssuer
}

func (fixture deletionInterfaces) connect(t *testing.T, email string) *mcptest.Session {
	t.Helper()
	claims := testissuer.Claims(fixture.issuer.url, email, time.Now(), 5*time.Minute)
	claims["aud"] = fixture.origin + mcpPath
	return cloudMCPSession(t, fixture.base, signREST(t, fixture.issuer.key, claims))
}

func (fixture deletionInterfaces) rest(t *testing.T, method, id, suffix, bearer, body string) stageHTTPResult {
	t.Helper()
	path := fixture.base + createApplicationPath
	if id != "" {
		path += "/" + id
	}
	request, err := http.NewRequestWithContext(fixture.ctx, method, path+suffix, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		request.Header.Set("Authorization", bearer)
	}
	request.Header.Set("Content-Type", "application/json")
	return sendStage(http.DefaultClient, request)
}

func (fixture deletionInterfaces) mcp(t *testing.T, session *mcptest.Session, tool string, arguments mcpArgs) mcptest.ToolResult {
	t.Helper()
	result, err := session.CallResult(fixture.ctx, tool, arguments)
	if err != nil {
		t.Fatalf("%s transport failed: %v", tool, err)
	}
	return result
}

func assertDeletionReceipt(t *testing.T, raw []byte, id string) {
	t.Helper()
	var accepted map[string]string
	if err := json.Unmarshal(raw, &accepted); err != nil || len(accepted) != 3 ||
		accepted["applicationId"] != id || accepted["namespace"] != id || accepted["state"] != "Deleting" {
		t.Fatalf("unexpected deletion receipt: %s", raw)
	}
}

func (fixture deletionInterfaces) checkLifecycle(t *testing.T, session *mcptest.Session, id string, state ApplicationState, serving string) {
	t.Helper()
	rest := readLifecycleStatus(t, fixture.ctx, fixture.base, id, fixture.owner)
	mcp := mcpDecode[applicationStatusView](t, fixture.mcp(t, session, "get_application_status", mcpArgs{"applicationId": id}))
	for _, status := range []applicationStatusView{rest, mcp} {
		if status.ApplicationID != id || status.State != state || status.ServingStatus != serving {
			t.Fatalf("status = %+v, want %s, %s, %s", status, id, state, serving)
		}
	}
}

func (fixture deletionInterfaces) checkDiscovery(t *testing.T, session *mcptest.Session, id string, visible bool) {
	t.Helper()
	result := fixture.rest(t, http.MethodGet, "", "", fixture.owner, "")
	resultStatus := reviewedPublicationResponse(result)
	resultStatus.want(t, http.StatusOK)
	var rest applicationDiscoveryResult
	if err := json.Unmarshal(result.body, &rest); err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]applicationDiscovery{rest.Applications, discoverMCP(t, session)} {
		if slices.ContainsFunc(list, func(app applicationDiscovery) bool { return app.ApplicationID == id }) != visible {
			t.Fatalf("discovery = %+v, want %s visible=%t", list, id, visible)
		}
	}
}

func (fixture deletionInterfaces) checkReserved(t *testing.T, session *mcptest.Session, id, slug string) {
	t.Helper()
	const message = "Application is deleting and its slug is reserved."
	wire, err := json.Marshal(mcpArgs{"slug": slug})
	if err != nil {
		t.Fatal(err)
	}
	rest := fixture.rest(t, http.MethodPost, "", "", fixture.owner, string(wire))
	reviewedPublicationResponse(rest).want(t, http.StatusConflict, message)
	mcp := fixture.mcp(t, session, "create_application", mcpArgs{"slug": slug})
	mcpExpectError(t, mcp, message)
	for _, raw := range [][]byte{rest.body, mcp.Structured} {
		var conflict map[string]string
		if err := json.Unmarshal(raw, &conflict); err != nil || conflict["applicationId"] != id ||
			conflict["state"] != "Deleting" || conflict["message"] != message {
			t.Fatalf("unexpected reserved-slug conflict: %s", raw)
		}
	}
}

func TestPostgresApplicationDeletionInterfaces(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_interfaces")
	issuer, backend := newRESTIssuer(t), New()
	base, stop := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	defer stop()
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	wires := deletionInterfaces{ctx, base, fixtureCloudOrigin, issuer.bearer(t, testissuer.OwnerEmail), issuer}
	owner := wires.connect(t, testissuer.OwnerEmail)
	newApp := func(t *testing.T, slug string) Application {
		t.Helper()
		id := createStageApplication(t, ctx, base, wires.owner, slug)
		app, err := findApplication(ctx, db, id)
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	t.Run("owner_rest_admits_durably", func(t *testing.T) {
		const slug = "rest-delete"
		app := newApp(t, slug)
		id := app.Namespace
		wires.checkLifecycle(t, owner, id, ApplicationActive, "not_yet_published")
		result := wires.rest(t, http.MethodDelete, id, "", wires.owner, "")
		reviewedPublicationResponse(result).want(t, http.StatusAccepted)
		if result.header.Get("Content-Type") != "application/json" || result.header.Get("Cache-Control") != "no-store" {
			t.Fatal("deletion receipt must be uncached JSON")
		}
		assertDeletionReceipt(t, result.body, id)
		assertDeletionRow(t, ctx, db, app)
		wires.checkLifecycle(t, owner, id, ApplicationDeleting, "not_yet_published")
		wires.checkDiscovery(t, owner, id, true)
		again := wires.rest(t, http.MethodDelete, id, "", wires.owner, "")
		reviewedPublicationResponse(again).want(t, http.StatusConflict, `"reason":"Deleting"`)
		wires.checkReserved(t, owner, id, slug)
	})
	t.Run("owner_mcp_admits_durably", func(t *testing.T) {
		const slug = "mcp-delete"
		app := newApp(t, slug)
		id := app.Namespace
		args := mcpArgs{"applicationId": id}
		reviewedPublicationResponse(wires.rest(t, http.MethodPut, id, "/settings/requests", wires.owner, `{"requestsEnabled":false}`)).want(t, 204)
		wires.checkLifecycle(t, owner, id, ApplicationActive, "requests_disabled")
		result := wires.mcp(t, owner, "delete_application", args)
		if result.IsError {
			t.Fatalf("MCP deletion error: %s", result.Text)
		}
		assertDeletionReceipt(t, result.Structured, id)
		assertDeletionRow(t, ctx, db, app)
		wires.checkLifecycle(t, owner, id, ApplicationDeleting, "requests_disabled")
		wires.checkDiscovery(t, owner, id, true)
		again := wires.mcp(t, owner, "delete_application", args)
		mcpExpectError(t, again, "Application is deleting.")
		if !strings.Contains(string(again.Structured), `"reason":"Deleting"`) {
			t.Fatalf("missing repeated-deletion reason: %s", again.Structured)
		}
		wires.checkReserved(t, owner, id, slug)
	})
	t.Run("permission_and_admission_failure", func(t *testing.T) {
		id := newApp(t, "permission").Namespace
		args := mcpArgs{"applicationId": id}
		const denied = "You do not have permission for this application operation."
		for email, role := range map[string]ApplicationRole{fixtureMemberEmail: ManagerRole, fixtureCallerEmail: CallerRole} {
			reviewedPublicationResponse(wires.rest(t, http.MethodPut, id, "/members", wires.owner, memberBody(email, role))).want(t, 204)
			result := wires.rest(t, http.MethodDelete, id, "", issuer.bearer(t, email), "")
			reviewedPublicationResponse(result).want(t, http.StatusForbidden, denied)
			mcpExpectError(t, wires.mcp(t, wires.connect(t, email), "delete_application", args), denied)
		}
		foreign := wires.connect(t, "other@example.test")
		for _, resource := range []string{id, "u1-absent"} {
			result := wires.rest(t, http.MethodDelete, resource, "", issuer.bearer(t, "other@example.test"), "")
			reviewedPublicationResponse(result).want(t, http.StatusNotFound, "Application not found.")
			mcpExpectError(t, wires.mcp(t, foreign, "delete_application", mcpArgs{"applicationId": resource}), "Application not found.")
		}
		for _, invalid := range []string{"", "Bearer invalid"} {
			result := wires.rest(t, http.MethodDelete, id, "", invalid, "")
			reviewedPublicationResponse(result).want(t, http.StatusUnauthorized, "Send a valid user bearer token.")
		}
		for _, invalid := range []string{wires.owner, "Bearer invalid"} {
			session, err := mcptest.Connect(ctx, base+mcpPath, invalid)
			if err == nil {
				_ = session.Close()
				t.Fatal("an unauthorized credential entered Cloud MCP")
			}
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := lockApplicationRow(ctx, tx, id, tryApplicationRow); err != nil {
			t.Fatal(err)
		}
		const retry = "Could not confirm application deletion. Retry the request."
		result := wires.rest(t, http.MethodDelete, id, "", wires.owner, "")
		reviewedPublicationResponse(result).want(t, http.StatusServiceUnavailable, retry)
		mcpExpectError(t, wires.mcp(t, owner, "delete_application", args), retry)
		wires.checkLifecycle(t, owner, id, ApplicationActive, "not_yet_published")
	})
}
