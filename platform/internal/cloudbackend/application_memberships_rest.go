package cloudbackend

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
)

const applicationMembersPath = createApplicationPath + "/{applicationId}/members"

func (backend *Backend) listApplications(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	apps, err := state.Applications.ListApplications(request.Context(), caller)
	if err != nil {
		writeApplicationError(writer, state.logger, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Applications []applicationDiscovery `json:"applications"`
	}{apps})
}

func (backend *Backend) listApplicationMembers(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	members, err := state.Applications.ListMembers(request.Context(), caller, request.PathValue("applicationId"))
	if err != nil {
		writeMembershipError(writer, state, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Members []applicationMember `json:"members"`
	}{members})
}

func (backend *Backend) setApplicationMember(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.Applications.SetMemberRole(request.Context(), caller, request.PathValue("applicationId"), func() (applicationMember, error) {
		var member applicationMember
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" {
			return member, invalidApplicationInput("Send the member role as application/json.")
		}
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, createApplicationBodyLimit))
		if err := decoder.Decode(&member); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
			return member, errInvalidMember
		}
		return member, nil
	})
	if err != nil {
		writeMembershipError(writer, state, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (backend *Backend) removeApplicationMember(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	err := state.Applications.RemoveMember(request.Context(), caller, request.PathValue("applicationId"), func() (string, error) {
		query, err := url.ParseQuery(request.URL.RawQuery)
		if err != nil || len(query) != 1 || len(query["email"]) != 1 {
			return "", invalidApplicationInput("Supply exactly one URL-encoded email query parameter.")
		}
		return query.Get("email"), nil
	})
	if err != nil {
		writeMembershipError(writer, state, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func writeMembershipError(writer http.ResponseWriter, state *RuntimeState, err error) {
	if !writeOperationError(writer, state.logger, err) {
		state.logger.Warn("Cloud membership operation unavailable", "reason", databaseReason(err))
		writeMessage(writer, http.StatusServiceUnavailable, "Could not access application memberships. Retry the request.")
	}
}
