//go:build linux && arm64

package tracedeps

import "golang.org/x/sys/unix"

// pathArgs maps the syscall numbers this command knows, for arm64. The numbers
// come from unix.SYS_*, so there is one table per architecture, not one per
// kernel. arm64 never had the calls without the dirfd: no open, no stat, no
// unlink, no utimes - those names do not exist as constants here, and the
// *at form covers them (checked against zsysnum_linux_arm64.go, 09.12.2026).
var pathArgs = map[int]pathArg{
	unix.SYS_OPENAT:            {[]int{1}, use},
	unix.SYS_OPENAT2:           {[]int{1}, use},
	unix.SYS_EXECVE:            {[]int{0}, use},
	unix.SYS_EXECVEAT:          {[]int{1}, use},
	unix.SYS_READLINKAT:        {[]int{1}, use},
	unix.SYS_NEWFSTATAT:        {[]int{1}, probe},
	unix.SYS_STATX:             {[]int{1}, probe},
	unix.SYS_FACCESSAT:         {[]int{1}, probe},
	unix.SYS_FACCESSAT2:        {[]int{1}, probe},
	unix.SYS_CHDIR:             {[]int{0}, probe},
	unix.SYS_MKDIRAT:           {[]int{1}, probe},
	unix.SYS_UNLINKAT:          {[]int{1}, probe},
	unix.SYS_RENAMEAT:          {[]int{1, 3}, probe},
	unix.SYS_RENAMEAT2:         {[]int{1, 3}, probe},
	unix.SYS_LINKAT:            {[]int{1, 3}, probe},
	unix.SYS_SYMLINKAT:         {[]int{0, 2}, probe},
	unix.SYS_FCHMODAT:          {[]int{1}, probe},
	unix.SYS_FCHOWNAT:          {[]int{1}, probe},
	unix.SYS_TRUNCATE:          {[]int{0}, probe},
	unix.SYS_UTIMENSAT:         {[]int{1}, probe},
	unix.SYS_STATFS:            {[]int{0}, probe},
	unix.SYS_INOTIFY_ADD_WATCH: {[]int{1}, probe},
}

// syscallNo is the syscall the traced process is stopped in: arm64 keeps it in
// x8, the indirect result register of the ABI.
func syscallNo(regs *unix.PtraceRegs) int { return int(regs.Regs[8]) }

// syscallArgs are the six argument registers in calling order: x0 to x5.
func syscallArgs(regs *unix.PtraceRegs) [6]uint64 {
	return [6]uint64{regs.Regs[0], regs.Regs[1], regs.Regs[2], regs.Regs[3], regs.Regs[4], regs.Regs[5]}
}
