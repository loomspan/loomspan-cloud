package release

import (
	"fmt"
	"strings"
	"unicode"
)

var productVersion = "development"
var frameworkCompatibilityVersion = "development"

func ProductVersion() string {
	return productVersion
}

func FrameworkCompatibilityVersion() string {
	return frameworkCompatibilityVersion
}

func ValidateFrameworkCompatibilityVersion(version string) error {
	return validateVersion(version, "Framework compatibility")
}

func ValidateProductVersion(version string) error {
	return validateVersion(version, "Loomspan product")
}

func validateVersion(version, role string) error {
	if version == "" || strings.TrimSpace(version) != version {
		return fmt.Errorf("invalid %s version %q: value must be nonblank and unpadded", role, version)
	}
	if version == "development" || strings.Contains(version, "${") || strings.Contains(version, "{{") {
		return fmt.Errorf("invalid %s version %q: production version was not resolved", role, version)
	}
	for _, current := range version {
		if unicode.IsControl(current) || unicode.IsSpace(current) {
			return fmt.Errorf("invalid %s version %q: whitespace and control characters are forbidden", role, version)
		}
	}
	return nil
}
