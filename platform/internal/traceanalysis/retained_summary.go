package traceanalysis

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

type RetainedSummary struct {
	EntrySkill string
	StartedAt  time.Time
	Elapsed    time.Duration
	Outcome    string
}

type RetainedEvidence uint8

const (
	RetainedMalformed RetainedEvidence = iota
	RetainedIneligible
	RetainedEligible
)

type retainedBoundary struct {
	RecordType string          `json:"recordType"`
	SessionID  string          `json:"sessionId"`
	TraceID    string          `json:"traceId"`
	Timestamp  json.RawMessage `json:"timestamp"`
	Metadata   struct {
		EntryNamespace    string `json:"entryNamespace"`
		EntrySkill        string `json:"entrySkill"`
		Outcome           string `json:"outcome"`
		PersistencePolicy string `json:"persistencePolicy"`
		Errored           *bool  `json:"errored"`
	} `json:"metadata"`
}

// ClassifyTraceRetention uses the observed terminal policy and explicit error
// flag. A missing or unrecognized field leaves eligibility unknown.
func ClassifyTraceRetention(policy string, errored *bool) RetainedEvidence {
	if errored == nil {
		return RetainedMalformed
	}
	switch policy {
	case "ALWAYS":
		return RetainedEligible
	case "ONERROR":
		if *errored {
			return RetainedEligible
		}
		return RetainedIneligible
	case "NEVER":
		return RetainedIneligible
	default:
		return RetainedMalformed
	}
}

// ReadRetainedSummary projects only the first and final physical records of an
// already opened file. A stable reason identifies malformed evidence without
// including recorded diagnostic content. I/O errors leave eligibility unknown.
func ReadRetainedSummary(ctx context.Context, file io.ReaderAt, size int64, namespace, sessionID, traceID string) (summary RetainedSummary, evidence RetainedEvidence, reason string, err error) {
	if err := ctx.Err(); err != nil {
		return summary, RetainedMalformed, "", err
	}
	if size < 2 {
		return summary, RetainedMalformed, "missing start or completion record", nil
	}
	// Unlike the full parser, do not drain a long first line.
	firstLimit := min(size, maxPhysicalLineBytes+2)
	reader := bufio.NewReaderSize(io.NewSectionReader(file, 0, firstLimit), 4096)
	first := make([]byte, 0, 4096)
	for {
		if err := ctx.Err(); err != nil {
			return summary, RetainedMalformed, "", err
		}
		part, readErr := reader.ReadSlice('\n')
		first = append(first, part...)
		if readErr == nil {
			break
		}
		switch {
		case errors.Is(readErr, bufio.ErrBufferFull):
			continue
		case errors.Is(readErr, io.EOF):
			if int64(len(first)) < firstLimit {
				return summary, RetainedMalformed, "", io.ErrUnexpectedEOF
			}
			return summary, RetainedMalformed, "missing or oversized start record", nil
		default:
			return summary, RetainedMalformed, "", readErr
		}
	}
	var began retainedBoundary
	startedAt, valid := decodeRetainedBoundary(first[:len(first)-1], &began, "TRACE_STARTED", sessionID, traceID)
	if !valid || began.Metadata.EntryNamespace != namespace || strings.TrimSpace(began.Metadata.EntrySkill) == "" {
		return summary, RetainedMalformed, "invalid start record", nil
	}
	last, reason, err := readRetainedTail(ctx, file, int64(len(first)), size)
	if err != nil || reason != "" {
		return summary, RetainedMalformed, reason, err
	}
	var completed retainedBoundary
	endedAt, valid := decodeRetainedBoundary(last, &completed, "TRACE_COMPLETED", sessionID, traceID)
	if !valid {
		return summary, RetainedMalformed, "invalid completion record", nil
	}
	switch completed.Metadata.Outcome {
	case "SUCCEEDED", "FAILED", "ABORTED":
	default:
		return summary, RetainedMalformed, "invalid completion outcome", nil
	}
	evidence = ClassifyTraceRetention(completed.Metadata.PersistencePolicy, completed.Metadata.Errored)
	if evidence == RetainedMalformed {
		return summary, evidence, "invalid completion retention policy or error flag", nil
	}
	elapsed := endedAt.Sub(startedAt)
	if elapsed < 0 || !startedAt.Add(elapsed).Equal(endedAt) {
		return summary, RetainedMalformed, "invalid elapsed time", nil
	}
	return RetainedSummary{began.Metadata.EntrySkill, startedAt, elapsed, completed.Metadata.Outcome}, evidence, "", nil
}

func decodeRetainedBoundary(record []byte, value *retainedBoundary, kind, sessionID, traceID string) (time.Time, bool) {
	record = bytes.TrimSuffix(record, []byte{'\r'})
	if len(record) > maxPhysicalLineBytes || !utf8.Valid(record) {
		return time.Time{}, false
	}
	if depth, _ := jsonDepth(record); depth > maxJSONDepth {
		return time.Time{}, false
	}
	if json.Unmarshal(record, value) != nil ||
		value.RecordType != kind || value.SessionID != sessionID || value.TraceID != traceID ||
		len(value.Timestamp) == 0 || value.Timestamp[0] == '"' {
		return time.Time{}, false
	}
	stamp, _, valid := parseTimestamp(json.Number(value.Timestamp))
	return stamp, valid
}

func readRetainedTail(ctx context.Context, file io.ReaderAt, start, end int64) ([]byte, string, error) {
	if end <= start {
		return nil, "missing completion record", nil
	}
	// Allow room for a CRLF and the preceding delimiter. Read backwards in
	// blocks, stopping at the actual final line even when the middle is huge.
	limit := int(min(end-start, maxPhysicalLineBytes+3))
	buffer := make([]byte, min(4096, limit))
	newBytes := buffer
	for {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		n, err := file.ReadAt(newBytes, end-int64(len(buffer)))
		if n != len(newBytes) {
			if err == nil || errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return nil, "", err
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, "", err
		}
		if len(newBytes) == len(buffer) {
			if buffer[len(buffer)-1] != '\n' {
				return nil, "completion record lacks final LF", nil
			}
			newBytes = newBytes[:len(newBytes)-1]
		}
		if delimiter := bytes.LastIndexByte(newBytes, '\n'); delimiter >= 0 {
			return buffer[delimiter+1 : len(buffer)-1], "", nil
		}
		if len(buffer) == limit {
			break
		}
		expanded := make([]byte, min(len(buffer)*2, limit))
		newBytes = expanded[:len(expanded)-len(buffer)]
		copy(expanded[len(newBytes):], buffer)
		buffer = expanded
	}
	if int64(len(buffer)) == end-start {
		return buffer[:len(buffer)-1], "", nil
	}
	return nil, "oversized completion record", nil
}
