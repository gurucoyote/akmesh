//go:build linux && arm64

package tracedeps

import (
	"testing"

	"golang.org/x/sys/unix"
)

// TestTheRegisterLayoutIsReadCorrectly pins the arm64 slots: the syscall number
// in x8, the arguments in x0 to x5. The ABI is the same one u-root's arm64
// tracer reads (pkg/strace/syscall_linux_arm64.go); this test runs on arm64
// hardware, because qemu-user does not carry ptrace through.
func TestTheRegisterLayoutIsReadCorrectly(t *testing.T) {
	var regs unix.PtraceRegs
	regs.Regs[0], regs.Regs[1], regs.Regs[2] = 1, 2, 3
	regs.Regs[3], regs.Regs[4], regs.Regs[5] = 4, 5, 6
	regs.Regs[6], regs.Regs[7] = 77, 88
	regs.Regs[8] = 221 // execve on arm64

	if got := syscallNo(&regs); got != 221 {
		t.Errorf("syscall number: want 221 (execve), got %d", got)
	}
	if got, want := syscallArgs(&regs), [6]uint64{1, 2, 3, 4, 5, 6}; got != want {
		t.Errorf("arguments: want %v, got %v", want, got)
	}
}
