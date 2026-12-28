//go:build !windows

package sync

import (
	"os"
	"testing"
)

// TestReadOnlyOperands: a directory and a file without write permission can be
// synced, and a missing name does not keep the rest from it.
func TestReadOnlyOperands(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/f", nil, 0o400); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{dir, dir + "/f"}, nil, os.Stdout, os.Stderr); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if code := Run([]string{dir + "/missing", dir}, nil, os.Stdout, os.Stderr); code != 1 {
		t.Fatalf("exit %d for a missing file", code)
	}
}
