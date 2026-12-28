package split

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// TestSuffixName checks that split names stay unique and ordered.
func TestSuffixName(t *testing.T) {
	seen := map[string]bool{}
	// 26^2 names is the capacity of a two letter suffix; beyond that the
	// caller must refuse, which runSplit does.
	for i := range 26 * 26 {
		name, _ := suffixName(i, 2, false, false)
		if len(name) != 2 {
			t.Fatalf("suffix %q has length %d", name, len(name))
		}
		if seen[name] {
			t.Fatalf("suffix %q repeated at index %d", name, i)
		}
		seen[name] = true
	}
}

// tempFile is one of the three real streams Run needs, with its path.
func tempFile(t *testing.T, dir, name string) (*os.File, string) {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f, path
}

// TestLinesSplitIntoParts: "split -l 2 big part" is what the battery checked
// with ls and wc. Five lines at two per part are three parts named partaa,
// partab, partac with 2, 2 and 1 lines - count and sizes both matter, because a
// script that reads partaa expects the first two lines there.
func TestLinesSplitIntoParts(t *testing.T) {
	dir := t.TempDir()
	in, _ := tempFile(t, dir, "big.txt")
	if _, err := in.WriteString("1\n2\n3\n4\n5\n"); err != nil {
		t.Fatal(err)
	}
	in.Seek(0, 0)
	out, _ := tempFile(t, dir, "out")
	errOut, _ := tempFile(t, dir, "err")
	prefix := filepath.Join(dir, "part")
	if code := Run([]string{"-l", "2", in.Name(), prefix}, in, out, errOut); code != 0 {
		t.Fatalf("split -l 2 = %d", code)
	}

	parts, err := filepath.Glob(prefix + "[a-z][a-z]")
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 3 {
		t.Fatalf("got %d parts %v, want 3", len(parts), parts)
	}
	sort.Strings(parts)
	wantNames := []string{prefix + "aa", prefix + "ab", prefix + "ac"}
	wantLines := []int{2, 2, 1}
	for i, p := range wantNames {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if got := strings.Count(string(data), "\n"); got != wantLines[i] {
			t.Fatalf("%s has %d lines, want %d (%q)", p, got, wantLines[i], data)
		}
	}
}

// TestTooManyPartsIsRefused: the two-letter suffix holds 26*26 parts, the next
// one has to be refused instead of overwriting partaa.
func TestTooManyPartsIsRefused(t *testing.T) {
	dir := t.TempDir()
	in, _ := tempFile(t, dir, "big.txt")
	if _, err := in.WriteString(strings.Repeat("x\n", 26*26+1)); err != nil {
		t.Fatal(err)
	}
	in.Seek(0, 0)
	out, _ := tempFile(t, dir, "out")
	errOut, _ := tempFile(t, dir, "err")
	if code := Run([]string{"-a", "2", "-l", "1", in.Name(), filepath.Join(dir, "part")}, in, out, errOut); code == 0 {
		t.Fatalf("split with more parts than suffixes = 0, want a refusal")
	}
}

// runSplit splits content in a fresh directory and returns the parts by name.
func runSplit(t *testing.T, content string, args ...string) (map[string]string, int) {
	t.Helper()
	dir := t.TempDir()
	in, _ := tempFile(t, dir, "in")
	if _, err := in.WriteString(content); err != nil {
		t.Fatal(err)
	}
	in.Seek(0, 0)
	out, _ := tempFile(t, dir, "out")
	errOut, _ := tempFile(t, dir, "err")
	code := Run(append(args, "-", filepath.Join(dir, "x")), in, out, errOut)
	names, _ := filepath.Glob(filepath.Join(dir, "x*"))
	parts := map[string]string{}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		parts[filepath.Base(name)] = string(data)
	}
	return parts, code
}

func joined(parts map[string]string) string {
	names := slices.Sorted(maps.Keys(parts))
	var b strings.Builder
	for _, name := range names {
		b.WriteString(parts[name])
	}
	return b.String()
}

// TestBytesOverManyReads: more than one read buffer of input used to loop
// forever on an empty buffer.
func TestBytesOverManyReads(t *testing.T) {
	content := strings.Repeat("0123456789", 10000)
	parts, code := runSplit(t, content, "-b", "1000")
	if code != 0 || len(parts) != 100 || joined(parts) != content || len(parts["xaa"]) != 1000 {
		t.Fatalf("exit %d, %d parts, %d bytes", code, len(parts), len(joined(parts)))
	}
}

// TestLinesKeepEveryByte: CR, a missing final newline and a line above the old
// 16 MB limit arrive unchanged.
func TestLinesKeepEveryByte(t *testing.T) {
	content := "a\r\n" + strings.Repeat("x", 17<<20) + "\nend"
	parts, code := runSplit(t, content, "-l", "1")
	if code != 0 || len(parts) != 3 || parts["xaa"] != "a\r\n" || parts["xac"] != "end" || joined(parts) != content {
		t.Fatalf("exit %d, %d parts, %d bytes of %d", code, len(parts), len(joined(parts)), len(content))
	}
}

// TestChunksAreEqualBytes: -n N gives N files of equal size (GNU coreutils 9.4).
func TestChunksAreEqualBytes(t *testing.T) {
	parts, code := runSplit(t, "abc\ndefghi", "-n", "4")
	want := map[string]string{"xaa": "abc", "xab": "\nde", "xac": "fg", "xad": "hi"}
	if code != 0 || !maps.Equal(parts, want) {
		t.Fatalf("exit %d, %q", code, parts)
	}
	if parts, _ := runSplit(t, "a", "-n", "3"); len(parts) != 3 {
		t.Fatalf("short input: %q", parts)
	}
}

// TestSuffixesGrow: after xyz comes xzaaa, after x89 comes x9000.
func TestSuffixesGrow(t *testing.T) {
	parts, code := runSplit(t, strings.Repeat("x\n", 651), "-l", "1")
	if _, ok := parts["xzaaa"]; code != 0 || !ok || len(parts) != 651 {
		t.Fatalf("exit %d, %d parts", code, len(parts))
	}
	parts, code = runSplit(t, strings.Repeat("x\n", 91), "-d", "-l", "1")
	if _, ok := parts["x9000"]; code != 0 || !ok || len(parts) != 91 {
		t.Fatalf("-d: exit %d, %d parts", code, len(parts))
	}
}

// TestInputIsNotOverwritten: a part with the name of the input would empty it.
func TestInputIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "xaa")
	if err := os.WriteFile(name, []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := tempFile(t, dir, "out")
	if code := Run([]string{"-l", "1", name, filepath.Join(dir, "x")}, nil, out, out); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if data, _ := os.ReadFile(name); string(data) != "a\nb\n" {
		t.Errorf("input is now %q", data)
	}
}
