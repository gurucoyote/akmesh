package hexdump

import (
	"errors"
	"strings"
	"testing"
)

// TestLimitInBothFormats: -n counts in both formats, and 0 is a limit too.
func TestLimitInBothFormats(t *testing.T) {
	for _, c := range []struct {
		args  []string
		lines int
	}{{[]string{"-n", "16"}, 1}, {[]string{"-n", "0"}, 0}, {[]string{"-C", "-n", "0"}, 0}, {[]string{"-C", "-n", "16"}, 2}} {
		var out, errOut strings.Builder
		if code := Run(c.args, strings.NewReader(strings.Repeat("x", 100)), &out, &errOut); code != 0 || strings.Count(out.String(), "\n") != c.lines {
			t.Errorf("hexdump %q = %d, %q", c.args, code, out.String())
		}
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run([]string{"-C"}, strings.NewReader("a\n"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
