package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type toolchainVersions struct {
	Go   string
	Node string
	NPM  string
}

var exactToolchainVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var goToolchainDirective = regexp.MustCompile(`(?m)^toolchain go([0-9]+\.[0-9]+\.[0-9]+)[ \t]*\r?$`)

func readGoToolchain(module string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(module, "go.mod"))
	if err != nil {
		return "", err
	}
	match := goToolchainDirective.FindSubmatch(raw)
	if len(match) != 2 {
		return "", fmt.Errorf("go.mod must declare an exact Go toolchain version")
	}
	return string(match[1]), nil
}

func readToolchainVersions(module string) (toolchainVersions, error) {
	var versions toolchainVersions
	var err error
	versions.Go, err = readGoToolchain(module)
	if err != nil {
		return versions, err
	}
	raw, err := os.ReadFile(filepath.Join(module, ".node-version"))
	if err != nil {
		return versions, err
	}
	versions.Node = strings.TrimSpace(string(raw))
	raw, err = os.ReadFile(filepath.Join(module, "web", "package.json"))
	if err != nil {
		return versions, err
	}
	var manifest struct {
		PackageManager string            `json:"packageManager"`
		Engines        map[string]string `json:"engines"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return versions, err
	}
	versions.NPM = strings.TrimPrefix(manifest.PackageManager, "npm@")
	if !exactToolchainVersion.MatchString(versions.Node) || !strings.HasPrefix(manifest.PackageManager, "npm@") || !exactToolchainVersion.MatchString(versions.NPM) {
		return versions, fmt.Errorf(".node-version and web/package.json packageManager must pin exact Node.js and npm versions")
	}
	if manifest.Engines["node"] != versions.Node || manifest.Engines["npm"] != versions.NPM {
		return versions, fmt.Errorf("web/package.json engines must match .node-version and packageManager")
	}
	return versions, nil
}

var goVersionPattern = regexp.MustCompile(`^go version go([0-9]+\.[0-9]+\.[0-9]+) (?:[^\s]+)$`)

func (versions toolchainVersions) validate(goOutput, nodeOutput, npmOutput string) error {
	if err := validateGoToolchain(goOutput, versions.Go); err != nil {
		return err
	}
	node := strings.TrimSpace(nodeOutput)
	if node != "v"+versions.Node {
		return fmt.Errorf("Node.js %s is required; got %q", versions.Node, node)
	}
	npm := strings.TrimSpace(npmOutput)
	if npm != versions.NPM {
		return fmt.Errorf("npm %s is required; got %q", versions.NPM, npm)
	}
	return nil
}

func validateGoToolchain(output, requiredGo string) error {
	version := strings.TrimSpace(output)
	match := goVersionPattern.FindStringSubmatch(version)
	if len(match) != 2 || match[1] != requiredGo {
		return fmt.Errorf("Go %s is required; got %q", requiredGo, version)
	}
	return nil
}
