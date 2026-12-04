package publicationpack

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

// DeletionEmptyPack creates the internal publication used to displace user skills.
func DeletionEmptyPack(namespace string) ([]byte, error) {
	if !cloudidentity.ValidApplicationNamespace(namespace) {
		return nil, errors.New("invalid application namespace for deletion pack")
	}
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for _, file := range []struct{ name, body string }{
		{"SKILL.md", "---\nname: " + namespace + "\ndescription: Application deletion placeholder\n---\n\nThis package contains no executable skills.\n"},
		{"loomspan/execution.yaml", "loomspan: {}\n"},
	} {
		entry, err := archive.Create(namespace + "/" + file.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(entry, file.body); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}
