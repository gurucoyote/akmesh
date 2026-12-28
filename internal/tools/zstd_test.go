package tools

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestZstdFailureCostsNothing: whatever goes wrong, the files that were there
// before are there afterwards, with their content.
func TestZstdFailureCostsNothing(t *testing.T) {
	dir := t.TempDir()
	name, packed := filepath.Join(dir, "a"), filepath.Join(dir, "a.zst")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(name, "mine")
	write(packed, "no zstd at all")
	for _, args := range [][]string{
		{"-f", "-o", name, name},        // onto itself
		{"-d", "-f", "--rm", packed},    // damaged, over an existing file
		{"-d", "-f", "-o", name, "-"},   // empty stdin
		{"-t", filepath.Join(dir, "x")}, // missing
	} {
		if _, code := captureIn(t, runZstd, args, ""); code == 0 {
			t.Errorf("zstd %v: exit 0", args)
		}
		if body, _ := os.ReadFile(name); string(body) != "mine" {
			t.Fatalf("zstd %v: the file holds %q", args, body)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 2 {
			t.Fatalf("zstd %v left %v", args, entries)
		}
	}
	if _, code := captureIn(t, runZstd, []string{"-t"}, "garbage"); code == 0 {
		t.Error("-t accepted garbage on stdin")
	}
}

func TestZstdKeepsModeAndTime(t *testing.T) {
	name, when := filepath.Join(t.TempDir(), "secret"), time.Unix(1600000000, 0)
	if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(name, when, when)
	if _, code := captureIn(t, runZstd, []string{name}, ""); code != 0 {
		t.Fatalf("exit %d", code)
	}
	st, err := os.Stat(name + ".zst")
	if err != nil {
		t.Fatal(err)
	}
	if !st.ModTime().Equal(when) || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", st.Mode(), st.ModTime())
	}
}
