//go:build linux && amd64

package tracedeps

import (
	"testing"

	"golang.org/x/sys/unix"
)

// TestTheRegisterLayoutIsReadCorrectly pins the amd64 slots: the syscall number
// in orig_rax, the arguments in rdi, rsi, rdx, r10, r8, r9. threaded wrong, the
// command would trace the wrong arguments and quietly miss files.
func TestTheRegisterLayoutIsReadCorrectly(t *testing.T) {
	regs := unix.PtraceRegs{
		Orig_rax: 59, // execve
		Rdi:      1,
		Rsi:      2,
		Rdx:      3,
		R10:      4,
		R8:       5,
		R9:       6,
	}
	if got := syscallNo(&regs); got != 59 {
		t.Errorf("syscall number: want 59 (execve), got %d", got)
	}
	if got, want := syscallArgs(&regs), [6]uint64{1, 2, 3, 4, 5, 6}; got != want {
		t.Errorf("arguments: want %v, got %v", want, got)
	}
}
