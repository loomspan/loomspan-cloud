package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	bundleFixtureProduct   = "1.0.0-beta.11"
	bundleFixtureFramework = "1.0.0-beta.10"
)

func TestInstallerBundleReceipt(t *testing.T) {
	for _, test := range []struct {
		name, ociIssue string
		change         func(*workloadImageReceipt)
	}{
		{name: "valid"},
		{name: "schema", change: func(r *workloadImageReceipt) { r.SchemaVersion++ }},
		{name: "stale Cloud", change: func(r *workloadImageReceipt) { r.CloudVersion = bundleFixtureFramework }},
		{name: "stale Framework", change: func(r *workloadImageReceipt) { r.FrameworkVersion = bundleFixtureProduct }},
		{name: "stale commit", change: func(r *workloadImageReceipt) { r.FrameworkCommit = strings.Repeat("a", 40) }},
		{name: "wrong role", change: func(r *workloadImageReceipt) {
			r.Backend.Reference = strings.Replace(r.Backend.Reference, backendImageName, engineImageName, 1)
		}},
		{name: "wrong reference digest", change: func(r *workloadImageReceipt) {
			r.Backend.Reference = strings.Replace(r.Backend.Reference, r.Backend.IndexDigest, r.Engine.IndexDigest, 1)
		}},
		{name: "same index", change: func(r *workloadImageReceipt) { r.Engine.IndexDigest = r.Backend.IndexDigest }},
		{name: "uppercase index", change: func(r *workloadImageReceipt) {
			r.Backend.IndexDigest = "sha256:" + strings.Repeat("A", 64)
			r.Backend.Reference = "registry.invalid/" + backendImageName + "@" + r.Backend.IndexDigest
		}},
		{name: "child index", change: func(r *workloadImageReceipt) {
			r.Backend.IndexDigest = r.Backend.Platforms["linux/amd64"].ManifestDigest
			r.Backend.Reference = "registry.invalid/" + backendImageName + "@" + r.Backend.IndexDigest
		}},
		{name: "wrong platform mapping", change: func(r *workloadImageReceipt) {
			r.Backend.Platforms["linux/arm64"] = r.Backend.Platforms["linux/amd64"]
		}},
		{name: "wrong archive checksum", change: func(r *workloadImageReceipt) { r.Engine.ArchiveSHA256 = strings.Repeat("0", 64) }},
		{name: "archive traversal", change: func(r *workloadImageReceipt) { r.Engine.Archive = "../" + r.Engine.Archive }},
		{name: "single platform", ociIssue: "single"},
		{name: "duplicate platform", ociIssue: "duplicate"},
		{name: "corrupt blob with valid archive checksum", ociIssue: "corrupt"},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			receipt := bundleFixtureReceipt(t, directory, test.ociIssue)
			if test.change != nil {
				test.change(&receipt)
			}
			filename := filepath.Join(directory, "workload-images.json")
			writeBundleFixture(t, filename, workloadFixtureJSON(t, receipt))
			pair, err := verifyInstallerReceipt(filename, bundleFixtureProduct, strings.Repeat("b", 40), bundleFixtureFramework)
			if test.name != "valid" {
				if err == nil {
					t.Fatal("accepted invalid installer input")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := installerReferences{1, bundleFixtureProduct,
				publicWorkloads + backendImageName + "@" + receipt.Backend.IndexDigest,
				publicWorkloads + engineImageName + "@" + receipt.Engine.IndexDigest}
			if pair != want {
				t.Fatalf("references = %+v, want %+v", pair, want)
			}
			archive := filepath.Join(directory, receipt.Engine.Archive)
			linked := archive + ".original"
			if err := os.Rename(archive, linked); err != nil {
				t.Fatal(err)
			}
			if _, err := verifyInstallerReceipt(filename, bundleFixtureProduct, receipt.FrameworkCommit, bundleFixtureFramework); err == nil {
				t.Fatal("accepted missing archive")
			}
			if err := os.Symlink(linked, archive); err != nil {
				t.Logf("symlink check unavailable: %v", err)
				return
			}
			if _, err := verifyInstallerReceipt(filename, bundleFixtureProduct, receipt.FrameworkCommit, bundleFixtureFramework); err == nil {
				t.Fatal("accepted symlinked archive")
			}
		})
	}
}

func bundleFixtureReceipt(t *testing.T, directory, issue string) workloadImageReceipt {
	t.Helper()
	makeImage := func(name, issue string) imageReceipt {
		t.Helper()
		index, blobs := workloadOCIFixture(t, issue)
		hash := strings.TrimPrefix(index.Digest, "sha256:")
		var indexDoc struct {
			ociIndexDocument
			Annotations map[string]string `json:"annotations"`
		}
		if err := json.Unmarshal(blobs[hash], &indexDoc); err != nil {
			t.Fatal(err)
		}
		indexDoc.Annotations = map[string]string{"org.opencontainers.image.title": name}
		data := workloadFixtureJSON(t, indexDoc)
		delete(blobs, hash)
		hash = fmt.Sprintf("%x", sha256.Sum256(data))
		index.Digest, index.Size = "sha256:"+hash, int64(len(data))
		blobs[hash] = data
		archive := name + ".oci.tar"
		filename := filepath.Join(directory, archive)
		writeOCIFixture(t, filename, index, blobs)
		archiveHash, err := hashFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		platforms := make(map[string]platformReceipt)
		for _, child := range indexDoc.Manifests {
			var manifest ociManifestDocument
			if err := json.Unmarshal(blobs[strings.TrimPrefix(child.Digest, "sha256:")], &manifest); err != nil {
				t.Fatal(err)
			}
			platforms[child.Platform.OS+"/"+child.Platform.Architecture] = platformReceipt{
				child.Digest, manifest.Config.Digest, strings.Repeat("c", 64),
			}
		}
		return imageReceipt{
			Reference: "registry.invalid/candidate/" + name + "@" + index.Digest, IndexDigest: index.Digest,
			Archive: archive, ArchiveSHA256: archiveHash, Platforms: platforms,
		}
	}
	return workloadImageReceipt{
		SchemaVersion: 1, CloudVersion: bundleFixtureProduct, FrameworkCommit: strings.Repeat("b", 40),
		FrameworkVersion: bundleFixtureFramework, StarterSHA256: strings.Repeat("d", 64),
		Backend: makeImage(backendImageName, issue), Engine: makeImage(engineImageName, ""),
	}
}

func TestInstallerBundleArchives(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	references := fixtureBundleReferences()
	common, err := installerPayload(paths.repository, references)
	if err != nil {
		t.Fatal(err)
	}
	context := pipelineContext{paths: paths, productVersion: bundleFixtureProduct, frameworkCompatibilityVersion: bundleFixtureFramework}
	t.Setenv("GOAMD64", "v3")
	t.Setenv("GOARM64", "v9.0")
	binaries := t.TempDir()
	first, second := t.TempDir(), t.TempDir()
	for _, architecture := range workloadArchitectures {
		binary := filepath.Join(binaries, architecture, installerCommand)
		if err := linkInstaller(context, architecture, binary, references); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{first, second} {
			if err := archiveInstaller(dir, bundleFixtureProduct, architecture, binary, common); err != nil {
				t.Fatal(err)
			}
		}
		top := installerArchiveTop(bundleFixtureProduct, architecture)
		for _, suffix := range []string{".tar.gz", ".tar.gz.sha256"} {
			a := readBundleFixture(t, filepath.Join(first, top+suffix))
			b := readBundleFixture(t, filepath.Join(second, top+suffix))
			if !bytes.Equal(a, b) {
				t.Fatalf("non-deterministic %s bundle%s", architecture, suffix)
			}
		}
	}
	amd := filepath.Join(binaries, "amd64", installerCommand)
	if err := archiveInstaller(t.TempDir(), bundleFixtureProduct, "arm64", amd, common); err == nil {
		t.Fatal("accepted amd64 binary in arm64 archive")
	}
	top := installerArchiveTop(bundleFixtureProduct, "amd64")
	archive := filepath.Join(first, top+".tar.gz")
	other := filepath.Join(first, installerArchiveTop(bundleFixtureProduct, "arm64")+".tar.gz")
	writeBundleFixture(t, archive+".sha256", readBundleFixture(t, other+".sha256"))
	if err := verifyInstallerArchive(archive, top, common); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("accepted swapped checksum: %v", err)
	}
	writeBundleFixture(t, archive+".sha256", readBundleFixture(t, filepath.Join(second, top+".tar.gz.sha256")))
	writeBundleFixture(t, archive, append(readBundleFixture(t, archive), 0))
	if err := verifyInstallerArchive(archive, top, common); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("accepted modified archive: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "missing"+".tar.gz")
	if err := verifyInstallerArchive(missing, top, common); !os.IsNotExist(err) {
		t.Fatalf("missing archive: %v", err)
	}
	product, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := buildInstallerBundles(paths, "unused", first, product+"-mismatch"); err == nil || !strings.Contains(err.Error(), "expected version") {
		t.Fatalf("unexpected version failure: %v", err)
	}
	if err := buildInstallerBundles(paths, "unused", second, product); err == nil || !strings.Contains(err.Error(), "output already exists") {
		t.Fatalf("expected existing bundle refusal: %v", err)
	}
	if err := verifyArchiveSidecar(filepath.Join(second, top+".tar.gz")); err != nil {
		t.Fatalf("existing verified output changed: %v", err)
	}
}

func TestInstallerBundleRunbookLinks(t *testing.T) {
	paths, err := resolveProjectPaths()
	if err != nil {
		t.Fatal(err)
	}
	common, err := installerPayload(paths.repository, fixtureBundleReferences())
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "docs.tar.gz")
	var raw bytes.Buffer
	if err := writeDeterministicTarGzip(&raw, "bundle", common); err != nil {
		t.Fatal(err)
	}
	writeBundleFixture(t, archive, raw.Bytes())
	extract := t.TempDir()
	expected := make(map[string]os.FileMode, len(common))
	for _, file := range common {
		expected[file.name] = file.mode
	}
	if err := extractStrictArchive(archive, ".tar.gz", extract, "bundle", expected); err != nil {
		t.Fatal(err)
	}
	root := os.DirFS(filepath.Join(extract, "bundle"))
	for _, file := range common {
		bytes, err := fs.ReadFile(root, file.name)
		if err != nil || string(bytes) != string(file.contents) {
			t.Fatalf("read extracted %s: %v", file.name, err)
		}
		if strings.HasSuffix(file.name, ".md") {
			verifyFixtureRunbookLinks(t, root, file.name, string(bytes))
		}
	}
	main := readBundleFixture(t, filepath.Join(extract, "bundle", "docs", "runbook-k3s.md"))
	for _, command := range []string{"--version", "check", "prepare", "initialize", "reconcile", "recover"} {
		if !bytes.Contains(main, []byte("./loomspan-installer "+command)) {
			t.Errorf("K3s entry guide lacks packaged command %s", command)
		}
	}
	detail := string(readBundleFixture(t, filepath.Join(extract, "bundle", installerK3sDir, "README.md")))
	for _, phrase := range []string{"disposable test data", "fresh installation", "#inspect-go-installation-storage", "#shared-trace-visibility-rename-and-locking"} {
		if !bytes.Contains(main, []byte(phrase)) {
			t.Errorf("K3s entry guide lacks %q", phrase)
		}
	}
	_, storage, _ := strings.Cut(detail, "\n### Inspect Go installation storage\n")
	storage, _, _ = strings.Cut(storage, "\n### ")
	for _, phrase := range []string{`.spec.volumeName`, `.spec.csi.volumeHandle`, `bootstrap.json`, `"shared binding"`, `"history binding"`, `"NFS share"`} {
		if !strings.Contains(storage, phrase) {
			t.Errorf("Go installation storage procedure lacks %q", phrase)
		}
	}
	_, probes, _ := strings.Cut(detail, "\n### Shared trace visibility, rename and locking\n")
	probes, _, _ = strings.Cut(probes, "\n### ")
	for _, phrase := range []string{`kubectl --context "$context"`, `loomspan-engine-traces`, `.spec.nodeName`, `flock -E 91 -n`, `"$1.tmp"`, `"$1.release"`} {
		if !strings.Contains(probes, phrase) {
			t.Errorf("two-node trace procedure lacks %q", phrase)
		}
	}
	_, mounted, _ := strings.Cut(detail, "\n## Mounted settings and engine interface\n")
	mounted, _, _ = strings.Cut(mounted, "\n## ")
	if !strings.Contains(mounted, `./loomspan-installer reconcile --context "$context"`) {
		t.Error("mounted settings procedure lacks the packaged Reconcile command")
	}
	_, recovery, _ := strings.Cut(detail, "\n## Failure and volume recovery\n")
	recovery, _, _ = strings.Cut(recovery, "\n## ")
	if !strings.Contains(recovery, "[bundled Recover procedure](../../../docs/runbook-k3s.md#3-initialize-update-and-recover)") {
		t.Error("variable-key recovery procedure lacks a link to the bundled Recover command")
	}
	supabase := readBundleFixture(t, filepath.Join(extract, "bundle", "docs", "runbook-supabase.md"))
	for _, phrase := range []string{"applies its application database migrations", "manually", "--hostname", "--postgres-ca-key",
		"startup.supabase-publishable-key", "supabase-cloud-auth.sql", "cloud.example.yaml"} {
		if !bytes.Contains(supabase, []byte(phrase)) {
			t.Errorf("Supabase guide lacks %s", phrase)
		}
	}

	repo := t.TempDir()
	for _, file := range common {
		writeBundleFixture(t, filepath.Join(repo, filepath.FromSlash(file.name)), file.contents)
	}
	operatorFile := filepath.Join(repo, installerK3sDir, "my-installation.yaml")
	writeBundleFixture(t, operatorFile, []byte("operator settings"))
	trimmed, err := installerPayload(repo, fixtureBundleReferences())
	if err != nil || len(trimmed) != len(common) {
		t.Fatalf("non-packaged operator file changed payload: %d entries, %v", len(trimmed), err)
	}
	unexpected := filepath.Join(repo, installerK3sDir, "manifests", "extra.yaml")
	writeBundleFixture(t, unexpected, []byte("unexpected manifest"))
	if _, err := installerPayload(repo, fixtureBundleReferences()); err == nil || !strings.Contains(err.Error(), "extra.yaml") {
		t.Fatalf("unexpected embedded YAML was not refused: %v", err)
	}
	if err := os.Remove(unexpected); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, installerK3sDir, "cloud.example.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := installerPayload(repo, fixtureBundleReferences()); err == nil || !strings.Contains(err.Error(), "cloud.example.yaml") {
		t.Fatalf("missing example YAML was not refused: %v", err)
	}
	for _, link := range []string{"../../README.md", "runbook-supabase.md#nonexistent", "/etc/passwd"} {
		if err := checkFixtureRunbookLink(root, "docs/runbook-k3s.md", link); err == nil {
			t.Errorf("accepted invalid offline link %s", link)
		}
	}
}

var fixtureMarkdownLink = regexp.MustCompile(`\]\(([^ )]+)\)`)
var fixtureHeadingPunctuation = regexp.MustCompile(`[^a-z0-9 _-]`)

func verifyFixtureRunbookLinks(t *testing.T, root fs.FS, from, document string) {
	t.Helper()
	for _, link := range fixtureMarkdownLink.FindAllStringSubmatch(document, -1) {
		if strings.HasPrefix(link[1], "https://") || strings.HasPrefix(link[1], "http://") {
			continue
		}
		if err := checkFixtureRunbookLink(root, from, link[1]); err != nil {
			t.Error(err)
		}
	}
}

func checkFixtureRunbookLink(root fs.FS, from, link string) error {
	target, fragment, _ := strings.Cut(link, "#")
	if strings.HasPrefix(target, "/") || strings.Contains(target, "\\") {
		return fmt.Errorf("%s link %s is not relative", from, link)
	}
	if target == "" {
		target = from
	} else {
		target = path.Join(path.Dir(from), target)
	}
	if !fs.ValidPath(target) {
		return fmt.Errorf("%s link %s leaves the bundle", from, link)
	}
	data, err := fs.ReadFile(root, target)
	if err != nil {
		return fmt.Errorf("%s link %s does not resolve: %w", from, link, err)
	}
	if fragment != "" {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "#") {
				heading := strings.ToLower(strings.TrimSpace(strings.TrimLeft(line, "#")))
				slug := strings.ReplaceAll(fixtureHeadingPunctuation.ReplaceAllString(heading, ""), " ", "-")
				if slug == fragment {
					return nil
				}
			}
		}
		return fmt.Errorf("%s link %s has no matching heading", from, link)
	}
	return nil
}

func fixtureBundleReferences() installerReferences {
	return installerReferences{1, bundleFixtureProduct,
		publicWorkloads + backendImageName + "@sha256:" + strings.Repeat("1", 64),
		publicWorkloads + engineImageName + "@sha256:" + strings.Repeat("2", 64)}
}

func writeBundleFixture(t *testing.T, filename string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readBundleFixture(t *testing.T, filename string) []byte {
	t.Helper()
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
