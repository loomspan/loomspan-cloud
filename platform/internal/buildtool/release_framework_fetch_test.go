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
	bin := filepath.Join(root, "tools")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(bin, "git")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nfor arg do\n  if [ \"$arg\" = fetch ]; then printf '%s\\n' \"$@\" >> \"$LOOMSPAN_RELEASE_GIT_LOG\"; break; fi\ndone\nexec \"$LOOMSPAN_RELEASE_REAL_GIT\" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "git.log")
	runnerTemp := filepath.Join(root, "runner")
	if err := os.Mkdir(runnerTemp, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		cmd := exec.Command("bash", filepath.Join(paths.repository, ".github", "scripts", "materialize-framework-inputs.sh"), "--local-source", framework)
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "LOOMSPAN_RELEASE_REAL_GIT="+git,
			"LOOMSPAN_RELEASE_GIT_LOG="+log, "RUNNER_TEMP="+runnerTemp, "FRAMEWORK_READ_TOKEN=")
		data, err := cmd.CombinedOutput()
		return string(data), err
	}
	out, err := run()
	if err != nil {
		t.Fatalf("exact fetch: %v\n%s", err, out)
	}
	call := strings.TrimSpace(string(readBundleFixture(t, log)))
	if !strings.Contains(call, "\nfetch\n--quiet\n--depth=1\n--no-tags\n--upload-pack=git -c uploadpack.allowReachableSHA1InWant=true upload-pack\nfile://") ||
		!strings.HasSuffix(call, "\n"+lock.Commit) || strings.Contains(call, head) {
		t.Fatalf("unexpected Git fetch request: %s", call)
	}
	t.Logf("local file transport requested exact untagged Framework object %s instead of branch tip %s", lock.Commit, head)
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
