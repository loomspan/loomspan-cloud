package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/agentskills"
)

func TestReleaseCandidateVerifiedFiles(t *testing.T) {
	paths, source, inputs, temp := releaseCandidateFixture(t)
	output := filepath.Join(temp, "approved")
	candidate, digest, err := prepareReleaseCandidate(paths, source, inputs, output)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.CloudVersion == candidate.FrameworkVersion || candidate.CloudCommit != source.commit ||
		candidate.FrameworkCommit != source.frameworkCommit || len(candidate.assets()) != 7 {
		t.Fatalf("wrong source/inventory: %+v", candidate)
	}
	for _, required := range []string{source.version, source.frameworkVersion, source.commit, source.frameworkCommit,
		candidate.Backend.Reference, candidate.Engine.Reference, "fresh install", "data-preservation guarantee", digest} {
		if !strings.Contains(candidate.notes(digest), required) {
			t.Errorf("release notes lack %q", required)
		}
	}
	if strings.Count(candidate.notes(digest), "unnotarized") != 2 {
		t.Fatal("release notes lack both Mac labels")
	}
	t.Logf("synthetic candidate SHA-256 %s binds Cloud %s at %s and Framework %s at %s",
		digest, source.version, source.commit, source.frameworkVersion, source.frameworkCommit)
	if _, verified, err := verifyReleaseCandidate(paths, source, output); err != nil || verified != digest {
		t.Fatalf("verify: %s, %v", verified, err)
	}
	second := filepath.Join(temp, "second")
	if _, sameDigest, err := prepareReleaseCandidate(paths, source, inputs, second); err != nil || sameDigest != digest {
		t.Fatalf("recreate deterministic approval: %s, %v", sameDigest, err)
	}
	archive := consoleReleaseAssets(source.version)[3]
	filename := filepath.Join(output, archive)
	original := readBundleFixture(t, filename)
	changed := append([]byte{1}, original...)
	writeBundleFixture(t, filename, changed)
	if _, _, err := verifyReleaseCandidate(paths, source, output); err == nil {
		t.Fatal("accepted changed complete archive")
	}
	checksum := filepath.Join(output, candidateChecksums)
	oldSums := readBundleFixture(t, checksum)
	newSums := bytes.ReplaceAll(oldSums, []byte(digestBytes(original)), []byte(digestBytes(changed)))
	writeBundleFixture(t, checksum, newSums)
	if _, _, err := verifyReleaseCandidate(paths, source, output); err == nil {
		t.Fatal("accepted changed archive with recomputed checksum against approved receipt")
	}
	writeBundleFixture(t, filename, original)
	writeBundleFixture(t, checksum, oldSums)
	file := filepath.Join(output, candidateReceiptName)
	receipt := readBundleFixture(t, file)
	for name, body := range map[string][]byte{
		"unknown":                bytes.Replace(receipt, []byte("\"schemaVersion\""), []byte("\"unexpected\""), 1),
		"duplicate field":        bytes.Replace(receipt, []byte("\"schemaVersion\": 1"), []byte("\"schemaVersion\": 1, \"schemaVersion\": 1"), 1),
		"wrong Cloud commit":     bytes.Replace(receipt, []byte(source.commit), []byte(strings.Repeat("d", 40)), 1),
		"wrong Framework commit": bytes.Replace(receipt, []byte(source.frameworkCommit), []byte(strings.Repeat("d", 40)), 1),
		"unsafe archive path":    bytes.Replace(receipt, []byte(archive), []byte("../"+archive), 1),
	} {
		t.Run(name, func(t *testing.T) {
			writeBundleFixture(t, file, body)
			if _, _, err := verifyReleaseCandidate(paths, source, output); err == nil {
				t.Fatal("accepted tampered receipt")
			}
		})
	}
}

func TestReleaseCandidateRejectsUnrelatedConsoleExecutable(t *testing.T) {
	paths, source, inputs, root := releaseCandidateFixture(t)
	target, err := supportedReleaseTarget("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	fixture := writePackageInput(t, root, "unrelated.go", "package main\nfunc main() {}\n")
	file := filepath.Join(root, "unrelated-linux-amd64")
	if err := runCommand(root, []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0"}, "go", "build", "-o", file, fixture); err != nil {
		t.Fatal(err)
	}
	request := packageRequest{
		version: source.version, target: target, outputDirectory: inputs, executable: file,
		skill:  filepath.Join(paths.agentSkills, agentskills.RuntimeDebuggingSkillName),
		readme: filepath.Join(paths.release, "README.md"), license: filepath.Join(paths.repository, "LICENSE"),
	}
	if _, err := writeReleasePackage(request); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareReleaseCandidate(paths, source, inputs, filepath.Join(root, "approved")); err == nil || !strings.Contains(err.Error(), "unexpected Console executable command") {
		t.Fatalf("wrong executable result: %v", err)
	}
}

func TestReleaseCandidateRejectsUnrelatedInstallerExecutable(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	refs := fixtureBundleReferences()
	common, err := installerPayload(paths.repository, refs)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	fixture := writePackageInput(t, root, "unrelated.go", fmt.Sprintf(
		"package main\nimport \"fmt\"\nfunc main() { fmt.Println(%q, %q) }\n", refs.Backend, refs.Engine))
	binary := filepath.Join(root, installerCommand)
	if err := runCommand(root, linuxBuildEnvironment("amd64"), "go", "build", "-o", binary, fixture); err != nil {
		t.Fatal(err)
	}
	guardPath := filepath.Join(root, "loomspan-guard")
	if err := buildLinkedExecutable(paths.module, "loomspan-guard", guardPath, "-s -w", linuxBuildEnvironment("amd64")); err != nil {
		t.Fatal(err)
	}
	guard := readBundleFixture(t, guardPath)
	files := append(common, packageFile{name: "loomspan-guard", mode: 0755, contents: guard}, packageFile{name: "loomspan-guard.sha256", mode: 0644, contents: fmt.Appendf(nil, "%x  loomspan-guard\n", sha256.Sum256(guard))}, packageFile{name: installerCommand, mode: 0o755, contents: readBundleFixture(t, binary)})
	top := installerArchiveTop(refs.CloudVersion, "amd64")
	var archive bytes.Buffer
	if err := writeDeterministicTarGzip(&archive, top, files); err != nil {
		t.Fatal(err)
	}
	writeBundleFixture(t, filepath.Join(root, top+".tar.gz"), archive.Bytes())
	if err := verifyCandidateInstaller(paths, root, refs.CloudVersion, "amd64", refs); err == nil || !strings.Contains(err.Error(), "unexpected installer executable command") {
		t.Fatalf("wrong executable result: %v", err)
	}
}

func TestReleaseCandidateSourceRequiresCleanExactTagAndPin(t *testing.T) {
	paths, source := releaseCandidateSourceFixture(t)
	for _, tag := range []string{"", "v" + source.frameworkVersion, "v" + source.version + "-SNAPSHOT"} {
		if _, err := readCandidateSource(paths, tag); err == nil {
			t.Fatalf("accepted invalid tag %q", tag)
		}
	}
	writeFrameworkTestFile(t, paths.repository, "unexpected", "dirty checkout")
	if _, err := readCandidateSource(paths, source.tag); err == nil || !strings.Contains(err.Error(), "clean source") {
		t.Fatalf("dirty candidate result: %v", err)
	}
	if err := os.Remove(filepath.Join(paths.repository, "unexpected")); err != nil {
		t.Fatal(err)
	}
	writeFrameworkTestFile(t, paths.frameworkInputs, "pom.xml", "<project><version>9.9.9</version></project>")
	if _, err := readCandidateSource(paths, source.tag); err == nil {
		t.Fatal("accepted tampered Framework POM")
	}
}

func TestReleaseCandidateRetainedFiles(t *testing.T) {
	native := os.Getenv("LOOMSPAN_TEST_RELEASE_NATIVE_DIR")
	installers := os.Getenv("LOOMSPAN_TEST_RELEASE_INSTALLER_DIR")
	workloads := os.Getenv("LOOMSPAN_TEST_RELEASE_OCI_DIR")
	if native == "" || installers == "" || workloads == "" {
		t.Skip("set all three retained archive directories for actual-file checks")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	version, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := readFrameworkLock(paths.frameworkLock)
	if err != nil {
		t.Fatal(err)
	}
	framework, err := lock.verifiedVersion(paths.frameworkInputs)
	if err != nil {
		t.Fatal(err)
	}
	references, err := verifyInstallerReceipt(filepath.Join(workloads, workloadReceiptName), version, lock.Commit, framework)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(references.Backend, references.Engine)
	for _, architecture := range workloadArchitectures {
		name := installerArchiveTop(version, architecture) + ".tar.gz"
		file := filepath.Join(installers, name)
		if err := verifyArchiveSidecar(file); err != nil {
			t.Fatal(err)
		}
		if err := verifyCandidateInstaller(paths, installers, version, architecture, references); err != nil {
			t.Fatal(err)
		}
		hash, err := hashFile(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("retained %s SHA-256 %s", name, hash)
	}
	for index, system := range []string{"windows", "linux"} {
		target, _ := supportedReleaseTarget(system, "amd64")
		name := consoleReleaseAssets(version)[index]
		file := filepath.Join(native, name)
		if err := verifyArchiveSidecar(file); err != nil {
			t.Fatal(err)
		}
		if err := verifyCandidateConsoleArchive(paths, file, target, version); err != nil {
			t.Fatal(err)
		}
		hash, err := hashFile(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("retained %s SHA-256 %s", name, hash)
	}
}

func releaseCandidateSourceFixture(t *testing.T) (projectPaths, candidateSource) {
	t.Helper()
	root := t.TempDir()
	framework, lock := frameworkFixtureRepository(t)
	paths := projectPaths{
		repository:      root,
		cloudVersion:    filepath.Join(root, "platform", "VERSION"),
		frameworkLock:   filepath.Join(root, "platform", "framework-inputs.lock"),
		frameworkInputs: filepath.Join(root, ".framework-inputs"),
	}
	frameworkGit(t, root, "init", "-q")
	frameworkGit(t, root, "config", "user.name", "Cloud Candidate Test")
	frameworkGit(t, root, "config", "user.email", "local@example.test")
	frameworkGit(t, root, "config", "commit.gpgsign", "false")
	writeFrameworkTestFile(t, root, ".gitignore", "/.framework-inputs/\n")
	writeFrameworkTestFile(t, root, "platform/VERSION", bundleFixtureProduct+"\n")
	writeFrameworkTestFile(t, root, "platform/framework-inputs.lock", string(workloadFixtureJSON(t, lock)))
	frameworkGit(t, root, "add", ".")
	frameworkGit(t, root, "commit", "-qm", "fixture Cloud candidate")
	if err := materializeFrameworkInputs(paths.frameworkInputs, framework, lock); err != nil {
		t.Fatal(err)
	}
	source, err := readCandidateSource(paths, "v"+bundleFixtureProduct)
	if err != nil {
		t.Fatal(err)
	}
	if source.frameworkVersion != "1.2.3" {
		t.Fatalf("expected independent Framework fixture version, got %s", source.frameworkVersion)
	}
	return paths, source
}

func releaseCandidateFixture(t *testing.T) (projectPaths, candidateSource, string, string) {
	t.Helper()
	_, source := releaseCandidateSourceFixture(t)
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	// The packaged skill requires a physical path, including its temp directory ancestors.
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	assets := filepath.Join(temp, "inputs")
	if err := os.Mkdir(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	receipt := bundleFixtureReceipt(t, assets, "")
	receipt.FrameworkCommit = source.frameworkCommit
	receipt.FrameworkVersion = source.frameworkVersion
	writeBundleFixture(t, filepath.Join(assets, engineProofName), workloadFixtureJSON(t,
		pinnedEngineProof{source.frameworkCommit, source.frameworkVersion, receipt.StarterSHA256, strings.Repeat("c", 64)}))
	writeBundleFixture(t, filepath.Join(assets, workloadReceiptName), workloadFixtureJSON(t, receipt))
	refs, err := verifyInstallerReceipt(filepath.Join(assets, workloadReceiptName), source.version, source.frameworkCommit, source.frameworkVersion)
	if err != nil {
		t.Fatal(err)
	}
	common, err := installerPayload(paths.repository, refs)
	if err != nil {
		t.Fatal(err)
	}
	context := pipelineContext{paths: paths, productVersion: source.version, frameworkCompatibilityVersion: source.frameworkVersion}
	for _, arch := range workloadArchitectures {
		binary := filepath.Join(temp, arch, installerCommand)
		if err := linkInstaller(context, arch, binary, refs); err != nil {
			t.Fatal(err)
		}
		if err := archiveInstaller(assets, source.version, arch, binary, common); err != nil {
			t.Fatal(err)
		}
	}
	canonical := filepath.Join(paths.agentSkills, agentskills.RuntimeDebuggingSkillName)
	paths.agentSkills = filepath.Join(temp, "candidate-skills")
	skill := filepath.Join(paths.agentSkills, agentskills.RuntimeDebuggingSkillName)
	original, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range agentskills.RuntimeDebuggingFiles {
		data := readBundleFixture(t, filepath.Join(canonical, filepath.FromSlash(name)))
		if name == "SKILL.md" {
			data = bytes.ReplaceAll(data, []byte(original), []byte(source.version))
		}
		writeFrameworkTestFile(t, skill, name, string(data))
	}
	consoleSource := filepath.Join(temp, "console-source")
	writeFrameworkTestFile(t, consoleSource, "go.mod", "module github.com/loomspan/loomspan-cloud/platform\n")
	writeFrameworkTestFile(t, consoleSource, "cmd/loomspan-console/main.go", "package main\nfunc main() {}\n")
	for _, tuple := range [][2]string{{"linux", "amd64"}, {"windows", "amd64"}, {"darwin", "arm64"}} {
		target, _ := supportedReleaseTarget(tuple[0], tuple[1])
		binary := filepath.Join(temp, tuple[0]+".fixture")
		if err := runCommand(consoleSource, []string{"GOOS=" + tuple[0], "GOARCH=" + tuple[1], "CGO_ENABLED=0"},
			"go", "build", "-o", binary, "./cmd/loomspan-console"); err != nil {
			t.Fatal(err)
		}
		req := packageRequest{version: source.version, target: target, outputDirectory: assets, executable: binary, skill: skill,
			readme: filepath.Join(paths.release, "README.md"), license: filepath.Join(paths.repository, "LICENSE")}
		if target.goos == "darwin" {
			req.macOSApp = writeTestMacOSApplication(t, temp, source.version)
			writeBundleFixture(t, filepath.Join(req.macOSApp, "Contents", "MacOS", "loomspan-console"), readBundleFixture(t, binary))
		}
		if _, err := writeReleasePackage(req); err != nil {
			t.Fatal(err)
		}
	}
	// Synthetic UDIF-shaped full file. This cannot substitute for a native DMG.
	dmg := append([]byte("synthetic disk image contents"), make([]byte, 512)...)
	copy(dmg[len(dmg)-512:], "koly")
	dmgPath := filepath.Join(assets, consoleReleaseAssets(source.version)[3])
	writeBundleFixture(t, dmgPath, dmg)
	if _, err := writeChecksumSidecar(dmgPath, dmg); err != nil {
		t.Fatal(err)
	}
	return paths, source, assets, temp
}
