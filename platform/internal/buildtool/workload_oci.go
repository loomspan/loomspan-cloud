package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	ociIndex         = "application/vnd.oci.image.index.v1+json"
	ociManifest      = "application/vnd.oci.image.manifest.v1+json"
	ociConfig        = "application/vnd.oci.image.config.v1+json"
	ociLayer         = "application/vnd.oci.image.layer.v1.tar"
	maxImageMetadata = 8 << 20
)

type ociDescriptor struct {
	MediaType string       `json:"mediaType"`
	Digest    string       `json:"digest"`
	Size      int64        `json:"size"`
	Platform  *ociPlatform `json:"platform"`
}

type ociPlatform struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
	Variant      string `json:"variant"`
}

type ociIndexDocument struct {
	SchemaVersion int             `json:"schemaVersion"`
	MediaType     string          `json:"mediaType"`
	Manifests     []ociDescriptor `json:"manifests"`
}

type ociManifestDocument struct {
	SchemaVersion int             `json:"schemaVersion"`
	MediaType     string          `json:"mediaType"`
	Config        ociDescriptor   `json:"config"`
	Layers        []ociDescriptor `json:"layers"`
}

func (descriptor ociDescriptor) validate() error {
	if descriptor.MediaType == "" || descriptor.Size <= 0 ||
		!strings.HasPrefix(descriptor.Digest, "sha256:") ||
		!sha256Hex.MatchString(strings.TrimPrefix(descriptor.Digest, "sha256:")) {
		return fmt.Errorf("invalid OCI descriptor for digest %q", descriptor.Digest)
	}
	return nil
}

func readBuildIndex(filename string) (ociDescriptor, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return ociDescriptor{}, err
	}
	var metadata struct {
		Digest     string        `json:"containerimage.digest"`
		Descriptor ociDescriptor `json:"containerimage.descriptor"`
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		return ociDescriptor{}, fmt.Errorf("decode Buildx metadata: %w", err)
	}
	if err := metadata.Descriptor.validate(); err != nil {
		return ociDescriptor{}, err
	}
	if metadata.Digest != metadata.Descriptor.Digest || metadata.Descriptor.MediaType != ociIndex {
		return ociDescriptor{}, fmt.Errorf("Buildx metadata does not identify one OCI image index")
	}
	return metadata.Descriptor, nil
}

type ociArchiveEntry struct {
	offset int64
	size   int64
}

// Index the archive once, verifying each blob while streaming it. Only index,
// manifest, and config JSON are loaded into memory on demand.
func indexOCIArchive(file *os.File) (map[string]ociArchiveEntry, error) {
	entries := make(map[string]ociArchiveEntry)
	reader := tar.NewReader(file)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, err
		}
		name := header.Name
		const prefix = "blobs/sha256/"
		digest, isBlob := strings.CutPrefix(name, prefix)
		if isBlob && digest == "" && header.Typeflag == tar.TypeDir {
			continue
		}
		if !isBlob && name != "index.json" && name != "oci-layout" {
			continue
		}
		if _, exists := entries[name]; exists {
			return nil, fmt.Errorf("OCI archive contains duplicate entry %s", name)
		}
		if header.Typeflag != tar.TypeReg || header.Size <= 0 {
			return nil, fmt.Errorf("OCI archive entry %s must be a nonempty regular file", name)
		}
		offset, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}
		entries[name] = ociArchiveEntry{offset: offset, size: header.Size}
		if !isBlob {
			continue
		}
		actual, err := hashReader(reader)
		if err != nil {
			return nil, err
		}
		if actual != digest {
			return nil, fmt.Errorf("OCI archive blob %s has incorrect SHA-256", name)
		}
	}
}

func readArchiveMetadata(file *os.File, entries map[string]ociArchiveEntry, name string) ([]byte, error) {
	entry, ok := entries[name]
	if !ok {
		return nil, fmt.Errorf("OCI archive is missing %s", name)
	}
	if entry.size > maxImageMetadata {
		return nil, fmt.Errorf("OCI archive metadata %s exceeds the size limit", name)
	}
	data := make([]byte, entry.size)
	_, err := file.ReadAt(data, entry.offset)
	return data, err
}

func checkBlob(entries map[string]ociArchiveEntry, descriptor ociDescriptor) (string, error) {
	if err := descriptor.validate(); err != nil {
		return "", err
	}
	name := "blobs/sha256/" + strings.TrimPrefix(descriptor.Digest, "sha256:")
	if entry, ok := entries[name]; !ok || entry.size != descriptor.Size {
		return "", fmt.Errorf("OCI archive is missing the expected %d bytes for %s", descriptor.Size, descriptor.Digest)
	}
	return name, nil
}

func verifyImageArchive(filename string, index ociDescriptor, registry func(ociDescriptor) ([]byte, error)) (map[string]platformReceipt, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return verifyOpenImageArchive(file, index, registry)
}

func verifyOpenImageArchive(file *os.File, index ociDescriptor, registry func(ociDescriptor) ([]byte, error)) (map[string]platformReceipt, error) {
	entries, err := indexOCIArchive(file)
	if err != nil {
		return nil, err
	}
	layoutBytes, err := readArchiveMetadata(file, entries, "oci-layout")
	if err != nil {
		return nil, err
	}
	var layoutInfo struct {
		Version string `json:"imageLayoutVersion"`
	}
	if err := json.Unmarshal(layoutBytes, &layoutInfo); err != nil || layoutInfo.Version != "1.0.0" {
		return nil, fmt.Errorf("expected OCI Image Layout version 1.0.0")
	}
	entryBytes, err := readArchiveMetadata(file, entries, "index.json")
	if err != nil {
		return nil, err
	}
	index, indexBytes, err := resolveArchiveIndex(file, entries, entryBytes, index)
	if err != nil {
		return nil, err
	}
	if err := compareRegistry(index, indexBytes, registry); err != nil {
		return nil, err
	}
	var indexDocument ociIndexDocument
	if err := json.Unmarshal(indexBytes, &indexDocument); err != nil {
		return nil, fmt.Errorf("decode candidate OCI index: %w", err)
	}
	if index.MediaType != ociIndex || indexDocument.SchemaVersion != 2 || indexDocument.MediaType != ociIndex ||
		len(indexDocument.Manifests) != len(workloadArchitectures) {
		return nil, fmt.Errorf("candidate must be an OCI index with exactly two platform manifests")
	}
	platforms := make(map[string]platformReceipt, len(workloadArchitectures))
	for _, descriptor := range indexDocument.Manifests {
		platform := descriptor.Platform
		if descriptor.MediaType != ociManifest || platform == nil || platform.OS != "linux" ||
			(platform.Architecture != "amd64" && platform.Architecture != "arm64") ||
			(platform.Variant != "" && !(platform.Architecture == "arm64" && platform.Variant == "v8")) {
			return nil, fmt.Errorf("unexpected platform or manifest media type for %s", descriptor.Digest)
		}
		key := platform.OS + "/" + platform.Architecture
		if _, exists := platforms[key]; exists {
			return nil, fmt.Errorf("duplicate platform %s", key)
		}
		result, err := verifyPlatformManifest(file, entries, descriptor, registry)
		if err != nil {
			return nil, fmt.Errorf("%s manifest: %w", key, err)
		}
		platforms[key] = result
	}
	return platforms, nil
}

// Buildx supplies the expected size. A retained receipt supplies only the index
// digest, so the offline path resolves the size from the layout entry.
func resolveArchiveIndex(file *os.File, entries map[string]ociArchiveEntry, entryBytes []byte, expected ociDescriptor) (ociDescriptor, []byte, error) {
	direct := expected
	if direct.Size == 0 {
		direct.Size = int64(len(entryBytes))
	}
	if matchesDescriptor(entryBytes, direct) {
		return direct, entryBytes, nil
	}
	var entry ociIndexDocument
	if err := json.Unmarshal(entryBytes, &entry); err != nil {
		return ociDescriptor{}, nil, fmt.Errorf("decode OCI layout index: %w", err)
	}
	if entry.SchemaVersion != 2 || (entry.MediaType != "" && entry.MediaType != ociIndex) || len(entry.Manifests) != 1 {
		return ociDescriptor{}, nil, fmt.Errorf("OCI archive entry point does not identify %s", expected.Digest)
	}
	index := entry.Manifests[0]
	if expected.Size == 0 {
		expected.Size = index.Size
	}
	if !sameDescriptor(index, expected) {
		return ociDescriptor{}, nil, fmt.Errorf("OCI archive entry point does not identify %s", expected.Digest)
	}
	name, err := checkBlob(entries, index)
	if err != nil {
		return ociDescriptor{}, nil, err
	}
	data, err := readArchiveMetadata(file, entries, name)
	return index, data, err
}

func verifyPlatformManifest(file *os.File, entries map[string]ociArchiveEntry, descriptor ociDescriptor,
	registry func(ociDescriptor) ([]byte, error),
) (platformReceipt, error) {
	name, err := checkBlob(entries, descriptor)
	if err != nil {
		return platformReceipt{}, err
	}
	manifestBytes, err := readArchiveMetadata(file, entries, name)
	if err != nil {
		return platformReceipt{}, err
	}
	if err := compareRegistry(descriptor, manifestBytes, registry); err != nil {
		return platformReceipt{}, err
	}
	var manifest ociManifestDocument
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return platformReceipt{}, err
	}
	if manifest.SchemaVersion != 2 || manifest.MediaType != ociManifest || manifest.Config.MediaType != ociConfig {
		return platformReceipt{}, fmt.Errorf("expected OCI image manifest and config")
	}
	config, err := checkBlob(entries, manifest.Config)
	if err != nil {
		return platformReceipt{}, err
	}
	configBytes, err := readArchiveMetadata(file, entries, config)
	if err != nil {
		return platformReceipt{}, err
	}
	var platform ociPlatform
	if err := json.Unmarshal(configBytes, &platform); err != nil {
		return platformReceipt{}, err
	}
	if platform.OS != descriptor.Platform.OS || platform.Architecture != descriptor.Platform.Architecture ||
		(platform.Variant != "" && platform.Variant != descriptor.Platform.Variant) {
		return platformReceipt{}, fmt.Errorf("image config platform disagrees with the index")
	}
	for _, layer := range manifest.Layers {
		switch layer.MediaType {
		case ociLayer, ociLayer + "+gzip", ociLayer + "+zstd":
		default:
			return platformReceipt{}, fmt.Errorf("unexpected OCI layer media type %q", layer.MediaType)
		}
		if _, err := checkBlob(entries, layer); err != nil {
			return platformReceipt{}, err
		}
	}
	return platformReceipt{ManifestDigest: descriptor.Digest, ConfigDigest: manifest.Config.Digest}, nil
}

func sameDescriptor(left, right ociDescriptor) bool {
	return left.Digest == right.Digest && left.Size == right.Size && left.MediaType == right.MediaType
}

func matchesDescriptor(data []byte, descriptor ociDescriptor) bool {
	sum := sha256.Sum256(data)
	return int64(len(data)) == descriptor.Size && "sha256:"+hex.EncodeToString(sum[:]) == descriptor.Digest
}

func compareRegistry(descriptor ociDescriptor, archive []byte, registry func(ociDescriptor) ([]byte, error)) error {
	if !matchesDescriptor(archive, descriptor) {
		return fmt.Errorf("archive manifest %s disagrees with its size or digest", descriptor.Digest)
	}
	if registry == nil {
		return nil
	}
	actual, err := registry(descriptor)
	if err != nil {
		return err
	}
	if !bytes.Equal(archive, actual) {
		return fmt.Errorf("registry and archive bytes differ at %s", descriptor.Digest)
	}
	return nil
}

func registryManifestReader(repository string) func(ociDescriptor) ([]byte, error) {
	host, name, _ := strings.Cut(repository, "/")
	client := http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return func(descriptor ociDescriptor) ([]byte, error) {
		url := "http://" + host + "/v2/" + name + "/manifests/" + descriptor.Digest
		request, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", descriptor.MediaType)
		reply, err := client.Do(request)
		if err != nil {
			return nil, err
		}
		defer reply.Body.Close()
		if reply.StatusCode != http.StatusOK || reply.Header.Get("Content-Type") != descriptor.MediaType {
			return nil, fmt.Errorf("registry returned %s / %s for %s", reply.Status, reply.Header.Get("Content-Type"), descriptor.Digest)
		}
		return io.ReadAll(io.LimitReader(reply.Body, maxImageMetadata+1))
	}
}
