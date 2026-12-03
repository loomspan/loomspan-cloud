package mcpadapter

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceinventory"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func selectsSavedList(options ServerOptions, input listTracesInput) bool {
	return options.cloud || input.Namespace != "" || slices.Contains(input.Sources, traceinventory.EvidenceSource(savedUploadSource))
}

func (selection traceSelection) selectsPersistentTrace(cloud bool) bool {
	return cloud || selection.Source != "" || selection.destination(false) != "" || selection.UploadID != ""
}

type persistentListCursor struct {
	Scope [sha256.Size]byte `json:"scope"`
	After [sha256.Size]byte `json:"after"`
}

func persistentListStart(token string, scope [sha256.Size]byte, keys []string) (int, *consolecore.Error) {
	if token == "" {
		return 0, nil
	}
	body, err := base64.RawURLEncoding.DecodeString(token)
	var cursor persistentListCursor
	if err != nil || len(token) > maxTraceTokenLength || json.Unmarshal(body, &cursor) != nil || cursor.Scope != scope {
		return 0, consolecore.NewError(consolecore.CodeInvalidCursor, "The continuation does not match this trace list.", "", consolecore.Details{}, nil)
	}
	anchor := slices.IndexFunc(keys, func(key string) bool { return sha256.Sum256([]byte(key)) == cursor.After })
	if anchor < 0 {
		return 0, consolecore.NewError(consolecore.CodeStaleCursor, "The trace list changed. Start the list again.", "", consolecore.Details{}, nil)
	}
	return anchor + 1, nil
}

func persistentListContinuation(scope [sha256.Size]byte, anchor string) string {
	body, _ := json.Marshal(persistentListCursor{Scope: scope, After: sha256.Sum256([]byte(anchor))})
	return base64.RawURLEncoding.EncodeToString(body)
}

func handleRetainedTraceList(ctx context.Context, options ServerOptions, input listTracesInput) (*mcp.CallToolResult, toolEnvelope[listTracesResult], error) {
	fail := func(err error) (*mcp.CallToolResult, toolEnvelope[listTracesResult], error) {
		return checkedTraceFailure[listTracesResult](ctx, options, err)
	}
	namespace := input.ApplicationID
	if namespace == "" || input.Namespace != "" || len(input.Outcomes) != 0 || input.EntrySkill != "" || input.Order != "" ||
		input.FinalizedFrom != nil || input.FinalizedTo != nil || input.AcquiredFrom != nil || input.AcquiredTo != nil ||
		input.ImportedFrom != nil || input.ImportedTo != nil || input.SessionID != "" && input.Continuation != "" {
		return fail(invalidTraceArgument("Select retained runs by applicationId and optional root sessionId. Exact lookups do not accept a continuation."))
	}
	if options.persistent.Retained.List == nil {
		return fail(unavailableInspectionError(""))
	}
	list, err := options.persistent.Retained.List(ctx, namespace, input.SessionID)
	if err != nil {
		return fail(err)
	}
	pageSize, domain := tracePageSize(input.PageSize)
	if domain != nil {
		return fail(domain)
	}
	keys := make([]string, 0, len(list.Items))
	for _, entry := range list.Items {
		keys = append(keys, entry.SessionID+"/"+entry.TraceID)
	}
	selector, _ := json.Marshal([]any{retainedRunSource, namespace, list.CreatedAt.UnixNano(), input.SessionID, pageSize})
	scope := sha256.Sum256(selector)
	start, domain := persistentListStart(input.Continuation, scope, keys)
	if domain != nil {
		return fail(domain)
	}
	result := listTracesResult{ObservedAt: options.Now().UTC(), Items: []traceInventoryItemDTO{}, Complete: !list.Loading, Loading: &list.Loading}
	admission := &pageAdmission{budget: defaultTraceResultBudget, used: 4 << 10}
	end := start
	for ; end < len(keys) && end-start < pageSize; end++ {
		entry := list.Items[end]
		item := traceInventoryItemDTO{
			TraceID: entry.TraceID, SessionID: &entry.SessionID, EntrySkill: &entry.EntrySkill, Outcome: &entry.Outcome,
			StartedAt: &entry.StartedAt, ElapsedMillis: &entry.ElapsedMillis,
			EvidenceSources: []traceinventory.EvidenceSource{traceinventory.EvidenceSource(retainedRunSource)}, destinationInput: destinationFields(true, namespace),
		}
		if !admission.admit(item, traceInventoryFallbackLine(item)) {
			break
		}
		result.Items = append(result.Items, item)
	}
	if end < len(keys) {
		if start == end {
			return fail(consolecore.NewError(consolecore.CodeLimitExceeded, "One retained run exceeds the response budget.", "", consolecore.Details{LimitName: "responseBytes", LimitValue: defaultTraceResultBudget}, nil))
		}
		result.HasMore = true
		result.Continuation = persistentListContinuation(scope, keys[end-1])
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[listTracesResult]{}, err
	}
	return successResult(result, traceListText(result))
}

func handleSavedTraceList(ctx context.Context, options ServerOptions, input listTracesInput) (*mcp.CallToolResult, toolEnvelope[listTracesResult], error) {
	fail := func(err error) (*mcp.CallToolResult, toolEnvelope[listTracesResult], error) {
		return checkedTraceFailure[listTracesResult](ctx, options, err)
	}
	namespace := input.destination(options.cloud)
	if len(input.Sources) != 1 || string(input.Sources[0]) != savedUploadSource || (options.cloud && namespace == "") {
		return fail(invalidTraceArgument("Select SAVED_UPLOAD alone, with its destination for a scoped list."))
	}
	if len(input.Outcomes) != 0 || input.EntrySkill != "" || input.SessionID != "" || input.Order != "" ||
		input.FinalizedFrom != nil || input.FinalizedTo != nil || input.AcquiredFrom != nil || input.AcquiredTo != nil || input.ImportedFrom != nil || input.ImportedTo != nil {
		return fail(invalidTraceArgument("Saved lists support only destination, source, pageSize and continuation."))
	}
	pageSize, domain := tracePageSize(input.PageSize)
	if domain != nil {
		return fail(domain)
	}
	var keys []string
	var items []traceInventoryItemDTO
	if namespace == "" {
		if options.persistent.Namespaces == nil {
			return fail(unavailableInspectionError(""))
		}
		names, err := options.persistent.Namespaces()
		if err != nil {
			return fail(err)
		}
		keys = names
	} else {
		if options.persistent.List == nil {
			return fail(unavailableInspectionError(""))
		}
		entries, err := options.persistent.List(ctx, namespace)
		if err != nil {
			return fail(err)
		}
		for _, entry := range entries {
			keys = append(keys, entry.UploadID)
			items = append(items, traceInventoryItemDTO{
				UploadID: entry.UploadID, EvidenceSources: []traceinventory.EvidenceSource{traceinventory.EvidenceSource(savedUploadSource)},
				destinationInput: destinationFields(options.cloud, entry.Namespace), SizeBytes: &entry.SizeBytes, ConfirmedAt: &entry.ConfirmedAt,
			})
		}
	}

	// Authorization and collection selection have completed before inspecting
	// the cursor. A deleted anchor requires discovery to restart.
	selector, _ := json.Marshal(struct {
		Cloud       bool
		Destination string
		PageSize    int
	}{options.cloud, namespace, pageSize})
	scope := sha256.Sum256(selector)
	start, domain := persistentListStart(input.Continuation, scope, keys)
	if domain != nil {
		return fail(domain)
	}
	result := listTracesResult{ObservedAt: options.Now().UTC(), Items: []traceInventoryItemDTO{}, Complete: true}
	names := []string{}
	if namespace == "" {
		result.Namespaces = &names
	}
	admission := &pageAdmission{budget: defaultTraceResultBudget, used: 4 << 10}
	end := start
	for ; end < len(keys) && end-start < pageSize; end++ {
		if namespace == "" {
			if !admission.admit(keys[end], mechanicalTraceText(keys[end])) {
				break
			}
			names = append(names, keys[end])
		} else {
			if !admission.admit(items[end], traceInventoryFallbackLine(items[end])) {
				break
			}
			result.Items = append(result.Items, items[end])
		}
	}
	if end < len(keys) {
		if start == end {
			return fail(consolecore.NewError(consolecore.CodeLimitExceeded, "One saved list entry exceeds the response budget.", "", consolecore.Details{LimitName: "responseBytes", LimitValue: defaultTraceResultBudget}, nil))
		}
		result.HasMore = true
		result.Continuation = persistentListContinuation(scope, keys[end-1])
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[listTracesResult]{}, err
	}
	return successResult(result, traceListText(result))
}

func handlePersistentRawRange(ctx context.Context, options ServerOptions, input traceRangeInput) (*mcp.CallToolResult, toolEnvelope[rangeResult], error) {
	namespace := input.destination(options.cloud)
	var snapshot traceanalysis.RawSnapshot
	var ref evidence.Reference
	var err error
	selectionID := input.UploadID
	if options.cloud && input.Source == retainedRunSource {
		if namespace == "" || input.TraceID == "" || input.UploadID != "" || input.Namespace != "" {
			return checkedDomainFailure[rangeResult](ctx, options, invalidTraceArgument("Select a retained run by source, applicationId and traceId."))
		}
		if options.persistent.Retained.OpenRaw == nil {
			return checkedDomainFailure[rangeResult](ctx, options, unavailableInspectionError(""))
		}
		selectionID = input.TraceID
		snapshot, ref, err = options.persistent.Retained.OpenRaw(ctx, namespace, input.TraceID)
	} else {
		if input.Source != savedUploadSource || namespace == "" || input.UploadID == "" || input.TraceID != "" {
			return checkedDomainFailure[rangeResult](ctx, options, invalidTraceArgument("Select a saved upload by source, destination and uploadId."))
		}
		if options.persistent.OpenRaw == nil {
			return checkedDomainFailure[rangeResult](ctx, options, unavailableInspectionError(""))
		}
		ref = evidence.ForSavedUpload(namespace)
		snapshot, err = options.persistent.OpenRaw(ctx, namespace, input.UploadID)
	}
	if err != nil {
		return checkedTraceFailure[rangeResult](ctx, options, err)
	}
	profile := "console"
	if options.cloud {
		profile = "cloud"
	}
	value, domain := traceanalysis.ReadPersistentRawRange(ctx, snapshot, profile, ref, selectionID, input.Start, input.Continuation, input.MaxBytes)
	if domain != nil {
		return checkedDomainFailure[rangeResult](ctx, options, domain)
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[rangeResult]{}, err
	}
	result := mapRangeResult(value, options)
	result.Evidence.UploadID = input.UploadID
	return successResult(result, traceRangeText(result))
}
