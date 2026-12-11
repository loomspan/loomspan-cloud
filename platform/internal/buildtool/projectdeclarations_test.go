package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestProjectDeclarationsMatchPinnedToolchains(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readToolchainVersions(paths.module); err != nil {
		t.Fatal(err)
	}
}

func TestMCPSDKImportsStayInAdapter(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(paths.module, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && path != paths.module {
			switch entry.Name() {
			case ".git", "build", "dist", "node_modules":
				return fs.SkipDir
			}
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.Contains(filepath.ToSlash(path), "/internal/mcpadapter/") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			const sdk = "github.com/modelcontextprotocol/go-sdk"
			if imported == sdk || strings.HasPrefix(imported, sdk+"/") {
				t.Errorf("official MCP SDK import outside internal/mcpadapter: %s", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReleaseLicense(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	license, err := os.ReadFile(filepath.Join(paths.repository, "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	if digest := fmt.Sprintf("%x", sha256.Sum256(license)); digest != "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30" {
		t.Fatalf("LICENSE is not the canonical Apache License 2.0 text: %s", digest)
	}
}

func TestConsoleWorkflowConfiguration(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	pinned := regexp.MustCompile(`^[0-9a-f]{40}$`)
	for _, name := range []string{"console-ci.yml", "console-release.yml"} {
		var workflow struct {
			Events      map[string]any `yaml:"on"`
			Permissions map[string]string
			Jobs        map[string]struct {
				Permissions map[string]string
				Steps       []struct {
					Uses string
					With map[string]string
				}
			}
		}
		path := filepath.Join(paths.repository, ".github", "workflows", name)
		if err := yaml.Unmarshal([]byte(readTestFile(t, path)), &workflow); err != nil {
			t.Fatal(err)
		}
		if _, exists := workflow.Events["pull_request_target"]; exists {
			t.Errorf("%s enables pull_request_target", name)
		}
		if name == "console-ci.yml" {
			if _, ok := workflow.Events["pull_request"]; !ok {
				t.Error("CI must run on pull requests")
			}
			if len(workflow.Permissions) != 1 || workflow.Permissions["contents"] != "read" {
				t.Error("CI requires read-only contents access")
			}
		}
		for jobName, job := range workflow.Jobs {
			if name == "console-ci.yml" {
				for scope, permission := range job.Permissions {
					if permission == "write" {
						t.Errorf("%s/%s grants %s write access", name, jobName, scope)
					}
				}
			}
			for _, step := range job.Steps {
				if step.Uses == "" || strings.HasPrefix(step.Uses, "./") {
					continue
				}
				action, revision, _ := strings.Cut(step.Uses, "@")
				if !pinned.MatchString(revision) {
					t.Errorf("%s/%s uses unpinned %s", name, jobName, action)
				}
				switch action {
				case "actions/checkout":
					if step.With["persist-credentials"] != "false" {
						t.Errorf("%s/%s persists checkout credentials", name, jobName)
					}
				case "actions/setup-go":
					if step.With["go-version-file"] != "platform/go.mod" || step.With["go-version"] != "" {
						t.Errorf("%s/%s must use the module Go version", name, jobName)
					}
				case "actions/setup-node":
					if step.With["node-version-file"] != "platform/.node-version" || step.With["node-version"] != "" {
						t.Errorf("%s/%s must use the project Node version", name, jobName)
					}
				}
			}
		}
	}
}

func TestConsoleWorkflowsPublishOnlyApprovedTags(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Events      map[string]any    `yaml:"on"`
		Permissions map[string]string `yaml:"permissions"`
		Concurrency struct {
			Group  string `yaml:"group"`
			Cancel bool   `yaml:"cancel-in-progress"`
		}
		Jobs map[string]struct {
			If          string            `yaml:"if"`
			Environment string            `yaml:"environment"`
			Permissions map[string]string `yaml:"permissions"`
		}
	}
	path := filepath.Join(paths.repository, ".github", "workflows", "console-release.yml")
	if err := yaml.Unmarshal([]byte(readTestFile(t, path)), &workflow); err != nil {
		t.Fatal(err)
	}
	if _, exists := workflow.Events["workflow_dispatch"]; !exists {
		t.Fatal("release workflow lacks a manual verification route")
	}
	push, exists := workflow.Events["push"].(map[string]any)
	tags, _ := push["tags"].([]any)
	if !exists || len(push) != 1 || len(tags) != 1 || tags[0] != "v*" {
		t.Fatal("release workflow lacks a version-tag-only publication route")
	}
	if len(workflow.Permissions) != 1 || workflow.Permissions["contents"] != "read" || workflow.Concurrency.Cancel || !strings.Contains(workflow.Concurrency.Group, "github.ref") {
		t.Fatal("release workflow must default to read-only and serialize attempts by ref without cancellation")
	}
	for name, job := range workflow.Jobs {
		if name != "publish" && (!strings.Contains(job.If, "workflow_dispatch") || len(job.Permissions) != 0) {
			t.Errorf("%s must be manual-only and inherit read-only permissions", name)
		}
	}
	job := workflow.Jobs["publish"]
	if !strings.Contains(job.If, "github.event_name == 'push'") || !strings.Contains(job.If, "loomspan/loomspan-cloud") ||
		job.Environment != "cloud-release" || len(job.Permissions) != 2 || job.Permissions["contents"] != "write" || job.Permissions["packages"] != "write" {
		t.Fatal("publisher lacks canonical repository, tag push, environment, or exact permission guards")
	}
}

func TestConsoleWorkflowsRequireCompleteNativeVerification(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	raw := readTestFile(t, filepath.Join(paths.repository, ".github", "workflows", "console-release.yml"))
	var workflow struct {
		Jobs map[string]struct {
			Strategy struct {
				Matrix struct {
					Include []struct{ Target string }
				}
			}
			Steps []struct {
				ID  string
				Run string
			}
		}
	}
	if err := yaml.Unmarshal([]byte(raw), &workflow); err != nil {
		t.Fatal(err)
	}
	matrix := workflow.Jobs["package"].Strategy.Matrix.Include
	var targets []string
	for _, entry := range matrix {
		targets = append(targets, entry.Target)
	}
	slices.Sort(targets)
	if !slices.Equal(targets, []string{"linux-x86_64", "macos-arm64", "windows-x86_64"}) {
		t.Errorf("unexpected native release targets: %v", targets)
	}
	var aggregation string
	for _, step := range workflow.Jobs["aggregate"].Steps {
		if step.ID == "verify_checksums" {
			aggregation = step.Run
		}
	}
	if aggregation == "" {
		t.Fatal("missing checksum verification step")
	}
	if runtime.GOOS != "linux" {
		// This portion exercises the Ubuntu aggregate job's Bash and GNU utils.
		return
	}
	const version = "1.0.0-beta.10-SNAPSHOT"
	base := "loomspan-console-" + version
	assets := []struct{ target, extension string }{
		{"windows-x86_64", ".zip"}, {"linux-x86_64", ".tar.gz"},
		{"macos-arm64", ".tar.gz"}, {"macos-arm64", ".dmg"},
	}
	for _, mutation := range []string{"exact", "missing", "duplicate", "changed", "wrong filename"} {
		t.Run(mutation, func(t *testing.T) {
			root := t.TempDir()
			var sidecars []string
			for _, asset := range assets {
				dir := filepath.Join(root, "release-input", "console-native-"+asset.target)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				name := base + "-" + asset.target + asset.extension
				raw := []byte("fixture content for " + name)
				archive := filepath.Join(dir, name)
				sidecar := fmt.Sprintf("%x  %s\n", sha256.Sum256(raw), name)
				sidecars = append(sidecars, sidecar)
				if asset.extension == ".dmg" {
					switch mutation {
					case "missing":
						archive = ""
					case "duplicate":
						other := filepath.Join(root, "release-input", name)
						if err := os.WriteFile(other, raw, 0o644); err != nil {
							t.Fatal(err)
						}
					case "changed":
						raw = []byte("replacement bytes")
					case "wrong filename":
						sidecar = strings.Replace(sidecar, ".dmg", ".tar.gz", 1)
					}
				}
				if archive != "" {
					if err := os.WriteFile(archive, raw, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(dir, name+".sha256"), []byte(sidecar), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			summary := filepath.Join(root, "step-summary")
			command := exec.Command("bash", "-c", aggregation)
			command.Dir = root
			command.Env = append(os.Environ(), "VERSION="+version, "GITHUB_STEP_SUMMARY="+summary,
				"CLOUD_REVISION=source123", "FRAMEWORK_VERSION=1.0.0-beta.9", "FRAMEWORK_COMMIT=framework321")
			output, err := command.CombinedOutput()
			manifest := filepath.Join(root, "release-output", "SHA256SUMS")
			if mutation != "exact" {
				_, manifestErr := os.Stat(manifest)
				if err == nil || !os.IsNotExist(manifestErr) {
					t.Fatalf("aggregate accepted %s or left a manifest: %v\n%s", mutation, err, output)
				}
				return
			}
			if err != nil {
				t.Fatalf("aggregate rejected exact inputs: %v\n%s", err, output)
			}
			sort.Strings(sidecars)
			if got := readTestFile(t, manifest); got != strings.Join(sidecars, "") {
				t.Errorf("SHA256SUMS = %q, want %q", got, strings.Join(sidecars, ""))
			}

		})
	}
}

func readTestFile(t *testing.T, filename string) string {
	t.Helper()
	contents, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func TestPackageManifestUsesExactDirectVersions(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(paths.web, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Private         bool              `json:"private"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if !manifest.Private {
		t.Fatal("web package must be private")
	}
	exactVersion := regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	for _, dependencies := range []map[string]string{manifest.Dependencies, manifest.DevDependencies} {
		for name, version := range dependencies {
			if !exactVersion.MatchString(version) {
				t.Errorf("%s requires an exact version, got %q", name, version)
			}
		}
	}
}
