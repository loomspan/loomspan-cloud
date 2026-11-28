package publicationpack

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestVariableFixtureCorpus(t *testing.T) {
	root := filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-variable-fixtures")
	cases, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("materialize the pinned variable corpus: %v", err)
	}
	count := 0
	for _, entry := range cases {
		if !entry.IsDir() {
			continue
		}
		count++
		t.Run(entry.Name(), func(t *testing.T) {
			dir := filepath.Join(root, entry.Name())
			var expected struct {
				Documents   []struct{ Source, Kind string }
				Names       []string
				Occurrences []VariableOccurrence
				Failure     struct {
					Phase, Reason string
					Locations     []Location
				}
			}
			if err := json.Unmarshal(readCorpusFile(t, dir, "expected.json"), &expected); err != nil {
				t.Fatal(err)
			}
			var docs []Document
			for _, document := range expected.Documents {
				docs = append(docs, Document{document.Source, readCorpusFile(t, dir, document.Source), document.Kind == "execution"})
			}
			got, issues, err := Discover(docs)
			if err != nil {
				t.Fatal(err)
			}
			if expected.Failure.Phase == "discovery" {
				var want []VariableIssue
				for _, location := range expected.Failure.Locations {
					want = append(want, VariableIssue{expected.Failure.Reason, location.Source, location.Path})
				}
				if !slices.Equal(issues, want) {
					t.Fatalf("issues = %+v, want %+v", issues, want)
				}
				return
			}
			if len(issues) != 0 || !slices.Equal(got.Names, expected.Names) || !slices.Equal(got.Occurrences, expected.Occurrences) {
				t.Fatalf("discovery = %+v, issues = %+v, want %+v %+v", got, issues, expected.Names, expected.Occurrences)
			}
		})
	}
	if count == 0 {
		t.Fatal("no pinned variable corpus cases")
	}
}

func readCorpusFile(t *testing.T, dir, file string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestVariableExpansionLimits(t *testing.T) {
	for _, tc := range []struct{ name, yaml, reason string }{
		{"recursive", "x: &loop [*loop]\n", "recursive-alias"},
		{"exactly one million", logicalNodes(8), ""},
		{"one over", logicalNodes(9), "expanded-yaml-limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, issues, err := Discover([]Document{{"skill.yaml", []byte(tc.yaml), false}})
			if err != nil {
				t.Fatal(err)
			}
			if (tc.reason == "" && len(issues) != 0) ||
				(tc.reason != "" && !slices.Equal(issues, []VariableIssue{{tc.reason, "skill.yaml", ""}})) {
				t.Fatalf("issues = %+v, want reason %q", issues, tc.reason)
			}
		})
	}
}

func logicalNodes(tail int) string {
	// The first five sequences expand to 10, 101, 1,011, 10,111, and
	// 101,111 nodes. The sixth fills the remaining budget with a short tail.
	var out strings.Builder
	out.WriteString("a: &a [" + strings.TrimSuffix(strings.Repeat("0,", 9), ",") + "]\n")
	for ch := byte('b'); ch <= 'e'; ch++ {
		fmt.Fprintf(&out, "%c: &%c [%s]\n", ch, ch, strings.TrimSuffix(strings.Repeat("*"+string(ch-1)+",", 10), ","))
	}
	fmt.Fprintf(&out, "f: [%s%s%s%s%s%s]\n", strings.Repeat("*e,", 8), strings.Repeat("*d,", 7),
		strings.Repeat("*c,", 7), strings.Repeat("*b,", 8), strings.Repeat("*a,", 9), strings.TrimSuffix(strings.Repeat("0,", tail), ","))
	return out.String()
}

func TestVariableScalarTypingAndAliasLocations(t *testing.T) {
	authored := "executor: http\nconfig:\n  <<: &ref {$var: ! 123}\n  quoted: *ref\n  plain: {$var: !!str true}\n  timestamp: {$var: 2020-01-01}\n  multi: {$var: false, nested: {$var: later}}\n"
	got, issues, err := Discover([]Document{{"skill.yaml", []byte(authored), false}})
	if err != nil {
		t.Fatal(err)
	}
	want := []VariableOccurrence{
		{"123", "skill.yaml", "config[\"<<\"]"}, {"123", "skill.yaml", "config.quoted"},
		{"true", "skill.yaml", "config.plain"}, {"2020-01-01", "skill.yaml", "config.timestamp"},
		{"later", "skill.yaml", "config.multi.nested"},
	}
	if len(issues) != 0 || !slices.Equal(got.Occurrences, want) {
		t.Fatalf("discovery = %+v, issues = %+v", got, issues)
	}
	for _, tc := range []struct{ marker, reason string }{
		{"'\\u00a0'", ""}, {"\"\\u00a0\"", "blank-name"}, {"\"\\u001cword\"", "padded-name"},
		{"null", "name-must-be-string"}, {"1.25e+2", "name-must-be-string"},
	} {
		_, issues, err := Discover([]Document{{"skill.yaml", []byte("executor: x\nconfig: {value: {$var: " + tc.marker + "}}\n"), false}})
		if err != nil {
			t.Fatal(err)
		}
		if (tc.reason == "" && len(issues) != 0) ||
			(tc.reason != "" && (len(issues) != 1 || issues[0].Reason != tc.reason)) {
			t.Errorf("%s: issues = %+v, want reason %q", tc.marker, issues, tc.reason)
		}
	}
}

func TestVariableDiagnosticByteBudget(t *testing.T) {
	documents := []Document{
		{Source: "loomspan/execution.yaml", Execution: true, Authored: []byte(`loomspan:
  connections:
    "x.\t<\u2028": &reference {$var: "region<&"}
    repeated: *reference
`)},
		{Source: "loomspan/skills/日本語<.yaml", Authored: []byte(`executor: x
config:
  "quote\" and slash\\": {$var: "\u0001"
  }
  "\u0002\b\f\n\r\té": [{$var: "😀"}]
`)},
	}
	want, issues, err := Discover(documents)
	if err != nil || len(issues) != 0 || len(want.Occurrences) != 4 {
		t.Fatalf("valid document discovery = %+v, %+v, %v", want, issues, err)
	}
	encoded, err := json.Marshal(want.Occurrences)
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{len(encoded), len(encoded) + 1} {
		got, issues, err := discover(documents, nil, limit)
		if err != nil || len(issues) != 0 || !slices.Equal(got.Occurrences, want.Occurrences) || !slices.Equal(got.Names, want.Names) {
			t.Fatalf("budget %d changed discoveries: %+v, %+v, %v", limit, got, issues, err)
		}
	}
	got, issues, err := discover(documents, nil, len(encoded)-1)
	failure, ok := err.(*PreflightError)
	if !ok || failure.Reason != variableDiagnosticLimitReason || len(got.Occurrences) != 0 || len(issues) != 0 {
		t.Fatalf("too much diagnostic data = %+v, %+v, %v", got, issues, err)
	}
}

func TestJSONStringContentBytes(t *testing.T) {
	var ascii [128]byte
	for i := range ascii {
		ascii[i] = byte(i)
	}
	for _, s := range []string{"", string(ascii[:]), "é\u2028\u2029日本語😀�", "invalid \xff UTF-8"} {
		encoded, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := jsonStringContentBytes(s), len(encoded)-2; got != want {
			t.Fatalf("JSON string content length = %d, want %d for %q", got, want, s)
		}
	}
}
