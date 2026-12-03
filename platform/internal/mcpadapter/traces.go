package mcpadapter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/diagnostics"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceinventory"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceresolution"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addTraceTools(server *mcp.Server, cloud bool, options func(context.Context) ServerOptions) {
	add := func(tool *mcp.Tool) { tool.Annotations = readOnlyAnnotations }
	listSchema := traceInputSchema[listTracesInput]()
	destinationSchema(listSchema, cloud, cloud)
	prepareListTracesSchema(listSchema, cloud)
	list := &mcp.Tool{Name: ListTracesToolName, Description: "Saved rows give uploadId. Omit local namespace for collections.", InputSchema: listSchema}
	if cloud {
		list.Description = "List saved uploads or retained runs in one application. Filter retained runs by root sessionId to find the traceId."
	}
	add(list)
	listOutput := traceListOutputSchema()
	if cloud {
		result := listOutput.Properties["result"]
		result.Properties["loading"] = compactBoolean()
	}
	addValidatedTool(server, list, listOutput, func(ctx context.Context, _ *mcp.CallToolRequest, input listTracesInput) (*mcp.CallToolResult, toolEnvelope[listTracesResult], error) {
		return handleListTraces(ctx, options(ctx), input)
	})
	getSchema := traceInputSchema[getTraceInput]()
	prepareTraceSelectionSchema(getSchema, cloud)
	nonblankBoundedString(getSchema, "traceId", maxTraceTokenLength)
	get := &mcp.Tool{Name: GetTraceToolName, Description: "Counts, outcome, completeness and Framework-accounted usage (native only).", InputSchema: getSchema}
	add(get)
	addValidatedTool(server, get, traceSummaryOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input getTraceInput) (*mcp.CallToolResult, toolEnvelope[getTraceResult], error) {
		return handleGetTrace(ctx, options(ctx), input)
	})
	planSchema := traceInputSchema[queryTracePlansInput]()
	prepareTraceSelectionSchema(planSchema, cloud)
	nonblankBoundedString(planSchema, "traceId", maxTraceTokenLength)
	boundedString(planSchema, "planId", maxTraceTokenLength)
	boundedInteger(planSchema, "pageSize", 1, 64)
	boundedString(planSchema, "continuation", maxTraceTokenLength)
	plans := &mcp.Tool{Name: QueryTracePlansToolName, Description: "Read plans in creation order or by planId. Continue unchanged.", InputSchema: planSchema}
	add(plans)
	addValidatedTool(server, plans, planQueryOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input queryTracePlansInput) (*mcp.CallToolResult, toolEnvelope[queryPlansResult], error) {
		return handleQueryTracePlans(ctx, options(ctx), input)
	})
	frameSchema := traceInputSchema[queryTraceFramesInput]()
	prepareTraceSelectionSchema(frameSchema, cloud)
	prepareQueryFramesSchema(frameSchema)
	frames := &mcp.Tool{Name: QueryTraceFramesToolName, Description: "Frame facts and Framework-accounted usage (native only). DETAILED adds timing and execution.", InputSchema: frameSchema}
	add(frames)
	addValidatedTool(server, frames, frameQueryOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input queryTraceFramesInput) (*mcp.CallToolResult, toolEnvelope[queryFramesResult], error) {
		return handleQueryTraceFrames(ctx, options(ctx), input)
	})
	recordSchema := traceInputSchema[queryTraceRecordsInput]()
	prepareTraceSelectionSchema(recordSchema, cloud)
	prepareQueryRecordsSchema(recordSchema)
	records := &mcp.Tool{Name: QueryTraceRecordsToolName, Description: "Read descriptors or literal matches. Inline content is bounded.", InputSchema: recordSchema}
	add(records)
	addValidatedToolWithExactOutput(server, records, recordQueryOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input queryTraceRecordsInput) (*mcp.CallToolResult, toolEnvelope[queryRecordsResult], error) {
		return handleQueryTraceRecords(ctx, options(ctx), input)
	})
	contentSchema := traceInputSchema[traceRangeInput]()
	prepareTraceSelectionSchema(contentSchema, cloud)
	prepareRangeSchema(contentSchema, true)
	content := &mcp.Tool{Name: ReadTraceContentToolName, Description: traceRangeDescription("Read an exact range of selected content."), InputSchema: contentSchema}
	add(content)
	addValidatedTool(server, content, rangeOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input traceRangeInput) (*mcp.CallToolResult, toolEnvelope[rangeResult], error) {
		return handleTraceRange(ctx, options(ctx), input, false)
	})
	rawSchema := traceInputSchema[traceRangeInput]()
	prepareTraceSelectionSchema(rawSchema, cloud)
	prepareRangeSchema(rawSchema, false)
	raw := &mcp.Tool{Name: ReadTraceArtifactToolName, Description: traceRangeDescription("Read NDJSON. Saved copies need no analysis."), InputSchema: rawSchema}
	if cloud {
		raw.Description = traceRangeDescription("Read original NDJSON. Use uploadId for SAVED_UPLOAD or traceId for RETAINED_RUN.")
	}
	add(raw)
	addValidatedTool(server, raw, rangeOutputSchema(), func(ctx context.Context, _ *mcp.CallToolRequest, input traceRangeInput) (*mcp.CallToolResult, toolEnvelope[rangeResult], error) {
		return handleTraceRange(ctx, options(ctx), input, true)
	})
}

func handleQueryTracePlans(ctx context.Context, options ServerOptions, input queryTracePlansInput) (*mcp.CallToolResult, toolEnvelope[queryPlansResult], error) {
	resolved, err := resolveTrace(ctx, options, input.traceSelection, input.TraceID, false)
	if err != nil {
		return checkedTraceFailure[queryPlansResult](ctx, options, err)
	}
	ctx = diagnostics.WithScope(ctx, string(resolved.Reference.TargetScope))
	if options.TraceAnalysis == nil {
		return checkedDomainFailure[queryPlansResult](ctx, options, unavailableInspectionError(""))
	}
	pageSize, pageDomain := tracePageSize(input.PageSize)
	if pageDomain != nil {
		return checkedDomainFailure[queryPlansResult](ctx, options, pageDomain)
	}
	admission := newPageAdmission()
	page, domain := options.TraceAnalysis.QueryPlans(ctx, resolved.Reference, traceanalysis.PlanQuery{Handle: resolved.Handle, PlanID: input.PlanID, PageSize: pageSize, Cursor: input.Continuation, Admit: func(summary traceanalysis.PlanSummary) bool {
		mapped := mapPlan(summary)
		return admission.admit(mapped, planFallbackLine(mapped))
	}})
	if domain != nil {
		return checkedDomainFailure[queryPlansResult](ctx, options, mapTraceAnalysisError(domain, resolved.Reference.Source, input.Continuation != "", false))
	}
	items := make([]planDTO, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, mapPlan(item))
	}
	result := queryPlansResult{Evidence: mapEvidence(page.Context, options), Items: items, HasMore: page.HasMore, Continuation: page.NextCursor}
	if resolved.Scope.ID != "" {
		if domain := publicationDomain(options, resolved.Scope); domain != nil {
			return checkedDomainFailure[queryPlansResult](ctx, options, domain)
		}
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[queryPlansResult]{}, err
	}
	return successResult(result, tracePlansText(result))
}

func prepareTraceSelectionSchema(schema *jsonschema.Schema, cloud bool) {
	destinationSchema(schema, cloud, cloud)
	schema.Required = slices.DeleteFunc(schema.Required, func(field string) bool { return field == "traceId" })
	if cloud {
		enumProperty(schema, "source", savedUploadSource, retainedRunSource)
		schema.Required = append(schema.Required, "source")
		schema.OneOf = []*jsonschema.Schema{
			{Required: []string{"uploadId"}, Properties: map[string]*jsonschema.Schema{"source": {Enum: []any{savedUploadSource}}}, Not: &jsonschema.Schema{Required: []string{"traceId"}}},
			{Required: []string{"traceId"}, Properties: map[string]*jsonschema.Schema{"source": {Enum: []any{retainedRunSource}}}, Not: &jsonschema.Schema{Required: []string{"uploadId"}}},
		}
		nonblankBoundedString(schema, "uploadId", maxTraceTokenLength)
	} else {
		enumProperty(schema, "source", savedUploadSource)
	}
}

func prepareListTracesSchema(schema *jsonschema.Schema, cloud bool) {
	enumProperty(schema, "order", traceinventory.OrderValues()...)
	sources := []string{savedUploadSource}
	if cloud {
		sources = append(sources, retainedRunSource)
		schema.Required = append(schema.Required, "sources")
		schema.Properties["sources"].Type = "array"
		schema.Properties["sources"].Types = nil
		for _, field := range []string{"outcomes", "entrySkill", "finalizedFrom", "finalizedTo", "acquiredFrom", "acquiredTo", "importedFrom", "importedTo", "order"} {
			delete(schema.Properties, field)
		}
	} else {
		sources = append(traceinventory.EvidenceSourceValues(), savedUploadSource)
	}
	arrayEnumProperty(schema, "sources", sources...)
	if cloud {
		one := 1
		schema.Properties["sources"].MaxItems = &one
		boundedString(schema, "sessionId", maxTraceTokenLength)
		schema.If = &jsonschema.Schema{Required: []string{"sessionId"}}
		schema.Then = &jsonschema.Schema{
			Properties: map[string]*jsonschema.Schema{"sources": compactArray(&jsonschema.Schema{Enum: []any{retainedRunSource}})},
			Not:        &jsonschema.Schema{Required: []string{"continuation"}},
		}
	}
	arrayEnumProperty(schema, "outcomes", traceanalysis.TraceOutcomeValues()...)
	boundedInteger(schema, "pageSize", 1, 64)
	boundedString(schema, "continuation", maxTraceTokenLength)
}

func prepareQueryFramesSchema(schema *jsonschema.Schema) {
	nonblankBoundedString(schema, "traceId", maxTraceTokenLength)
	enumProperty(schema, "order", traceanalysis.FrameOrderValues()...)
	enumProperty(schema, "projection", traceanalysis.FrameProjectionValues()...)
	nestedEnumProperty(schema, "filter", "frameType", traceanalysis.FrameTypeValues()...)
	nestedEnumProperty(schema, "filter", "outcome", traceanalysis.FrameOutcomeValues()...)
	nestedEnumProperty(schema, "filter", "validationStatus", traceanalysis.ValidationStatusValues()...)
	if filter := schema.Properties["filter"]; filter != nil {
		if minimum := filter.Properties["minDirectRetries"]; minimum != nil {
			minimumValue := float64(1)
			minimum.Type = "integer"
			minimum.Types = nil
			minimum.Minimum = &minimumValue
			minimum.Description = "Minimum directRetryCount; counts later attempts explicitly attributed to the exact frame"
		}
	}
	boundedInteger(schema, "pageSize", 1, 64)
	boundedString(schema, "continuation", maxTraceTokenLength)
}

func prepareQueryRecordsSchema(schema *jsonschema.Schema) {
	nonblankBoundedString(schema, "traceId", maxTraceTokenLength)
	enumProperty(schema, "representation", traceanalysis.RecordRepresentationValues()...)
	nestedArrayEnumProperty(schema, "filter", "types", traceanalysis.RecordTypeValues()...)
	nestedEnumProperty(schema, "filter", "validationStatus", traceanalysis.ValidationStatusValues()...)
	boundedInteger(schema, "pageSize", 1, 64)
	boundedString(schema, "continuation", maxTraceTokenLength)
}

func traceRangeDescription(prefix string) string {
	return fmt.Sprintf("%s The default is %d bytes and the maximum is %d source bytes.", prefix, defaultTraceRangeBytes, maxTraceRangeBytes)
}

func setStringEnum(schema *jsonschema.Schema, values ...string) {
	if schema == nil {
		return
	}
	schema.Enum = make([]any, len(values))
	for i, value := range values {
		schema.Enum[i] = value
	}
}

func arrayEnumProperty(schema *jsonschema.Schema, name string, values ...string) {
	if property := schema.Properties[name]; property != nil {
		setStringEnum(property.Items, values...)
		one, maximum := 1, len(values)
		property.MinItems, property.MaxItems, property.UniqueItems = &one, &maximum, true
	}
}

func nestedArrayEnumProperty(schema *jsonschema.Schema, parent, name string, values ...string) {
	if object := schema.Properties[parent]; object != nil {
		arrayEnumProperty(object, name, values...)
	}
}

func nestedEnumProperty(schema *jsonschema.Schema, parent, name string, values ...string) {
	if object := schema.Properties[parent]; object != nil {
		enumProperty(object, name, values...)
	}
}

func prepareRangeSchema(schema *jsonschema.Schema, payload bool) {
	nonblankBoundedString(schema, "traceId", maxTraceTokenLength)
	boundedString(schema, "continuation", maxTraceTokenLength)
	boundedInteger(schema, "start", 0, float64(^uint64(0)>>1))
	boundedInteger(schema, "maxBytes", 1, maxTraceRangeBytes)
	atMostOne(schema, "start", "continuation")
	if payload {
		schema.Required = append(schema.Required, "contentRef")
		boundedString(schema, "contentRef", maxTraceTokenLength)
	} else {
		delete(schema.Properties, "contentRef")
	}
}

func handleListTraces(ctx context.Context, options ServerOptions, input listTracesInput) (*mcp.CallToolResult, toolEnvelope[listTracesResult], error) {
	if options.cloud && len(input.Sources) == 1 && string(input.Sources[0]) == retainedRunSource {
		return handleRetainedTraceList(ctx, options, input)
	}
	if selectsSavedList(options, input) {
		return handleSavedTraceList(ctx, options, input)
	}
	if options.TraceInventory == nil {
		return checkedDomainFailure[listTracesResult](ctx, options, unavailableInspectionError(""))
	}
	query := traceinventoryQuery(input)
	admission := newPageAdmission()
	query.Admit = func(entry traceinventory.Entry) bool {
		mapped := mapInventoryEntry(entry)
		return admission.admit(mapped, traceInventoryFallbackLine(mapped))
	}
	result, domain := options.TraceInventory.List(ctx, query)
	if domain != nil {
		return checkedDomainFailure[listTracesResult](ctx, options, domain)
	}
	mapped := mapInventory(result)
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[listTracesResult]{}, err
	}
	return successResult(mapped, traceListText(mapped))
}

func traceinventoryQuery(input listTracesInput) traceinventory.Query {
	return traceinventory.Query{PageSize: input.PageSize, Continuation: input.Continuation, Sources: input.Sources, Outcomes: input.Outcomes, EntrySkill: input.EntrySkill, SessionID: input.SessionID, FinalizedFrom: input.FinalizedFrom, FinalizedTo: input.FinalizedTo, AcquiredFrom: input.AcquiredFrom, AcquiredTo: input.AcquiredTo, ImportedFrom: input.ImportedFrom, ImportedTo: input.ImportedTo, Order: input.Order}
}

func handleGetTrace(ctx context.Context, options ServerOptions, input getTraceInput) (*mcp.CallToolResult, toolEnvelope[getTraceResult], error) {
	resolved, err := resolveTrace(ctx, options, input.traceSelection, input.TraceID, true)
	if err != nil {
		return checkedTraceFailure[getTraceResult](ctx, options, err)
	}
	ctx = diagnostics.WithScope(ctx, string(resolved.Reference.TargetScope))
	if options.TraceAnalysis == nil {
		return checkedDomainFailure[getTraceResult](ctx, options, unavailableInspectionError(""))
	}
	summary, domain := options.TraceAnalysis.GetSummary(ctx, resolved.Reference, traceanalysis.SummaryRequest{Handle: resolved.Handle})
	if domain != nil {
		return checkedDomainFailure[getTraceResult](ctx, options, mapTraceAnalysisError(domain, resolved.Reference.Source, false, false))
	}
	result := getTraceResult{Evidence: mapEvidence(summary.Context, options), Summary: mapSummary(summary)}
	if resolved.entry != nil {
		result.Evidence.TraceID = resolved.entry.TraceID
		result.SizeBytes = &resolved.entry.SizeBytes
		result.ConfirmedAt = &resolved.entry.ConfirmedAt
	}
	if resolved.Scope.ID != "" {
		if domain := publicationDomain(options, resolved.Scope); domain != nil {
			return checkedDomainFailure[getTraceResult](ctx, options, domain)
		}
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[getTraceResult]{}, err
	}
	return successResult(result, traceSummaryText(result))
}

func handleQueryTraceFrames(ctx context.Context, options ServerOptions, input queryTraceFramesInput) (*mcp.CallToolResult, toolEnvelope[queryFramesResult], error) {
	resolved, err := resolveTrace(ctx, options, input.traceSelection, input.TraceID, false)
	if err != nil {
		return checkedTraceFailure[queryFramesResult](ctx, options, err)
	}
	ctx = diagnostics.WithScope(ctx, string(resolved.Reference.TargetScope))
	if options.TraceAnalysis == nil {
		return checkedDomainFailure[queryFramesResult](ctx, options, unavailableInspectionError(""))
	}
	pageSize, pageDomain := tracePageSize(input.PageSize)
	if pageDomain != nil {
		return checkedDomainFailure[queryFramesResult](ctx, options, pageDomain)
	}
	projection := input.Projection
	if projection == "" {
		projection = traceanalysis.FrameProjectionCompact
	}
	admission := newPageAdmission()
	page, domain := options.TraceAnalysis.QueryFrames(ctx, resolved.Reference, traceanalysis.FrameQuery{Handle: resolved.Handle, Filter: input.Filter, Order: input.Order, Projection: input.Projection, PageSize: pageSize, Cursor: input.Continuation, Admit: func(summary traceanalysis.FrameSummary) bool {
		mapped := mapFrame(summary, projection)
		return admission.admit(mapped, frameFallbackLine(mapped, projection))
	}})
	if domain != nil {
		return checkedDomainFailure[queryFramesResult](ctx, options, mapTraceAnalysisError(domain, resolved.Reference.Source, input.Continuation != "", false))
	}
	items := make([]frameDTO, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, mapFrame(item, projection))
	}
	result := queryFramesResult{Evidence: mapEvidence(page.Context, options), Projection: string(projection), Items: items, HasMore: page.HasMore, Continuation: page.NextCursor}
	if resolved.Scope.ID != "" {
		if domain := publicationDomain(options, resolved.Scope); domain != nil {
			return checkedDomainFailure[queryFramesResult](ctx, options, domain)
		}
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[queryFramesResult]{}, err
	}
	return successResult(result, traceFramesText(result))
}

func handleQueryTraceRecords(ctx context.Context, options ServerOptions, input queryTraceRecordsInput) (*mcp.CallToolResult, toolEnvelope[queryRecordsResult], error) {
	resolved, err := resolveTrace(ctx, options, input.traceSelection, input.TraceID, false)
	if err != nil {
		return checkedTraceFailure[queryRecordsResult](ctx, options, err)
	}
	ctx = diagnostics.WithScope(ctx, string(resolved.Reference.TargetScope))
	if options.TraceAnalysis == nil {
		return checkedDomainFailure[queryRecordsResult](ctx, options, unavailableInspectionError(""))
	}
	pageSize, pageDomain := tracePageSize(input.PageSize)
	if pageDomain != nil {
		return checkedDomainFailure[queryRecordsResult](ctx, options, pageDomain)
	}
	if input.Filter.LiteralText != "" {
		searcher, ok := options.TraceAnalysis.(interface {
			Search(context.Context, evidence.Reference, traceanalysis.SearchQuery) (traceanalysis.SearchPage, *consolecore.Error)
		})
		if !ok {
			return checkedDomainFailure[queryRecordsResult](ctx, options, unavailableInspectionError(""))
		}
		admission := newPageAdmission()
		searchContentIDs := map[string]string{}
		nextSearchContentID := 1
		page, searchDomain := searcher.Search(ctx, resolved.Reference, traceanalysis.SearchQuery{Handle: resolved.Handle, Text: input.Filter.LiteralText, Filter: input.Filter, PageSize: pageSize, Cursor: input.Continuation, Admit: func(match traceanalysis.SearchResult, contentRef string) bool {
			contentID := ""
			newDescriptor := false
			if contentRef != "" {
				contentID = searchContentIDs[contentRef]
				if contentID == "" {
					contentID = fmt.Sprintf("c%d", nextSearchContentID)
					newDescriptor = true
				}
			}
			mapped := searchMatchDTO{match.Sequence, match.RecordType, match.FrameID, match.MatchOffset, match.MatchLength, match.SearchedField, contentID}
			candidate := struct {
				Match      searchMatchDTO              `json:"match"`
				Descriptor *searchContentDescriptorDTO `json:"descriptor,omitempty"`
			}{Match: mapped}
			if newDescriptor {
				candidate.Descriptor = &searchContentDescriptorDTO{ContentID: contentID, ContentRef: contentRef}
			}
			fallback := searchMatchFallbackLine(mapped)
			if candidate.Descriptor != nil {
				fallback += searchDescriptorFallbackLine(*candidate.Descriptor)
			}
			if !admission.admit(candidate, fallback) {
				return false
			}
			if newDescriptor {
				searchContentIDs[contentRef] = contentID
				nextSearchContentID++
			}
			return true
		}})
		if searchDomain != nil {
			return checkedDomainFailure[queryRecordsResult](ctx, options, mapTraceAnalysisError(searchDomain, resolved.Reference.Source, input.Continuation != "", false))
		}
		matches := make([]searchMatchDTO, 0, len(page.Items))
		for _, m := range page.Items {
			matches = append(matches, searchMatchDTO{m.Sequence, m.RecordType, m.FrameID, m.MatchOffset, m.MatchLength, m.SearchedField, m.ContentID})
		}
		descriptors := make([]searchContentDescriptorDTO, 0, len(page.ContentDescriptors))
		for _, descriptor := range page.ContentDescriptors {
			descriptors = append(descriptors, searchContentDescriptorDTO{ContentID: descriptor.ContentID, ContentRef: descriptor.ContentRef})
		}
		limitations := make([]traceLimitationDTO, 0, len(page.SearchLimitations))
		for _, limitation := range page.SearchLimitations {
			limitations = append(limitations, traceLimitationDTO{Code: limitation.Code, Message: limitation.Message})
		}
		result := queryRecordsResult{Evidence: mapEvidence(page.Context, options), Matches: matches, ContentDescriptors: &descriptors, Search: &searchCoverageDTO{Query: input.Filter.LiteralText, CaseSensitive: true, Representation: "LOGICAL", SearchedFields: []string{"metadata", "content"}, SemanticContentCoverage: "AVAILABLE_COMPLETE_TEXT", WorkComplete: !page.HasMore, Limitations: limitations}, HasMore: page.HasMore, Continuation: page.NextCursor}
		if resolved.Scope.ID != "" {
			if domain := publicationDomain(options, resolved.Scope); domain != nil {
				return checkedDomainFailure[queryRecordsResult](ctx, options, domain)
			}
		}
		if err := authenticationGenerationError(ctx, options); err != nil {
			return nil, toolEnvelope[queryRecordsResult]{}, err
		}
		return successResult(result, traceRecordsText(result))
	}
	admission := newPageAdmission()
	if input.InlineContent {
		admission = newInlineRecordPageAdmission(input.TraceID)
	}
	page, domain := options.TraceAnalysis.QueryRecords(ctx, resolved.Reference, traceanalysis.RecordQuery{Handle: resolved.Handle, Filter: input.Filter, Representation: input.Representation, InlineContent: input.InlineContent, PageSize: pageSize, Cursor: input.Continuation, Admit: func(summary traceanalysis.RecordSummary) bool {
		mapped := mapRecord(summary)
		return admission.admit(mapped, recordFallbackLine(mapped))
	}})
	if domain != nil {
		return checkedDomainFailure[queryRecordsResult](ctx, options, mapTraceAnalysisError(domain, resolved.Reference.Source, input.Continuation != "", false))
	}
	items := make([]recordDTO, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, mapRecord(item))
	}
	result := queryRecordsResult{Evidence: mapEvidence(page.Context, options), Items: items, HasMore: page.HasMore, Continuation: page.NextCursor}
	if resolved.Scope.ID != "" {
		if domain := publicationDomain(options, resolved.Scope); domain != nil {
			return checkedDomainFailure[queryRecordsResult](ctx, options, domain)
		}
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[queryRecordsResult]{}, err
	}
	return successResult(result, traceRecordsText(result))
}

func handleTraceRange(ctx context.Context, options ServerOptions, input traceRangeInput, raw bool) (*mcp.CallToolResult, toolEnvelope[rangeResult], error) {
	if raw && input.selectsPersistentTrace(options.cloud) {
		return handlePersistentRawRange(ctx, options, input)
	}
	resolved, err := resolveTrace(ctx, options, input.traceSelection, input.TraceID, false)
	if err != nil {
		return checkedTraceFailure[rangeResult](ctx, options, err)
	}
	ctx = diagnostics.WithScope(ctx, string(resolved.Reference.TargetScope))
	if options.TraceAnalysis == nil {
		return checkedDomainFailure[rangeResult](ctx, options, unavailableInspectionError(""))
	}
	if input.Start != nil && input.Continuation != "" {
		return checkedDomainFailure[rangeResult](ctx, options, invalidTraceArgument("Supply start or continuation, not both."))
	}
	start := int64(0)
	if input.Start != nil {
		start = *input.Start
		if start < 0 {
			return checkedDomainFailure[rangeResult](ctx, options, invalidTraceArgument("Range start must not be negative."))
		}
	}
	req := traceanalysis.RangeRequest{Handle: resolved.Handle, Start: start, ContinueCursor: input.Continuation, MaxBytes: input.MaxBytes, ContentRef: input.ContentRef}
	var value traceanalysis.ByteRangeResult
	var domain *consolecore.Error
	if raw {
		if input.ContentRef != "" {
			return checkedDomainFailure[rangeResult](ctx, options, invalidTraceArgument("Raw artifact reads do not accept contentRef."))
		}
		value, domain = options.TraceAnalysis.ReadRawArtifactRange(ctx, resolved.Reference, req)
	} else {
		if input.ContentRef == "" {
			return checkedDomainFailure[rangeResult](ctx, options, invalidTraceArgument("A contentRef is required."))
		}
		value, domain = options.TraceAnalysis.ReadContentRange(ctx, resolved.Reference, req)
	}
	if domain != nil {
		return checkedDomainFailure[rangeResult](ctx, options, mapTraceAnalysisError(domain, resolved.Reference.Source, input.Continuation != "", !raw))
	}
	result := mapRangeResult(value, options)
	if resolved.Scope.ID != "" {
		if domain := publicationDomain(options, resolved.Scope); domain != nil {
			return checkedDomainFailure[rangeResult](ctx, options, domain)
		}
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, toolEnvelope[rangeResult]{}, err
	}
	return successResult(result, traceRangeText(result))
}

func mapRangeResult(value traceanalysis.ByteRangeResult, options ServerOptions) rangeResult {
	return rangeResult{Evidence: mapEvidence(value.Context, options), ActualStart: value.ActualStart, ActualEnd: value.ActualEnd, TotalLength: value.TotalLength, ContentType: value.ContentType, Encoding: string(value.Encoding), Content: rangeContent(value), HasMore: value.HasMore, Continuation: value.NextCursor}
}

func traceRangeText(result rangeResult) string {
	var builder strings.Builder
	// Reserve the content plus modest fixed metadata headroom. Building the
	// mechanical JSON directly avoids reflecting over and copying a 16 MiB
	// selected range before the SDK performs its own structured serialization.
	builder.Grow(len(result.Content) + 512)
	evidence, _ := json.Marshal(result.Evidence)
	builder.WriteString(`{"evidence":`)
	builder.Write(evidence)
	builder.WriteString(`,"actualStart":`)
	builder.WriteString(strconv.FormatInt(result.ActualStart, 10))
	builder.WriteString(`,"actualEnd":`)
	builder.WriteString(strconv.FormatInt(result.ActualEnd, 10))
	builder.WriteString(`,"totalLength":`)
	builder.WriteString(strconv.FormatInt(result.TotalLength, 10))
	builder.WriteString(`,"contentType":`)
	writeJSONString(&builder, result.ContentType)
	builder.WriteString(`,"encoding":`)
	writeJSONString(&builder, result.Encoding)
	builder.WriteString(`,"content":`)
	writeJSONString(&builder, result.Content)
	builder.WriteString(`,"hasMore":`)
	builder.WriteString(strconv.FormatBool(result.HasMore))
	if result.Continuation != "" {
		builder.WriteString(`,"continuation":`)
		writeJSONString(&builder, result.Continuation)
	}
	builder.WriteString("}\n")
	return builder.String()
}

func writeJSONString(builder *strings.Builder, value string) {
	const hex = "0123456789abcdef"
	builder.WriteByte('"')
	start := 0
	for index := 0; index < len(value); index++ {
		if value[index] >= utf8.RuneSelf {
			r, size := utf8.DecodeRuneInString(value[index:])
			if r == utf8.RuneError && size == 1 {
				builder.WriteString(value[start:index])
				builder.WriteString(`\ufffd`)
				start = index + 1
				continue
			}
			index += size - 1
			continue
		}
		var escaped string
		switch value[index] {
		case '"':
			escaped = `\"`
		case '\\':
			escaped = `\\`
		case '\b':
			escaped = `\b`
		case '\f':
			escaped = `\f`
		case '\n':
			escaped = `\n`
		case '\r':
			escaped = `\r`
		case '\t':
			escaped = `\t`
		default:
			if value[index] >= 0x20 {
				continue
			}
			builder.WriteString(value[start:index])
			builder.WriteString(`\u00`)
			builder.WriteByte(hex[value[index]>>4])
			builder.WriteByte(hex[value[index]&0x0f])
			start = index + 1
			continue
		}
		builder.WriteString(value[start:index])
		builder.WriteString(escaped)
		start = index + 1
	}
	builder.WriteString(value[start:])
	builder.WriteByte('"')
}

type resolvedTrace struct {
	traceresolution.Resolved
	entry *savedupload.Entry
}

func resolveTrace(ctx context.Context, options ServerOptions, selection traceSelection, traceID string, explicit bool) (resolvedTrace, error) {
	namespace := selection.destination(options.cloud)
	if options.cloud && selection.Source == retainedRunSource {
		if namespace == "" || selection.UploadID != "" || traceID == "" || selection.Namespace != "" {
			return resolvedTrace{}, invalidTraceArgument("Select a retained run by source, applicationId and traceId.")
		}
		if options.persistent.Retained.Resolve == nil {
			return resolvedTrace{}, unavailableInspectionError("")
		}
		ref, handle, err := options.persistent.Retained.Resolve(ctx, namespace, traceID, explicit)
		return resolvedTrace{Resolved: traceresolution.Resolved{Reference: ref, Handle: handle}}, err
	}
	if selection.selectsPersistentTrace(options.cloud) {
		if selection.Source != savedUploadSource || namespace == "" || selection.UploadID == "" || traceID != "" {
			return resolvedTrace{}, invalidTraceArgument("Select a saved upload by source, destination and uploadId.")
		}
		if options.persistent.Resolve == nil {
			return resolvedTrace{}, unavailableInspectionError("")
		}
		ref, handle, entry, err := options.persistent.Resolve(ctx, namespace, selection.UploadID)
		if err != nil {
			return resolvedTrace{}, err
		}
		return resolvedTrace{Resolved: traceresolution.Resolved{Reference: ref, Handle: handle}, entry: &entry}, nil
	}
	if options.TraceResolver == nil {
		return resolvedTrace{}, consolecore.NewError(consolecore.CodeTraceUnavailable, "Trace evidence is unavailable. Retry inspection by traceId after the evidence or target becomes available.", "", consolecore.Details{}, nil)
	}
	resolved, domain := options.TraceResolver.Resolve(ctx, traceID)
	return resolvedTrace{Resolved: resolved}, savedDomain(domain)
}

func checkedTraceFailure[T any](ctx context.Context, options ServerOptions, err error) (*mcp.CallToolResult, toolEnvelope[T], error) {
	var domain *consolecore.Error
	if errors.As(err, &domain) {
		return checkedDomainFailure[T](ctx, options, domain)
	}
	return nil, toolEnvelope[T]{}, err
}
func invalidTraceArgument(message string) *consolecore.Error {
	return consolecore.NewError(consolecore.CodeInvalidArgument, message, "", consolecore.Details{}, nil)
}

func mapTraceAnalysisError(domain *consolecore.Error, source evidence.Source, continuation, payload bool) *consolecore.Error {
	if domain == nil {
		return nil
	}
	selector := "traceId"
	if source == evidence.SourceSavedUpload {
		selector = "uploadId"
	}
	if domain.Code == consolecore.CodeArtifactExpired {
		return consolecore.NewError(consolecore.CodeTraceUnavailable, "Trace evidence is unavailable. Retry inspection by "+selector+" after the evidence or target becomes available.", "", consolecore.Details{}, domain)
	}
	if continuation && domain.Code == consolecore.CodeInvalidCursor {
		return consolecore.NewError(consolecore.CodeInvalidCursor, "The continuation is stale or invalid. Restart this query by "+selector+".", "", consolecore.Details{}, domain)
	}
	if payload && domain.Code == consolecore.CodeInvalidArgument && strings.Contains(strings.ToLower(domain.Message), "content reference") {
		return consolecore.NewError(consolecore.CodeInvalidArgument, "The content reference is stale or invalid. Re-query the relevant record descriptor by "+selector+".", "", consolecore.Details{}, domain)
	}
	return domain
}

func tracePageSize(value int) (int, *consolecore.Error) {
	if value == 0 {
		return maxMCPPageSize, nil
	}
	if value < 1 || value > maxMCPPageSize {
		return 0, invalidTraceArgument("Page size must be from 1 through 64.")
	}
	return value, nil
}

func mapInventory(value traceinventory.Result) listTracesResult {
	out := listTracesResult{ObservedAt: value.ObservedAt, Items: []traceInventoryItemDTO{}, Complete: value.Complete, Limitations: []traceLimitationDTO{}, HasMore: value.HasMore, Continuation: value.Continuation}
	for _, limitation := range value.Limitations {
		out.Limitations = append(out.Limitations, traceLimitationDTO{Code: string(limitation.Code), Message: limitation.Message})
	}
	for _, x := range value.Items {
		out.Items = append(out.Items, mapInventoryEntry(x))
	}
	return out
}
func mapInventoryEntry(x traceinventory.Entry) traceInventoryItemDTO {
	return traceInventoryItemDTO{TraceID: x.TraceID, EvidenceSources: x.EvidenceSources, SessionID: x.SessionID, EntrySkill: x.EntrySkill, Outcome: x.Outcome, FinalizedAt: x.FinalizedAt, AcquiredAt: x.AcquiredAt, ImportedAt: x.ImportedAt, Ambiguous: x.Ambiguous}
}
func mapEvidence(value traceanalysis.TraceContext, options ServerOptions) evidenceDTO {
	mapped := evidenceDTO{TraceID: value.TraceID, SessionID: value.SessionID, ObservedAt: options.Now().UTC()}
	if value.Evidence.Source == evidence.SourceSavedUpload {
		mapped.TraceID = ""
		mapped.Source = string(value.Evidence.Source)
		if value.TraceID != "" {
			mapped.UploadID = savedupload.IDForTrace(value.TraceID)
		}
		mapped.destinationInput = destinationFields(options.cloud, value.Evidence.SavedNamespace)
	}
	if value.Evidence.Source == evidence.SourceRetainedRun {
		mapped.Source = retainedRunSource
		mapped.TraceID = value.Evidence.Retained.TraceID
		mapped.SessionID = value.Evidence.Retained.SessionID
		mapped.ApplicationID = value.Evidence.Retained.Namespace
	}
	return mapped
}
func mapSummary(x traceanalysis.TraceSummary) traceSummaryDTO {
	recordCounts := make(map[string]int64, len(x.RecordCountsByType))
	for recordType, count := range x.RecordCountsByType {
		recordCounts[string(recordType)] = count
	}
	return traceSummaryDTO{EntrySkill: x.EntrySkill, GenerationID: x.GenerationID, EntryNamespace: x.EntryNamespace, NamespaceGenerationIDs: maps.Clone(x.NamespaceGenerationIDs), Outcome: x.Outcome, TerminalFailureID: x.TerminalFailureID, ConfiguredLimits: x.ConfiguredLimits, RecordCount: x.RecordCount, RecordCountsByType: recordCounts, FrameCount: x.FrameCount, PlanCount: x.PlanCount, AttemptCount: x.AttemptCount, RetryCount: x.RetryCount, ValidationCount: x.ValidationCount, FailureCount: x.FailureCount, PayloadCount: x.PayloadCount, GapCount: x.GapCount, UncertaintyCount: x.UncertaintyCount, RootFrameIDs: nonNil(x.RootFrameIDs), AttributedUsage: usageValue(x.AttributedUsage), TerminalUsage: usageValue(x.TerminalUsage), UnattributedUsage: usageValue(x.UnattributedUsage), UnframedAttributedUsage: usageValue(x.UnframedAttributed), UsageComplete: x.UsageComplete}
}
func mapPlan(x traceanalysis.PlanSummary) planDTO {
	tasks := make([]planTaskDTO, 0, len(x.Tasks))
	for _, t := range x.Tasks {
		tasks = append(tasks, planTaskDTO{StepNumber: t.StepNumber, TaskID: t.TaskID, Title: t.Title, Status: t.Status, CapabilityName: t.CapabilityName, Intent: t.Intent, DependsOn: nonNil(t.DependsOn), ExpectedOutputs: nonNil(t.ExpectedOutputs), ParallelGroup: t.ParallelGroup, Note: t.Note, AssignedFrameID: t.AssignedFrameID, EffectiveConcurrency: t.EffectiveConcurrency, FailureIDs: nonNil(t.FailureIDs)})
	}
	units := make([]planExecutionUnitDTO, 0, len(x.ExecutionUnits))
	for _, u := range x.ExecutionUnits {
		units = append(units, planExecutionUnitDTO{Position: u.Position, ParallelGroup: u.ParallelGroup, TaskIDs: nonNil(u.TaskIDs), EffectiveConcurrency: u.EffectiveConcurrency, ObservedOverlap: u.ObservedOverlap})
	}
	transitions := make([]planTransitionDTO, 0, len(x.Transitions))
	for _, t := range x.Transitions {
		transitions = append(transitions, planTransitionDTO{Sequence: t.Sequence, Kind: t.Kind, TaskIDs: nonNil(t.TaskIDs), ParallelGroup: t.ParallelGroup, EffectiveConcurrency: t.EffectiveConcurrency, Outcome: t.Outcome})
	}
	return planDTO{PlanID: x.PlanID, CapabilityName: x.CapabilityName, CreatedAt: x.CreatedAt, Status: x.Status, CreationSequence: x.CreationSequence, TraceRootFrameID: x.TraceRootFrameID, MissionFrameID: x.MissionFrameID, PlanningFrameID: x.PlanningFrameID, AttemptID: x.AttemptID, RetrySequenceID: x.RetrySequenceID, Tasks: tasks, ExecutionUnits: units, Transitions: transitions}
}
func mapFrame(x traceanalysis.FrameSummary, projection traceanalysis.FrameProjection) frameDTO {
	out := frameDTO{FrameID: x.FrameID, ParentFrameID: x.ParentFrameID, ChildFrameIDs: nonNil(x.ChildFrameIDs), FrameType: x.FrameType, Route: x.Route, detailed: projection == traceanalysis.FrameProjectionDetailed}
	if projection == traceanalysis.FrameProjectionDetailed {
		out.PlanID, out.TaskID, out.StepNumber, out.ParallelGroup, out.EffectiveConcurrency = x.PlanID, x.TaskID, x.StepNumber, x.ParallelGroup, x.EffectiveConcurrency
		out.OpenedTimestampMillis, out.InclusiveDurationMillis, out.Outcome = x.OpenedTimestampMillis, x.InclusiveDurationMillis, x.Outcome
		out.ClosedTimestampMillis, out.SelfDurationMillis = x.ClosedTimestampMillis, x.SelfDurationMillis
		out.DirectUsageComplete, out.DescendantUsageComplete, out.InclusiveUsageComplete = x.DirectUsageComplete, x.DescendantUsageComplete, x.InclusiveUsageComplete
		out.DirectAttemptCount, out.DirectRetryCount = x.DirectAttemptCount, x.DirectRetryCount
		out.DirectValidationCount, out.DirectFailureCount = x.DirectValidationCount, x.DirectFailureCount
		out.GapCount, out.UncertaintyCount = x.GapCount, x.UncertaintyCount
		out.SkillNames, out.AttemptIDs, out.RetrySequenceIDs = nonNil(x.SkillNames), nonNil(x.AttemptIDs), nonNil(x.RetrySequenceIDs)
		out.ValidationStatuses, out.FailureIDs = nonNil(x.ValidationStatuses), nonNil(x.FailureIDs)
		out.GapKinds, out.UncertaintyKinds = nonNil(x.GapKinds), nonNil(x.UncertaintyKinds)
	}
	if projection == traceanalysis.FrameProjectionDetailed {
		d, u, i := usageValue(x.DirectUsage), usageValue(x.DescendantUsage), usageValue(x.InclusiveUsage)
		out.DirectUsage = &d
		out.DescendantUsage = &u
		out.InclusiveUsage = &i
	}
	return out
}

func (value frameDTO) MarshalJSON() ([]byte, error) {
	type alias frameDTO
	if !value.detailed {
		return json.Marshal(alias(value))
	}
	body, err := json.Marshal(alias(value))
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	fields["planId"] = value.PlanID
	fields["taskId"] = value.TaskID
	fields["stepNumber"] = value.StepNumber
	fields["parallelGroup"] = value.ParallelGroup
	fields["effectiveConcurrency"] = value.EffectiveConcurrency
	fields["openedTimestampMillis"] = value.OpenedTimestampMillis
	fields["directAttemptCount"] = value.DirectAttemptCount
	fields["directRetryCount"] = value.DirectRetryCount
	fields["directValidationCount"] = value.DirectValidationCount
	fields["directFailureCount"] = value.DirectFailureCount
	fields["gapCount"] = value.GapCount
	fields["uncertaintyCount"] = value.UncertaintyCount
	fields["skillNames"] = nonNil(value.SkillNames)
	fields["attemptIds"] = nonNil(value.AttemptIDs)
	fields["retrySequenceIds"] = nonNil(value.RetrySequenceIDs)
	fields["validationStatuses"] = nonNil(value.ValidationStatuses)
	fields["failureIds"] = nonNil(value.FailureIDs)
	fields["gapKinds"] = nonNil(value.GapKinds)
	fields["uncertaintyKinds"] = nonNil(value.UncertaintyKinds)
	return json.Marshal(fields)
}
func mapRecord(x traceanalysis.RecordSummary) recordDTO {
	out := recordDTO{Sequence: x.Sequence, Type: x.Type, FailureID: x.FailureID, ValidationStatus: x.ValidationStatus, FrameID: x.FrameID, ParentFrameID: x.ParentFrameID, FrameType: x.FrameType, Route: x.Route, TimestampMillis: x.TimestampMillis, Representation: x.Representation, Attempts: []attemptDTO{}, Retries: []retryDTO{}, Validations: []validationDTO{}, Failures: []failureDTO{}}
	out.ExecutingNamespace = x.ExecutingNamespace
	out.ExecutingGenerationID = x.ExecutingGenerationID
	out.ResultForwarding = x.Facts.ResultForwarding
	out.ResultAssembly = x.Facts.ResultAssembly
	if x.Facts.Plan != nil {
		out.Plan = &planReferenceDTO{PlanID: x.Facts.Plan.PlanID, CapabilityName: x.Facts.Plan.CapabilityName}
	}
	for _, a := range x.Facts.Attempts {
		out.Attempts = append(out.Attempts, attemptDTO{a.RetrySequenceID, a.AttemptID, a.AttemptNumber, a.AttemptReason, a.ProviderAttemptNumber, a.Outcome, a.FailureClassification, a.FailureCategory, a.RetryDecision, a.RetryDelayMillis, a.RetryDelaySource, a.HTTPStatus, a.ProviderErrorType, a.ProviderErrorCode, a.ContentRef, usageValue(a.Usage), a.UsageComplete})
	}
	for _, r := range x.Facts.Retries {
		out.Retries = append(out.Retries, retryDTO{r.RetrySequenceID, usageValue(r.Usage), r.UsageComplete})
	}
	for _, v := range x.Facts.Validations {
		out.Validations = append(out.Validations, validationDTO{v.Status, v.RetrySequenceID, v.AttemptID, v.AttemptNumber})
	}
	for _, f := range x.Facts.Failures {
		out.Failures = append(out.Failures, mapFailure(f))
	}
	if x.Content != nil {
		c := x.Content
		inline := string(c.InlineContent)
		if c.Encoding == traceanalysis.ContentEncodingBinary && len(c.InlineContent) > 0 {
			inline = base64.StdEncoding.EncodeToString(c.InlineContent)
		}
		out.Content = &contentDescriptorDTO{Role: string(c.Role), ContentType: c.ContentType, Encoding: string(c.Encoding), RetainedBytes: c.RetainedBytes, Available: c.Available, Complete: c.Complete, InlineEligibility: c.InlineEligibility, InlineOmission: string(c.InlineOmission), ContentRef: c.ContentRef, InlineContent: inline}
	}
	return out
}
func mapFailure(f traceanalysis.FailureSummary) failureDTO {
	out := failureDTO{FailureID: f.FailureID, Terminal: f.Terminal, Sequence: f.Sequence, TimestampMillis: f.TimestampMillis, RecordType: f.RecordType, FrameID: f.FrameID, Route: f.Route, AttemptID: f.AttemptID, RetrySequenceID: f.RetrySequenceID, ValidationStatus: f.ValidationStatus, Kind: f.Kind, Classification: f.Classification, ExceptionMessage: f.ExceptionMessage, CausedByFailureID: f.CausedByFailureID, ExceptionType: f.ExceptionType, ContextSummary: f.ContextSummary, Diagnostics: []diagnosticDTO{}, ProviderAttemptContentRef: f.ProviderAttemptContentRef}
	for _, d := range f.Diagnostics {
		out.Diagnostics = append(out.Diagnostics, diagnosticDTO{d.Ordinal, d.Kind, d.ContentType, d.Truncated, d.CaptureLimitBytes, d.DecodedBytes, d.ContentRef})
	}
	return out
}
func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
func traceListText(value listTracesResult) string {
	return mechanicalTraceText(value)
}
func traceInventoryFallbackLine(x traceInventoryItemDTO) string {
	return mechanicalTraceText(x)
}
func traceSummaryText(value getTraceResult) string {
	return mechanicalTraceText(value)
}
func tracePlansText(value queryPlansResult) string {
	return mechanicalTraceText(value)
}
func planFallbackLine(value planDTO) string {
	return mechanicalTraceText(value)
}
func traceFramesText(value queryFramesResult) string {
	return mechanicalTraceText(value)
}
func frameFallbackLine(x frameDTO, projection traceanalysis.FrameProjection) string {
	_ = projection
	return mechanicalTraceText(x)
}
func traceRecordsText(value queryRecordsResult) string {
	return mechanicalTraceText(value)
}

func recordFallbackLine(x recordDTO) string {
	return mechanicalTraceText(x)
}

func searchMatchFallbackLine(m searchMatchDTO) string {
	return mechanicalTraceText(m)
}

func searchDescriptorFallbackLine(value searchContentDescriptorDTO) string {
	return mechanicalTraceText(value)
}

func mechanicalTraceText(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded) + "\n"
}
