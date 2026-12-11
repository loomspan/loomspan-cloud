package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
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

func TestMCPDependenciesAndSDKBoundaryArePinned(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	goModule := readTestFile(t, filepath.Join(paths.module, "go.mod"))
	if !regexp.MustCompile(`(?m)^\s*github\.com/modelcontextprotocol/go-sdk v1\.7\.0$`).MatchString(goModule) {
		t.Fatal("go.mod does not pin the official MCP Go SDK at v1.7.0")
	}
	manifest := readTestFile(t, filepath.Join(paths.module, "mcp-conformance", "package.json"))
	lock := readTestFile(t, filepath.Join(paths.module, "mcp-conformance", "package-lock.json"))
	const conformanceRevision = "c321dd32035556e6769d3724a8ee97d87c3faaac"
	if !strings.Contains(manifest, conformanceRevision) || !strings.Contains(lock, conformanceRevision) {
		t.Fatal("MCP conformance manifest and lockfile must pin the reviewed revision")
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
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.Contains(filepath.ToSlash(path), "/internal/mcpadapter/") || filepath.Base(path) == "projectdeclarations_test.go" {
			return nil
		}
		contents, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(contents), "github.com/modelcontextprotocol/go-sdk") {
			t.Errorf("official MCP SDK import escaped internal/mcpadapter: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestOfficialAgentSkillValidatorIsPinnedAndRequired(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	const revision = "69ef37e9424c0a7ea9dd2293b559e43ec8176379"
	manifest := readTestFile(t, filepath.Join(paths.module, "skills-ref-validation", "pyproject.toml"))
	lock := readTestFile(t, filepath.Join(paths.module, "skills-ref-validation", "uv.lock"))
	if !strings.Contains(manifest, revision) || !strings.Contains(lock, revision) || !strings.Contains(lock, "skills-ref") {
		t.Fatal("official skills-ref validator must be locked to the reviewed revision")
	}
	for _, workflow := range []string{"console-ci.yml", "console-release.yml"} {
		contents := readTestFile(t, filepath.Join(paths.repository, ".github", "workflows", workflow))
		for _, required := range []string{
			"uv==0.11.7",
			"uv run --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-console",
			"uv run --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-cloud-install",
		} {
			if !strings.Contains(contents, required) {
				t.Errorf("%s does not require pinned Agent Skill validation %q", workflow, required)
			}
		}
	}
}

func TestReleaseLicenseAndRuntimeDocumentExist(t *testing.T) {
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
	readme, err := os.ReadFile(filepath.Join(paths.release, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"--version", "--no-open-browser", "SHA256SUMS", "no JVM", "Target keys"} {
		if !strings.Contains(string(readme), required) {
			t.Errorf("release README does not contain %q", required)
		}
	}
}

func TestReleaseDocumentationReferencesCanonicalSkillContract(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	documents := map[string]string{
		"Console README": readTestFile(t, filepath.Join(paths.module, "README.md")),
		"release README": readTestFile(t, filepath.Join(paths.release, "README.md")),
	}
	for name, contents := range documents {
		for _, required := range []string{"skills/loomspan-console/", "copy", "link", "Cloud product version", "MCP"} {
			if !strings.Contains(contents, required) {
				t.Errorf("%s does not contain %q", name, required)
			}
		}
	}
	contractVerification := readTestFile(t, filepath.Join(paths.module, "docs", "mcp-contract-verification.md"))
	for _, required := range []string{"MCP contract verification", "tools/list", "official conformance", "DNS-rebinding"} {
		if !strings.Contains(contractVerification, required) {
			t.Errorf("MCP contract verification does not contain %q", required)
		}
	}
	for name, contents := range map[string]string{
		"Console README": documents["Console README"], "release README": documents["release README"],
		"contract verification": contractVerification,
	} {
		for _, retired := range []string{"loomspan.runtime-status.v1", "loomspan.trace-inspection.v1", "all twelve", "MCP plan presentation remains deferred", "bounded active path", "capability manifest fixtures", "narrowed `PLAN_CREATED`/`PLAN_UPDATED` descriptor"} {
			if strings.Contains(contents, retired) {
				t.Errorf("%s contains retired MCP guidance %q", name, retired)
			}
		}
	}
}

func TestConsoleWorkflowsArePinnedAndLeastPrivilege(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	workflowDirectory := filepath.Join(paths.repository, ".github", "workflows")
	ci := readTestFile(t, filepath.Join(workflowDirectory, "console-ci.yml"))
	releaseWorkflow := readTestFile(t, filepath.Join(workflowDirectory, "console-release.yml"))
	for name, contents := range map[string]string{"console-ci.yml": ci, "console-release.yml": releaseWorkflow} {
		var workflow struct {
			Jobs map[string]struct {
				Steps []struct {
					Name  string
					Uses  string
					With  map[string]string
					Run   string
					Shell string
				}
			}
		}
		if err := yaml.Unmarshal([]byte(contents), &workflow); err != nil {
			t.Fatal(err)
		}
		for jobName, job := range workflow.Jobs {
			for _, step := range job.Steps {
				if strings.HasPrefix(step.Uses, "actions/setup-go@") && (step.With["go-version-file"] != "platform/go.mod" || step.With["go-version"] != "") {
					t.Errorf("%s/%s must read Go from go.mod", name, jobName)
				}
				if strings.HasPrefix(step.Uses, "actions/setup-node@") && (step.With["node-version-file"] != "platform/.node-version" || step.With["node-version"] != "") {
					t.Errorf("%s/%s must read Node from .node-version", name, jobName)
				}
				if step.Name == "Pin npm" && (step.Shell != "bash" || !strings.Contains(step.Run, "require('./platform/web/package.json').packageManager")) {
					t.Errorf("%s/%s must install npm from packageManager using Bash", name, jobName)
				}
			}
		}
		if strings.Contains(contents, "pull_request_target") {
			t.Fatalf("%s executes pull_request_target", name)
		}
		for _, required := range []string{"./agent-skills/loomspan-console", "persist-credentials: false", "contents: read", ".github/scripts/materialize-framework-inputs.sh"} {
			if !strings.Contains(contents, required) {
				t.Errorf("%s lacks %q", name, required)
			}
		}
		if name == "console-ci.yml" && strings.Contains(contents, "contents: write") {
			t.Errorf("%s grants repository write access", name)
		}
		for _, line := range strings.Split(contents, "\n") {
			if strings.Contains(line, "uses:") && !regexp.MustCompile(`uses: [^@]+@[0-9a-f]{40} # v[0-9]+$`).MatchString(strings.TrimSpace(line)) {
				t.Errorf("%s has an unpinned action: %s", name, line)
			}
		}
	}
	for _, required := range []string{"pull_request:", "contents: read", "go-version-file: platform/go.mod", "node-version-file: platform/.node-version", "require('./platform/web/package.json').packageManager", "go run ./internal/buildtool build", "go run ./internal/buildtool build-cloud", "go test -race", "npm --prefix web run test:e2e", "go run ./internal/buildtool mcp-conformance", "windows-x86_64", "linux-x86_64", "macos-arm64", "macos-x86_64", "macos-15-intel"} {
		if !strings.Contains(ci, required) {
			t.Errorf("CI workflow does not contain %q", required)
		}
	}
	for _, required := range []string{"windows-latest", "ubuntu-latest", "macos-15", "windows-x86_64", "linux-x86_64", "macos-arm64", "macos-arm64.dmg", "workflow_dispatch:", "SHA256SUMS", "framework-inputs version", "framework-inputs commit"} {
		if !strings.Contains(releaseWorkflow, required) {
			t.Errorf("release workflow does not contain %q", required)
		}
	}
	for _, required := range []string{`cloud-version --expected-tag "$GITHUB_REF_NAME"`,
		`[[ "$GITHUB_REF_TYPE" == tag ]]`, `cloud_version=$(go run ./internal/buildtool cloud-version)`,
		`framework_version=$(go run ./internal/buildtool framework-inputs version)`,
		"cloud_version: ${{ steps.version.outputs.cloud_version }}",
		"framework_version: ${{ steps.version.outputs.framework_version }}",
		`package --expected-version "$VERSION"`, `smoke --expected-version "$VERSION"`} {
		if !strings.Contains(releaseWorkflow, required) {
			t.Errorf("release workflow does not contain %q", required)
		}
	}
	if strings.Count(releaseWorkflow, "VERSION: ${{ needs.validate.outputs.cloud_version }}") != 2 {
		t.Error("native archive and aggregate steps must consume only the Cloud version output")
	}
	for _, forbidden := range []string{"gh release", "MACOS_SIGNING_IDENTITY", "MACOS_NOTARY_KEY_ID", "dist/*.sha256", "dist/*.zip", "dist/*.tar.gz", "dist/*.dmg"} {
		if strings.Contains(releaseWorkflow, forbidden) {
			t.Errorf("migration package workflow contains %q", forbidden)
		}
	}
	script := readTestFile(t, filepath.Join(paths.repository, ".github", "scripts", "materialize-framework-inputs.sh"))
	for _, required := range []string{"framework-inputs commit", "--depth=1 --no-tags", "loomspan-framework.git", "framework-inputs materialize --source", "unset FRAMEWORK_READ_TOKEN"} {
		if !strings.Contains(script, required) {
			t.Errorf("Framework acquisition script lacks %q", required)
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
			Steps       []struct {
				Run string `yaml:"run"`
			}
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
	if !exists || len(push) != 1 || push["tags"] == nil {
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
	var runs strings.Builder
	for _, step := range job.Steps {
		runs.WriteString(step.Run)
	}
	commands := runs.String()
	if !strings.Contains(commands, "materialize-framework-inputs.sh") || !strings.Contains(commands, "publish-cloud") || strings.Contains(commands, "build-cloud") || strings.Contains(commands, " package ") {
		t.Fatal("publisher must promote the existing approved bytes using the exact Framework input")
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
					Include []struct{ Runner, Target string }
				}
			}
			Steps []struct {
				ID   string
				Name string
				Run  string
				With map[string]string
			}
		}
	}
	if err := yaml.Unmarshal([]byte(raw), &workflow); err != nil {
		t.Fatal(err)
	}
	matrix := workflow.Jobs["package"].Strategy.Matrix.Include
	expectedMatrix := []struct{ Runner, Target string }{
		{"windows-latest", "windows-x86_64"}, {"ubuntu-latest", "linux-x86_64"}, {"macos-15", "macos-arm64"},
	}
	if !slices.Equal(matrix, expectedMatrix) {
		t.Fatalf("native matrix = %v, want %v", matrix, expectedMatrix)
	}
	var packageVerification, nativeArtifactPaths, aggregation string
	for _, step := range workflow.Jobs["package"].Steps {
		if step.ID == "assets" {
			packageVerification = step.Run
		}
		if strings.HasPrefix(step.With["name"], "console-native-") {
			nativeArtifactPaths = step.With["path"]
		}
	}
	for _, step := range workflow.Jobs["aggregate"].Steps {
		if step.Name == "Verify native downloads and produce SHA256SUMS" {
			aggregation = step.Run
		}
	}
	for _, required := range []string{"internal/buildtool smoke", "macos-arm64.dmg", ".sha256", "$GITHUB_OUTPUT"} {
		if !strings.Contains(packageVerification, required) {
			t.Errorf("native package verification lacks %q", required)
		}
	}
	if nativeArtifactPaths != "${{ steps.assets.outputs.paths }}" || aggregation == "" {
		t.Fatal("the workflow must retain the exact verified archives and rehash them during aggregation")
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
			report := readTestFile(t, summary)
			for _, required := range []string{"source123", "1.0.0-beta.9", "framework321",
				"macos-arm64.tar.gz", "macos-arm64.dmg", "unnotarized"} {
				if !strings.Contains(report, required) {
					t.Errorf("aggregate summary lacks %q", required)
				}
			}
		})
	}
}

func TestIndependentVersionDocumentationAndK3sBuild(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	moduleDocs := readTestFile(t, filepath.Join(paths.module, "README.md"))
	const handoff = "ai/thoughts/tickets/PR-2.1.1-console-home.md"
	if !strings.Contains(moduleDocs, "../"+handoff+"#handoff-and-deferred-work") ||
		strings.Contains(moduleDocs, "ai/thoughts/implementation/PR-2.1.1-console-home.md") {
		t.Fatal("platform README must link the tracked Console migration handoff")
	}
	if !strings.Contains(readTestFile(t, filepath.Join(paths.repository, handoff)), "## Handoff and deferred work") {
		t.Fatal("the Console migration handoff section is missing")
	}
	script := readTestFile(t, filepath.Join(paths.module, "deploy", "k3s", "phase1-acceptance", "verify.py"))
	for _, required := range []string{`"framework-inputs", "version"`, `"cloud-version"`,
		`productVersion={cloud_version}`, `frameworkCompatibilityVersion={framework_version}`,
		`starter-{framework_version}.jar`, `"frameworkVersion": framework_version`, `linux_version == cloud_version`} {
		if !strings.Contains(script, required) {
			t.Errorf("K3s fixture build lacks %q", required)
		}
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
	expected := map[string]string{
		"@supabase/auth-js":    "2.119.2",
		"@axe-core/playwright": "4.12.1",
		"@tailwindcss/vite":    "4.3.3", "react": "19.2.8", "react-aria-components": "1.19.0",
		"react-dom": "19.2.8", "react-router": "8.3.0", "tailwindcss": "4.3.3",
		"@playwright/test": "1.62.0", "@testing-library/dom": "10.4.1",
		"@testing-library/jest-dom": "7.0.0", "@testing-library/react": "16.3.2",
		"@testing-library/user-event": "14.6.1", "@types/react": "19.2.17",
		"@types/react-dom": "19.2.3", "@vitejs/plugin-react": "6.0.4",
		"@vitest/coverage-v8": "4.1.10", "jsdom": "29.1.1", "typescript": "7.0.2",
		"vite": "8.1.5", "vitest": "4.1.10",
	}
	actual := make(map[string]string)
	for name, version := range manifest.Dependencies {
		actual[name] = version
	}
	for name, version := range manifest.DevDependencies {
		actual[name] = version
	}
	if len(actual) != len(expected) {
		t.Fatalf("direct dependency count = %d, want %d", len(actual), len(expected))
	}
	for name, version := range expected {
		if actual[name] != version {
			t.Errorf("%s = %q, want %q", name, actual[name], version)
		}
	}
}
