//go:build !windows

package useradd

import (
	"os"
	"path/filepath"
	"testing"
)

// TestHomeKeepsItsFiles: the skeleton belongs into a new home only; in one that
// is already there it overwrote the user's files.
func TestHomeKeepsItsFiles(t *testing.T) {
	fakeEtc(t)
	skel, old, fresh := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "new")
	for path, body := range map[string]string{skel + "/.rc": "skel", old + "/.rc": "mine"} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for home, want := range map[string]string{old: "mine", fresh: "skel"} {
		if err := makeHome(home, skel, os.Getuid(), os.Getgid()); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(home + "/.rc"); string(got) != want {
			t.Errorf("%s/.rc = %q, want %q", home, got, want)
		}
	}
}
