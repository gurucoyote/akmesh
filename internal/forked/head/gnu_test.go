package head

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

// TestZeroFromTheEnd: "-n -0" is everything but the last zero lines.
func TestZeroFromTheEnd(t *testing.T) {
	for _, args := range [][]string{{"-n", "-0"}, {"-c", "-0"}, {"-n", "-0", "-"}} {
		var out, errOut strings.Builder
		if code := Run(args, strings.NewReader("a\nb\n"), &out, &errOut); code != 0 || out.String() != "a\nb\n" {
			t.Errorf("head %q = %d, %q", args, code, out.String())
		}
	}
}

// TestRestOfStdinStays: "(head -1; sort) < file" works on the rest.
func TestRestOfStdinStays(t *testing.T) {
	cases := []struct{ arg, printed, rest string }{
		{"-n1", "a\n", "b\nc\n"}, {"-c3", "a\nb", "\nc\n"}, {"-n-1", "a\nb\n", "c\n"},
	}
	name := t.TempDir() + "/f"
	if err := os.WriteFile(name, []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		var out, errOut strings.Builder
		Run([]string{c.arg}, f, &out, &errOut)
		rest, _ := io.ReadAll(f)
		f.Close()
		if out.String() != c.printed || string(rest) != c.rest {
			t.Errorf("head %s = %q, left %q; want %q and %q", c.arg, out.String(), rest, c.printed, c.rest)
		}
	}
}

// TestDirectoryFails: a read error is an error.
func TestDirectoryFails(t *testing.T) {
	var out, errOut strings.Builder
	if code := Run([]string{t.TempDir()}, nil, &out, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run([]string{"-n", "1"}, strings.NewReader("a\n"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
