package getty

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/creack/pty"
)

// TestShellGetsTheTerminal: login ends in an exec, so the shell sees descriptors
// 0 to 2 of this process. Under init those are /dev/null and a pipe, and the
// session ended before it began. The child of this test stands for getty.
func TestShellGetsTheTerminal(t *testing.T) {
	if tty := os.Getenv("GETTY_TEST_TTY"); tty != "" {
		if _, err := openTerminal(tty); err != nil {
			t.Fatal(err)
		}
		_ = syscall.Exec("/bin/sh", []string{"sh", "-c", "read x; echo got $x; echo control > /dev/tty"}, os.Environ())
	}
	master, tty, err := pty.Open()
	if err != nil {
		t.Skip(err)
	}
	defer master.Close()
	defer tty.Close()
	cmd := exec.Command(os.Args[0], "-test.run=TestShellGetsTheTerminal$")
	// Without "/dev/", as an inittab line names it.
	cmd.Env = append(os.Environ(), "GETTY_TEST_TTY="+strings.TrimPrefix(tty.Name(), "/dev/"))
	// What init does: an own session and no stdin.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := master.WriteString("hallo\n"); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	var lines []string
	sc := bufio.NewScanner(master)
	for len(lines) < 3 && sc.Scan() {
		lines = append(lines, strings.TrimSpace(sc.Text()))
	}
	if got := strings.Join(lines, "|"); got != "hallo|got hallo|control" {
		t.Fatalf("terminal shows %q", got)
	}
}
