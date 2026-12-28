//go:build !windows

package cp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func put(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func content(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	return string(data)
}

// TestTreeKeepsLinks: a recursive copy copies links as links. Following them
// made an empty directory of a link to a directory, and one dangling link ended
// the whole copy.
func TestTreeKeepsLinks(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "a/z/f", "x", 0o644)
	os.Symlink("z", "a/dir")
	os.Symlink("nowhere", "a/broken")
	for _, args := range [][]string{{"-r", "a", "out"}, {"-a", "a/.", "out"}} {
		if _, errOut, code := runCp(t, args...); code != 0 {
			t.Fatalf("cp %q: exit %d, %s", args, code, errOut)
		}
		if got := content("out/dir/f"); got != "x" {
			t.Errorf("cp %q: %q", args, got)
		}
		if got, _ := os.Readlink("out/broken"); got != "nowhere" {
			t.Errorf("cp %q: broken link -> %q", args, got)
		}
	}
}

// TestArchiveLeavesTheLinkTargetAlone: chmod follows a link, so cp -a once made
// the file behind a copied link 0777.
func TestArchiveLeavesTheLinkTargetAlone(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "secret", "x", 0o600)
	os.Symlink("secret", "l")
	if _, errOut, code := runCp(t, "-a", "l", "copy"); code != 0 {
		t.Fatalf("exit %d, %s", code, errOut)
	}
	if fi, _ := os.Stat("secret"); fi.Mode().Perm() != 0o600 {
		t.Errorf("the target became %v", fi.Mode())
	}
}

// TestRefusals: each of these once ended with 0, or destroyed something.
func TestRefusals(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "d/f", "x", 0o644)
	os.Symlink("f", "d/l")
	for _, args := range [][]string{
		{"d", "out"},           // directory without -r
		{"d/f", "d/f"},         // same file
		{"d/l", "d/f"},         // same file through a link
		{"-P", "d/l", "d/f"},   // would leave a link to itself
		{"-r", "d", "d/sub/x"}, // into itself, once without end
	} {
		if _, errOut, code := runCp(t, args...); code != 1 || errOut == "" {
			t.Errorf("cp %q: exit %d, stderr %q", args, code, errOut)
		}
	}
	if got := content("d/f"); got != "x" {
		t.Errorf("d/f is %q", got)
	}
	if entries, _ := os.ReadDir("d"); len(entries) != 2 {
		t.Errorf("d has %d entries, want 2", len(entries))
	}
}

// TestTreeGoesOnAfterAnError: the files behind an unreadable one are copied.
func TestTreeGoesOnAfterAnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	t.Chdir(t.TempDir())
	put(t, "d/1", "1", 0o644)
	put(t, "d/2", "2", 0)
	put(t, "d/3", "3", 0o644)
	if _, _, code := runCp(t, "-r", "d", "out"); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if got := content("out/3"); got != "3" {
		t.Errorf("out/3: %q", got)
	}
}

// TestReadOnlyDirectory: the copy gets its contents, then its mode and time.
func TestReadOnlyDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "ro/f", "x", 0o755|os.ModeSetuid)
	stamp := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	os.Chtimes("ro", stamp, stamp)
	os.Chmod("ro", 0o555)
	defer func() {
		for _, d := range []string{"ro", "out", "arch"} {
			os.Chmod(d, 0o755)
		}
	}()
	for _, args := range [][]string{{"-r", "ro", "out"}, {"-a", "ro", "arch"}} {
		if _, errOut, code := runCp(t, args...); code != 0 {
			t.Fatalf("cp %q: exit %d, %s", args, code, errOut)
		}
		if fi, _ := os.Stat(args[2]); fi.Mode().Perm() != 0o555 {
			t.Errorf("cp %q: directory mode %v", args, fi.Mode())
		}
	}
	if fi, _ := os.Stat("arch"); !fi.ModTime().Equal(stamp) {
		t.Errorf("directory time %v", fi.ModTime())
	}
	if fi, _ := os.Stat("arch/f"); fi.Mode()&os.ModeSetuid == 0 {
		t.Errorf("setuid is lost: %v", fi.Mode())
	}
}

// TestForceAndDevices: -f replaces a file it cannot open, and /dev/null is a
// source like any other.
func TestForceAndDevices(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "new", "new", 0o644)
	put(t, "locked", "old", 0o444)
	if _, errOut, code := runCp(t, "-f", "new", "locked"); code != 0 || content("locked") != "new" {
		t.Errorf("-f: exit %d, %q, %s", code, content("locked"), errOut)
	}
	if _, errOut, code := runCp(t, "/dev/null", "new"); code != 0 || content("new") != "" {
		t.Errorf("/dev/null: exit %d, %q, %s", code, content("new"), errOut)
	}
}

// TestDotDot: the contents of ".." go into the directory, not beside it.
func TestDotDot(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "src/f", "x", 0o644)
	os.MkdirAll("src/in", 0o755)
	os.Mkdir("out", 0o755)
	t.Chdir("src/in")
	runCp(t, "-r", "..", "../../out")
	if got := content("../../out/f"); got != "x" {
		t.Errorf("out/f: %q", got)
	}
}
