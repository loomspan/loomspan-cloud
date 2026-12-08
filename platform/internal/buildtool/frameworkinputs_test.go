package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildRefreshesAndReusesPinnedFrameworkInputs(t *testing.T) {
	source, lock := frameworkFixtureRepository(t)
	frameworkGit(t, source, "config", "uploadpack.allowReachableSHA1InWant", "true")
	sourceURL := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(source), "/")}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+sourceURL.String()+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/loomspan/loomspan-framework.git")

	root := t.TempDir()
	paths := projectPaths{frameworkInputs: filepath.Join(root, ".framework-inputs"), frameworkLock: filepath.Join(root, "framework-inputs.lock")}
	writeBundleFixture(t, paths.frameworkLock, workloadFixtureJSON(t, lock))
	checkVersion := func() {
		t.Helper()
		version, err := prepareFrameworkVersion(paths)
		if err != nil || version != "1.2.3" {
			t.Fatalf("Framework version = %q, %v", version, err)
		}
	}
	checkVersion() // The source branch has advanced beyond the locked commit.
	writeFrameworkTestFile(t, paths.frameworkInputs, "pom.xml", "stale cached POM")
	checkVersion()
	t.Setenv("GIT_ALLOW_PROTOCOL", "") // Rebuild offline using verified inputs.
	checkVersion()
}

func TestFrameworkInputsMaterializePinnedCommit(t *testing.T) {
	source, lock := frameworkFixtureRepository(t)
	destination := filepath.Join(t.TempDir(), ".framework-inputs")
	if err := materializeFrameworkInputs(destination, source, lock); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(destination, "loomspan-console-fixtures", "traces", "run.ndjson")
	raw, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(raw, []byte("pinned\r\ncontent\n")) {
		t.Fatalf("did not preserve raw bytes from unpublished pin: %q, %v", raw, err)
	}
	version, err := readFrameworkPOMVersion(filepath.Join(destination, "pom.xml"))
	if err != nil || version != "1.2.3" {
		t.Fatalf("version = %q, %v", version, err)
	}
	unavailable := frameworkLock{Commit: strings.Repeat("f", 40), Files: lock.Files}
	if err := materializeFrameworkInputs(destination, source, unavailable); err == nil {
		t.Fatal("materialized nonexistent commit")
	}
	if err := verifyFrameworkInputs(destination, lock); err != nil {
		t.Fatalf("rejected refresh disturbed the existing inputs: %v", err)
	}
	mismatched := frameworkLock{Commit: frameworkGit(t, source, "rev-parse", "HEAD"), Files: lock.Files}
	if err := materializeFrameworkInputs(destination, source, mismatched); err == nil {
		t.Fatal("materialized a newer commit using the pin's SHA-256 manifest")
	}
	if err := verifyFrameworkInputs(destination, lock); err != nil {
		t.Fatalf("verification failure disturbed the existing inputs: %v", err)
	}
	if err := materializeFrameworkInputs(destination, source, lock); err != nil {
		t.Fatalf("refresh of a previously verified set failed: %v", err)
	}
}

func TestFrameworkInputsRejectMixedSet(t *testing.T) {
	source, lock := frameworkFixtureRepository(t)
	root := t.TempDir()
	lockBytes, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	lockFile := writePackageInput(t, root, "framework-inputs.lock", string(lockBytes))
	for _, test := range []struct {
		name   string
		change func(t *testing.T, root string)
	}{
		{"missing corpus", func(t *testing.T, root string) {
			if err := os.Rename(filepath.Join(root, "loomspan-variable-fixtures"), filepath.Join(t.TempDir(), "removed")); err != nil {
				t.Fatal(err)
			}
		}},
		{"missing member", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "loomspan-console-fixtures", "traces", "run.ndjson")); err != nil {
				t.Fatal(err)
			}
		}},
		{"unexpected member", func(t *testing.T, root string) {
			writeFrameworkTestFile(t, root, "loomspan-variable-fixtures/unexpected.json", "{}\n")
		}},
		{"unexpected directory", func(t *testing.T, root string) {
			if err := os.Mkdir(filepath.Join(root, "loomspan-variable-fixtures", "extra"), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"changed newline bytes", func(t *testing.T, root string) {
			writeFrameworkTestFile(t, root, "loomspan-console-fixtures/traces/run.ndjson", "pinned\ncontent\n")
		}},
		{"modified variable corpus", func(t *testing.T, root string) {
			writeFrameworkTestFile(t, root, "loomspan-variable-fixtures/marker.json", "{\"changed\":true}\n")
		}},
		{"POM from another revision", func(t *testing.T, root string) {
			writeFrameworkTestFile(t, root, "pom.xml", "<project><version>9.9.9</version></project>\n")
		}},
		{"redirected member", func(t *testing.T, root string) {
			original := filepath.Join(root, "pom.xml")
			elsewhere := filepath.Join(t.TempDir(), "pom.xml")
			if err := os.Rename(original, elsewhere); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(elsewhere, original); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), ".framework-inputs")
			if err := materializeFrameworkInputs(root, source, lock); err != nil {
				t.Fatal(err)
			}
			paths := projectPaths{frameworkInputs: root, frameworkLock: lockFile}
			if version, err := verifiedFrameworkVersion(paths); err != nil || version != "1.2.3" {
				t.Fatalf("original Framework version = %q, %v", version, err)
			}
			test.change(t, root)
			if _, err := verifiedFrameworkVersion(paths); err == nil {
				t.Fatal("resolved a Framework version from changed inputs")
			}
		})
	}
}

func frameworkFixtureRepository(t *testing.T) (string, frameworkLock) {
	t.Helper()
	source := t.TempDir()
	frameworkGit(t, source, "init", "-q")
	frameworkGit(t, source, "config", "core.autocrlf", "false")
	frameworkGit(t, source, "config", "user.name", "Framework Inputs Test")
	frameworkGit(t, source, "config", "user.email", "local@example.test")
	frameworkGit(t, source, "config", "commit.gpgsign", "false")
	writeFrameworkTestFile(t, source, "pom.xml", "<project><version>1.2.3</version></project>\n")
	writeFrameworkTestFile(t, source, "loomspan-console-fixtures/traces/run.ndjson", "pinned\r\ncontent\n")
	writeFrameworkTestFile(t, source, "loomspan-variable-fixtures/marker.json", "{}\n")
	frameworkGit(t, source, "add", ".")
	frameworkGit(t, source, "commit", "-qm", "local pin")
	pinned := frameworkGit(t, source, "rev-parse", "HEAD")
	files := map[string]string{
		"pom.xml": fmt.Sprintf("%x", sha256.Sum256([]byte("<project><version>1.2.3</version></project>\n"))),
		"loomspan-console-fixtures/traces/run.ndjson": fmt.Sprintf("%x", sha256.Sum256([]byte("pinned\r\ncontent\n"))),
		"loomspan-variable-fixtures/marker.json":      fmt.Sprintf("%x", sha256.Sum256([]byte("{}\n"))),
	}
	writeFrameworkTestFile(t, source, "pom.xml", "<project><version>9.9.9</version></project>\n")
	frameworkGit(t, source, "commit", "-qam", "different HEAD")
	return source, frameworkLock{Commit: pinned, Files: files}
}

func frameworkGit(t *testing.T, source string, args ...string) string {
	t.Helper()
	output, err := commandOutput(source, nil, "git", args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(output)
}

func writeFrameworkTestFile(t *testing.T, root, filename, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(filename))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
