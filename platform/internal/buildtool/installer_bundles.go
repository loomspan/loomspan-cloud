package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

const (
	installerCommand   = "loomspan-installer"
	installerBuildPath = "github.com/loomspan/loomspan-cloud/platform/cmd/" + installerCommand
	publicWorkloads    = "ghcr.io/loomspan/"
	installerK3sDir    = "platform/deploy/k3s"
)

type installerReferences struct {
	SchemaVersion int    `json:"schemaVersion"`
	CloudVersion  string `json:"cloudVersion"`
	Backend       string `json:"backend"`
	Engine        string `json:"engine"`
}

func runInstallerBundles(arguments []string) error {
	flags := flag.NewFlagSet("installer-bundles", flag.ContinueOnError)
	receipt := flags.String("workload-receipt", "", "verified workload receipt beside its two OCI archives")
	output := flags.String("output", "", "new directory for the verified installer bundles")
	expected := flags.String("expected-version", "", "require the exact Cloud product version")
	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected installer-bundles arguments: %v", flags.Args())
	}
	if *receipt == "" || *output == "" || *expected == "" {
		return fmt.Errorf("installer-bundles requires --workload-receipt, --output and --expected-version")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		return err
	}
	return buildInstallerBundles(paths, *receipt, *output, *expected)
}

func buildInstallerBundles(paths projectPaths, receipt, output, expected string) error {
	product, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		return err
	}
	if expected != product {
		return fmt.Errorf("expected version %q does not match Cloud VERSION %q", expected, product)
	}
	if _, err := os.Lstat(output); err == nil {
		return fmt.Errorf("installer-bundles output already exists: %s", output)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lock, err := readFrameworkLock(paths.frameworkLock)
	if err != nil {
		return err
	}
	framework, err := lock.verifiedVersion(paths.frameworkInputs)
	if err != nil {
		return err
	}
	references, err := verifyInstallerReceipt(receipt, product, lock.Commit, framework)
	if err != nil {
		return err
	}
	common, err := installerPayload(paths.repository, references)
	if err != nil {
		return err
	}
	goVersion, err := commandOutput(paths.module, nil, "go", "version")
	if err != nil {
		return err
	}
	requiredGo, err := readGoToolchain(paths.module)
	if err != nil {
		return err
	}
	if err := validateGoToolchain(goVersion, requiredGo); err != nil {
		return err
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return err
	}
	parent := filepath.Dir(output)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".installer-bundles-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	ready := filepath.Join(stage, "verified")
	if err := os.Mkdir(ready, 0o755); err != nil {
		return err
	}
	context := pipelineContext{paths: paths, productVersion: product, frameworkCompatibilityVersion: framework}
	for _, architecture := range workloadArchitectures {
		binary := filepath.Join(stage, architecture, installerCommand)
		if err := linkInstaller(context, architecture, binary, references); err != nil {
			return err
		}
		if err := archiveInstaller(ready, product, architecture, binary, common); err != nil {
			return err
		}
	}
	if err := os.Rename(ready, output); err != nil {
		return fmt.Errorf("finalize verified installer bundle directory: %w", err)
	}
	for _, architecture := range workloadArchitectures {
		archive := filepath.Join(output, installerArchiveTop(product, architecture)+".tar.gz")
		fmt.Printf("Created %s\nCreated %s\n", archive, archive+".sha256")
	}
	return nil
}

func verifyInstallerReceipt(filename, product, commit, framework string) (installerReferences, error) {
	file, err := openRegularInput(filename)
	if err != nil {
		return installerReferences{}, err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var receipt workloadImageReceipt
	if err := decoder.Decode(&receipt); err != nil {
		return installerReferences{}, fmt.Errorf("read workload receipt: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return installerReferences{}, fmt.Errorf("unexpected data after workload receipt")
	}
	if receipt.SchemaVersion != 1 || receipt.CloudVersion != product || receipt.FrameworkCommit != commit ||
		receipt.FrameworkVersion != framework || !sha256Hex.MatchString(receipt.StarterSHA256) {
		return installerReferences{}, fmt.Errorf("workload receipt must match Cloud %s and Framework %s at %s", product, framework, commit)
	}
	if receipt.Backend.IndexDigest == receipt.Engine.IndexDigest {
		return installerReferences{}, fmt.Errorf("workload receipt must identify two distinct image indexes")
	}
	for _, image := range []struct {
		name string
		data imageReceipt
	}{{backendImageName, receipt.Backend}, {engineImageName, receipt.Engine}} {
		if err := verifyInstallerImage(filepath.Dir(filename), image.name, image.data); err != nil {
			return installerReferences{}, fmt.Errorf("verify %s workload receipt: %w", image.name, err)
		}
	}
	return installerReferences{
		SchemaVersion: 1, CloudVersion: product,
		Backend: publicWorkloads + backendImageName + "@" + receipt.Backend.IndexDigest,
		Engine:  publicWorkloads + engineImageName + "@" + receipt.Engine.IndexDigest,
	}, nil
}

func verifyInstallerImage(directory, name string, image imageReceipt) error {
	hash, hasAlgorithm := strings.CutPrefix(image.IndexDigest, "sha256:")
	repository, digest, hasDigest := strings.Cut(image.Reference, "@")
	if !hasAlgorithm || !sha256Hex.MatchString(hash) || !hasDigest || digest != image.IndexDigest ||
		!strings.HasSuffix(repository, "/"+name) {
		return fmt.Errorf("invalid image reference or index digest")
	}
	if image.Archive != name+".oci.tar" || !sha256Hex.MatchString(image.ArchiveSHA256) {
		return fmt.Errorf("invalid OCI archive name or checksum")
	}
	filename := filepath.Join(directory, image.Archive)
	file, err := openRegularInput(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	actual, err := hashReader(file)
	if err != nil {
		return err
	}
	if actual != image.ArchiveSHA256 {
		return fmt.Errorf("OCI archive SHA-256 mismatch")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	observed, err := verifyOpenImageArchive(file, ociDescriptor{MediaType: ociIndex, Digest: image.IndexDigest}, nil)
	if err != nil {
		return err
	}
	if len(observed) != len(image.Platforms) {
		return fmt.Errorf("OCI index platform count disagrees with the receipt")
	}
	for platform, mapping := range observed {
		record := image.Platforms[platform]
		if record.ManifestDigest != mapping.ManifestDigest || record.ConfigDigest != mapping.ConfigDigest ||
			!sha256Hex.MatchString(record.PayloadSHA256) {
			return fmt.Errorf("%s index mapping disagrees with the receipt", platform)
		}
	}
	return nil
}

func openRegularInput(filename string) (*os.File, error) {
	info, err := os.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("input %s must be a regular non-symlink file", filename)
	}
	return os.Open(filename)
}

var installerManifestNames = [...]string{
	"backend.yaml", "engine-certificates.yaml", "engine-network-policy.yaml", "engine.yaml",
	"history-bootstrap.yaml", "history-recovered-volume.yaml", "history-storage.yaml",
	"identity.yaml", "ingress.yaml", "invoke-service.yaml", "mission-timeout-inspector.yaml",
	"namespaces.yaml", "recovered-volume.yaml", "recovery-key-check.yaml",
	"retention-certificates.yaml", "retention.yaml", "storage-bootstrap.yaml",
	"storage-keepalive.yaml", "storage.yaml", "trace-projection.yaml", "variable-key-recovery.yaml",
}

func installerPayload(repository string, references installerReferences) ([]packageFile, error) {
	manifestDir := filepath.Join(repository, installerK3sDir, "manifests")
	entries, err := os.ReadDir(manifestDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".yaml") && !slices.Contains(installerManifestNames[:], entry.Name()) {
			return nil, fmt.Errorf("unexpected embedded manifest path %s", filepath.Join(manifestDir, entry.Name()))
		}
	}
	names := []string{
		installerK3sDir + "/network.example.json", "LICENSE", "docs/runbook-k3s.md", "docs/runbook-supabase.md",
		installerK3sDir + "/README.md", installerK3sDir + "/cloud.example.yaml", installerK3sDir + "/supabase-cloud-auth.sql",
	}
	for _, name := range installerManifestNames {
		names = append(names, installerK3sDir+"/manifests/"+name)
	}
	slices.Sort(names)
	files := make([]packageFile, 0, len(names)+1)
	for _, name := range names {
		file := packageFile{name: name, source: filepath.Join(repository, filepath.FromSlash(name)), mode: 0o644}
		if err := file.load(); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	data, err := json.MarshalIndent(references, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(files, packageFile{name: "workload-images.json", mode: 0o644, contents: append(data, '\n')}), nil
}

func linkInstaller(context pipelineContext, architecture, binary string, references installerReferences) error {
	flags := releaseLinkFlags(context) + " -X=main.defaultBackendImage=" + references.Backend +
		" -X=main.defaultEngineImage=" + references.Engine
	if err := buildLinkedExecutable(context.paths.module, "loomspan-guard", filepath.Join(filepath.Dir(binary), "loomspan-guard"), "-s -w", linuxBuildEnvironment(architecture)); err != nil {
		return err
	}
	return buildLinkedExecutable(context.paths.module, installerCommand, binary, flags, linuxBuildEnvironment(architecture))
}

func inspectInstallerBinary(contents []byte, architecture string) error {
	reader := bytes.NewReader(contents)
	if err := validateLinuxELF(reader, architecture); err != nil {
		return err
	}
	info, err := buildinfo.Read(reader)
	if err != nil {
		return err
	}
	if info.Path != installerBuildPath {
		return fmt.Errorf("unexpected installer executable command %q", info.Path)
	}
	for _, expected := range linuxBuildEnvironment(architecture) {
		if !slices.ContainsFunc(info.Settings, func(setting debug.BuildSetting) bool {
			return setting.Key+"="+setting.Value == expected
		}) {
			return fmt.Errorf("installer must be built with %s", expected)
		}
	}
	return nil
}

func installerArchiveTop(version, architecture string) string {
	return installerCommand + "-" + version + "-linux-" + architecture
}

func archiveInstaller(directory, version, architecture, binary string, common []packageFile) error {
	executable := packageFile{name: installerCommand, source: binary, mode: 0o755}
	if err := executable.load(); err != nil {
		return err
	}
	if err := inspectInstallerBinary(executable.contents, architecture); err != nil {
		return fmt.Errorf("inspect %s installer: %w", architecture, err)
	}
	guard := packageFile{name: "loomspan-guard", source: filepath.Join(filepath.Dir(binary), "loomspan-guard"), mode: 0755}
	if err := guard.load(); err != nil {
		return err
	}
	info, err := buildinfo.Read(bytes.NewReader(guard.contents))
	if err != nil || info.Path != "github.com/loomspan/loomspan-cloud/platform/cmd/loomspan-guard" || validateLinuxELF(bytes.NewReader(guard.contents), architecture) != nil {
		return errors.New("wrong guard binary")
	}
	sum := packageFile{name: "loomspan-guard.sha256", mode: 0644, contents: fmt.Appendf(nil, "%x  loomspan-guard\n", sha256.Sum256(guard.contents))}
	files := append(slices.Clone(common), executable, guard, sum)
	slices.SortFunc(files, func(a, b packageFile) int { return strings.Compare(a.name, b.name) })
	top := installerArchiveTop(version, architecture)
	archive := filepath.Join(directory, top+".tar.gz")
	var buffer bytes.Buffer
	if err := writeDeterministicTarGzip(&buffer, top, files); err != nil {
		return err
	}
	if err := os.WriteFile(archive, buffer.Bytes(), 0o644); err != nil {
		return err
	}
	if _, err := writeChecksumSidecar(archive, buffer.Bytes()); err != nil {
		return err
	}
	return verifyInstallerArchive(archive, top, files)
}

func verifyInstallerArchive(archive, top string, files []packageFile) error {
	if err := verifyArchiveSidecar(archive); err != nil {
		return err
	}
	directory, err := os.MkdirTemp(filepath.Dir(archive), ".verify-installer-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	expected := make(map[string]os.FileMode, len(files))
	for _, file := range files {
		expected[file.name] = file.mode
	}
	if err := extractStrictArchive(archive, ".tar.gz", directory, top, expected); err != nil {
		return err
	}
	for _, file := range files {
		actual, err := os.ReadFile(filepath.Join(directory, top, filepath.FromSlash(file.name)))
		if err != nil {
			return err
		}
		if !bytes.Equal(actual, file.contents) {
			return fmt.Errorf("archived %s differs from the package input", file.name)
		}
	}
	return nil
}
