//go:build linux

package mount

import (
	"os"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

// The argv shape is the whole point of this command: WSL's MountDrvfsEntry
// reads Argv[1] as the source, Argv[2] as the target and Argv[4] as the option
// string. A wrong shape there fails at boot with a message that says nothing
// about mount.
func TestDrvfsArgs(t *testing.T) {
	got := drvfsArgs("C:", "/mnt/c", "uid=1000,gid=1000")
	want := []string{"mount.drvfs", "C:", "/mnt/c", "-o", "uid=1000,gid=1000"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("drvfsArgs = %q, want %q", got, want)
	}
}

// Without options the "-o" must be absent, not empty: /init would otherwise see
// Argv[4] missing and drop the option string, which is correct - but an empty
// fourth argument would make Argc 5 with an empty Options pointer.
func TestDrvfsArgsWithoutOptions(t *testing.T) {
	got := drvfsArgs("D:", "/mnt/d", "")
	want := []string{"mount.drvfs", "D:", "/mnt/d"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("drvfsArgs = %q, want %q", got, want)
	}
}

func TestSplitOptions(t *testing.T) {
	flags, data := splitOptions([]string{"ro,nosuid,size=64k"})
	if flags&unix.MS_RDONLY == 0 || flags&unix.MS_NOSUID == 0 {
		t.Errorf("flags = %#x, want MS_RDONLY|MS_NOSUID", flags)
	}
	if data != "size=64k" {
		t.Errorf("data = %q, want size=64k (unknown options belong to the filesystem)", data)
	}
}

// "ro,rw" ends read-write: the last spelling wins, as in mount(8).
func TestSplitOptionsClears(t *testing.T) {
	flags, _ := splitOptions([]string{"ro,rw"})
	if flags&unix.MS_RDONLY != 0 {
		t.Errorf("flags = %#x, want MS_RDONLY cleared by rw", flags)
	}
}

// A missing mount point is created, parents included, and a second call does
// nothing (acmesh-y3ej: WSL ships only /mnt/c, a stick on D: had no folder).
func TestEnsureTargetCreatesMissingPoint(t *testing.T) {
	dir := t.TempDir()
	target := dir + "/mnt/d"
	if err := ensureTarget(target); err != nil {
		t.Fatalf("ensureTarget: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		t.Fatalf("target not a directory: %v", err)
	}
	if err := ensureTarget(target); err != nil {
		t.Fatalf("second ensureTarget: %v", err)
	}
}

// An unreadable target reports the path and the reason instead of mounting.
func TestEnsureTargetReportsFailure(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/plain"
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ensureTarget(file + "/below"); err == nil {
		t.Fatalf("want an error for a path below a regular file")
	}
}

// TestOptionsAreNotPaths: an unknown option was taken for the source, and the
// real source became a new directory. -f must not mount.
func TestOptionsAreNotPaths(t *testing.T) {
	dir := t.TempDir()
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"--make-private", dir + "/a", dir + "/b"}, 1},
		{[]string{"-f", "-t", "tmpfs", "none", dir + "/a"}, 0},
	} {
		if code := Run(c.args, null, null, null); code != c.code {
			t.Errorf("%q: exit %d, want %d", c.args, code, c.code)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("created %v", entries)
	}
}
