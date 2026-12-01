package publicationpack

import (
	"archive/zip"
	"bytes"
	"fmt"

	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
	"go.yaml.in/yaml/v4"
)

// RewriteNamespace prepares an immutable retained pack for ordinary staging
// in a different namespace. Destination staging inspects the complete result.
func RewriteNamespace(source, destination string, authored []byte) ([]byte, error) {
	if source == destination {
		return authored, nil
	}
	if !skillidentity.ValidNamespace(source) || !skillidentity.ValidNamespace(destination) {
		return nil, invalid("", "invalid application namespace")
	}
	if len(authored) > MaxZIPBytes {
		return nil, invalid("", "ZIP exceeds %d bytes", MaxZIPBytes)
	}
	entries, err := openArchive(source, authored)
	if err != nil {
		return nil, err
	}
	var output promotionZIP
	archive := zip.NewWriter(&output)
	for _, entry := range entries {
		if err := writePromotedEntry(archive, source, destination, authored, entry); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

type promotionZIP struct{ bytes.Buffer }

func (out *promotionZIP) Write(data []byte) (int, error) {
	if len(data) > MaxZIPBytes-out.Len() {
		return 0, invalid("", "ZIP exceeds %d bytes", MaxZIPBytes)
	}
	return out.Buffer.Write(data)
}

func writePromotedEntry(archive *zip.Writer, source, destination string, authored []byte, entry zipEntry) error {
	const maxZIPEntryNameBytes = 1<<16 - 1
	name := destination + entry.path[len(source):]
	if len(name) > maxZIPEntryNameBytes {
		return invalid("", "promoted ZIP entry name exceeds %d bytes", maxZIPEntryNameBytes)
	}
	header := &zip.FileHeader{
		Name: name, Method: entry.file.Method,
		Flags: 0x800, // Names have been decoded and are now UTF-8.
	}
	header.SetMode(entry.file.Mode())
	if entry.directory {
		if _, _, err := readEntry(authored, entry, 0, false); err != nil {
			return err
		}
		header.Method = zip.Store
		_, err := archive.CreateRaw(header)
		return err
	}
	relative := entry.path[len(source)+1:]
	var updated []byte
	if relative == "SKILL.md" || relative == executionPath {
		content, _, err := readEntry(authored, entry, MaxExpandedBytes, true)
		if err != nil {
			return err
		}
		if relative == "SKILL.md" {
			updated, err = promoteCompanion(content, destination)
		} else {
			updated, err = promoteExecution(content, source, destination)
		}
		if err != nil {
			return err
		}
	}
	if updated != nil {
		writer, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = writer.Write(updated)
		return err
	}
	header.CRC32 = entry.file.CRC32
	header.CompressedSize64 = entry.file.CompressedSize64
	header.UncompressedSize64 = entry.file.UncompressedSize64
	header.Flags |= entry.file.Flags & 0x6
	writer, err := archive.CreateRaw(header)
	if err != nil {
		return err
	}
	_, err = writer.Write(authored[entry.record.payload : entry.record.payload+int(entry.file.CompressedSize64)])
	return err
}

func promoteCompanion(content []byte, destination string) ([]byte, error) {
	opening, frontmatter, closing, body, err := splitCompanionFrontmatter(content)
	if err != nil {
		return nil, err
	}
	root, reason := parseDocument(frontmatter)
	if reason != "" || root.Kind != yaml.MappingNode {
		return nil, invalid("SKILL.md", "invalid YAML frontmatter")
	}
	for i := 0; i < len(root.Content); i += 2 {
		if key, ok := yamlString(root.Content[i]); ok && key == "name" {
			root = copyPromotionMapping(root)
			root.Content[i+1] = promotionScalar(root.Content[i+1], destination)
			update, err := marshalPromotionYAML("SKILL.md", root)
			if err != nil {
				return nil, err
			}
			return bytes.Join([][]byte{opening, bytes.TrimSuffix(update, []byte("\n")), closing, body}, nil), nil
		}
	}
	return nil, invalid("SKILL.md", "required frontmatter field %q is missing", "name")
}

func promoteExecution(content []byte, source, destination string) ([]byte, error) {
	root, reason := parseDocument(content)
	if reason != "" {
		return nil, invalid(executionPath, "invalid YAML")
	}
	if err := checkExecution(source, root); err != nil {
		return nil, err
	}
	updated := promoteExecutorOwner(root, source, destination)
	if updated == root {
		return nil, nil // Keep the unchanged entry payload and compression.
	}
	return marshalPromotionYAML(executionPath, updated)
}

func promoteExecutorOwner(root *yaml.Node, source, destination string) *yaml.Node {
	updated := root
	for i := 0; i < len(root.Content); i += 2 {
		if key, _ := yamlString(root.Content[i]); key != "loomspan" {
			continue
		}
		configuration := dereference(root.Content[i+1])
		next := configuration
		for j := 0; j < len(configuration.Content); j += 2 {
			if key, _ := yamlString(configuration.Content[j]); key != "executor-config" {
				continue
			}
			owners := dereference(configuration.Content[j+1])
			if len(owners.Content) == 0 {
				continue
			}
			owners = copyPromotionMapping(owners)
			for k := 0; k < len(owners.Content); k += 2 {
				if key, _ := yamlString(owners.Content[k]); key == source {
					owners.Content[k] = promotionScalar(owners.Content[k], destination)
				}
			}
			if next == configuration {
				next = copyPromotionMapping(configuration)
			}
			next.Content[j+1] = owners
		}
		if next != configuration {
			if updated == root {
				updated = copyPromotionMapping(root)
			}
			updated.Content[i+1] = next
		}
	}
	return updated
}

func copyPromotionMapping(node *yaml.Node) *yaml.Node {
	copy := *node
	copy.Anchor = ""
	copy.Content = append([]*yaml.Node(nil), node.Content...)
	return &copy
}

func promotionScalar(original *yaml.Node, value string) *yaml.Node {
	return &yaml.Node{
		Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: value,
		HeadComment: original.HeadComment, LineComment: original.LineComment, FootComment: original.FootComment,
	}
}

func marshalPromotionYAML(path string, root *yaml.Node) ([]byte, error) {
	encoded, err := yaml.Marshal(promotionYAMLNode(root, make(map[*yaml.Node]*yaml.Node)))
	if err != nil {
		return nil, invalid(path, "could not write promoted YAML: %v", err)
	}
	return encoded, nil
}

// When an edit replaces an anchor definition, the first surviving reference
// owns the original value. Later references point to that same definition.
func promotionYAMLNode(node *yaml.Node, anchors map[*yaml.Node]*yaml.Node) *yaml.Node {
	node = dereference(node)
	if prior, ok := anchors[node]; ok {
		return &yaml.Node{Kind: yaml.AliasNode, Value: prior.Anchor, Alias: prior}
	}
	rendered := *node
	if rendered.Anchor != "" {
		rendered.Anchor = fmt.Sprintf("promotion-%d", len(anchors)+1)
		anchors[node] = &rendered
	}
	rendered.Content = make([]*yaml.Node, len(node.Content))
	for i, child := range node.Content {
		rendered.Content[i] = promotionYAMLNode(child, anchors)
	}
	return &rendered
}
