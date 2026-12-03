package mcpadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/diagnostics"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxToolsListResponseBytes = 26 << 10

func compactFalseSchema() *jsonschema.Schema { return &jsonschema.Schema{Not: &jsonschema.Schema{}} }

func addValidatedTool[In, Out any](server *mcp.Server, tool *mcp.Tool, compact *jsonschema.Schema, handler mcp.ToolHandlerFor[In, Out]) {
	tool.OutputSchema = compact
	checked := checkedToolHandler(tool.Name, handler, newValidatedOutputEncoder[Out](tool.Name, nil))
	mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		result, output, _, err := checked(ctx, request, input)
		return result, output, err
	})
}

// The SDK validates input as usual. Publish our validated bytes for this tool
// because the SDK's structured-output remarshal can replace escaped code units.
func addValidatedToolWithExactOutput[In, Out any](server *mcp.Server, tool *mcp.Tool, compact *jsonschema.Schema, handler mcp.ToolHandlerFor[In, Out]) {
	tool.OutputSchema = compact
	checked := checkedToolHandler(tool.Name, handler, newValidatedOutputEncoder[Out](tool.Name, compact))
	mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, any, error) {
		result, _, encoded, err := checked(ctx, request, input)
		if err != nil {
			return result, nil, err
		}
		result.StructuredContent = encoded
		return result, nil, nil
	})
}

func checkedToolHandler[In, Out any](name string, handler mcp.ToolHandlerFor[In, Out], encode func(Out) (json.RawMessage, error)) func(context.Context, *mcp.CallToolRequest, In) (*mcp.CallToolResult, Out, json.RawMessage, error) {
	return func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, json.RawMessage, error) {
		ctx = diagnostics.Operation(ctx, "mcp."+name)
		result, output, callErr := handler(ctx, request, input)
		if callErr != nil {
			diagnostics.Report(ctx, callErr)
			return result, output, nil, callErr
		}
		encoded, err := encode(output)
		if err != nil {
			diagnostics.Report(ctx, diagnostics.Annotate(err, diagnostics.Facts{Classification: "internal", Cause: "response_encode", Stage: "response"}))
			var zero Out
			return nil, zero, nil, err
		}
		return result, output, encoded, nil
	}
}

func newValidatedOutputEncoder[Out any](toolName string, compact *jsonschema.Schema) func(Out) (json.RawMessage, error) {
	// Raw exception messages are validated nullable JSON strings.
	full, err := jsonschema.For[Out](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[json.RawMessage](): {Types: []string{"null", "string"}},
	}})
	if err != nil {
		panic(fmt.Sprintf("derive complete output schema for %s: %v", toolName, err))
	}
	resolved, err := full.Resolve(nil)
	if err != nil {
		panic(fmt.Sprintf("resolve complete output schema for %s: %v", toolName, err))
	}
	var advertised *jsonschema.Resolved
	if compact != nil {
		advertised, err = compact.Resolve(nil)
		if err != nil {
			panic(fmt.Sprintf("resolve advertised output schema for %s: %v", toolName, err))
		}
	}
	return func(output Out) (json.RawMessage, error) {
		encoded, err := json.Marshal(output)
		if err != nil {
			return nil, fmt.Errorf("INTERNAL: %s result could not be encoded: %w", toolName, err)
		}
		var instance any
		if err := json.Unmarshal(encoded, &instance); err != nil {
			return nil, fmt.Errorf("INTERNAL: %s result could not be validated: %w", toolName, err)
		}
		if toolName == GetTraceToolName {
			if err := validateCompleteRecordCounts(instance); err != nil {
				return nil, fmt.Errorf("INTERNAL: %s result violates its complete contract: %w", toolName, err)
			}
		}
		if err := resolved.Validate(instance); err != nil {
			return nil, fmt.Errorf("INTERNAL: %s result violates its complete contract: %w", toolName, err)
		}
		if advertised != nil {
			if err := advertised.Validate(instance); err != nil {
				return nil, fmt.Errorf("INTERNAL: %s result violates its advertised contract: %w", toolName, err)
			}
		}
		return encoded, nil
	}
}

func validateCompleteRecordCounts(instance any) error {
	envelope, ok := instance.(map[string]any)
	if !ok || envelope["result"] == nil {
		return nil
	}
	result, ok := envelope["result"].(map[string]any)
	if !ok {
		return fmt.Errorf("result is not an object")
	}
	summary, ok := result["summary"].(map[string]any)
	if !ok {
		return fmt.Errorf("summary is not an object")
	}
	counts, ok := summary["recordCountsByType"].(map[string]any)
	if !ok {
		return fmt.Errorf("recordCountsByType is not an object")
	}
	known := make(map[string]struct{}, len(traceanalysis.RecordTypeValues()))
	for _, recordType := range traceanalysis.RecordTypeValues() {
		known[recordType] = struct{}{}
	}
	for recordType, raw := range counts {
		if _, ok := known[recordType]; !ok {
			return fmt.Errorf("recordCountsByType contains unknown key %q", recordType)
		}
		count, ok := raw.(float64)
		if !ok || count < 0 || count != float64(int64(count)) {
			return fmt.Errorf("recordCountsByType[%q] is not a nonnegative integer", recordType)
		}
	}
	return nil
}

func compactString() *jsonschema.Schema  { return &jsonschema.Schema{Type: "string"} }
func compactInteger() *jsonschema.Schema { return &jsonschema.Schema{Type: "integer"} }
func compactBoolean() *jsonschema.Schema { return &jsonschema.Schema{Type: "boolean"} }
func compactOpenObject() *jsonschema.Schema {
	return &jsonschema.Schema{Type: "object"}
}
func compactArray(items *jsonschema.Schema) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "array", Items: items}
}
func compactObject(required []string, properties map[string]*jsonschema.Schema, open bool) *jsonschema.Schema {
	additional := compactFalseSchema()
	if open {
		additional = nil
	}
	return &jsonschema.Schema{Type: "object", Required: required, Properties: properties, AdditionalProperties: additional, PropertyOrder: required}
}

func compactErrorSchema() *jsonschema.Schema {
	return compactObject([]string{"code", "message"}, nil, true)
}

func compactEnvelopeSchema(result *jsonschema.Schema) *jsonschema.Schema {
	oneMinimum := 1
	one := 1
	return &jsonschema.Schema{
		Type: "object", Properties: map[string]*jsonschema.Schema{"result": result, "error": compactErrorSchema()},
		MinProperties: &oneMinimum, MaxProperties: &one, AdditionalProperties: compactFalseSchema(),
		PropertyOrder: []string{"result", "error"},
	}
}

func compactPageResult(item *jsonschema.Schema, extraRequired ...string) *jsonschema.Schema {
	required := append([]string{}, extraRequired...)
	required = append(required, "items", "hasMore")
	properties := map[string]*jsonschema.Schema{
		"items": compactArray(item), "hasMore": compactBoolean(), "continuation": compactString(),
	}
	for _, name := range extraRequired {
		if name == "observedAt" {
			properties[name] = compactString()
		} else if name == "evidence" {
			properties[name] = compactEvidenceSchema()
		} else {
			properties[name] = compactOpenObject()
		}
	}
	return compactObject(required, properties, true)
}

func runtimeOutputSchema() *jsonschema.Schema {
	return compactObject([]string{"observedAt", "targetSelection", "targetConnection", "targetAuthentication", "javaGoCompatibility", "runtimeIdentity", "liveMonitoring"}, map[string]*jsonschema.Schema{
		"observedAt": compactString(), "targetSelection": compactString(), "targetConnection": compactString(),
		"targetAuthentication": compactString(), "javaGoCompatibility": compactString(), "runtimeIdentity": compactString(), "liveMonitoring": compactString(),
	}, true)
}

func skillListOutputSchema() *jsonschema.Schema {
	item := skillSourceSchema(false)
	return compactEnvelopeSchema(compactPageResult(item, "observedAt"))
}
func skillDetailOutputSchema() *jsonschema.Schema {
	skill := skillSourceSchema(true)
	return compactEnvelopeSchema(compactObject([]string{"observedAt", "skill"}, map[string]*jsonschema.Schema{"observedAt": compactString(), "skill": skill}, true))
}
func executionListOutputSchema() *jsonschema.Schema {
	return compactEnvelopeSchema(compactPageResult(compactExecutionListItemSchema(), "observedAt"))
}
func executionDetailOutputSchema() *jsonschema.Schema {
	return compactEnvelopeSchema(compactObject([]string{"observedAt", "execution"}, map[string]*jsonschema.Schema{"observedAt": compactString(), "execution": compactExecutionDetailSchema()}, true))
}
func activityOutputSchema() *jsonschema.Schema {
	unspecified := func() *jsonschema.Schema { return &jsonschema.Schema{} }
	item := compactObject([]string{"cursor", "sessionId", "traceId", "timestamp", "kind", "facts"}, map[string]*jsonschema.Schema{
		"cursor": unspecified(), "sessionId": unspecified(), "traceId": unspecified(), "canonicalSequence": unspecified(),
		"timestamp": unspecified(), "kind": unspecified(), "executionStatus": unspecified(), "frameId": unspecified(),
		"parentFrameId": unspecified(), "frameType": unspecified(), "route": unspecified(), "facts": compactOpenObject(),
	}, false)
	result := compactPageResult(item, "observedAt")
	rangeSchema := func() *jsonschema.Schema {
		return compactObject([]string{"firstCursor", "lastCursor"}, map[string]*jsonschema.Schema{"firstCursor": unspecified(), "lastCursor": unspecified()}, false)
	}
	reset := compactObject([]string{"cause", "timestamp"}, map[string]*jsonschema.Schema{"cause": unspecified(), "timestamp": unspecified(), "cursor": unspecified()}, false)
	result.Properties["returnedCursorRange"] = rangeSchema()
	result.Properties["continuity"] = compactObject([]string{"intervalId"}, map[string]*jsonschema.Schema{
		"intervalId": unspecified(), "firstCursor": unspecified(), "lastCursor": unspecified(), "observedAt": unspecified(), "reset": reset,
	}, false)
	result.Required = append(result.Required, "coverage")
	result.Properties["coverage"] = compactObject(nil, map[string]*jsonschema.Schema{
		"globalEvictedThroughCursor": unspecified(), "sessionStartCursor": unspecified(),
		"sessionEvictedThroughCursor": unspecified(), "sessionRetainedCursorRange": rangeSchema(),
	}, false)
	return compactEnvelopeSchema(result)
}

func applicationActivityOutputSchema() *jsonschema.Schema {
	schema := activityOutputSchema()
	schema.Properties["result"].Properties["continuity"].Properties["gaps"] = compactArray(compactObject(
		[]string{"afterCursor", "unavailableAt"},
		map[string]*jsonschema.Schema{"afterCursor": compactString(), "unavailableAt": compactString(), "resumedAt": compactString()},
		false,
	))
	return schema
}

func compactExecutionListItemSchema() *jsonschema.Schema {
	return compactObject([]string{"sessionId", "traceId", "status", "phase", "updatedAt", "activeBranchCount"}, map[string]*jsonschema.Schema{"sessionId": compactString(), "traceId": compactString(), "status": compactString(), "phase": compactString(), "updatedAt": compactString(), "activeBranchCount": compactInteger()}, false)
}
func compactExecutionDetailSchema() *jsonschema.Schema {
	unspecified := func() *jsonschema.Schema { return &jsonschema.Schema{} }
	path := compactObject([]string{"frameId", "frameType", "route"}, map[string]*jsonschema.Schema{
		"frameId": unspecified(), "frameType": unspecified(), "route": unspecified(),
	}, false)
	usageNames := []string{"skillInvocations", "toolInvocations", "linterRetries", "modelCalls", "providerAttempts", "promptUnits", "completionUnits", "usageUnits", "exactModelResponses", "heuristicModelResponses", "unavailableModelResponses"}
	usageProperties := make(map[string]*jsonschema.Schema, len(usageNames))
	for _, name := range usageNames {
		usageProperties[name] = unspecified()
	}
	limitNames := []string{"maxSkillInvocations", "maxToolInvocations", "maxLinterRetries", "maxModelCalls", "maxProviderAttempts", "maxUsageUnits"}
	limitProperties := make(map[string]*jsonschema.Schema, len(limitNames))
	for _, name := range limitNames {
		limitProperties[name] = unspecified()
	}
	branch := compactObject([]string{"planId", "taskId", "stepNumber", "parallelGroup", "effectiveConcurrency", "path"}, map[string]*jsonschema.Schema{"planId": unspecified(), "taskId": unspecified(), "stepNumber": unspecified(), "parallelGroup": unspecified(), "effectiveConcurrency": unspecified(), "path": compactArray(path)}, false)
	required := []string{"sessionId", "traceId", "activeBranches"}
	return compactObject(required, map[string]*jsonschema.Schema{
		"sessionId": unspecified(), "traceId": unspecified(), "lastCanonicalSequence": unspecified(),
		"startedAt": unspecified(), "updatedAt": unspecified(), "elapsedMillis": unspecified(), "entrySkill": unspecified(), "generationId": unspecified(), "entryNamespace": unspecified(), "namespaceGenerationIds": unspecified(),
		"status": unspecified(), "phase": unspecified(), "activeBranches": compactArray(branch),
		"usage": compactObject(nil, usageProperties, false), "configuredLimits": compactObject(nil, limitProperties, false),
	}, false)
}
func traceListOutputSchema() *jsonschema.Schema {
	item := compactObject([]string{"evidenceSources"}, map[string]*jsonschema.Schema{
		"traceId": compactString(), "uploadId": {}, "evidenceSources": compactArray(compactString()), "sizeBytes": compactInteger(), "confirmedAt": compactString(),
		"namespace": {}, "applicationId": {},
	}, true)
	result := compactPageResult(item, "observedAt")
	result.Required = append(result.Required, "complete")
	result.Properties["complete"] = compactBoolean()
	result.Properties["limitations"] = compactArray(compactOpenObject())
	result.Properties["namespaces"] = compactArray(compactString())
	return compactEnvelopeSchema(result)
}
func traceSummaryOutputSchema() *jsonschema.Schema {
	summary := compactObject([]string{"outcome", "recordCount", "recordCountsByType", "frameCount", "planCount", "attemptCount", "retryCount", "failureCount", "rootFrameIds", "usageComplete"}, map[string]*jsonschema.Schema{
		"outcome": compactString(), "terminalFailureId": compactString(), "recordCountsByType": compactOpenObject(), "rootFrameIds": compactArray(compactString()), "usageComplete": compactBoolean(),
	}, true)
	return compactEnvelopeSchema(compactObject([]string{"evidence", "summary"}, map[string]*jsonschema.Schema{
		"evidence": compactEvidenceSchema(), "summary": summary, "sizeBytes": compactInteger(), "confirmedAt": compactString(),
	}, true))
}
func planQueryOutputSchema() *jsonschema.Schema {
	plan := compactObject([]string{"planId"}, map[string]*jsonschema.Schema{"planId": compactString()}, true)
	return compactEnvelopeSchema(compactPageResult(plan, "evidence"))
}
func frameQueryOutputSchema() *jsonschema.Schema {
	frame := compactObject([]string{"frameId", "childFrameIds", "frameType"}, map[string]*jsonschema.Schema{
		"frameId": compactString(), "childFrameIds": compactArray(compactString()), "frameType": compactString(),
	}, true)
	result := compactPageResult(frame, "evidence")
	result.Required = append(result.Required, "projection")
	result.Properties["projection"] = compactString()
	return compactEnvelopeSchema(result)
}
func recordQueryOutputSchema() *jsonschema.Schema {
	content := compactObject([]string{"role", "available", "complete"}, map[string]*jsonschema.Schema{
		"role": compactString(), "available": compactBoolean(), "complete": compactBoolean(),
		"contentRef": compactString(), "inlineContent": compactString(), "inlineOmission": compactString(),
	}, true)
	failure := compactObject(nil, map[string]*jsonschema.Schema{"kind": {Enum: []any{"planner_inability"}}}, true)
	failure.DependentSchemas = map[string]*jsonschema.Schema{
		"kind": {Required: []string{"classification"}, Properties: map[string]*jsonschema.Schema{
			"classification": {Enum: []any{"RECOVERABLE"}},
		}},
	}
	record := compactObject([]string{"sequence", "type", "timestampMillis", "representation", "attempts", "retries", "validations", "failures"}, map[string]*jsonschema.Schema{
		"sequence": compactInteger(), "type": compactString(), "failureId": compactString(), "validationStatus": compactString(), "representation": compactString(), "plan": compactOpenObject(), "resultForwarding": compactOpenObject(), "resultAssembly": compactOpenObject(), "attempts": compactArray(nil), "retries": compactArray(nil), "validations": compactArray(nil), "failures": compactArray(failure), "content": content,
	}, true)
	match := compactObject([]string{"sequence", "recordType", "matchOffset", "matchLength", "searchedField"}, map[string]*jsonschema.Schema{
		"sequence": compactInteger(), "recordType": compactString(), "matchOffset": compactInteger(), "matchLength": compactInteger(), "searchedField": compactString(), "contentId": compactString(),
	}, true)
	searchContent := compactObject([]string{"contentId", "contentRef"}, map[string]*jsonschema.Schema{
		"contentId": compactString(), "contentRef": compactString(),
	}, false)
	result := compactObject([]string{"evidence", "hasMore"}, map[string]*jsonschema.Schema{
		"evidence": compactEvidenceSchema(), "items": compactArray(record), "matches": compactArray(match), "search": compactOpenObject(),
		"contentDescriptors": compactArray(searchContent), "hasMore": compactBoolean(), "continuation": compactString(),
	}, false)
	result.OneOf = []*jsonschema.Schema{
		{Required: []string{"items"}, Not: &jsonschema.Schema{AnyOf: []*jsonschema.Schema{{Required: []string{"matches"}}, {Required: []string{"search"}}, {Required: []string{"contentDescriptors"}}}}},
		{Required: []string{"matches", "search", "contentDescriptors"}, Not: &jsonschema.Schema{Required: []string{"items"}}},
	}
	return compactEnvelopeSchema(result)
}
func rangeOutputSchema() *jsonschema.Schema {
	result := compactObject([]string{"evidence", "actualStart", "actualEnd", "totalLength", "contentType", "encoding", "content", "hasMore"}, map[string]*jsonschema.Schema{
		"evidence": compactEvidenceSchema(), "actualStart": compactInteger(), "actualEnd": compactInteger(), "totalLength": compactInteger(),
		"contentType": compactString(), "encoding": compactString(), "content": compactString(), "hasMore": compactBoolean(), "continuation": compactString(),
	}, true)
	return compactEnvelopeSchema(result)
}
func compactEvidenceSchema() *jsonschema.Schema {
	return compactObject([]string{"observedAt"}, map[string]*jsonschema.Schema{
		"traceId": {}, "uploadId": {}, "sessionId": {}, "source": {}, "namespace": {}, "applicationId": {},
	}, true)
}

// Classification and declaration impose independent constraints on one current shape.
func skillSourceSchema(detail bool) *jsonschema.Schema {
	nonblank := func() *jsonschema.Schema {
		minimum := 1
		return &jsonschema.Schema{Type: "string", MinLength: &minimum}
	}
	props := map[string]*jsonschema.Schema{"registeredName": nonblank(), "namespace": nonblank(), "localName": nonblank(), "kind": {Enum: []any{"YAML", "JAVA"}}, "declaration": {Enum: []any{"YAML", "SKILL_METHOD"}}, "sourcePath": nonblank(), "executorName": nonblank(), "beanName": nonblank(), "method": nonblank()}
	required := []string{"registeredName", "namespace", "localName", "kind", "declaration"}
	yamlRequired := []string{"sourcePath"}
	if detail {
		props["yaml"] = nonblank()
		props["outputSchema"] = &jsonschema.Schema{Types: []string{"string", "null"}}
		required = append(required, "outputSchema")
		yamlRequired = append(yamlRequired, "yaml")
	}
	base := compactObject(required, props, false)
	is := func(field, value string) *jsonschema.Schema {
		return &jsonschema.Schema{Properties: map[string]*jsonschema.Schema{field: {Enum: []any{value}}}}
	}
	forbid := func(fields ...string) *jsonschema.Schema {
		p := map[string]*jsonschema.Schema{}
		for _, f := range fields {
			p[f] = compactFalseSchema()
		}
		return &jsonschema.Schema{Properties: p}
	}
	method := forbid("sourcePath", "executorName")
	if detail {
		method.Properties["yaml"] = compactFalseSchema()
	}
	method.Properties["kind"] = &jsonschema.Schema{Enum: []any{"JAVA"}}
	base.AllOf = []*jsonschema.Schema{
		{If: is("kind", "JAVA"), Then: &jsonschema.Schema{Required: []string{"beanName", "method"}}, Else: forbid("beanName", "method", "executorName")},
		{If: is("declaration", "YAML"), Then: &jsonschema.Schema{Required: yamlRequired, If: is("kind", "JAVA"), Then: &jsonschema.Schema{Required: []string{"executorName"}}}, Else: method},
	}
	return base
}
