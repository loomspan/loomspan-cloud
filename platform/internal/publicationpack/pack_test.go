package publicationpack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"strings"
	"testing"
)

const namespace = "u1-sales"
const companion = "---\nname: u1-sales\ndescription: Use this application to look up sales.\n---\nAsk for the order number.\n"
const execution = "loomspan: {}\n"

type fixtureEntry struct {
	path, content string
	method        uint16
	mode          fs.FileMode
}

func fixtureArchive(t *testing.T, entries ...fixtureEntry) []byte {
	t.Helper()
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.path, Method: entry.method}
		if entry.mode != 0 {
			header.SetMode(entry.mode)
		}
		part, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(entry.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func withRequired(entries ...fixtureEntry) []fixtureEntry {
	return append([]fixtureEntry{{namespace + "/SKILL.md", companion, zip.Store, 0},
		{namespace + "/" + executionPath, execution, zip.Store, 0}}, entries...)
}

func expectInvalid(t *testing.T, data []byte, contains ...string) {
	t.Helper()
	_, err := Inspect(namespace, data)
	var preflight *PreflightError
	if !errors.As(err, &preflight) {
		t.Fatalf("Inspect error = %v, want preflight error", err)
	}
	for _, part := range contains {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("Inspect error = %q, want %q", err, part)
		}
	}
}

func TestPackLimits(t *testing.T) {
	t.Run("original ZIP", func(t *testing.T) {
		asset := fixtureEntry{path: namespace + "/asset", method: zip.Store}
		overhead := len(fixtureArchive(t, withRequired(asset)...))
		asset.content = strings.Repeat("x", MaxZIPBytes-overhead)
		exact := fixtureArchive(t, withRequired(asset)...)
		original := bytes.Clone(exact)
		pack, err := Inspect(namespace, exact)
		if err != nil || len(exact) != MaxZIPBytes || pack.Digest != sha256.Sum256(original) || !bytes.Equal(original, exact) {
			t.Fatalf("ZIP size or original content check: %d, %v", len(exact), err)
		}
		asset.content += "x"
		expectInvalid(t, fixtureArchive(t, withRequired(asset)...), "1000000 bytes")
	})
	t.Run("expanded bytes", func(t *testing.T) {
		asset := fixtureEntry{namespace + "/references/companion", strings.Repeat("a", MaxExpandedBytes-len(companion)-len(execution)), zip.Deflate, 0}
		if _, err := Inspect(namespace, fixtureArchive(t, withRequired(asset)...)); err != nil {
			t.Fatal(err)
		}
		asset.content += "a"
		expectInvalid(t, fixtureArchive(t, withRequired(asset)...), "references/companion", "10000000 expanded bytes")
	})
	t.Run("entries including directories", func(t *testing.T) {
		entries := withRequired()
		for len(entries) < MaxEntries {
			entries = append(entries, fixtureEntry{path: fmt.Sprintf("%s/entry-%04d/", namespace, len(entries))})
		}
		if _, err := Inspect(namespace, fixtureArchive(t, entries...)); err != nil {
			t.Fatal(err)
		}
		expectInvalid(t, fixtureArchive(t, append(entries, fixtureEntry{path: namespace + "/over/"})...), "1000 entries")
	})
	t.Run("variable diagnostics", func(t *testing.T) {
		const source = "loomspan/skills/size.yaml"
		const repeated = 128
		paths := []VariableOccurrence{{Name: "v", Source: source, Path: "config.base."}}
		for i := range repeated - 1 {
			paths = append(paths, VariableOccurrence{Name: "v", Source: source, Path: fmt.Sprintf("config.item-%d.", i)})
		}
		paths = append(paths, VariableOccurrence{Name: "w", Source: source, Path: "config."})
		framing, err := json.Marshal(paths)
		if err != nil {
			t.Fatal(err)
		}
		pathBudget := MaxVariableDiagnosticsBytes - len(framing)
		repeatedLength := pathBudget/repeated - 1
		finalLength := pathBudget - repeatedLength*repeated
		var authored strings.Builder
		fmt.Fprintf(&authored, "name: echo\nexecutor: echo\nconfig:\n  base: &reference\n    ? %s\n    : {$var: v}\n", strings.Repeat("v", repeatedLength))
		for i := range repeated - 1 {
			fmt.Fprintf(&authored, "  item-%d: *reference\n", i)
		}
		authored.WriteString("  ? " + strings.Repeat("w", finalLength))
		inspect := func(extra string) (Pack, error) {
			skill := fixtureEntry{path: namespace + "/" + source, content: authored.String() + extra + "\n  : {$var: w}\n"}
			return Inspect(namespace, fixtureArchive(t, withRequired(skill)...))
		}
		pack, err := inspect("")
		if err != nil || len(pack.Variables.Occurrences) != repeated+1 ||
			len(pack.Variables.Occurrences[0].Path) != len("config.base.")+repeatedLength ||
			len(pack.Variables.Occurrences[repeated].Path) != len("config.")+finalLength {
			t.Fatalf("valid ZIP at diagnostic limit returned %d occurrences, %v", len(pack.Variables.Occurrences), err)
		}
		_, err = inspect("w")
		var failure *PreflightError
		if !errors.As(err, &failure) || failure.Reason != variableDiagnosticLimitReason {
			t.Fatalf("one byte over diagnostic limit returned %v", err)
		}
	})
}

func TestVariableNameByteLimit(t *testing.T) {
	const source = "loomspan/skills/name.yaml"
	for _, tt := range []struct {
		name string
		want string
	}{
		{strings.Repeat("x", 256), ""},
		{strings.Repeat("x", 257), "name-too-long"},
		{strings.Repeat("é", 128), ""},
		{strings.Repeat("é", 128) + "x", "name-too-long"},
		{"A\x00B C", ""},
	} {
		skill := fixtureEntry{path: namespace + "/" + source,
			content: fmt.Sprintf("name: echo\nexecutor: echo\nconfig: {value: {$var: %s}}\n", mustJSONName(t, tt.name))}
		pack, err := Inspect(namespace, fixtureArchive(t, withRequired(skill)...))
		if tt.want == "" {
			if err != nil || len(pack.Variables.Names) != 1 || pack.Variables.Names[0] != tt.name {
				t.Fatalf("discovery of %d-byte name failed: %v", len(tt.name), err)
			}
		} else {
			var failure *PreflightError
			if !errors.As(err, &failure) || failure.Reason != tt.want || len(failure.Locations) != 1 ||
				failure.Locations[0].Source != source || failure.Locations[0].Path != "config.value" {
				t.Fatalf("discovery of %d-byte name = %v, want %s at authored path", len(tt.name), err, tt.want)
			}
		}
	}
}

func mustJSONName(t *testing.T, name string) string {
	t.Helper()
	raw, err := json.Marshal(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPackLayout(t *testing.T) {
	entries := []fixtureEntry{
		{path: namespace + "/"}, {path: namespace + "/loomspan/"}, {path: namespace + "/loomspan/skills/"},
		{path: namespace + "/loomspan/skills/nested/"},
		{path: namespace + "/loomspan/skills/nested/file-differs.yaml", content: "name: declared\nexecutor: http\nconfig: {value: {$var: region}}\n"},
	}
	pack, err := Inspect(namespace, fixtureArchive(t, withRequired(entries...)...))
	if err != nil || len(pack.Variables.Occurrences) != 1 || pack.Variables.Occurrences[0].Path != "config.value" {
		t.Fatalf("Inspect = %+v, %v", pack, err)
	}
	for _, tc := range []struct {
		name    string
		entry   fixtureEntry
		message []string
	}{
		{"wrong root", fixtureEntry{path: "u2-sales/a"}, []string{"u2-sales/a", "u1-sales"}},
		{"duplicate", fixtureEntry{path: namespace + "/SKILL.md"}, []string{"SKILL.md", "collision"}},
		{"case collision", fixtureEntry{path: namespace + "/Skill.md"}, []string{"Skill.md", "SKILL.md"}},
		{"implied case collision", fixtureEntry{path: namespace + "/Loomspan/data"}, []string{"Loomspan/data", executionPath}},
		{"file ancestor", fixtureEntry{path: namespace + "/loomspan"}, []string{"loomspan", executionPath}},
		{"traversal", fixtureEntry{path: namespace + "/references/../SKILL.md"}, []string{"ambiguous path"}},
		{"control", fixtureEntry{path: namespace + "/control\x7f"}, []string{"control character"}},
		{"backslash", fixtureEntry{path: namespace + "/a\\b"}, []string{"ambiguous separator"}},
		{"symbolic link", fixtureEntry{path: namespace + "/link", mode: fs.ModeSymlink | 0777}, []string{"link", "unsupported"}},
		{"extra file", fixtureEntry{path: namespace + "/loomspan/notes.md"}, []string{"loomspan/notes.md", "layout"}},
		{"extra directory", fixtureEntry{path: namespace + "/loomspan/other/"}, []string{"loomspan/other/", "layout"}},
		{"uppercase skill component", fixtureEntry{path: namespace + "/loomspan/skills/Nested/file.yaml"}, []string{"loomspan/skills/Nested/file.yaml", "Nested"}},
		{"noncanonical skill directory", fixtureEntry{path: namespace + "/loomspan/ſkills/file.yaml", content: "name: ordinary\n"}, []string{"loomspan/ſkills/file.yaml", "layout"}},
		{"invalid name", fixtureEntry{path: namespace + "/loomspan/skills/file.yaml", content: "name: Wrong\n"}, []string{"loomspan/skills/file.yaml", "name"}},
		{"invalid YAML", fixtureEntry{path: namespace + "/loomspan/skills/file.yaml", content: "name: ["}, []string{"invalid-yaml"}},
		{"multi-document YAML", fixtureEntry{path: namespace + "/loomspan/skills/file.yaml", content: "name: first\n---\nname: second\n"}, []string{"invalid-yaml"}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectInvalid(t, fixtureArchive(t, withRequired(tc.entry)...), tc.message...) })
	}
	for _, field := range []string{"session", "execution-trace"} {
		entries := withRequired()
		entries[1].content = "loomspan: {" + field + ": {}}\n"
		expectInvalid(t, fixtureArchive(t, entries...), executionPath, "loomspan."+field)
	}
	owner := withRequired()
	owner[1].content = "loomspan: {executor-config: {u2-sales: {}}}\n"
	expectInvalid(t, fixtureArchive(t, owner...), executionPath, "loomspan.executor-config.u2-sales")
	duplicates := withRequired(
		fixtureEntry{path: namespace + "/loomspan/skills/a.yaml", content: "name: repeated\n"},
		fixtureEntry{path: namespace + "/loomspan/skills/b.yaml", content: "name: repeated\n"},
	)
	expectInvalid(t, fixtureArchive(t, duplicates...), "a.yaml", "b.yaml", "repeated")
	length := withRequired(fixtureEntry{path: namespace + "/loomspan/skills/length.yaml", content: "name: " + strings.Repeat("a", 64-len(namespace)-2)})
	if _, err := Inspect(namespace, fixtureArchive(t, length...)); err != nil {
		t.Fatal(err)
	}
	length[2].content += "a"
	expectInvalid(t, fixtureArchive(t, length...), "loomspan/skills/length.yaml", "64 characters")
	for _, tc := range []struct{ content, field string }{
		{"", "missing or empty"},
		{strings.Replace(companion, namespace, "different", 1), "name"},
		{strings.Replace(companion, "Use this application to look up sales.", "true", 1), "description"},
		{strings.Replace(companion, "Use this application to look up sales.", strings.Repeat("x", 1025), 1), "description"},
		{strings.Replace(companion, "description:", "compatibility: 4\ndescription:", 1), "compatibility"},
		{strings.Replace(companion, "description:", "metadata: {flag: false}\ndescription:", 1), "metadata"},
		{strings.Replace(companion, "Ask for the order number.", " ", 1), "body"},
	} {
		entries := withRequired()
		entries[0].content = tc.content
		expectInvalid(t, fixtureArchive(t, entries...), "SKILL.md", tc.field)
	}
}

func TestPackZIPMetadata(t *testing.T) {
	base := fixtureArchive(t, withRequired()...)
	for _, tc := range []struct {
		name    string
		offset  int
		value   byte
		message string
	}{
		{"local name", 30, 'x', "local name"},
		{"local method", 8, 8, "local name, flags or method"},
		{"local flags", 6, 0, "local name, flags or method"},
		{"companion CRC", 30 + len(namespace+"/SKILL.md"), 'x', "CRC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Clone(base)
			data[tc.offset] = tc.value
			expectInvalid(t, data, tc.message)
		})
	}
	t.Run("directory expanded data", func(t *testing.T) {
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		name := namespace + "/brokenx"
		file, err := writer.CreateRaw(&zip.FileHeader{Name: name, CRC32: crc32.ChecksumIEEE([]byte("x")), CompressedSize64: 1})
		if err != nil {
			t.Fatal(err)
		}
		file.Write([]byte("x"))
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		data := buffer.Bytes()
		central := binary.LittleEndian.Uint32(data[len(data)-zipEndSize+16:])
		data[30+len(name)-1] = '/'
		data[int(central)+zipCentralSize+len(name)-1] = '/'
		expectInvalid(t, data, "broken/", "directory contains file data")
	})
	t.Run("ZIP64 and misleading comment", func(t *testing.T) {
		wide := zip64DiscoveryView(base[:len(base)-zipEndSize], base[len(base)-zipEndSize:])
		end := len(wide) - zipEndSize
		binary.LittleEndian.PutUint32(wide[end+12:], 0xffffffff)
		binary.LittleEndian.PutUint16(wide[end+20:], zipEndSize)
		wide = append(wide, append([]byte("PK\x05\x06"), make([]byte, zipEndSize-4)...)...)
		original := bytes.Clone(wide)
		if _, err := Inspect(namespace, wide); err != nil || !bytes.Equal(wide, original) {
			t.Fatalf("Inspect ZIP64/comment: %v", err)
		}
	})
	t.Run("legacy CP437", func(t *testing.T) {
		data := fixtureArchive(t, withRequired(fixtureEntry{path: namespace + "/caf\x82.md", content: "asset"})...)
		// A flagged UTF-8 spelling of the same path must collide with CP437.
		duplicate := fixtureArchive(t, withRequired(fixtureEntry{path: namespace + "/caf\x82.md", content: "asset"},
			fixtureEntry{path: namespace + "/café.md", content: "duplicate"})...)
		if _, err := Inspect(namespace, data); err != nil {
			t.Fatal(err)
		}
		expectInvalid(t, duplicate, "café.md", "collision")
	})
}
