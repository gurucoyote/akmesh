//go:build linux

package mountwin

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A drive that is already mounted is left alone; a new one is mounted and
// named on stdout (acmesh-y3ej).
func TestRunMountsOnlyNewDrives(t *testing.T) {
	dir := t.TempDir()
	mounts := filepath.Join(dir, "mounts")
	if err := os.WriteFile(mounts, []byte("C:\\134 /mnt/c drvfs rw 0 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldMounts, oldRun := mountsFile, runMount
	t.Cleanup(func() { mountsFile, runMount = oldMounts, oldRun })
	mountsFile = mounts

	var calls []string
	runMount = func(args []string, _ *os.File, _, _ *os.File) int {
		calls = append(calls, strings.Join(args, " "))
		if args[2] == "D:" {
			return 0
		}
		return 1
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"d:", "e"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if got := stdout.String(); got != "D: at /mnt/d\n" {
		t.Fatalf("stdout=%q", got)
	}
	if len(calls) != 2 || calls[0] != "-t drvfs D: /mnt/d" {
		t.Fatalf("calls=%q", calls)
	}
}

// Without a connected drive the letter scan says so on stderr and exits 0: no
// stick is not an error.
func TestRunWithoutAnyDrive(t *testing.T) {
	dir := t.TempDir()
	mounts := filepath.Join(dir, "mounts")
	if err := os.WriteFile(mounts, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	oldMounts, oldRun := mountsFile, runMount
	t.Cleanup(func() { mountsFile, runMount = oldMounts, oldRun })
	mountsFile = mounts
	runMount = func([]string, *os.File, *os.File, *os.File) int { return 1 }

	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout=%q", stdout.String())
	}
	if want := "mountwin: nothing new; a drive that is not connected stays out\n"; stderr.String() != want {
		t.Fatalf("stderr=%q", stderr.String())
	}
}

// A named drive that does not come up makes the command fail, so a script can
// notice.
func TestRunNamedDriveFails(t *testing.T) {
	dir := t.TempDir()
	oldMounts, oldRun := mountsFile, runMount
	t.Cleanup(func() { mountsFile, runMount = oldMounts, oldRun })
	mountsFile = filepath.Join(dir, "missing")
	runMount = func([]string, *os.File, *os.File, *os.File) int { return 1 }

	var stdout, stderr bytes.Buffer
	if code := run([]string{"D:"}, &stdout, &stderr); code != 1 {
		t.Fatalf("code=%d", code)
	}
}

func TestLetters(t *testing.T) {
	got, err := letters(nil)
	if err != nil || len(got) != 24 || got[0] != 'c' || got[23] != 'z' {
		t.Fatalf("letters(nil)=%q err=%v", got, err)
	}
	got, err = letters([]string{"D:", "e", "F"})
	if err != nil || string(got) != "def" {
		t.Fatalf("letters=%q err=%v", got, err)
	}
	for _, bad := range []string{"", "dd", "1", "::"} {
		if _, err := letters([]string{bad}); err == nil {
			t.Fatalf("letters(%q) accepted", bad)
		}
	}
}
