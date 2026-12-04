package publicationpack

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestDeletionEmptyPack(t *testing.T) {
	const namespace = "u17-sales"
	data, err := DeletionEmptyPack(namespace)
	if err != nil {
		t.Fatal(err)
	}
	pack, err := Inspect(namespace, data)
	if err != nil || len(pack.Variables.Names) != 0 {
		t.Fatalf("inspect deletion pack = %+v, %v", pack, err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) != 2 {
		t.Fatalf("read deletion pack ZIP: %v", err)
	}
	for name, pattern := range map[string][]byte{
		namespace + "/SKILL.md":                []byte("name: " + namespace + "\n"),
		namespace + "/loomspan/execution.yaml": []byte("loomspan: {}\n"),
	} {
		file, err := archive.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		content, readErr := io.ReadAll(file)
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || !bytes.Contains(content, pattern) {
			t.Fatalf("unexpected %s contents: %v / %v", name, readErr, closeErr)
		}
	}
	if _, err := DeletionEmptyPack("../u17-sales"); err == nil {
		t.Fatal("deletion pack accepted a traversal namespace")
	}
}
