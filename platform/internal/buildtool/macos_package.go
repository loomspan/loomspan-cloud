package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/agentskills"
)

const (
	macOSApplicationName = "Loomspan Console.app"
	macOSBundleID        = "ai.loomspan.console"
	macOSIconFilename    = "Loomspan.icns"
)

type macOSSigningConfiguration struct {
	identity, notaryKeyPath, notaryKeyID, notaryIssuerID string
}

func macOSSigningConfigurationFromEnvironment() (macOSSigningConfiguration, error) {
	configuration := macOSSigningConfiguration{
		identity:       strings.TrimSpace(os.Getenv("LOOMSPAN_MACOS_SIGNING_IDENTITY")),
		notaryKeyPath:  strings.TrimSpace(os.Getenv("LOOMSPAN_MACOS_NOTARY_KEY_PATH")),
		notaryKeyID:    strings.TrimSpace(os.Getenv("LOOMSPAN_MACOS_NOTARY_KEY_ID")),
		notaryIssuerID: strings.TrimSpace(os.Getenv("LOOMSPAN_MACOS_NOTARY_ISSUER_ID")),
	}
	notaryValues := 0
	for _, value := range []string{configuration.notaryKeyPath, configuration.notaryKeyID, configuration.notaryIssuerID} {
		if value != "" {
			notaryValues++
		}
	}
	if notaryValues != 0 && notaryValues != 3 {
		return macOSSigningConfiguration{}, fmt.Errorf("macOS notarization requires key path, key ID, and issuer ID together")
	}
	if notaryValues == 3 && configuration.identity == "" {
		return macOSSigningConfiguration{}, fmt.Errorf("macOS notarization requires a Developer ID signing identity")
	}
	return configuration, nil
}

func (configuration macOSSigningConfiguration) notarizes() bool {
	return configuration.notaryKeyPath != ""
}

func assembleMacOSApplication(context pipelineContext, signing macOSSigningConfiguration) (string, error) {
	application := filepath.Join(context.paths.build, macOSApplicationName)
	iconset := filepath.Join(context.paths.build, "Loomspan.iconset")
	icon := filepath.Join(context.paths.build, macOSIconFilename)
	for _, target := range []string{application, iconset, icon} {
		if err := removeBuildOutput(context.paths.build, target); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(iconset, 0o755); err != nil {
		return "", err
	}
	sourceIcon := filepath.Join(context.paths.release, "icon.png")
	sizes := []struct {
		filename string
		pixels   int
	}{
		{"icon_16x16.png", 16}, {"icon_16x16@2x.png", 32},
		{"icon_32x32.png", 32}, {"icon_32x32@2x.png", 64},
		{"icon_128x128.png", 128}, {"icon_128x128@2x.png", 256},
		{"icon_256x256.png", 256}, {"icon_256x256@2x.png", 512},
		{"icon_512x512.png", 512}, {"icon_512x512@2x.png", 1024},
	}
	for _, size := range sizes {
		pixels := fmt.Sprintf("%d", size.pixels)
		if err := runCommand(context.paths.module, nil, "sips", "-z", pixels, pixels, sourceIcon, "--out", filepath.Join(iconset, size.filename)); err != nil {
			return "", fmt.Errorf("generate macOS icon %s: %w", size.filename, err)
		}
	}
	if err := runCommand(context.paths.module, nil, "iconutil", "-c", "icns", iconset, "-o", icon); err != nil {
		return "", fmt.Errorf("compile macOS icon: %w", err)
	}
	if err := removeBuildOutput(context.paths.build, iconset); err != nil {
		return "", err
	}
	macOSDirectory := filepath.Join(application, "Contents", "MacOS")
	resourcesDirectory := filepath.Join(application, "Contents", "Resources")
	if err := os.MkdirAll(macOSDirectory, 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(resourcesDirectory, 0o755); err != nil {
		return "", err
	}
	if err := copyRegularFile(filepath.Join(context.paths.build, executableName()), filepath.Join(macOSDirectory, "loomspan-console"), 0o755); err != nil {
		return "", err
	}
	if err := copyRegularFile(icon, filepath.Join(resourcesDirectory, macOSIconFilename), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(application, "Contents", "Info.plist"), macOSInfoPlist(context.productVersion), 0o644); err != nil {
		return "", err
	}
	identity := signing.identity
	timestamp := "--timestamp"
	if identity == "" {
		identity = "-"
		timestamp = "--timestamp=none"
	}
	if err := runCommand(context.paths.module, nil, "codesign", "--force", "--options", "runtime", timestamp, "--sign", identity, application); err != nil {
		return "", fmt.Errorf("sign macOS application: %w", err)
	}
	if signing.notarizes() {
		if err := notarizeMacOSApplication(context.paths.build, application, signing); err != nil {
			return "", err
		}
	}
	return application, nil
}

func macOSInfoPlist(version string) []byte {
	bundleVersion := macOSBundleVersion(version)
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "https://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleDisplayName</key>
  <string>Loomspan Console</string>
  <key>CFBundleExecutable</key>
  <string>loomspan-console</string>
  <key>CFBundleIconFile</key>
  <string>%s</string>
  <key>CFBundleIdentifier</key>
  <string>%s</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>Loomspan Console</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>%s</string>
  <key>CFBundleVersion</key>
  <string>%s</string>
  <key>LoomspanProductVersion</key>
  <string>%s</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
`, macOSIconFilename, macOSBundleID, bundleVersion, bundleVersion, version))
}

func macOSBundleVersion(version string) string {
	if index := strings.IndexAny(version, "-+"); index >= 0 {
		return version[:index]
	}
	return version
}

func macOSRequiredApplicationFiles(application string) []packageFile {
	return []packageFile{
		{name: filepath.ToSlash(filepath.Join(macOSApplicationName, "Contents", "Info.plist")), source: filepath.Join(application, "Contents", "Info.plist"), mode: 0o644},
		{name: filepath.ToSlash(filepath.Join(macOSApplicationName, "Contents", "MacOS", "loomspan-console")), source: filepath.Join(application, "Contents", "MacOS", "loomspan-console"), mode: 0o755},
		{name: filepath.ToSlash(filepath.Join(macOSApplicationName, "Contents", "Resources", macOSIconFilename)), source: filepath.Join(application, "Contents", "Resources", macOSIconFilename), mode: 0o644},
		{name: filepath.ToSlash(filepath.Join(macOSApplicationName, "Contents", "_CodeSignature", "CodeResources")), source: filepath.Join(application, "Contents", "_CodeSignature", "CodeResources"), mode: 0o644},
	}
}

func macOSApplicationPackageFiles(application string) []packageFile {
	files := macOSRequiredApplicationFiles(application)
	ticket := filepath.Join(application, "Contents", "CodeResources")
	if info, err := os.Lstat(ticket); err == nil && info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		files = append(files, packageFile{name: filepath.ToSlash(filepath.Join(macOSApplicationName, "Contents", "CodeResources")), source: ticket, mode: 0o644})
	}
	return files
}

func createMacOSDiskImage(context pipelineContext, request packageRequest, signing macOSSigningConfiguration) (packageArtifact, error) {
	stage, err := os.MkdirTemp(context.paths.build, "loomspan-dmg-")
	if err != nil {
		return packageArtifact{}, err
	}
	defer os.RemoveAll(stage)
	if err := copyMacOSApplication(request.macOSApp, filepath.Join(stage, macOSApplicationName)); err != nil {
		return packageArtifact{}, err
	}
	for _, file := range []struct{ source, destination string }{
		{request.license, filepath.Join(stage, "LICENSE")},
		{request.readme, filepath.Join(stage, "README.md")},
	} {
		if err := copyRegularFile(file.source, file.destination, 0o644); err != nil {
			return packageArtifact{}, err
		}
	}
	for _, relative := range agentskills.RuntimeDebuggingFiles {
		if err := copyRegularFile(filepath.Join(request.skill, filepath.FromSlash(relative)), filepath.Join(stage, "skills", agentskills.RuntimeDebuggingSkillName, filepath.FromSlash(relative)), 0o644); err != nil {
			return packageArtifact{}, err
		}
	}
	if err := os.Symlink("/Applications", filepath.Join(stage, "Applications")); err != nil {
		return packageArtifact{}, fmt.Errorf("create Applications shortcut: %w", err)
	}
	filename := filepath.Join(context.paths.dist, "loomspan-console-"+context.productVersion+"-macos-arm64.dmg")
	if err := os.MkdirAll(context.paths.dist, 0o755); err != nil {
		return packageArtifact{}, err
	}
	if err := os.Remove(filename); err != nil && !os.IsNotExist(err) {
		return packageArtifact{}, err
	}
	if err := runCommand(context.paths.module, nil, "hdiutil", "create", "-volname", "Loomspan Console", "-srcfolder", stage, "-ov", "-format", "UDZO", filename); err != nil {
		return packageArtifact{}, fmt.Errorf("create macOS disk image: %w", err)
	}
	if signing.identity != "" {
		if err := runCommand(context.paths.module, nil, "codesign", "--force", "--timestamp", "--sign", signing.identity, filename); err != nil {
			return packageArtifact{}, fmt.Errorf("sign macOS disk image: %w", err)
		}
	}
	if signing.notarizes() {
		if err := submitAndStaple(filename, signing); err != nil {
			return packageArtifact{}, err
		}
	}
	contents, err := os.ReadFile(filename)
	if err != nil {
		return packageArtifact{}, err
	}
	return writeChecksumSidecar(filename, contents)
}

func withMountedMacOSDiskImage(archive string, verify func(string) error) (result error) {
	image, err := filepath.Abs(archive)
	if err != nil {
		return err
	}
	if err := runCommand(filepath.Dir(image), nil, "hdiutil", "verify", image); err != nil {
		return fmt.Errorf("verify macOS disk image: %w", err)
	}
	temp, err := os.MkdirTemp("", "loomspan-console-dmg-")
	if err != nil {
		return err
	}
	// A still-mounted volume must never be cleaned recursively.
	defer func() {
		if err := os.Remove(temp); err != nil && !os.IsNotExist(err) {
			result = errors.Join(result, fmt.Errorf("remove disk image mountpoint %s: %w", temp, err))
		}
	}()
	mount, err := filepath.EvalSymlinks(temp)
	if err != nil {
		return fmt.Errorf("resolve disk image mountpoint: %w", err)
	}
	unmounted, err := os.Lstat(mount)
	if err != nil {
		return err
	}
	detach := func() {
		if err := runCommand(filepath.Dir(mount), nil, "hdiutil", "detach", mount); err != nil {
			result = errors.Join(result, fmt.Errorf("detach macOS disk image at %s: %w", mount, err))
		}
	}
	if err := runCommand(filepath.Dir(image), nil, "hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", mount, image); err != nil {
		result = fmt.Errorf("attach macOS disk image: %w", err)
		// A command can fail after the file system was attached.
		if attached, statErr := os.Lstat(mount); statErr != nil {
			result = errors.Join(result, fmt.Errorf("inspect disk image mountpoint %s: %w", mount, statErr))
		} else if !os.SameFile(unmounted, attached) {
			detach()
		}
		return result
	}
	defer detach()
	return verify(mount)
}

func validateMountedMacOSPackage(root, canonicalSkill, version string) error {
	for _, name := range []string{"LICENSE", "README.md"} {
		if err := requireMountedPackageFile(root, name, false); err != nil {
			return err
		}
	}
	for _, file := range macOSRequiredApplicationFiles(filepath.Join(root, macOSApplicationName)) {
		if err := requireMountedPackageFile(root, file.name, file.mode&0o111 != 0); err != nil {
			return err
		}
	}
	return validatePackagedSkill(root, canonicalSkill, version)
}

func requireMountedPackageFile(root, relative string, executable bool) error {
	components := strings.Split(relative, "/")
	for index, component := range components {
		root = filepath.Join(root, component)
		info, err := os.Lstat(root)
		if err != nil {
			return fmt.Errorf("inspect mounted package file %s: %w", relative, err)
		}
		if index < len(components)-1 {
			if !info.IsDir() {
				return fmt.Errorf("mounted package path %s has a non-directory parent", relative)
			}
		} else if !info.Mode().IsRegular() || executable && info.Mode().Perm()&0o111 == 0 {
			return fmt.Errorf("mounted package file %s has invalid mode %v", relative, info.Mode())
		}
	}
	return nil
}

func validatePackagedMacOSApplication(application, version string) error {
	plist, err := os.ReadFile(filepath.Join(application, "Contents", "Info.plist"))
	if err != nil {
		return err
	}
	if err := validateMacOSInfoPlist(plist, version); err != nil {
		return err
	}
	icon, err := os.ReadFile(filepath.Join(application, "Contents", "Resources", macOSIconFilename))
	if err != nil || len(icon) < 4 || string(icon[:4]) != "icns" {
		return fmt.Errorf("packaged macOS icon is not an ICNS resource")
	}
	ticket, err := os.Lstat(filepath.Join(application, "Contents", "CodeResources"))
	if err == nil && !ticket.Mode().IsRegular() {
		return fmt.Errorf("packaged macOS notarization ticket must be a regular file")
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := runCommand(filepath.Dir(application), nil, "codesign", "--verify", "--deep", "--strict", application); err != nil {
		return fmt.Errorf("verify packaged macOS application signature: %w", err)
	}
	if ticket != nil {
		if err := runCommand(filepath.Dir(application), nil, "xcrun", "stapler", "validate", application); err != nil {
			return fmt.Errorf("validate packaged macOS notarization ticket: %w", err)
		}
	}
	return nil
}

func submitAndStaple(filename string, signing macOSSigningConfiguration) error {
	if err := submitNotarization(filename, signing); err != nil {
		return err
	}
	if err := runCommand(filepath.Dir(filename), nil, "xcrun", "stapler", "staple", filename); err != nil {
		return fmt.Errorf("staple %s: %w", filepath.Base(filename), err)
	}
	return nil
}

func notarizeMacOSApplication(buildDirectory, application string, signing macOSSigningConfiguration) error {
	archive := filepath.Join(buildDirectory, "Loomspan-Console-notarization.zip")
	if err := os.Remove(archive); err != nil && !os.IsNotExist(err) {
		return err
	}
	defer os.Remove(archive)
	if err := runCommand(buildDirectory, nil, "ditto", "-c", "-k", "--keepParent", application, archive); err != nil {
		return fmt.Errorf("prepare macOS application for notarization: %w", err)
	}
	if err := submitNotarization(archive, signing); err != nil {
		return err
	}
	if err := runCommand(buildDirectory, nil, "xcrun", "stapler", "staple", application); err != nil {
		return fmt.Errorf("staple macOS application: %w", err)
	}
	return nil
}

func submitNotarization(filename string, signing macOSSigningConfiguration) error {
	if err := runCommand(filepath.Dir(filename), nil, "xcrun", "notarytool", "submit", filename,
		"--key", signing.notaryKeyPath, "--key-id", signing.notaryKeyID, "--issuer", signing.notaryIssuerID, "--wait"); err != nil {
		return fmt.Errorf("notarize %s: %w", filepath.Base(filename), err)
	}
	return nil
}

func copyMacOSApplication(source, destination string) error {
	for _, file := range macOSApplicationPackageFiles(source) {
		relative := strings.TrimPrefix(file.name, macOSApplicationName+"/")
		if err := copyRegularFile(file.source, filepath.Join(destination, filepath.FromSlash(relative)), file.mode); err != nil {
			return err
		}
	}
	return nil
}

func copyRegularFile(source, destination string, mode os.FileMode) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("copy source %s must be a regular non-symlink file", source)
	}
	contents, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destination, contents, mode)
}

func removeBuildOutput(buildDirectory, target string) error {
	relative, err := filepath.Rel(buildDirectory, target)
	if err != nil || relative == "." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("refusing to remove build output outside %s", buildDirectory)
	}
	return os.RemoveAll(target)
}

func validateMacOSInfoPlist(contents []byte, version string) error {
	var plist struct {
		XMLName xml.Name `xml:"plist"`
		Dict    struct {
			Entries []struct {
				XMLName xml.Name
				Value   string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(contents, &plist); err != nil {
		return fmt.Errorf("parse macOS Info.plist: %w", err)
	}
	required := map[string]string{
		"CFBundleIdentifier": macOSBundleID, "CFBundleIconFile": macOSIconFilename,
		"CFBundleExecutable": "loomspan-console", "CFBundlePackageType": "APPL",
		"CFBundleShortVersionString": macOSBundleVersion(version), "CFBundleVersion": macOSBundleVersion(version),
		"LoomspanProductVersion": version,
	}
	seen := make(map[string]bool)
	entries := plist.Dict.Entries
	for index := 0; index+1 < len(entries); index += 2 {
		key, value := entries[index], entries[index+1]
		if key.XMLName.Local != "key" || seen[key.Value] {
			return fmt.Errorf("macOS Info.plist contains an invalid or duplicate key")
		}
		seen[key.Value] = true
		if expected, ok := required[key.Value]; ok {
			if value.XMLName.Local != "string" || value.Value != expected {
				return fmt.Errorf("macOS Info.plist %s must equal %q", key.Value, expected)
			}
			delete(required, key.Value)
		}
	}
	if len(required) != 0 || len(entries)%2 != 0 {
		return fmt.Errorf("macOS Info.plist is missing required entries or has an unpaired key")
	}
	return nil
}
