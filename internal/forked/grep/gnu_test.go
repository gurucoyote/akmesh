package grep

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMatchesGNU: the values are the output of GNU grep 3.11 in C.UTF-8.
func TestMatchesGNU(t *testing.T) {
	const abc = "alpha\nbeta\ngamma\n"
	cases := []struct {
		args     []string
		in, want string
	}{
		// -E is a flag of its own and takes no value
		{[]string{"-E", "-i", "ALPHA"}, abc, "alpha\n"},
		{[]string{"-En", "b|z"}, abc, "2:beta\n"},
		// a newline separates patterns
		{[]string{"alpha\nbeta"}, abc, "alpha\nbeta\n"},
		{[]string{"-F", "alpha\nbeta"}, abc, "alpha\nbeta\n"},
		{[]string{"-Fx", "bet"}, abc, ""},
		// -w wants no word character around, which is not the same as \b
		{[]string{"-w", "@foo"}, "a @foo\na@foob\n", "a @foo\n"},
		{[]string{"-wF", "$foo"}, "x $foo\n", "x $foo\n"},
		{[]string{"-w", "gr"}, "gr\u00fc\u00dfe\nx gr\n", "x gr\n"},
		{[]string{"-ow", "foo"}, "foo foo foobar foo\n", "foo\nfoo\nfoo\n"},
		// -o prints the longest match and no empty one
		{[]string{"-oE", "fo|foo"}, "foo\n", "foo\n"},
		{[]string{"-oE", "x*"}, "axxb\n", "xx\n"},
		{[]string{"-oP", "^a"}, "aaa\n", "a\n"},
		{[]string{"-oP", "(?<=b)a"}, "aba\n", "a\n"},
		// brackets, anchors and intervals
		{[]string{`[\.]`}, "a\\b\na.b\nab\n", "a\\b\na.b\n"},
		{[]string{"a^b"}, "a^b\n", "a^b\n"},
		{[]string{"a$b"}, "a$b\n", "a$b\n"},
		{[]string{`\(*a\)`}, "*a\na\n", "*a\n"},
		{[]string{"-E", "^a{,2}$"}, "aa\naaa\n", "aa\n"},
		{[]string{"-E", `\<b`}, "ab\nb\n", "b\n"},
		{[]string{"-o", `\w*`}, "gr\u00fc\u00dfe 1\n", "gr\u00fc\u00dfe\n1\n"},
		{[]string{"-o", "[[:alpha:]]*"}, "gr\u00fc\u00dfe 1\n", "gr\u00fc\u00dfe\n"},
		// -m keeps the context after the last match
		{[]string{"-m1", "-A1", "a"}, abc, "alpha\nbeta\n"},
		{[]string{"-m0", "a"}, abc, ""},
		{[]string{"-lc", "a"}, abc, "(standard input)\n"},
	}
	for _, c := range cases {
		out, errOut, code := runGrep(t, c.args, c.in)
		wantCode := 0
		if c.want == "" {
			wantCode = 1
		}
		if code != wantCode || out != c.want {
			t.Errorf("grep %q = %d, %q, %s; want %q", c.args, code, out, errOut, c.want)
		}
	}
}

// TestLongLine: a line above the old limit of 8 MB was an error.
func TestLongLine(t *testing.T) {
	line := strings.Repeat("x", 9<<20) + "end\n"
	if out, _, code := runGrep(t, []string{"-c", "end"}, line); code != 0 || out != "1\n" {
		t.Fatalf("exit %d, %q", code, out)
	}
}

// TestFilesAndStatus: several operands, a missing one, "-", -s, -q, -L, -Z and -r.
func TestFilesAndStatus(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, content := range map[string]string{"a": "x\ny\n", "b": "z\nx\n", "d/c": "x\n"} {
		os.MkdirAll(filepath.Dir(name), 0o755)
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		args    []string
		want    string
		code    int
		message bool
	}{
		{[]string{"x", "missing", "a"}, "a:x\n", 2, true},
		{[]string{"-s", "x", "missing", "a"}, "a:x\n", 2, false},
		{[]string{"-q", "x", "missing", "a"}, "", 0, true},
		{[]string{"-c", "x", "-", "a"}, "(standard input):1\na:1\n", 0, false},
		{[]string{"-A1", "x", "a", "b"}, "a:x\na-y\n--\nb:x\n", 0, false},
		{[]string{"-L", "nothing", "a"}, "a\n", 1, false},
		{[]string{"-lZ", "x", "a", "b"}, "a\x00b\x00", 0, false},
		{[]string{"-r", "y", "a"}, "y\n", 0, false},
		{[]string{"-r", "x"}, "a:x\nb:x\nd/c:x\n", 0, false},
	}
	for _, c := range cases {
		out, errOut, code := runGrep(t, c.args, "x\n")
		if code != c.code || out != c.want || (errOut != "") != c.message {
			t.Errorf("grep %q = %d, %q, %q; want %d, %q", c.args, code, out, errOut, c.code, c.want)
		}
	}
}

// TestPipeAsFile: "grep x <(cmd)" gets a file that cannot be read twice.
func TestPipeAsFile(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	w.WriteString("needle\n")
	w.Close()
	name := fmt.Sprintf("/dev/fd/%d", r.Fd())
	if _, err := os.Stat(name); err != nil {
		t.Skip("no /dev/fd here")
	}
	if out, errOut, code := runGrep(t, []string{"needle", name}, ""); code != 0 || out != "needle\n" {
		t.Fatalf("exit %d, %q, %q", code, out, errOut)
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run([]string{"a"}, strings.NewReader("a\n"), fullDisk{}, &errOut); code != 2 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
