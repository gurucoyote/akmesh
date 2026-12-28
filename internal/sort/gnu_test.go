package sortcmd

import (
	"os"
	"path/filepath"
	"testing"
)

// runFiles runs sort with real files and returns stdout.
func runFiles(t *testing.T, stdin string, args ...string) (string, int) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.WriteFile(in, []byte(stdin), 0o600); err != nil {
		t.Fatal(err)
	}
	inFile, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer inFile.Close()
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	code := Run(args, inFile, out, os.Stderr)
	data, _ := os.ReadFile(out.Name())
	return string(data), code
}

// TestFiles0ReadsOnlyTheList: stdin used to be sorted in as well, so the
// command waited for input that nobody wanted to give.
func TestFiles0ReadsOnlyTheList(t *testing.T) {
	name := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(name, []byte("b\na\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	list := name + ".list"
	if err := os.WriteFile(list, []byte(name+"\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runFiles(t, "stdin\n", "--files0-from="+list); code != 0 || out != "a\nb\n" {
		t.Errorf("%d, %q", code, out)
	}
	if out, code := runFiles(t, name+"\x00", "--files0-from=-"); code != 0 || out != "a\nb\n" {
		t.Errorf("list from stdin: %d, %q", code, out)
	}
	if _, code := runFiles(t, "", "--files0-from=-"); code != 2 {
		t.Errorf("empty list: exit %d", code)
	}
}

// TestVersionAndGeneralOrder: the order is GNU sort's (9.4).
func TestVersionAndGeneralOrder(t *testing.T) {
	const names = ".\n..\n.x\na~\na\na.tar.gz\na.txt\na-1.txt\nb\n"
	if out, _ := runFiles(t, "b\na-1.txt\na.txt\n.x\na~\n..\na.tar.gz\n.\na\n", "-V"); out != names {
		t.Errorf("-V = %q, want %q", out, names)
	}
	if out, _ := runFiles(t, "1e400\n5\n-1e400\nx\n", "-g"); out != "x\n-1e400\n5\n1e400\n" {
		t.Errorf("-g = %q", out)
	}
	if out, code := runFiles(t, "b\na\n", "-S", "1M"); code != 0 || out != "a\nb\n" {
		t.Errorf("-S = %d, %q", code, out)
	}
}
