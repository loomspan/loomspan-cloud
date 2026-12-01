package cloudbackend

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestCloudMCPApplicationToolSchemasIntegration(t *testing.T) {
	issuer, backend := newRESTIssuer(t), New()
	state := routeRuntime(backend, issuer, &applicationSpy{})
	state.setPublicOrigin(fixtureCloudOrigin)
	claims := issuer.claims("manager@example.test")
	claims["aud"] = state.mcpResource
	server := httptest.NewServer(backend.servingHandler())
	t.Cleanup(server.Close)
	session := cloudMCPSession(t, server.URL, signREST(t, issuer.key, claims))
	tools, err := session.Tools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"create_application": "slug", "list_applications": "",
		"list_members": "applicationId", "set_member_role": "applicationId email role", "remove_member": "applicationId email",
		"list_skill_roles": "applicationId", "define_skill_role": "applicationId name", "delete_skill_role": "applicationId name",
		"list_skill_role_grants": "applicationId email", "grant_skill_role": "applicationId email name", "revoke_skill_role": "applicationId email name",
		"list_integrations": "applicationId", "create_integration": "applicationId name",
		"issue_integration_key": "applicationId integrationId", "revoke_integration_key": "applicationId integrationId keyId",
		"upload_pack": "applicationId zipBase64", "list_packs": "applicationId includeValidation?",
		"download_pack": "applicationId stagedRevisionId? publicationVersion?", "validate_pack": "applicationId stagedRevisionId",
		"promote_pack": "sourceApplicationId destinationApplicationId publicationVersion",
		"publish_pack": "applicationId selectedRevisionId currentStagedRevisionId?", "restart_application": "applicationId",
		"get_invocation_documentation": "applicationId",
		"get_operation_request":        "applicationId requestId", "get_latest_operation": "applicationId", "get_application_status": "applicationId",
		"list_variables": "applicationId", "set_variable": "applicationId name value", "remove_variable": "applicationId name",
		"set_mission_timeout": "applicationId override", "set_trace_policy": "applicationId tracePersistencePolicy",
		"set_requests_enabled": "applicationId requestsEnabled", "get_operations_log": "applicationId",
		"invoke_skill": "applicationId skill arguments files?", "get_execution_views": "applicationId",
		"list_invocations":    "applicationId cursor?",
		"set_execution_views": "applicationId executionViewsEnabled",
	}
	if len(tools) != len(want) {
		t.Fatalf("received %d tools, want %d", len(tools), len(want))
	}
	for _, tool := range tools {
		spec, exists := want[tool.Name]
		if !exists {
			t.Fatalf("unexpected Full Cloud tool %s", tool.Name)
		}
		var schema struct {
			Type       string `json:"type"`
			Properties map[string]struct {
				Type    json.RawMessage `json:"type"`
				Enum    []string        `json:"enum"`
				Default json.RawMessage `json:"default"`
			} `json:"properties"`
			Required             []string        `json:"required"`
			AdditionalProperties json.RawMessage `json:"additionalProperties"`
			OneOf                []struct {
				Required []string `json:"required"`
			} `json:"oneOf"`
		}
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		if schema.Type != "object" || string(schema.AdditionalProperties) != "false" || len(schema.Properties) != len(strings.Fields(spec)) {
			t.Fatalf("%s schema = %s", tool.Name, tool.InputSchema)
		}
		for _, field := range strings.Fields(spec) {
			key, optional := strings.CutSuffix(field, "?")
			wantType := `"string"`
			switch key {
			case "includeValidation", "requestsEnabled", "executionViewsEnabled":
				wantType = `"boolean"`
			case "arguments":
				wantType = `"object"`
			case "files":
				wantType = `"array"`
			case "override":
				wantType = `["string","null"]`
			}
			property := schema.Properties[key]
			if string(property.Type) != wantType || slices.Contains(schema.Required, key) == optional {
				t.Errorf("%s.%s type/required does not match %s", tool.Name, key, tool.InputSchema)
			}
		}
		switch tool.Name {
		case "list_packs":
			if string(schema.Properties["includeValidation"].Default) != "false" {
				t.Error("list_packs is missing the false validation default")
			}
		case "set_member_role":
			if !slices.Equal(schema.Properties["role"].Enum, []string{"Manager", "Caller"}) {
				t.Error("set_member_role has incorrect assignable roles")
			}
		case "set_trace_policy":
			if !slices.Equal(schema.Properties["tracePersistencePolicy"].Enum, []string{"NEVER", "ONERROR", "ALWAYS"}) {
				t.Error("set_trace_policy has incorrect values")
			}
		case "download_pack":
			if len(schema.OneOf) != 2 || !slices.Equal(schema.OneOf[0].Required, []string{"stagedRevisionId"}) || !slices.Equal(schema.OneOf[1].Required, []string{"publicationVersion"}) {
				t.Error("download_pack must advertise exactly one selector")
			}
		}
	}
	for _, tc := range []struct{ tool, input string }{
		{"download_pack", `{"applicationId":"fixture"}`},
		{"download_pack", `{"applicationId":"fixture","stagedRevisionId":"A","publicationVersion":"B"}`},
		{"download_pack", `{"applicationId":"fixture","stagedRevisionId":null}`},
		{"download_pack", `{"applicationId":"fixture","stagedRevisionId":""}`},
		{"set_mission_timeout", `{"applicationId":"fixture"}`},
		{"publish_pack", `{"applicationId":"fixture","selectedRevisionId":"A","currentStagedRevisionId":null}`},
	} {
		result, err := session.CallResult(t.Context(), tc.tool, json.RawMessage(tc.input))
		if err != nil || !result.IsError || !strings.Contains(result.Text, "validating") {
			t.Errorf("%s schema allowed %s: %+v %v", tc.tool, tc.input, result, err)
		}
	}
}
