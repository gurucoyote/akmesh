//go:build unix

package timeout

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func run(t *testing.T, args ...string) (string, int) {
	t.Helper()
	out, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	code := Run(args, nil, out, out)
	data, _ := os.ReadFile(out.Name())
	return string(data), code
}

// TestExitCodes: measured with GNU coreutils.
func TestExitCodes(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want int
	}{
		{[]string{"0", "sh", "-c", "sleep 0.1; exit 3"}, 3}, // 0 is no limit
		{[]string{"1d", "true"}, 0},
		{[]string{"inf", "true"}, 0},
		{[]string{"99999999999999", "true"}, 0},
		{[]string{"-1", "true"}, 125},
		{[]string{"5", "sh", "-c", "kill -9 $$"}, 137},
		{[]string{"0.1", "sleep", "9"}, 124},
		{[]string{"-s", "KILL", "0.1", "sleep", "9"}, 137},
		{[]string{"-k", "0.1", "0.1", "sh", "-c", "trap '' TERM; sleep 9 & wait; sleep 9"}, 137},
		{[]string{"--preserve-status", "0.1", "sh", "-c", "trap 'exit 7' TERM; sleep 9 & wait"}, 7},
		{[]string{"--preserve-status", "0.1", "sleep", "9"}, 143},
		{[]string{"5", plain}, 126},
		{[]string{"5", plain + "/nope", "x"}, 126},
		{[]string{"5", "/nope/nope"}, 127},
	} {
		start := time.Now()
		if out, got := run(t, c.args...); got != c.want {
			t.Errorf("timeout %q: exit %d (%s), want %d", c.args, got, out, c.want)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("timeout %q took %v", c.args, d)
		}
	}
	if d, err := parseDuration("1e300"); err != nil || d != math.MaxInt64 {
		t.Errorf("1e300: %v, %v", d, err)
	}
}

// childGone runs timeout around a shell with a child of its own, and waits until
// that child has ended.
func childGone(t *testing.T, limit string, during func()) int {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "pid")
	if during != nil {
		go func() {
			for {
				if data, _ := os.ReadFile(pidFile); strings.HasSuffix(string(data), "\n") {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			during()
		}()
	}
	_, code := run(t, limit, "sh", "-c", "sleep 20 & echo $! >"+pidFile+"; wait")
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	for range 200 {
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil || strings.Contains(string(stat), ") Z ") {
			return code
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Errorf("pid %d outlived timeout", pid)
	return code
}

// TestEndsTheWholeGroup: not only the command, also what it started.
func TestEndsTheWholeGroup(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("needs /proc")
	}
	if code := childGone(t, "0.5", nil); code != 124 {
		t.Errorf("exit %d, want 124", code)
	}
}

// TestForwardsItsOwnEnd: whoever stops timeout stops the command with it.
func TestForwardsItsOwnEnd(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("needs /proc")
	}
	code := childGone(t, "15", func() { _ = syscall.Kill(os.Getpid(), syscall.SIGTERM) })
	if code != 143 {
		t.Errorf("exit %d, want 143", code)
	}
}
