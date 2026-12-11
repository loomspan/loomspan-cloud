package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateToolchainVersionsRequiresExactPatches(t *testing.T) {
	versions := toolchainVersions{Go: "1.26.5", Node: "24.18.0", NPM: "12.0.2"}
	if err := versions.validate(
		"go version go1.26.5 windows/amd64",
		"v24.18.0",
		"12.0.2",
	); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		goV  string
		node string
		npm  string
	}{
		{name: "go patch", goV: "go version go1.26.4 windows/amd64", node: "v24.18.0", npm: "12.0.2"},
		{name: "node patch", goV: "go version go1.26.5 linux/amd64", node: "v24.17.0", npm: "12.0.2"},
		{name: "npm patch", goV: "go version go1.26.5 darwin/arm64", node: "v24.18.0", npm: "12.0.1"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := versions.validate(test.goV, test.node, test.npm); err == nil {
				t.Fatal("validateToolchainVersions() accepted a mismatch")
			}
		})
	}
}

func TestReadToolchainVersionsUsesDeclarations(t *testing.T) {
	const module = "module example.test/build\ngo 1.27.0\ntoolchain go1.27.3\n"
	const manifest = `{"packageManager":"npm@13.1.2","engines":{"node":"26.2.1","npm":"13.1.2"}}`
	for _, test := range []struct {
		name, module, node, manifest string
		invalid                      bool
	}{
		{"exact", module, "26.2.1\n", manifest, false},
		{"windows line endings", strings.ReplaceAll(module, "\n", "\r\n"), "26.2.1\r\n", manifest, false},
		{"missing Go pin", "module example.test/build\ngo 1.27.0\n", "26.2.1", manifest, true},
		{"Node range", module, "26", manifest, true},
		{"wrong package manager", module, "26.2.1", strings.ReplaceAll(manifest, "npm@", "pnpm@"), true},
		{"npm range", module, "26.2.1", strings.ReplaceAll(manifest, "npm@13.1.2", "npm@^13.1.2"), true},
		{"Node engine drift", module, "26.2.2", manifest, true},
		{"npm engine drift", module, "26.2.1", strings.ReplaceAll(manifest, "npm@13.1.2", "npm@13.1.3"), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "web"), 0o755); err != nil {
				t.Fatal(err)
			}
			for name, contents := range map[string]string{"go.mod": test.module, ".node-version": test.node, "web/package.json": test.manifest} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			versions, err := readToolchainVersions(root)
			if test.invalid {
				if err == nil {
					t.Fatal("accepted invalid toolchain declarations")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := versions.validate("go version go1.27.3 linux/amd64", "v26.2.1", "13.1.2"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
