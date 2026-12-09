//go:build linux && (amd64 || arm64)

package tracedeps

import (
	"os"
	"path/filepath"
	"testing"
)

// A soname link is traced with its own name; the file behind it is what the
// loader actually maps. The hull build of 09.12.2026 failed on exactly this.
func TestClosureFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "libfoo.so.1.2.3")
	if err := os.WriteFile(real, []byte("not an elf"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "libfoo.so.1")
	if err := os.Symlink("libfoo.so.1.2.3", link); err != nil {
		t.Fatal(err)
	}

	got := closure([]string{link})
	want := map[string]bool{link: true, real: true}
	if len(got) != len(want) {
		t.Fatalf("closure returned %v, want the link and its target", got)
	}
	for _, p := range got {
		if !want[p] {
			t.Fatalf("closure returned %q, which is not the link or its target", p)
		}
	}
}

// A symlink chain has to be followed to its end, not one step.
func TestClosureFollowsChain(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "libbar.so.2.0.0")
	if err := os.WriteFile(real, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	mid := filepath.Join(dir, "libbar.so.2.0")
	top := filepath.Join(dir, "libbar.so.2")
	if err := os.Symlink("libbar.so.2.0.0", mid); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("libbar.so.2.0", top); err != nil {
		t.Fatal(err)
	}

	got := closure([]string{top})
	found := false
	for _, p := range got {
		if p == real {
			found = true
		}
		if p == mid {
			t.Fatalf("closure kept the intermediate link %q instead of the file behind it", p)
		}
	}
	if !found {
		t.Fatalf("closure returned %v, want %q in it", got, real)
	}
}

// A missing path must not stop the walk: a trace lists directories and files
// that can be gone by the time the report is written.
func TestClosureKeepsMissingPaths(t *testing.T) {
	got := closure([]string{"/nonexistent/tracedeps/closure"})
	if len(got) != 1 || got[0] != "/nonexistent/tracedeps/closure" {
		t.Fatalf("closure dropped or changed a missing path: %v", got)
	}
}

// A static program has no interpreter; a text file is not an ELF at all.
// Neither may make expand fail or invent a path.
func TestInterpreterOnNonELF(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := interpreter(p); ok {
		t.Fatalf("interpreter(%q) reported one for a shell script", p)
	}
}
