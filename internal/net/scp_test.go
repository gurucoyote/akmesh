package net

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func receive(t *testing.T, script, remote, local string, recursive, preserve bool) (bool, error) {
	t.Helper()
	return receiveTree(bufio.NewReader(strings.NewReader(script)), newScpAckFromWriter(io.Discard), remote, local, recursive, preserve, os.Stderr)
}

// TestScpServerCannotChooseTheFile: every name here was written where the server
// said, up to ~/.bashrc and outside the target directory.
func TestScpServerCannotChooseTheFile(t *testing.T) {
	for _, c := range []struct {
		script    string
		recursive bool
	}{
		{"C0644 1 ../evil\nx\x00", false},
		{"C0644 1 .bashrc\nx\x00", false},
		{"D0755 0 wanted\nC0644 1 evil\nx\x00E\n", false},
		{"D0755 0 ..\nC0644 1 evil\nx\x00E\n", true},
		{"D0755 0 wanted\nD0755 0 ..\nD0755 0 ..\nC0644 1 evil\nx\x00E\nE\nE\n", true},
		{"D0755 0 wanted\nC0644 1 ../../evil\nx\x00E\n", true},
	} {
		root := t.TempDir()
		dir := filepath.Join(root, "in")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := receive(t, c.script, "/srv/wanted", dir, c.recursive, false); err == nil {
			t.Errorf("%q was accepted", c.script)
		}
		filepath.WalkDir(root, func(p string, d os.DirEntry, _ error) error {
			if !d.IsDir() {
				t.Errorf("%q wrote %s", c.script, p)
			}
			return nil
		})
	}
}

// TestScpReceivesATree: blanks in names, a read-only directory, times that hold
// after the directory was filled, a file the server cannot read, and a target
// that does not exist yet and takes the name of the directory.
func TestScpReceivesATree(t *testing.T) {
	target := filepath.Join(t.TempDir(), "new")
	complete, err := receive(t, "T1000 0 1000 0\nD0555 0 my dir\nC0600 3 a b.txt\nabc\x00\x01scp: secret: Permission denied\nC0644 1 z\nz\x00E\n",
		"/srv/my dir", target, true, true)
	if err != nil || complete {
		t.Fatalf("complete %v, error %v", complete, err)
	}
	t.Cleanup(func() { os.Chmod(target, 0o755) })
	for name, want := range map[string]string{"a b.txt": "abc", "z": "z"} {
		if got, _ := os.ReadFile(filepath.Join(target, name)); string(got) != want {
			t.Errorf("%s holds %q", name, got)
		}
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(time.Unix(1000, 0)) {
		t.Errorf("directory time %v", info.ModTime())
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o555 {
		t.Errorf("directory mode %v", info.Mode())
	}
	if _, err := receive(t, "C0644 5 f\nab", "f", filepath.Join(t.TempDir(), "f"), false, false); err == nil {
		t.Error("a cut transfer was a success")
	}
}

// TestScpSendsWhatALinkPointsTo: the link's own length cut the content.
func TestScpSendsWhatALinkPointsTo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("0123456789", 50)
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink("gone", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	skipped, err := sendTree(&out, newScpAck(strings.NewReader(strings.Repeat("\x00", 20))), dir, false, os.Stderr)
	if err != nil || !skipped {
		t.Errorf("skipped %v, error %v", skipped, err)
	}
	if want := "C0644 500 link\n" + long; !strings.Contains(out.String(), want) {
		t.Errorf("sent %q", out.String())
	}
}
