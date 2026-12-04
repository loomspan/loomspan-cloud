package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
)

type cloudApplicationInput struct {
	ApplicationID string `json:"applicationId"`
}

type cloudNamedInput struct {
	cloudApplicationInput
	Name string `json:"name"`
}

type cloudMemberInput struct {
	cloudApplicationInput
	Email string `json:"email"`
}

type cloudMemberRoleInput struct {
	cloudMemberInput
	Role ApplicationRole `json:"role"`
}

type cloudSkillGrantInput struct {
	cloudMemberInput
	Name string `json:"name"`
}

type cloudIntegrationInput struct {
	cloudApplicationInput
	IntegrationID string `json:"integrationId"`
}

type cloudIntegrationKeyInput struct {
	cloudIntegrationInput
	KeyID string `json:"keyId"`
}

type cloudCreateInput struct {
	Slug string `json:"slug"`
}

type cloudRequestInput struct {
	cloudApplicationInput
	RequestID string `json:"requestId"`
}

type cloudVariableInput struct {
	cloudNamedInput
	Value string `json:"value"`
}

type cloudMissionTimeoutInput struct {
	cloudApplicationInput
	Override *string `json:"override"`
}

type cloudTracePolicyInput struct {
	cloudApplicationInput
	TracePersistencePolicy string `json:"tracePersistencePolicy"`
}

type cloudRequestsEnabledInput struct {
	cloudApplicationInput
	RequestsEnabled bool `json:"requestsEnabled"`
}

func cloudInputSchema[T any]() *jsonschema.Schema {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	return schema
}

func (backend *Backend) addApplicationMCPTools(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{Name: "create_application", Description: "Create an application or retrieve the application already owned at this slug."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudCreateInput) (any, error) {
			app, existing, err := call.state.Applications.CreateApplication(ctx, call.caller, input.Slug)
			if errors.Is(err, errApplicationDeleting) {
				const message = "Application is deleting and its slug is reserved."
				return nil, mcpadapter.CloudToolError{Message: message, Data: map[string]any{
					"applicationId": app.Namespace, "state": app.State, "message": message,
				}}
			}
			return map[string]any{"applicationId": app.Namespace, "namespace": app.Namespace, "existing": existing}, err
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "delete_application",
		Description: "Permanently delete an owned application and its packs, traces and history. Returns Deleting once accepted for background cleanup."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			app, err := call.state.DeleteApplication(ctx, call.caller, input.ApplicationID)
			if err != nil {
				return nil, err
			}
			return acceptedApplicationDeletion(app), nil
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "list_applications", Description: "List applications accessible to the signed-in user.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, _ struct{}) (any, error) {
			apps, err := call.state.Applications.ListApplications(ctx, call.caller)
			return applicationDiscoveryResult{apps}, err
		})
	addAccessMCPTools(server)
	backend.addSettingsMCPTools(server)
}

func addAccessMCPTools(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{Name: "list_members", Description: "List the members of an owned application.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			members, err := call.state.Applications.ListMembers(ctx, call.caller, input.ApplicationID)
			return map[string]any{"members": members}, err
		})
	memberRole := cloudInputSchema[cloudMemberRoleInput]()
	memberRole.Properties["role"].Enum = []any{string(ManagerRole), string(CallerRole)}
	addCloudTool(server, mcpadapter.CloudTool{Name: "set_member_role", Description: "Grant or change Manager or Caller access.", InputSchema: memberRole},
		func(ctx context.Context, call cloudMCPAdmission, input cloudMemberRoleInput) (any, error) {
			return struct{}{}, call.state.Applications.SetMemberRole(ctx, call.caller, input.ApplicationID,
				mcpTextInput(ctx, applicationMember{Email: input.Email, Role: input.Role}))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "remove_member", Description: "Remove a member and their skill role grants."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudMemberInput) (any, error) {
			return struct{}{}, call.state.Applications.RemoveMember(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.Email))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "list_skill_roles", Description: "List the roles defined for an owned application's skills.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			roles, err := call.state.Applications.ListSkillRoles(ctx, call.caller, input.ApplicationID)
			return map[string]any{"skillRoles": roles}, err
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "define_skill_role", Description: "Define a skill role for an owned application."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudNamedInput) (any, error) {
			return struct{}{}, call.state.Applications.DefineSkillRole(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.Name))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "delete_skill_role", Description: "Delete a skill role and its grants."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudNamedInput) (any, error) {
			return struct{}{}, call.state.Applications.DeleteSkillRole(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.Name))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "list_skill_role_grants", Description: "List one member's skill role grants.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudMemberInput) (any, error) {
			return call.state.Applications.ListSkillRoleGrants(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.Email))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "grant_skill_role", Description: "Grant a skill role to an application member."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudSkillGrantInput) (any, error) {
			return struct{}{}, call.state.Applications.GrantSkillRole(ctx, call.caller, input.ApplicationID,
				mcpTextInput(ctx, skillRoleGrant{Email: input.Email, Name: input.Name}))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "revoke_skill_role", Description: "Revoke a skill role from an application member."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudSkillGrantInput) (any, error) {
			return struct{}{}, call.state.Applications.RevokeSkillRole(ctx, call.caller, input.ApplicationID,
				mcpTextInput(ctx, skillRoleGrant{Email: input.Email, Name: input.Name}))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "list_integrations", Description: "List named integrations and their active key metadata.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			integrations, err := call.state.Applications.ListIntegrations(ctx, call.caller, input.ApplicationID)
			return map[string]any{"integrations": integrations}, err
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "create_integration", Description: "Create a named integration for an owned application."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudNamedInput) (any, error) {
			return call.state.Applications.CreateIntegration(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.Name))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "issue_integration_key", Description: "Issue an integration key and return its secret once."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudIntegrationInput) (any, error) {
			return call.state.Applications.IssueIntegrationKey(ctx, call.caller, input.ApplicationID, input.IntegrationID)
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "revoke_integration_key", Description: "Revoke a selected integration key."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudIntegrationKeyInput) (any, error) {
			return struct{}{}, call.state.Applications.RevokeIntegrationKey(ctx, call.caller, input.ApplicationID, input.IntegrationID, input.KeyID)
		})
}

func (backend *Backend) addSettingsMCPTools(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{Name: "get_application_status", Description: "Read serving status and saved and observed settings.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			return backend.ApplicationStatus(ctx, call.state, call.caller, input.ApplicationID)
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "get_application_quotas", Description: "Read the application's storage usage and effective limits.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			quotas, err := call.state.ApplicationQuotas(ctx, call.caller, input.ApplicationID)
			if errors.Is(err, errApplicationQuotasUnavailable) {
				return nil, mcpadapter.CloudToolError{Message: applicationQuotasUnavailableMessage, Data: applicationQuotasProblem()}
			}
			return quotas, err
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "get_latest_operation", Description: "Read the latest Publish or Restart receipt.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			return call.state.LatestOperation(ctx, call.caller, input.ApplicationID)
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "get_operation_request", Description: "Look up a durable Publish or Restart receipt by request ID.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudRequestInput) (any, error) {
			value, err := call.state.PublicationRequest(ctx, call.caller, input.ApplicationID, input.RequestID)
			return value, mcpMissing(err, "Publication request not found.")
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "list_variables", Description: "List saved variable names and configuration status.", ReadOnly: true},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			variables, err := call.state.ListApplicationVariables(ctx, call.caller, input.ApplicationID)
			return map[string]any{"variables": variables}, err
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "set_variable", Description: "Save a write-only application variable value."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudVariableInput) (any, error) {
			return struct{}{}, call.state.SetApplicationVariable(ctx, call.caller, input.ApplicationID, func() (variableEdit, error) {
				edit, err := mcpTextInput(ctx, variableEdit{name: input.Name, value: input.Value})()
				if err != nil {
					return variableEdit{}, err
				}
				body, err := json.Marshal(struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				}{input.Name, input.Value})
				if err != nil {
					return variableEdit{}, err
				}
				if len(body) > variableEditBodyLimit {
					return variableEdit{}, restInputError{http.StatusRequestEntityTooLarge, "The variable edit body must be at most 65,536 bytes."}
				}
				return edit, nil
			})
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "remove_variable", Description: "Remove a saved application variable value."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudNamedInput) (any, error) {
			return struct{}{}, call.state.RemoveApplicationVariable(ctx, call.caller, input.ApplicationID, mcpTextInput(ctx, input.Name))
		})
	missionTimeout := cloudInputSchema[cloudMissionTimeoutInput]()
	missionTimeout.Properties["override"] = &jsonschema.Schema{Types: []string{"string", "null"}}
	addCloudTool(server, mcpadapter.CloudTool{Name: "set_mission_timeout", Description: "Save a mission timeout duration or send null to inherit the default.", InputSchema: missionTimeout},
		func(ctx context.Context, call cloudMCPAdmission, input cloudMissionTimeoutInput) (any, error) {
			return struct{}{}, call.state.SetApplicationMissionTimeout(ctx, call.caller, input.ApplicationID, inputValue(input.Override))
		})
	tracePolicy := cloudInputSchema[cloudTracePolicyInput]()
	tracePolicy.Properties["tracePersistencePolicy"].Enum = []any{"NEVER", "ONERROR", "ALWAYS"}
	addCloudTool(server, mcpadapter.CloudTool{Name: "set_trace_policy", Description: "Save the application's trace persistence policy.", InputSchema: tracePolicy},
		func(ctx context.Context, call cloudMCPAdmission, input cloudTracePolicyInput) (any, error) {
			return struct{}{}, call.state.SetApplicationTracePolicy(ctx, call.caller, input.ApplicationID, inputValue(input.TracePersistencePolicy))
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "set_requests_enabled", Description: "Enable or disable new requests to an application."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudRequestsEnabledInput) (any, error) {
			return struct{}{}, call.state.SetApplicationRequests(ctx, call.caller, input.ApplicationID, inputValue(input.RequestsEnabled))
		})
	addOperationsHistoryMCPTool(server)
}

func mcpTextInput[T any](ctx context.Context, value T) operationInput[T] {
	return func() (T, error) {
		raw := mcpadapter.CloudArguments(ctx)
		if !utf8.Valid(raw) || !json.Valid(raw) || !validJSONUnicodeEscapes(raw) {
			var zero T
			return zero, invalidApplicationInput("Send valid Unicode in the tool arguments.")
		}
		return value, nil
	}
}

func mcpMissing(err error, message string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return mcpadapter.CloudToolError{Message: message}
	}
	return err
}

func cloudMCPError(state *RuntimeState, tool string, err error) error {
	var outcome mcpadapter.CloudToolError
	var invalid invalidApplicationInput
	var input restInputError
	var slug slugError
	switch {
	case errors.As(err, &outcome), errors.As(err, &invalid), errors.As(err, &input), errors.As(err, &slug):
		return err
	case errors.Is(err, ErrApplicationNotFound):
		return errors.New("Application not found.")
	case errors.Is(err, ErrApplicationForbidden):
		return errors.New("You do not have permission for this application operation.")
	case errors.Is(err, ErrApplicationAccess):
		state.logger.Warn("Cloud application access lookup failed", "reason", databaseReason(err))
		return errors.New("Could not verify access to the application. Retry the request.")
	case errors.Is(err, errApplicationDeleting):
		return mcpadapter.CloudToolError{Message: "Application is deleting.", Data: map[string]any{
			"reason": ApplicationDeleting, "message": "Application is deleting.",
		}}
	case errors.Is(err, errApplicationDeletionBusy):
		return errApplicationDeletionBusy
	case errors.Is(err, errApplicationDeletionUnavailable):
		state.logger.Warn("Cloud application deletion admission unavailable", "reason", databaseReason(err))
		return errApplicationDeletionUnavailable
	case errors.Is(err, errSkillRoleMemberNotFound):
		return errors.New("Application member not found.")
	case errors.Is(err, errSkillRoleNotFound):
		return errors.New("Application skill role not found.")
	case errors.Is(err, errIntegrationNotFound):
		return errors.New("Application integration not found.")
	case errors.Is(err, errIntegrationKeyNotFound):
		return errors.New("Application integration key not found.")
	case errors.Is(err, errIntegrationKeyLimit):
		return errors.New("This integration has two active keys. Revoke one before issuing another.")
	case errors.Is(err, errInvalidVariableName), errors.Is(err, errInvalidVariableValue),
		errors.Is(err, errInvalidMissionTimeout), errors.Is(err, errInvalidTracePolicy):
		return err
	default:
		state.logger.Warn("Cloud MCP operation unavailable", "tool", tool, "reason", databaseReason(err))
		return errors.New("Could not complete the application operation. Retry the request.")
	}
}
