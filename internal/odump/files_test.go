package odump

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// TestAllFilesAreOneStream: only the first file used to be dumped.
func TestAllFilesAreOneStream(t *testing.T) {
	t.Chdir(t.TempDir())
	os.WriteFile("a", []byte("ab"), 0o600)
	os.WriteFile("b", []byte("cd"), 0o600)
	var out, errOut strings.Builder
	if code := Run("od", []string{"-An", "-tx1", "a", "missing", "b"}, nil, &out, &errOut); code != 1 || out.String() != " 61 62 63 64\n" {
		t.Errorf("exit %d, %q", code, out.String())
	}
}

// TestNamesAndRefusals: -ta uses the ASCII names without the high bit; -w0 used
// to loop forever, a skip past the end was silent.
func TestNamesAndRefusals(t *testing.T) {
	var out, errOut strings.Builder
	if code := Run("od", []string{"-An", "-ta"}, strings.NewReader("\x01\x80\x8aA"), &out, &errOut); code != 0 || out.String() != " soh nul  nl   A\n" {
		t.Errorf("-ta = %d, %q", code, out.String())
	}
	for _, args := range [][]string{{"-w0"}, {"-w3", "-tx2"}, {"-j9"}} {
		if code := Run("od", args, strings.NewReader("abc"), &out, &errOut); code != 1 {
			t.Errorf("od %q: exit %d, want 1", args, code)
		}
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run("od", nil, strings.NewReader("a"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
