//go:build !windows

package apkcore

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func headersGz(t *testing.T, hdrs ...tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, h := range hdrs {
		h.Uid, h.Gid = os.Getuid(), os.Getgid()
		if h.Typeflag == tar.TypeReg {
			h.Size = 1
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			tw.Write([]byte("x"))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// TestLinksStayInsideTheRoot: a link to an absolute path means that path in the
// target tree. Files behind it used to land on, and be removed from, the host.
func TestLinksStayInsideTheRoot(t *testing.T) {
	host, root := t.TempDir(), t.TempDir()
	raw := headersGz(t,
		tar.Header{Name: "var/run", Typeflag: tar.TypeSymlink, Linkname: host},
		tar.Header{Name: "var/run/f", Typeflag: tar.TypeReg, Mode: 0o644},
		tar.Header{Name: "up", Typeflag: tar.TypeSymlink, Linkname: "../../../../.." + host},
		tar.Header{Name: "up/d", Typeflag: tar.TypeDir, Mode: 0o755},
	)
	if err := extractTar(raw, &ExtractOptions{Root: root}, &Package{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(host); len(entries) != 0 {
		t.Fatalf("written to the host: %v", entries)
	}
	for _, name := range []string{"f", "d"} {
		if _, err := os.Stat(filepath.Join(root, host, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(host, "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if n, _, err := RemoveFiles(root, []InstalledFile{{Dir: "var/run", Base: "f"}}); err != nil || n != 1 {
		t.Fatalf("removed %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(host, "f")); err != nil {
		t.Fatal("the host's file was removed")
	}
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	if _, err := InRoot(root, "loop/x"); err == nil {
		t.Fatal("a link loop was accepted")
	}
}

// TestExtractKeepsSpecialBitsAndTimes: su without setuid does not work, and /tmp
// without the sticky bit lets everybody delete everybody's files.
func TestExtractKeepsSpecialBitsAndTimes(t *testing.T) {
	root, when := t.TempDir(), time.Unix(1700000000, 0)
	raw := headersGz(t,
		tar.Header{Name: "tmp", Typeflag: tar.TypeDir, Mode: 0o1777},
		tar.Header{Name: "bin/su", Typeflag: tar.TypeReg, Mode: 0o4755, ModTime: when},
	)
	if err := extractTar(raw, &ExtractOptions{Root: root}, &Package{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(root, "bin/su"))
	if err != nil || st.Mode() != 0o755|os.ModeSetuid || !st.ModTime().Equal(when) {
		t.Fatalf("su: %v %v %v", st.Mode(), st.ModTime(), err)
	}
	if st, err = os.Stat(filepath.Join(root, "tmp")); err != nil || st.Mode() != 0o777|os.ModeSticky|os.ModeDir {
		t.Fatalf("tmp: %v %v", st.Mode(), err)
	}
}

// TestExtractDoesNotClearDirectories: a file or link where a filled directory
// stands is an error; the directory used to be deleted with all it held.
func TestExtractDoesNotClearDirectories(t *testing.T) {
	for _, h := range []tar.Header{
		{Name: "srv/data", Typeflag: tar.TypeReg, Mode: 0o644},
		{Name: "srv/data", Typeflag: tar.TypeSymlink, Linkname: "/x"},
	} {
		root := t.TempDir()
		mine := filepath.Join(root, "srv/data/mine")
		if err := os.MkdirAll(mine, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := extractTar(headersGz(t, h), &ExtractOptions{Root: root}, &Package{Name: "p"}); err == nil {
			t.Error("no error")
		}
		if _, err := os.Stat(mine); err != nil {
			t.Error("the directory is gone")
		}
	}
}
