package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func runProc(t *testing.T, cmd string, args []string) (string, string, int) {
	t.Helper()
	dir := t.TempDir()
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	errFile, err := os.Create(filepath.Join(dir, "err"))
	if err != nil {
		t.Fatal(err)
	}
	defer errFile.Close()
	code := Run(cmd, args, nil, out, errFile)
	o, _ := os.ReadFile(out.Name())
	e, _ := os.ReadFile(errFile.Name())
	return string(o), string(e), code
}

// TestKillNeedsAPid: kill without an operand is an error, not a no-op.
func TestKillNeedsAPid(t *testing.T) {
	_, errText, code := runProc(t, "kill", nil)
	if code == 0 {
		t.Fatalf("exit: want nonzero, got 0")
	}
	if errText == "" {
		t.Errorf("no message on stderr")
	}
}

// TestKillRejectsUnknownSignal: a name the table does not know must be refused
// instead of being sent as a guess.
func TestKillRejectsUnknownSignal(t *testing.T) {
	_, errText, code := runProc(t, "kill", []string{"-NOSUCHSIGNAL", "1"})
	if code == 0 {
		t.Fatalf("exit: want nonzero, got 0")
	}
	if !strings.Contains(strings.ToLower(errText), "signal") {
		t.Errorf("message does not name the signal: %q", errText)
	}
}

// TestKillAcceptsTheCommonSpellings is the part agents type: -9, -TERM and -s
// TERM all mean the same table entry.
func TestKillAcceptsTheCommonSpellings(t *testing.T) {
	for _, name := range []string{"9", "TERM", "SIGTERM", "15"} {
		if _, err := NormaliseSignal(name); err != nil {
			t.Errorf("NormaliseSignal(%q): %v", name, err)
		}
	}
	if _, err := NormaliseSignal("NOPE"); err == nil {
		t.Errorf("NormaliseSignal(NOPE) accepted an invented signal")
	}
}

// TestKillallWithoutMatchSaysSo: no process by that name is a report, not a
// crash.
func TestKillallWithoutMatchSaysSo(t *testing.T) {
	_, errText, code := runProc(t, "killall", []string{"akmesh-no-such-process-xyz"})
	if code == 0 {
		t.Fatalf("exit: want nonzero when nothing matched, got 0")
	}
	if errText == "" {
		t.Errorf("no message on stderr")
	}
}

// TestKillReachesAProcessGroup: after a signal or -- a negative number is a
// group, as in every kill.
func TestKillReachesAProcessGroup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process groups")
	}
	for _, args := range [][]string{{"-9"}, {"--"}, {"-s", "TERM", "--"}} {
		// setsid: the group is its own, so nothing else can be hit.
		cmd := exec.Command("setsid", "sleep", "20")
		if err := cmd.Start(); err != nil {
			t.Skip(err)
		}
		pid := cmd.Process.Pid
		for range 200 { // until the group exists
			if out, _, _ := runProc(t, "ps", []string{"-o", "comm=", "-p", strconv.Itoa(pid)}); strings.TrimSpace(out) == "sleep" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_, errText, code := runProc(t, "kill", append(args, "-"+strconv.Itoa(pid)))
		if code != 0 {
			_ = cmd.Process.Kill()
			t.Errorf("kill %q -%d: exit %d (%s)", args, pid, code, errText)
		}
		_ = cmd.Wait()
	}
}

// TestNothingSelected: the exit code is how a script asks whether a process is
// still there.
func TestNothingSelected(t *testing.T) {
	if _, _, code := runProc(t, "ps", []string{"-p", "99999999"}); code != 1 {
		t.Errorf("ps -p with a dead pid: exit %d, want 1", code)
	}
	if out, _, code := runProc(t, "pgrep", []string{"-c", "no-such-program"}); out != "0\n" || code != 1 {
		t.Errorf("pgrep -c without a match: %q, exit %d, want 0 and 1", out, code)
	}
	self := strconv.Itoa(os.Getpid())
	if out, _, _ := runProc(t, "pgrep", []string{"-f", "."}); strings.Contains("\n"+out, "\n"+self+"\n") {
		t.Error("pgrep lists itself")
	}
}

// TestPSFieldsAddUp: -o may be given more than once.
func TestPSFieldsAddUp(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs /proc")
	}
	self := strconv.Itoa(os.Getpid())
	out, _, _ := runProc(t, "ps", []string{"-o", "pid=", "-o", "uid=", "-p", self})
	if got := strings.Fields(out); len(got) != 2 || got[0] != self || got[1] != strconv.Itoa(os.Geteuid()) {
		t.Errorf("ps -o pid= -o uid=: %q", out)
	}
}

// TestPgrepUserList: -u takes several users.
func TestPgrepUserList(t *testing.T) {
	procs := []procInfo{{PID: 1, User: "root", Comm: "a"}, {PID: 2, User: "x", Comm: "a"}, {PID: 3, User: "y", Comm: "a"}}
	if got := pgrepSelect(procs, pgrepOpts{user: "0,x"}); len(got) != 2 {
		t.Errorf("-u 0,x: %v", got)
	}
}
