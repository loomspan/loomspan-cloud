package traceanalysis

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/consolecore"
)

// failureGraph tracks ERROR_RECORDED failure facts and validates terminal
// failure linkage. Failure identity uses only explicit failureId and
// terminalFailureId.
type failureGraph struct {
	failures map[string]failureResult // failureId -> directly recorded fact
	order    []string                 // failureId in first-seen order
}

// newFailureGraph creates an empty failure graph.
func newFailureGraph() *failureGraph {
	return &failureGraph{failures: map[string]failureResult{}}
}

// onErrorRecord processes an ERROR_RECORDED record. It records the failureId
// and rejects records without the canonical failure identity. The terminal
// linkage check resolves the completion's terminalFailureId against recorded
// failures.
func (g *failureGraph) onErrorRecord(rec *Record) *consolecore.Error {
	failureID := rec.metadataStringOrEmpty("failureId")
	if failureID == "" || !contentReferenceIdentifierFits(failureID) {
		return invalidityError(CategoryUnsupportedValue, rec.TraceID)
	}
	fact := failureResult{FailureID: failureID, Sequence: rec.Sequence,
		TimestampMillis: rec.TimestampMillis, RecordType: string(rec.Type), FrameID: rec.FrameID,
		Route: rec.Route, AttemptID: rec.metadataStringOrEmpty("attemptId"),
		RetrySequenceID:  rec.metadataStringOrEmpty("retrySequenceId"),
		ValidationStatus: rec.metadataStringOrEmpty("status"), PayloadID: rec.PayloadID, data: rec.Data}
	if _, dup := g.failures[failureID]; dup {
		return invalidityError(CategoryInvalidTerminalFailure, rec.TraceID)
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(rec.Metadata, &metadata); err != nil {
		return invalidityError(CategoryUnsupportedValue, rec.TraceID)
	}
	if raw, present := metadata["causedByFailureId"]; present {
		var causeID string
		if err := json.Unmarshal(raw, &causeID); err != nil || causeID == "" || causeID == failureID {
			return invalidityError(CategoryUnsupportedValue, rec.TraceID)
		}
		if _, exists := g.failures[causeID]; !exists {
			return invalidityError(CategoryUnsupportedValue, rec.TraceID)
		}
		fact.CausedByFailureID = causeID
	}
	g.failures[failureID] = fact
	g.order = append(g.order, failureID)
	return nil
}

type diagnosticValue struct {
	Kind              string  `json:"kind"`
	ContentType       string  `json:"contentType"`
	Text              *string `json:"text"`
	Truncated         *bool   `json:"truncated"`
	CaptureLimitBytes int     `json:"captureLimitBytes"`
}
type failureData struct {
	ExceptionType string            `json:"exceptionType"`
	Message       string            `json:"message"`
	Diagnostics   []diagnosticValue `json:"diagnostics"`
}

func (g *failureGraph) validateDiagnostics(assembler *payloadAssembler, traceID string) *consolecore.Error {
	for _, id := range g.order {
		fact := g.failures[id]
		raw := fact.data
		if fact.PayloadID != "" {
			raw = assembler.logicalPayload(fact.PayloadID)
		}
		fields, ok := decodeUniqueObject(raw)
		if !ok {
			return invalidityError(CategoryUnsupportedValue, traceID)
		}
		if err := json.Unmarshal(fields["classification"], &fact.Classification); err != nil ||
			(fact.Classification != "RECOVERABLE" && fact.Classification != "TERMINAL") {
			return invalidityError(CategoryUnsupportedValue, traceID)
		}
		// Decode for validation only. Keeping the original JSON value preserves
		// escaped Java UTF-16 code units that Go strings cannot round-trip.
		fact.ExceptionMessage = fields["exceptionMessage"]
		var message *string
		if err := json.Unmarshal(fact.ExceptionMessage, &message); err != nil ||
			(fact.Classification == "RECOVERABLE" && (message == nil || javaBlankMessage(*message))) {
			return invalidityError(CategoryUnsupportedValue, traceID)
		}
		if rawKind, present := fields["kind"]; present {
			if err := json.Unmarshal(rawKind, &fact.Kind); err != nil || fact.Kind != "planner_inability" || fact.Classification != "RECOVERABLE" {
				return invalidityError(CategoryUnsupportedValue, traceID)
			}
		}
		var data failureData
		if err := json.Unmarshal(raw, &data); err != nil {
			return invalidityError(CategoryUnsupportedValue, traceID)
		}
		fact.ExceptionType, fact.ContextSummary = data.ExceptionType, data.Message
		if len(data.Diagnostics) == 0 {
			return invalidityError(CategoryUnsupportedValue, traceID)
		}
		if len(data.Diagnostics) > 16 {
			return invalidityError(CategoryUnsupportedValue, traceID)
		}
		aggregate := 0
		for ordinal, d := range data.Diagnostics {
			if d.Text == nil {
				return invalidityError(CategoryUnsupportedValue, traceID)
			}
			text := *d.Text
			n := len([]byte(text))
			aggregate += n
			if strings.TrimSpace(d.Kind) == "" || len(d.Kind) > 128 || strings.TrimSpace(d.ContentType) == "" || len(d.ContentType) > 256 || d.Truncated == nil || d.CaptureLimitBytes <= 0 || d.CaptureLimitBytes > 1<<20 || n > d.CaptureLimitBytes || n > 1<<20 || !utf8.ValidString(text) || aggregate > 4<<20 {
				return invalidityError(CategoryUnsupportedValue, traceID)
			}
			fact.Diagnostics = append(fact.Diagnostics, DiagnosticDescriptor{Ordinal: ordinal, Kind: d.Kind, ContentType: d.ContentType, Truncated: *d.Truncated, CaptureLimitBytes: d.CaptureLimitBytes, DecodedBytes: n})
		}
		g.failures[id] = fact
	}
	return nil
}

// Match the producer's String.isBlank contract, including its exclusion of
// nonbreaking spaces. Go's strings.TrimSpace accepts a different set.
func javaBlankMessage(message string) bool {
	for _, r := range message {
		if !(r >= '\t' && r <= '\r' || r >= '\u001c' && r <= '\u0020' ||
			r == '\u1680' || r >= '\u2000' && r <= '\u2006' || r >= '\u2008' && r <= '\u200a' ||
			r == '\u2028' || r == '\u2029' || r == '\u205f' || r == '\u3000') {
			return false
		}
	}
	return true
}

// metadataBoolStrict returns the boolean metadata value and whether it was
// present and non-null.
func (r *Record) metadataBoolStrict(key string) (bool, bool) {
	b, present, err := r.metadataBool(key)
	if err != nil || !present {
		return false, false
	}
	return b, true
}

// validateTerminalLink checks that a failed/aborted terminal outcome has a
// resolvable terminal failure, and a succeeded outcome forbids one. The
// terminalFailureId referenced by TRACE_COMPLETED must match a recorded terminal
// ERROR_RECORDED failure.
func (g *failureGraph) validateTerminalLink(outcome TraceOutcome, terminalFailureID string, traceID string) *consolecore.Error {
	if outcome == OutcomeSucceeded {
		if terminalFailureID != "" {
			return invalidityError(CategoryInvalidTerminalFailure, traceID)
		}
		return nil
	}
	// FAILED or ABORTED requires a resolvable terminal failure.
	if terminalFailureID == "" {
		return invalidityError(CategoryInvalidTerminalFailure, traceID)
	}
	failure, exists := g.failures[terminalFailureID]
	if !exists {
		return invalidityError(CategoryInvalidTerminalFailure, traceID)
	}
	failure.Terminal = true
	g.failures[terminalFailureID] = failure
	return nil
}

// validateTerminalAttemptLink verifies an optional provider-attempt link on the
// canonical terminal failure. Non-provider terminal failures have no link.
func (g *failureGraph) validateTerminalAttemptLink(terminalFailureID string, attempts *attemptGraph, traceID string) *consolecore.Error {
	failure, ok := g.failures[terminalFailureID]
	if !ok {
		return nil
	}
	if failure.AttemptID == "" && failure.RetrySequenceID == "" {
		return nil
	}
	if failure.AttemptID == "" || failure.RetrySequenceID == "" {
		return invalidityError(CategoryInvalidTerminalFailure, traceID)
	}
	attempt, exists := attempts.attempts[failure.AttemptID]
	if !exists || !attempt.hasFailure || attempt.retrySequenceID != failure.RetrySequenceID ||
		attempt.retryDecision == "RETRY" || attempts.lastByRetry[failure.RetrySequenceID] != attempt {
		return invalidityError(CategoryInvalidTerminalFailure, traceID)
	}
	failure.ProviderAttemptPayloadID = attempt.payloadID
	failure.ProviderAttemptSequence = attempt.ownerSequence
	g.failures[terminalFailureID] = failure
	return nil
}

// hasTerminalFailure reports whether a terminal failure with the given ID was
// recorded.
func (g *failureGraph) hasTerminalFailure(id string) bool {
	failure, ok := g.failures[id]
	return ok && failure.Terminal
}
