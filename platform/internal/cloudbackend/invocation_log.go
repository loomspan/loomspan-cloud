package cloudbackend

import (
	"encoding/json"
	"time"
)

const (
	invocationEngineSelected         = "Engine selected"
	invocationRejectedBeforeDispatch = "Rejected before dispatch"
)

type invocationInterface string

const (
	invocationREST invocationInterface = "REST"
	invocationMCP  invocationInterface = "MCP"
)

type invocationArrival struct {
	at     time.Time
	source invocationInterface
}

type invocationLogFile struct {
	Path        string `json:"path"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	ByteCount   int    `json:"byteCount"`
}

type invocationLogEntry struct {
	At              time.Time           `json:"at"`
	Skill           string              `json:"skill"`
	Arguments       json.RawMessage     `json:"arguments"`
	Files           []invocationLogFile `json:"files"`
	RoutingDecision string              `json:"routingDecision"`
	Interface       invocationInterface `json:"interface"`
	Email           string              `json:"email,omitempty"`
	IntegrationID   string              `json:"integrationId,omitempty"`
	EndUserID       string              `json:"endUserId,omitempty"`
}

type invocationHistoryPage = historyPage[invocationLogEntry]
