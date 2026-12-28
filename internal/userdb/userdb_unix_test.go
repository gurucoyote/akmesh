//go:build unix

package userdb

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestReplaceKeepsModeAndGroup: shadow is root:shadow 0640; a rewrite that falls
// back to the caller's group locks out what reads it through that group.
func TestReplaceKeepsModeAndGroup(t *testing.T) {
	groups, _ := os.Getgroups()
	gid := -1
	for _, g := range groups {
		if g != os.Getgid() {
			gid = g
		}
	}
	if os.Getuid() == 0 {
		gid = 42
	}
	if gid < 0 {
		t.Skip("the caller has no second group")
	}
	path := filepath.Join(t.TempDir(), "shadow")
	if err := os.WriteFile(path, []byte("a:!:\nb:!:\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(path, -1, gid); err != nil {
		t.Skip(err)
	}
	if ok, err := RemoveLine(path, "a"); !ok || err != nil {
		t.Fatalf("RemoveLine: %v %v", ok, err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := int(st.Sys().(*syscall.Stat_t).Gid); got != gid || st.Mode().Perm() != 0o640 {
		t.Fatalf("group %d mode %v, want %d 0640", got, st.Mode().Perm(), gid)
	}
	if data, _ := os.ReadFile(path); string(data) != "b:!:\n" {
		t.Fatalf("content %q", data)
	}
}
