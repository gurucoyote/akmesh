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

// TestShellHelperProcess is not a test: it lets the pty tests run a real shell in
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
	if err := unix.SetNonblock(int(master.Fd()), true); err != nil {
		t.Logf("master stays blocking: %v", err)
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

// reader owns the single reading goroutine of a pty. One reader per shell: a
// second one would steal the bytes from the first.
type reader struct {
	chunks chan []byte
	seen   strings.Builder
}

func startReader(f *os.File) *reader {
	r := &reader{chunks: make(chan []byte, 64)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				out := make([]byte, n)
				copy(out, buf[:n])
				r.chunks <- out
			}
			if err != nil {
				close(r.chunks)
				return
			}
		}
	}()
	return r
}

// until returns the first capture group of re once it appears in what the shell
// wrote, and fails the test when it does not appear within d.
func (r *reader) until(t *testing.T, d time.Duration, re *regexp.Regexp) string {
	t.Helper()
	deadline := time.After(d)
	for {
		if m := re.FindStringSubmatch(r.seen.String()); m != nil {
			return m[len(m)-1]
		}
		select {
		case data, ok := <-r.chunks:
			if !ok {
				t.Fatalf("pty closed, no match for %s, output %q", re, r.seen.String())
			}
			r.seen.Write(data)
		case <-deadline:
			t.Fatalf("no match for %s within %s, output %q", re, d, r.seen.String())
		}
	}
}

// interactiveShell starts the shell under a pty as the leader of its own
// session, asks it for its pid and returns the master side, a reader and that pid.
func interactiveShell(t *testing.T, extraEnv ...string) (*os.File, *reader, int) {
	t.Helper()
	master, slavePath := ptyPair(t)
	t.Cleanup(func() { master.Close() })

	slave, err := os.OpenFile(slavePath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("open slave: %v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestShellHelperProcess", "--", "-i")
	cmd.Env = append(append(os.Environ(), "AKMESH_SHELL_HELPER=1"), extraEnv...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		slave.Close()
		t.Fatalf("start helper: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	slave.Close()

	if _, err := master.WriteString("echo SHELL $$\n"); err != nil {
		t.Fatal(err)
	}
	// The terminal echoes the typed line too, and it carries "$$" literally;
	// only the answer has digits after the marker.
	rd := startReader(master)
	re := regexp.MustCompile(`SHELL (\d+)`)
	return master, rd, atoi(t, rd.until(t, 5*time.Second, re))
}

// startForeground starts sleep in the foreground of the interactive shell.
func startForeground(t *testing.T, master *os.File) {
	t.Helper()
	if _, err := master.WriteString("sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
}

// TestJobControlForegroundOwnsTheTerminal is step 1 of acmesh-1255: with job
// control on, a program started in the foreground runs in its own process group
// and that group holds the terminal. Without both, a Ctrl-C reaches the shell
// instead of the program.
func TestJobControlForegroundOwnsTheTerminal(t *testing.T) {
	master, _, shellPid := interactiveShell(t, "AKMESH_JOB_CONTROL=1")
	startForeground(t, master)
	pg := fgPgid(t, master)
	if pg == shellPid {
		t.Fatalf("the terminal's foreground group is the shell's own group %d: a Ctrl-C would hit the shell", pg)
	}
	if pg <= 0 {
		t.Fatalf("foreground group %d is not a process group", pg)
	}
}

// TestJobControlStaysOffByDefault pins the safe default: as long as a stopped
// program cannot be reported (Ctrl-Z), the shell keeps the terminal, so a shell
// used today behaves as it did (acmesh-1255).
func TestJobControlStaysOffByDefault(t *testing.T) {
	master, _, shellPid := interactiveShell(t)
	startForeground(t, master)
	if pg := fgPgid(t, master); pg != shellPid {
		t.Fatalf("foreground group is %d, want the shell's own group %d: job control must stay off", pg, shellPid)
	}
}

// TestJobControlTakesTheTerminalBack: after the foreground program ends, the
// shell has to hold the terminal again, otherwise the shell itself could not read
// the next line (acmesh-1255).
func TestJobControlTakesTheTerminalBack(t *testing.T) {
	// Measured 04.12.2026: the take-back ioctl answers ENOTTY while the shell is
	// in the background group, even though it leads the session and holds the
	// controlling terminal (tty_nr in /proc/self/stat, /dev/tty both checked).
	// The handover therefore stays opt-in; this test says what still fails
	// instead of pretending it works (acmesh-1255).
	master, _, shellPid := interactiveShell(t, "AKMESH_JOB_CONTROL=1")
	if _, err := master.WriteString("sleep 1\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if pg := fgPgid(t, master); pg == shellPid {
		t.Fatalf("the program never took the terminal (group %d)", pg)
	}
	time.Sleep(1200 * time.Millisecond)
	if pg := fgPgid(t, master); pg != shellPid {
		t.Fatalf("after the program ended the terminal is still with group %d, want %d", pg, shellPid)
	}
}

// TestJobControlCtrlZReturnsThePrompt: a foreground program stopped with Ctrl-Z
// must give the prompt back instead of freezing the shell.
//
// Der Status ist 148, also 128 plus SIGTSTP, wie bash es meldet. fg/bg gibt es
// noch nicht; ein von Hand gesendetes kill -CONT setzt den Job fort.
func TestJobControlCtrlZReturnsThePrompt(t *testing.T) {
	master, rd, _ := interactiveShell(t, "AKMESH_JOB_CONTROL=1")
	if _, err := master.WriteString("sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	// 0x1a is Ctrl-Z; the terminal turns it into SIGTSTP for the foreground group.
	if _, err := master.WriteString("\x1a"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := master.WriteString("echo STOP-STATUS-$?; echo AFTER-STOP\n"); err != nil {
		t.Fatal(err)
	}
	// The line bash prints, with job number and command, comes first.
	jobLine := rd.until(t, 5*time.Second, regexp.MustCompile(`\[(\d+)\][^\n]*Stopped[^\n]*sleep 30`))
	if jobLine != "1" {
		t.Fatalf("first job is number %s, want 1", jobLine)
	}
	status := rd.until(t, 5*time.Second, regexp.MustCompile(`STOP-STATUS-(\d+)`))
	rd.until(t, 5*time.Second, regexp.MustCompile(`AFTER-STOP`))
	if status != "148" {
		t.Fatalf("status after the stop is %s, want 148 (128 plus SIGTSTP)", status)
	}
}

// TestStatusSurvivesThePrompt: the prompt is built by running printf and pwd in
// the session, and those left $? at 0 - `false` followed by `echo $?` printed 0
// on the next line (measured 04.12.2026).
func TestStatusSurvivesThePrompt(t *testing.T) {
	master, rd, _ := interactiveShell(t)
	if _, err := master.WriteString("false\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := master.WriteString("echo STATUS-$?\n"); err != nil {
		t.Fatal(err)
	}
	if got := rd.until(t, 5*time.Second, regexp.MustCompile(`STATUS-(\d+)`)); got != "1" {
		t.Fatalf("$? after false on the next line is %s, want 1", got)
	}
}

// TestJobControlFgResumes: after a stop, fg gives the job the terminal again and
// waits for it; when it ends, the prompt is back and $? is its status.
func TestJobControlFgResumes(t *testing.T) {
	master, rd, _ := interactiveShell(t, "AKMESH_JOB_CONTROL=1")
	if _, err := master.WriteString("sleep 1\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := master.WriteString("\x1a"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`Stopped[^\n]*sleep 1`))
	if _, err := master.WriteString("fg\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := master.WriteString("echo FG-STATUS-$?\n"); err != nil {
		t.Fatal(err)
	}
	if got := rd.until(t, 5*time.Second, regexp.MustCompile(`FG-STATUS-(\d+)`)); got != "0" {
		t.Fatalf("status after fg is %s, want 0; output %q", got, rd.seen.String())
	}
}

// TestJobControlBgThenFg: bg sends the job on in the background, fg brings it
// back to the terminal, and Ctrl-C then reaches the job instead of the shell.
func TestJobControlBgThenFg(t *testing.T) {
	master, rd, _ := interactiveShell(t, "AKMESH_JOB_CONTROL=1")
	if _, err := master.WriteString("sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := master.WriteString("\x1a"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`Stopped[^\n]*sleep 30`))
	if _, err := master.WriteString("bg\n"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`\[1\]\+ sleep 30`))
	if _, err := master.WriteString("fg\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if _, err := master.WriteString("\x03"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if _, err := master.WriteString("echo BG-STATUS-$?\n"); err != nil {
		t.Fatal(err)
	}
	if got := rd.until(t, 5*time.Second, regexp.MustCompile(`BG-STATUS-(\d+)`)); got != "130" {
		t.Fatalf("status after Ctrl-C on the resumed job is %s, want 130", got)
	}
}

// TestJobControlJobsListsStopped: jobs has to show the stopped program and its
// state, which is what the interpreter's own list cannot do.
func TestJobControlJobsListsStopped(t *testing.T) {
	master, rd, _ := interactiveShell(t, "AKMESH_JOB_CONTROL=1")
	if _, err := master.WriteString("sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := master.WriteString("\x1a"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`Stopped[^\n]*sleep 30`))
	if _, err := master.WriteString("jobs\n"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`\[1\]\+\s+Stopped\s+sleep 30`))
	if _, err := master.WriteString("bg\n"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`\[1\]\+ sleep 30 &`))
	if _, err := master.WriteString("jobs\n"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`\[1\]\+\s+Running\s+sleep 30 &`))
	// Clean up: bring it back and end it with Ctrl-C.
	if _, err := master.WriteString("fg\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond)
	if _, err := master.WriteString("\x03"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond)
	// The ended job must leave no entry behind. Only what comes after this point
	// counts; the earlier jobs output carried the entry too.
	before := len(rd.seen.String())
	if _, err := master.WriteString("jobs; echo LISTE-ENDE\n"); err != nil {
		t.Fatal(err)
	}
	rd.until(t, 5*time.Second, regexp.MustCompile(`LISTE-ENDE`))
	if tail := rd.seen.String()[before:]; strings.Contains(tail, "[1]") {
		t.Fatalf("a finished job stayed in the list: %q", tail)
	}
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
