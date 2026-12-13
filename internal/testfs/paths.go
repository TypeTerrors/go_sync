// Package testfs provides filesystem expectations for tests.
package testfs

import (
	"path/filepath"
	"testing"
)

// RealDir resolves an existing fixture directory, independently of GoSync.
// macOS can place t.TempDir under /var or /tmp. Pass the original spelling
// into the application and compare its result exactly with the physical path.
func RealDir(t testing.TB, dir string) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return path
}
