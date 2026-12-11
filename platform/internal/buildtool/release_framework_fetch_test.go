package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHostedFrameworkFetchUsesExactUnpublishedObject(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("hosted Framework acquisition shell runs on Linux")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	framework, lock := frameworkFixtureRepository(t)
	head := frameworkGit(t, framework, "rev-parse", "HEAD")
	if head == lock.Commit || frameworkGit(t, framework, "tag", "--list") != "" {
		t.Fatal("fixture must use an untagged object behind the only branch tip")
	}
	root := t.TempDir()
	copyFrameworkFetchFixtureModule(t, paths.repository, root)
	module := filepath.Join(root, "platform")
	lockPath := filepath.Join(module, "framework-inputs.lock")
	writeBundleFixture(t, lockPath, workloadFixtureJSON(t, lock))
	runnerTemp := filepath.Join(root, "runner")
	if err := os.Mkdir(runnerTemp, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		cmd := exec.Command("bash", filepath.Join(paths.repository, ".github", "scripts", "materialize-framework-inputs.sh"), "--local-source", framework)
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "RUNNER_TEMP="+runnerTemp, "FRAMEWORK_READ_TOKEN=")
		data, err := cmd.CombinedOutput()
		return string(data), err
	}
	out, err := run()
	if err != nil {
		t.Fatalf("exact fetch: %v\n%s", err, out)
	}
	pin := filepath.Join(root, ".framework-inputs")
	if err := verifyFrameworkInputs(pin, lock); err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{strings.Repeat("f", 40), head} {
		wrong := lock
		wrong.Commit = replacement
		writeBundleFixture(t, lockPath, workloadFixtureJSON(t, wrong))
		if out, err := run(); err == nil {
			t.Fatalf("accepted unavailable or inconsistent exact input %s: %s", replacement, out)
		}
		if err := verifyFrameworkInputs(pin, lock); err != nil {
			t.Fatalf("failed materialization changed existing inputs: %v", err)
		}
	}
	entries, err := os.ReadDir(runnerTemp)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary bare repositories not removed: %v %v", entries, err)
	}
}

func copyFrameworkFetchFixtureModule(t *testing.T, repository, root string) {
	t.Helper()
	cmd := exec.Command("git", "-C", repository, "archive", "--format=tar", "HEAD", "platform/internal", "platform/go.mod", "platform/go.sum")
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		contents, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		writeFrameworkTestFile(t, root, header.Name, string(contents))
	}
}
