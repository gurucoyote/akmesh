//go:build !windows

package chmod

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/gurucoyote/akmesh/internal/ls"
)

// TestLikeGNU holds results of coreutils 9.7 with umask 022.
func TestLikeGNU(t *testing.T) {
	defer syscall.Umask(syscall.Umask(0o022))
	dir := t.TempDir()
	for _, c := range []struct {
		mode  string
		isDir bool
		old   os.FileMode
		want  uint32
	}{
		// What the operand does not name has to stay.
		{"u+x", false, 0o755 | os.ModeSetuid, 0o4755},
		{"g+w", true, 0o777 | os.ModeSticky, 0o1777},
		{"755", true, 0o775 | os.ModeSetgid, 0o2755},
		{"u=rwx", false, 0o644, 0o744},
		{"u-s", false, 0o755 | os.ModeSetuid, 0o755},
		{"-t", true, 0o777 | os.ModeSticky, 0o777},
		// No class: the umask holds its bits back.
		{"+w", false, 0, 0o200},
		{"+rwx", false, 0, 0o755},
		{"-x", false, 0o755, 0o644},
		{"u+x,g-r", false, 0o644, 0o704},
		{"a=rX", false, 0o644, 0o444},
		{"a+X", true, 0o600, 0o711},
		{"g=u", false, 0o644, 0o664},
		{"ug+s", false, 0o644, 0o6644},
		{"u+w+x", false, 0o444, 0o744},
		{"o=", false, 0o644, 0o640},
	} {
		path := filepath.Join(dir, "x")
		os.Remove(path)
		if c.isDir {
			os.Mkdir(path, 0o700)
		} else {
			os.WriteFile(path, nil, 0o600)
		}
		if err := os.Chmod(path, c.old); err != nil {
			t.Fatal(err)
		}
		if _, code := runChmod(t, c.mode, path); code != 0 {
			t.Errorf("chmod %s: exit %d", c.mode, code)
		}
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := ls.UnixPerm(fi.Mode()); got != c.want {
			t.Errorf("chmod %s on %v: %04o, want %04o", c.mode, c.old, got, c.want)
		}
	}
	for _, bad := range []string{"a=9", "u", "x+w", "u+x,", "10755"} {
		if _, code := runChmod(t, bad, dir); code != 1 {
			t.Errorf("chmod %q: exit %d, want 1", bad, code)
		}
	}
}

// TestRecursiveGoesOnAfterAnError: the unreadable directory is reported, its
// neighbours are still changed.
func TestRecursiveGoesOnAfterAnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "a"), 0o755)
	os.WriteFile(filepath.Join(dir, "b"), nil, 0o644)
	defer os.Chmod(filepath.Join(dir, "a"), 0o755)
	if _, code := runChmod(t, "-R", "u-r", dir+"/a", dir+"/b"); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	os.Mkdir(filepath.Join(dir, "c"), 0o755)
	os.Mkdir(filepath.Join(dir, "c/locked"), 0)
	os.WriteFile(filepath.Join(dir, "c/z"), nil, 0o644)
	runChmod(t, "-R", "o-r", filepath.Join(dir, "c"))
	if fi, _ := os.Stat(filepath.Join(dir, "c/z")); fi.Mode().Perm() != 0o640 {
		t.Errorf("c/z was skipped: %v", fi.Mode())
	}
}
