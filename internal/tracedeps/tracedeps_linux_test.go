//go:build linux && (amd64 || arm64)

package tracedeps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFindsTheFileAScriptReads is the case the command exists for: a script
// calls cat, and both the program and the file it opens have to appear in the
// list, or an image built from it does not run.
func TestFindsTheFileAScriptReads(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "inhalt.txt")
	if err := os.WriteFile(data, []byte("hallo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "k.sh")
	body := "#!/bin/sh\ncat " + data + "\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}

	out, errFile, code := runHere(t, []string{script})
	if code != 0 {
		t.Fatalf("exit: want 0, got %d (%s)", code, errFile)
	}
	if !strings.Contains(out, data) {
		t.Errorf("the file the script read is missing from the list:\n%s", out)
	}
	if !strings.Contains(out, script) {
		t.Errorf("the script itself is missing from the list:\n%s", out)
	}
}

// TestProbesAreHiddenByDefault: a PATH search asks about four paths before it
// finds one, and those are not files the image needs.
func TestProbesAreHiddenByDefault(t *testing.T) {
	dir := t.TempDir()
	out, _, code := runHere(t, []string{"cat", "/dev/null"})
	if code != 0 {
		t.Fatalf("exit: want 0, got %d", code)
	}
	if !strings.Contains(out, "/bin/cat") && !strings.Contains(out, "/usr/bin/cat") {
		t.Errorf("the binary is not in the list:\n%s", out)
	}
	if strings.Contains(out, "/usr/local/sbin/cat") {
		t.Errorf("a path that was only searched is in the list:\n%s", out)
	}
	_ = dir
}

// TestUsageWithoutProgram: no program is a usage line, not a trace of nothing.
func TestUsageWithoutProgram(t *testing.T) {
	_, errFile, code := runHere(t, nil)
	if code != 2 {
		t.Fatalf("exit: want 2, got %d", code)
	}
	if !strings.Contains(errFile, "usage:") {
		t.Errorf("no usage line: %q", errFile)
	}
}

// runHere runs tracedeps with args and returns its stdout, stderr and code.
func runHere(t *testing.T, args []string) (string, string, int) {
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

// TestSignalsReachTheProgram: the tracer kept them, so a kill did nothing and a
// crashing program crashed for ever.
func TestSignalsReachTheProgram(t *testing.T) {
	for _, sig := range []string{"TERM", "SEGV"} {
		out, errText, _ := runHere(t, []string{"sh", "-c", "kill -" + sig + " $$; echo survived"})
		if strings.Contains(out, "survived") {
			t.Errorf("%s was swallowed: %s", sig, errText)
		}
	}
}

// TestRelativePathsFollowTheProcess: after a cd, and relative to an open
// directory (os.Root works with openat). The child of this test does both.
func TestRelativePathsFollowTheProcess(t *testing.T) {
	if dir := os.Getenv("TRACEDEPS_TEST_DIR"); dir != "" {
		_, _ = os.ReadFile("first")
		_ = os.Chdir(filepath.Join(dir, "sub"))
		_, _ = os.ReadFile("second")
		root, err := os.OpenRoot(filepath.Join(dir, "root"))
		if err != nil {
			t.Fatal(err)
		}
		f, err := root.Open("third")
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		return
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{dir + "/first", dir + "/sub/second", dir + "/root/third"}
	for _, path := range want {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRACEDEPS_TEST_DIR", dir)
	t.Chdir(dir)
	out, errText, code := runHere(t, []string{self, "-test.run=TestRelativePathsFollowTheProcess$"})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errText)
	}
	for _, path := range want {
		if !strings.Contains(out, path+"\n") {
			t.Errorf("%s is missing from the list:\n%s", path, out)
		}
	}
}

// TestMissingProgramFails: a trace of nothing is not a success.
func TestMissingProgramFails(t *testing.T) {
	if _, _, code := runHere(t, []string{"no-such-program-here"}); code == 0 {
		t.Fatal("exit 0")
	}
}
