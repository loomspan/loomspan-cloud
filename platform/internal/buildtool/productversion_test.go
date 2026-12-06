package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadCloudVersion(t *testing.T) {
	for _, test := range []struct{ contents, want string }{
		{"1.2.3", "1.2.3"}, {"1.2.3-beta.1\r\n", "1.2.3-beta.1"},
		{"1.2.3+build.10\n", "1.2.3+build.10"}, {"1.2.3-beta.1-SNAPSHOT\n", "1.2.3-beta.1-SNAPSHOT"},
		{"1.2.3-rc.1+build.2\n", "1.2.3-rc.1+build.2"},
		{"", ""}, {"1.2.3\r", ""}, {" 1.2.3\n", ""}, {"1.2.3 \n", ""},
		{"1.2.3\n1.2.4\n", ""}, {"1.2.3\n\n", ""}, {"../1.2.3", ""},
		{"${project.version}", ""}, {"1.2.3-rc..1", ""}, {"1.2.3+build.", ""},
		{"1.2.3-💡", ""}, {"v1.2.3", ""},
	} {
		t.Run(test.contents, func(t *testing.T) {
			filename := writePackageInput(t, t.TempDir(), "VERSION", test.contents)
			version, err := readCloudVersion(filename)
			if version != test.want || (err != nil) != (test.want == "") {
				t.Fatalf("readCloudVersion(%q) = %q, %v; want %q", test.contents, version, err, test.want)
			}
		})
	}
}

func TestCloudVersionTagAssertion(t *testing.T) {
	const version = "1.0.0-beta.11"
	filename := writePackageInput(t, t.TempDir(), "VERSION", version+"\n")
	for _, args := range [][]string{nil, {"--expected-tag", "v" + version}} {
		if got, err := cloudVersionQuery(filename, args); got != version || err != nil {
			t.Fatalf("cloudVersionQuery(%v) = %q, %v", args, got, err)
		}
	}
	for _, args := range [][]string{{"--expected-tag="}, {"--expected-tag", version}, {"--expected-tag", "refs/tags/v" + version},
		{"--expected-tag", "v1.0.0-beta.10"}, {"--expected-tag=v" + version, "--expected-tag=v" + version}, {"extra"}} {
		if _, err := cloudVersionQuery(filename, args); err == nil {
			t.Fatalf("cloudVersionQuery accepted %v", args)
		}
	}
	const snapshot = "1.0.0-beta.10-SNAPSHOT+build.1"
	filename = writePackageInput(t, t.TempDir(), "VERSION", snapshot+"\n")
	if got, err := cloudVersionQuery(filename, nil); got != snapshot || err != nil {
		t.Fatalf("could not query snapshot: %q, %v", got, err)
	}
	if _, err := cloudVersionQuery(filename, []string{"--expected-tag", "v" + snapshot}); err == nil {
		t.Fatal("accepted a release tag for a snapshot")
	}
}

func TestReadFrameworkPOMVersionReadsOnlyDirectProjectVersion(t *testing.T) {
	xml := `<?xml version="1.0"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <!-- preserve the complete version -->
  <parent><version>99.0.0</version></parent>
  <version>1.0.0-beta.10-SNAPSHOT</version>
  <properties><dependency.version>2.0.0</dependency.version></properties>
  <dependencies><dependency><version>3.0.0</version></dependency></dependencies>
</project>`
	filename := writePOM(t, xml)
	got, err := readFrameworkPOMVersion(filename)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.0.0-beta.10-SNAPSHOT" {
		t.Fatalf("version = %q", got)
	}
}

func TestReadFrameworkPOMVersionRejectsInvalidDocuments(t *testing.T) {
	tests := map[string]string{
		"missing":    `<project></project>`,
		"duplicate":  `<project><version>1.0.0</version><version>2.0.0</version></project>`,
		"unresolved": `<project><version>${revision}</version></project>`,
		"blank":      `<project><version> </version></project>`,
		"malformed":  `<project><version>1.0.0</project>`,
		"wrong root": `<not-project><version>1.0.0</version></not-project>`,
	}
	for name, document := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := readFrameworkPOMVersion(writePOM(t, document)); err == nil {
				t.Fatal("readFrameworkPOMVersion() accepted invalid POM")
			}
		})
	}
}

func writePOM(t *testing.T, document string) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "pom.xml")
	if err := os.WriteFile(filename, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	return filename
}
