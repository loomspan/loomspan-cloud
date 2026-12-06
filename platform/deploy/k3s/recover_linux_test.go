package k3s

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoInstallerRecoverRejectsSharedDirectorySymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "packs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("packs", filepath.Join(root, "engine-traces")); err != nil {
		t.Fatal(err)
	}

	objects, err := renderManifest("storage-bootstrap", "__IMAGE__", "fixture", "__RECOVERY__", "true")
	if err != nil {
		t.Fatal(err)
	}
	pod := objects[0].object("spec", "template", "spec")
	command := namedContainer(pod, "bootstrap").value("command").([]any)
	script := strings.ReplaceAll(command[2].(string), "/data", "${LOOMSPAN_TEST_RECOVER_DATA}")
	// The rejected backup must fail before trying to change ownership. Stub
	// chown so this also exercises the real script as an unprivileged user.
	shell := exec.Command("/bin/sh", "-ec", "chown() { echo 'unexpected chown'; return 1; }\n"+script)
	shell.Env = append(os.Environ(), "LOOMSPAN_TEST_RECOVER_DATA="+root)
	output, err := shell.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "Storage directory engine-traces must not be a symbolic link") || strings.Contains(string(output), "unexpected chown") {
		t.Fatalf("expected the symlink to be refused before ownership changes, got %v: %s", err, output)
	}
}
