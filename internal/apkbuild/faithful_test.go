//go:build !windows

package apkbuild

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"

	"strings"
	"syscall"
	"testing"
	"time"
)

// TestSpecialModesReachThePackage: a packed su has to arrive as setuid, /tmp as
// sticky, and a fifo is refused instead of waiting for a writer for ever.
func TestSpecialModesReachThePackage(t *testing.T) {
	src := tree(t, map[string]string{"bin/su": "x"})
	os.Mkdir(filepath.Join(src, "tmp"), 0o755)
	os.Chmod(filepath.Join(src, "tmp"), 0o777|os.ModeSticky)
	os.Chmod(filepath.Join(src, "bin/su"), 0o755|os.ModeSetuid)
	data, _, err := dataStream(src, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if text := plain(t, data); !strings.Contains(text, "0004755") || !strings.Contains(text, "0001777") {
		t.Fatal("setuid or sticky is missing in the archive")
	}
	if err := syscall.Mkfifo(filepath.Join(src, "pipe"), 0o644); err != nil {
		t.Skip(err)
	}
	if _, _, err := dataStream(src, time.Unix(1, 0)); err == nil {
		t.Fatal("a fifo was packed")
	}
}

func plain(t *testing.T, gz []byte) string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// TestLinksCarryAChecksum: apk 3 refuses the package otherwise.
func TestLinksCarryAChecksum(t *testing.T) {
	src := t.TempDir()
	if err := os.Symlink("ziel", filepath.Join(src, "l")); err != nil {
		t.Fatal(err)
	}
	data, _, err := dataStream(src, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain(t, data), "APK-TOOLS.checksum.SHA1") {
		t.Fatal("no checksum")
	}
}

func TestKeygenKeepsAnExistingKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.rsa")
	os.WriteFile(path, []byte("mine"), 0o600)
	var out, errOut bytes.Buffer
	if code := Run([]string{"keygen", "-o", path}, &out, &errOut); code == 0 {
		t.Fatal("exit 0")
	}
	if body, _ := os.ReadFile(path); string(body) != "mine" {
		t.Fatal("the private key was overwritten")
	}
}

// TestIndexKeepsWhatItDoesNotKnow: extending an index keeps foreign fields and
// all "depend" lines, and a file that is no index is not replaced by an empty one.
func TestIndexKeepsWhatItDoesNotKnow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "APKINDEX.tar.gz")
	in := IndexEntry{Name: "libx", Version: "1-r0", Origin: "x", Extra: []string{"k:10", "i:a b"}}
	if _, err := WriteIndex([]IndexEntry{in}, path, ""); err != nil {
		t.Fatal(err)
	}
	got, err := ReadIndexFile(path)
	if err != nil || len(got) != 1 || got[0].Origin != "x" || !slices.Equal(got[0].Extra, in.Extra) {
		t.Fatalf("%+v %v", got, err)
	}
	if deps := fieldsOf("depend = a\ndepend = b>1\ndepends = no\n", "depend"); !slices.Equal(deps, []string{"a", "b>1"}) {
		t.Fatalf("depend: %q", deps)
	}
	os.WriteFile(path, []byte("damaged"), 0o644)
	var out, errOut bytes.Buffer
	if code := Run([]string{"index", "-o", path}, &out, &errOut); code == 0 {
		t.Fatal("exit 0")
	}
	if body, _ := os.ReadFile(path); string(body) != "damaged" {
		t.Fatal("the damaged index was replaced")
	}
}

func TestScriptNamesAreChecked(t *testing.T) {
	if _, err := ReadManifest(manifest(t, "pkgname = a\npkgver = 1\nscript = post-install:x\n")); err == nil {
		t.Fatal("a script that would never run was accepted")
	}
}
