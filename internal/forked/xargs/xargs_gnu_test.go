package xargs

import (
	"strings"
	"testing"
)

// runX calls Run with text on stdin and returns stdout, stderr and the status.
func runX(t *testing.T, text string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb strings.Builder
	code := Run(args, strings.NewReader(text), &out, &errb)
	return out.String(), errb.String(), code
}

// TestQuoteParsing: GNU's default mode keeps a quoted blank inside one item, so
// a file name with a space arrives as one argument.
func TestQuoteParsing(t *testing.T) {
	cases := []struct{ in, want string }{
		{"'a b'\nc\n", "a b\nc\n"},
		{`"a b" c`, "a b\nc\n"},
		{"a b\nc\n", "a\nb\nc\n"},
	}
	for _, c := range cases {
		got, errOut, code := runX(t, c.in, "-n1", "echo")
		if code != 0 || errOut != "" {
			t.Fatalf("%q: code %d, err %q", c.in, code, errOut)
		}
		if got != c.want {
			t.Fatalf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

// TestOptionsEndAtCommand: GNU treats everything after the command word as the
// command line, so -c must reach sh instead of failing as an xargs option.
func TestOptionsEndAtCommand(t *testing.T) {
	got, errOut, code := runX(t, "a\nb\n", "-n1", "sh", "-c", "echo $0")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, err %q", code, errOut)
	}
	if got != "a\nb\n" {
		t.Fatalf("got %q", got)
	}
}

// TestExitStatus: a failing child gives 123, the max 255 gives 124, as GNU.
func TestExitStatusLikeGNU(t *testing.T) {
	if _, _, code := runX(t, "a\n", "-n1", "sh", "-c", "exit 5"); code != 123 {
		t.Fatalf("exit 5: status %d, want 123", code)
	}
	if _, _, code := runX(t, "a\n", "-n1", "sh", "-c", "exit 255"); code != 124 {
		t.Fatalf("exit 255: status %d, want 124", code)
	}
}

// TestEndString: -E stops before the marker line.
func TestEndString(t *testing.T) {
	got, _, code := runX(t, "a\nSTOP\nb\n", "-E", "STOP", "-n1", "echo")
	if code != 0 || got != "a\n" {
		t.Fatalf("code %d, got %q", code, got)
	}
}

// TestMaxLines: -L1 gives one command per line, all words of the line together.
func TestMaxLines(t *testing.T) {
	got, _, code := runX(t, "a b\nc\n", "-L1", "echo", "zeile")
	if code != 0 || got != "zeile a b\nzeile c\n" {
		t.Fatalf("code %d, got %q", code, got)
	}
}

// TestLikeGNU holds answers of GNU xargs 4.10 that this xargs once got wrong.
func TestLikeGNU(t *testing.T) {
	long := strings.Repeat(strings.Repeat("x", 800)+"\n", 400)
	for _, c := range []struct {
		in   string
		args []string
		want string
		code int
	}{
		{"a b\nc\n", []string{"-d", `\n`, "printf", `[%s]`}, "[a b][c]", 0},
		{"a\x00b c\x00", []string{"-0", "-I{}", "echo", "<{}>"}, "<a>\n<b c>\n", 0},
		{"a\x00b\x00", []string{"-0n1", "echo"}, "a\nb\n", 0},
		{"a b", []string{"-rn1", "echo"}, "a\nb\n", 0},
		{"", []string{"-0r", "echo", "x"}, "", 0},
		{"  a b\n\n'c d'\n", []string{"-I{}", "echo", "<{}>"}, "<a b>\n<c d>\n", 0},
		{"don't\ncan't\n", []string{"echo"}, "", 1},
		{`"a\b"`, []string{"echo"}, "a\\b\n", 0},
		{"a \nb\n\nc\n", []string{"-L1", "echo"}, "a b\nc\n", 0},
		{"a b\nc\n", []string{"-l", "echo"}, "a b\nc\n", 0},
		{"a b", []string{"-e", "echo"}, "a b\n", 0},
		{"a b", []string{"-P0", "echo"}, "a b\n", 0},
		{"1 2 3 4 5 6 7 8 9", []string{"-s", "13", "echo"}, "1 2 3 4\n5 6 7 8\n9\n", 0},
		// A fatal status ends the run at once.
		{"1 2 3", []string{"-n1", "sh", "-c", "echo $0; exit 255"}, "1\n", 124},
		{"1 2", []string{"-n1", "sh", "-c", "echo $0; kill -9 $$"}, "1\n", 125},
		{"1", []string{"/etc/passwd"}, "", 126},
		{"1", []string{"no-such-command"}, "", 127},
		// 320 KB of names do not fit one GNU command line.
		{long, []string{"sh", "-c", "echo x"}, "x\nx\nx\n", 0},
	} {
		if got, errOut, code := runX(t, c.in, c.args...); got != c.want || code != c.code {
			t.Errorf("%q: got %q (%d), want %q (%d)\n%s", c.args, got, code, c.want, c.code, errOut)
		}
	}
}
