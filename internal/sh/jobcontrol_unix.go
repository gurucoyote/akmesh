//go:build !windows

package sh

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strconv"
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
		jobs.add(pid, pgid, name, foreground)
		if !foreground {
			return
		}
		_ = setForegroundGroup(fd, pgid)
	}
	done := func(pid int, stopped bool) {
		_ = setForegroundGroup(fd, shellPgid)
		if stopped {
			jobs.markStopped(pid)
			return
		}
		jobs.removeByPid(pid)
	}
	resume := func(name string, args []string) int {
		j, err := jobs.lookup(args)
		if err != nil || j == nil {
			fmt.Fprintf(stderr, "%s: %v\n", name, err)
			return 2
		}
		if name == "bg" {
			if err := unix.Kill(-j.pgid, unix.SIGCONT); err != nil {
				fmt.Fprintf(stderr, "bg: %v\n", err)
				return 1
			}
			jobs.setRunning(j, false)
			fmt.Fprintf(stderr, "[%d]+ %s &\n", j.num, j.name)
			return 0
		}
		// fg: the job gets the terminal back, runs on, and is waited for again.
		jobs.setRunning(j, true)
		fmt.Fprintf(stderr, "%s\n", j.name)
		_ = setForegroundGroup(fd, j.pgid)
		if err := unix.Kill(-j.pgid, unix.SIGCONT); err != nil {
			_ = setForegroundGroup(fd, shellPgid)
			fmt.Fprintf(stderr, "fg: %v\n", err)
			return 1
		}
		st, stopped, werr := waitGroup(j.pgid)
		_ = setForegroundGroup(fd, shellPgid)
		switch {
		case werr != nil:
			jobs.remove(j)
			return 1
		case stopped:
			fmt.Fprintf(stderr, "[%d]+  Stopped                 %s\n", j.num, j.name)
			return 148
		}
		jobs.remove(j)
		return exitCodeOf(st)
	}
	stop := func(pid int, name string) {
		// The line bash prints, so a reader recognises it without learning
		// something new: [1]+  Stopped                 sleep 30
		if n := jobs.number(pid); n > 0 {
			fmt.Fprintf(stderr, "[%d]+  Stopped                 %s\n", n, name)
		}
	}
	list := func(args []string) int {
		// The shell owns the list, so jobs shows stopped programs too - the
		// interpreter never had those (acmesh-1255).
		for _, line := range jobs.lines() {
			fmt.Fprintln(stderr, line)
		}
		return 0
	}
	return []interp.RunnerOption{
		interp.JobControl(true),
		interp.JobHooks(start, done),
		interp.JobStopHook(stop),
		interp.JobResumeHook(resume),
		interp.JobListHook(list),
	}
}

// job is one program the shell started, as far as fg and bg need it.
type job struct {
	num        int
	pid        int
	pgid       int
	name       string
	stopped    bool
	foreground bool
}

// jobTable numbers the jobs the shell started and finds them again for fg and
// bg. Numbers are the order of start, like bash.
type jobTable struct {
	mu    sync.Mutex
	next  int
	byNum map[int]*job
	byPid map[int]*job
}

func (t *jobTable) add(pid, pgid int, name string, foreground bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.byPid == nil {
		t.byPid = make(map[int]*job)
		t.byNum = make(map[int]*job)
	}
	if _, ok := t.byPid[pid]; ok {
		return
	}
	t.next++
	j := &job{num: t.next, pid: pid, pgid: pgid, name: name, foreground: foreground}
	t.byNum[j.num] = j
	t.byPid[pid] = j
}

// number returns the job number of pid, or 0 when the shell does not know it.
func (t *jobTable) number(pid int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	if j, ok := t.byPid[pid]; ok {
		return j.num
	}
	return 0
}

// markStopped notes the stop and returns the job number, or 0 when unknown.
func (t *jobTable) markStopped(pid int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	j, ok := t.byPid[pid]
	if !ok {
		return 0
	}
	j.stopped = true
	return j.num
}

// setRunning puts the job back to running, in the foreground or behind.
func (t *jobTable) setRunning(j *job, foreground bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	j.stopped = false
	j.foreground = foreground
}

// lines renders the list the way bash prints it: number, marker, state, command.
func (t *jobTable) lines() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	nums := make([]int, 0, len(t.byNum))
	for n := range t.byNum {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	out := make([]string, 0, len(nums))
	for i, n := range nums {
		j := t.byNum[n]
		marker := " "
		switch i {
		case len(nums) - 1:
			marker = "+"
		case len(nums) - 2:
			marker = "-"
		}
		state, name := "Running", j.name
		if j.stopped {
			state = "Stopped"
		} else if !j.foreground {
			name += " &"
		}
		out = append(out, fmt.Sprintf("[%d]%s  %-24s%s", j.num, marker, state, name))
	}
	return out
}

func (t *jobTable) removeByPid(pid int) {
	t.mu.Lock()
	j, ok := t.byPid[pid]
	t.mu.Unlock()
	if ok {
		t.remove(j)
	}
}

func (t *jobTable) remove(j *job) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.byNum, j.num)
	delete(t.byPid, j.pid)
}

// lookup finds the job a spec names. No argument, "%%" and "%+" mean the newest
// job, as in bash; "%N" means job number N.
func (t *jobTable) lookup(args []string) (*job, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(args) == 0 {
		return t.newest(), nil
	}
	spec := args[0]
	switch spec {
	case "%", "%%", "%+":
		return t.newest(), nil
	}
	if len(spec) > 1 && spec[0] == '%' {
		n, err := strconv.Atoi(spec[1:])
		if err == nil {
			if j, ok := t.byNum[n]; ok {
				return j, nil
			}
			return nil, fmt.Errorf("%s: no such job", spec)
		}
	}
	// A command name or a pid is not something this shell ever promised to
	// support; say so instead of guessing.
	return nil, fmt.Errorf("%s: no such job", spec)
}

// newest must be called with the lock held.
func (t *jobTable) newest() *job {
	var newest *job
	for _, j := range t.byNum {
		if newest == nil || j.num > newest.num {
			newest = j
		}
	}
	return newest
}

// exitCodeOf turns a reaped wait status into a shell exit status.
func exitCodeOf(st syscall.WaitStatus) int {
	switch {
	case st.Exited():
		return st.ExitStatus()
	case st.Signaled():
		return 128 + int(st.Signal())
	}
	return 0
}

// waitGroup waits for the job's whole process group, the way a foreground job
// ends. A stop is reported without reaping, so fg can be run again.
func waitGroup(pgid int) (syscall.WaitStatus, bool, error) {
	var st syscall.WaitStatus
	for {
		_, err := syscall.Wait4(-pgid, &st, syscall.WUNTRACED, nil)
		switch {
		case err == syscall.EINTR:
			continue
		case err != nil:
			return st, false, err
		case st.Stopped():
			return st, true, nil
		}
		return st, false, nil
	}
}
