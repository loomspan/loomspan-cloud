package mcpadapter

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceinventory"
)

func TestTraceToolSchemasAreClosedBoundedAndUseSettledBranches(t *testing.T) {
	schemas := []any{traceInputSchema[listTracesInput](), traceInputSchema[getTraceInput](), traceInputSchema[queryTraceFramesInput](), traceInputSchema[queryTraceRecordsInput](), traceInputSchema[traceRangeInput]()}
	for _, schema := range schemas {
		body, _ := json.Marshal(schema)
		if !strings.Contains(string(body), `"additionalProperties":false`) {
			t.Fatalf("schema is not closed: %s", body)
		}
	}
	get := traceInputSchema[getTraceInput]()
	nonblankBoundedString(get, "traceId", maxTraceTokenLength)
	body, _ := json.Marshal(get)
	if strings.Contains(string(body), `"oneOf"`) || !strings.Contains(string(body), `"required":["traceId"]`) || !strings.Contains(string(body), `"minLength":1`) || !strings.Contains(string(body), `"maxLength":8192`) || get.Properties["traceId"].Pattern != `.*\S.*` {
		t.Fatalf("get schema=%s", body)
	}
	rangeSchema := traceInputSchema[traceRangeInput]()
	prepareRangeSchema(rangeSchema, true)
	body, _ = json.Marshal(rangeSchema)
	text := string(body)
	for _, want := range []string{`"maximum":16777216`, `"maxLength":8192`, `"not":{"required":["start","continuation"]}`, `"contentRef"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("range schema missing %s: %s", want, text)
		}
	}
}

func TestClosedTraceVocabulariesUseAuthoritativeServiceInventories(t *testing.T) {
	list := traceInputSchema[listTracesInput]()
	prepareListTracesSchema(list, false)
	frames := traceInputSchema[queryTraceFramesInput]()
	prepareQueryFramesSchema(frames)
	records := traceInputSchema[queryTraceRecordsInput]()
	prepareQueryRecordsSchema(records)
	assertSchemaEnum := func(name string, schema *jsonschema.Schema, want []string) {
		t.Helper()
		got := make([]string, len(schema.Enum))
		for index, value := range schema.Enum {
			got[index] = value.(string)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s enum=%v want=%v", name, got, want)
		}
	}
	assertSchemaEnum("inventory order", list.Properties["order"], traceinventory.OrderValues())
	assertSchemaEnum("inventory sources", list.Properties["sources"].Items, append(traceinventory.EvidenceSourceValues(), savedUploadSource))
	assertSchemaEnum("inventory outcomes", list.Properties["outcomes"].Items, traceanalysis.TraceOutcomeValues())
	assertSchemaEnum("frame order", frames.Properties["order"], traceanalysis.FrameOrderValues())
	assertSchemaEnum("frame projection", frames.Properties["projection"], traceanalysis.FrameProjectionValues())
	assertSchemaEnum("frame type", frames.Properties["filter"].Properties["frameType"], traceanalysis.FrameTypeValues())
	assertSchemaEnum("frame outcome", frames.Properties["filter"].Properties["outcome"], traceanalysis.FrameOutcomeValues())
	assertSchemaEnum("frame validation", frames.Properties["filter"].Properties["validationStatus"], traceanalysis.ValidationStatusValues())
	minimum := frames.Properties["filter"].Properties["minDirectRetries"]
	if minimum == nil || minimum.Type != "integer" || minimum.Minimum == nil || *minimum.Minimum != 1 || !strings.Contains(minimum.Description, "later attempts explicitly attributed to the exact frame") {
		t.Fatalf("minDirectRetries schema=%+v", minimum)
	}
	assertSchemaEnum("record representation", records.Properties["representation"], traceanalysis.RecordRepresentationValues())
	assertSchemaEnum("record type", records.Properties["filter"].Properties["types"].Items, traceanalysis.RecordTypeValues())
	assertSchemaEnum("record validation", records.Properties["filter"].Properties["validationStatus"], traceanalysis.ValidationStatusValues())
}

func TestFrameRetryMinimumSchemaRejectsValuesBelowOneWhenPresent(t *testing.T) {
	schema := traceInputSchema[queryTraceFramesInput]()
	prepareQueryFramesSchema(schema)
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resolved.Validate(map[string]any{"traceId": "t"}); err != nil {
		t.Fatalf("omitted minDirectRetries rejected: %v", err)
	}
	if err := resolved.Validate(map[string]any{"traceId": "t", "filter": map[string]any{"minDirectRetries": float64(1)}}); err != nil {
		t.Fatalf("minDirectRetries=1 rejected: %v", err)
	}
	for name, value := range map[string]any{"zero": float64(0), "negative": float64(-1), "fractional": 1.5, "string": "1"} {
		if err := resolved.Validate(map[string]any{"traceId": "t", "filter": map[string]any{"minDirectRetries": value}}); err == nil {
			t.Fatalf("%s minDirectRetries was accepted", name)
		}
	}
}

func TestTraceToolSchemasExposeOnlyDeveloperIntentIdentity(t *testing.T) {
	rawSchema := traceInputSchema[traceRangeInput]()
	prepareRangeSchema(rawSchema, false)
	tests := []struct {
		name       string
		schema     *jsonschema.Schema
		properties []string
	}{
		{ListTracesToolName, traceInputSchema[listTracesInput](), []string{"acquiredFrom", "acquiredTo", "continuation", "entrySkill", "finalizedFrom", "finalizedTo", "importedFrom", "importedTo", "order", "outcomes", "pageSize", "sessionId", "sources"}},
		{GetTraceToolName, traceInputSchema[getTraceInput](), []string{"traceId"}},
		{QueryTraceFramesToolName, traceInputSchema[queryTraceFramesInput](), []string{"continuation", "filter", "order", "pageSize", "projection", "traceId"}},
		{QueryTraceRecordsToolName, traceInputSchema[queryTraceRecordsInput](), []string{"continuation", "filter", "inlineContent", "pageSize", "representation", "traceId"}},
		{ReadTraceContentToolName, traceInputSchema[traceRangeInput](), []string{"contentRef", "continuation", "maxBytes", "start", "traceId"}},
		{ReadTraceArtifactToolName, rawSchema, []string{"continuation", "maxBytes", "start", "traceId"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.name == ListTracesToolName {
				destinationSchema(test.schema, false, false)
			} else {
				prepareTraceSelectionSchema(test.schema, false)
				test.properties = append(test.properties, "source", "uploadId")
			}
			test.properties = append(test.properties, "namespace")
			slices.Sort(test.properties)
			body, err := json.Marshal(test.schema)
			if err != nil {
				t.Fatal(err)
			}
			var decoded struct {
				Properties map[string]json.RawMessage `json:"properties"`
			}
			if err := json.Unmarshal(body, &decoded); err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(decoded.Properties))
			for name := range decoded.Properties {
				got = append(got, name)
			}
			slices.Sort(got)
			if !slices.Equal(got, test.properties) {
				t.Fatalf("properties mismatch: got %v want %v", got, test.properties)
			}
		})
	}
}

func TestTraceRangeDescriptionsUseSharedContractBounds(t *testing.T) {
	want := fmt.Sprintf("The default is %d bytes and the maximum is %d source bytes.", defaultTraceRangeBytes, maxTraceRangeBytes)
	if got := traceRangeDescription("prefix"); !strings.Contains(got, want) {
		t.Fatalf("description=%q want fragment=%q", got, want)
	}
}

func TestTraceRangeSchemaAllowsOmittedInitialControlsAndRejectsBoth(t *testing.T) {
	schema := traceInputSchema[traceRangeInput]()
	prepareRangeSchema(schema, true)
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, instance := range map[string]map[string]any{
		"omitted":       {"traceId": "t", "contentRef": "r"},
		"explicit zero": {"traceId": "t", "contentRef": "r", "start": float64(0)},
		"continuation":  {"traceId": "t", "contentRef": "r", "continuation": "c"},
	} {
		if err := resolved.Validate(instance); err != nil {
			t.Fatalf("%s rejected: %v", name, err)
		}
	}
	if err := resolved.Validate(map[string]any{"traceId": "t", "contentRef": "r", "start": float64(0), "continuation": "c"}); err == nil {
		t.Fatal("both start and continuation were accepted")
	}
}

func TestTraceRangeContentPreservesServiceBase64Exactly(t *testing.T) {
	if got := rangeContent(traceanalysis.ByteRangeResult{Encoding: traceanalysis.RangeEncodingBase64, Content: []byte("AQI=")}); got != "AQI=" {
		t.Fatalf("content=%q", got)
	}
}

func TestRetainedTraceSelectionSchema(t *testing.T) {
	get, plan := traceInputSchema[getTraceInput](), traceInputSchema[queryTracePlansInput]()
	frame, record := traceInputSchema[queryTraceFramesInput](), traceInputSchema[queryTraceRecordsInput]()
	raw, content := traceInputSchema[traceRangeInput](), traceInputSchema[traceRangeInput]()
	for name, schema := range map[string]*jsonschema.Schema{"get": get, "plan": plan, "frame": frame, "record": record, "raw": raw, "content": content} {
		t.Run(name, func(t *testing.T) {
			prepareTraceSelectionSchema(schema, true)
			if name == "raw" || name == "content" {
				prepareRangeSchema(schema, name == "content")
			}
			resolved, err := schema.Resolve(nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, test := range []struct {
				fields map[string]any
				valid  bool
			}{
				{map[string]any{"source": retainedRunSource, "traceId": "t"}, true},
				{map[string]any{"source": savedUploadSource, "uploadId": "u"}, true},
				{map[string]any{"source": retainedRunSource, "traceId": "t", "uploadId": "u"}, false},
				{map[string]any{"source": retainedRunSource, "uploadId": "u"}, false},
				{map[string]any{"source": savedUploadSource, "traceId": "t"}, false},
				{map[string]any{"traceId": "t"}, false},
				{map[string]any{"source": retainedRunSource, "traceId": "t", "namespace": "default"}, false},
			} {
				test.fields["applicationId"] = "u1-default"
				if name == "content" {
					test.fields["contentRef"] = "reference"
				}
				if err := resolved.Validate(test.fields); (err == nil) != test.valid {
					t.Errorf("%v validity = %v, want %v: %v", test.fields, err == nil, test.valid, err)
				}
			}
		})
	}
	list := traceInputSchema[listTracesInput]()
	destinationSchema(list, true, true)
	prepareListTracesSchema(list, true)
	resolved, err := list.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		fields map[string]any
		valid  bool
	}{
		{map[string]any{"sources": []any{retainedRunSource}, "sessionId": "s"}, true},
		{map[string]any{"sources": []any{retainedRunSource}, "continuation": "cursor"}, true},
		{map[string]any{"sources": []any{savedUploadSource}}, true},
		{map[string]any{"sources": []any{savedUploadSource}, "sessionId": "s"}, false},
		{map[string]any{"sources": []any{retainedRunSource}, "sessionId": "s", "continuation": "cursor"}, false},
		{map[string]any{"sources": []any{retainedRunSource, savedUploadSource}}, false},
	} {
		test.fields["applicationId"] = "u1-default"
		if err := resolved.Validate(test.fields); (err == nil) != test.valid {
			t.Errorf("%v validity = %v, want %v: %v", test.fields, err == nil, test.valid, err)
		}
	}
}
