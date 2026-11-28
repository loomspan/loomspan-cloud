package publicationpack

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

const variableDiagnosticLimitReason = "variable-diagnostics-too-large"

type variableDiagnostics struct {
	discovery          Discovery
	seen               map[string]bool
	remaining          int
	remainingLocations int
	locationCount      int
}

func variableDiagnosticsTooLarge() error {
	return &PreflightError{
		Reason:  variableDiagnosticLimitReason,
		Message: "The pack's variable diagnostics exceed 32 MiB.",
	}
}

func (w *variableWalker) record(node *yaml.Node) {
	node = dereference(node)
	name, known := w.names[node]
	if !known {
		name = readVariableName(node)
		w.names[node] = name
	}
	diagnostics := w.diagnostics
	if name.reason != "" {
		bytes := len(`{"source":"","path":""}`) + w.sourceJSONBytes + w.pathJSONBytes
		if diagnostics.locationCount > 0 {
			bytes++ // array comma
		}
		if bytes > diagnostics.remainingLocations {
			w.err = variableDiagnosticsTooLarge()
			return
		}
		diagnostics.remainingLocations -= bytes
		diagnostics.locationCount++
		w.issue = &VariableIssue{Reason: name.reason, Source: w.source, Path: w.renderPath()}
		return
	}
	bytes := len(`{"name":"","source":"","path":""}`) + name.jsonBytes + w.sourceJSONBytes + w.pathJSONBytes
	if len(diagnostics.discovery.Occurrences) > 0 {
		bytes++ // array comma
	}
	if bytes > diagnostics.remaining {
		w.err = variableDiagnosticsTooLarge()
		return
	}
	diagnostics.remaining -= bytes
	diagnostics.discovery.Occurrences = append(diagnostics.discovery.Occurrences,
		VariableOccurrence{Name: name.text, Source: w.source, Path: w.renderPath()})
	if !diagnostics.seen[name.text] {
		diagnostics.seen[name.text] = true
		diagnostics.discovery.Names = append(diagnostics.discovery.Names, name.text)
	}
}

// Steps reference authored keys. Alias expansion can repeatedly use the same
// key without allocating escaped copies or concatenating a growing path.
type pathStep struct {
	prefix, text, suffix string
	quoted               bool
	jsonBytes            int
}

func literalPathStep(text string) pathStep {
	return pathStep{text: text, jsonBytes: jsonStringContentBytes(text)}
}

func (w *variableWalker) valueStep(key *yaml.Node, index int) pathStep {
	key = dereference(key)
	if step, ok := w.keys[key]; ok {
		return step
	}
	name, ok := yamlString(key)
	if !ok {
		return literalPathStep("{value#" + strconv.Itoa(index) + "}")
	}
	var step pathStep
	if dotKey.MatchString(name) {
		step = pathStep{prefix: ".", text: name, jsonBytes: len(name) + 1}
	} else {
		step = pathStep{prefix: "[", text: name, suffix: "]", quoted: true, jsonBytes: len(`[\"\"]`)}
		for _, r := range name {
			if escape := pathEscape(r); escape != "" {
				step.jsonBytes += 2 + jsonRuneBytes(rune(escape[1]))
			} else if r < 0x20 {
				step.jsonBytes += 7 // The backslash in \uXXXX is JSON-escaped.
			} else {
				step.jsonBytes += jsonRuneBytes(r)
			}
		}
	}
	w.keys[key] = step
	return step
}

func (w *variableWalker) push(step pathStep) {
	w.path = append(w.path, step)
	w.pathJSONBytes += step.jsonBytes
}

func (w *variableWalker) pop() {
	last := len(w.path) - 1
	w.pathJSONBytes -= w.path[last].jsonBytes
	w.path[last] = pathStep{}
	w.path = w.path[:last]
}

func (w *variableWalker) renderPath() string {
	var path strings.Builder
	path.Grow(w.pathJSONBytes)
	for _, step := range w.path {
		path.WriteString(step.prefix)
		if step.quoted {
			writeQuotedPath(&path, step.text)
		} else {
			path.WriteString(step.text)
		}
		path.WriteString(step.suffix)
	}
	return path.String()
}

// Match encoding/json's default string encoding, including HTML escapes.
// A byte count does not require a temporary encoded copy of the string.
func jsonStringContentBytes(s string) int {
	size := 0
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && n == 1 {
			size += len(`\ufffd`)
		} else {
			size += jsonRuneBytes(r)
		}
		s = s[n:]
	}
	return size
}

func jsonRuneBytes(r rune) int {
	switch r {
	case '"', '\\', '\b', '\f', '\n', '\r', '\t':
		return 2
	case '<', '>', '&', '\u2028', '\u2029':
		return 6
	default:
		if r < 0x20 {
			return 6
		}
		return utf8.RuneLen(r)
	}
}
