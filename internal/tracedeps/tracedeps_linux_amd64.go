//go:build linux && amd64

package tracedeps

import "golang.org/x/sys/unix"

// pathArgs maps the syscall numbers this command knows, for amd64. The numbers
// come from unix.SYS_*, so there is one table per architecture, not one per
// kernel. amd64 still has the calls without the dirfd (open, stat, unlink).
var pathArgs = map[int]pathArg{
	unix.SYS_OPEN:              {[]int{0}, use},
	unix.SYS_OPENAT:            {[]int{1}, use},
	unix.SYS_OPENAT2:           {[]int{1}, use},
	unix.SYS_EXECVE:            {[]int{0}, use},
	unix.SYS_EXECVEAT:          {[]int{1}, use},
	unix.SYS_READLINK:          {[]int{0}, use},
	unix.SYS_READLINKAT:        {[]int{1}, use},
	unix.SYS_STAT:              {[]int{0}, probe},
	unix.SYS_LSTAT:             {[]int{0}, probe},
	unix.SYS_NEWFSTATAT:        {[]int{1}, probe},
	unix.SYS_STATX:             {[]int{1}, probe},
	unix.SYS_ACCESS:            {[]int{0}, probe},
	unix.SYS_FACCESSAT:         {[]int{1}, probe},
	unix.SYS_FACCESSAT2:        {[]int{1}, probe},
	unix.SYS_CHDIR:             {[]int{0}, probe},
	unix.SYS_MKDIR:             {[]int{0}, probe},
	unix.SYS_MKDIRAT:           {[]int{1}, probe},
	unix.SYS_UNLINK:            {[]int{0}, probe},
	unix.SYS_UNLINKAT:          {[]int{1}, probe},
	unix.SYS_RMDIR:             {[]int{0}, probe},
	unix.SYS_RENAME:            {[]int{0, 1}, probe},
	unix.SYS_RENAMEAT:          {[]int{1, 3}, probe},
	unix.SYS_RENAMEAT2:         {[]int{1, 3}, probe},
	unix.SYS_LINK:              {[]int{0, 1}, probe},
	unix.SYS_LINKAT:            {[]int{1, 3}, probe},
	unix.SYS_SYMLINK:           {[]int{0, 1}, probe},
	unix.SYS_SYMLINKAT:         {[]int{0, 2}, probe},
	unix.SYS_CHMOD:             {[]int{0}, probe},
	unix.SYS_FCHMODAT:          {[]int{1}, probe},
	unix.SYS_CHOWN:             {[]int{0}, probe},
	unix.SYS_LCHOWN:            {[]int{0}, probe},
	unix.SYS_FCHOWNAT:          {[]int{1}, probe},
	unix.SYS_TRUNCATE:          {[]int{0}, probe},
	unix.SYS_UTIMES:            {[]int{0}, probe},
	unix.SYS_UTIMENSAT:         {[]int{1}, probe},
	unix.SYS_STATFS:            {[]int{0}, probe},
	unix.SYS_INOTIFY_ADD_WATCH: {[]int{1}, probe},
}

// syscallNo is the syscall the traced process is stopped in: amd64 keeps it in
// orig_rax.
func syscallNo(regs *unix.PtraceRegs) int { return int(regs.Orig_rax) }

// syscallArgs are the six argument registers in calling order: rdi, rsi, rdx,
// r10, r8, r9.
func syscallArgs(regs *unix.PtraceRegs) [6]uint64 {
	return [6]uint64{regs.Rdi, regs.Rsi, regs.Rdx, regs.R10, regs.R8, regs.R9}
}
