//go:build !windows

package sh

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestShellHelperProcess is not a test: it lets the pty test run a real shell in
// a child process, with the same binary, so that the terminal and the session
// belong to that child.
func TestShellHelperProcess(t *testing.T) {
	if os.Getenv("AKMESH_SHELL_HELPER") != "1" {
		return
	}
	args := []string{}
	for i, a := range os.Args {
		if a == "--" {
			args = os.Args[i+1:]
			break
		}
	}
	os.Exit(RunAs("sh", args, os.Stdin, os.Stdout, os.Stderr))
}

// ptyPair opens a pseudo terminal and returns the master file and the path of
// the slave, which is what the shell gets as its standard streams.
func ptyPair(t *testing.T) (*os.File, string) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no /dev/ptmx: %v", err)
	}
	// An unlocked slave cannot be opened; EIO is the usual answer otherwise.
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		master.Close()
		t.Skipf("TIOCSPTLCK: %v", err)
	}
	n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		master.Close()
		t.Fatalf("TIOCGPTN: %v", err)
	}
	if err := master.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
		t.Logf("no read deadline on the master: %v", err)
	}
	return master, filepath.Join("/dev/pts", fmt.Sprint(n))
}

// fgPgid asks the terminal which process group holds it right now.
func fgPgid(t *testing.T, master *os.File) int {
	t.Helper()
	pg, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPGRP)
	if err != nil {
		t.Fatalf("TIOCGPGRP: %v", err)
	}
	return pg
}

// TestJobControlForegroundOwnsTheTerminal is step 1 of acmesh-1255: a program
// started in the foreground has to run in its own process group, and that group
// has to hold the terminal while it runs. Without both, a Ctrl-C reaches the
// shell instead of the program.
func TestJobControlForegroundOwnsTheTerminal(t *testing.T) {
	master, slavePath := ptyPair(t)
	defer master.Close()

	slave, err := os.OpenFile(slavePath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("open slave: %v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestShellHelperProcess", "--", "-i")
	cmd.Env = append(os.Environ(), "AKMESH_SHELL_HELPER=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	slave.Close()

	if _, err := master.WriteString("echo SHELL $$\n"); err != nil {
		t.Fatal(err)
	}
	// The terminal echoes the typed line too, and it carries "$$" literally;
	// only the answer has digits after the marker.
	re := regexp.MustCompile(`SHELL (\d+)`)
	shellPid := atoi(t, readFor(t, master, 3*time.Second, re))

	if _, err := master.WriteString("sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	pg := fgPgid(t, master)
	if pg == shellPid {
		t.Fatalf("the terminal's foreground group is the shell's own group %d: a Ctrl-C would hit the shell", pg)
	}
	if pg <= 0 {
		t.Fatalf("foreground group %d is not a process group", pg)
	}
}

// readFor reads from the pty until the pattern matches or the timeout passes.
func readFor(t *testing.T, f *os.File, d time.Duration, re *regexp.Regexp) string {
	t.Helper()
	var b strings.Builder
	deadline := time.Now().Add(d)
	buf := make([]byte, 4096)
	for time.Now().Before(deadline) {
		n, err := f.Read(buf)
		if n > 0 {
			b.Write(buf[:n])
			if m := re.FindStringSubmatch(b.String()); m != nil {
				return m[len(m)-1]
			}
		}
		if err != nil {
			break
		}
	}
	t.Fatalf("no match for %s within %s, output %q", re, d, b.String())
	return ""
}

// atoi parses the digits readFor returned.
func atoi(t *testing.T, s string) int {
	t.Helper()
	var n int
	if _, err := fmt.Sscan(s, &n); err != nil {
		t.Fatalf("%q is no number", s)
	}
	return n
}
