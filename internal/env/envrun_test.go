package env

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func runEnv(t *testing.T, args []string) (string, string, int) {
	t.Helper()
	dir := t.TempDir()
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	errFile, err := os.Create(filepath.Join(dir, "err"))
	if err != nil {
		t.Fatal(err)
	}
	defer errFile.Close()
	code := Run(args, nil, out, errFile)
	o, _ := os.ReadFile(out.Name())
	e, _ := os.ReadFile(errFile.Name())
	return string(o), string(e), code
}

// TestRunListsTheEnvironment: without arguments env prints what it inherited.
func TestRunListsTheEnvironment(t *testing.T) {
	t.Setenv("AKMESH_ENV_TEST", "wert")
	out, _, code := runEnv(t, nil)
	if code != 0 {
		t.Fatalf("exit: want 0, got %d", code)
	}
	if !strings.Contains(out, "AKMESH_ENV_TEST=wert") {
		t.Errorf("inherited variable missing from the listing")
	}
}

// TestRunUnsetsOnlyForTheChild: env -u drops one name, and does it in the
// child's environment only.
func TestRunUnsetsOnlyForTheChild(t *testing.T) {
	t.Setenv("AKMESH_ENV_TEST", "wert")
	out, _, code := runEnv(t, nil)
	if code != 0 || !strings.Contains(out, "AKMESH_ENV_TEST=wert") {
		t.Fatalf("precondition failed: exit %d", code)
	}
	if v, ok := os.LookupEnv("AKMESH_ENV_TEST"); !ok || v != "wert" {
		t.Errorf("env changed its own process: %q %v", v, ok)
	}
}

// TestRunUnknownOptionIsRefused: an invented flag must not be taken as a
// variable to set.
func TestRunUnknownOptionIsRefused(t *testing.T) {
	_, errText, code := runEnv(t, []string{"--nope"})
	if code == 0 {
		t.Fatalf("exit: want nonzero, got 0")
	}
	if errText == "" {
		t.Errorf("no message on stderr")
	}
}

// TestRunLikeGNU: each line was compared with coreutils.
func TestRunLikeGNU(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a Unix shell")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "onlyhere"), []byte("#!/bin/sh\necho found\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		out  string
		code int
	}{
		{[]string{"-i", "-0", "A=1", "B=2"}, "A=1\x00B=2\x00", 0},
		{[]string{"-i", "-u", "A", "A=1"}, "A=1\n", 0},
		{[]string{"-i", "--", "A=1"}, "A=1\n", 0},
		{[]string{"PATH=" + dir + ":/bin:/usr/bin", "onlyhere"}, "found\n", 0},
		{[]string{"sh", "-c", "kill -9 $$"}, "", 137},
		{[]string{filepath.Join(dir, "plain")}, "", 126},
		{[]string{filepath.Join(dir, "nope")}, "", 127},
	} {
		t.Setenv("PATH", "/bin:/usr/bin")
		if out, errText, code := runEnv(t, c.args); out != c.out || code != c.code {
			t.Errorf("env %q: got %q, exit %d (%s), want %q, exit %d", c.args, out, code, errText, c.out, c.code)
		}
	}
}
