//go:build unix

package setsid

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/creack/pty"
)

// TestCttyAndStatus: -c hands the terminal over, so /dev/tty opens in the new
// session, and a killed program is 128+n.
func TestCttyAndStatus(t *testing.T) {
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Skip(err)
	}
	defer ptmx.Close()
	defer tty.Close()
	errFile, err := os.Create(filepath.Join(t.TempDir(), "err"))
	if err != nil {
		t.Fatal(err)
	}
	defer errFile.Close()
	for script, want := range map[string]int{": </dev/tty || exit 9": 0, "kill -9 $$": 137} {
		if code := Run("setsid", []string{"-c", "sh", "-c", script}, tty, tty, errFile); code != want {
			t.Errorf("setsid -c sh -c %q: exit %d, want %d", script, code, want)
		}
	}
	if code := Run("setsid", []string{"sh", "-c", ": </dev/tty || exit 9"}, tty, tty, errFile); code == 0 {
		t.Error("without -c the new session has a terminal")
	}
}
