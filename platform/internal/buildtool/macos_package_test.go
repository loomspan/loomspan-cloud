package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/agentskills"
)

func TestMacOSInfoPlistDeclaresNativeApplication(t *testing.T) {
	const version = "1.2.3-rc.1+build.2"
	contents := macOSInfoPlist(version)
	if err := validateMacOSInfoPlist(contents, version); err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"<key>CFBundleShortVersionString</key>\n  <string>1.2.3</string>",
		"<key>CFBundleVersion</key>\n  <string>1.2.3</string>",
		"<key>LoomspanProductVersion</key>\n  <string>" + version + "</string>",
		"<key>CFBundlePackageType</key>\n  <string>APPL</string>",
	} {
		if !strings.Contains(string(contents), required) {
			t.Errorf("Info.plist does not contain %q", required)
		}
	}
	if err := validateMacOSInfoPlist(macOSInfoPlist("1.2.3+build.2"), "1.2.3+build.2"); err != nil {
		t.Fatal(err)
	}
	if err := validateMacOSInfoPlist(macOSInfoPlist(version+".different"), version); err == nil {
		t.Fatal("accepted a prefix-only product version")
	}
}

func TestMacOSSigningConfigurationIsOptionalAndFailsClosed(t *testing.T) {
	for _, name := range []string{
		"LOOMSPAN_MACOS_SIGNING_IDENTITY",
		"LOOMSPAN_MACOS_NOTARY_KEY_PATH",
		"LOOMSPAN_MACOS_NOTARY_KEY_ID",
		"LOOMSPAN_MACOS_NOTARY_ISSUER_ID",
	} {
		t.Setenv(name, "")
	}
	configuration, err := macOSSigningConfigurationFromEnvironment()
	if err != nil || configuration.identity != "" || configuration.notarizes() {
		t.Fatalf("empty configuration = %+v, %v", configuration, err)
	}

	t.Setenv("LOOMSPAN_MACOS_NOTARY_KEY_ID", "KEY")
	if _, err := macOSSigningConfigurationFromEnvironment(); err == nil {
		t.Fatal("partial notarization configuration was accepted")
	}

	t.Setenv("LOOMSPAN_MACOS_NOTARY_KEY_PATH", "/tmp/key.p8")
	t.Setenv("LOOMSPAN_MACOS_NOTARY_ISSUER_ID", "issuer")
	if _, err := macOSSigningConfigurationFromEnvironment(); err == nil {
		t.Fatal("notarization without a signing identity was accepted")
	}

	t.Setenv("LOOMSPAN_MACOS_SIGNING_IDENTITY", "Developer ID Application: Loomspan")
	configuration, err = macOSSigningConfigurationFromEnvironment()
	if err != nil || !configuration.notarizes() {
		t.Fatalf("complete configuration = %+v, %v", configuration, err)
	}
}

func TestRemoveBuildOutputRejectsEscapes(t *testing.T) {
	build := t.TempDir()
	inside := filepath.Join(build, "generated")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := removeBuildOutput(build, inside); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(inside); !os.IsNotExist(err) {
		t.Fatalf("validated build output still exists: %v", err)
	}

	outside := filepath.Join(filepath.Dir(build), "outside")
	if err := removeBuildOutput(build, outside); err == nil {
		t.Fatal("escaped build output was accepted")
	}
	if err := removeBuildOutput(build, build); err == nil {
		t.Fatal("build root was accepted")
	}
}

func TestMacOSNativeApplicationAndDiskImage(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires the supported native macOS ARM64 release host")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	paths.build = filepath.Join(root, "build")
	paths.dist = filepath.Join(root, "dist")
	if err := os.MkdirAll(paths.build, 0o755); err != nil {
		t.Fatal(err)
	}
	testExecutable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := copyRegularFile(testExecutable, filepath.Join(paths.build, "loomspan-console"), 0o755); err != nil {
		t.Fatal(err)
	}
	version, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		t.Fatal(err)
	}
	context := pipelineContext{paths: paths, productVersion: version}
	application, err := assembleMacOSApplication(context, macOSSigningConfiguration{})
	if err != nil {
		t.Fatal(err)
	}
	if err := runCommand(paths.module, nil, "codesign", "--verify", "--deep", "--strict", application); err != nil {
		t.Fatal(err)
	}
	icon, err := os.ReadFile(filepath.Join(application, "Contents", "Resources", macOSIconFilename))
	if err != nil || len(icon) < 4 || string(icon[:4]) != "icns" {
		t.Fatalf("generated icon is not ICNS: %v", err)
	}
	target, _ := supportedReleaseTarget("darwin", "arm64")
	request := packageRequest{
		version: version, target: target, executable: filepath.Join(paths.build, "loomspan-console"), macOSApp: application,
		license: filepath.Join(paths.repository, "LICENSE"), readme: filepath.Join(paths.release, "README.md"),
		skill: filepath.Join(paths.agentSkills, agentskills.RuntimeDebuggingSkillName), outputDirectory: paths.dist,
	}
	if _, err := writeReleasePackage(request); err != nil {
		t.Fatal(err)
	}
	dmg, err := createMacOSDiskImage(context, request, macOSSigningConfiguration{})
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyArchiveSidecar(dmg.file); err != nil {
		t.Fatal(err)
	}
	for _, checkVersion := range []string{version, "0.0.0"} {
		var mountpoint string
		err := withMountedMacOSDiskImage(dmg.file, func(mount string) error {
			mountpoint = mount
			if file, err := os.OpenFile(filepath.Join(mount, "LICENSE"), os.O_RDWR, 0); err == nil {
				_ = file.Close()
				t.Error("mounted disk image allowed a writable file handle")
			}
			link, err := os.Readlink(filepath.Join(mount, "Applications"))
			if err != nil || link != "/Applications" {
				t.Errorf("mounted Applications shortcut = %q, %v", link, err)
			}
			if err := validateMountedMacOSPackage(mount, request.skill, checkVersion); err != nil {
				return err
			}
			return validatePackagedMacOSApplication(filepath.Join(mount, macOSApplicationName), version)
		})
		if checkVersion == version && err != nil {
			t.Fatal(err)
		}
		if checkVersion != version && (err == nil || !strings.Contains(err.Error(), "validate packaged runtime debugging skill")) {
			t.Fatalf("invalid mounted skill version result = %v", err)
		}
		if mountpoint == "" {
			t.Fatal("disk image callback was not reached")
		}
		if _, err := os.Lstat(mountpoint); !os.IsNotExist(err) {
			t.Fatalf("private mountpoint remains after verification: %s: %v", mountpoint, err)
		}
	}
}

func TestMountedMacOSPackageValidation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX executable modes for the mounted payload fixture")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	version, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		t.Fatal(err)
	}
	canonical := filepath.Join(paths.agentSkills, agentskills.RuntimeDebuggingSkillName)
	for _, scenario := range []struct {
		name string
		want string
	}{
		{"complete", ""},
		{"changed reference", "differs from canonical source"},
		{"missing reference", "validate packaged runtime debugging skill"},
		{"extra skill file", "validate packaged runtime debugging skill"},
		{"linked skill parent", "validate packaged runtime debugging skill"},
		{"linked app parent", "non-directory parent"},
		{"missing executable", "inspect mounted package file"},
		{"nonexecutable", "invalid mode"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range macOSRequiredApplicationFiles(filepath.Join(root, macOSApplicationName)) {
				if err := os.MkdirAll(filepath.Dir(file.source), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file.source, []byte("app payload"), file.mode); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"LICENSE", "README.md"} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			skill := filepath.Join(root, "skills", agentskills.RuntimeDebuggingSkillName)
			for _, name := range agentskills.RuntimeDebuggingFiles {
				relative := filepath.FromSlash(name)
				if err := copyRegularFile(filepath.Join(canonical, relative), filepath.Join(skill, relative), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink("/Applications", filepath.Join(root, "Applications")); err != nil {
				t.Fatal(err)
			}
			executable := filepath.Join(root, macOSApplicationName, "Contents", "MacOS", "loomspan-console")
			reference := filepath.Join(skill, filepath.FromSlash(agentskills.RuntimeDebuggingFiles[1]))
			switch scenario.name {
			case "changed reference":
				contents := append(mustRead(t, reference), []byte("\nExtra example.\n")...)
				err = os.WriteFile(reference, contents, 0o644)
			case "missing reference":
				err = os.Remove(reference)
			case "extra skill file":
				err = os.WriteFile(filepath.Join(skill, "unexpected.md"), []byte("unexpected"), 0o644)
			case "linked skill parent":
				replaceWithExternalMountFixtureLink(t, filepath.Join(root, "skills"))
			case "linked app parent":
				replaceWithExternalMountFixtureLink(t, filepath.Join(root, macOSApplicationName, "Contents"))
			case "missing executable":
				err = os.Remove(executable)
			case "nonexecutable":
				err = os.Chmod(executable, 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			err = validateMountedMacOSPackage(root, canonical, version)
			if scenario.want == "" && err != nil || scenario.want != "" && (err == nil || !strings.Contains(err.Error(), scenario.want)) {
				t.Fatalf("mounted package result = %v, want %q", err, scenario.want)
			}
		})
	}
}

func replaceWithExternalMountFixtureLink(t *testing.T, path string) {
	t.Helper()
	external := filepath.Join(t.TempDir(), "outside")
	if err := os.Rename(path, external); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, path); err != nil {
		t.Fatal(err)
	}
}

func TestMacOSDiskImageNameAndSidecarPrecedeMount(t *testing.T) {
	if _, err := supportedReleaseTarget(runtime.GOOS, runtime.GOARCH); err != nil {
		t.Skip("requires a supported release host")
	}
	const version = "1.0.0-beta.10"
	root := t.TempDir()
	dmg := filepath.Join(root, "loomspan-console-"+version+"-macos-arm64.dmg")
	if err := os.WriteFile(dmg, []byte("not a disk image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dmg+".sha256", []byte("wrong checksum"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "does not match current target"
	if runtime.GOOS == "darwin" {
		want = "checksum sidecar does not match archive"
	}
	if err := smokeReleaseArchive(dmg, version, version); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("disk image rejection = %v, want %q", err, want)
	}
}
