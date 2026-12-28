//go:build !windows

package find

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLikeGNU holds answers of GNU find 4.10 that this find once got wrong.
func TestLikeGNU(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"a/b/c", ".git/obj", "loop"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"a/f.txt", "a/b/g.c", "a/b/c/h.h", ".git/obj/o"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(dir, "a/b/g.c"), 0o755|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"a/lnk": "f.txt", "loop/up": ".."} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	for _, c := range []struct {
		args string
		want string
		code int
	}{
		// -exec is false when its command fails; what follows must not run.
		{"a -name f.txt -exec false ; -print", "", 0},
		{"a -name f.txt -exec false {} +", "", 1},
		// Two "+" actions keep their own files.
		{"a -name f.txt -exec echo A {} + -o -name g.c -exec echo B {} +", "A a/f.txt|B a/b/g.c", 0},
		// Switches of the command are not switches of find.
		{"a -name f.txt -exec echo -H -L -depth {} ;", "-H -L -depth a/f.txt", 0},
		{"a -name f.txt -exec echo 1 + 2 ;", "1 + 2", 0},
		{". -maxdepth 1 -a -name a", "./a", 0},
		// "*" crosses a slash, [!...] negates.
		{". -type f -not -path ./.git/* -not -path ./a/*", "", 0},
		{"a -type f -name [!f]*", "a/b/c/h.h|a/b/g.c", 0},
		{`a -regex .*\.\(c\|h\)`, "a/b/c/h.h|a/b/g.c", 0},
		{"a -regex a/b", "a/b", 0},
		// The spelling of the start path stays, its base name is what -name sees.
		{"./a -name g.c", "./a/b/g.c", 0},
		{"a/ -name g.c", "a/b/g.c", 0},
		{"a/f.txt -name f.txt", "a/f.txt", 0},
		{"a -perm -4000", "a/b/g.c", 0},
		{"a -perm -u+s", "a/b/g.c", 0},
		{"a -perm 755 -type f", "", 0},
		{`./a -name g.c -printf %m,%M,%d,%h\n`, "4755,-rwsr-xr-x,2,./a/b", 0},
		{"-L loop -maxdepth 9 -name loop", "loop", 1},
		{"-L a -name lnk -type f", "a/lnk", 0},
	} {
		var out, errOut strings.Builder
		code := Run(strings.Fields(c.args), strings.NewReader(""), &out, &errOut)
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		slices.Sort(lines)
		if got := strings.Join(lines, "|"); got != c.want || code != c.code {
			t.Errorf("find %s:\ngot  %q (%d)\nwant %q (%d)\n%s", c.args, got, code, c.want, c.code, errOut.String())
		}
	}
	if _, errOut, code := runFind(t, []string{".", "-delete"}, dir); code != 0 {
		t.Errorf("find . -delete: exit %d, %s", code, errOut)
	}
}
