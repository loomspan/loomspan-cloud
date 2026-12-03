package mcpadapter

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceinventory"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func selectsSavedList(options ServerOptions, input listTracesInput) bool {
	return options.cloud || input.Namespace != "" || slices.Contains(input.Sources, traceinventory.EvidenceSource(savedUploadSource))
}

func (selection traceSelection) selectsSavedUpload(cloud bool) bool {
	return cloud || selection.Source != "" || selection.destination(false) != "" || selection.UploadID != ""
}

type savedListCursor struct {
	Scope [sha256.Size]byte `json:"scope"`
	After [sha256.Size]byte `json:"after"`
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
			uploadID := savedupload.IDForTrace(entry.TraceID)
			keys = append(keys, uploadID)
			items = append(items, traceInventoryItemDTO{
				UploadID: uploadID, EvidenceSources: []traceinventory.EvidenceSource{traceinventory.EvidenceSource(savedUploadSource)},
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
	start := 0
	if input.Continuation != "" {
		body, err := base64.RawURLEncoding.DecodeString(input.Continuation)
		var cursor savedListCursor
		if err != nil || len(input.Continuation) > maxTraceTokenLength || json.Unmarshal(body, &cursor) != nil || cursor.Scope != scope {
			return fail(consolecore.NewError(consolecore.CodeInvalidCursor, "The continuation does not match this saved list.", "", consolecore.Details{}, nil))
		}
		anchor := slices.IndexFunc(keys, func(key string) bool { return sha256.Sum256([]byte(key)) == cursor.After })
		if anchor < 0 {
			return fail(consolecore.NewError(consolecore.CodeStaleCursor, "The saved collection changed. Start the list again.", "", consolecore.Details{}, nil))
		}
		start = anchor + 1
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
		body, _ := json.Marshal(savedListCursor{Scope: scope, After: sha256.Sum256([]byte(keys[end-1]))})
		result.HasMore = true
		result.Continuation = base64.RawURLEncoding.EncodeToString(body)
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[listTracesResult]{}, err
	}
	return successResult(result, traceListText(result))
}

func handlePersistentRawRange(ctx context.Context, options ServerOptions, input traceRangeInput) (*mcp.CallToolResult, toolEnvelope[rangeResult], error) {
	namespace := input.destination(options.cloud)
	if input.Source != savedUploadSource || namespace == "" || input.UploadID == "" || input.TraceID != "" {
		return checkedDomainFailure[rangeResult](ctx, options, invalidTraceArgument("Select a saved upload by source, destination and uploadId."))
	}
	if options.persistent.OpenRaw == nil {
		return checkedDomainFailure[rangeResult](ctx, options, unavailableInspectionError(""))
	}
	snapshot, err := options.persistent.OpenRaw(ctx, namespace, input.UploadID)
	if err != nil {
		return checkedTraceFailure[rangeResult](ctx, options, err)
	}
	profile := "console"
	if options.cloud {
		profile = "cloud"
	}
	value, domain := traceanalysis.ReadPersistentRawRange(ctx, snapshot, profile, evidence.ForSavedUpload(namespace), input.UploadID, input.Start, input.Continuation, input.MaxBytes)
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
