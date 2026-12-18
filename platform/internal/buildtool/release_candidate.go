package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/agentskills"
)

const (
	candidateReceiptName = "candidate.json"
	candidateChecksums   = "SHA256SUMS"
	workloadReceiptName  = "workload-images.json"
	engineProofName      = "pinned-framework.json"
	releaseAssetLimit    = int64(2 << 30)
	receiptLimit         = 1 << 20
	consoleBuildCommand  = "github.com/loomspan/loomspan-cloud/platform/cmd/loomspan-console"
)

type releaseFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type releaseImage struct {
	Reference string                     `json:"reference"`
	Archive   string                     `json:"archive"`
	Platforms map[string]platformReceipt `json:"platforms"`
}

type releaseCandidate struct {
	SchemaVersion    int           `json:"schemaVersion"`
	CloudCommit      string        `json:"cloudCommit"`
	CloudVersion     string        `json:"cloudVersion"`
	Tag              string        `json:"tag"`
	FrameworkCommit  string        `json:"frameworkCommit"`
	FrameworkVersion string        `json:"frameworkVersion"`
	StarterSHA256    string        `json:"starterSha256"`
	Backend          releaseImage  `json:"backend"`
	Engine           releaseImage  `json:"engine"`
	Unnotarized      []string      `json:"unnotarized"`
	Files            []releaseFile `json:"files"`
}

type candidateSource struct {
	commit, version, tag, frameworkCommit, frameworkVersion string
}

func runReleaseCandidate(args []string) error {
	if len(args) == 0 || (args[0] != "prepare" && args[0] != "verify") {
		return fmt.Errorf("release-candidate requires prepare or verify")
	}
	mode := args[0]
	flags := flag.NewFlagSet("release-candidate "+mode, flag.ContinueOnError)
	tag := flags.String("expected-tag", "", "exact Cloud prerelease tag")
	var input, output string
	if mode == "prepare" {
		flags.StringVar(&input, "input-dir", "", "directory of verified release inputs and sidecars")
		flags.StringVar(&output, "output", "", "new directory for staged release files")
	} else {
		flags.StringVar(&input, "candidate-dir", "", "directory of staged release files")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *tag == "" || input == "" || (mode == "prepare" && output == "") {
		return fmt.Errorf("release-candidate %s requires paths and --expected-tag", mode)
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		return err
	}
	source, err := readCandidateSource(paths, *tag)
	if err != nil {
		return err
	}
	var candidate releaseCandidate
	var digest string
	if mode == "prepare" {
		candidate, digest, err = prepareReleaseCandidate(paths, source, input, output)
	} else {
		candidate, digest, err = verifyReleaseCandidate(paths, source, input)
	}
	if err == nil {
		fmt.Printf("Candidate SHA-256: %s\n\n%s", digest, candidate.notes(digest))
	}
	return err
}

func readCandidateSource(paths projectPaths, tag string) (candidateSource, error) {
	ver, err := cloudVersionQuery(paths.cloudVersion, []string{"--expected-tag", tag})
	if err != nil {
		return candidateSource{}, err
	}
	if !strings.Contains(ver, "-") || strings.Contains(ver, "+") || len(ver) > 128 {
		return candidateSource{}, fmt.Errorf("Cloud candidate must use a prerelease version valid as an OCI tag")
	}
	status, err := commandOutput(paths.repository, nil, "git", "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return candidateSource{}, err
	}
	if strings.TrimSpace(status) != "" {
		return candidateSource{}, fmt.Errorf("Cloud release candidate requires a clean source checkout")
	}
	output, err := commandOutput(paths.repository, nil, "git", "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return candidateSource{}, err
	}
	commit := strings.TrimSpace(output)
	if !gitCommit.MatchString(commit) {
		return candidateSource{}, fmt.Errorf("Cloud source must resolve to a full Git commit")
	}
	lock, err := readFrameworkLock(paths.frameworkLock)
	if err != nil {
		return candidateSource{}, err
	}
	framework, err := lock.verifiedVersion(paths.frameworkInputs)
	if err != nil {
		return candidateSource{}, err
	}
	return candidateSource{commit, ver, tag, lock.Commit, framework}, nil
}

func consoleReleaseAssets(version string) []string {
	prefix := "loomspan-console-" + version
	return []string{prefix + "-windows-x86_64.zip", prefix + "-linux-x86_64.tar.gz", prefix + "-macos-arm64.tar.gz", prefix + "-macos-arm64.dmg"}
}

func publicReleaseArchives(version string) []string {
	names := consoleReleaseAssets(version)
	for _, arch := range workloadArchitectures {
		names = append(names, installerArchiveTop(version, arch)+".tar.gz")
	}
	sort.Strings(names)
	return names
}

func candidateInputNames(version string) []string {
	return append(publicReleaseArchives(version), backendImageName+".oci.tar", engineImageName+".oci.tar", workloadReceiptName, engineProofName)
}

func stagingNames(version string) []string {
	return append(candidateInputNames(version), candidateChecksums, candidateReceiptName)
}

func verifyFlatFiles(directory string, names []string) error {
	root, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !root.IsDir() || root.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("candidate directory must be a regular directory")
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	expected := make(map[string]bool, len(names))
	for _, name := range names {
		expected[name] = true
	}
	for _, entry := range entries {
		if !expected[entry.Name()] || !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected candidate input %q", entry.Name())
		}
		delete(expected, entry.Name())
	}
	for name := range expected {
		return fmt.Errorf("missing candidate input %q", name)
	}
	return nil
}

func prepareReleaseCandidate(paths projectPaths, source candidateSource, input, output string) (releaseCandidate, string, error) {
	inputNames := candidateInputNames(source.version)
	required := append([]string(nil), inputNames...)
	for _, archive := range publicReleaseArchives(source.version) {
		required = append(required, archive+".sha256")
	}
	if err := verifyFlatFiles(input, required); err != nil {
		return releaseCandidate{}, "", err
	}
	if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
		return releaseCandidate{}, "", fmt.Errorf("candidate output must be a new directory")
	}
	stage, err := os.MkdirTemp(filepath.Dir(output), ".release-candidate-")
	if err != nil {
		return releaseCandidate{}, "", err
	}
	defer os.RemoveAll(stage)
	for _, name := range inputNames {
		if err := copyCandidateFile(filepath.Join(input, name), filepath.Join(stage, name)); err != nil {
			return releaseCandidate{}, "", fmt.Errorf("stage %s: %w", name, err)
		}
	}
	for _, name := range publicReleaseArchives(source.version) {
		digest, err := hashFile(filepath.Join(stage, name))
		if err != nil {
			return releaseCandidate{}, "", err
		}
		original, err := readReleaseMetadata(filepath.Join(input, name+".sha256"))
		if err != nil || string(original) != digest+"  "+name+"\n" {
			return releaseCandidate{}, "", fmt.Errorf("%s sidecar does not match complete archive bytes", name)
		}
	}
	candidate, checksums, err := inspectCandidateFiles(paths, source, stage)
	if err != nil {
		return releaseCandidate{}, "", err
	}
	if err := os.WriteFile(filepath.Join(stage, candidateChecksums), checksums, 0o644); err != nil {
		return releaseCandidate{}, "", err
	}
	if err := os.WriteFile(filepath.Join(stage, candidateReceiptName), candidate.bytes(), 0o644); err != nil {
		return releaseCandidate{}, "", err
	}
	if err := os.Rename(stage, output); err != nil {
		return releaseCandidate{}, "", fmt.Errorf("finalize release candidate: %w", err)
	}
	return candidate, digestBytes(candidate.bytes()), nil
}

func copyCandidateFile(source, destination string) error {
	input, err := openRegularInput(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if info.Size() <= 0 || info.Size() >= releaseAssetLimit {
		return fmt.Errorf("release input must be nonempty and smaller than 2 GiB")
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	copied, copyErr := io.Copy(output, io.LimitReader(input, info.Size()+1))
	if err := errors.Join(copyErr, output.Close()); err != nil {
		return err
	}
	if copied != info.Size() {
		return fmt.Errorf("input size changed while staging")
	}
	return nil
}

func verifyReleaseCandidate(paths projectPaths, source candidateSource, directory string) (releaseCandidate, string, error) {
	if err := verifyFlatFiles(directory, stagingNames(source.version)); err != nil {
		return releaseCandidate{}, "", err
	}
	data, err := readReleaseMetadata(filepath.Join(directory, candidateReceiptName))
	if err != nil {
		return releaseCandidate{}, "", err
	}
	var recorded releaseCandidate
	if err := decodeReleaseJSON(data, &recorded); err != nil {
		return releaseCandidate{}, "", fmt.Errorf("read release candidate: %w", err)
	}
	if recorded.CloudCommit != source.commit || recorded.CloudVersion != source.version || recorded.Tag != source.tag ||
		recorded.FrameworkCommit != source.frameworkCommit || recorded.FrameworkVersion != source.frameworkVersion {
		return releaseCandidate{}, "", fmt.Errorf("receipt source does not match the Cloud checkout and verified Framework pin")
	}
	actual, sums, err := inspectCandidateFiles(paths, source, directory)
	if err != nil {
		return releaseCandidate{}, "", err
	}
	if !reflect.DeepEqual(recorded, actual) || !bytes.Equal(data, actual.bytes()) {
		return releaseCandidate{}, "", fmt.Errorf("candidate receipt does not match the verified complete input bytes")
	}
	recordedSums, err := readReleaseMetadata(filepath.Join(directory, candidateChecksums))
	if err != nil || !bytes.Equal(recordedSums, sums) {
		return releaseCandidate{}, "", fmt.Errorf("combined checksums do not match complete archive bytes")
	}
	return actual, digestBytes(data), nil
}

func inspectCandidateFiles(paths projectPaths, source candidateSource, directory string) (releaseCandidate, []byte, error) {
	refs, err := verifyInstallerReceipt(filepath.Join(directory, workloadReceiptName), source.version, source.frameworkCommit, source.frameworkVersion)
	if err != nil {
		return releaseCandidate{}, nil, err
	}
	workloadBytes, err := readReleaseMetadata(filepath.Join(directory, workloadReceiptName))
	if err != nil {
		return releaseCandidate{}, nil, err
	}
	var images workloadImageReceipt
	if err := decodeReleaseJSON(workloadBytes, &images); err != nil {
		return releaseCandidate{}, nil, err
	}
	engineBytes, err := readReleaseMetadata(filepath.Join(directory, engineProofName))
	if err != nil {
		return releaseCandidate{}, nil, err
	}
	var engine pinnedEngineProof
	if err := decodeReleaseJSON(engineBytes, &engine); err != nil {
		return releaseCandidate{}, nil, err
	}
	if _, err := readPinnedEngineProof(engineBytes, source.frameworkCommit, source.frameworkVersion); err != nil {
		return releaseCandidate{}, nil, err
	}
	if engine.StarterSHA256 != images.StarterSHA256 {
		return releaseCandidate{}, nil, fmt.Errorf("engine starter digest disagrees with the exact workload receipt")
	}
	for _, platform := range workloadArchitectures {
		if images.Engine.Platforms["linux/"+platform].PayloadSHA256 != engine.WrapperSHA256 {
			return releaseCandidate{}, nil, fmt.Errorf("engine wrapper digest disagrees with linux/%s workload", platform)
		}
		if err := verifyCandidateInstaller(paths, directory, source.version, platform, refs); err != nil {
			return releaseCandidate{}, nil, fmt.Errorf("verify %s installer: %w", platform, err)
		}
	}
	native := consoleReleaseAssets(source.version)
	if err := verifyCandidateNative(paths, directory, source.version, native); err != nil {
		return releaseCandidate{}, nil, err
	}
	names := candidateInputNames(source.version)
	sort.Strings(names)
	files := make([]releaseFile, 0, len(names)+1)
	hashes := make(map[string]string, len(names))
	for _, name := range names {
		entry, err := inspectReleaseFile(directory, name)
		if err != nil {
			return releaseCandidate{}, nil, err
		}
		files = append(files, entry)
		hashes[name] = entry.SHA256
	}
	var lines []string
	for _, name := range publicReleaseArchives(source.version) {
		lines = append(lines, hashes[name]+"  "+name)
	}
	sort.Strings(lines)
	checksums := []byte(strings.Join(lines, "\n") + "\n")
	files = append(files, releaseFile{candidateChecksums, int64(len(checksums)), digestBytes(checksums)})
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return releaseCandidate{
		SchemaVersion: 1, CloudCommit: source.commit, CloudVersion: source.version, Tag: source.tag,
		FrameworkCommit: source.frameworkCommit, FrameworkVersion: source.frameworkVersion, StarterSHA256: engine.StarterSHA256,
		Backend:     releaseImage{refs.Backend, images.Backend.Archive, images.Backend.Platforms},
		Engine:      releaseImage{refs.Engine, images.Engine.Archive, images.Engine.Platforms},
		Unnotarized: native[2:], Files: files,
	}, checksums, nil
}

func inspectReleaseFile(directory, name string) (releaseFile, error) {
	file, err := openRegularInput(filepath.Join(directory, name))
	if err != nil {
		return releaseFile{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return releaseFile{}, err
	}
	if info.Size() <= 0 || info.Size() >= releaseAssetLimit {
		return releaseFile{}, fmt.Errorf("%s must be nonempty and smaller than 2 GiB", name)
	}
	digest, err := hashReader(file)
	return releaseFile{name, info.Size(), digest}, err
}

func verifyCandidateInstaller(paths projectPaths, directory, version, arch string, refs installerReferences) error {
	top := installerArchiveTop(version, arch)
	common, err := installerPayload(paths.repository, refs)
	if err != nil {
		return err
	}
	modes := make(map[string]os.FileMode, len(common)+1)
	for _, file := range common {
		modes[file.name] = file.mode
	}
	modes[installerCommand] = 0o755
	modes["loomspan-guard"] = 0755
	modes["loomspan-guard.sha256"] = 0644
	stage, err := os.MkdirTemp("", "loomspan-approved-installer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := extractStrictArchive(filepath.Join(directory, top+".tar.gz"), ".tar.gz", stage, top, modes); err != nil {
		return err
	}
	for _, file := range common {
		content, err := os.ReadFile(filepath.Join(stage, top, filepath.FromSlash(file.name)))
		if err != nil || !bytes.Equal(content, file.contents) {
			return fmt.Errorf("archived %s differs from the approved package input", file.name)
		}
	}
	binary, err := os.ReadFile(filepath.Join(stage, top, installerCommand))
	if err != nil {
		return err
	}
	for _, value := range []string{refs.Backend, refs.Engine} {
		if !bytes.Contains(binary, []byte(value)) {
			return fmt.Errorf("installer executable does not contain its approved workload reference %s", value)
		}
	}
	guard, err := os.ReadFile(filepath.Join(stage, top, "loomspan-guard"))
	if err != nil {
		return err
	}
	sum, err := os.ReadFile(filepath.Join(stage, top, "loomspan-guard.sha256"))
	if err != nil || string(sum) != fmt.Sprintf("%x  loomspan-guard\n", sha256.Sum256(guard)) {
		return errors.New("guard checksum mismatch")
	}
	info, err := buildinfo.Read(bytes.NewReader(guard))
	if err != nil || info.Path != "github.com/loomspan/loomspan-cloud/platform/cmd/loomspan-guard" || validateLinuxELF(bytes.NewReader(guard), arch) != nil {
		return errors.New("unexpected guard executable")
	}
	return inspectInstallerBinary(binary, arch)
}

func verifyCandidateNative(paths projectPaths, directory, version string, names []string) error {
	targets := [][2]string{{"windows", "amd64"}, {"linux", "amd64"}, {"darwin", "arm64"}}
	for index, pair := range targets {
		target, err := supportedReleaseTarget(pair[0], pair[1])
		if err != nil {
			return err
		}
		err = verifyCandidateConsoleArchive(paths, filepath.Join(directory, names[index]), target, version)
		if err != nil {
			return fmt.Errorf("verify %s: %w", names[index], err)
		}
	}
	// The native candidate host verifies layout, startup, and signing of the DMG.
	// Require an actual UDIF container here before its bytes enter the approval.
	dmg, err := openRegularInput(filepath.Join(directory, names[3]))
	if err != nil {
		return err
	}
	defer dmg.Close()
	info, err := dmg.Stat()
	if err != nil {
		return err
	}
	var magic [4]byte
	if info.Size() <= 512 {
		return fmt.Errorf("%s lacks a UDIF trailer", names[3])
	}
	if _, err := dmg.ReadAt(magic[:], info.Size()-512); err != nil || string(magic[:]) != "koly" {
		return fmt.Errorf("%s lacks a UDIF trailer", names[3])
	}
	return nil
}

func verifyCandidateConsoleArchive(paths projectPaths, archive string, target releaseTarget, version string) error {
	root, err := os.MkdirTemp("", "loomspan-approved-console-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	top := strings.TrimSuffix(filepath.Base(archive), target.extension)
	expected := map[string]os.FileMode{"LICENSE": 0o644, "README.md": 0o644}
	executable := "loomspan-console"
	switch target.goos {
	case "darwin":
		for _, file := range macOSRequiredApplicationFiles("") {
			expected[file.name] = file.mode
		}
		executable = macOSApplicationName + "/Contents/MacOS/loomspan-console"
	case "windows":
		executable += ".exe"
	}
	expected[executable] = 0o755
	for _, relative := range agentskills.RuntimeDebuggingFiles {
		expected["skills/"+agentskills.RuntimeDebuggingSkillName+"/"+relative] = 0o644
	}
	if err := extractStrictArchive(archive, target.extension, root, top, expected); err != nil {
		return err
	}
	packageRoot := filepath.Join(root, top)
	if err := validatePackagedSkill(packageRoot, filepath.Join(paths.agentSkills, agentskills.RuntimeDebuggingSkillName), version); err != nil {
		return err
	}
	info, err := buildinfo.ReadFile(filepath.Join(packageRoot, filepath.FromSlash(executable)))
	if err != nil {
		return fmt.Errorf("read packaged executable architecture: %w", err)
	}
	if info.Path != consoleBuildCommand {
		return fmt.Errorf("unexpected Console executable command %q", info.Path)
	}
	settings := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	if settings["GOOS"] != target.goos || settings["GOARCH"] != target.goarch {
		return fmt.Errorf("packaged executable target is %s/%s, expected %s/%s", settings["GOOS"], settings["GOARCH"], target.goos, target.goarch)
	}
	return nil
}

func (candidate releaseCandidate) bytes() []byte {
	data, err := json.MarshalIndent(candidate, "", "  ")
	if err != nil {
		panic(err) // the receipt contains only fixed JSON-compatible types
	}
	return append(data, '\n')
}

func (candidate releaseCandidate) assets() []releaseFile {
	public := append(publicReleaseArchives(candidate.CloudVersion), candidateChecksums)
	var assets []releaseFile
	for _, file := range candidate.Files {
		for _, name := range public {
			if file.Name == name {
				assets = append(assets, file)
				break
			}
		}
	}
	return assets
}

func (candidate releaseCandidate) notes(digest string) string {
	return fmt.Sprintf("Cloud %s (%s)\n\nTested Framework %s (%s), pinned starter SHA-256 %s.\n\n"+
		"- [Management backend](https://github.com/orgs/loomspan/packages/container/package/"+backendImageName+"): `%s`\n"+
		"- [Execution engine](https://github.com/orgs/loomspan/packages/container/package/"+engineImageName+"): `%s`\n\n"+
		"- %s (unnotarized)\n- %s (unnotarized)\n\n"+
		"Beta installations and data are disposable until v1. Pre-v1 versions can require a fresh install. There is no migration or data-preservation guarantee between betas.\n\n"+
		"<!-- Cloud-Candidate-SHA256: %s -->\n", candidate.CloudVersion, candidate.CloudCommit, candidate.FrameworkVersion,
		candidate.FrameworkCommit, candidate.StarterSHA256, candidate.Backend.Reference, candidate.Engine.Reference, candidate.Unnotarized[0], candidate.Unnotarized[1], digest)
}

func digestBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readReleaseMetadata(filename string) ([]byte, error) {
	file, err := openRegularInput(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, receiptLimit+1))
	if len(data) > receiptLimit {
		return nil, fmt.Errorf("release metadata %s exceeds size limit", filepath.Base(filename))
	}
	return data, err
}

func decodeReleaseJSON(data []byte, output any) error {
	tokens := json.NewDecoder(bytes.NewReader(data))
	if err := checkUniqueJSON(tokens, 0); err != nil {
		return err
	}
	if _, err := tokens.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after release metadata")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(output)
}

func checkUniqueJSON(decoder *json.Decoder, depth int) error {
	if depth > 64 {
		return fmt.Errorf("release metadata nesting exceeds size limit")
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		keys := make(map[string]bool)
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name := strings.ToLower(key.(string)) // decoder struct keys match case-insensitively
			if keys[name] {
				return fmt.Errorf("duplicate release metadata field %q", key)
			}
			keys[name] = true
			if err := checkUniqueJSON(decoder, depth+1); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for decoder.More() {
			if err := checkUniqueJSON(decoder, depth+1); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = decoder.Token()
	return err
}
