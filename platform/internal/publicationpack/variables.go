package publicationpack

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

type VariableOccurrence struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Path   string `json:"path"`
}

type VariableIssue struct {
	Reason string `json:"reason"`
	Source string `json:"source"`
	Path   string `json:"path"`
}

type Document struct {
	Source    string
	Authored  []byte
	Execution bool
}

type Discovery struct {
	Names       []string
	Occurrences []VariableOccurrence
}

func Discover(docs []Document) (Discovery, []VariableIssue, error) {
	return discover(docs, nil, MaxVariableDiagnosticsBytes)
}

func discover(docs []Document, check func(Document, *yaml.Node) error, limit int) (Discovery, []VariableIssue, error) {
	diagnostics := variableDiagnostics{remaining: limit - len("[]"), remainingLocations: limit - len("[]"), seen: make(map[string]bool)}
	var failures []VariableIssue
	for _, doc := range docs {
		root, reason := parseDocument(doc.Authored)
		if reason != "" {
			failures = append(failures, VariableIssue{Reason: reason, Source: doc.Source})
			continue
		}
		if check != nil {
			if err := check(doc, root); err != nil {
				return Discovery{}, nil, err
			}
		}
		issue, err := scanVariables(root, doc.Source, doc.Execution, &diagnostics)
		if err != nil {
			return Discovery{}, nil, err
		}
		if issue != nil {
			failures = append(failures, *issue)
		}
	}
	return diagnostics.discovery, failures, nil
}

func parseDocument(authored []byte) (*yaml.Node, string) {
	if !utf8.Valid(authored) {
		return nil, "invalid-yaml"
	}
	decoder := yaml.NewDecoder(bytes.NewReader(authored))
	var parsed, extra yaml.Node
	if err := decoder.Decode(&parsed); err != nil {
		return nil, "invalid-yaml"
	}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, "invalid-yaml"
	}
	if len(parsed.Content) == 0 {
		return nil, "invalid-yaml"
	}
	root := parsed.Content[0]
	preserveNonSpecificTags(root, authored)
	if _, err := expandedNodes(root, make(map[*yaml.Node]int)); err != nil {
		return nil, err.Error()
	}
	return root, ""
}

func scanVariables(root *yaml.Node, source string, execution bool, diagnostics *variableDiagnostics) (*VariableIssue, error) {
	walker := variableWalker{
		source: source, sourceJSONBytes: jsonStringContentBytes(source), diagnostics: diagnostics,
		nodes: make(map[*yaml.Node]bool), keys: make(map[*yaml.Node]pathStep), names: make(map[*yaml.Node]variableName),
	}
	if execution {
		walker.execution(field(root, "loomspan"))
	} else if field(root, "executor") != nil {
		if config := dereference(field(root, "config")); config != nil && config.Kind == yaml.MappingNode {
			walker.walk(config, literalPathStep("config"))
		}
	}
	return walker.issue, walker.err
}

const maxExpandedYAMLNodes = 1_000_000

func expandedNodes(node *yaml.Node, visited map[*yaml.Node]int) (int, error) {
	node = dereference(node)
	if node == nil || node.Kind == yaml.ScalarNode {
		return 1, nil
	}
	if size, ok := visited[node]; ok {
		if size < 0 {
			return 0, errors.New("recursive-alias")
		}
		return size, nil
	}
	visited[node] = -1
	count := 1
	for _, child := range node.Content {
		size, err := expandedNodes(child, visited)
		if err != nil {
			return 0, err
		}
		count += size
		if count > maxExpandedYAMLNodes {
			return 0, errors.New("expanded-yaml-limit")
		}
	}
	visited[node] = count
	return count, nil
}

type variableWalker struct {
	source          string
	sourceJSONBytes int
	diagnostics     *variableDiagnostics
	nodes           map[*yaml.Node]bool
	keys            map[*yaml.Node]pathStep
	names           map[*yaml.Node]variableName
	path            []pathStep
	pathJSONBytes   int
	issue           *VariableIssue
	err             error
}

func (w *variableWalker) execution(loomspan *yaml.Node) {
	loomspan = dereference(loomspan)
	if loomspan == nil || loomspan.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i < len(loomspan.Content) && !w.stopped(); i += 2 {
		section, _ := yamlString(loomspan.Content[i])
		if section != "connections" && section != "executor-config" {
			continue
		}
		values := dereference(loomspan.Content[i+1])
		if values == nil || values.Kind != yaml.MappingNode {
			continue
		}
		w.push(literalPathStep("loomspan." + section))
		for j := 0; j < len(values.Content) && !w.stopped(); j += 2 {
			if w.containsMarker(values.Content[j+1]) {
				w.walk(values.Content[j+1], w.valueStep(values.Content[j], j/2))
			}
		}
		w.pop()
	}
}

func (w *variableWalker) walk(node *yaml.Node, step pathStep) {
	node = dereference(node)
	if w.stopped() || !w.containsMarker(node) {
		return
	}
	w.push(step)
	defer w.pop()
	// A descendant's path cannot shrink. Stop before an over-budget path
	// can grow further, even while it exists only as separate segments.
	if w.pathJSONBytes > max(w.diagnostics.remaining, w.diagnostics.remainingLocations) {
		w.err = variableDiagnosticsTooLarge()
		return
	}
	if name := markerName(node); name != nil {
		w.record(name)
		return
	}
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content) && !w.stopped(); i += 2 {
			if w.containsMarker(node.Content[i]) {
				w.walk(node.Content[i], literalPathStep("{key#"+strconv.Itoa(i/2)+"}"))
			}
			if !w.stopped() && w.containsMarker(node.Content[i+1]) {
				w.walk(node.Content[i+1], w.valueStep(node.Content[i], i/2))
			}
		}
	case yaml.SequenceNode:
		for i, child := range node.Content {
			if w.stopped() {
				break
			}
			if w.containsMarker(child) {
				w.walk(child, literalPathStep("["+strconv.Itoa(i)+"]"))
			}
		}
	}
}

func (w *variableWalker) stopped() bool { return w.issue != nil || w.err != nil }

func markerName(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.MappingNode && len(node.Content) == 2 {
		if key, ok := yamlString(node.Content[0]); ok && key == "$var" {
			return node.Content[1]
		}
	}
	return nil
}

func (w *variableWalker) containsMarker(node *yaml.Node) bool {
	node = dereference(node)
	if node == nil || node.Kind == yaml.ScalarNode {
		return false
	}
	if found, ok := w.nodes[node]; ok {
		return found
	}
	found := markerName(node) != nil
	for _, child := range node.Content {
		if found {
			break
		}
		found = w.containsMarker(child)
	}
	w.nodes[node] = found
	return found
}

type variableName struct {
	text, reason string
	jsonBytes    int
}

func readVariableName(node *yaml.Node) variableName {
	name, ok := yamlString(node)
	if !ok {
		return variableName{reason: "name-must-be-string"}
	}
	if reason := VariableNameError(name); reason != "" {
		return variableName{reason: reason}
	}
	return variableName{text: name, jsonBytes: jsonStringContentBytes(name)}
}

const maxVariableNameBytes = 256

// VariableNameError returns the diagnostic reason shared by ZIP discovery and edits.
func VariableNameError(name string) string {
	first, _ := utf8.DecodeRuneInString(name)
	last, _ := utf8.DecodeLastRuneInString(name)
	switch {
	case !utf8.ValidString(name):
		return "invalid-name-encoding"
	case blank(name):
		return "blank-name"
	case frameworkWhitespace(first) || frameworkWhitespace(last):
		return "padded-name"
	case len(name) > maxVariableNameBytes:
		return "name-too-long"
	default:
		return ""
	}
}

func field(node *yaml.Node, name string) *yaml.Node {
	node = dereference(node)
	if node != nil && node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			if key, ok := yamlString(node.Content[i]); ok && key == name {
				return node.Content[i+1]
			}
		}
	}
	return nil
}

func dereference(node *yaml.Node) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

var (
	coreNumber = regexp.MustCompile(`^(?:[-+]?(?:\.[0-9]+|[0-9]+(?:\.[0-9]*)?)(?:[eE][-+]?[0-9]+)?|0o[0-7]+|0x[0-9a-fA-F]+|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	coreEnv    = regexp.MustCompile(`^\$\{[ \t\n\v\f\r]*(?:[A-Za-z0-9_]+(?::?[-?][A-Za-z0-9_]*)?)?[ \t\n\v\f\r]*\}$`)
	dotKey     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
)

func yamlString(node *yaml.Node) (string, bool) {
	node = dereference(node)
	if node == nil || node.Kind != yaml.ScalarNode {
		return "", false
	}
	if node.Style != 0 {
		return node.Value, node.ShortTag() == "!!str"
	}
	// Framework uses SnakeYAML Engine's Core schema. Go's implicit resolver
	// differs for timestamps, separated/signed numerics, and ENV scalar tags.
	switch node.Value {
	case "", "~", " ", "null", "Null", "NULL", "true", "True", "TRUE", "false", "False", "FALSE":
		return "", false
	}
	return node.Value, !coreNumber.MatchString(node.Value) && !coreEnv.MatchString(node.Value)
}

// The node decoder discards the explicit non-specific "!" tag on plain
// scalars, then applies its implicit resolver. Recover that tag from the
// parser's source marks so Framework still sees a string for "! 123".
func preserveNonSpecificTags(root *yaml.Node, authored []byte) {
	if !bytes.ContainsRune(authored, '!') {
		return
	}
	cursor := scalarSource{
		rest: bytes.TrimPrefix(authored, []byte{0xef, 0xbb, 0xbf}), line: 1, column: 1,
	}
	var visit func(*yaml.Node)
	visit = func(node *yaml.Node) {
		if node.Kind == yaml.ScalarNode && node.Style == 0 {
			prefix := cursor.at(node.Line, node.Column)
			if hasNonSpecificTag(prefix, node.Anchor) {
				node.Style, node.Tag = yaml.TaggedStyle, "!!str"
			}
		}
		for _, child := range node.Content {
			visit(child)
		}
	}
	visit(root)
}

type scalarSource struct {
	rest         []byte
	line, column int
}

func (c *scalarSource) at(line, column int) []byte {
	for len(c.rest) > 0 && (c.line < line || c.line == line && c.column < column) {
		r, width := utf8.DecodeRune(c.rest)
		c.rest = c.rest[width:]
		if yamlBreak(r) {
			if r == '\r' && len(c.rest) > 0 && c.rest[0] == '\n' {
				c.rest = c.rest[1:]
			}
			c.line, c.column = c.line+1, 1
		} else {
			c.column++
		}
	}
	if c.line != line || c.column != column {
		return nil
	}
	return c.rest
}

func hasNonSpecificTag(prefix []byte, anchor string) bool {
	if anchor != "" && bytes.HasPrefix(prefix, []byte("&"+anchor)) {
		prefix = prefix[1+len(anchor):]
		for {
			prefix = bytes.TrimLeftFunc(prefix, yamlSeparation)
			if len(prefix) == 0 || prefix[0] != '#' {
				break
			}
			next := bytes.IndexFunc(prefix, yamlBreak)
			if next < 0 {
				return false
			}
			prefix = prefix[next:]
		}
	}
	if len(prefix) == 0 || prefix[0] != '!' {
		return false
	}
	next, width := utf8.DecodeRune(prefix[1:])
	return width == 0 || yamlSeparation(next)
}

func yamlSeparation(r rune) bool {
	return r == ' ' || r == '\t' || yamlBreak(r)
}

func yamlBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == '\u0085' || r == '\u2028' || r == '\u2029'
}

func valuePath(path string, key *yaml.Node, index int) string {
	name, ok := yamlString(key)
	if !ok {
		return path + "{value#" + strconv.Itoa(index) + "}"
	}
	if dotKey.MatchString(name) {
		if path == "" {
			return name
		}
		return path + "." + name
	}
	return path + "[" + quotePath(name) + "]"
}

func quotePath(value string) string {
	var out strings.Builder
	writeQuotedPath(&out, value)
	return out.String()
}

func writeQuotedPath(out *strings.Builder, value string) {
	out.WriteByte('"')
	for _, c := range value {
		if escape := pathEscape(c); escape != "" {
			out.WriteString(escape)
		} else if c < 0x20 {
			fmt.Fprintf(out, `\u%04x`, c)
		} else {
			out.WriteRune(c)
		}
	}
	out.WriteByte('"')
}

func pathEscape(c rune) string {
	switch c {
	case '"':
		return `\"`
	case '\\':
		return `\\`
	case '\b':
		return `\b`
	case '\f':
		return `\f`
	case '\n':
		return `\n`
	case '\r':
		return `\r`
	case '\t':
		return `\t`
	}
	return ""
}

func frameworkWhitespace(r rune) bool {
	return r >= '\t' && r <= '\r' || r >= 0x1c && r <= 0x1f || unicode.Is(unicode.Z, r)
}

func blank(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !frameworkWhitespace(r) }) == -1
}

// BlankValue uses the Framework variable-value whitespace criterion.
func BlankValue(s string) bool { return blank(s) }
