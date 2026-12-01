package cloudbackend

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestCloudMCPOwnerAccessIntegration(t *testing.T) {
	fixture := startReviewedPackFixture(t, "mcp_owner_access")
	owner := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	app := fixture.namespace
	create := func() struct {
		ApplicationID, Namespace string
		Existing                 bool
	} {
		return mcpDecode[struct {
			ApplicationID, Namespace string
			Existing                 bool
		}](t, mcpTool(t, fixture, owner, "create_application", mcpArgs{"slug": "repeat"}))
	}
	first, second := create(), create()
	if first.Existing || !second.Existing || first.Namespace == "" || first.ApplicationID != first.Namespace ||
		second.Namespace != first.Namespace || second.ApplicationID != first.ApplicationID {
		t.Fatalf("repeat creation returned %+v then %+v", first, second)
	}
	const managerEmail, callerEmail = "mcp-manager@example.test", "mcp-caller@example.test"
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "set_member_role", mcpArgs{"applicationId": app, "email": " MCP-MANAGER@EXAMPLE.TEST ", "role": "Manager"}))
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "set_member_role", mcpArgs{"applicationId": app, "email": callerEmail, "role": "Caller"}))
	manager, caller := fixtureMCP(t, fixture, managerEmail), fixtureMCP(t, fixture, callerEmail)
	members := mcpDecode[struct{ Members []applicationMember }](t, mcpTool(t, fixture, owner, "list_members", mcpArgs{"applicationId": app}))
	if !slices.Contains(members.Members, applicationMember{Email: managerEmail, Role: ManagerRole}) ||
		!slices.Contains(members.Members, applicationMember{Email: callerEmail, Role: CallerRole}) {
		t.Fatalf("members = %+v", members)
	}
	restMembers := membershipCall(t, fixture.ctx, fixture.base, app, fixture.owner, http.MethodGet, "/members", "")
	var rest struct{ Members []applicationMember }
	if restMembers.status != 200 || json.Unmarshal(restMembers.body, &rest) != nil || !slices.Equal(rest.Members, members.Members) {
		t.Fatal("MCP membership list diverged from REST")
	}
	discovered := discoverMCP(t, caller)
	if len(discovered) != 1 || discovered[0].ApplicationID != app || discovered[0].Role != CallerRole ||
		discovered[0].DocumentationURL != fixtureCloudOrigin+createApplicationPath+"/"+app+applicationDocumentationSuffix {
		t.Fatalf("Caller discovery = %+v", discovered)
	}
	mcpExpectError(t, mcpTool(t, fixture, caller, "set_requests_enabled", mcpArgs{"applicationId": app, "requestsEnabled": false}), "permission")
	mcpExpectError(t, mcpTool(t, fixture, manager, "remove_member", mcpArgs{"applicationId": app, "email": callerEmail}), "permission")
	mcpExpectError(t, mcpTool(t, fixture, manager, "define_skill_role", mcpArgs{"applicationId": app, "name": "Denied"}), "permission")
	mcpExpectError(t, mcpTool(t, fixture, manager, "create_integration", mcpArgs{"applicationId": app, "name": "Denied"}), "permission")
	inaccessible := mcpTool(t, fixture, manager, "get_application_status", mcpArgs{"applicationId": first.ApplicationID})
	unknown := mcpTool(t, fixture, manager, "get_application_status", mcpArgs{"applicationId": "u1-missing"})
	mcpExpectError(t, inaccessible, "Application not found.")
	if !unknown.IsError || inaccessible.Text != unknown.Text {
		t.Fatal("MCP disclosed the existence of an inaccessible application")
	}
	role := mcpArgs{"applicationId": app, "name": "Dispatch"}
	grant := mcpArgs{"applicationId": app, "email": managerEmail, "name": "Dispatch"}
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "define_skill_role", role))
	roles := mcpDecode[struct{ SkillRoles []string }](t, mcpTool(t, fixture, owner, "list_skill_roles", mcpArgs{"applicationId": app}))
	if !slices.Equal(roles.SkillRoles, []string{"Dispatch"}) {
		t.Fatalf("roles = %+v", roles)
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "grant_skill_role", grant))
	grants := func() skillRoleGrantList {
		return mcpDecode[skillRoleGrantList](t, mcpTool(t, fixture, owner, "list_skill_role_grants", mcpArgs{"applicationId": app, "email": managerEmail}))
	}
	if current := grants(); current.Email != managerEmail || !slices.Equal(current.SkillRoles, []string{"Dispatch"}) {
		t.Fatalf("grants = %+v", current)
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "revoke_skill_role", grant))
	if current := grants(); current.SkillRoles == nil || len(current.SkillRoles) != 0 {
		t.Fatalf("revoked grants = %+v", current)
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "delete_skill_role", role))
	integration := mcpDecode[applicationIntegration](t, mcpTool(t, fixture, owner, "create_integration", mcpArgs{"applicationId": app, "name": "Fixture integration"}))
	keyArgs := mcpArgs{"applicationId": app, "integrationId": integration.ID}
	key := mcpDecode[issuedIntegrationKey](t, mcpTool(t, fixture, owner, "issue_integration_key", keyArgs))
	if integration.ID == "" || key.ID == "" || key.Secret == "" || key.LastUsedAt != nil || key.CreatedAt.IsZero() {
		t.Fatal("integration issuance is missing its contracted metadata")
	}
	listKeys := func() []applicationIntegration {
		result := mcpTool(t, fixture, owner, "list_integrations", mcpArgs{"applicationId": app})
		if bytes.Contains(result.Structured, []byte(key.Secret)) || bytes.Contains(result.Structured, []byte(`"secret"`)) {
			t.Fatal("integration listing exposed key material")
		}
		return mcpDecode[struct{ Integrations []applicationIntegration }](t, result).Integrations
	}
	if list := listKeys(); len(list) != 1 || len(list[0].Keys) != 1 || list[0].Keys[0].ID != key.ID || list[0].Keys[0].LastUsedAt != nil {
		t.Fatalf("integration key listing = %+v", list)
	}
	if session, err := mcptest.Connect(fixture.ctx, fixture.base+mcpPath, "Bearer "+key.Secret); err == nil {
		_ = session.Close()
		t.Fatal("a target-app Invoke credential entered Full Cloud MCP")
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "revoke_integration_key", mcpArgs{"applicationId": app, "integrationId": integration.ID, "keyId": key.ID}))
	if list := listKeys(); len(list) != 1 || list[0].Keys == nil || len(list[0].Keys) != 0 {
		t.Fatalf("key revocation deleted its integration: %+v", list)
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "set_member_role", mcpArgs{"applicationId": app, "email": callerEmail, "role": "Manager"}))
	if apps := discoverMCP(t, caller); len(apps) != 1 || apps[0].Role != ManagerRole {
		t.Fatalf("current role not reflected in existing session: %+v", apps)
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, owner, "remove_member", mcpArgs{"applicationId": app, "email": callerEmail}))
	mcpExpectError(t, mcpTool(t, fixture, caller, "get_application_status", mcpArgs{"applicationId": app}), "Application not found.")
	if apps := discoverMCP(t, caller); len(apps) != 0 {
		t.Fatalf("removed member still discovers the application: %+v", apps)
	}
	log := mcpTool(t, fixture, owner, "get_operations_log", mcpArgs{"applicationId": app})
	if bytes.Contains(log.Structured, []byte(key.Secret)) {
		t.Fatal("operations log exposed key secret")
	}
	entries := mcpDecode[struct{ Entries []operationLogEntry }](t, log).Entries
	for _, action := range []string{"member_added", "member_role_changed", "member_removed", "skill_role_defined", "skill_role_granted", "skill_role_revoked", "skill_role_deleted", "integration_created", "integration_key_issued", "integration_key_revoked"} {
		if !slices.ContainsFunc(entries, func(entry operationLogEntry) bool {
			return entry.Action == action && entry.Actor == testissuer.OwnerEmail
		}) {
			t.Errorf("operations log missing %s by the verified Owner", action)
		}
	}
}

func TestCloudMCPApplicationManagementIntegration(t *testing.T) {
	fixture, observed := startRestartFixture(t, "mcp_management")
	app := fixture.namespace
	const manager = "mcp-settings@example.test"
	membershipCall(t, fixture.ctx, fixture.base, app, fixture.owner, http.MethodPut, "/members", memberBody(manager, ManagerRole)).want(t, 204)
	session := fixtureMCP(t, fixture, manager)
	status := func() applicationStatusView {
		return mcpDecode[applicationStatusView](t, mcpTool(t, fixture, session, "get_application_status", mcpArgs{"applicationId": app}))
	}
	const name, value = "region", " west <with> spaces 🎉 "
	vars := stateOf(t, fixture.backend).variables
	readValue := func(want string) {
		t.Helper()
		values, err := vars.readValues(fixture.ctx, app, []string{name})
		if err != nil || values[name] != want {
			t.Fatalf("stored %s differs from accepted input: %v", name, err)
		}
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "set_variable", mcpArgs{"applicationId": app, "name": name, "value": value}))
	readValue(value)
	list := mcpTool(t, fixture, session, "list_variables", mcpArgs{"applicationId": app})
	variables := mcpDecode[struct{ Variables []configuredVariable }](t, list).Variables
	if !slices.Equal(variables, []configuredVariable{{Name: name, Configured: true}}) || bytes.Contains(list.Structured, []byte(`"value"`)) {
		t.Fatal("variable listing diverged from the write-only contract")
	}
	boundary := strings.Repeat("x", variableEditBodyLimit-len(`{"name":"region","value":""}`))
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "set_variable", mcpArgs{"applicationId": app, "name": name, "value": boundary}))
	readValue(boundary)
	mcpExpectError(t, mcpTool(t, fixture, session, "set_variable", mcpArgs{"applicationId": app, "name": name, "value": boundary + "x"}), "65,536 bytes")
	malformed := json.RawMessage(`{"applicationId":"` + app + `","name":"region","value":"\ud800"}`)
	bad := mcpTool(t, fixture, session, "set_variable", malformed)
	if !bad.IsError {
		t.Fatal("malformed Unicode changed the variable")
	}
	readValue(boundary)
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "remove_variable", mcpArgs{"applicationId": app, "name": name}))
	readValue("")
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "set_requests_enabled", mcpArgs{"applicationId": app, "requestsEnabled": false}))
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "set_mission_timeout", mcpArgs{"applicationId": app, "override": "45s"}))
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "set_trace_policy", mcpArgs{"applicationId": app, "tracePersistencePolicy": "ALWAYS"}))
	pack := stageArchive(t, app, "loomspan: {}\n")
	staged := stageMCPPack(t, fixture, session, pack, validEngineReport)
	published := mcpDecode[publicationReceipt](t, publishMCPPack(t, fixture, session,
		mcpArgs{"applicationId": app, "selectedRevisionId": staged.RevisionID}, pack, reviewedPackReply{204, ""}))
	observed.Store(&restartObservation{published.TargetVersion, "mcp-settings-generation"})
	if disabled := status(); disabled.RequestsEnabled || disabled.ServingStatus != "requests_disabled" {
		t.Fatalf("MCP disable did not take effect in shared status: %+v", disabled)
	}
	invoke := fixture.request(fixture.ctx, app, "/invoke", `{"skill":"echo","input":{}}`)
	invoke.Header.Set("Authorization", fixture.issuer.bearer(t, manager))
	reviewedPublicationResponse(sendStage(http.DefaultClient, invoke)).want(t, 503, `"reason":"requests_disabled"`)
	if len(fixture.exchanges) != 0 {
		t.Fatal("the disabled REST invocation reached the engine")
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "set_requests_enabled", mcpArgs{"applicationId": app, "requestsEnabled": true}))
	if _, err := fixture.backend.RefreshEngine(fixture.ctx, EngineIdentity{PodUID: "stage-fixture", InstanceID: jvmOne}); err != nil {
		t.Fatal(err)
	}
	current := status()
	if !current.RequestsEnabled || current.MissionTimeout.Override == nil || *current.MissionTimeout.Override != "45s" ||
		current.MissionTimeout.Active == nil || *current.MissionTimeout.Active != "60s" || current.TracePersistence.Saved != "ALWAYS" ||
		current.TracePersistence.Active == nil || *current.TracePersistence.Active != "ONERROR" || current.LatestOperation == nil ||
		current.LatestOperation.RequestID != published.RequestID {
		t.Fatalf("settings projection = %+v", current)
	}
	mcpDecode[struct{}](t, mcpTool(t, fixture, session, "set_mission_timeout", mcpArgs{"applicationId": app, "override": nil}))
	cleared := status()
	if cleared.MissionTimeout.Override != nil || cleared.MissionTimeout.Effective == "45s" {
		t.Fatalf("cleared timeout did not inherit the installation default: %+v", cleared.MissionTimeout)
	}
	rest := membershipCall(t, fixture.ctx, fixture.base, app, fixture.issuer.bearer(t, manager), http.MethodGet, "/status", "")
	var restStatus applicationStatusView
	if rest.status != 200 || json.Unmarshal(rest.body, &restStatus) != nil || restStatus.MissionTimeout.Effective != cleared.MissionTimeout.Effective ||
		restStatus.TracePersistence.Saved != cleared.TracePersistence.Saved || restStatus.RequestsEnabled != cleared.RequestsEnabled {
		t.Fatal("Manager MCP and REST status disagree")
	}
	log := mcpTool(t, fixture, session, "get_operations_log", mcpArgs{"applicationId": app})
	if bytes.Contains(log.Structured, []byte(`"value"`)) || bytes.Contains(log.Structured, []byte("with")) || bytes.Contains(log.Structured, []byte(boundary)) {
		t.Fatal("operation log disclosed a variable value")
	}
	entries := mcpDecode[struct{ Entries []operationLogEntry }](t, log).Entries
	for _, action := range []string{"variable_set", "variable_remove", "requests_disabled", "requests_enabled", "push", "publish"} {
		if !slices.ContainsFunc(entries, func(entry operationLogEntry) bool { return entry.Action == action && entry.Actor == manager }) {
			t.Errorf("operations log missing %s by the admitted Manager", action)
		}
	}
}
