package cloudidentity

import (
	"strings"
	"testing"
)

func TestApplicationNamespaces(t *testing.T) {
	for _, namespace := range []string{"u42-sales", "u0001-third-team", "u9999999999999999999999999999999999-x", "u1-" + strings.Repeat("a", 58)} {
		if !ValidApplicationNamespace(namespace) {
			t.Errorf("rejected %q", namespace)
		}
	}
	for _, namespace := range []string{"u1-" + strings.Repeat("a", 59), "u-sales", "u1-", "u1--sales", "u1-claude", "u1-anthropics", "u1-Sales", "u1-é", "U1-sales"} {
		if ValidApplicationNamespace(namespace) {
			t.Errorf("accepted %q", namespace)
		}
	}
}
