//go:build linux && (amd64 || arm64)

// Command tracedeps lists the files a program needs while it runs, by tracing
// its syscalls. It answers "what has to go into a distroless image" directly
// instead of reading a trace text (acmesh-n0p).
//
// The tracer is our own, about two hundred lines over x/sys/unix. u-root ships
// one, but importing it would pull the whole module into our dependency graph
// for one command. The register layout and the syscall table differ per
// architecture and live in tracedeps_linux_amd64.go and tracedeps_linux_arm64.go.
package tracedeps

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// kind separates the syscalls that use a file from the ones that only look
// whether it exists. A PATH search asks about /usr/bin/cat on the way to the
// real binary; that is not a file the image needs.
type kind int

const (
	use kind = iota
	probe
)

// pathArg says which arguments of a syscall hold a path.
type pathArg struct {
	idx  []int
	kind kind
}

// skipPrefixes are the paths that say nothing about what has to be copied: the
// kernel's own windows and device nodes.
var skipPrefixes = []string{"/proc", "/sys", "/dev"}

const usage = `usage: tracedeps [-probes] PROG [ARG...]

Runs PROG under ptrace and prints the files it opened or executed, one per
line, sorted and without duplicates. Relative paths are resolved against the
working directory of the process that used them.

  -probes   also print the paths that were only asked about (stat, access),
            which is what a PATH search does on the way to the real binary
  -closure  also print the files no syscall names although nothing starts
            without them: the ELF interpreter and the target of a symlink
            (libfoo.so.1 -> libfoo.so.1.2.3)
  -o FILE   also write the report to FILE: every path as it is first seen, so a
            killed run keeps what it had, and at the end the sorted list under
            a line that says the run finished
  -progress print a line every two seconds to stderr: syscall stops so far,
            paths so far, elapsed time. A traced run of a multi-threaded
            program is slow, and without this the difference between slow and
            stuck is a guess.
`

// Run traces argv and prints the paths it touched. The program's own output
// goes through unchanged, so a script can see both.
func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	showProbes := false
	doClosure := false
	showProgress := false
	reportPath := ""
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-o" || args[0] == "--report" {
			if len(args) < 2 {
				fmt.Fprintf(stderr, "tracedeps: %s needs a file\n%s", args[0], usage)
				return 2
			}
			reportPath = args[1]
			args = args[2:]
			continue
		}
		switch args[0] {
		case "-probes", "--probes":
			showProbes = true
		case "-closure", "--closure":
			doClosure = true
		case "-progress", "--progress":
			showProgress = true
		case "-h", "--help":
			fmt.Fprint(stderr, usage)
			return 0
		default:
			fmt.Fprintf(stderr, "tracedeps: unknown option %s\n%s", args[0], usage)
			return 2
		}
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}

	paths := map[string]struct{}{}
	found := map[string]bool{}

	// The program itself is the one execve the tracer never sees: the child
	// stops at the exec event, not at a syscall pair (the gap the earlier
	// report on the tracer noted). So it is added from the command line.
	prog := args[0]
	if p, err := exec.LookPath(prog); err == nil {
		prog = p
	}
	if abs, err := filepath.Abs(prog); err == nil {
		paths[abs] = struct{}{}
		found[abs] = true
	}

	var report *os.File
	if reportPath != "" {
		f, err := os.OpenFile(reportPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			fmt.Fprintf(stderr, "tracedeps: %v\n", err)
			return 1
		}
		defer f.Close()
		report = f
	}

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &unix.SysProcAttr{Ptrace: true}

	code := 0
	if err := trace(cmd, paths, found, report, showProgress, stderr); err != nil {
		fmt.Fprintf(stderr, "tracedeps: %v\n", err)
		code = 1
	}

	list := make([]string, 0, len(paths))
	for p := range paths {
		if skip(p) {
			continue
		}
		if !showProbes && !found[p] {
			continue
		}
		list = append(list, p)
	}
	sort.Strings(list)
	if doClosure {
		list = closure(list)
	}
	for _, p := range list {
		fmt.Fprintln(stdout, p)
	}
	if report != nil {
		// The line above the list is the reader's only way to tell a complete
		// report from a run that was killed before it could write this part.
		fmt.Fprintf(report, "# tracedeps: run finished, %d paths\n", len(list))
		for _, p := range list {
			fmt.Fprintln(report, p)
		}
	}
	return code
}

// trace runs cmd under ptrace and collects the paths of its syscalls, including
// those of every child it forks. A path counts as found when at least one
// syscall used it; syscalls that only look at it leave it out of found.
func trace(cmd *exec.Cmd, paths map[string]struct{}, found map[string]bool, report *os.File, showProgress bool, stderr *os.File) error {
	// ptrace events belong to the thread that started the child.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := cmd.Start(); err != nil {
		return err
	}
	first := cmd.Process.Pid

	var ws unix.WaitStatus
	if _, err := unix.Wait4(first, &ws, 0, nil); err != nil {
		return err
	}
	const opts = unix.PTRACE_O_TRACESYSGOOD | unix.PTRACE_O_TRACEFORK |
		unix.PTRACE_O_TRACEVFORK | unix.PTRACE_O_TRACECLONE
	if err := unix.PtraceSetOptions(first, opts); err != nil {
		return err
	}
	// The child waits in its first stop until it is continued.
	if err := unix.PtraceSyscall(first, 0); err != nil {
		return err
	}

	var stops int
	started := time.Now()
	lastProgress := started

	for {
		pid, err := unix.Wait4(-1, &ws, unix.WALL, nil)
		if err == unix.ECHILD {
			return nil
		}
		if err != nil {
			return err
		}
		if !ws.Stopped() {
			continue
		}
		if showProgress {
			stops++
			if now := time.Now(); now.Sub(lastProgress) >= 2*time.Second {
				lastProgress = now
				fmt.Fprintf(stderr, "tracedeps: %d syscall stops, %d paths, %s elapsed\n",
					stops, len(paths), now.Sub(started).Round(time.Second))
			}
		}

		sig := ws.StopSignal()
		cause := ws.TrapCause()
		deliver := 0
		switch {
		case sig == unix.SIGTRAP|0x80:
			// A syscall stop. The arguments are read on enter and on exit:
			// the exit stop repeats them in the same registers, and reading
			// both keeps this right when a stop is missing, which is what
			// fork and exec do. Duplicates land in the same map entry.
			collect(pid, paths, found, report)
		case sig == unix.SIGTRAP && (cause == unix.PTRACE_EVENT_FORK ||
			cause == unix.PTRACE_EVENT_VFORK ||
			cause == unix.PTRACE_EVENT_CLONE):
			// fork, vfork and clone report an event instead of an exit stop.
			// The new child is stopped and shows up in the next wait, so
			// there is nothing to do here beyond letting both run.
		case sig != unix.SIGTRAP && sig != unix.SIGSTOP:
			// The program's own signal. The tracer holds it until it passes it
			// on; swallowed, a crash repeats for ever and kill does nothing.
			// SIGSTOP is how a new child reports in.
			deliver = int(sig)
		}
		if err := unix.PtraceSyscall(pid, deliver); err != nil && err != unix.ESRCH {
			return err
		}
	}
}

// collect reads the arguments of the syscall the process is stopped in and
// keeps the ones that name a file.
func collect(pid int, paths map[string]struct{}, found map[string]bool, report *os.File) {
	var regs unix.PtraceRegs
	if err := unix.PtraceGetRegs(pid, &regs); err != nil {
		return
	}
	arg, ok := pathArgs[syscallNo(&regs)]
	if !ok {
		return
	}
	args := syscallArgs(&regs)
	for _, i := range arg.idx {
		addr := uintptr(args[i])
		if addr == 0 {
			continue
		}
		name := readString(pid, addr)
		if name == "" {
			continue
		}
		base := "cwd"
		if fd := int32(args[0]); arg.kind == use && i == 1 && fd >= 0 {
			// openat and its kind: relative to an open directory.
			base = fmt.Sprintf("fd/%d", fd)
		}
		p := resolve(pid, name, base)
		if _, seen := paths[p]; !seen {
			paths[p] = struct{}{}
			// A report file is written as the paths come in, one unbuffered
			// write per line, so that a killed or crashed run still leaves what
			// it had seen (acmesh-vt19). The filters apply as they do at the
			// end, or a run would fill the file with /proc noise.
			if report != nil && !skip(p) {
				fmt.Fprintln(report, p)
			}
		}
		if arg.kind == use {
			found[p] = true
		}
	}
}

// readString reads a NUL-terminated string out of the traced process with
// PTRACE_PEEKDATA. Reading /proc/<pid>/mem returned EIO on pages of a child
// that had just been forked, which is exactly where the interesting paths are
// (acmesh-n0p).
func readString(pid int, addr uintptr) string {
	var buf []byte
	word := make([]byte, 8)
	for len(buf) < unix.PathMax {
		n, err := unix.PtracePeekData(pid, addr+uintptr(len(buf)), word)
		if err != nil || n == 0 {
			break
		}
		for _, b := range word[:n] {
			if b == 0 {
				if plausible(buf) {
					return string(buf)
				}
				return ""
			}
			buf = append(buf, b)
		}
	}
	if plausible(buf) {
		return string(buf)
	}
	return ""
}

// plausible says whether the bytes look like a name a program would pass, and
// not like a register that happened to hold an address.
func plausible(name []byte) bool {
	if len(name) == 0 || len(name) > unix.PathMax {
		return false
	}
	for _, b := range name {
		if b < 0x20 || b == 0x7f {
			return false
		}
	}
	return true
}

// resolve turns a relative path into an absolute one, using the directory the
// traced process has at this moment: base is "cwd" or "fd/N" below /proc/PID.
func resolve(pid int, name, base string) string {
	if strings.HasPrefix(name, "/") {
		return filepath.Clean(name)
	}
	dir, _ := os.Readlink(fmt.Sprintf("/proc/%d/%s", pid, base))
	if dir == "" {
		return filepath.Clean(name)
	}
	return filepath.Clean(dir + "/" + name)
}

// skip filters the kernel windows: they name a number, not a file to copy.
func skip(p string) bool {
	if p == "" || !strings.HasPrefix(p, "/") {
		return true
	}
	for _, pre := range skipPrefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
	}
	return false
}
