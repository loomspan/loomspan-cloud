package publicationpack

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestRewriteNamespacePreservesContent(t *testing.T) {
	const destination = "u15-destination"
	const body = "Use u1-sales:echo and external:skill.\r\nKeep these bytes.\r\n"
	const frontmatter = "---\r\nname: u1-sales\r\ndescription: Read u1-sales metadata.\n---\r\n"
	const configured = "loomspan: {executor-config: {u1-sales: {worker: {nested: {url: 'u1-sales:echo'}}}}}\n"
	const skill = "name: echo\nexecutor: echo\nconfig: {local: echo, old: 'u1-sales:echo', remote: 'external:skill'}\n"
	original := fixtureArchive(t,
		fixtureEntry{namespace + "/", "", zip.Deflate, fs.ModeDir | 0750},
		fixtureEntry{namespace + "/SKILL.md", frontmatter + body, zip.Deflate, 0640},
		fixtureEntry{namespace + "/" + executionPath, configured, zip.Store, 0644},
		fixtureEntry{namespace + "/loomspan/skills/skill.yaml", skill, zip.Deflate, 0644},
		fixtureEntry{namespace + "/scripts/u1-sales/café.sh", "#!/bin/sh\n", zip.Store, 0755},
		fixtureEntry{namespace + "/references/caf\x82", "CP437 authored name", zip.Store, 0644},
	)
	originalSnapshot := bytes.Clone(original)
	promoted := requirePromotedPack(t, namespace, destination, original)
	if repeated := requirePromotedPack(t, namespace, destination, original); !bytes.Equal(repeated, promoted) {
		t.Fatal("equivalent transforms produced different ZIP bytes")
	}
	if !bytes.Equal(original, originalSnapshot) {
		t.Fatal("transformation changed its input ZIP")
	}
	entries := promotedZIPEntries(t, promoted)
	wantPaths := []string{
		destination + "/", destination + "/SKILL.md", destination + "/" + executionPath,
		destination + "/loomspan/skills/skill.yaml", destination + "/scripts/u1-sales/café.sh",
		destination + "/references/café",
	}
	var paths []string
	for _, entry := range entries {
		paths = append(paths, entry.Name)
	}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("paths = %q, want %q", paths, wantPaths)
	}
	if entries[0].Mode() != fs.ModeDir|0750 || entries[4].Mode() != 0755 {
		t.Fatalf("directory and executable modes changed: %v %v", entries[0].Mode(), entries[4].Mode())
	}
	if got := promotedEntryBytes(t, entries[3]); string(got) != skill {
		t.Fatalf("skill bytes changed: %q", got)
	}
	for i, want := range map[int]string{4: "#!/bin/sh\n", 5: "CP437 authored name"} {
		if got := promotedEntryBytes(t, entries[i]); string(got) != want {
			t.Fatalf("asset %d bytes = %q", i, got)
		}
	}
	opening, header, closing, instructions, err := splitCompanionFrontmatter(promotedEntryBytes(t, entries[1]))
	if err != nil || string(opening) != "---\r\n" || string(closing) != "\n---\r\n" || string(instructions) != body {
		t.Fatalf("companion delimiters or body changed: %q %q %q %v", opening, closing, instructions, err)
	}
	front := parsePromotedDocument(t, header)
	assertPromotedYAMLString(t, front, destination, "name")
	assertPromotedYAMLString(t, front, "Read u1-sales metadata.", "description")
	cfg := parsePromotedDocument(t, promotedEntryBytes(t, entries[2]))
	assertPromotedYAMLString(t, cfg, "u1-sales:echo", "loomspan", "executor-config", destination, "worker", "nested", "url")

	withoutOwner := fixtureArchive(t, withRequired()...)
	entries = promotedZIPEntries(t, requirePromotedPack(t, namespace, destination, withoutOwner))
	if !bytes.Equal(promotedEntryBytes(t, entries[1]), []byte(execution)) {
		t.Fatal("execution document without an executor owner changed")
	}
}

func TestRewriteNamespaceSameApplication(t *testing.T) {
	authored := fixtureArchive(t, withRequired(fixtureEntry{namespace + "/asset", "bytes", zip.Deflate, 0751})...)
	rewritten := requirePromotedPack(t, namespace, namespace, authored)
	if !bytes.Equal(authored, rewritten) {
		t.Fatal("same-namespace ZIP bytes changed")
	}
}

func TestRewriteNamespaceYAMLIsolation(t *testing.T) {
	const destination = "true"
	cases := []string{
		"name: &name u1-sales\ndescription: *name\nmetadata: {source: *name}",
		"description: &name u1-sales\nname: *name\nmetadata: {source: *name}",
	}
	const configuration = `original: &settings
  executor-config: &owners
    &owner u1-sales: {worker: {nested: ! true, parameter: {$var: endpoint}}}
loomspan: *settings
other: *owners
name: *owner
`
	for _, fields := range cases {
		original := fixtureArchive(t,
			fixtureEntry{namespace + "/SKILL.md", "---\n" + fields + "\n---\nKeep body.\n", zip.Deflate, 0644},
			fixtureEntry{namespace + "/" + executionPath, configuration, zip.Store, 0644},
		)
		promoted := requirePromotedPack(t, namespace, destination, original)
		entries := promotedZIPEntries(t, promoted)
		_, header, _, _, err := splitCompanionFrontmatter(promotedEntryBytes(t, entries[0]))
		if err != nil {
			t.Fatal(err)
		}
		front := parsePromotedDocument(t, header)
		assertPromotedYAMLString(t, front, destination, "name")
		assertPromotedYAMLString(t, front, namespace, "description")
		assertPromotedYAMLString(t, front, namespace, "metadata", "source")
		cfg := parsePromotedDocument(t, promotedEntryBytes(t, entries[1]))
		assertPromotedYAMLString(t, cfg, namespace, "name")
		assertPromotedYAMLString(t, cfg, "true", "original", "executor-config", namespace, "worker", "nested")
		assertPromotedYAMLString(t, cfg, "true", "other", namespace, "worker", "nested")
		assertPromotedYAMLString(t, cfg, "true", "loomspan", "executor-config", destination, "worker", "nested")
		inspected, err := Inspect(destination, promoted)
		if err != nil || !reflect.DeepEqual(inspected.Variables, Discovery{
			Names: []string{"endpoint"}, Occurrences: []VariableOccurrence{{"endpoint", executionPath, "loomspan.executor-config.true.worker.parameter"}},
		}) {
			t.Fatalf("destination variables = %+v, error %v", inspected.Variables, err)
		}
		if again := requirePromotedPack(t, namespace, destination, original); !bytes.Equal(promoted, again) {
			t.Fatal("alias rewriting was not deterministic")
		}
	}
}

func TestRewriteNamespaceLimits(t *testing.T) {
	destination := "u123-" + strings.Repeat("d", 40)
	padded := fixtureEntry{path: namespace + "/asset", method: zip.Store}
	padded.content = strings.Repeat("x", MaxZIPBytes-len(fixtureArchive(t, withRequired(padded)...)))
	original := fixtureArchive(t, withRequired(padded)...)
	if _, err := Inspect(namespace, original); err != nil {
		t.Fatal(err)
	}
	_, err := RewriteNamespace(namespace, destination, original)
	assertPromotionPreflightError(t, err, "1000000 bytes")

	padded.method = zip.Deflate
	padded.content = strings.Repeat("x", MaxExpandedBytes-len(companion)-len(execution))
	original = fixtureArchive(t, withRequired(padded)...)
	if _, err := Inspect(namespace, original); err != nil {
		t.Fatal(err)
	}
	promoted, err := RewriteNamespace(namespace, destination, original)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Inspect(destination, promoted)
	assertPromotionPreflightError(t, err, "10000000 expanded bytes")

	longSkill := fixtureEntry{path: namespace + "/loomspan/skills/skill.yaml", content: "name: " + strings.Repeat("s", 30)}
	original = fixtureArchive(t, withRequired(longSkill)...)
	if _, err := Inspect(namespace, original); err != nil {
		t.Fatal(err)
	}
	promoted, err = RewriteNamespace(namespace, destination, original)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Inspect(destination, promoted)
	assertPromotionPreflightError(t, err, "exceeds 64 characters")

	_, err = RewriteNamespace(namespace, destination, fixtureArchive(t, withRequired(fixtureEntry{path: namespace + "/../escape"})...))
	assertPromotionPreflightError(t, err, "ambiguous path component")
	_, err = RewriteNamespace(namespace, destination, []byte("not a zip"))
	assertPromotionPreflightError(t, err, "ZIP")
}

func assertPromotionPreflightError(t *testing.T, err error, contains string) {
	t.Helper()
	var preflight *PreflightError
	if !errors.As(err, &preflight) || !strings.Contains(err.Error(), contains) {
		t.Fatalf("expected a preflight error containing %q, got %v", contains, err)
	}
}

func requirePromotedPack(t *testing.T, source, destination string, original []byte) []byte {
	t.Helper()
	if _, err := Inspect(source, original); err != nil {
		t.Fatal(err)
	}
	promoted, err := RewriteNamespace(source, destination, original)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(destination, promoted); err != nil {
		t.Fatal(err)
	}
	return promoted
}

func promotedZIPEntries(t *testing.T, data []byte) []*zip.File {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return archive.File
}

func promotedEntryBytes(t *testing.T, file *zip.File) []byte {
	t.Helper()
	part, err := file.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	body, err := io.ReadAll(part)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func parsePromotedDocument(t *testing.T, data []byte) *yaml.Node {
	t.Helper()
	document, reason := parseDocument(data)
	if reason != "" {
		t.Fatalf("invalid YAML: %q has %s", data, reason)
	}
	return document
}

func assertPromotedYAMLString(t *testing.T, node *yaml.Node, want string, path ...string) {
	t.Helper()
	for _, key := range path {
		node = field(node, key)
	}
	if got, ok := yamlString(node); !ok || got != want {
		t.Fatalf("YAML at %v = %q, want %q", path, got, want)
	}
}
