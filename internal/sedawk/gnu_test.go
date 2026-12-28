package sedawk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSedMatchesGNU: every expected value is the output of GNU sed 4.9.
func TestSedMatchesGNU(t *testing.T) {
	const abc = "alpha\nbeta\ngamma\n"
	cases := []struct {
		args     string // separated by "¦"
		in, want string
	}{
		// ranges whose end lies at or before the start cover one line
		{"2,2d", abc, "alpha\ngamma\n"},
		{"3,1d", abc, "alpha\nbeta\n"},
		{"/beta/,1d", abc, "alpha\ngamma\n"},
		{"-n¦0,/a/p", abc, "alpha\n"},
		{"n;2,3d", abc, "alpha\ngamma\n"},
		// bytes the script does not touch stay as they are
		{"s/b/B/", "a\r\nb\r\n", "a\r\nB\r\n"},
		{"s/b/B/", "a\nb", "a\nB"},
		{"p", "a", "a\na"},
		{"$a x", "a", "a\nx\n"},
		// N without a next line prints and ends
		{"N;s/\\n/+/;s/$/!/", abc, "alpha+beta!\ngamma\n"},
		{"-n¦$!N;l", "a\nb\n", "a\\nb$\n"},
		{"q;s/a/X/", abc, "alpha\n"},
		{"-n¦l", "\xc3\xbc\n", "\\303\\274$\n"},
		// replacement
		{`s/a/\\&/g`, "aba\n", "\\ab\\a\n"},
		{`s/\(.\)\(.*\)/\u\1\U\2\E-\x41/`, "abc\n", "ABC-A\n"},
		{`s/a/${HOME} $5 $/`, "a\n", "${HOME} $5 $\n"},
		// patterns
		{`s/[\.]/X/g`, "a.b\\c\n", "aXbXc\n"},
		{`s/[/]/X/`, "a/b\n", "aXb\n"},
		{`s|a\|b|X|`, "a|b\n", "X\n"},
		{`s/\\/\//`, "a\\b\n", "a/b\n"},
		{`s/*/X/`, "a*b\n", "aXb\n"},
		{`s/a^b$c/X/`, "a^b$c\n", "X\n"},
		{`-E¦s/\<b/X/`, "ab b\n", "ab X\n"},
		{`/beta/s//X/`, abc, "alpha\nX\ngamma\n"},
		// text and other commands
		{"1a foo", "a\nb\n", "a\nfoo\nb\n"},
		{`1i\  foo\tbar`, "a\n", "  foo\tbar\na\n"},
		{`y/ab\n/bax/`, "ab\n", "ba\n"},
		{"{p;d}", "a\n", "a\n"},
		{"/a/{s/a/Q/}", "a\n", "Q\n"},
		{"r /nonexistent/file", "a\n", "a\n"},
		{"--¦s/a/b/", "a\n", "b\n"},
		{"-ne¦1p", abc, "alpha\n"},
	}
	for _, c := range cases {
		got, code := runSedText(t, c.in, strings.Split(c.args, "¦")...)
		if code != 0 || got != c.want {
			t.Errorf("sed %s on %q = %d, %q; want %q", c.args, c.in, code, got, c.want)
		}
	}
	for _, script := range []string{"0p", "0,3p", "//d", `s/a/\1/`} {
		if out, code := runSedText(t, "a\n", script); code == 0 {
			t.Errorf("sed %q succeeded with %q, want an error", script, out)
		}
	}
}

// TestSedParseErrorDoesNotHang: the lexer used to block on a full channel when
// the parser gave up early in a long script.
func TestSedParseErrorDoesNotHang(t *testing.T) {
	if _, code := runSedText(t, "a\n", "}\n"+strings.Repeat("p\n", 1000)); code == 0 {
		t.Fatal("a stray } was accepted")
	}
}

func writeFiles(t *testing.T, contents ...string) []string {
	t.Helper()
	dir := t.TempDir()
	var names []string
	for i, c := range contents {
		name := filepath.Join(dir, string(rune('a'+i)))
		if err := os.WriteFile(name, []byte(c), 0o640); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

func wantFile(t *testing.T, name, want string) {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil || string(got) != want {
		t.Errorf("%s = %q, %v; want %q", filepath.Base(name), got, err, want)
	}
}

// TestSedFilesAreOneStream: line numbers and "$" run over all files.
func TestSedFilesAreOneStream(t *testing.T) {
	f := writeFiles(t, "1\n2", "3\n4\n")
	if got, code := runSedText(t, "", "-n", "1p;3p;$p", f[0], f[1]); code != 0 || got != "1\n3\n4\n" {
		t.Errorf("got %d, %q", code, got)
	}
	if got, code := runSedText(t, "", "p;d", f[0], f[0]+"-missing", f[1]); code != 2 || got != "1\n2\n3\n4\n" {
		t.Errorf("with a missing file: %d, %q", code, got)
	}
}

// TestSedInPlaceKeepsData: the cases in which -i used to lose content.
func TestSedInPlaceKeepsData(t *testing.T) {
	f := writeFiles(t, "a\nb\n", "c\nd\n")
	// An open range of the first file must not go on in the second.
	if _, code := runSedText(t, "", "-i", "/b/,/zzz/d", f[0], f[1]); code != 0 {
		t.Fatalf("exit %d", code)
	}
	wantFile(t, f[0], "a\n")
	wantFile(t, f[1], "c\nd\n")

	// -in is -i with the suffix "n", not -i -n.
	if _, code := runSedText(t, "", "-in", "s/c/C/", f[1]); code != 0 {
		t.Fatalf("exit %d", code)
	}
	wantFile(t, f[1], "C\nd\n")
	wantFile(t, f[1]+"n", "c\nd\n")

	if _, code := runSedText(t, "", "-i.bak", "s/a/A/", f[0]); code != 0 {
		t.Fatalf("exit %d", code)
	}
	wantFile(t, f[0], "A\n")
	wantFile(t, f[0]+".bak", "a\n")

	entries, _ := os.ReadDir(filepath.Dir(f[0]))
	if len(entries) != 4 {
		t.Errorf("leftover files: %v", entries)
	}
}

// TestSedWriteFileStartsEmpty: "w" empties its file once, then appends.
func TestSedWriteFileStartsEmpty(t *testing.T) {
	f := writeFiles(t, "old\n")
	if _, code := runSedText(t, "a\nb\n", "w "+f[0]); code != 0 {
		t.Fatalf("exit %d", code)
	}
	wantFile(t, f[0], "a\nb\n")
}

// TestAwkFailuresAndOptions: a run time error ended with status 0, -v kept its
// escapes, and "--" was refused.
func TestAwkFailuresAndOptions(t *testing.T) {
	for _, args := range [][]string{
		{"{print}", filepath.Join(t.TempDir(), "missing")},
		{"BEGIN{print 1/0}"},
	} {
		if _, errText, code := runHere(t, "awk", args, ""); code != 2 || errText == "" {
			t.Errorf("awk %q: exit %d, %q; want 2 and a message", args, code, errText)
		}
	}
	if out, _, code := runHere(t, "awk", []string{"-v", `x=a\tb`, "--", "BEGIN{print x; exit 3}"}, ""); code != 3 || out != "a\tb\n" {
		t.Errorf("-v and --: exit %d, %q", code, out)
	}
}
