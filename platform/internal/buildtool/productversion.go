package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/release"
)

var cloudVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)?(?:\+[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)?$`)

func readCloudVersion(filename string) (string, error) {
	contents, err := os.ReadFile(filename)
	if err != nil {
		return "", fmt.Errorf("read Cloud VERSION: %w", err)
	}
	version := string(contents)
	if strings.HasSuffix(version, "\r\n") {
		version = strings.TrimSuffix(version, "\r\n")
	} else {
		version = strings.TrimSuffix(version, "\n")
	}
	if !cloudVersionPattern.MatchString(version) {
		return "", fmt.Errorf("Cloud VERSION must contain one literal release or snapshot version, got %q", version)
	}
	return version, nil
}

func requireCloudTag(version, tag string) error {
	if strings.HasSuffix(strings.SplitN(version, "+", 2)[0], "-SNAPSHOT") {
		return fmt.Errorf("Cloud snapshot version %q cannot be asserted as a release tag", version)
	}
	if tag != "v"+version {
		return fmt.Errorf("Cloud tag %q does not match Cloud VERSION %q (expected %q)", tag, version, "v"+version)
	}
	return nil
}

func readFrameworkPOMVersion(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", fmt.Errorf("open root POM: %w", err)
	}
	defer file.Close()
	decoder := xml.NewDecoder(file)
	depth := 0
	rootProject := false
	var versions []string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("parse root POM: %w", err)
		}
		switch value := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				rootProject = value.Name.Local == "project"
			}
			if depth == 2 && value.Name.Local == "version" {
				var version string
				if err := decoder.DecodeElement(&version, &value); err != nil {
					return "", fmt.Errorf("parse direct project version: %w", err)
				}
				depth--
				versions = append(versions, version)
			}
		case xml.EndElement:
			depth--
		}
	}
	if !rootProject {
		return "", fmt.Errorf("root POM document element must be project")
	}
	if len(versions) != 1 {
		return "", fmt.Errorf("root POM must contain exactly one direct project version, found %d", len(versions))
	}
	version := versions[0]
	if strings.TrimSpace(version) != version {
		return "", fmt.Errorf("root POM project version must not contain surrounding whitespace")
	}
	if err := release.ValidateFrameworkCompatibilityVersion(version); err != nil {
		return "", err
	}
	return version, nil
}
