//go:build linux

package stat

import (
	"os"
	"syscall"
	"testing"
)

// TestFormatsLikeGNU holds answers of coreutils 9.7.
func TestFormatsLikeGNU(t *testing.T) {
	t.Chdir(t.TempDir())
	os.WriteFile("f", []byte("xy"), 0o644)
	os.Chmod("f", 0o755|os.ModeSetuid)
	os.WriteFile("empty", nil, 0o644)
	os.Symlink("f", "l")
	os.Mkdir("d", 0o755)
	os.Chmod("d", 0o777|os.ModeSticky)
	if err := syscall.Mkfifo("p", 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ format, file, want string }{
		{"%a %A %f", "f", "4755 -rwsr-xr-x 89ed\n"},
		{"%a %A %f", "d", "1777 drwxrwxrwt 43ff\n"},
		{"%A %f %F", "p", "prw------- 1180 fifo\n"},
		{"%F", "empty", "regular empty file\n"},
		{"%F", "/dev/null", "character special file\n"},
		{"%N", "l", "'l' -> 'f'\n"},
		{"%s-%n.txt 5", "f", "2-f.txt 5\n"},
		{"%5s|%-5s|%05s|%#a|%", "f", "    2|2    |00002|04755|%\n"},
		{"%m", "/proc/self/", "/proc\n"},
	} {
		if got, errOut, code := capture(t, []string{"-c", c.format, c.file}, ""); got != c.want || code != 0 {
			t.Errorf("stat -c %q %s: %q (%d %s), want %q", c.format, c.file, got, code, errOut, c.want)
		}
	}
	if got, _, _ := capture(t, []string{"--printf", `%n\0\012`, "f"}, ""); got != "f\x00\n" {
		t.Errorf("--printf: %q", got)
	}
}
