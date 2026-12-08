// Package testfs provides filesystem fixtures for tests.
package testfs

import (
	"path/filepath"
	"testing"
)

// PhysicalTempDir returns a temporary directory with all path aliases resolved.
func PhysicalTempDir(t testing.TB) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return path
}
