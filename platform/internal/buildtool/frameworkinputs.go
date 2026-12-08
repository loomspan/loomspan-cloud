package main

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var frameworkInputPaths = []string{"pom.xml", "loomspan-console-fixtures", "loomspan-variable-fixtures"}
var gitCommit = regexp.MustCompile("^[0-9a-f]{40}$")
var sha256Hex = regexp.MustCompile("^[0-9a-f]{64}$")

type frameworkLock struct {
	Commit string            `json:"commit"`
	Files  map[string]string `json:"files"`
}

func runFrameworkInputs(arguments []string) error {
	if len(arguments) == 0 {
		return fmt.Errorf("usage: framework-inputs <materialize [--source REPOSITORY]|fetch NEW_DIRECTORY|verify|version|commit|lock --source REPOSITORY --commit COMMIT>")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		return err
	}
	switch arguments[0] {
	case "fetch":
		if len(arguments) != 2 {
			return fmt.Errorf("fetch requires a new repository directory")
		}
		lock, err := readFrameworkLock(paths.frameworkLock)
		if err != nil {
			return err
		}
		return fetchFrameworkCommit(arguments[1], lock.Commit)
	case "verify", "version", "commit":
		if len(arguments) != 1 {
			return fmt.Errorf("%s accepts no arguments", arguments[0])
		}
		lock, err := readFrameworkLock(paths.frameworkLock)
		if err != nil {
			return err
		}
		if arguments[0] == "commit" {
			fmt.Println(lock.Commit)
			return nil
		}
		if err := verifyFrameworkInputs(paths.frameworkInputs, lock); err != nil {
			return err
		}
		if arguments[0] == "verify" {
			fmt.Printf("Verified Framework inputs from %s (%d files)\n", lock.Commit, len(lock.Files))
			return nil
		}
		version, err := readFrameworkPOMVersion(filepath.Join(paths.frameworkInputs, "pom.xml"))
		if err != nil {
			return err
		}
		fmt.Println(version)
	case "materialize":
		flags := flag.NewFlagSet("framework-inputs materialize", flag.ContinueOnError)
		source := flags.String("source", "", "local Framework Git repository")
		if err := flags.Parse(arguments[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("materialize accepts an optional --source REPOSITORY")
		}
		lock, err := readFrameworkLock(paths.frameworkLock)
		if err != nil {
			return err
		}
		if err := materializeFrameworkInputs(paths.frameworkInputs, *source, lock); err != nil {
			return err
		}
		fmt.Printf("Materialized Framework inputs from %s (%d files)\n", lock.Commit, len(lock.Files))
	case "lock":
		flags := flag.NewFlagSet("framework-inputs lock", flag.ContinueOnError)
		source := flags.String("source", "", "local Framework Git repository")
		commit := flags.String("commit", "", "full Framework commit")
		if err := flags.Parse(arguments[1:]); err != nil {
			return err
		}
		if *source == "" || !gitCommit.MatchString(*commit) || flags.NArg() != 0 {
			return fmt.Errorf("lock requires --source REPOSITORY --commit COMMIT")
		}
		stage, err := os.MkdirTemp("", "loomspan-framework-lock-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
		if err := archiveFrameworkInputs(*source, *commit, stage); err != nil {
			return err
		}
		files, err := hashFrameworkInputs(stage, nil)
		if err != nil {
			return err
		}
		lock := frameworkLock{Commit: *commit, Files: files}
		if err := lock.validate(); err != nil {
			return err
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(lock)
	default:
		return fmt.Errorf("unknown framework-inputs command %q", arguments[0])
	}
	return nil
}

func readFrameworkLock(filename string) (frameworkLock, error) {
	raw, err := os.Open(filename)
	if err != nil {
		return frameworkLock{}, err
	}
	defer raw.Close()
	decoder := json.NewDecoder(raw)
	decoder.DisallowUnknownFields()
	var lock frameworkLock
	if err := decoder.Decode(&lock); err != nil {
		return frameworkLock{}, fmt.Errorf("parse %s: %w", filename, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return frameworkLock{}, fmt.Errorf("unexpected JSON after Framework input lock")
	}
	return lock, lock.validate()
}

func (lock frameworkLock) validate() error {
	if !gitCommit.MatchString(lock.Commit) {
		return fmt.Errorf("expected a full lowercase Framework Git commit")
	}
	roots := map[string]bool{}
	for filename, digest := range lock.Files {
		root, _, _ := strings.Cut(filename, "/")
		if !validFrameworkPath(filename) || !sha256Hex.MatchString(digest) ||
			(filename != "pom.xml" && filename == root) {
			return fmt.Errorf("invalid Framework lock entry %q", filename)
		}
		roots[root] = true
	}
	for _, root := range frameworkInputPaths {
		if !roots[root] {
			return fmt.Errorf("Framework lock is missing %s", root)
		}
	}
	return nil
}

func validFrameworkPath(name string) bool {
	if !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) || strings.ContainsAny(name, "\\:") {
		return false
	}
	root, _, _ := strings.Cut(name, "/")
	return name == "pom.xml" || root == "loomspan-console-fixtures" || root == "loomspan-variable-fixtures"
}

func verifiedFrameworkVersion(paths projectPaths) (string, error) {
	lock, err := readFrameworkLock(paths.frameworkLock)
	if err != nil {
		return "", err
	}
	return lock.verifiedVersion(paths.frameworkInputs)
}

func prepareFrameworkVersion(paths projectPaths) (string, error) {
	lock, err := readFrameworkLock(paths.frameworkLock)
	if err != nil {
		return "", err
	}
	if version, err := lock.verifiedVersion(paths.frameworkInputs); err == nil {
		return version, nil
	}
	if err := materializeFrameworkInputs(paths.frameworkInputs, "", lock); err != nil {
		return "", err
	}
	return readFrameworkPOMVersion(filepath.Join(paths.frameworkInputs, "pom.xml"))
}

func (lock frameworkLock) verifiedVersion(directory string) (string, error) {
	if err := verifyFrameworkInputs(directory, lock); err != nil {
		return "", err
	}
	return readFrameworkPOMVersion(filepath.Join(directory, "pom.xml"))
}

func verifyFrameworkInputs(directory string, lock frameworkLock) error {
	actual, err := hashFrameworkInputs(directory, lock.Files)
	if err != nil {
		return fmt.Errorf("verify Framework inputs from %s: %w", lock.Commit, err)
	}
	for name, want := range lock.Files {
		got, found := actual[name]
		if !found {
			return fmt.Errorf("missing Framework input %s", name)
		}
		if got != want {
			return fmt.Errorf("Framework input SHA-256 mismatch for %s", name)
		}
	}
	return nil
}

func hashFrameworkInputs(directory string, expected map[string]string) (map[string]string, error) {
	allowedDirectories := map[string]bool{}
	for name := range expected {
		for parent := filepath.ToSlash(filepath.Dir(name)); parent != "."; parent = filepath.ToSlash(filepath.Dir(parent)) {
			allowedDirectories[parent] = true
		}
	}
	files := map[string]string{}
	err := filepath.WalkDir(directory, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if filename == directory {
			if !entry.IsDir() {
				return fmt.Errorf("Framework input root must be a directory")
			}
			return nil
		}
		relative, err := filepath.Rel(directory, filename)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		if !validFrameworkPath(name) {
			return fmt.Errorf("unexpected Framework input %s", name)
		}
		if entry.IsDir() {
			if expected != nil && !allowedDirectories[name] {
				return fmt.Errorf("unexpected Framework input directory %s", name)
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("Framework input %s must be a regular file", name)
		}
		if _, ok := expected[name]; expected != nil && !ok {
			return fmt.Errorf("unexpected Framework input %s", name)
		}
		file, err := os.Open(filename)
		if err != nil {
			return err
		}
		digest := sha256.New()
		_, copyErr := io.Copy(digest, file)
		if err := errors.Join(copyErr, file.Close()); err != nil {
			return err
		}
		files[name] = hex.EncodeToString(digest.Sum(nil))
		return nil
	})
	return files, err
}

func materializeFrameworkInputs(destination, source string, lock frameworkLock) error {
	if source == "" {
		temp, err := os.MkdirTemp("", "loomspan-framework-fetch-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(temp)
		source = filepath.Join(temp, "repository")
		if err := fetchFrameworkCommit(source, lock.Commit); err != nil {
			return err
		}
	}
	parent := filepath.Dir(destination)
	stage, err := os.MkdirTemp(parent, ".framework-inputs-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := archiveFrameworkInputs(source, lock.Commit, stage); err != nil {
		return err
	}
	if err := verifyFrameworkInputs(stage, lock); err != nil {
		return err
	}
	return replaceFrameworkInputs(destination, stage)
}

// Fetch only the locked object, without checking out a branch or altering a user's repository.
func fetchFrameworkCommit(directory, commit string) error {
	if err := os.Mkdir(directory, 0o700); err != nil {
		return err
	}
	if err := runCommand(directory, nil, "git", "init", "--bare", "--quiet"); err != nil {
		return err
	}
	return runCommand(directory, []string{"GIT_TERMINAL_PROMPT=0"}, "git", "fetch", "--quiet", "--depth=1", "--no-tags",
		"https://github.com/loomspan/loomspan-framework.git", commit)
}

func replaceFrameworkInputs(destination, stage string) error {
	refresh := destination + "-refresh"
	if err := os.Mkdir(refresh, 0o755); err != nil {
		return fmt.Errorf("reserve Framework input refresh: %w", err)
	}
	defer os.Remove(refresh)
	// Keep the previous directory recoverable until the verified stage is installed.
	backup, err := os.MkdirTemp(filepath.Dir(destination), ".framework-inputs-backup-")
	if err != nil {
		return err
	}
	previous := filepath.Join(backup, "previous")
	err = renameFrameworkInputDirectory(destination, previous)
	if err != nil {
		_ = os.Remove(backup)
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return renameFrameworkInputDirectory(stage, destination)
	}
	if err := renameFrameworkInputDirectory(stage, destination); err != nil {
		if restoreErr := renameFrameworkInputDirectory(previous, destination); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restore previous Framework inputs from %s: %w", previous, restoreErr))
		}
		_ = os.Remove(backup)
		return err
	}
	return os.RemoveAll(backup)
}

func renameFrameworkInputDirectory(source, destination string) error {
	// Windows scanners can hold a newly written directory briefly and reject
	// its rename. Keep the refresh reservation and retry that specific error.
	for attempts := 1; ; attempts++ {
		err := os.Rename(source, destination)
		if runtime.GOOS != "windows" || !errors.Is(err, fs.ErrPermission) || attempts == 10 {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func archiveFrameworkInputs(source, commit, stage string) error {
	if !gitCommit.MatchString(commit) {
		return fmt.Errorf("invalid Framework commit %q", commit)
	}
	objectType, err := commandOutput(".", nil, "git", "--no-replace-objects", "-C", source, "cat-file", "-t", commit)
	if err != nil {
		return err
	}
	if strings.TrimSpace(objectType) != "commit" {
		return fmt.Errorf("Framework pin %s must identify a commit", commit)
	}
	args := append([]string{"--no-replace-objects", "-c", "core.autocrlf=false", "-C", source, "archive", "--format=tar", commit, "--"}, frameworkInputPaths...)
	command := exec.Command("git", args...)
	command.Stderr = os.Stderr
	stream, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}
	extractErr := extractFrameworkInputs(tar.NewReader(stream), stage)
	if extractErr == nil {
		_, extractErr = io.Copy(io.Discard, stream)
	}
	_ = stream.Close()
	if err := errors.Join(extractErr, command.Wait()); err != nil {
		return fmt.Errorf("archive Framework commit %s from %s: %w", commit, source, err)
	}
	return nil
}

func extractFrameworkInputs(reader *tar.Reader, stage string) error {
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag == tar.TypeXGlobalHeader && header.Name == "pax_global_header" {
			continue
		}
		name := strings.TrimSuffix(header.Name, "/")
		if !validFrameworkPath(name) {
			return fmt.Errorf("unexpected archive path %q", header.Name)
		}
		output := filepath.Join(stage, filepath.FromSlash(name))
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(output, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
				return err
			}
			file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(file, reader)
			if err := errors.Join(copyErr, file.Close()); err != nil {
				return err
			}
		default:
			return fmt.Errorf("Framework input %s is neither a regular file nor a directory", name)
		}
	}
}
