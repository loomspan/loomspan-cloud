package cloudidentity

import (
	"regexp"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/skillidentity"
)

var ownerPrefix = regexp.MustCompile(`^u[0-9]+-`)

const MaxApplicationNamespaceLength = 61

// ValidApplicationNamespace checks the exact namespace used by configuration, storage and the API.
func ValidApplicationNamespace(namespace string) bool {
	return len(namespace) <= MaxApplicationNamespaceLength && ownerPrefix.MatchString(namespace) && skillidentity.ValidNamespace(namespace)
}
