package traceanalysis

import (
	"encoding/json"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/artifact"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/evidence"
)

// TraceContext carries the target scope, artifact handle, trace ID, and session
// ID on every reusable query result. Adapters map from these neutral types and
// may not recalculate authoritative facts.
type TraceContext struct {
	// Evidence identifies TARGET or IMPORTED ownership without exposing the
	// process-local imported owner ID.
	Evidence evidence.Reference
	// Handle is the opaque artifact handle the query was issued against.
	Handle artifact.Handle
	// TraceID is the stable trace identifier.
	TraceID string
	// SessionID is the stable session identifier.
	SessionID string
}

// TraceSummary is the top-level neutral summary of one processed trace. It
// carries identity, terminal outcome, root frame references, aggregate usage,
// counts, gaps, and uncertainties. Optional/unknown calculations are
// represented explicitly; zero is a recorded value, not an absence marker.
type TraceSummary struct {
	EntrySkill             string
	GenerationID           string
	EntryNamespace         string
	NamespaceGenerationIDs map[string]string

	Context            TraceContext
	Outcome            string
	TerminalFailureID  *string
	ConfiguredLimits   *ConfiguredLimits
	RecordCount        int64
	RecordCountsByType map[TraceRecordType]int64
	FrameCount         int
	PlanCount          int
	AttemptCount       int
	RetryCount         int
	ValidationCount    int
	FailureCount       int
	PayloadCount       int
	GapCount           int
	UncertaintyCount   int
	RootFrameIDs       []string
	AttributedUsage    Usage
	TerminalUsage      Usage
	UnattributedUsage  Usage
	UnframedAttributed Usage
	UsageComplete      bool
}

// FrameSummary is one frame's neutral hierarchy, timing, and usage result. It
// mirrors frameResult but adds the TraceContext and exposes optional durations
// through pointers so unknown is distinct from recorded zero.
type FrameSummary struct {
	Context       TraceContext
	FrameID       string
	ParentFrameID *string
	// ChildFrameIDs contains the immediate children in canonical frame-open
	// order so adapters can traverse the hierarchy without recalculating it.
	ChildFrameIDs        []string
	FrameType            string
	Route                string
	PlanID               *string
	TaskID               *string
	StepNumber           *int64
	ParallelGroup        *string
	EffectiveConcurrency *bool
	// OpenedTimestampMillis and ClosedTimestampMillis are the authoritative
	// record timestamps for the frame boundaries. ClosedTimestampMillis is nil
	// for an incomplete frame; adapters must not infer it from duration.
	OpenedTimestampMillis   int64
	ClosedTimestampMillis   *int64
	InclusiveDurationMillis *int64
	SelfDurationMillis      *int64
	DirectUsage             Usage
	DirectUsageComplete     bool
	DescendantUsage         Usage
	DescendantUsageComplete bool
	InclusiveUsage          Usage
	InclusiveUsageComplete  bool
	SkillNames              []string
	Outcome                 *string
	AttemptIDs              []string
	RetrySequenceIDs        []string
	ValidationStatuses      []string
	FailureIDs              []string
	GapKinds                []string
	UncertaintyKinds        []string
	DirectAttemptCount      int
	DirectRetryCount        int
	DirectValidationCount   int
	DirectFailureCount      int
	GapCount                int
	UncertaintyCount        int
}

// RecordSummary is one physical or logical record's neutral descriptor. It
// carries identity, type, frame/route/skill references, the raw byte address,
// and an optional inline payload. Representation reports whether the record is
// the logical envelope (chunked payload root) or a physical framework record.
type RecordSummary struct {
	ExecutingNamespace    string
	ExecutingGenerationID string
	Context               TraceContext
	Sequence              int64
	Type                  string
	FailureID             string
	ValidationStatus      string
	FrameID               string
	ParentFrameID         string
	FrameType             string
	Route                 string
	ThreadName            string
	TimestampMillis       int64
	// Representation is "logical" for chunked-payload envelopes and "physical"
	// for framework records (including individual chunk records).
	Representation string
	// IsChunk reports whether this is a PAYLOAD_CHUNK_APPENDED physical record.
	IsChunk bool
	// IsEnvelope reports whether this record is a chunked-payload envelope.
	IsEnvelope bool
	// PayloadID is the chunk payload identifier when this is an envelope or chunk.
	PayloadID string
	// Raw locates this record's bytes inside the raw NDJSON artifact.
	Raw RawAddress
	// InlinePayload is present only when the caller explicitly requested an
	// inline payload and the payload is at most maxInlinePayloadBytes.
	Content *ContentDescriptor
	Facts   RecordFacts
}

type ContentRole string

const (
	ContentRoleData          ContentRole = "DATA"
	ContentRoleReconstructed ContentRole = "RECONSTRUCTED"
	ContentRoleDiagnostic    ContentRole = "DIAGNOSTIC"
)

type ContentEncoding string

const (
	ContentEncodingUTF8   ContentEncoding = "UTF8"
	ContentEncodingBinary ContentEncoding = "BINARY"
)

type InlineOmissionReason string

const (
	InlineOmissionPerValue    InlineOmissionReason = "PER_VALUE_LIMIT"
	InlineOmissionAggregate   InlineOmissionReason = "AGGREGATE_LIMIT"
	InlineOmissionUnavailable InlineOmissionReason = "UNAVAILABLE"
	InlineOmissionIncomplete  InlineOmissionReason = "INCOMPLETE"
)

type ContentDescriptor struct {
	Role              ContentRole
	ContentType       string
	Encoding          ContentEncoding
	RetainedBytes     int64
	Available         bool
	Complete          bool
	InlineEligibility bool
	InlineOmission    InlineOmissionReason
	ContentRef        string
	InlineContent     []byte
}

// RecordFacts contains typed facts whose recorded identifiers belong to this
// canonical record. Arrays are always non-nil so absence remains explicit.
type RecordFacts struct {
	ResultForwarding *ResultForwarding
	ResultAssembly   *ResultAssembly
	PlanUpdate       *PlanUpdate
	Plan             *PlanReference
	Attempts         []AttemptSummary
	Retries          []RetrySummary
	Validations      []ValidationSummary
	Failures         []FailureSummary
	Payloads         []PayloadDescriptor
	SearchMatches    []SearchResult
}

// ResultForwarding is the producer's authoritative parent completion decision.
type ResultForwarding struct {
	SkillName      string `json:"skillName"`
	PlanID         string `json:"planId"`
	LinkedTaskID   string `json:"linkedTaskId"`
	CapabilityName string `json:"capabilityName"`
}

type PlanReference struct {
	PlanID         string `json:"planId"`
	CapabilityName string `json:"capabilityName"`
}

// PlanUpdate is a complete comparison of two accepted same-plan snapshots.
// A nil Changes denotes unavailable evidence; an empty non-nil list is success.
type PlanUpdate struct {
	PreviousSequence int64              `json:"previousSequence"`
	Availability     string             `json:"availability"`
	Changes          *[]PlanFieldChange `json:"changes,omitempty"`
}

type PlanFieldChange struct {
	TaskID string  `json:"taskId,omitempty"`
	Field  string  `json:"field"`
	Before *string `json:"before"`
	After  *string `json:"after"`
}

func (update *PlanUpdate) Limited() *PlanUpdate {
	return &PlanUpdate{PreviousSequence: update.PreviousSequence, Availability: "LIMIT_EXCEEDED"}
}

type PlanTaskSummary struct {
	StepNumber           int64    `json:"stepNumber"`
	TaskID               string   `json:"taskId"`
	Title                string   `json:"title"`
	Status               string   `json:"status"`
	CapabilityName       *string  `json:"capabilityName,omitempty"`
	Intent               *string  `json:"intent,omitempty"`
	DependsOn            []string `json:"dependsOn"`
	ExpectedOutputs      []string `json:"expectedOutputs"`
	ParallelGroup        *string  `json:"parallelGroup,omitempty"`
	Note                 *string  `json:"note,omitempty"`
	AssignedFrameID      *string  `json:"assignedFrameId,omitempty"`
	EffectiveConcurrency *bool    `json:"effectiveConcurrency,omitempty"`
	FailureIDs           []string `json:"failureIds"`
}

type PlanExecutionUnitSummary struct {
	Position             int64    `json:"position"`
	ParallelGroup        *string  `json:"parallelGroup,omitempty"`
	TaskIDs              []string `json:"taskIds"`
	EffectiveConcurrency *bool    `json:"effectiveConcurrency,omitempty"`
	ObservedOverlap      *bool    `json:"observedOverlap,omitempty"`
}

type PlanTransitionSummary struct {
	Sequence             int64    `json:"sequence"`
	Kind                 string   `json:"kind"`
	TaskIDs              []string `json:"taskIds"`
	ParallelGroup        *string  `json:"parallelGroup,omitempty"`
	EffectiveConcurrency *bool    `json:"effectiveConcurrency,omitempty"`
	Outcome              string   `json:"outcome,omitempty"`
}

type PlanSummary struct {
	Context          TraceContext               `json:"-"`
	PlanID           string                     `json:"planId"`
	CapabilityName   string                     `json:"capabilityName"`
	CreatedAt        string                     `json:"createdAt"`
	Status           string                     `json:"status"`
	CreationSequence int64                      `json:"creationSequence"`
	TraceRootFrameID string                     `json:"traceRootFrameId"`
	MissionFrameID   string                     `json:"missionFrameId"`
	PlanningFrameID  string                     `json:"planningFrameId"`
	AttemptID        string                     `json:"attemptId,omitempty"`
	RetrySequenceID  string                     `json:"retrySequenceId,omitempty"`
	Tasks            []PlanTaskSummary          `json:"tasks"`
	ExecutionUnits   []PlanExecutionUnitSummary `json:"executionUnits"`
	Transitions      []PlanTransitionSummary    `json:"transitions"`
}

// InlinePayload is a small reconstructed logical payload inlined into a record
// result. It is only present when explicitly requested and bounded by
// maxInlinePayloadBytes.
type InlinePayload struct {
	ContentType string
	// Bytes is the inlined payload content. For text/plain and application/json
	// it is the decoded UTF-8 content; for other content types it is the raw
	// reconstructed bytes.
	Bytes []byte
}

// AttemptSummary is one model attempt's neutral result.
type AttemptSummary struct {
	Context               TraceContext
	RetrySequenceID       string
	AttemptID             string
	AttemptNumber         int64
	AttemptReason         string
	ProviderAttemptNumber int64
	Outcome               string
	FailureClassification string
	FailureCategory       string
	RetryDecision         string
	RetryDelayMillis      int64
	RetryDelaySource      string
	HTTPStatus            int64
	ProviderErrorType     string
	ProviderErrorCode     string
	ContentRef            string
	Usage                 Usage
	UsageComplete         bool
}

// RetrySummary is one retry sequence's aggregated neutral result.
type RetrySummary struct {
	Context         TraceContext
	RetrySequenceID string
	Usage           Usage
	UsageComplete   bool
}

// ValidationSummary is one advisor validation cross-reference.
type ValidationSummary struct {
	Context         TraceContext
	Status          string
	RetrySequenceID string
	AttemptID       string
	AttemptNumber   int64
}

// FailureSummary is one ERROR_RECORDED failure fact.
type FailureSummary struct {
	Kind                      string
	Classification            string
	ExceptionMessage          json.RawMessage
	CausedByFailureID         string
	Context                   TraceContext
	FailureID                 string
	Terminal                  bool
	Sequence                  int64
	TimestampMillis           int64
	RecordType                string
	FrameID                   string
	Route                     string
	AttemptID                 string
	RetrySequenceID           string
	ValidationStatus          string
	ExceptionType             string
	ContextSummary            string
	Diagnostics               []DiagnosticDescriptor
	ProviderAttemptContentRef string
}

type FailureDiagnosticRequest struct {
	Handle    artifact.Handle
	FailureID string
	Ordinal   int
}
type FailureDiagnostic struct {
	Context    TraceContext
	FailureID  string
	Descriptor DiagnosticDescriptor
	Text       string
}

// UsageBreakdown is the component-wise usage breakdown for a trace or frame.
type UsageBreakdown struct {
	Context            TraceContext
	Attributed         Usage
	Unattributed       Usage
	UnframedAttributed Usage
	Terminal           Usage
}

// Gap records one structural gap (for example an open frame never closed).
type Gap struct {
	Context   TraceContext
	Kind      string
	FrameID   string
	AttemptID string
}

// Uncertainty records one explicit calculation uncertainty.
type Uncertainty struct {
	Context TraceContext
	Kind    string
	FrameID string
}

// PayloadDescriptor describes one reconstructed logical payload and locates it
// inside the payload store component.
type PayloadDescriptor struct {
	Context     TraceContext
	PayloadID   string
	ContentRef  string
	Sequence    int64
	ContentType string
	ChunkCount  int
	StoreOffset int64
	StoreLength int64
}

// RawRecordDescriptor locates one physical record's bytes inside the raw
// NDJSON artifact. It is the addressable form for raw-record ranges.
type RawRecordDescriptor struct {
	Context        TraceContext
	Sequence       int64
	RecordType     string
	Raw            RawAddress
	Representation string
}

// Page is a finite, continuable page of typed results. Items is always
// non-nil (possibly empty). NextCursor is empty when the page is the final
// one for this query.
type Page[T any] struct {
	Context    TraceContext
	Items      []T
	NextCursor string
	HasMore    bool
}

// SearchPage is the dedicated literal-search page. Descriptor maps belong only
// to search responses and are deliberately absent from ordinary generic pages.
type SearchPage struct {
	Context            TraceContext
	Items              []SearchResult
	NextCursor         string
	HasMore            bool
	SearchLimitations  []SearchLimitation
	ContentDescriptors []SearchContentDescriptor
}

// SearchLimitation explains a class of semantic content excluded from a
// literal search. The code is stable for adapters; the message is descriptive.
type SearchLimitation struct {
	Code    string
	Message string
}

// ByteRangeResult is a bounded byte range from a payload, raw record, or raw
// artifact. Encoding reports whether Content is UTF-8 text or base64-encoded
// arbitrary bytes. ActualStart/ActualEnd report the byte offsets actually
// returned (which may differ from the request for UTF-8 boundary alignment).
type ByteRangeResult struct {
	Context     TraceContext
	Source      RangeSource
	ActualStart int64
	ActualEnd   int64
	TotalLength int64
	ContentType string
	Encoding    RangeEncoding
	Content     []byte
	NextCursor  string
	HasMore     bool
}

// RangeSource identifies which artifact component a byte range was read from.
type RangeSource string

const (
	// RangeSourceContent is one selected semantic content value.
	RangeSourceContent RangeSource = "CONTENT"
	// RangeSourceRawRecord is a raw physical record range inside the raw
	// NDJSON artifact.
	RangeSourceRawRecord RangeSource = "RAW_RECORD"
	// RangeSourceRawArtifact is a raw artifact range spanning one or more
	// physical records.
	RangeSourceRawArtifact RangeSource = "RAW_ARTIFACT"
)

// RangeEncoding reports how a ByteRangeResult's Content is encoded.
type RangeEncoding string

const (
	// RangeEncodingText means Content is valid UTF-8 text.
	RangeEncodingText RangeEncoding = "TEXT"
	// RangeEncodingBase64 means Content is base64-encoded arbitrary bytes
	// that could not be represented as a complete UTF-8 slice.
	RangeEncodingBase64 RangeEncoding = "BASE64"
)

// SearchResult is one literal-text search match inside a record or payload.
type SearchResult struct {
	Context    TraceContext
	Sequence   int64
	RecordType string
	FrameID    string
	// MatchOffset is the byte offset of the match within the searched content.
	MatchOffset int64
	// MatchLength is the byte length of the matched literal.
	MatchLength int
	// SearchedField reports which field the match was found in.
	SearchedField string
	// ContentID identifies a page-local content descriptor for content matches.
	ContentID  string
	contentRef string
}

type SearchContentDescriptor struct {
	ContentID  string
	ContentRef string
}
