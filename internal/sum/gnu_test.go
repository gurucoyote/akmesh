package sum

import (
	"errors"
	"os"
	"strings"
	"testing"
)

const sumOfX = "11f6ad8ec52a2984abaafd7c3b516503785c2072" // sha1 of "x"

// TestCheckMatchesGNU: quiet hides only the good files, status everything, and
// a name keeps its last blank.
func TestCheckMatchesGNU(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, content := range map[string]string{"f": "x", "bad": "y", "blank ": "x"} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list := sumOfX + "  f\n" + sumOfX + "  bad\n"
	cases := []struct {
		list, flag, want string
		code             int
		warns            bool
	}{
		{list, "-c", "f: OK\nbad: FAILED\n", 1, true},
		{list, "--quiet", "bad: FAILED\n", 1, true},
		{list, "--status", "", 1, false},
		{sumOfX + "  blank \n", "-c", "blank : OK\n", 0, false},
		{"# note\n" + sumOfX + " *f\n", "-c", "f: OK\n", 0, false},
		{"zz  f\n", "-c", "", 1, true},
	}
	for _, c := range cases {
		out, errOut, code := runSum(t, "sha1", c.list, "-c", c.flag)
		if code != c.code || out != c.want || (errOut != "") != c.warns {
			t.Errorf("%s on %q = %d, %q, %q; want %d, %q", c.flag, c.list, code, out, errOut, c.code, c.want)
		}
	}
	// The other lists are checked even when one is missing.
	if err := os.WriteFile("list", []byte(sumOfX+"  f\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _, code := runSum(t, "sha1", "", "-c", "missing", "list"); code != 1 || out != "f: OK\n" {
		t.Errorf("missing list: %d, %q", code, out)
	}
}

// TestEscapedNames: a newline in a name must not start a second line.
func TestEscapedNames(t *testing.T) {
	t.Chdir(t.TempDir())
	const name = "a\nb\\c"
	if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
		t.Skip(err) // Windows
	}
	out, _, _ := runSum(t, "sha1", "", name)
	if want := `\` + sumOfX + `  a\nb\\c` + "\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if out, _, code := runSum(t, "sha1", out, "-c"); code != 0 || !strings.HasSuffix(out, ": OK\n") {
		t.Fatalf("-c = %d, %q", code, out)
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run("sha1", nil, strings.NewReader("a"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
