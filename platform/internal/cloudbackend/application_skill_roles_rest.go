package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"unicode/utf8"
)

const applicationSkillRolesPath = createApplicationPath + "/{applicationId}/skill-roles"
const applicationSkillRoleGrantsPath = createApplicationPath + "/{applicationId}/skill-role-grants"

func (backend *Backend) listApplicationSkillRoles(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	roles, err := state.Applications.ListSkillRoles(request.Context(), caller, request.PathValue("applicationId"))
	if err != nil {
		writeSkillRoleError(writer, state, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		SkillRoles []string `json:"skillRoles"`
	}{roles})
}

func (backend *Backend) editApplicationSkillRole(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	namespace := request.PathValue("applicationId")
	var err error
	if request.Method == http.MethodDelete {
		err = state.Applications.DeleteSkillRole(request.Context(), caller, namespace, func() (string, error) {
			query, err := skillRoleQuery(request.URL.RawQuery, "name")
			return query.Get("name"), err
		})
	} else {
		err = state.Applications.DefineSkillRole(request.Context(), caller, namespace, func() (string, error) {
			var body struct {
				Name string `json:"name"`
			}
			err := readSkillRoleJSON(writer, request, &body)
			return body.Name, err
		})
	}
	if err != nil {
		writeSkillRoleError(writer, state, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (backend *Backend) listApplicationSkillRoleGrants(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	grants, err := state.Applications.ListSkillRoleGrants(request.Context(), caller, request.PathValue("applicationId"), func() (string, error) {
		query, err := skillRoleQuery(request.URL.RawQuery, "email")
		return query.Get("email"), err
	})
	if err != nil {
		writeSkillRoleError(writer, state, err)
		return
	}
	writeJSON(writer, http.StatusOK, grants)
}

func (backend *Backend) editApplicationSkillRoleGrant(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	namespace := request.PathValue("applicationId")
	var err error
	if request.Method == http.MethodDelete {
		err = state.Applications.RevokeSkillRole(request.Context(), caller, namespace, func() (skillRoleGrant, error) {
			query, err := skillRoleQuery(request.URL.RawQuery, "email", "name")
			return skillRoleGrant{Email: query.Get("email"), Name: query.Get("name")}, err
		})
	} else {
		err = state.Applications.GrantSkillRole(request.Context(), caller, namespace, func() (skillRoleGrant, error) {
			var body skillRoleGrant
			err := readSkillRoleJSON(writer, request, &body)
			return body, err
		})
	}
	if err != nil {
		writeSkillRoleError(writer, state, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func readSkillRoleJSON(writer http.ResponseWriter, request *http.Request, destination any) error {
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return invalidApplicationInput("Send the skill role change as application/json.")
	}
	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, createApplicationBodyLimit))
	if err != nil || !utf8.Valid(body) || json.Unmarshal(body, destination) != nil || !validJSONUnicodeEscapes(body) {
		return invalidApplicationInput("Send one JSON object with the skill role fields.")
	}
	return nil
}

func skillRoleQuery(raw string, keys ...string) (url.Values, error) {
	const invalid = invalidApplicationInput("Supply each required skill role query parameter exactly once.")
	query, err := url.ParseQuery(raw)
	if err != nil || len(query) != len(keys) {
		return nil, invalid
	}
	for _, key := range keys {
		if len(query[key]) != 1 {
			return nil, invalid
		}
	}
	return query, nil
}

func writeSkillRoleError(writer http.ResponseWriter, state *RuntimeState, err error) {
	switch {
	case errors.Is(err, errSkillRoleMemberNotFound):
		writeMessage(writer, http.StatusNotFound, "Application member not found.")
	case errors.Is(err, errSkillRoleNotFound):
		writeMessage(writer, http.StatusNotFound, "Application skill role not found.")
	case writeOperationError(writer, state.logger, err):
	default:
		state.logger.Warn("Cloud skill role operation unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not access application skill roles. Retry the request.")
	}
}
