package diffpatch

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const change = "@@ -1 +1 @@\n-a\n+A\n"

// TestPatchStaysInside: names in a patch come from outside, so none of them may
// reach a file beyond the current directory.
func TestPatchStaysInside(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim")
	dir := filepath.Join(outside, "in")
	os.Mkdir(dir, 0o755)
	t.Chdir(dir)
	for link, to := range map[string]string{"out": outside, "file": victim} {
		if err := os.Symlink(to, link); err != nil {
			t.Skip(err)
		}
	}
	for _, name := range []string{"../victim", victim, "out/victim", "file", "x/../../victim"} {
		write(t, victim, "a\n")
		_, errOut, code := run(t, "--- "+name+"\n+++ "+name+"\n"+change, "patch", "-p0")
		if code != 1 || errOut == "" || read(victim) != "a\n" {
			t.Errorf("%s: exit %d, %q, file %q", name, code, errOut, read(victim))
		}
	}
	run(t, "--- /dev/null\n+++ ../new\n@@ -0,0 +1 @@\n+x\n", "patch", "-p0")
	run(t, "--- /dev/null\n+++ out/new\n@@ -0,0 +1 @@\n+x\n", "patch", "-p0")
	if _, err := os.Stat(filepath.Join(outside, "new")); err == nil {
		t.Error("a new file was written outside")
	}
}

// TestPatchCreatesAndDeletes: new files did not work at all, and a deletion went
// ahead whatever the file held.
func TestPatchCreatesAndDeletes(t *testing.T) {
	t.Chdir(t.TempDir())
	create := "--- /dev/null\n+++ b/d/n\n@@ -0,0 +1,2 @@\n+x\n+y\n"
	if _, errOut, code := run(t, create, "patch", "-p1"); code != 0 || read("d/n") != "x\ny\n" {
		t.Fatalf("create: exit %d, %s, %q", code, errOut, read("d/n"))
	}
	if _, _, code := run(t, create, "patch", "-p1"); code != 1 || read("d/n") != "x\ny\n" {
		t.Errorf("create twice: exit %d, %q", code, read("d/n"))
	}
	write(t, "d/n", "something else\n")
	if _, errOut, code := run(t, create, "patch", "-R", "-p1"); code != 1 || errOut == "" || read("d/n") != "something else\n" {
		t.Errorf("delete of another content: exit %d, %q", code, read("d/n"))
	}
	write(t, "d/n", "x\ny\n")
	if _, errOut, code := run(t, create, "patch", "-R", "-p1"); code != 0 {
		t.Errorf("delete: exit %d, %s", code, errOut)
	}
	if _, err := os.Stat("d/n"); err == nil {
		t.Error("d/n is still there")
	}
}

// TestPatchKeepsFilesApart: a git header without "---" lines and a removed line
// that looks like one moved the names against the files, and the hunks went into
// the wrong file.
func TestPatchKeepsFilesApart(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "empty", "")
	write(t, "k", "a\n")
	write(t, "sql", "-- x\nb\n")
	write(t, "last", "a\n")
	patch := "diff --git a/empty b/empty\ndeleted file mode 100644\nindex e69de29..0000000\n" +
		"diff --git a/k b/k\nindex 1111111..2222222 100644\n--- a/k\n+++ b/k\n" + change +
		"--- a/sql\n+++ b/sql\n@@ -1,2 +1,2 @@\n--- x\n+++ y\n b\n" +
		"--- a/last\n+++ b/last\n" + change
	if _, errOut, code := run(t, patch, "patch", "-p1"); code != 0 {
		t.Fatalf("exit %d, %s", code, errOut)
	}
	for name, want := range map[string]string{"k": "A\n", "sql": "++ y\nb\n", "last": "A\n"} {
		if got := read(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if _, err := os.Stat("empty"); err == nil {
		t.Error("the empty file is still there")
	}
}

// TestPatchChoosesTheFile: f.orig is the copy, f the file to change, and an
// explicit -p0 never falls back to a file of the same name somewhere else.
func TestPatchChoosesTheFile(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "f", "a\n")
	write(t, "f.orig", "a\n")
	run(t, "--- f.orig\n+++ f\n"+change, "patch")
	if read("f") != "A\n" || read("f.orig") != "a\n" {
		t.Errorf("f %q, f.orig %q", read("f"), read("f.orig"))
	}
	write(t, "f", "a\n")
	if _, _, code := run(t, "--- d/f\n+++ d/f\n"+change, "patch", "-p0"); code != 1 || read("f") != "a\n" {
		t.Errorf("-p0: exit %d, f %q", code, read("f"))
	}
	if _, errOut, code := run(t, "--- a/f\n+++ b/f\n"+change, "patch"); code != 0 || read("f") != "A\n" {
		t.Errorf("no -p: exit %d, %s, f %q", code, errOut, read("f"))
	}
}

// TestPatchWithoutContext: "-2,0" means behind line 2.
func TestPatchWithoutContext(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "f", "1\n2\n3\n")
	patch := "--- f\n+++ f\n@@ -2,0 +3 @@\n+new\n"
	if _, errOut, code := run(t, patch, "patch"); code != 0 || read("f") != "1\n2\nnew\n3\n" {
		t.Errorf("exit %d, %s, %q", code, errOut, read("f"))
	}
	if run(t, patch, "patch", "-R"); read("f") != "1\n2\n3\n" {
		t.Errorf("-R: %q", read("f"))
	}
}

// TestPatchGitRenameAndMode: both were dropped without a word where the patch
// also had hunks.
func TestPatchGitRenameAndMode(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "f", "a\n")
	patch := "diff --git a/f b/d/g\nold mode 100644\nnew mode 100755\nsimilarity index 50%\nrename from f\nrename to d/g\n--- a/f\n+++ b/d/g\n" + change
	if _, errOut, code := run(t, patch, "patch", "-p1"); code != 0 || read("d/g") != "A\n" {
		t.Fatalf("exit %d, %s, %q", code, errOut, read("d/g"))
	}
	if _, err := os.Stat("f"); err == nil {
		t.Error("f is still there")
	}
	if fi, _ := os.Stat("d/g"); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("mode %v", fi.Mode())
	}
	if _, errOut, code := run(t, patch, "patch", "-R", "-p1"); code != 0 || read("f") != "a\n" {
		t.Errorf("-R: exit %d, %s, %q", code, errOut, read("f"))
	}
	link := "diff --git a/l b/l\nnew file mode 120000\n--- /dev/null\n+++ b/l\n@@ -0,0 +1 @@\n+x\n"
	if _, errOut, code := run(t, link, "patch", "-p1"); code != 1 || errOut == "" {
		t.Errorf("symlink: exit %d, %q", code, errOut)
	}
}
