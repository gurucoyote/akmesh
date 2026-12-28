package bsdsum

import (
	"errors"
	"strings"
	"testing"
)

// TestStdinAndSysvBlocks: GNU sum 9.4 prints no name for a bare stdin, and -s
// counts blocks of 512 bytes.
func TestStdinAndSysvBlocks(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{{nil, "00000     1\n"}, {[]string{"-s"}, "0 2\n"}, {[]string{"-s", "-"}, "0 2 -\n"}} {
		var out, errOut strings.Builder
		if code := Run("sum", c.args, strings.NewReader(strings.Repeat("\x00", 600)), &out, &errOut); code != 0 || out.String() != c.want {
			t.Errorf("sum %q = %d, %q; want %q", c.args, code, out.String(), c.want)
		}
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run("sum", nil, strings.NewReader("a"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
