package disk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDuCountsBlocks: a sparse file takes no room, whatever its length says.
func TestDuCountsBlocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sparse")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 1<<30); err != nil {
		t.Fatal(err)
	}
	if out, _ := capture(t, runDu, []string{path}); out != "0\t"+path+"\n" {
		t.Fatalf("got %q", out)
	}
}

// TestDuReportsUnreadable: a total that lacks a directory is not a success, and
// the directory itself still counts.
func TestDuReportsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/closed", 0); err != nil {
		t.Fatal(err)
	}
	out, code := capture(t, runDu, []string{dir})
	if code != 1 || !strings.Contains(out, "/closed\n") {
		t.Fatalf("exit %d: %q", code, out)
	}
}

// TestDuCountsOverlapOnce: the second argument lies below the first.
func TestDuCountsOverlapOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	out, _ := capture(t, runDu, []string{"-s", dir, dir + "/sub"})
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("got %q", out)
	}
}

// TestBlocksRoundUp: half a block takes a whole one, and -h never says less
// than there is. The values are those of GNU df and du.
func TestBlocksRoundUp(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 1: "1", 1024: "1", 1025: "2"} {
		if got := blockFormatter(false, 1024)(n); got != want {
			t.Errorf("%d bytes are %s blocks, want %s", n, got, want)
		}
	}
	for n, want := range map[int64]string{0: "0", 1023: "1023", 1025: "1.1K", 10 * 1024: "10K", 10*1024 + 1: "11K", 1<<20 - 1: "1.0M", 1 << 40: "1.0T"} {
		if got := blockFormatter(true, 0)(n); got != want {
			t.Errorf("%d bytes are %s, want %s", n, got, want)
		}
	}
	if percentUp(951, 951) != 100 || percentUp(1, 1000) != 1 || percentUp(0, 0) != 0 {
		t.Error("Use% does not round up")
	}
}

// TestDfPaths: a path that is not there is an error, a link counts as the file
// behind it, and the windows of the kernel are no disks.
func TestDfPaths(t *testing.T) {
	link := filepath.Join(t.TempDir(), "link")
	if _, code := capture(t, runDf, []string{link}); code != 1 {
		t.Fatalf("exit %d for a missing path", code)
	}
	if err := os.Symlink("/proc", link); err != nil {
		t.Fatal(err)
	}
	if out, code := capture(t, runDf, []string{link}); code != 0 || !strings.HasSuffix(out, " /proc\n") {
		t.Fatalf("exit %d: %q", code, out)
	}
	if out, _ := capture(t, runDf, nil); strings.Contains(out, " /proc\n") {
		t.Fatalf("/proc is listed:\n%s", out)
	}
	if out, _ := capture(t, runDf, []string{"-m"}); !strings.Contains(out, "1M-blocks") {
		t.Fatalf("header of -m: %q", out)
	}
}

// TestDfOverview: one row for a filesystem mounted twice.
func TestDfOverview(t *testing.T) {
	rows := overview([]diskRow{{MountedOn: "/", Size: 1, Device: "8:1"}, {MountedOn: "/bind", Size: 1, Device: "8:1"}, {MountedOn: "/sys", Device: "0:2"}, {MountedOn: "C:", Size: 1}, {MountedOn: "D:", Size: 1}})
	if len(rows) != 3 {
		t.Fatalf("got %+v", rows)
	}
}
