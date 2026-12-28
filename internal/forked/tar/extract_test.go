package tar

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// archiveOf packs headers; a regular file gets its Linkname as content.
func archiveOf(t *testing.T, hdrs ...tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range hdrs {
		body := ""
		if h.Typeflag == tar.TypeReg {
			body, h.Linkname = h.Linkname, ""
			h.Size = int64(len(body))
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func read(t *testing.T, parts ...string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Error(err)
	}
	return string(body)
}

// TestMembersAreMembers: "tar -xf x.tar d/a" extracts d/a; the name used to be
// taken for the target directory, and everything went there.
func TestMembersAreMembers(t *testing.T) {
	dir := t.TempDir()
	raw := archiveOf(t, tar.Header{Name: "d/a", Typeflag: tar.TypeReg, Linkname: "A"}, tar.Header{Name: "b", Typeflag: tar.TypeReg})
	if _, errOut, code := runTar(t, raw, "-xf", "-", "-C", dir, "d"); code != 0 {
		t.Fatal(errOut)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 || read(t, dir, "d", "a") != "A" {
		t.Fatalf("extracted: %v", entries)
	}
	out, errOut, code := runTar(t, raw, "-tf", "-", "b", "nix")
	if out != "b\n" || code != 2 || !strings.Contains(errOut, "nix: Not found in archive") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
}

// TestLinksAndTimes: links, times and the mode of a read-only directory survive,
// and one bad member does not stop the others.
func TestLinksAndTimes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege there")
	}
	dir, when := t.TempDir(), time.Unix(1600000000, 0)
	raw := archiveOf(t,
		tar.Header{Name: "ro/", Typeflag: tar.TypeDir, Mode: 0o555, ModTime: when},
		tar.Header{Name: "../up", Typeflag: tar.TypeReg},
		tar.Header{Name: "ro/a", Typeflag: tar.TypeReg, Linkname: "A", ModTime: when},
		tar.Header{Name: "hard", Typeflag: tar.TypeLink, Linkname: "ro/a"},
		tar.Header{Name: "sym", Typeflag: tar.TypeSymlink, Linkname: "ro/a"},
		tar.Header{Name: "..data", Typeflag: tar.TypeReg, Linkname: "dots"},
	)
	_, errOut, code := runTar(t, raw, "-xf", "-", "-C", dir)
	defer os.Chmod(filepath.Join(dir, "ro"), 0o755)
	if code != 2 || strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "../up") {
		t.Errorf("%d %q", code, errOut)
	}
	if read(t, dir, "hard") != "A" || read(t, dir, "sym") != "A" || read(t, dir, "..data") != "dots" {
		t.Error("a link or a name with dots is missing")
	}
	for _, name := range []string{"ro", "ro/a"} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || !st.ModTime().Equal(when) {
			t.Errorf("%s: %v %v", name, st, err)
		}
	}
	if st, _ := os.Stat(filepath.Join(dir, "ro")); st.Mode().Perm() != 0o555 {
		t.Errorf("ro: %v", st.Mode())
	}
}

// TestNoWritingThroughLinks: neither a link in the archive nor one that is
// already there sends content somewhere else.
func TestNoWritingThroughLinks(t *testing.T) {
	host, dir := t.TempDir(), t.TempDir()
	victim := filepath.Join(host, "victim")
	os.WriteFile(victim, []byte("mine"), 0o644)
	if err := os.Symlink(victim, filepath.Join(dir, "f")); err != nil {
		t.Skip(err)
	}
	raw := archiveOf(t,
		tar.Header{Name: "f", Typeflag: tar.TypeReg, Linkname: "new"},
		tar.Header{Name: "ln", Typeflag: tar.TypeSymlink, Linkname: host},
		tar.Header{Name: "ln/evil", Typeflag: tar.TypeReg},
	)
	if _, _, code := runTar(t, raw, "-xf", "-", "-C", dir); code != 2 {
		t.Errorf("exit %d", code)
	}
	if entries, _ := os.ReadDir(host); len(entries) != 1 || read(t, victim) != "mine" || read(t, dir, "f") != "new" {
		t.Fatalf("host: %v", entries)
	}
}

// TestDamagedGzipIsAnError: the checksum sits behind the last tar block.
func TestDamagedGzipIsAnError(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(archiveOf(t, tar.Header{Name: "a", Typeflag: tar.TypeReg}))
	zw.Close()
	raw := buf.Bytes()
	raw[len(raw)-6] ^= 1
	if _, _, code := runTar(t, raw, "-tf", "-"); code != 2 {
		t.Fatalf("exit %d", code)
	}
}

// TestExcludeCoversTheTree: an excluded directory goes with its content, when
// packing and when unpacking.
func TestExcludeCoversTheTree(t *testing.T) {
	dir := writeTree(t)
	archive := filepath.Join(dir, "x.tar")
	if _, errOut, code := runTar(t, nil, "-cf", archive, "-C", dir, "--exclude=sub", "nix", "d"); code != 2 || !strings.Contains(errOut, "nix") {
		t.Fatalf("a missing file: %d %q", code, errOut)
	}
	if out, _, _ := runTar(t, nil, "-tf", archive); out != "d/\nd/a.txt\nd/skip.log\n" {
		t.Errorf("packed: %q", out)
	}
	if out, _, _ := runTar(t, nil, "-tf", archive, "--exclude=d/*.log"); out != "d/\nd/a.txt\n" {
		t.Errorf("listed: %q", out)
	}
}

func TestFullDiskIsAnError(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip(err)
	}
	dir := writeTree(t)
	for _, flags := range []string{"-cf", "-czf"} {
		if _, _, code := runTar(t, nil, flags, "/dev/full", "-C", dir, "d"); code != 2 {
			t.Errorf("%s: exit %d", flags, code)
		}
	}
}
