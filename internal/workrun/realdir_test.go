package workrun

import (
	"path/filepath"
	"testing"
)

// realTempDir returns a test directory by its resolved path. On macOS
// t.TempDir is under /var, a link to /private/var, and the strict sandbox
// matches resolved paths, so a fixture under /var cannot be executed.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
