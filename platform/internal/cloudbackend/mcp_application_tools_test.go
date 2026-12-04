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
		"create_application": "slug", "list_applications": "", "delete_application": "applicationId",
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
		"get_application_quotas": "applicationId",
		"list_variables":         "applicationId", "set_variable": "applicationId name value", "remove_variable": "applicationId name",
		"set_mission_timeout": "applicationId override", "set_trace_policy": "applicationId tracePersistencePolicy",
		"set_requests_enabled": "applicationId requestsEnabled",
		"get_operations_log":   "applicationId from? to? cursor? actor? action? requestId? status?",
		"invoke_skill":         "applicationId skill arguments files?", "get_execution_views": "applicationId",
		"list_invocations":                "applicationId from? to? cursor? skill? caller? interface? routingDecision?",
		"set_execution_views":             "applicationId executionViewsEnabled",
		"import_trace":                    "applicationId mode traceBase64 traceId? recordedNamespace? overwrite?",
		"delete_saved_upload":             "applicationId source uploadId",
		"LOOMSPAN_list_traces":            "applicationId sources sessionId? pageSize? continuation?",
		"LOOMSPAN_get_trace":              "applicationId source uploadId? traceId?",
		"LOOMSPAN_query_trace_plans":      "applicationId source uploadId? traceId? planId? pageSize? continuation?",
		"LOOMSPAN_query_trace_frames":     "applicationId source uploadId? traceId? filter? order? projection? pageSize? continuation?",
		"LOOMSPAN_query_trace_records":    "applicationId source uploadId? traceId? filter? representation? inlineContent? pageSize? continuation?",
		"LOOMSPAN_read_trace_content":     "applicationId source uploadId? traceId? contentRef start? continuation? maxBytes?",
		"LOOMSPAN_read_trace_artifact":    "applicationId source uploadId? traceId? start? continuation? maxBytes?",
		"LOOMSPAN_list_executions":        "applicationId pageSize? continuation?",
		"LOOMSPAN_get_execution":          "applicationId sessionId",
		"LOOMSPAN_get_execution_activity": "applicationId sessionId pageSize continuation?",
	}
	if len(tools) != len(want) {
		t.Fatalf("received %d tools, want %d", len(tools), len(want))
	}
	for _, tool := range tools {
		spec, exists := want[tool.Name]
		if !exists {
			t.Fatalf("unexpected or duplicate Full Cloud tool %s", tool.Name)
		}
		delete(want, tool.Name)
		type schemaProperty struct {
			Type      json.RawMessage `json:"type"`
			Enum      []string        `json:"enum"`
			Default   json.RawMessage `json:"default"`
			MinLength *int            `json:"minLength"`
			Items     *struct {
				Type                 string                    `json:"type"`
				Properties           map[string]schemaProperty `json:"properties"`
				Required             []string                  `json:"required"`
				AdditionalProperties json.RawMessage           `json:"additionalProperties"`
			} `json:"items"`
		}
		var schema struct {
			Type                 string                    `json:"type"`
			Properties           map[string]schemaProperty `json:"properties"`
			Required             []string                  `json:"required"`
			AdditionalProperties json.RawMessage           `json:"additionalProperties"`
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
		requiredCount := 0
		for _, field := range strings.Fields(spec) {
			key, optional := strings.CutSuffix(field, "?")
			if !optional {
				requiredCount++
			}
			wantType := `"string"`
			switch key {
			case "includeValidation", "requestsEnabled", "executionViewsEnabled", "overwrite", "inlineContent":
				wantType = `"boolean"`
			case "arguments", "filter":
				wantType = `"object"`
			case "files", "sources", "outcomes":
				wantType = `"array"`
			case "pageSize", "start", "maxBytes":
				wantType = `"integer"`
			case "override":
				wantType = `["string","null"]`
			}
			property := schema.Properties[key]
			if string(property.Type) != wantType || slices.Contains(schema.Required, key) == optional {
				t.Errorf("%s.%s type/required does not match %s", tool.Name, key, tool.InputSchema)
			}
		}
		if len(schema.Required) != requiredCount {
			t.Errorf("%s required field list does not match %s", tool.Name, tool.InputSchema)
		}
		switch tool.Name {
		case "delete_application":
			if tool.Annotations != nil && tool.Annotations.ReadOnlyHint {
				t.Error("delete_application advertised read-only access")
			}
		case "get_application_quotas":
			if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Error("get_application_quotas must advertise read-only access")
			}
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
			for _, field := range []string{"stagedRevisionId", "publicationVersion"} {
				if length := schema.Properties[field].MinLength; length == nil || *length != 1 {
					t.Errorf("download_pack must advertise a nonempty %s", field)
				}
			}
		case "publish_pack":
			for _, field := range []string{"selectedRevisionId", "currentStagedRevisionId"} {
				if length := schema.Properties[field].MinLength; length == nil || *length != 1 {
					t.Errorf("publish_pack must advertise a nonempty %s when supplied", field)
				}
			}
		case "invoke_skill":
			items := schema.Properties["files"].Items
			fields := []string{"filename", "contentType", "dataBase64", "path"}
			if items == nil || items.Type != "object" || len(items.Properties) != len(fields) || len(items.Required) != len(fields) ||
				string(items.AdditionalProperties) != "false" {
				t.Fatalf("invoke_skill file element schema differs: %s", tool.InputSchema)
			}
			for _, field := range fields {
				if string(items.Properties[field].Type) != `"string"` || !slices.Contains(items.Required, field) {
					t.Errorf("invoke_skill files must require string %s", field)
				}
			}
		}
	}
	for _, tc := range []struct{ tool, input string }{
		{"delete_application", `{}`},
		{"delete_application", `{"applicationId":7}`},
		{"delete_application", `{"applicationId":"fixture","confirm":true}`},
		{"download_pack", `{"applicationId":"fixture"}`},
		{"download_pack", `{"applicationId":"fixture","stagedRevisionId":"A","publicationVersion":"B"}`},
		{"download_pack", `{"applicationId":"fixture","stagedRevisionId":null}`},
		{"download_pack", `{"applicationId":"fixture","stagedRevisionId":""}`},
		{"set_mission_timeout", `{"applicationId":"fixture"}`},
		{"publish_pack", `{"applicationId":"fixture","selectedRevisionId":"A","currentStagedRevisionId":null}`},
		{"publish_pack", `{"applicationId":"fixture","selectedRevisionId":"A","currentStagedRevisionId":""}`},
		{"promote_pack", `{"sourceApplicationId":"fixture","publicationVersion":"A"}`},
		{"invoke_skill", `{"applicationId":"fixture","skill":"model","arguments":[]}`},
		{"invoke_skill", `{"applicationId":"fixture","skill":"model","arguments":{},"files":[{"filename":"file.txt","contentType":"text/plain","path":"/a"}]}`},
		{"LOOMSPAN_get_trace", `{"applicationId":"fixture","source":"RETAINED_RUN","uploadId":"u"}`},
		{"LOOMSPAN_list_traces", `{"applicationId":"fixture","sources":["RETAINED_RUN","SAVED_UPLOAD"]}`},
	} {
		result, err := session.CallResult(t.Context(), tc.tool, json.RawMessage(tc.input))
		if err != nil || !result.IsError || !strings.Contains(result.Text, "validating") {
			t.Errorf("%s schema allowed %s: %+v %v", tc.tool, tc.input, result, err)
		}
	}
}
