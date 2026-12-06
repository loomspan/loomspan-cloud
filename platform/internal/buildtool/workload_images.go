package main

import (
	"archive/zip"
	"crypto/rand"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
)

const (
	backendImageName  = "loomspan-management-backend"
	engineImageName   = "loomspan-execution-engine"
	engineWrapper     = "loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar"
	engineCommitLabel = "ai.loomspan.framework.commit"
)

var dockerID = regexp.MustCompile("^[0-9a-f]{64}$")

type workloadImageOptions struct {
	builder, registry, output, expectedVersion string
}

type pinnedEngineProof struct {
	FrameworkCommit  string `json:"frameworkCommit"`
	FrameworkVersion string `json:"frameworkVersion"`
	StarterSHA256    string `json:"starterSha256"`
	WrapperSHA256    string `json:"wrapperSha256"`
}

type workloadImageReceipt struct {
	SchemaVersion    int          `json:"schemaVersion"`
	CloudVersion     string       `json:"cloudVersion"`
	FrameworkCommit  string       `json:"frameworkCommit"`
	FrameworkVersion string       `json:"frameworkVersion"`
	StarterSHA256    string       `json:"starterSha256"`
	Backend          imageReceipt `json:"backend"`
	Engine           imageReceipt `json:"engine"`
}

type imageReceipt struct {
	Reference     string                     `json:"reference"`
	IndexDigest   string                     `json:"indexDigest"`
	Archive       string                     `json:"archive"`
	ArchiveSHA256 string                     `json:"archiveSha256"`
	Platforms     map[string]platformReceipt `json:"platforms"`
}

type platformReceipt struct {
	ManifestDigest string `json:"manifestDigest"`
	ConfigDigest   string `json:"configDigest"`
	PayloadSHA256  string `json:"payloadSha256"`
}

func runWorkloadImages(arguments []string) error {
	var options workloadImageOptions
	flags := flag.NewFlagSet("workload-images", flag.ContinueOnError)
	flags.StringVar(&options.builder, "builder", "", "explicit local Docker Buildx builder")
	flags.StringVar(&options.registry, "registry", "", "literal loopback registry and port")
	flags.StringVar(&options.output, "output", "", "new directory for verified OCI archives and receipt")
	flags.StringVar(&options.expectedVersion, "expected-version", "", "require the exact Cloud product version")
	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected workload-images arguments: %v", flags.Args())
	}
	if err := options.validate(); err != nil {
		return err
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		return err
	}
	return assembleWorkloadImages(paths, options)
}

func (options *workloadImageOptions) validate() error {
	if strings.TrimSpace(options.builder) == "" || options.output == "" || options.expectedVersion == "" {
		return fmt.Errorf("workload-images requires --builder, --registry, --output and --expected-version")
	}
	registry, err := netip.ParseAddrPort(options.registry)
	if err != nil || !registry.Addr().IsLoopback() || registry.Addr().Zone() != "" || registry.Port() == 0 {
		return fmt.Errorf("--registry must be a literal loopback address and nonzero port")
	}
	options.registry = registry.String()
	options.output, err = filepath.Abs(options.output)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(options.output); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("workload-images output already exists: %s", options.output)
	}
	return nil
}

func assembleWorkloadImages(paths projectPaths, options workloadImageOptions) error {
	product, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		return err
	}
	if options.expectedVersion != product {
		return fmt.Errorf("expected version %q does not match Cloud VERSION %q", options.expectedVersion, product)
	}
	lock, err := readFrameworkLock(paths.frameworkLock)
	if err != nil {
		return err
	}
	framework, err := lock.verifiedVersion(paths.frameworkInputs)
	if err != nil {
		return err
	}
	context := pipelineContext{paths: paths, productVersion: product, frameworkCompatibilityVersion: framework}
	backendHashes := make(map[string]string, len(workloadArchitectures))
	for _, architecture := range workloadArchitectures {
		hash, err := inspectBackendBinary(backendLinuxBuild(context, architecture).output, architecture)
		if err != nil {
			return err
		}
		backendHashes[architecture] = hash
	}
	engineDir := filepath.Join(paths.repository, "execution-engine")
	proofFile := filepath.Join(engineDir, "target", "pinned-framework.json")
	proofBytes, err := os.ReadFile(proofFile)
	if err != nil {
		return err
	}
	proof, err := readPinnedEngineProof(proofBytes, lock.Commit, framework)
	if err != nil {
		return err
	}
	if err := verifyEngineWrapper(filepath.Join(engineDir, "target", engineWrapper), proof); err != nil {
		return err
	}
	// Exclusive creation keeps a failed or concurrent run from overwriting a prior receipt.
	if err := os.Mkdir(options.output, 0o755); err != nil {
		return err
	}
	namespace := "candidate-" + strings.ToLower(rand.Text())
	backend, err := assembleImage(options, namespace, backendImageName, paths.module,
		filepath.Join(paths.module, "deploy", "k3s", "Dockerfile"), "",
		func(file, reference, architecture string) (string, error) {
			return verifyPulledBackend(file, reference, architecture, backendHashes[architecture], product, framework)
		})
	if err != nil {
		return err
	}
	engine, err := assembleImage(options, namespace, engineImageName, engineDir,
		filepath.Join(engineDir, "Dockerfile"), proof.FrameworkCommit,
		func(file, _, _ string) (string, error) {
			return proof.WrapperSHA256, verifyEngineWrapper(file, proof)
		})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(options.output, "pinned-framework.json"), proofBytes, 0o644); err != nil {
		return err
	}
	receipt := workloadImageReceipt{
		SchemaVersion: 1, CloudVersion: product, FrameworkCommit: lock.Commit, FrameworkVersion: framework,
		StarterSHA256: proof.StarterSHA256, Backend: backend, Engine: engine,
	}
	if err := writeWorkloadReceipt(options.output, receipt); err != nil {
		return err
	}
	fmt.Printf("Verified %s\nVerified %s\nRecorded %s\n", backend.Reference, engine.Reference, filepath.Join(options.output, "workload-images.json"))
	return nil
}

func writeWorkloadReceipt(directory string, receipt workloadImageReceipt) error {
	file, err := os.CreateTemp(directory, ".workload-images-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	encodeErr := encoder.Encode(receipt)
	if err := errors.Join(encodeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(directory, "workload-images.json"))
}

func readPinnedEngineProof(data []byte, commit, version string) (pinnedEngineProof, error) {
	proof := pinnedEngineProof{}
	if err := json.Unmarshal(data, &proof); err != nil {
		return proof, fmt.Errorf("read pinned engine receipt: %w", err)
	}
	if proof.FrameworkCommit != commit || proof.FrameworkVersion != version {
		return proof, fmt.Errorf("pinned engine receipt must identify Framework %s at %s", version, commit)
	}
	if !sha256Hex.MatchString(proof.WrapperSHA256) || !sha256Hex.MatchString(proof.StarterSHA256) {
		return proof, fmt.Errorf("pinned engine receipt must contain lowercase SHA-256 values")
	}
	return proof, nil
}

func verifyEngineWrapper(filename string, proof pinnedEngineProof) error {
	digest, err := hashFile(filename)
	if err != nil {
		return err
	}
	if digest != proof.WrapperSHA256 {
		return fmt.Errorf("engine wrapper %s does not match its pinned SHA-256", filename)
	}
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return err
	}
	defer archive.Close()
	const prefix = "BOOT-INF/lib/loomspan-spring-boot-starter-"
	expected := prefix + proof.FrameworkVersion + ".jar"
	var starter *zip.File
	for _, entry := range archive.File {
		if !strings.HasPrefix(entry.Name, prefix) || !strings.HasSuffix(entry.Name, ".jar") {
			continue
		}
		if starter != nil || entry.Name != expected || !entry.Mode().IsRegular() {
			return fmt.Errorf("engine wrapper must embed exactly one %s", expected)
		}
		starter = entry
	}
	if starter == nil {
		return fmt.Errorf("engine wrapper is missing %s", expected)
	}
	bytes, err := starter.Open()
	if err != nil {
		return err
	}
	defer bytes.Close()
	digest, err = hashReader(bytes)
	if err != nil {
		return err
	}
	if digest != proof.StarterSHA256 {
		return fmt.Errorf("embedded Framework starter does not match its pinned SHA-256")
	}
	return nil
}

func inspectBackendBinary(filename, architecture string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if err := validateBackendELF(file, architecture); err != nil {
		return "", fmt.Errorf("inspect backend %s: %w", filename, err)
	}
	info, err := buildinfo.Read(file)
	if err != nil {
		return "", fmt.Errorf("read %s backend Go build settings: %w", architecture, err)
	}
	if err := verifyBackendArchitectureTuning(architecture, info.Settings); err != nil {
		return "", err
	}
	return hashReader(file)
}

func validateBackendELF(reader io.ReaderAt, architecture string) error {
	binary, err := elf.NewFile(reader)
	if err != nil {
		return fmt.Errorf("read %s backend ELF: %w", architecture, err)
	}
	machine := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}
	if expected, ok := machine[architecture]; !ok || binary.Machine != expected ||
		binary.Class != elf.ELFCLASS64 || binary.Data != elf.ELFDATA2LSB ||
		(binary.OSABI != elf.ELFOSABI_NONE && binary.OSABI != elf.ELFOSABI_LINUX) ||
		(binary.Type != elf.ET_EXEC && binary.Type != elf.ET_DYN) {
		return fmt.Errorf("not a Linux %s ELF64 binary", architecture)
	}
	for _, program := range binary.Progs {
		if program.Type == elf.PT_INTERP {
			return fmt.Errorf("requires a dynamic ELF interpreter")
		}
	}
	return nil
}

func verifyBackendArchitectureTuning(architecture string, settings []debug.BuildSetting) error {
	expected := backendArchitectureTuning[architecture]
	for _, setting := range settings {
		if setting.Key+"="+setting.Value == expected {
			return nil
		}
	}
	return fmt.Errorf("backend %s must be built with %s", architecture, expected)
}

func assembleImage(options workloadImageOptions, namespace, name, context, dockerfile, engineCommit string,
	verifyPayload func(file, reference, architecture string) (string, error),
) (imageReceipt, error) {
	repository := options.registry + "/" + namespace + "/" + name
	archive := name + ".oci.tar"
	archivePath := filepath.Join(options.output, archive)
	metadataFile := filepath.Join(options.output, name+".build.json")
	args := []string{"buildx", "build", "--builder", options.builder, "--platform", "linux/amd64,linux/arm64",
		"--provenance=false", "--sbom=false", "--file", dockerfile,
		"--output", dockerOutput("type=image", "name="+repository+":candidate", "push=true", "oci-mediatypes=true", "compression=gzip"),
		"--output", dockerOutput("type=oci", "dest="+archivePath, "oci-mediatypes=true", "compression=gzip"),
		"--metadata-file", metadataFile,
	}
	if engineCommit != "" {
		args = append(args, "--build-arg", "FRAMEWORK_COMMIT="+engineCommit)
	}
	args = append(args, context)
	if err := runCommand(context, nil, "docker", args...); err != nil {
		return imageReceipt{}, err
	}
	index, err := readBuildIndex(metadataFile)
	if err != nil {
		return imageReceipt{}, err
	}
	platforms, err := verifyImageArchive(archivePath, index, registryManifestReader(repository))
	if err != nil {
		return imageReceipt{}, fmt.Errorf("verify %s OCI archive: %w", name, err)
	}
	archiveHash, err := hashFile(archivePath)
	if err != nil {
		return imageReceipt{}, err
	}
	result := imageReceipt{
		Reference: repository + "@" + index.Digest, IndexDigest: index.Digest,
		Archive: archive, ArchiveSHA256: archiveHash, Platforms: platforms,
	}
	payload := "/usr/local/bin/loomspan-cloud"
	if engineCommit != "" {
		payload = "/app/execution-engine.jar"
	}
	for _, architecture := range [...]string{"arm64", "amd64"} {
		platform := "linux/" + architecture
		detail := result.Platforms[platform]
		hash, err := verifyPulledImage(options.output, result.Reference, platform, detail.ConfigDigest, payload, engineCommit, verifyPayload)
		if err != nil {
			return imageReceipt{}, fmt.Errorf("verify %s %s digest pull: %w", name, platform, err)
		}
		detail.PayloadSHA256 = hash
		result.Platforms[platform] = detail
		if architecture == "arm64" {
			// The classic Docker image store cannot bind two platforms to one
			// digest reference. Release only our new, per-run local reference.
			if err := runCommand(options.output, nil, "docker", "image", "rm", result.Reference); err != nil {
				return imageReceipt{}, err
			}
		}
	}
	return result, nil
}

func dockerOutput(fields ...string) string {
	var buffer strings.Builder
	writer := csv.NewWriter(&buffer)
	_ = writer.Write(fields)
	writer.Flush()
	return strings.TrimSuffix(buffer.String(), "\n")
}

func verifyPulledImage(directory, reference, platform, configDigest, payload, engineCommit string,
	verifyPayload func(file, reference, architecture string) (string, error),
) (hash string, resultErr error) {
	if err := runCommand(directory, nil, "docker", "pull", "--platform", platform, reference); err != nil {
		return "", err
	}
	format := "{{.Id}} {{.Os}}/{{.Architecture}}"
	if engineCommit != "" {
		format += fmt.Sprintf(" {{index .Config.Labels %q}}", engineCommitLabel)
	}
	image, err := commandOutput(directory, nil, "docker", "image", "inspect", "--platform", platform, "--format", format, reference)
	if err != nil {
		return "", err
	}
	expected := configDigest + " " + platform
	if engineCommit != "" {
		expected += " " + engineCommit
	}
	if strings.TrimSpace(image) != expected {
		return "", fmt.Errorf("pulled image identity does not match %s", expected)
	}
	container, err := commandOutput(directory, nil, "docker", "create", "--pull=never", "--network=none", "--platform", platform, reference)
	if err != nil {
		return "", err
	}
	container = strings.TrimSpace(container)
	if !dockerID.MatchString(container) {
		return "", fmt.Errorf("docker create did not return one container ID")
	}
	defer func() {
		_, cleanupErr := commandOutput(directory, nil, "docker", "rm", container)
		resultErr = errors.Join(resultErr, cleanupErr)
	}()
	id, err := commandOutput(directory, nil, "docker", "container", "inspect", "--format", "{{.Image}}", container)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(id) != configDigest {
		return "", fmt.Errorf("container image identity does not match %s", configDigest)
	}
	local, err := os.CreateTemp(directory, ".verify-payload-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(local.Name())
	if err := local.Close(); err != nil {
		return "", err
	}
	if err := runCommand(directory, nil, "docker", "cp", container+":"+payload, local.Name()); err != nil {
		return "", err
	}
	return verifyPayload(local.Name(), reference, strings.TrimPrefix(platform, "linux/"))
}

func verifyPulledBackend(file, reference, architecture, inputHash, product, framework string) (string, error) {
	hash, err := inspectBackendBinary(file, architecture)
	if err != nil {
		return "", err
	}
	if hash != inputHash {
		return "", fmt.Errorf("pulled backend executable SHA-256 does not match linked input")
	}
	probe := []string{"run", "--pull=never", "--rm", "--network=none", "--platform", "linux/" + architecture, reference}
	version, err := commandOutput(filepath.Dir(file), nil, "docker", append(probe, "--version")...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(version) != product {
		return "", fmt.Errorf("pulled backend does not report Cloud %q", product)
	}
	output, err := commandOutput(filepath.Dir(file), nil, "docker", append(probe, "--verify-assets")...)
	if err != nil {
		return "", err
	}
	var versions struct {
		ProductVersion   string `json:"productVersion"`
		FrameworkVersion string `json:"frameworkCompatibilityVersion"`
	}
	if err := json.Unmarshal([]byte(output), &versions); err != nil {
		return "", fmt.Errorf("decode backend asset verification: %w", err)
	}
	if versions.ProductVersion != product || versions.FrameworkVersion != framework {
		return "", fmt.Errorf("pulled backend asset verification does not match Cloud %q and Framework %q", product, framework)
	}
	return hash, nil
}

func hashFile(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return hashReader(file)
}

func hashReader(reader io.Reader) (string, error) {
	digest := sha256.New()
	if _, err := io.Copy(digest, reader); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
