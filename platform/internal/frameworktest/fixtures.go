package frameworktest

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func inputPath(parts ...string) string {
	return filepath.Join(append([]string{"..", "..", "..", ".framework-inputs"}, parts...)...)
}

// CompatibilityVersion reads the version from the materialized Framework pin.
func CompatibilityVersion(t *testing.T) string {
	t.Helper()
	filename := inputPath("pom.xml")
	var pom struct {
		Version string `xml:"version"`
	}
	if err := xml.Unmarshal(readBytes(t, filename), &pom); err != nil || pom.Version == "" {
		t.Fatalf("invalid Framework version in %s: %v", filename, err)
	}
	return pom.Version
}

// Trace returns the current Framework producer fixture without changing its bytes.
func Trace(t *testing.T, name string) []byte {
	t.Helper()
	return readBytes(t, tracePath(name))
}

func tracePath(name string) string {
	return inputPath("loomspan-console-fixtures", "traces", name+".ndjson")
}

func readBytes(t *testing.T, filename string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TraceWithVersion loads a current producer trace and adapts its
// compatibility marker for a test server without changing the remaining bytes.
func TraceWithVersion(t *testing.T, name, version string) []byte {
	t.Helper()
	filename := tracePath(name)
	raw := readBytes(t, filename)
	header, rest, hasNewline := bytes.Cut(raw, []byte("\n"))
	var start struct {
		RecordType string `json:"recordType"`
		Metadata   struct {
			CompatibilityVersion string `json:"consoleCompatibilityVersion"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(header, &start); err != nil || !hasNewline || start.RecordType != "TRACE_STARTED" || start.Metadata.CompatibilityVersion == "" {
		t.Fatalf("%s has no valid compatibility marker in its trace header: %v", filename, err)
	}
	const field = `"consoleCompatibilityVersion":`
	marker := []byte(field + strconv.Quote(start.Metadata.CompatibilityVersion))
	if bytes.Count(header, marker) != 1 {
		t.Fatalf("%s must have one exact compatibility marker in its trace header", filename)
	}
	updated := bytes.Replace(header, marker, []byte(field+strconv.Quote(version)), 1)
	return append(append(updated, '\n'), rest...)
}
