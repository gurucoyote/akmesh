//go:build !windows

package sh

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
	"mvdan.cc/sh/v3/interp"
)

// jobControlTerminal returns the descriptor of the controlling terminal and the
// shell's own process group, but only when the shell may hand the terminal over:
// standard input is a terminal, and this process leads its session.
//
// Without that precondition a handover would be wrong, not merely useless: a
// shell started from an interactive bash shares bash's session and group, and
// taking the terminal from it would break the shell that started us. Job control
// then stays off; jobs and kill %n keep working, because they do not need it
// (acmesh-1255).
func jobControlTerminal(stdin io.Reader) (fd, shellPgid int, ok bool) {
	f, isFile := stdin.(*os.File)
	if !isFile {
		return 0, 0, false
	}
	fd = int(f.Fd())
	if !term.IsTerminal(fd) {
		return 0, 0, false
	}
	sess, err := unix.Getsid(0)
	if err != nil || sess != os.Getpid() {
		return 0, 0, false
	}
	return fd, sess, true
}

// setForegroundGroup makes pgid the terminal's foreground process group.
//
// Two things here were measured, not guessed (acmesh-1255):
//   - golang.org/x/sys has no Tcsetpgrp for Linux, and unix.IoctlSetInt answers
//     TIOCSPGRP with ENOTTY although the same request works as a raw call;
//   - taking the terminal back from a background program fails with ENOTTY while
//     a Go signal handler for SIGTTOU is installed. With SIG_IGN around the call
//   - what bash does - it succeeds.
//
// SIG_IGN is inheritable, so it stands only for the duration of this call: no
// child is started in that window, and a child that inherited it would swallow
// the stop it should get.
func setForegroundGroup(fd, pgid int) error {
	signal.Ignore(syscall.SIGTTOU)
	defer signal.Reset(syscall.SIGTTOU)
	v := int32(pgid)
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(unix.TIOCSPGRP), uintptr(unsafe.Pointer(&v)))
	if errno != 0 {
		return errno
	}
	return nil
}

// jobControlOptions starts each external program in its own process group and
// hands the terminal to the foreground one, the way a shell must for Ctrl-C to
// reach the program and not the shell. Returns nil where that cannot hold.
func jobControlOptions(stdin io.Reader, stderr io.Writer) []interp.RunnerOption {
	// Not on by default yet: a program stopped with Ctrl-Z never ends, and Go's
	// os/exec cannot be told to report a stop, so the shell would wait for an
	// exit that does not come. Until the stop is handled (step 4 of
	// acmesh-1255) the handover is opt-in, and the default stays as it was.
	if os.Getenv("AKMESH_JOB_CONTROL") != "1" {
		return nil
	}
	fd, shellPgid, ok := jobControlTerminal(stdin)
	if !ok {
		return nil
	}
	jobs := &jobTable{}
	start := func(pid, pgid int, foreground bool, name string) {
		jobs.add(pid, pgid, name)
		if !foreground {
			return
		}
		_ = setForegroundGroup(fd, pgid)
	}
	done := func(pgid int) {
		_ = setForegroundGroup(fd, shellPgid)
	}
	stop := func(pid int, name string) {
		// The line bash prints, so a reader recognises it without learning
		// something new: [1]+  Stopped                 sleep 30
		if n := jobs.number(pid); n > 0 {
			fmt.Fprintf(stderr, "[%d]+  Stopped                 %s\n", n, name)
		}
	}
	return []interp.RunnerOption{
		interp.JobControl(true),
		interp.JobHooks(start, done),
		interp.JobStopHook(stop),
	}
}

// jobTable numbers the jobs the shell started, so a stopped one can be named the
// way bash names it. It is small on purpose: the number is the order of start,
// and the entry lives as long as the program runs.
type jobTable struct {
	mu    sync.Mutex
	next  int
	byPid map[int]int
}

func (t *jobTable) add(pid, pgid int, name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.byPid == nil {
		t.byPid = make(map[int]int)
	}
	if _, ok := t.byPid[pid]; ok {
		return
	}
	t.next++
	t.byPid[pid] = t.next
}

// number returns the job number of pid, or 0 when the shell does not know it.
func (t *jobTable) number(pid int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.byPid[pid]
}
