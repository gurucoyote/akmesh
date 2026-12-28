package rgcmd

import (
	"bytes"
	"os"
	"sort"
	"strings"
	"testing"
)

// TestLikeRipgrep holds answers of ripgrep 14.1.1 (output lines sorted).
func TestLikeRipgrep(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a", "foo bar foo\nFoo\n")
	write(t, dir, "d/b", "foo\nab\n")
	write(t, dir, "c", "a $foo\n")
	write(t, dir, "slow", strings.Repeat("a", 40)+"b\n")
	for _, c := range []struct {
		args string
		want string
		code int
	}{
		{"--count-matches foo a", "2\n", 0},
		{"-H Foo a", "a:Foo\n", 0},
		{"foo d/", "d/b:foo\n", 0},
		{"-SP Foo a", "Foo\n", 0},
		{`-SP \Soo d`, "d/b:foo\n", 0},
		{"-S FOO -i d", "d/b:foo\n", 0},
		{"-xP a|ab d", "d/b:ab\n", 0},
		{`-wP \$foo c`, "a $foo\n", 0},
		{"-m 0 foo .", "", 1},
		{"-d 0 foo .", "", 1},
		{`foo\nab .`, "", 2},
		{`-F foo\nab .`, "", 1},
		{"-P (a+)+$ slow", "", 2},
	} {
		out, errOut, code := runOurs(t, dir, strings.Fields(c.args))
		if out != c.want || code != c.code || (code == 2) != (errOut != "") {
			t.Errorf("rg %s: %q (%d %s), want %q (%d)", c.args, out, code, errOut, c.want, c.code)
		}
	}
}

// TestNoPathOnATerminal: without a PATH and without a stream on stdin the
// current directory is searched. It once found nothing, with exit 1.
func TestNoPathOnATerminal(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a", "foo\n")
	write(t, dir, "d/b", "foo\n")
	t.Chdir(dir)
	null, err := os.Open(os.DevNull) // a character device, like a terminal
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	var out, errOut bytes.Buffer
	code := Run([]string{"foo"}, null, &out, &errOut)
	lines := strings.Fields(out.String())
	sort.Strings(lines)
	if got := strings.ReplaceAll(strings.Join(lines, " "), "\\", "/"); got != "a:foo d/b:foo" || code != 0 {
		t.Errorf("%q (%d %s)", got, code, errOut.String())
	}
}
