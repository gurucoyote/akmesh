package ln

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run is the test helper: it runs Run in dir with the given args.
func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

func write(t *testing.T, name string) {
	t.Helper()
	if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBundledShortFlags is the reason for the fork: -sf, the spelling every man
// page uses, must set the link and replace an existing name (acmesh-kf91).
func TestBundledShortFlags(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "eins")
	write(t, "zwei")

	if code, _, errs := run(t, "-s", "eins", "verknuepfung"); code != 0 {
		t.Fatalf("-s: exit %d, stderr %q", code, errs)
	}
	// Without -f the existing link must not be replaced silently.
	if code, _, errs := run(t, "-s", "zwei", "verknuepfung"); code != 1 {
		t.Fatalf("-s on an existing name: exit %d, want 1 (stderr %q)", code, errs)
	}
	if code, _, errs := run(t, "-sf", "zwei", "verknuepfung"); code != 0 {
		t.Fatalf("-sf: exit %d, stderr %q", code, errs)
	}
	if got, err := os.Readlink("verknuepfung"); err != nil || got != "zwei" {
		t.Fatalf("-sf left the link at %q (%v), want zwei", got, err)
	}
}

// TestBundledVerbose: -sv is the same bundle with -v, and -v prints the pair the
// way GNU does, without quotes.
func TestBundledVerbose(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "ziel")
	code, out, errs := run(t, "-sv", "ziel", "verknuepfung")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	if want := "verknuepfung -> ziel\n"; out != want {
		t.Fatalf("verbose output %q, want %q", out, want)
	}
}

// TestTargetDirectory: -t puts every link into that directory.
func TestTargetDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "eins")
	if err := os.Mkdir("ablag", 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := run(t, "-st", "ablag", "eins"); code != 0 {
		t.Fatalf("-st: exit %d, stderr %q", code, errs)
	}
	if _, err := os.Lstat(filepath.Join("ablag", "eins")); err != nil {
		t.Fatalf("link in the target directory: %v", err)
	}
}

// TestRelative: -r writes a target relative to the link's own directory.
func TestRelative(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("a/b", 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, "a/ziel")
	if code, _, errs := run(t, "-sr", "a/ziel", "a/b/verknuepfung"); code != 0 {
		t.Fatalf("-sr: exit %d, stderr %q", code, errs)
	}
	got, err := os.Readlink("a/b/verknuepfung")
	if err != nil {
		t.Fatal(err)
	}
	if got != "../ziel" {
		t.Fatalf("relative target %q, want ../ziel", got)
	}
}

// TestRelativeNeedsSymlink: -r alone is refused before anything is created.
func TestRelativeNeedsSymlink(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "ziel")
	if code, _, errs := run(t, "-r", "ziel", "verknuepfung"); code != 1 {
		t.Fatalf("exit %d, want 1 (stderr %q)", code, errs)
	}
	if _, err := os.Lstat("verknuepfung"); err == nil {
		t.Fatal("a link was created without -s")
	}
}

// TestHelpAndErrors: the usage comes with the error, and --help is not an error.
func TestHelpAndErrors(t *testing.T) {
	if code, _, errs := run(t); code != 2 || !strings.Contains(errs, "missing file operand") {
		t.Fatalf("no operand: exit %d, stderr %q", code, errs)
	}
	if code, _, errs := run(t, "-x", "a", "b"); code != 2 || !strings.Contains(errs, "invalid option") {
		t.Fatalf("bad option: exit %d, stderr %q", code, errs)
	}
	if code, out, _ := run(t, "--help"); code != 0 || !strings.Contains(out, "usage: ln") {
		t.Fatalf("--help: exit %d, out %q", code, out)
	}
}

// TestHardLinkAndDangling: without -s os.Link is used, and -s must accept a
// target that does not exist yet.
func TestHardLinkAndDangling(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "ziel")
	if code, _, errs := run(t, "ziel", "fest"); code != 0 {
		t.Fatalf("hard link: exit %d, stderr %q", code, errs)
	}
	a, err := os.Stat("ziel")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Stat("fest")
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(a, b) {
		t.Fatal("hard link does not point at the same file")
	}
	if code, _, errs := run(t, "-s", "noch-nicht-da", "spaeter"); code != 0 {
		t.Fatalf("dangling symlink: exit %d, stderr %q", code, errs)
	}
	if got, err := os.Readlink("spaeter"); err != nil || got != "noch-nicht-da" {
		t.Fatalf("dangling link %q (%v)", got, err)
	}
}

// TestForceKeepsTheFileWhenLinkingFails: -f must not delete first and fail then.
func TestForceKeepsTheFileWhenLinkingFails(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "a")
	want, err := os.ReadFile("a")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("dir", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-f", "a", "a"},
		{"-sf", "a", "./a"},
		{"-f", "missing", "a"},
		{"-sfT", "a", "dir"},
	} {
		if code, _, _ := run(t, args...); code != 1 {
			t.Errorf("ln %q: exit %d, want 1", args, code)
		}
		if got, err := os.ReadFile("a"); err != nil || string(got) != string(want) {
			t.Fatalf("ln %q destroyed the file: %q %v", args, got, err)
		}
		if fi, err := os.Lstat("dir"); err != nil || !fi.IsDir() {
			t.Fatalf("ln %q replaced the directory", args)
		}
	}
	entries, _ := os.ReadDir(".")
	if len(entries) != 2 {
		t.Errorf("temporary names left: %v", entries)
	}
}

// TestNoDereferenceReplacesTheLink: "ln -sfn new current" is how a release is
// switched; without -n the link lands inside the old release.
func TestNoDereferenceReplacesTheLink(t *testing.T) {
	t.Chdir(t.TempDir())
	os.Mkdir("v1", 0o755)
	os.Mkdir("v2", 0o755)
	for _, args := range [][]string{{"-s", "v1", "current"}, {"-sfn", "v2", "current"}} {
		if code, _, errs := run(t, args...); code != 0 {
			t.Fatalf("ln %q: exit %d, %s", args, code, errs)
		}
	}
	if got, _ := os.Readlink("current"); got != "v2" {
		t.Errorf("current -> %q, want v2", got)
	}
	if code, _, _ := run(t, "-s", "v1", "v2", "current2"); code != 1 {
		t.Errorf("two targets for one name: exit %d, want 1", code)
	}
}

// TestRelativeThroughSymlink: ".." of a symlinked directory is the parent of the
// real one.
func TestRelativeThroughSymlink(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "a")
	os.MkdirAll("real/deep", 0o755)
	os.Symlink("real/deep", "short")
	if code, _, errs := run(t, "-sr", "a", "short/l"); code != 0 {
		t.Fatalf("exit %d, %s", code, errs)
	}
	if _, err := os.Stat("short/l"); err != nil {
		t.Errorf("the link is broken: %v", err)
	}
}
