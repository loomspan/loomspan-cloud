// Package publicationpack inspects V1 portable publication ZIPs without extracting or changing them.
package publicationpack

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/skillidentity"
)

const (
	MaxZIPBytes                 = 1_000_000
	MaxExpandedBytes            = 10_000_000
	MaxEntries                  = 1_000
	FormatVersion               = 1
	MaxVariableDiagnosticsBytes = 32 << 20
)

type Pack struct {
	Digest    [sha256.Size]byte
	Variables Discovery
}

type Location struct {
	Source string `json:"source"`
	Path   string `json:"path"`
}

type PreflightError struct {
	Message   string     `json:"message"`
	Source    string     `json:"source,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	Locations []Location `json:"locations,omitempty"`
}

func (err *PreflightError) Error() string { return err.Message }

func invalid(source, format string, args ...any) *PreflightError {
	message := fmt.Sprintf(format, args...)
	if source != "" {
		message = fmt.Sprintf("%q: %s", source, message)
	}
	return &PreflightError{Message: message, Source: source}
}

func Inspect(namespace string, data []byte) (Pack, error) {
	if !skillidentity.ValidNamespace(namespace) {
		return Pack{}, invalid("", "invalid application namespace")
	}
	if len(data) > MaxZIPBytes {
		return Pack{}, invalid("", "ZIP exceeds %d bytes", MaxZIPBytes)
	}
	entries, err := openArchive(namespace, data)
	if err != nil {
		return Pack{}, err
	}
	var execution, companion []byte
	var skills []Document
	remaining := int64(MaxExpandedBytes)
	for _, entry := range entries {
		relative := strings.TrimPrefix(entry.path, namespace+"/")
		isExecution, isSkill, err := checkExecutionLayout(entry, relative)
		if err != nil {
			return Pack{}, err
		}
		isCompanion := relative == "SKILL.md" && !entry.directory
		content, expanded, err := readEntry(data, entry, remaining, isExecution || isSkill || isCompanion)
		if err != nil {
			return Pack{}, err
		}
		remaining -= expanded
		switch {
		case isExecution:
			execution = content
		case isSkill:
			skills = append(skills, Document{Source: relative, Authored: content})
		case isCompanion:
			companion = content
		}
	}
	if err := checkCompanion(namespace, companion); err != nil {
		return Pack{}, err
	}
	if execution == nil {
		return Pack{}, invalid(executionPath, "required execution configuration is missing or empty")
	}
	documents := append([]Document{{Source: executionPath, Authored: execution, Execution: true}}, skills...)
	discovery, failures, err := discover(documents, checkDeclarations(namespace), MaxVariableDiagnosticsBytes)
	if err != nil {
		return Pack{}, err
	}
	if len(failures) != 0 {
		reason := failures[0].Reason
		failure := invalid("", "Application variable discovery failed (%s).", reason)
		failure.Reason = reason
		for _, issue := range failures {
			if issue.Reason == reason {
				failure.Locations = append(failure.Locations, Location{issue.Source, issue.Path})
			}
		}
		return Pack{}, failure
	}
	return Pack{Digest: sha256.Sum256(data), Variables: discovery}, nil
}
