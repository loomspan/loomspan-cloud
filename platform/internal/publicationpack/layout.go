package publicationpack

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
	"go.yaml.in/yaml/v4"
)

const executionPath = "loomspan/execution.yaml"

func checkExecutionLayout(entry zipEntry, relative string) (execution, skill bool, err error) {
	if len(entry.components) < 2 || compareFolded(entry.components[1], "loomspan") != 0 {
		return false, false, nil
	}
	if entry.directory && relative == "loomspan/" {
		return false, false, nil
	}
	if !entry.directory && relative == executionPath {
		return true, false, nil
	}
	if len(entry.components) >= 3 && compareFolded(entry.components[2], "skills") == 0 {
		for _, component := range entry.components[1:] {
			if component != strings.ToLower(component) {
				return false, false, invalid(relative, "expected lowercase skill path component %q", component)
			}
		}
		if entry.components[1] == "loomspan" && entry.components[2] == "skills" {
			if entry.directory {
				return false, false, nil
			}
			if len(entry.components) >= 4 && strings.HasSuffix(relative, ".yaml") {
				return false, true, nil
			}
		}
	}
	return false, false, invalid(relative, "invalid execution layout")
}

func checkCompanion(namespace string, authored []byte) error {
	const source = "SKILL.md"
	if len(authored) == 0 {
		return invalid(source, "required companion instructions are missing or empty")
	}
	_, frontmatter, _, body, err := splitCompanionFrontmatter(authored)
	if err != nil {
		return err
	}
	if blank(string(body)) {
		return invalid(source, "instructions body must be nonblank")
	}
	root, reason := parseDocument(frontmatter)
	if reason != "" || root.Kind != yaml.MappingNode {
		return invalid(source, "invalid YAML frontmatter")
	}
	seen := make(map[string]bool)
	for i := 0; i < len(root.Content); i += 2 {
		name, ok := yamlString(root.Content[i])
		if !ok || seen[name] {
			return invalid(source, "invalid or duplicate frontmatter field %q", name)
		}
		seen[name] = true
		value, text := yamlString(root.Content[i+1])
		switch name {
		case "name":
			if !text || value != namespace {
				return invalid(source, "name must match %q", namespace)
			}
		case "description":
			if !text || blank(value) || utf8.RuneCountInString(value) > 1024 {
				return invalid(source, "description must be a nonblank string of at most 1024 characters")
			}
		case "compatibility":
			if !text || blank(value) || utf8.RuneCountInString(value) > 500 {
				return invalid(source, "compatibility must be a nonblank string of at most 500 characters")
			}
		case "license", "allowed-tools":
			if !text {
				return invalid(source, "%s must be a string", name)
			}
		case "metadata":
			if !stringMap(dereference(root.Content[i+1])) {
				return invalid(source, "metadata must map strings to strings")
			}
		default:
			return invalid(source, "unsupported frontmatter field %q", name)
		}
	}
	for _, required := range []string{"name", "description"} {
		if !seen[required] {
			return invalid(source, "required frontmatter field %q is missing", required)
		}
	}
	return nil
}

// splitCompanionFrontmatter retains the exact delimiter lines and body.
func splitCompanionFrontmatter(authored []byte) (opening, frontmatter, closing, body []byte, err error) {
	line, rest, found := bytes.Cut(authored, []byte("\n"))
	if !utf8.Valid(authored) || !found || !bytes.Equal(bytes.TrimSuffix(line, []byte("\r")), []byte("---")) {
		return nil, nil, nil, nil, invalid("SKILL.md", "expected UTF-8 Markdown beginning with YAML frontmatter")
	}
	start := len(line) + 1
	for offset := start; found; offset += len(line) + 1 {
		line, rest, found = bytes.Cut(rest, []byte("\n"))
		if found && offset > start && bytes.Equal(bytes.TrimSuffix(line, []byte("\r")), []byte("---")) {
			separator := offset - 1
			if separator > start && authored[separator-1] == '\r' {
				separator--
			}
			return authored[:start], authored[start:separator], authored[separator : offset+len(line)+1], rest, nil
		}
	}
	return nil, nil, nil, nil, invalid("SKILL.md", "expected closed YAML frontmatter and an instructions body")
}

func stringMap(root *yaml.Node) bool {
	if root.Kind != yaml.MappingNode {
		return false
	}
	seen := make(map[string]bool)
	for i := 0; i < len(root.Content); i += 2 {
		key, keyOK := yamlString(root.Content[i])
		_, valueOK := yamlString(root.Content[i+1])
		if !keyOK || !valueOK || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

func checkDeclarations(namespace string) func(Document, *yaml.Node) error {
	names := make(map[string]string)
	return func(doc Document, root *yaml.Node) error {
		if doc.Execution {
			return checkExecution(namespace, root)
		}
		if root.Kind != yaml.MappingNode {
			return invalid(doc.Source, "expected a skill declaration mapping with a name")
		}
		var declaredName *yaml.Node
		for i := 0; i < len(root.Content); i += 2 {
			if key, ok := yamlString(root.Content[i]); ok && key == "name" {
				if declaredName != nil {
					return invalid(doc.Source, "duplicate skill name field")
				}
				declaredName = root.Content[i+1]
			}
		}
		name, ok := yamlString(declaredName)
		if !ok || !skillidentity.ValidNamespace(name) {
			return invalid(doc.Source, "name must be a valid local skill name")
		}
		if !skillidentity.ValidQualified(namespace+":"+name, namespace, name) {
			return invalid(doc.Source, "qualified skill %q exceeds 64 characters including separators", namespace+":"+name)
		}
		if prior, exists := names[name]; exists {
			return invalid(doc.Source, "duplicate skill name %q also declared in %q", name, prior)
		}
		names[name] = doc.Source
		return nil
	}
}

func checkExecution(namespace string, root *yaml.Node) error {
	if root.Kind != yaml.MappingNode {
		return invalid(executionPath, "expected a loomspan configuration mapping")
	}
	found := false
	for i := 0; i < len(root.Content); i += 2 {
		key, ok := yamlString(root.Content[i])
		if !ok || key != "loomspan" {
			continue
		}
		configuration := dereference(root.Content[i+1])
		if found || configuration.Kind != yaml.MappingNode {
			return invalid(executionPath, "expected exactly one loomspan configuration mapping")
		}
		found = true
		for j := 0; j < len(configuration.Content); j += 2 {
			name, _ := yamlString(configuration.Content[j])
			switch name {
			case "session", "execution-trace":
				return invalid(executionPath, "loomspan.%s is reserved for administrative settings", name)
			case "executor-config":
				owners := dereference(configuration.Content[j+1])
				if owners.Kind != yaml.MappingNode {
					return invalid(executionPath, "loomspan.executor-config must be a mapping from the assigned namespace")
				}
				for k := 0; k < len(owners.Content); k += 2 {
					owner, valid := yamlString(owners.Content[k])
					if !valid || owner != namespace {
						return invalid(executionPath, "%s: executor owner must match %q", valuePath("loomspan.executor-config", owners.Content[k], k/2), namespace)
					}
				}
			}
		}
	}
	if !found {
		return invalid(executionPath, "expected a loomspan configuration mapping")
	}
	return nil
}
