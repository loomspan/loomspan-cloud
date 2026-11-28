package traceanalysis

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/artifact"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/evidence"
)

// SummaryRequest requests the top-level trace summary for an acquired artifact.
type SummaryRequest struct {
	Handle artifact.Handle
}

// GetSummary returns the complete neutral trace summary for one acquired
// artifact. The manifest stores counts and root references so this operation
// remains constant-memory regardless of trace size. Detailed gaps and
// uncertainties are exposed through their finite paged queries.
func (service *Service) GetSummary(ctx context.Context, scopeID evidence.Reference, req SummaryRequest) (TraceSummary, *consolecore.Error) {
	lease, domain := service.leaseForHandle(scopeID, req.Handle)
	if domain != nil {
		return TraceSummary{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()

	if e := ctx.Err(); e != nil {
		return TraceSummary{}, canceledError(e)
	}

	m, err := readManifest(lease)
	if err != nil {
		return TraceSummary{}, storageError(scopeID.ID(), err)
	}

	traceCtx := TraceContext{
		Evidence:  scopeID,
		Handle:    req.Handle,
		TraceID:   m.TraceID,
		SessionID: m.SessionID,
	}

	// Read usage facts.
	usageFacts, err := readUsageFacts(lease)
	if err != nil {
		return TraceSummary{}, storageError(scopeID.ID(), err)
	}

	success = true
	return TraceSummary{
		EntrySkill: m.EntrySkill, GenerationID: m.GenerationID, EntryNamespace: m.EntryNamespace, NamespaceGenerationIDs: maps.Clone(m.NamespaceGenerationIDs),
		Context:            traceCtx,
		Outcome:            m.Outcome,
		TerminalFailureID:  m.TerminalFailureID,
		ConfiguredLimits:   m.ConfiguredLimits,
		RecordCount:        m.RecordCount,
		RecordCountsByType: cloneRecordCounts(m.RecordCountsByType),
		FrameCount:         m.FrameCount,
		PlanCount:          m.PlanCount,
		AttemptCount:       m.AttemptCount,
		RetryCount:         m.RetryCount,
		ValidationCount:    m.ValidationCount,
		FailureCount:       m.FailureCount,
		PayloadCount:       m.PayloadCount,
		GapCount:           m.GapCount,
		UncertaintyCount:   m.UncertaintyCount,
		RootFrameIDs:       append([]string(nil), m.RootFrameIDs...),
		AttributedUsage:    usageFacts.attributed,
		TerminalUsage:      usageFacts.terminal,
		UnattributedUsage:  usageFacts.unattributed,
		UnframedAttributed: usageFacts.unframedAttributed,
		UsageComplete:      m.UsageComplete,
	}, nil
}

func cloneRecordCounts(source map[TraceRecordType]int64) map[TraceRecordType]int64 {
	result := make(map[TraceRecordType]int64, len(source))
	for recordType, count := range source {
		result[recordType] = count
	}
	return result
}

// usageFacts holds the parsed usage index values.
type usageFacts struct {
	attributed         Usage
	unattributed       Usage
	unframedAttributed Usage
	terminal           Usage
}

// readUsageFacts reads and parses the usage index component.
func readUsageFacts(lease *artifact.Lease) (usageFacts, error) {
	reader, err := lease.OpenComponent(artifact.ComponentName(ComponentUsageIndex))
	if err != nil {
		return usageFacts{}, err
	}
	defer reader.Close()
	var out usageFacts
	seen := make(map[string]bool, 4)
	for {
		row, err := readLengthPrefixed(reader)
		if err != nil {
			if err == io.EOF {
				break
			}
			return usageFacts{}, err
		}
		var fact struct {
			Kind            string `json:"kind"`
			PromptUnits     *int64 `json:"promptUnits"`
			CompletionUnits *int64 `json:"completionUnits"`
			TotalUnits      *int64 `json:"totalUnits"`
		}
		dec := json.NewDecoder(bytes.NewReader(row))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&fact); err != nil {
			return usageFacts{}, err
		}
		if fact.Kind == "" || fact.PromptUnits == nil || fact.CompletionUnits == nil || fact.TotalUnits == nil || seen[fact.Kind] {
			return usageFacts{}, fmt.Errorf("usage index contains an incomplete or duplicate fact")
		}
		if *fact.PromptUnits < 0 || *fact.CompletionUnits < 0 || *fact.TotalUnits < 0 {
			return usageFacts{}, fmt.Errorf("usage index contains negative units")
		}
		seen[fact.Kind] = true
		u := Usage{
			PromptUnits:     *fact.PromptUnits,
			CompletionUnits: *fact.CompletionUnits,
			TotalUnits:      *fact.TotalUnits,
		}
		switch fact.Kind {
		case "ATTRIBUTED":
			out.attributed = u
		case "UNATTRIBUTED":
			out.unattributed = u
		case "UNFRAMED_ATTRIBUTED":
			out.unframedAttributed = u
		case "TERMINAL":
			out.terminal = u
		default:
			return usageFacts{}, fmt.Errorf("usage index contains unknown fact kind %q", fact.Kind)
		}
	}
	if len(seen) != 4 {
		return usageFacts{}, fmt.Errorf("usage index contains %d facts, expected 4", len(seen))
	}
	return out, nil
}

// AttemptQuery is a bounded, continuable attempt query.
type AttemptQuery struct {
	Handle   artifact.Handle
	PageSize int
	Cursor   string
}

func collectFactPage[T, U any](
	ctx context.Context,
	lease *artifact.Lease,
	scopeID evidence.Reference,
	name component,
	start int,
	pageSize int,
	project func(T) (U, error),
) ([]U, int64, bool, *consolecore.Error) {
	items := make([]U, 0, pageSize)
	var nextPosition int64
	var canceled *consolecore.Error
	var projectionErr error
	hasMore := false
	err := scanFactRows[T](lease, name, int64(start), func(row T, next int64) bool {
		if e := ctx.Err(); e != nil {
			canceled = canceledError(e)
			return true
		}
		if len(items) == pageSize {
			hasMore = true
			return true
		}
		item, err := project(row)
		if err != nil {
			projectionErr = err
			return true
		}
		items = append(items, item)
		nextPosition = next
		return false
	})
	if canceled != nil {
		return nil, 0, false, canceled
	}
	if projectionErr != nil {
		return nil, 0, false, invalidityErrorWithCause(CategoryUnsupportedValue, scopeID.ID(), projectionErr)
	}
	if err != nil {
		return nil, 0, false, storageError(scopeID.ID(), err)
	}
	return items, nextPosition, hasMore, nil
}

// QueryAttempts returns a finite, continuable page of attempt summaries.
func (service *Service) QueryAttempts(ctx context.Context, scopeID evidence.Reference, query AttemptQuery) (Page[AttemptSummary], *consolecore.Error) {
	pageSize, domain := validatePageSize(scopeID, query.PageSize)
	if domain != nil {
		return Page[AttemptSummary]{}, domain
	}
	fingerprint, err := canonicalizeRequest(struct {
		PageSize int `json:"pageSize"`
	}{PageSize: pageSize})
	if err != nil {
		return Page[AttemptSummary]{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The attempt query could not be canonicalized.", scopeID.ID(), consolecore.Details{}, err)
	}
	lease, decodedCursor, startIdx, domain := service.leaseForCursor(scopeID, query.Handle, query.Cursor, cursorOpAttempts)
	if domain != nil {
		return Page[AttemptSummary]{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if decodedCursor.Schema != "" {
		if d := validateCursorFingerprint(decodedCursor, fingerprint, ownerCursorKey(lease.Owner()), scopeID.ID(), query.Handle); d != nil {
			return Page[AttemptSummary]{}, d
		}
	}
	if e := ctx.Err(); e != nil {
		return Page[AttemptSummary]{}, canceledError(e)
	}
	traceCtx, err := traceContextForLease(lease, scopeID, query.Handle)
	if err != nil {
		return Page[AttemptSummary]{}, storageError(scopeID.ID(), err)
	}
	items, nextPosition, hasMore, domain := collectFactPage[attemptResult, AttemptSummary](ctx, lease, scopeID, ComponentAttemptIndex, startIdx, pageSize, func(a attemptResult) (AttemptSummary, error) {
		contentRef := ""
		if a.PayloadID != "" {
			var err error
			contentRef, err = encodeEnvelopeContentReference(scopeID, query.Handle, a.PayloadID)
			if err != nil {
				return AttemptSummary{}, err
			}
		}
		return AttemptSummary{
			Context:               traceCtx,
			RetrySequenceID:       a.RetrySequenceID,
			AttemptID:             a.AttemptID,
			AttemptNumber:         a.AttemptNumber,
			AttemptReason:         a.AttemptReason,
			ProviderAttemptNumber: a.ProviderAttemptNumber,
			Outcome:               a.Outcome,
			FailureClassification: a.FailureClassification,
			FailureCategory:       a.FailureCategory,
			RetryDecision:         a.RetryDecision,
			RetryDelayMillis:      a.RetryDelayMillis,
			RetryDelaySource:      a.RetryDelaySource,
			HTTPStatus:            a.HTTPStatus,
			ProviderErrorType:     a.ProviderErrorType,
			ProviderErrorCode:     a.ProviderErrorCode,
			ContentRef:            contentRef,
			Usage:                 a.Usage,
			UsageComplete:         a.UsageComplete,
		}, nil
	})
	if domain != nil {
		return Page[AttemptSummary]{}, domain
	}
	var nextCursor string
	if hasMore {
		nextCursor, err = encodePositionCursor(cursorOpAttempts, ownerCursorKey(lease.Owner()), query.Handle, fingerprint, nextPosition)
		if err != nil {
			return Page[AttemptSummary]{}, cursorError(scopeID.ID(), err)
		}
	}
	success = true
	return Page[AttemptSummary]{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// RetryQuery is a bounded, continuable retry query.
type RetryQuery struct {
	Handle   artifact.Handle
	PageSize int
	Cursor   string
}

// QueryRetries returns a finite, continuable page of retry summaries.
func (service *Service) QueryRetries(ctx context.Context, scopeID evidence.Reference, query RetryQuery) (Page[RetrySummary], *consolecore.Error) {
	pageSize, domain := validatePageSize(scopeID, query.PageSize)
	if domain != nil {
		return Page[RetrySummary]{}, domain
	}
	fingerprint, err := canonicalizeRequest(struct {
		PageSize int `json:"pageSize"`
	}{PageSize: pageSize})
	if err != nil {
		return Page[RetrySummary]{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The retry query could not be canonicalized.", scopeID.ID(), consolecore.Details{}, err)
	}
	lease, decodedCursor, startIdx, domain := service.leaseForCursor(scopeID, query.Handle, query.Cursor, cursorOpRetries)
	if domain != nil {
		return Page[RetrySummary]{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if decodedCursor.Schema != "" {
		if d := validateCursorFingerprint(decodedCursor, fingerprint, ownerCursorKey(lease.Owner()), scopeID.ID(), query.Handle); d != nil {
			return Page[RetrySummary]{}, d
		}
	}
	if e := ctx.Err(); e != nil {
		return Page[RetrySummary]{}, canceledError(e)
	}
	traceCtx, err := traceContextForLease(lease, scopeID, query.Handle)
	if err != nil {
		return Page[RetrySummary]{}, storageError(scopeID.ID(), err)
	}
	items, nextPosition, hasMore, domain := collectFactPage[retryResult, RetrySummary](ctx, lease, scopeID, ComponentRetryIndex, startIdx, pageSize, func(r retryResult) (RetrySummary, error) {
		return RetrySummary{
			Context:         traceCtx,
			RetrySequenceID: r.RetrySequenceID,
			Usage:           r.Usage,
			UsageComplete:   r.UsageComplete,
		}, nil
	})
	if domain != nil {
		return Page[RetrySummary]{}, domain
	}
	var nextCursor string
	if hasMore {
		nextCursor, err = encodePositionCursor(cursorOpRetries, ownerCursorKey(lease.Owner()), query.Handle, fingerprint, nextPosition)
		if err != nil {
			return Page[RetrySummary]{}, cursorError(scopeID.ID(), err)
		}
	}
	success = true
	return Page[RetrySummary]{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// ValidationQuery is a bounded, continuable validation link query.
type ValidationQuery struct {
	Handle   artifact.Handle
	PageSize int
	Cursor   string
}

// QueryValidationLinks returns a finite, continuable page of validation summaries.
func (service *Service) QueryValidationLinks(ctx context.Context, scopeID evidence.Reference, query ValidationQuery) (Page[ValidationSummary], *consolecore.Error) {
	pageSize, domain := validatePageSize(scopeID, query.PageSize)
	if domain != nil {
		return Page[ValidationSummary]{}, domain
	}
	fingerprint, err := canonicalizeRequest(struct {
		PageSize int `json:"pageSize"`
	}{PageSize: pageSize})
	if err != nil {
		return Page[ValidationSummary]{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The validation query could not be canonicalized.", scopeID.ID(), consolecore.Details{}, err)
	}
	lease, decodedCursor, startIdx, domain := service.leaseForCursor(scopeID, query.Handle, query.Cursor, cursorOpValidation)
	if domain != nil {
		return Page[ValidationSummary]{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if decodedCursor.Schema != "" {
		if d := validateCursorFingerprint(decodedCursor, fingerprint, ownerCursorKey(lease.Owner()), scopeID.ID(), query.Handle); d != nil {
			return Page[ValidationSummary]{}, d
		}
	}
	if e := ctx.Err(); e != nil {
		return Page[ValidationSummary]{}, canceledError(e)
	}
	traceCtx, err := traceContextForLease(lease, scopeID, query.Handle)
	if err != nil {
		return Page[ValidationSummary]{}, storageError(scopeID.ID(), err)
	}
	items, nextPosition, hasMore, domain := collectFactPage[validationLink, ValidationSummary](ctx, lease, scopeID, ComponentValidationIdx, startIdx, pageSize, func(v validationLink) (ValidationSummary, error) {
		return ValidationSummary{
			Context:         traceCtx,
			Status:          v.Status,
			RetrySequenceID: v.RetrySequenceID,
			AttemptID:       v.AttemptID,
			AttemptNumber:   v.AttemptNumber,
		}, nil
	})
	if domain != nil {
		return Page[ValidationSummary]{}, domain
	}
	var nextCursor string
	if hasMore {
		nextCursor, err = encodePositionCursor(cursorOpValidation, ownerCursorKey(lease.Owner()), query.Handle, fingerprint, nextPosition)
		if err != nil {
			return Page[ValidationSummary]{}, cursorError(scopeID.ID(), err)
		}
	}
	success = true
	return Page[ValidationSummary]{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// FailureQuery is a bounded, continuable failure query.
type FailureQuery struct {
	Handle   artifact.Handle
	PageSize int
	Cursor   string
}

// QueryFailures returns a finite, continuable page of failure summaries.
func (service *Service) QueryFailures(ctx context.Context, scopeID evidence.Reference, query FailureQuery) (Page[FailureSummary], *consolecore.Error) {
	pageSize, domain := validatePageSize(scopeID, query.PageSize)
	if domain != nil {
		return Page[FailureSummary]{}, domain
	}
	fingerprint, err := canonicalizeRequest(struct {
		PageSize int `json:"pageSize"`
	}{PageSize: pageSize})
	if err != nil {
		return Page[FailureSummary]{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The failure query could not be canonicalized.", scopeID.ID(), consolecore.Details{}, err)
	}
	lease, decodedCursor, startIdx, domain := service.leaseForCursor(scopeID, query.Handle, query.Cursor, cursorOpFailures)
	if domain != nil {
		return Page[FailureSummary]{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if decodedCursor.Schema != "" {
		if d := validateCursorFingerprint(decodedCursor, fingerprint, ownerCursorKey(lease.Owner()), scopeID.ID(), query.Handle); d != nil {
			return Page[FailureSummary]{}, d
		}
	}
	if e := ctx.Err(); e != nil {
		return Page[FailureSummary]{}, canceledError(e)
	}
	traceCtx, err := traceContextForLease(lease, scopeID, query.Handle)
	if err != nil {
		return Page[FailureSummary]{}, storageError(scopeID.ID(), err)
	}
	items, nextPosition, hasMore, domain := collectFactPage[failureSummary, FailureSummary](ctx, lease, scopeID, ComponentFailureIndex, startIdx, pageSize, func(f failureSummary) (FailureSummary, error) {
		diagnostics := append([]DiagnosticDescriptor(nil), f.Diagnostics...)
		for index := range diagnostics {
			ordinal := diagnostics[index].Ordinal
			var err error
			diagnostics[index].ContentRef, err = encodeDiagnosticContentReference(scopeID, query.Handle, f.FailureID, ordinal)
			if err != nil {
				return FailureSummary{}, err
			}
		}
		providerAttemptContentRef := ""
		if f.ProviderAttemptPayloadID != "" {
			var err error
			providerAttemptContentRef, err = encodeEnvelopeContentReference(scopeID, query.Handle, f.ProviderAttemptPayloadID)
			if err != nil {
				return FailureSummary{}, err
			}
		} else if f.ProviderAttemptSequence > 0 {
			var err error
			providerAttemptContentRef, err = encodeRecordContentReference(scopeID, query.Handle, f.ProviderAttemptSequence)
			if err != nil {
				return FailureSummary{}, err
			}
		}
		return FailureSummary{
			Context: traceCtx, FailureID: f.FailureID, Terminal: f.Terminal,
			Sequence: f.Sequence, TimestampMillis: f.TimestampMillis, RecordType: f.RecordType,
			FrameID: f.FrameID, Route: f.Route, AttemptID: f.AttemptID,
			RetrySequenceID: f.RetrySequenceID, ValidationStatus: f.ValidationStatus,
			Kind: f.Kind, Classification: f.Classification, ExceptionMessage: f.ExceptionMessage, CausedByFailureID: f.CausedByFailureID, ExceptionType: f.ExceptionType, ContextSummary: f.ContextSummary, Diagnostics: diagnostics,
			ProviderAttemptContentRef: providerAttemptContentRef,
		}, nil
	})
	if domain != nil {
		return Page[FailureSummary]{}, domain
	}
	var nextCursor string
	if hasMore {
		nextCursor, err = encodePositionCursor(cursorOpFailures, ownerCursorKey(lease.Owner()), query.Handle, fingerprint, nextPosition)
		if err != nil {
			return Page[FailureSummary]{}, cursorError(scopeID.ID(), err)
		}
	}
	success = true
	return Page[FailureSummary]{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// failureSummary is the internal parsed failure fact.
type failureSummary struct {
	Kind                     string                 `json:"kind,omitempty"`
	Classification           string                 `json:"classification"`
	ExceptionMessage         json.RawMessage        `json:"exceptionMessage"`
	CausedByFailureID        string                 `json:"causedByFailureId,omitempty"`
	FailureID                string                 `json:"failureId"`
	Terminal                 bool                   `json:"terminal"`
	Sequence                 int64                  `json:"sequence"`
	TimestampMillis          int64                  `json:"timestampMillis"`
	RecordType               string                 `json:"recordType"`
	FrameID                  string                 `json:"frameId,omitempty"`
	Route                    string                 `json:"route,omitempty"`
	AttemptID                string                 `json:"attemptId,omitempty"`
	RetrySequenceID          string                 `json:"retrySequenceId,omitempty"`
	ValidationStatus         string                 `json:"validationStatus,omitempty"`
	ExceptionType            string                 `json:"exceptionType,omitempty"`
	ContextSummary           string                 `json:"contextSummary,omitempty"`
	Diagnostics              []DiagnosticDescriptor `json:"diagnostics,omitempty"`
	PayloadID                string                 `json:"payloadId,omitempty"`
	ProviderAttemptPayloadID string                 `json:"providerAttemptPayloadId,omitempty"`
	ProviderAttemptSequence  int64                  `json:"providerAttemptSequence,omitempty"`
}

// PayloadQuery is a bounded, continuable payload descriptor query.
type PayloadQuery struct {
	Handle   artifact.Handle
	PageSize int
	Cursor   string
}

// QueryPayloads returns a finite, continuable page of payload descriptors.
func (service *Service) QueryPayloads(ctx context.Context, scopeID evidence.Reference, query PayloadQuery) (Page[PayloadDescriptor], *consolecore.Error) {
	pageSize, domain := validatePageSize(scopeID, query.PageSize)
	if domain != nil {
		return Page[PayloadDescriptor]{}, domain
	}
	fingerprint, err := canonicalizeRequest(struct {
		PageSize int `json:"pageSize"`
	}{PageSize: pageSize})
	if err != nil {
		return Page[PayloadDescriptor]{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The payload query could not be canonicalized.", scopeID.ID(), consolecore.Details{}, err)
	}
	lease, decodedCursor, startIdx, domain := service.leaseForCursor(scopeID, query.Handle, query.Cursor, cursorOpPayloads)
	if domain != nil {
		return Page[PayloadDescriptor]{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if decodedCursor.Schema != "" {
		if d := validateCursorFingerprint(decodedCursor, fingerprint, ownerCursorKey(lease.Owner()), scopeID.ID(), query.Handle); d != nil {
			return Page[PayloadDescriptor]{}, d
		}
	}
	if e := ctx.Err(); e != nil {
		return Page[PayloadDescriptor]{}, canceledError(e)
	}
	traceCtx, err := traceContextForLease(lease, scopeID, query.Handle)
	if err != nil {
		return Page[PayloadDescriptor]{}, storageError(scopeID.ID(), err)
	}
	items, nextPosition, hasMore, domain := collectFactPage[payloadIndexRow, PayloadDescriptor](ctx, lease, scopeID, ComponentPayloadIndex, startIdx, pageSize, func(r payloadIndexRow) (PayloadDescriptor, error) {
		contentRef, err := encodeEnvelopeContentReference(scopeID, query.Handle, r.PayloadID)
		if err != nil {
			return PayloadDescriptor{}, err
		}
		return PayloadDescriptor{
			Context:     traceCtx,
			PayloadID:   r.PayloadID,
			ContentRef:  contentRef,
			Sequence:    r.Sequence,
			ContentType: r.ContentType,
			ChunkCount:  r.ChunkCount,
			StoreOffset: r.StoreOffset,
			StoreLength: r.StoreLength,
		}, nil
	})
	if domain != nil {
		return Page[PayloadDescriptor]{}, domain
	}
	var nextCursor string
	if hasMore {
		nextCursor, err = encodePositionCursor(cursorOpPayloads, ownerCursorKey(lease.Owner()), query.Handle, fingerprint, nextPosition)
		if err != nil {
			return Page[PayloadDescriptor]{}, cursorError(scopeID.ID(), err)
		}
	}
	success = true
	return Page[PayloadDescriptor]{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// GapQuery is a bounded, continuable gap query.
type GapQuery struct {
	Handle   artifact.Handle
	PageSize int
	Cursor   string
}

// QueryGaps returns a finite, continuable page of gaps.
func (service *Service) QueryGaps(ctx context.Context, scopeID evidence.Reference, query GapQuery) (Page[Gap], *consolecore.Error) {
	pageSize, domain := validatePageSize(scopeID, query.PageSize)
	if domain != nil {
		return Page[Gap]{}, domain
	}
	fingerprint, err := canonicalizeRequest(struct {
		PageSize int `json:"pageSize"`
	}{PageSize: pageSize})
	if err != nil {
		return Page[Gap]{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The gap query could not be canonicalized.", scopeID.ID(), consolecore.Details{}, err)
	}
	lease, decodedCursor, startIdx, domain := service.leaseForCursor(scopeID, query.Handle, query.Cursor, cursorOpGaps)
	if domain != nil {
		return Page[Gap]{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if decodedCursor.Schema != "" {
		if d := validateCursorFingerprint(decodedCursor, fingerprint, ownerCursorKey(lease.Owner()), scopeID.ID(), query.Handle); d != nil {
			return Page[Gap]{}, d
		}
	}
	if e := ctx.Err(); e != nil {
		return Page[Gap]{}, canceledError(e)
	}
	traceCtx, err := traceContextForLease(lease, scopeID, query.Handle)
	if err != nil {
		return Page[Gap]{}, storageError(scopeID.ID(), err)
	}
	items, nextPosition, hasMore, domain := collectFactPage[gapResult, Gap](ctx, lease, scopeID, ComponentGapIndex, startIdx, pageSize, func(g gapResult) (Gap, error) {
		return Gap{Context: traceCtx, Kind: g.Kind, FrameID: g.FrameID, AttemptID: g.AttemptID}, nil
	})
	if domain != nil {
		return Page[Gap]{}, domain
	}
	var nextCursor string
	if hasMore {
		nextCursor, err = encodePositionCursor(cursorOpGaps, ownerCursorKey(lease.Owner()), query.Handle, fingerprint, nextPosition)
		if err != nil {
			return Page[Gap]{}, cursorError(scopeID.ID(), err)
		}
	}
	success = true
	return Page[Gap]{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// UncertaintyQuery is a bounded, continuable uncertainty query.
type UncertaintyQuery struct {
	Handle   artifact.Handle
	PageSize int
	Cursor   string
}

// QueryUncertainties returns a finite page of explicit calculation
// uncertainties without materializing the complete uncertainty index.
func (service *Service) QueryUncertainties(ctx context.Context, scopeID evidence.Reference, query UncertaintyQuery) (Page[Uncertainty], *consolecore.Error) {
	pageSize, domain := validatePageSize(scopeID, query.PageSize)
	if domain != nil {
		return Page[Uncertainty]{}, domain
	}
	fingerprint, err := canonicalizeRequest(struct {
		PageSize int `json:"pageSize"`
	}{PageSize: pageSize})
	if err != nil {
		return Page[Uncertainty]{}, consolecore.NewError(consolecore.CodeConsoleError,
			"The uncertainty query could not be canonicalized.", scopeID.ID(), consolecore.Details{}, err)
	}
	lease, decodedCursor, startPosition, domain := service.leaseForCursor(scopeID, query.Handle, query.Cursor, cursorOpUncertainty)
	if domain != nil {
		return Page[Uncertainty]{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if decodedCursor.Schema != "" {
		if d := validateCursorFingerprint(decodedCursor, fingerprint, ownerCursorKey(lease.Owner()), scopeID.ID(), query.Handle); d != nil {
			return Page[Uncertainty]{}, d
		}
	}
	traceCtx, err := traceContextForLease(lease, scopeID, query.Handle)
	if err != nil {
		return Page[Uncertainty]{}, storageError(scopeID.ID(), err)
	}
	items, nextPosition, hasMore, domain := collectFactPage[uncertaintyResult, Uncertainty](ctx, lease, scopeID, ComponentUncertainty, startPosition, pageSize, func(u uncertaintyResult) (Uncertainty, error) {
		return Uncertainty{Context: traceCtx, Kind: u.Kind, FrameID: u.FrameID}, nil
	})
	if domain != nil {
		return Page[Uncertainty]{}, domain
	}
	var nextCursor string
	if hasMore {
		nextCursor, err = encodePositionCursor(cursorOpUncertainty, ownerCursorKey(lease.Owner()), query.Handle, fingerprint, nextPosition)
		if err != nil {
			return Page[Uncertainty]{}, cursorError(scopeID.ID(), err)
		}
	}
	success = true
	return Page[Uncertainty]{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// GetUsageBreakdown returns the component-wise usage breakdown for a trace.
func (service *Service) GetUsageBreakdown(ctx context.Context, scopeID evidence.Reference, handle artifact.Handle) (UsageBreakdown, *consolecore.Error) {
	lease, domain := service.leaseForHandle(scopeID, handle)
	if domain != nil {
		return UsageBreakdown{}, domain
	}
	success := false
	defer func() { _ = lease.Close(success) }()
	if e := ctx.Err(); e != nil {
		return UsageBreakdown{}, canceledError(e)
	}
	facts, err := readUsageFacts(lease)
	if err != nil {
		return UsageBreakdown{}, storageError(scopeID.ID(), err)
	}
	traceCtx, err := traceContextForLease(lease, scopeID, handle)
	if err != nil {
		return UsageBreakdown{}, storageError(scopeID.ID(), err)
	}
	success = true
	return UsageBreakdown{
		Context:            traceCtx,
		Attributed:         facts.attributed,
		Unattributed:       facts.unattributed,
		UnframedAttributed: facts.unframedAttributed,
		Terminal:           facts.terminal,
	}, nil
}
