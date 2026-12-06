package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/agentskills"
)

func smokeReleaseArchive(archive, version, frameworkCompatibilityVersion string) error {
	target, err := supportedReleaseTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	expectedName := "loomspan-console-" + version + "-" + target.label + target.extension
	diskImage := target.goos == "darwin" && filepath.Base(archive) == "loomspan-console-"+version+"-macos-arm64.dmg"
	if filepath.Base(archive) != expectedName && !diskImage {
		return fmt.Errorf("archive name %q does not match current target %q", filepath.Base(archive), expectedName)
	}
	if err := verifyArchiveSidecar(archive); err != nil {
		return err
	}
	root, err := os.MkdirTemp("", "loomspan-console-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	// Resolve only the newly created staging directory, before extracting files.
	// macOS's system temp path can traverse /var -> /private/var; the
	// extracted skill itself must still pass strict link validation.
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolve smoke staging directory: %w", err)
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		return err
	}
	canonicalSkill := filepath.Join(paths.agentSkills, agentskills.RuntimeDebuggingSkillName)
	if diskImage {
		return withMountedMacOSDiskImage(archive, func(mount string) error {
			if err := validateMountedMacOSPackage(mount, canonicalSkill, version); err != nil {
				return err
			}
			return smokePackagedExecutable(mount, root, target, version, frameworkCompatibilityVersion)
		})
	}
	top := strings.TrimSuffix(expectedName, target.extension)
	expected := map[string]os.FileMode{"LICENSE": 0o644, "README.md": 0o644}
	optional := map[string]os.FileMode{}
	if target.goos == "darwin" {
		for _, file := range macOSApplicationPackageFiles(filepath.Join(root, top, macOSApplicationName)) {
			expected[file.name] = file.mode
		}
		optional[macOSApplicationName+"/Contents/CodeResources"] = 0o644
	} else {
		expected[executableName()] = 0o755
	}
	for _, relative := range agentskills.RuntimeDebuggingFiles {
		expected[filepath.ToSlash(filepath.Join("skills", agentskills.RuntimeDebuggingSkillName, relative))] = 0o644
	}
	if err := extractStrictArchiveWithOptional(archive, target.extension, root, top, expected, optional); err != nil {
		return err
	}
	packageRoot := filepath.Join(root, top)
	if err := validatePackagedSkill(packageRoot, canonicalSkill, version); err != nil {
		return err
	}
	return smokePackagedExecutable(packageRoot, root, target, version, frameworkCompatibilityVersion)
}

func validatePackagedSkill(packageRoot, canonicalSkill, version string) error {
	packagedSkill := filepath.Join(packageRoot, "skills", agentskills.RuntimeDebuggingSkillName)
	if err := agentskills.ValidateRuntimeDebugging(packagedSkill, version); err != nil {
		return fmt.Errorf("validate packaged runtime debugging skill: %w", err)
	}
	for _, relative := range agentskills.RuntimeDebuggingFiles {
		canonical, err := os.ReadFile(filepath.Join(canonicalSkill, filepath.FromSlash(relative)))
		if err != nil {
			return fmt.Errorf("read canonical skill %s: %w", relative, err)
		}
		packaged, err := os.ReadFile(filepath.Join(packagedSkill, filepath.FromSlash(relative)))
		if err != nil || !bytes.Equal(canonical, packaged) {
			return fmt.Errorf("packaged skill %s differs from canonical source", relative)
		}
	}
	return nil
}

func smokePackagedExecutable(packageRoot, stateRoot string, target releaseTarget, version, frameworkCompatibilityVersion string) error {
	executable := filepath.Join(packageRoot, executableName())
	if target.goos == "darwin" {
		application := filepath.Join(packageRoot, macOSApplicationName)
		if err := validatePackagedMacOSApplication(application, version); err != nil {
			return err
		}
		executable = filepath.Join(application, "Contents", "MacOS", "loomspan-console")
	}
	versionOutput, err := commandOutput(filepath.Dir(executable), nil, executable,
		"--version", "--expected-framework-compatibility-version", frameworkCompatibilityVersion)
	if err != nil {
		return fmt.Errorf("verify packaged product version and linked Framework compatibility version: %w", err)
	}
	if err := verifyExecutableVersion(versionOutput, version); err != nil {
		return err
	}
	return smokeStartup(executable, stateRoot)
}

func verifyExecutableVersion(output, expected string) error {
	if actual := strings.TrimSpace(output); actual != expected {
		return fmt.Errorf("packaged --version output %q does not equal %q", actual, expected)
	}
	return nil
}

func verifyArchiveSidecar(archive string) error {
	contents, err := os.ReadFile(archive)
	if err != nil {
		return err
	}
	sidecar, err := os.ReadFile(archive + ".sha256")
	if err != nil {
		return fmt.Errorf("read checksum sidecar: %w", err)
	}
	digest := sha256.Sum256(contents)
	expected := hex.EncodeToString(digest[:]) + "  " + filepath.Base(archive) + "\n"
	if string(sidecar) != expected {
		return fmt.Errorf("checksum sidecar does not match archive")
	}
	return nil
}

func extractStrictArchive(filename, extension, destination, top string, expected map[string]os.FileMode) error {
	return extractStrictArchiveWithOptional(filename, extension, destination, top, expected, nil)
}

func extractStrictArchiveWithOptional(filename, extension, destination, top string, expected, optional map[string]os.FileMode) error {
	seen := make(map[string]bool)
	write := func(name string, mode os.FileMode, contents io.Reader) error {
		prefix := top + "/"
		if !strings.HasPrefix(name, prefix) || strings.Contains(name, "\\") || strings.Contains(name, "../") {
			return fmt.Errorf("unsafe archive path %q", name)
		}
		if !mode.IsRegular() || mode&os.ModeSymlink != 0 {
			return fmt.Errorf("archive entry %q is not a regular file", name)
		}
		relative := strings.TrimPrefix(name, prefix)
		wantedMode, ok := expected[relative]
		if !ok {
			wantedMode, ok = optional[relative]
		}
		if !ok || seen[relative] || mode.Perm() != wantedMode {
			return fmt.Errorf("unexpected archive entry %q with mode %04o", name, mode.Perm())
		}
		seen[relative] = true
		target := filepath.Join(destination, top, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, wantedMode)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(file, contents)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	if extension == ".zip" {
		reader, err := zip.OpenReader(filename)
		if err != nil {
			return err
		}
		defer reader.Close()
		for _, entry := range reader.File {
			opened, err := entry.Open()
			if err != nil {
				return err
			}
			err = write(entry.Name, entry.Mode(), opened)
			opened.Close()
			if err != nil {
				return err
			}
		}
	} else {
		file, err := os.Open(filename)
		if err != nil {
			return err
		}
		defer file.Close()
		gz, err := gzip.NewReader(file)
		if err != nil {
			return err
		}
		defer gz.Close()
		reader := tar.NewReader(gz)
		for {
			header, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if header.Typeflag != tar.TypeReg {
				return fmt.Errorf("archive entry %q is not a regular file", header.Name)
			}
			if err := write(header.Name, os.FileMode(header.Mode), io.LimitReader(reader, header.Size)); err != nil {
				return err
			}
		}
	}
	for name := range expected {
		if !seen[name] {
			return fmt.Errorf("archive is missing required file %q", name)
		}
	}
	return nil
}

func smokeStartup(executable, root string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	profile := filepath.Join(root, "profile", "config.yaml")
	workspace := filepath.Join(root, "work")
	command := exec.CommandContext(ctx, executable, "--config", profile, "--work-dir", workspace, "--listen", "127.0.0.1:0", "--no-open-browser")
	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return err
	}
	defer func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	}()
	lines := make(chan string, 1)
	errors := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "Pairing URL: ") {
				lines <- strings.TrimPrefix(scanner.Text(), "Pairing URL: ")
				return
			}
		}
		errors <- scanner.Err()
	}()
	select {
	case pairingURL := <-lines:
		fragment := strings.IndexByte(pairingURL, '#')
		if fragment >= 0 {
			pairingURL = pairingURL[:fragment]
		}
		client := &http.Client{Timeout: 5 * time.Second}
		response, err := client.Get(pairingURL)
		if err != nil {
			return fmt.Errorf("request packaged bootstrap: %w", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("packaged bootstrap status = %d", response.StatusCode)
		}
		return nil
	case err := <-errors:
		return fmt.Errorf("packaged process exited before pairing: %v: %s", err, stderr.String())
	case <-ctx.Done():
		return fmt.Errorf("packaged process startup timed out: %s", stderr.String())
	}
}
