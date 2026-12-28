package tools

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTreeFlags: -I takes alternatives, -s shows every size and -f the path.
// The first matched nothing, the other two were accepted and did nothing.
func TestTreeFlags(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"src", "node_modules", "dist"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "a"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-I", "node_modules|dist|std*", "."}, ".\n`-- src\n    `-- a\n\n1 directory, 1 file\n"},
		{[]string{"-f", "-I", "std*", "."}, ".\n|-- ./dist\n|-- ./node_modules\n`-- ./src\n    `-- ./src/a\n\n3 directories, 1 file\n"},
		{[]string{"-f", "-I", "[dn]*", "src"}, "src\n`-- src/a\n\n0 directories, 1 file\n"},
	} {
		if got, errOut, code := runFileCommand(t, dir, "", "tree", c.args...); got != c.want || code != 0 {
			t.Errorf("tree %q: %q (%d %s), want %q", c.args, got, code, errOut, c.want)
		}
	}
	got, _, _ := runFileCommand(t, dir, "", "tree", "-s", "src")
	if secondLineOf(got) != "`-- [3 B]  a" {
		t.Errorf("tree -s: %q", got)
	}
}
