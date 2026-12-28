package touch

import (
	"os"
	"testing"
)

// TestNoDereference: -h changes the link; it once changed the file behind it.
func TestNoDereference(t *testing.T) {
	t.Chdir(t.TempDir())
	os.WriteFile("f", nil, 0o644)
	os.Symlink("f", "l")
	before, _ := os.Stat("f")
	if _, code := runTouch(t, "-h", "-d", "2001-01-01", "l"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if after, _ := os.Stat("f"); !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("the target changed to %v", after.ModTime())
	}
	if link, _ := os.Lstat("l"); link.ModTime().Year() != 2001 {
		t.Errorf("the link has %v", link.ModTime())
	}
}
