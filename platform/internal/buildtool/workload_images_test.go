package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
)

func TestBackendLinuxBuildTargets(t *testing.T) {
	context := pipelineContext{
		paths: projectPaths{build: t.TempDir()}, linuxImages: true,
		productVersion: "1.0.0-beta.11", frameworkCompatibilityVersion: "1.0.0-beta.10",
	}
	for _, architecture := range workloadArchitectures {
		build := backendLinuxBuild(context, architecture)
		expectedPath := filepath.Join(context.paths.build, "linux", architecture, "loomspan-cloud")
		expectedEnvironment := []string{"GOOS=linux", "GOARCH=" + architecture, "CGO_ENABLED=0"}
		if architecture == "amd64" {
			expectedEnvironment = append(expectedEnvironment, "GOAMD64=v1")
		} else {
			expectedEnvironment = append(expectedEnvironment, "GOARM64=v8.0")
		}
		if build.output != expectedPath || !reflect.DeepEqual(build.environment, expectedEnvironment) {
			t.Fatalf("%s build = %+v", architecture, build)
		}
	}
	flags := releaseLinkFlags(context)
	if !strings.Contains(flags, "productVersion=1.0.0-beta.11") ||
		!strings.Contains(flags, "frameworkCompatibilityVersion=1.0.0-beta.10") {
		t.Fatalf("unexpected linker flags: %s", flags)
	}
	for _, option := range []string{"--linux-images", "--linux-images=false"} {
		if err := run([]string{"verify", option}); err == nil || !strings.Contains(err.Error(), "flag provided but not defined") {
			t.Fatalf("verify %s: %v", option, err)
		}
	}
}

func TestBackendLinuxBuildRejectsWrongArch(t *testing.T) {
	for _, test := range []struct {
		name    string
		machine elf.Machine
		class   elf.Class
		valid   bool
	}{
		{"arm64", elf.EM_AARCH64, elf.ELFCLASS64, true},
		{"amd64", elf.EM_X86_64, elf.ELFCLASS64, false},
		{"elf32", elf.EM_AARCH64, elf.ELFCLASS32, false},
		{"non-elf", elf.EM_NONE, elf.ELFCLASSNONE, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			header := make([]byte, 64)
			if test.machine != elf.EM_NONE {
				copy(header, elf.ELFMAG)
			}
			header[4], header[5], header[6] = byte(test.class), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)
			binary.LittleEndian.PutUint16(header[16:], uint16(elf.ET_EXEC))
			binary.LittleEndian.PutUint16(header[18:], uint16(test.machine))
			binary.LittleEndian.PutUint32(header[20:], uint32(elf.EV_CURRENT))
			binary.LittleEndian.PutUint16(header[52:], 64)
			if err := validateBackendELF(bytes.NewReader(header), "arm64"); (err == nil) != test.valid {
				t.Fatalf("validateBackendELF: %v", err)
			}
		})
	}
}

func TestBackendLinuxBuildRejectsNarrowArchitecture(t *testing.T) {
	for _, test := range []struct {
		architecture, key, baseline, tuned string
	}{
		{"amd64", "GOAMD64", "v1", "v3"},
		{"arm64", "GOARM64", "v8.0", "v9.0"},
	} {
		t.Run(test.architecture, func(t *testing.T) {
			if err := verifyBackendArchitectureTuning(test.architecture, []debug.BuildSetting{{Key: test.key, Value: test.baseline}}); err != nil {
				t.Fatal(err)
			}
			if err := verifyBackendArchitectureTuning(test.architecture, []debug.BuildSetting{{Key: test.key, Value: test.tuned}}); err == nil {
				t.Fatalf("accepted %s=%s", test.key, test.tuned)
			}
			if err := verifyBackendArchitectureTuning(test.architecture, nil); err == nil {
				t.Fatalf("accepted missing %s", test.key)
			}
		})
	}
}

func TestWorkloadImageRejectsUnsafeRegistryAndOutput(t *testing.T) {
	root := t.TempDir()
	for _, invalid := range []string{"", "localhost:5000", "192.0.2.5:5000", "127.0.0.1:5000/image",
		"user@127.0.0.1:5000", "127.0.0.1:0", "https://127.0.0.1:5000", "[::1%lo]:5000"} {
		options := workloadImageOptions{"test", invalid, filepath.Join(root, "new"), "1.0.0"}
		if err := options.validate(); err == nil {
			t.Errorf("accepted registry %q", invalid)
		}
	}
	options := workloadImageOptions{"test", "127.0.0.1:5000", root, "1.0.0"}
	if err := options.validate(); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing output: %v", err)
	}
	options.output = filepath.Join(root, "new")
	if err := options.validate(); err != nil {
		t.Fatal(err)
	}
	paths := projectPaths{cloudVersion: filepath.Join(root, "VERSION")}
	if err := os.WriteFile(paths.cloudVersion, []byte("1.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := assembleWorkloadImages(paths, options); err == nil || !strings.Contains(err.Error(), "does not match Cloud VERSION") {
		t.Fatalf("assembleWorkloadImages: %v", err)
	}
	if _, err := os.Stat(options.output); !os.IsNotExist(err) {
		t.Fatalf("validation wrote output directory: %v", err)
	}
}

func TestWorkloadImagePinnedWrapper(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	const version = "1.0.0-beta.10"
	const starter = "BOOT-INF/lib/loomspan-spring-boot-starter-" + version + ".jar"
	for _, test := range []struct {
		name     string
		entries  []string
		tampered bool
		valid    bool
	}{
		{"matches", []string{starter}, false, true},
		{"missing", []string{"not-the-starter.jar"}, false, false},
		{"duplicate", []string{starter, starter}, false, false},
		{"tampered", []string{starter}, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var buffer bytes.Buffer
			archive := zip.NewWriter(&buffer)
			for _, path := range test.entries {
				entry, err := archive.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := entry.Write([]byte("starter bytes")); err != nil {
					t.Fatal(err)
				}
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			starterHash := fmt.Sprintf("%x", sha256.Sum256([]byte("starter bytes")))
			if test.tampered {
				starterHash = strings.Repeat("a", 64)
			}
			proof := pinnedEngineProof{commit, version, starterHash, fmt.Sprintf("%x", sha256.Sum256(buffer.Bytes()))}
			filename := filepath.Join(t.TempDir(), "wrapper.jar")
			if err := os.WriteFile(filename, buffer.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := verifyEngineWrapper(filename, proof); (err == nil) != test.valid {
				t.Fatalf("verifyEngineWrapper: %v", err)
			}
			encoded, err := json.Marshal(proof)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := readPinnedEngineProof(encoded, commit, version); err != nil {
				t.Fatal(err)
			}
			if _, err := readPinnedEngineProof(encoded, strings.Repeat("a", 40), version); err == nil {
				t.Fatal("accepted a stale pin with the same version")
			}
		})
	}
}

func TestWorkloadImageArchiveIndexAndBlobValidation(t *testing.T) {
	for _, test := range []struct {
		name, issue string
	}{
		{"complete index", ""},
		{"single platform", "single"},
		{"duplicate platform", "duplicate"},
		{"wrong OS", "os"},
		{"wrong child media type", "child media"},
		{"arm64 with amd64 config", "config architecture"},
		{"missing layer", "missing"},
		{"bad size", "size"},
		{"corrupted layer", "corrupt"},
		{"different registry bytes", "registry"},
	} {
		t.Run(test.name, func(t *testing.T) {
			index, blobs := workloadOCIFixture(t, test.issue)
			filename := filepath.Join(t.TempDir(), "candidate.oci.tar")
			writeOCIFixture(t, filename, index, blobs)
			registry := func(descriptor ociDescriptor) ([]byte, error) {
				data := blobs[strings.TrimPrefix(descriptor.Digest, "sha256:")]
				if test.issue == "registry" && descriptor.MediaType == ociManifest {
					return append(bytes.Clone(data), ' '), nil
				}
				return data, nil
			}
			platforms, err := verifyImageArchive(filename, index, registry)
			if test.issue != "" {
				if err == nil {
					t.Fatal("accepted inconsistent candidate")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, architecture := range workloadArchitectures {
				result := platforms["linux/"+architecture]
				if result.ManifestDigest == "" || result.ConfigDigest == "" || result.ManifestDigest == result.ConfigDigest {
					t.Fatalf("unexpected %s record: %+v", architecture, result)
				}
			}
		})
	}
}

func workloadOCIFixture(t *testing.T, issue string) (ociDescriptor, map[string][]byte) {
	t.Helper()
	blobs := make(map[string][]byte)
	put := func(kind string, data []byte) ociDescriptor {
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		blobs[hash] = data
		return ociDescriptor{MediaType: kind, Digest: "sha256:" + hash, Size: int64(len(data))}
	}
	layer := put(ociLayer, []byte("fixture file system layer"))
	switch issue {
	case "size":
		layer.Size++
	case "missing":
		delete(blobs, strings.TrimPrefix(layer.Digest, "sha256:"))
	case "corrupt":
		blobs[strings.TrimPrefix(layer.Digest, "sha256:")] = []byte("bad layer")
	}
	index := ociIndexDocument{SchemaVersion: 2, MediaType: ociIndex}
	for _, architecture := range workloadArchitectures {
		platform := ociPlatform{OS: "linux", Architecture: architecture}
		configPlatform := platform
		if issue == "config architecture" && architecture == "arm64" {
			configPlatform.Architecture = "amd64"
		}
		config := put(ociConfig, workloadFixtureJSON(t, configPlatform))
		manifest := ociManifestDocument{SchemaVersion: 2, MediaType: ociManifest, Config: config, Layers: []ociDescriptor{layer}}
		child := put(ociManifest, workloadFixtureJSON(t, manifest))
		child.Platform = &platform
		if architecture == "arm64" {
			switch issue {
			case "duplicate":
				child.Platform.Architecture = "amd64"
			case "os":
				child.Platform.OS = "windows"
			case "child media":
				child.MediaType = ociIndex
			}
		}
		index.Manifests = append(index.Manifests, child)
	}
	if issue == "single" {
		index.Manifests = index.Manifests[:1]
	}
	return put(ociIndex, workloadFixtureJSON(t, index)), blobs
}

func writeOCIFixture(t *testing.T, filename string, index ociDescriptor, blobs map[string][]byte) {
	t.Helper()
	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	tarWriter := tar.NewWriter(file)
	write := func(name string, data []byte) {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	write("oci-layout", []byte(`{"imageLayoutVersion":"1.0.0"}`))
	write("index.json", workloadFixtureJSON(t, ociIndexDocument{SchemaVersion: 2, Manifests: []ociDescriptor{index}}))
	for hash, data := range blobs {
		write("blobs/sha256/"+hash, data)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
}

func workloadFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
