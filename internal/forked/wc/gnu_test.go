package wc

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func runW(stdin string, args ...string) (string, int) {
	var out, errOut strings.Builder
	code := Run(args, strings.NewReader(stdin), &out, &errOut)
	return out.String(), code
}

// TestMatchesGNU: the values are the output of GNU wc 9.4.
func TestMatchesGNU(t *testing.T) {
	name := t.TempDir() + "/f"
	if err := os.WriteFile(name, []byte("a b\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		args []string
		want string
	}{
		// one number stands alone, or [ "$(wc -l < f)" = 2 ] fails
		{"aaaaaaaaaaaaaaa\nb\n", []string{"-l"}, "2\n"},
		{"x\n", []string{"-l", name, "-"}, "2 " + name + "\n1 -\n3 total\n"},
		{name + "\x00", []string{"-l", "--files0-from=-"}, "2 " + name + "\n"},
		{"x\n", []string{"--files0-from=" + os.DevNull}, ""},
	}
	for _, c := range cases {
		if got, code := runW(c.in, c.args...); code != 0 || got != c.want {
			t.Errorf("wc %q = %d, %q; want %q", c.args, code, got, c.want)
		}
	}
}

// TestReadErrorFails: a directory cannot be counted.
func TestReadErrorFails(t *testing.T) {
	for _, flag := range []string{"-l", "-w"} {
		if _, code := runW("", flag, t.TempDir()); code != 1 {
			t.Errorf("wc %s DIR: exit %d, want 1", flag, code)
		}
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run([]string{"-l"}, strings.NewReader("a\n"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
