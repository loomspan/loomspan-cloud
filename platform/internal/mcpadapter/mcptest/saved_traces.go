package mcptest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

func RequireSavedTraceTools(t *testing.T, ctx context.Context, session *Session, limit string) {
	t.Helper()
	tools, err := session.Tools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lookup := make(map[string]Tool)
	for _, tool := range tools {
		lookup[tool.Name] = tool
	}
	for _, name := range []string{"import_trace", "LOOMSPAN_list_traces", "LOOMSPAN_get_trace", "LOOMSPAN_read_trace_artifact", "delete_saved_upload"} {
		tool, ok := lookup[name]
		if !ok {
			t.Errorf("MCP discovery is missing %s", name)
			continue
		}
		mutates := name == "import_trace" || name == "delete_saved_upload"
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint == mutates || tool.Annotations.DestructiveHint == nil || *tool.Annotations.DestructiveHint != mutates {
			t.Errorf("%s annotations: %+v", name, tool.Annotations)
		}
	}
	description := lookup["import_trace"].Description
	if !strings.Contains(description, limit) || !strings.Contains(description, "REST") || !strings.Contains(description, "browser") {
		t.Error("import discovery omitted its encoded limit or raw transfer alternative")
	}
}

func ReadSavedOriginal(t *testing.T, ctx context.Context, session *Session, selection map[string]any, original []byte) {
	t.Helper()
	query := maps.Clone(selection)
	query["start"] = 0
	query["maxBytes"] = 701
	var actual []byte
	parts := 0
	for len(actual) < len(original) {
		result, err := session.CallResult(ctx, "LOOMSPAN_read_trace_artifact", query)
		if err != nil || result.IsError {
			t.Fatalf("download failed: %v %s", err, result.Text)
		}
		var output struct {
			Result struct {
				ActualStart  int
				ActualEnd    int
				TotalLength  int
				ContentType  string
				Encoding     string
				Content      string
				HasMore      bool
				Continuation string
			}
		}
		if err := json.Unmarshal(result.Structured, &output); err != nil {
			t.Fatal(err)
		}
		part := output.Result
		var text map[string]any
		var structured struct{ Result map[string]any }
		if json.Unmarshal([]byte(result.Text), &text) != nil || json.Unmarshal(result.Structured, &structured) != nil || !maps.EqualFunc(text, structured.Result, func(a, b any) bool {
			left, _ := json.Marshal(a)
			right, _ := json.Marshal(b)
			return bytes.Equal(left, right)
		}) {
			t.Fatal("download text and structured results differ")
		}
		evidence, ok := structured.Result["evidence"].(map[string]any)
		if !ok || evidence["uploadId"] != selection["uploadId"] || evidence["source"] != "SAVED_UPLOAD" ||
			evidence["namespace"] != selection["namespace"] || evidence["applicationId"] != selection["applicationId"] ||
			evidence["sessionId"] != nil || evidence["observedAt"] == nil {
			t.Fatal("download omitted the saved selection or reported parsed facts")
		}
		data := []byte(part.Content)
		switch part.Encoding {
		case "TEXT":
		case "BASE64":
			data, err = base64.StdEncoding.DecodeString(part.Content)
		default:
			t.Fatalf("unexpected range encoding %q", part.Encoding)
		}
		if err != nil || part.ContentType != "application/x-ndjson" || part.TotalLength != len(original) ||
			part.ActualStart != len(actual) || part.ActualEnd != len(actual)+len(data) || len(data) == 0 || len(data) > 701 {
			t.Fatalf("invalid range at offset %d: start=%d end=%d total=%d", len(actual), part.ActualStart, part.ActualEnd, part.TotalLength)
		}
		actual = append(actual, data...)
		parts++
		more := len(actual) < len(original)
		if part.HasMore != more || (part.Continuation != "") != more {
			t.Fatal("wrong final range or continuation")
		}
		delete(query, "start")
		query["continuation"] = part.Continuation
	}
	if parts < 2 || !bytes.Equal(actual, original) {
		t.Fatal("bounded ranges did not reconstruct the original")
	}
}

// PadNDJSON adds JSON whitespace while keeping every physical line below 1 MiB.
func PadNDJSON(t *testing.T, raw []byte, minimum int) []byte {
	t.Helper()
	lines := bytes.SplitAfter(raw, []byte("\n"))
	var padded bytes.Buffer
	remaining := minimum - len(raw)
	for _, line := range lines {
		if len(line) != 0 && remaining > 0 {
			count := min(remaining, (1<<20)-1024-len(line))
			padded.Write(bytes.Repeat([]byte{' '}, count))
			remaining -= count
		}
		padded.Write(line)
	}
	if remaining > 0 {
		t.Fatal("fixture has too few records for its transport test")
	}
	return padded.Bytes()
}
