package cloudidentity

import "strings"

// NormalizeEmail returns the canonical email used for Cloud identity and access.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
