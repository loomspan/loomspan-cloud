package live

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

const (
	maxSummaryCodePoints = 512
	maxActivityUTF8Bytes = 12 * 1024
)

type ActivityKind string

const (
	KindTraceStarted              ActivityKind = "TRACE_STARTED"
	KindFrameOpened               ActivityKind = "FRAME_OPENED"
	KindFrameClosed               ActivityKind = "FRAME_CLOSED"
	KindModelRequestSent          ActivityKind = "MODEL_REQUEST_SENT"
	KindModelResponseReceived     ActivityKind = "MODEL_RESPONSE_RECEIVED"
	KindModelAttemptFailed        ActivityKind = "MODEL_ATTEMPT_FAILED"
	KindPlanCreated               ActivityKind = "PLAN_CREATED"
	KindPlanUpdated               ActivityKind = "PLAN_UPDATED"
	KindPlanValidationFailed      ActivityKind = "PLAN_VALIDATION_FAILED"
	KindPlanRetryRequested        ActivityKind = "PLAN_RETRY_REQUESTED"
	KindToolCallStarted           ActivityKind = "TOOL_CALL_STARTED"
	KindToolCallCompleted         ActivityKind = "TOOL_CALL_COMPLETED"
	KindToolCallFailed            ActivityKind = "TOOL_CALL_FAILED"
	KindResultForwarded           ActivityKind = "RESULT_FORWARDED"
	KindResultAssembled           ActivityKind = "RESULT_ASSEMBLED"
	KindStepStarted               ActivityKind = "STEP_STARTED"
	KindStepActionRejected        ActivityKind = "STEP_ACTION_REJECTED"
	KindStepCompleted             ActivityKind = "STEP_COMPLETED"
	KindStepFailed                ActivityKind = "STEP_FAILED"
	KindErrorRecorded             ActivityKind = "ERROR_RECORDED"
	KindTraceCompleted            ActivityKind = "TRACE_COMPLETED"
	KindExecutionObservationEnded ActivityKind = "EXECUTION_OBSERVATION_ENDED"
)

var allKinds = map[ActivityKind]bool{
	KindTraceStarted: true, KindFrameOpened: true, KindFrameClosed: true,
	KindModelRequestSent: true, KindModelResponseReceived: true, KindModelAttemptFailed: true,
	KindPlanCreated: true, KindPlanUpdated: true, KindPlanValidationFailed: true,
	KindPlanRetryRequested: true, KindToolCallStarted: true, KindToolCallCompleted: true,
	KindResultForwarded: true, KindResultAssembled: true, KindToolCallFailed: true, KindStepStarted: true, KindStepActionRejected: true,
	KindStepCompleted: true, KindStepFailed: true, KindErrorRecorded: true, KindTraceCompleted: true,
	KindExecutionObservationEnded: true,
}

func IsValidKind(kind ActivityKind) bool {
	return allKinds[kind]
}

func KindLabels() map[ActivityKind]string {
	return map[ActivityKind]string{
		KindTraceStarted:              "Execution started",
		KindFrameOpened:               "Skill execution started",
		KindFrameClosed:               "Skill execution completed",
		KindModelRequestSent:          "Model request sent",
		KindModelResponseReceived:     "Model response received",
		KindModelAttemptFailed:        "Model attempt failed",
		KindPlanCreated:               "Plan created",
		KindPlanUpdated:               "Plan updated",
		KindPlanValidationFailed:      "Plan validation failed",
		KindPlanRetryRequested:        "Plan retry requested",
		KindToolCallStarted:           "Tool call started",
		KindToolCallCompleted:         "Tool call completed",
		KindToolCallFailed:            "Tool call failed",
		KindResultForwarded:           "Result forwarded",
		KindResultAssembled:           "Result assembled",
		KindStepStarted:               "Step started",
		KindStepActionRejected:        "Step action rejected",
		KindStepCompleted:             "Step completed",
		KindStepFailed:                "Step failed",
		KindErrorRecorded:             "Execution error recorded",
		KindTraceCompleted:            "Execution completed",
		KindExecutionObservationEnded: "Execution observation ended",
	}
}

type Handshake struct {
	InstanceID  string    `json:"instanceId"`
	ObservedAt  time.Time `json:"observedAt"`
	AfterCursor string    `json:"afterCursor"`
}

type Activity struct {
	InstanceID        string          `json:"instanceId"`
	Cursor            string          `json:"cursor"`
	SessionID         string          `json:"sessionId"`
	TraceID           string          `json:"traceId"`
	CanonicalSequence *int64          `json:"canonicalSequence,omitempty"`
	Timestamp         time.Time       `json:"timestamp"`
	Kind              ActivityKind    `json:"kind"`
	ExecutionStatus   string          `json:"executionStatus,omitempty"`
	FrameID           string          `json:"frameId,omitempty"`
	ParentFrameID     string          `json:"parentFrameId,omitempty"`
	FrameType         string          `json:"frameType,omitempty"`
	Route             string          `json:"route,omitempty"`
	Summary           string          `json:"summary"`
	Details           json.RawMessage `json:"details"`
}

func (a *Activity) Validate() error {
	if a.InstanceID == "" {
		return fmt.Errorf("instanceId must not be blank")
	}
	if a.Cursor == "" {
		return fmt.Errorf("cursor must not be blank")
	}
	cursor, err := strconv.ParseUint(a.Cursor, 10, 64)
	if err != nil || cursor == 0 {
		return fmt.Errorf("cursor must be a positive decimal integer")
	}
	if a.SessionID == "" {
		return fmt.Errorf("sessionId must not be blank")
	}
	if a.TraceID == "" {
		return fmt.Errorf("traceId must not be blank")
	}
	if a.CanonicalSequence != nil && *a.CanonicalSequence <= 0 {
		return fmt.Errorf("canonicalSequence must be positive when present")
	}
	if a.Timestamp.IsZero() {
		return fmt.Errorf("timestamp must not be zero")
	}
	if !IsValidKind(a.Kind) {
		return fmt.Errorf("unknown activity kind: %s", a.Kind)
	}
	if len([]rune(a.Summary)) > maxSummaryCodePoints {
		return fmt.Errorf("summary exceeds %d code points", maxSummaryCodePoints)
	}
	if len(a.Details) == 0 || !json.Valid(a.Details) {
		return fmt.Errorf("details must contain valid JSON")
	}
	if a.Kind == KindResultAssembled {
		var details map[string]json.RawMessage
		if json.Unmarshal(a.Details, &details) != nil {
			return fmt.Errorf("assembly details must be an object")
		}
		for _, field := range []string{"skillName", "owningMissionFrameId"} {
			var value string
			if json.Unmarshal(details[field], &value) != nil || value == "" {
				return fmt.Errorf("assembly %s must be a nonempty string preview", field)
			}
		}
		if string(details["modelContributionRequired"]) != "true" && string(details["modelContributionRequired"]) != "false" {
			return fmt.Errorf("assembly modelContributionRequired must be boolean")
		}
	}
	if a.Kind == KindResultForwarded {
		var details map[string]json.RawMessage
		if err := json.Unmarshal(a.Details, &details); err != nil {
			return fmt.Errorf("forwarding details must be an object")
		}
		for _, field := range []string{"skillName", "planId", "linkedTaskId", "capabilityName"} {
			var value string
			// Live details are bounded text previews, unlike full canonical facts.
			// Truncating a valid identity can leave only its whitespace prefix.
			if err := json.Unmarshal(details[field], &value); err != nil || value == "" {
				return fmt.Errorf("forwarding %s must be a nonempty string preview", field)
			}
		}
	}
	return nil
}

func (a *Activity) EncodedSize() int {
	data, err := json.Marshal(a)
	if err != nil {
		return 0
	}
	return len(data)
}

type ResetCause string

const (
	ResetTargetScopeChanged  ResetCause = "target_scope_changed"
	ResetInstanceChanged     ResetCause = "instance_changed"
	ResetUpstreamStaleCursor ResetCause = "upstream_stale_cursor"
	ResetShutdown            ResetCause = "shutdown"
)

type ResetFact struct {
	Cause     ResetCause `json:"cause"`
	Timestamp time.Time  `json:"timestamp"`
	Cursor    string     `json:"cursor,omitempty"`
}

type Continuity struct {
	IntervalID    string        `json:"intervalId"`
	TargetScopeID string        `json:"targetScopeId"`
	InstanceID    string        `json:"instanceId"`
	FirstCursor   string        `json:"firstCursor,omitempty"`
	LastCursor    string        `json:"lastCursor,omitempty"`
	ObservedAt    time.Time     `json:"observedAt,omitempty"`
	Reset         *ResetFact    `json:"reset,omitempty"`
	Gaps          []UpstreamGap `json:"gaps,omitempty"`
}

type UpstreamGap struct {
	AfterCursor   string     `json:"afterCursor"`
	UnavailableAt time.Time  `json:"unavailableAt"`
	ResumedAt     *time.Time `json:"resumedAt,omitempty"`
}

type ConnectionFact struct {
	Connected bool         `json:"connected"`
	Reason    string       `json:"reason,omitempty"`
	At        time.Time    `json:"at,omitempty"`
	Gap       *UpstreamGap `json:"gap,omitempty"`
}

type RecentRequest struct {
	Cursor    string `json:"cursor,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

type CursorRange struct {
	FirstCursor string `json:"firstCursor"`
	LastCursor  string `json:"lastCursor"`
}

type Coverage struct {
	GlobalEvictedThroughCursor  string       `json:"globalEvictedThroughCursor,omitempty"`
	SessionStartCursor          string       `json:"sessionStartCursor,omitempty"`
	SessionEvictedThroughCursor string       `json:"sessionEvictedThroughCursor,omitempty"`
	SessionRetainedCursorRange  *CursorRange `json:"sessionRetainedCursorRange,omitempty"`
}

type RecentResponse struct {
	ObservedAt   time.Time   `json:"observedAt"`
	Items        []Activity  `json:"items"`
	HasMore      bool        `json:"hasMore"`
	NextCursor   string      `json:"nextCursor"`
	Continuity   *Continuity `json:"continuity,omitempty"`
	Coverage     Coverage    `json:"coverage"`
	ResumeCursor string      `json:"resumeCursor,omitempty"`
}
