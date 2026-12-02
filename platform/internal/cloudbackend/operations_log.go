package cloudbackend

import (
	"encoding/json"
	"time"
)

type operationLogEntry struct {
	Actor            string            `json:"actor"`
	At               time.Time         `json:"at"`
	Action           string            `json:"action"`
	StagedRevisionID string            `json:"stagedRevisionId,omitempty"`
	RequestID        string            `json:"requestId,omitempty"`
	TargetVersion    string            `json:"targetVersion,omitempty"`
	Event            string            `json:"event,omitempty"`
	Status           publicationStatus `json:"status,omitempty"`
	Name             string            `json:"name,omitempty"`
	IntegrationID    string            `json:"integrationId,omitempty"`
	KeyID            string            `json:"keyId,omitempty"`
	Email            string            `json:"email,omitempty"`
	PreviousRole     *ApplicationRole  `json:"previousRole,omitempty"`
	NewRole          *ApplicationRole  `json:"newRole,omitempty"`
}

func (entry operationLogEntry) MarshalJSON() ([]byte, error) {
	type fields operationLogEntry
	switch entry.Action {
	case "member_added", "member_role_changed", "member_removed":
		return json.Marshal(struct {
			fields
			PreviousRole *ApplicationRole `json:"previousRole"`
			NewRole      *ApplicationRole `json:"newRole"`
		}{fields(entry), entry.PreviousRole, entry.NewRole})
	default:
		return json.Marshal(fields(entry))
	}
}
