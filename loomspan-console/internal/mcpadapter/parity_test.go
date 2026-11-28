package mcpadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/live"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/observability"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// WF-X-R7/WF-SP-R7/WF-SP-R9: browser responses serialize the shared
// observability DTO directly; MCP preserves skill identity, source path, YAML,
// and observation facts while omitting internal ownership identifiers.
func TestBrowserAndMCPPreserveSameSkillFacts(t *testing.T) {
	schema := "{ \"type\": \"object\", \"description\": \"<schema>\" }"
	browserFact := observability.SkillDetail{
		OutputSchema:   &schema,
		RegisteredName: "default:skill", Namespace: "default", LocalName: "skill", Kind: "YAML", Declaration: "YAML", SourcePath: `opaque <label>`,
		Yaml: "name: skill-☃\nmodel: planner\ninstructions: Preserved\n",
	}
	body, err := json.Marshal(browserFact)
	if err != nil {
		t.Fatal(err)
	}
	options := newMCPTestOptions(t, func(string) ([]byte, error) { return body, nil })
	_, envelope, err := handleGetSkill(context.Background(), options, getSkillInput{RegisteredName: browserFact.RegisteredName})
	if err != nil || envelope.Result == nil {
		t.Fatalf("envelope=%#v err=%v", envelope, err)
	}
	mcpFact := envelope.Result.Skill
	if mcpFact.Kind != browserFact.Kind || mcpFact.RegisteredName != browserFact.RegisteredName || mcpFact.SourcePath != browserFact.SourcePath || mcpFact.YAML != browserFact.Yaml || mcpFact.OutputSchema == nil || *mcpFact.OutputSchema != schema {
		t.Fatalf("browser=%#v MCP=%#v", browserFact, mcpFact)
	}
	if envelope.Result.ObservedAt != options.Now().UTC() {
		t.Fatalf("MCP observation fact changed: %#v", envelope.Result)
	}
}

func TestBrowserAndMCPPreserveModelSummaryFacts(t *testing.T) {
	body := []byte(`{"items":[{"registeredName":"default:model","namespace":"default","localName":"model","kind":"YAML","declaration":"YAML","sourcePath":" opaque ../ Model: <label> "}],"hasMore":false,"nextCursor":null,"observedAt":"2026-10-11T00:00:00Z"}`)
	options := newMCPTestOptions(t, func(string) ([]byte, error) { return body, nil })
	_, envelope, err := handleListSkills(context.Background(), options, listSkillsInput{})
	if err != nil || envelope.Result == nil {
		t.Fatalf("envelope=%#v err=%v", envelope, err)
	}
	if len(envelope.Result.Items) != 1 {
		t.Fatalf("unexpected items: %#v", envelope.Result.Items)
	}
	item := envelope.Result.Items[0]
	if item.Kind != "YAML" || item.RegisteredName != "default:model" || item.SourcePath != " opaque ../ Model: <label> " {
		t.Fatalf("summary changed: %#v", item)
	}
	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"yaml", "outputSchema", "beanName", "method"} {
		if _, found := fields[name]; found {
			t.Fatalf("summary contains %s: %s", name, encoded)
		}
	}
	validateTypedEnvelope(t, "model-list", skillListOutputSchema(), *envelope.Result)
}

// WF-SE-R2/WF-SE-R6/WF-SE-R9/WF-SE-R10: compare every bounded active
// execution fact, while deliberately excluding completed-history claims.
func TestBrowserAndMCPPreserveSameActiveExecutionFacts(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest", "active-execution-detail.json"))
	if err != nil {
		t.Fatal(err)
	}
	var browserFact observability.ActiveExecution
	if err := json.Unmarshal(fixture, &browserFact); err != nil {
		t.Fatal(err)
	}
	options := newMCPTestOptions(t, func(string) ([]byte, error) { return fixture, nil })
	_, envelope, err := handleGetExecution(context.Background(), options, getExecutionInput{SessionID: browserFact.SessionID})
	if err != nil || envelope.Result == nil {
		t.Fatalf("envelope=%#v err=%v", envelope, err)
	}
	want := mapExecutionDetail(browserFact)
	if !reflect.DeepEqual(envelope.Result.Execution, want) {
		t.Fatalf("browser=%#v MCP=%#v", browserFact, envelope.Result.Execution)
	}
}

// WF-X-R6/WF-X-R7/WF-FE-R10/WF-SE-R3/WF-SE-R9: MCP changes only the
// wrapper. Ordered activity, query time, continuity time, reset, and gap facts
// retain the meanings used by the browser recent-activity response.
func TestBrowserAndMCPPreserveSameRecentContinuityAndGapFacts(t *testing.T) {
	sequence := int64(9)
	browserItem := live.Activity{
		InstanceID: mcpTestInstanceID, Cursor: "9", SessionID: "session-1", TraceID: "trace-1",
		CanonicalSequence: &sequence, Timestamp: time.Date(2026, 8, 13, 20, 0, 9, 0, time.UTC),
		Kind: live.KindModelAttemptFailed, Summary: "failed", Details: json.RawMessage(`{"attemptNumber":2}`),
	}
	mcpItem, err := mapActivity(browserItem)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(mcpItem)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip activityDTO
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Cursor != browserItem.Cursor || roundTrip.SessionID != browserItem.SessionID ||
		roundTrip.TraceID != browserItem.TraceID || !reflect.DeepEqual(roundTrip.CanonicalSequence, browserItem.CanonicalSequence) ||
		!roundTrip.Timestamp.Equal(browserItem.Timestamp) || roundTrip.Kind != browserItem.Kind || roundTrip.Facts.AttemptNumber == nil || string(*roundTrip.Facts.AttemptNumber) != "2" {
		t.Fatalf("browser=%#v MCP round trip=%#v", browserItem, roundTrip)
	}
	queryObservedAt := time.Date(2026, 8, 13, 21, 0, 0, 0, time.UTC)
	continuityObservedAt := time.Date(2026, 8, 13, 20, 0, 0, 0, time.UTC)
	continuity := &live.Continuity{
		IntervalID: "interval-2", TargetScopeID: "scope-1", InstanceID: mcpTestInstanceID,
		FirstCursor: "9", LastCursor: "9", ObservedAt: continuityObservedAt,
		Reset: &live.ResetFact{Cause: live.ResetUpstreamStaleCursor, Cursor: "8", Timestamp: continuityObservedAt.Add(-time.Second)},
	}
	mcpContinuity := mapContinuity(continuity)
	mcpResult := activityResult{
		ObservedAt: queryObservedAt,
		Items:      []activityDTO{mcpItem}, ReturnedCursorRange: &cursorRangeDTO{FirstCursor: "9", LastCursor: "9"},
		Continuity: mcpContinuity, Coverage: coverageDTO{GlobalEvictedThroughCursor: "7", SessionStartCursor: "9", SessionRetainedCursorRange: &cursorRangeDTO{FirstCursor: "9", LastCursor: "9"}},
	}
	if mcpResult.ObservedAt != queryObservedAt || mcpResult.Continuity != mcpContinuity || mcpResult.Coverage.SessionStartCursor != "9" {
		t.Fatalf("recent observation/continuity/gap facts changed: %#v", mcpResult)
	}
}

// WF-X-R10: browser and MCP wrappers differ, but the shared domain meaning is
// preserved and the internal cause is never promoted into the MCP DTO.
func TestBrowserAndMCPPreserveSameDomainErrorMeanings(t *testing.T) {
	browserFact := consolecore.NewError(
		consolecore.CodeNotFound, "The requested skill was not found.", "scope-1",
		consolecore.Details{CurrentTargetScopeID: "scope-1"},
		context.Canceled,
	)
	mcpFact := mapDomainError(browserFact)
	if mcpFact.Code != browserFact.Code || mcpFact.Message != browserFact.Message || !reflect.DeepEqual(mcpFact.Details, errorDetailsDTO{}) {
		t.Fatalf("browser=%#v MCP=%#v", browserFact, mcpFact)
	}
	encoded, err := json.Marshal(mcpFact)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) == "" || bytes.Contains(encoded, []byte(context.Canceled.Error())) {
		t.Fatalf("domain error leaked its internal cause: %s", encoded)
	}
}

func TestBrowserAndMCPPreserveJavaSkillFixture(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest", "skill-java-detail.json"))
	if err != nil {
		t.Fatal(err)
	}
	var browser observability.SkillDetail
	if err := json.Unmarshal(body, &browser); err != nil {
		t.Fatal(err)
	}
	options := newMCPTestOptions(t, func(string) ([]byte, error) { return body, nil })
	text, envelope, err := handleGetSkill(context.Background(), options, getSkillInput{RegisteredName: browser.RegisteredName})
	if err != nil || envelope.Result == nil {
		t.Fatalf("envelope=%#v err=%v", envelope, err)
	}
	got := envelope.Result.Skill
	if got.Kind != browser.Kind || got.RegisteredName != browser.RegisteredName || got.BeanName != browser.BeanName || got.Method != browser.Method || got.YAML != "" || got.SourcePath != "" {
		t.Fatalf("browser=%#v MCP=%#v", browser, got)
	}
	validateTypedEnvelope(t, "skill-detail", skillDetailOutputSchema(), *envelope.Result)
	if text == nil {
		t.Fatal("missing Java diagnostic text")
	}
}

func TestAllCallableFormsPreserveProvenanceAndRejectInvalidContracts(t *testing.T) {
	for _, fixture := range []string{"skill-detail.json", "skill-java-detail.json", "skill-executor-detail.json"} {
		t.Run(fixture, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest", fixture))
			if err != nil {
				t.Fatal(err)
			}
			var browser observability.SkillDetail
			if err := json.Unmarshal(body, &browser); err != nil {
				t.Fatal(err)
			}
			options := newMCPTestOptions(t, func(string) ([]byte, error) { return body, nil })
			result, envelope, err := handleGetSkill(context.Background(), options, getSkillInput{RegisteredName: browser.RegisteredName})
			if err != nil || envelope.Result == nil {
				t.Fatalf("result=%#v err=%v", envelope, err)
			}
			got := envelope.Result.Skill
			if got.Kind != browser.Kind || got.Declaration != browser.Declaration || got.ExecutorName != browser.ExecutorName || got.SourcePath != browser.SourcePath || got.BeanName != browser.BeanName || got.Method != browser.Method || got.YAML != browser.Yaml {
				t.Fatalf("browser=%#v MCP=%#v", browser, got)
			}
			validateTypedEnvelope(t, "skill-detail", skillDetailOutputSchema(), *envelope.Result)
			text := result.Content[0].(*mcp.TextContent).Text
			if browser.Declaration == "YAML" && !strings.Contains(text, "yaml:\n"+browser.Yaml) {
				t.Fatalf("source changed: %s", text)
			}
			if browser.ExecutorName != "" && (!strings.Contains(text, browser.ExecutorName) || !strings.Contains(text, browser.BeanName) || !strings.Contains(text, browser.Method)) {
				t.Fatalf("missing implementation: %s", text)
			}
			var fields map[string]any
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			checkInvalid := func(field string, value any) {
				t.Helper()
				changed := maps.Clone(fields)
				changed[field] = value
				encoded, _ := json.Marshal(changed)
				var decoded observability.SkillDetail
				if json.Unmarshal(encoded, &decoded) == nil {
					t.Fatalf("accepted malformed DTO: %s", encoded)
				}
				if validateCompactInstance(t, skillSourceSchema(true), changed) == nil {
					t.Fatalf("accepted malformed schema: %s", encoded)
				}
			}
			checkInvalid("kind", "REST")
			checkInvalid("declaration", "UNKNOWN")
			checkInvalid("kind", nil)
			checkInvalid("declaration", nil)
			forbidden := []string{"executorName", "beanName", "method"}
			if browser.Declaration == "SKILL_METHOD" {
				forbidden = []string{"sourcePath", "yaml", "executorName"}
			}
			if browser.Kind == "JAVA" && browser.Declaration == "YAML" {
				forbidden = nil
				checkInvalid("executorName", "")
				checkInvalid("beanName", nil)
				checkInvalid("method", "")
			}
			for _, field := range forbidden {
				checkInvalid(field, nil)
				checkInvalid(field, "")
			}
		})
	}
}

func TestBrowserAndMCPPreserveSameNamespacePublicationFacts(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest", "instance-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	var browserFact observability.InstanceStatus
	if err := json.Unmarshal(fixture, &browserFact); err != nil {
		t.Fatal(err)
	}
	options := newMCPTestOptions(t, func(string) ([]byte, error) { return fixture, nil })
	_, envelope, err := handleGetInstance(context.Background(), options)
	if err != nil || envelope.Result == nil {
		t.Fatalf("envelope=%#v err=%v", envelope, err)
	}
	if envelope.Result.InstanceID != browserFact.InstanceID || !envelope.Result.ObservedAt.Equal(browserFact.ObservedAt) || !reflect.DeepEqual(envelope.Result.Namespaces, browserFact.Namespaces) {
		t.Fatalf("browser=%#v MCP=%#v", browserFact, envelope.Result)
	}
}
