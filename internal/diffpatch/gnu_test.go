package diffpatch

import (
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// run calls one command in the current directory.
func run(t *testing.T, stdin, name string, args ...string) (string, string, int) {
	t.Helper()
	dir := t.TempDir()
	open := func(name, text string) *os.File {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	in, out, errOut := open("in", stdin), open("out", ""), open("err", "")
	code := Run(name, args, in, out, errOut)
	return read(out.Name()), read(errOut.Name()), code
}

func read(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "(" + err.Error() + ")"
	}
	return string(data)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestDiffLikeGNU holds the answers of GNU diff 3.10.
func TestDiffLikeGNU(t *testing.T) {
	for _, c := range []struct {
		name, a, b string
		args       []string
		want       string
	}{
		{"final newline", "a\nb", "a\nb\n", nil, "2c2\n< b\n\\ No newline at end of file\n---\n> b\n"},
		{"final newline, -w", "a\nb", "a\nb\n", []string{"-w"}, ""},
		{"final CR", "a\r\n", "a\n", nil, "1c1\n< a\r\n---\n> a\n"},
		{"binary", "a\x00b", "a\x00c", nil, "Binary files x and y differ\n"},
		{"new file", "", "a\nb\n", []string{"-u", "-L", "x", "-L", "y"}, "--- x\n+++ y\n@@ -0,0 +1,2 @@\n+a\n+b\n"},
		{"leading blank, -b", " a\n", "a\n", []string{"-b"}, "1c1\n<  a\n---\n> a\n"},
		{"amount of blanks, -b", "a  b \n", "a b\n", []string{"-b"}, ""},
		{"six lines between", "1\n2\n3\n4\n5\n6\n7\n8\n", "x\n2\n3\n4\n5\n6\n7\ny\n", []string{"-u", "-L", "x", "-L", "y"},
			"--- x\n+++ y\n@@ -1,8 +1,8 @@\n-1\n+x\n 2\n 3\n 4\n 5\n 6\n 7\n-8\n+y\n"},
	} {
		t.Chdir(t.TempDir())
		write(t, "x", c.a)
		write(t, "y", c.b)
		got, errOut, code := run(t, "", "diff", append(c.args, "x", "y")...)
		if got != c.want || code != min(len(c.want), 1) {
			t.Errorf("%s: %q (%d %s), want %q", c.name, got, code, errOut, c.want)
		}
	}
}

// TestDiffTrees: every pair has its name in front, -N works for whole
// directories, and without -r nothing is walked.
func TestDiffTrees(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "p/f", "1\n")
	write(t, "q/f", "2\n")
	write(t, "p/s/x", "3\n")
	write(t, "p/k", "4\n")
	write(t, "q/k/z", "")
	f := " p/f q/f\n1c1\n< 1\n---\n> 2\n"
	k := "File p/k is a regular file while file q/k is a directory\n"
	for _, c := range []struct{ flag, want string }{
		{"-r", "diff -r" + f + k + "Only in p: s\n"},
		{"-rN", "diff -rN" + f + k + "diff -rN p/s/x q/s/x\n1d0\n< 3\n"},
		{"-N", "diff -N" + f + k + "Common subdirectories: p/s and q/s\n"},
	} {
		if got, errOut, code := run(t, "", "diff", c.flag, "p", "q"); got != c.want || code != 1 {
			t.Errorf("diff %s: %q (%d %s), want %q", c.flag, got, code, errOut, c.want)
		}
	}
	if got, _, code := run(t, "2\n", "diff", "-", "q/f"); got != "" || code != 0 {
		t.Errorf("stdin: %q %d", got, code)
	}
	if got, _, code := run(t, "", "diff", "p/f", "q"); got != f[len(" p/f q/f\n"):] || code != 1 {
		t.Errorf("file and directory: %q %d", got, code)
	}
	if _, errOut, code := run(t, "", "diff", "-N", "no", "nope"); code != 2 || errOut == "" {
		t.Errorf("two missing files: %d", code)
	}
}

// TestDiffIsMinimal compares the number of kept lines with the plain table.
func TestDiffIsMinimal(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for range 500 {
		a := randomLines(rng, []string{"a", "b", "c"})
		b := randomLines(rng, []string{"a", "b", "c"})
		best := make([][]int, len(a)+1)
		for i := range best {
			best[i] = make([]int, len(b)+1)
		}
		for i := range a {
			for j := range b {
				best[i+1][j+1] = max(best[i][j+1], best[i+1][j])
				if a[i] == b[j] {
					best[i+1][j+1] = best[i][j] + 1
				}
			}
		}
		kept := 0
		for _, op := range diffLines(a, b, diffOptions{}) {
			if op.kind == opEqual {
				kept++
			}
		}
		if kept != best[len(a)][len(b)] {
			t.Fatalf("%q %q: kept %d, best %d", a, b, kept, best[len(a)][len(b)])
		}
	}
}

// TestDiffLargeFiles: these once ended with "too large" and exit 1, which reads
// as "they differ" to a script and shows nothing.
func TestDiffLargeFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	var a, b strings.Builder
	for i := range 60000 {
		line := strconv.Itoa(i) + "\n"
		a.WriteString(line)
		if i%20000 == 5 {
			line = "changed\n"
		}
		b.WriteString(line)
	}
	write(t, "x", a.String())
	write(t, "y", b.String())
	got, errOut, code := run(t, "", "diff", "x", "y")
	if code != 1 || strings.Count(got, "\n") != 12 {
		t.Errorf("exit %d, %s, %d lines", code, errOut, strings.Count(got, "\n"))
	}
	write(t, "y", strings.Repeat("other\n", 20000)) // past maxEdits
	if got, _, code := run(t, "", "diff", "x", "y"); code != 1 || !strings.HasPrefix(got, "1,60000c1,20000\n") {
		t.Errorf("exit %d, %.30q", code, got)
	}
}
