//go:build !windows

// Package akinit is init as PID 1 in a container: it starts the services from
// /etc/inittab, reaps every orphan, forwards SIGTERM to its children and ends
// when the last service does (acmesh-b97).
//
// Why our own and not u-root's init: that one runs a command list once and then
// waits for orphans at exit. As PID 1 it never reaps during the run (finished
// children stay as Z lines), it ignores SIGTERM - the kernel gives PID 1 the
// default action "ignore" - so `docker stop` runs into its 10 second timeout,
// and it has no way to restart a service. Those three are exactly what a
// container needs.
//
// What this does NOT do: capture the children's output (that is acmesh-17s), no
// getty handling (acmesh-bu1), no runlevels, no syslog, no mount of /proc.
package akinit

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gurucoyote/akmesh/internal/supervise"
)

// action is the inittab action, the subset BusyBox understands and a container
// uses.
type action string

const (
	// sysinit runs before anything else and is waited for, in file order.
	sysinit action = "sysinit"
	// wait runs after sysinit and is waited for.
	wait action = "wait"
	// once runs after sysinit, not waited for.
	once action = "once"
	// respawn is restarted whenever it ends.
	respawn action = "respawn"
	// shutdown runs on SIGTERM after the other services were stopped.
	shutdown action = "shutdown"
)

// entry is one line of /etc/inittab.
type entry struct {
	ID      string // first field, kept for messages only
	Action  action
	Command string
	Line    int
	// Args is the command line init was given itself: run as it is, because
	// joining the words for a shell would lose their quoting.
	Args []string
}

// ParseInittab reads the BusyBox format:
//
//	id:runlevels:action:command
//
// Runlevels are accepted and ignored: a container has one. Comments start with
// "#", empty lines and lines without a command are skipped, and an unknown
// action is an error that names the line - a service that is silently not
// started is the kind of failure this project treats as a defect.
func ParseInittab(r io.Reader) ([]entry, error) {
	var out []entry
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		fields := strings.SplitN(text, ":", 4)
		if len(fields) != 4 {
			return nil, fmt.Errorf("line %d: expected id:runlevels:action:command, got %q", line, text)
		}
		act := action(strings.TrimSpace(fields[2]))
		command := strings.TrimSpace(fields[3])
		switch act {
		case sysinit, wait, once, respawn, shutdown:
		default:
			return nil, fmt.Errorf("line %d: unknown action %q (known: sysinit, wait, once, respawn, shutdown)", line, act)
		}
		if command == "" {
			return nil, fmt.Errorf("line %d: no command", line)
		}
		out = append(out, entry{ID: strings.TrimSpace(fields[0]), Action: act, Command: command, Line: line})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// child is one running service.
type child struct {
	pid   int
	ent   entry
	cmd   *exec.Cmd
	pipes *supervise.Pipes
	start time.Time
	// seq is the start order; init's exit status belongs to the service that
	// started last among those that ended (acmesh-mwnr).
	seq int
}

// Runner is the init. The syscalls and the clock are fields so that the tests can
// drive respawn, reaping and shutdown without being PID 1.
type Runner struct {
	Entries []entry
	Stdout  io.Writer
	Stderr  io.Writer
	// Grace is how long a SIGTERM may take before SIGKILL. The container
	// runtime's stop timeout is 10s by default; 3s leaves room for it.
	Grace time.Duration
	// RespawnDelay is the pause before a service is started again; it grows
	// when a service keeps dying at once, up to RespawnMax.
	RespawnDelay time.Duration
	RespawnMax   time.Duration
	// Mode is how a service's output is handled: pass through and forward to
	// syslog (default), forward only, or pass only. AKMESH_SUPERVISE switches it.
	Mode supervise.Mode
	// Sink is the syslog endpoint; nil means the output is only passed through.
	Sink supervise.Sink

	now   func() time.Time
	spawn func(entry) (*exec.Cmd, error)
	kill  func(pid int, sig syscall.Signal) error
	sleep func(time.Duration)

	mu       sync.Mutex
	children map[int]*child
	// fastFails and retryAt go by the line in the table: two lines may carry
	// the same command.
	fastFails map[int]int
	retryAt   map[int]time.Time
	stopping  bool
	// output is every reader of a service's output that is still busy.
	output sync.WaitGroup
	// seq numbers the starts, and exitSeq/exitCode remember which service ended
	// last in start order. Services that end at the same moment are otherwise
	// unordered, and init's status must not depend on the kernel's good will
	// (acmesh-mwnr).
	seq      int
	exitSeq  int
	exitCode int
}

// New returns a runner with the real syscalls and a 3 second grace.
func New(entries []entry, stdout, stderr io.Writer) *Runner {
	r := &Runner{
		Entries:      entries,
		Stdout:       stdout,
		Stderr:       stderr,
		Grace:        3 * time.Second,
		RespawnDelay: 100 * time.Millisecond,
		RespawnMax:   5 * time.Second,
		now:          time.Now,
		spawn:        defaultSpawn(stdout, stderr),
		kill:         syscall.Kill,
		sleep:        time.Sleep,
		children:     map[int]*child{},
		fastFails:    map[int]int{},
		retryAt:      map[int]time.Time{},
	}
	if mode, err := supervise.ModeFromEnv(); err == nil {
		r.Mode = mode
	} else {
		fmt.Fprintf(stderr, "init: %v; using dup\n", err)
	}
	r.Sink = syslogSink()
	return r
}

// defaultSpawn starts a command through /bin/sh, the way inittab lines are
// meant (one line, own arguments, no shell parsing surprises).
func defaultSpawn(stdout, stderr io.Writer) func(entry) (*exec.Cmd, error) {
	return func(e entry) (*exec.Cmd, error) {
		cmd := exec.Command("/bin/sh", "-c", e.Command)
		if len(e.Args) > 0 {
			cmd = exec.Command(e.Args[0], e.Args[1:]...)
		}
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		// Own session, and with it an own process group: a shutdown signal
		// reaches the whole pipeline, a shell that ignores SIGTERM does not
		// keep the group alive alone, and getty can take its terminal.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		return cmd, nil
	}
}

// Run is the loop: sysinit, then the long-running services, then reap until
// nothing is left or a signal ends it.
// Run starts the services and returns when none is left (unless one respawns).
// The status is the one of the service that started last among those that ended;
// the time order in which children end is not a rule - three services that end at
// once would otherwise decide it by accident (acmesh-mwnr).
func (r *Runner) Run() int {
	if os.Getpid() != 1 {
		fmt.Fprintf(r.Stderr, "init: not PID 1 (pid %d); signals of children still arrive here, but orphans are adopted by whoever is PID 1\n", os.Getpid())
	}

	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGCHLD, syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGHUP)
	defer signal.Stop(sigs)
	defer r.drain()

	// sysinit and wait entries run in file order and are waited for; a failure
	// is reported but does not stop the others (BusyBox behaves the same).
	for _, e := range r.Entries {
		if e.Action != sysinit && e.Action != wait {
			continue
		}
		if code := r.runAndWait(e); code != 0 {
			fmt.Fprintf(r.Stderr, "init: %s (%s) ended with exit %d\n", e.Command, e.Action, code)
		}
	}

	// once and respawn: started, not waited for.
	for _, e := range r.Entries {
		if e.Action != once && e.Action != respawn {
			continue
		}
		if err := r.start(e); err != nil {
			fmt.Fprintf(r.Stderr, "init: cannot start %q: %v\n", e.Command, err)
		}
	}

	for {
		r.mu.Lock()
		running := len(r.children)
		wantRespawn := r.hasAction(respawn)
		r.mu.Unlock()
		if running == 0 && !wantRespawn {
			r.mu.Lock()
			code := r.exitCode
			r.mu.Unlock()
			return code
		}

		select {
		case sig := <-sigs:
			switch sig {
			case syscall.SIGCHLD:
				r.reapAll()
			case syscall.SIGHUP:
				// Nothing to reload, but unhandled it would end the Go runtime,
				// and with it the container.
			default:
				// PID 1 ignores SIGTERM by default; forwarding it is the
				// whole point of this program in a container.
				return r.shutdown()
			}
		default:
			// No signal at hand: sleep a little so the loop does not spin,
			// then reap whatever ended and start missing respawn services -
			// a service whose start failed once must not end the loop, and it
			// must not spin either.
			r.sleep(20 * time.Millisecond)
			r.reapAll()
			r.ensureRespawn()
		}
	}
}

// shutdown forwards SIGTERM to every child, waits at most Grace and then kills.
// The shutdown entries run afterwards, before init returns.
func (r *Runner) shutdown() int {
	r.mu.Lock()
	r.stopping = true
	pids := make([]int, 0, len(r.children))
	for pid := range r.children {
		pids = append(pids, pid)
	}
	r.mu.Unlock()
	sort.Ints(pids)

	for _, pid := range pids {
		if err := r.kill(-pid, syscall.SIGTERM); err != nil {
			_ = r.kill(pid, syscall.SIGTERM)
		}
	}
	deadline := r.now().Add(r.Grace)
	for r.now().Before(deadline) {
		if r.countChildren() == 0 {
			break
		}
		r.sleep(20 * time.Millisecond)
		r.reapAll()
	}
	r.mu.Lock()
	left := make([]int, 0, len(r.children))
	for pid := range r.children {
		left = append(left, pid)
	}
	r.mu.Unlock()
	for _, pid := range left {
		_ = r.kill(-pid, syscall.SIGKILL)
		_ = r.kill(pid, syscall.SIGKILL)
	}
	// Give the kernel a moment to hand the deaths back.
	for i := 0; i < 50 && r.countChildren() > 0; i++ {
		r.sleep(20 * time.Millisecond)
		r.reapAll()
	}
	for _, e := range r.Entries {
		if e.Action == shutdown {
			if code := r.runAndWait(e); code != 0 {
				fmt.Fprintf(r.Stderr, "init: %s (shutdown) ended with exit %d\n", e.Command, code)
			}
		}
	}
	return 0
}

// start launches one service and remembers it.
func (r *Runner) start(e entry) error {
	cmd, err := r.spawn(e)
	if err != nil {
		return err
	}
	pipes, err := supervise.Attach(cmd, supervise.Config{
		Mode: r.Mode, Sink: r.Sink, Tag: tagFor(e.Command), Out: r.Stdout, Err: r.Stderr,
	})
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		pipes.Abort()
		return err
	}
	pipes.AfterStart()
	r.follow(pipes)
	r.mu.Lock()
	r.seq++
	r.children[cmd.Process.Pid] = &child{pid: cmd.Process.Pid, ent: e, cmd: cmd, pipes: pipes, start: r.now(), seq: r.seq}
	r.mu.Unlock()
	return nil
}

// follow keeps count of a service's output readers. They end at EOF, which comes
// with the last process that holds the pipe; nobody waits for them in the loop.
func (r *Runner) follow(pipes *supervise.Pipes) {
	r.output.Add(1)
	go func() {
		pipes.Wait()
		r.output.Done()
	}()
}

// drain lets the readers write out the last lines before init ends. Bounded,
// because a daemon that outlives its service holds the pipe open.
func (r *Runner) drain() {
	done := make(chan struct{})
	go func() {
		r.output.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
	}
}

// tagFor is the syslog tag of a service: the program it runs, not the whole
// command line, so logread shows "ticker" and not "sh -c while true; do ...".
func tagFor(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "init"
	}
	first := filepath.Base(fields[0])
	switch first {
	case "sh", "/bin/sh", "bash":
		// "sh -c 'ticker arg'" - the interesting name is inside.
		for i, f := range fields {
			if f == "-c" && i+1 < len(fields) {
				inner := strings.Fields(strings.Trim(fields[i+1], "\"'"))
				if len(inner) > 0 {
					return filepath.Base(inner[0])
				}
			}
		}
	}
	return first
}

// syslogSink opens /dev/log when it exists. Without a daemon the output is still
// passed through - the supervisor never becomes the reason a service fails.
func syslogSink() supervise.Sink {
	// Always created: syslogd is usually started BY init, so the socket does not
	// exist yet. The sink connects on its first line and a missing daemon only
	// costs the lines it cannot take, never a service.
	s := supervise.NewSyslogSink("/dev/log", "init", 1024)
	_ = s.Start()
	return s
}

// runAndWait starts a service and waits for that one pid, at most until it ends.
// It does not wait for the output: a daemon the script left behind holds the
// pipe, and the services after it would never start.
func (r *Runner) runAndWait(e entry) int {
	cmd, err := r.spawn(e)
	if err != nil {
		fmt.Fprintf(r.Stderr, "init: cannot start %q: %v\n", e.Command, err)
		return 1
	}
	pipes, err := supervise.Attach(cmd, supervise.Config{
		Mode: r.Mode, Sink: r.Sink, Tag: tagFor(e.Command), Out: r.Stdout, Err: r.Stderr,
	})
	if err == nil {
		err = cmd.Start()
		pipes.AfterStart()
		r.follow(pipes)
	}
	if err != nil {
		fmt.Fprintf(r.Stderr, "init: cannot start %q: %v\n", e.Command, err)
		return 1
	}
	if err := cmd.Wait(); err != nil && cmd.ProcessState == nil {
		return 1
	}
	return exitCode(cmd.ProcessState.Sys().(syscall.WaitStatus))
}

// reapAll collects every finished child without blocking and restarts the
// respawn ones. It reports the last exit code it saw.
func (r *Runner) reapAll() (int, bool) {
	seen := false
	for {
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
		if err != nil || pid <= 0 {
			r.mu.Lock()
			code := r.exitCode
			if !seen {
				code = 0
			}
			r.mu.Unlock()
			return code, seen
		}
		seen = true
		r.mu.Lock()
		c, known := r.children[pid]
		delete(r.children, pid)
		stopping := r.stopping
		if known && c.seq > r.exitSeq {
			// The service that started last decides the status, no matter in
			// which order the kernel reports the endings.
			r.exitSeq, r.exitCode = c.seq, exitCode(status)
		}
		r.mu.Unlock()
		if !known {
			// An adopted orphan: reaping it is the duty, nothing to restart.
			continue
		}
		if !stopping && c.ent.Action == respawn {
			r.noteExit(c)
		}
		if !stopping {
			fmt.Fprintf(r.Stderr, "init: %s exited with %d\n", c.ent.Command, exitCode(status))
		}
	}
}

// noteExit records whether a respawn service died immediately, which makes
// ensureRespawn wait longer before starting it again - a fork bomb is worse than
// a dead service. The start itself happens there, not in the reaper.
func (r *Runner) noteExit(c *child) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.now().Sub(c.start) < time.Second {
		r.backOff(c.ent)
		return
	}
	delete(r.fastFails, c.ent.Line)
}

// backOff sets the time before which a failed service is not started again. The
// first retry is not held back, which keeps the image probe fast. r.mu is held.
func (r *Runner) backOff(e entry) {
	r.fastFails[e.Line]++
	n := r.fastFails[e.Line]
	if n == 1 {
		return
	}
	delay := r.RespawnDelay
	for i := 1; i < n && delay < r.RespawnMax; i++ {
		delay *= 2
	}
	r.retryAt[e.Line] = r.now().Add(min(delay, r.RespawnMax))
}

// ensureRespawn starts every respawn service that has no live child and whose
// pause is over. It never sleeps itself: one broken service would hold up the
// others and a SIGTERM.
func (r *Runner) ensureRespawn() {
	r.mu.Lock()
	alive := map[int]bool{}
	for _, c := range r.children {
		alive[c.ent.Line] = true
	}
	r.mu.Unlock()
	for _, e := range r.Entries {
		if e.Action != respawn || alive[e.Line] || r.now().Before(r.retryAt[e.Line]) {
			continue
		}
		if err := r.start(e); err != nil {
			fmt.Fprintf(r.Stderr, "init: cannot start %q: %v\n", e.Command, err)
			r.mu.Lock()
			r.backOff(e)
			r.mu.Unlock()
		}
	}
}

func (r *Runner) hasAction(a action) bool {
	for _, e := range r.Entries {
		if e.Action == a {
			return true
		}
	}
	return false
}

func (r *Runner) countChildren() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.children)
}

func exitCode(status syscall.WaitStatus) int {
	if status.Exited() {
		return status.ExitStatus()
	}
	if status.Signaled() {
		return 128 + int(status.Signal())
	}
	return 0
}

// Run is the command entry point: parse the file, run, and return the code.
//
//	init [-c /etc/inittab] [command...]
//
// Without a file it runs the commands from the argument list once and returns
// their status - that is the honest answer for a container that was started with
// "init /bin/sh" and has no configuration.
func Run(name string, args []string, stdout, stderr io.Writer) int {
	path := "/etc/inittab"
	var command []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-h" || a == "--help":
			fmt.Fprintf(stdout, "usage: %s [-c INITTAB] [command...]\n", name)
			fmt.Fprintln(stdout, "  -c FILE   init table (default /etc/inittab)")
			fmt.Fprintln(stdout, "  actions: sysinit, wait, once, respawn, shutdown")
			fmt.Fprintln(stdout, "  without a table the given command runs once and its status is returned")
			return 0
		case a == "-c":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "%s: -c needs a file\n", name)
				return 2
			}
			i++
			path = args[i]
		case strings.HasPrefix(a, "-c"):
			path = strings.TrimPrefix(a, "-c")
		default:
			command = append(command, args[i:]...)
			i = len(args)
		}
	}

	f, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(stderr, "%s: %v\n", name, err)
			return 1
		}
		if len(command) == 0 {
			fmt.Fprintf(stderr, "%s: no %s and no command given\n", name, path)
			return 2
		}
		entries := []entry{{ID: "cmd", Action: once, Command: strings.Join(command, " "), Args: command}}
		return New(entries, stdout, stderr).Run()
	}
	defer f.Close()
	entries, err := ParseInittab(f)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s: %v\n", name, path, err)
		return 1
	}
	if len(entries) == 0 {
		fmt.Fprintf(stderr, "%s: %s: no service\n", name, path)
		return 1
	}
	return New(entries, stdout, stderr).Run()
}

// String makes the entries readable in a test failure.
func (e entry) String() string {
	return strconv.Itoa(e.Line) + ":" + e.ID + ":" + string(e.Action) + ":" + e.Command
}
