//go:build !windows

package akinit

import (
	"bytes"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestParseInittab(t *testing.T) {
	tab := `# comment
::sysinit:/etc/init.d/rcS
tty1::respawn:/sbin/getty 38400 tty1

job1:12345:once:/bin/echo hallo
::shutdown:/bin/umount -a -r
`
	entries, err := ParseInittab(strings.NewReader(tab))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		act action
		cmd string
	}{
		{sysinit, "/etc/init.d/rcS"},
		{respawn, "/sbin/getty 38400 tty1"},
		{once, "/bin/echo hallo"},
		{shutdown, "/bin/umount -a -r"},
	}
	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d: %v", len(entries), len(want), entries)
	}
	for i, w := range want {
		if entries[i].Action != w.act || entries[i].Command != w.cmd {
			t.Errorf("entry %d = %v, want %s %q", i, entries[i], w.act, w.cmd)
		}
	}
	// The runlevel field is accepted and ignored, the id kept for messages.
	if entries[2].ID != "job1" {
		t.Errorf("id = %q, want job1", entries[2].ID)
	}
}

func TestParseInittabRefusesWhatItCannotRun(t *testing.T) {
	cases := map[string]string{
		"unknown action": "::booting:/bin/sh\n",
		"too few fields": "::respawn\n",
		"empty command":  "::respawn:   \n",
		"three fields":   "x:y:respawn\n",
	}
	for name, tab := range cases {
		if _, err := ParseInittab(strings.NewReader(tab)); err == nil {
			t.Errorf("%s: accepted %q", name, tab)
		}
	}
}

// TestRunOnceReturnsTheStatus: without a command that runs forever, init must
// hand back the service's exit code.
func TestRunOnceReturnsTheStatus(t *testing.T) {
	var out, errb bytes.Buffer
	code := Run("init", []string{"-c", writeTab(t, "::once:/bin/sh -c 'exit 7'\n")}, &out, &errb)
	if code != 7 {
		t.Fatalf("exit %d, want 7 (stderr %q)", code, errb.String())
	}
}

func TestSysinitRunsBeforeTheServices(t *testing.T) {
	dir := t.TempDir()
	tab := writeTab(t, "::sysinit:/bin/sh -c 'printf sysinit >> "+dir+"/order'\n"+
		"::once:/bin/sh -c 'printf once >> "+dir+"/order'\n")
	var out, errb bytes.Buffer
	if code := Run("init", []string{"-c", tab}, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
	got := readFile(t, dir+"/order")
	if got != "sysinitonce" {
		t.Fatalf("order = %q, want sysinitonce", got)
	}
}

// TestRespawnRestarts gives the honest proof of the duty that matters: a service
// that ends is started again.
func TestRespawnRestarts(t *testing.T) {
	dir := t.TempDir()
	tab := writeTab(t, "::respawn:/bin/sh -c 'echo x >> "+dir+"/runs; exec sleep 0.1'\n")
	r := New(mustParse(t, tab), &bytes.Buffer{}, &bytes.Buffer{})
	r.Grace = 500 * time.Millisecond

	done := make(chan int, 1)
	go func() { done <- r.Run() }()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(readFile(t, dir+"/runs")) >= 3 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n := len(readFile(t, dir+"/runs")); n < 3 {
		t.Fatalf("service ran %d times, want at least 3", n)
	}
	// SIGTERM must end it, even though a child is running.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d after SIGTERM, want 0", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("init did not end after SIGTERM")
	}
}

// TestNoZombies: three children end at once; after they are reaped, none may be
// left as a Z line of THIS process. It is the same check the container probe
// does with ps, only through /proc directly.
func TestNoZombies(t *testing.T) {
	tab := writeTab(t, "::once:/bin/sh -c 'exit 0'\n::once:/bin/sh -c 'true'\n::once:/bin/sh -c 'exit 3'\n")
	var out, errb bytes.Buffer
	// The last service in the table ended with 3, and init hands that back: with
	// every service gone there is nothing else to report. The rule is the start
	// order, not the order in which the children happen to end, so this holds
	// under load too (acmesh-mwnr).
	if code := Run("init", []string{"-c", tab}, &out, &errb); code != 3 {
		t.Fatalf("exit %d, want 3 (the last service), stderr %q", code, errb.String())
	}
	if z := zombiesOf(t); z != 0 {
		t.Fatalf("%d zombies left after init returned", z)
	}
}

// TestExitStatusFollowsStartOrder: when services end in a different order than
// they were started, the last one in the table still decides init's status. Time
// order is not a rule, and relying on it made TestNoZombies wobble
// (acmesh-mwnr).
func TestExitStatusFollowsStartOrder(t *testing.T) {
	// The first service ends last in time with 3, the second one is started
	// after it and ends with 0: 0 is the answer.
	tab := writeTab(t, "::once:/bin/sh -c 'sleep 0.2; exit 3'\n::once:/bin/sh -c 'exit 0'\n")
	var out, errb bytes.Buffer
	if code := Run("init", []string{"-c", tab}, &out, &errb); code != 0 {
		t.Fatalf("exit %d, want 0 (the service started last), stderr %q", code, errb.String())
	}
}

// TestEnsureRespawnWaitsWhenAServiceKeepsDying pins the backoff, so a broken
// service cannot become a fork bomb - and it must not sleep, because that kept
// the healthy services and a SIGTERM waiting.
func TestEnsureRespawnWaitsWhenAServiceKeepsDying(t *testing.T) {
	broken := entry{ID: "x", Action: respawn, Command: "/bin/true", Line: 1}
	r := New([]entry{broken}, &bytes.Buffer{}, &bytes.Buffer{})
	r.RespawnDelay = 100 * time.Millisecond
	r.RespawnMax = time.Second
	r.sleep = func(time.Duration) { t.Error("ensureRespawn sleeps") }
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	// A service that never starts: spawn fails.
	tries := 0
	r.spawn = func(entry) (*exec.Cmd, error) { tries++; return nil, errFake }
	r.fastFails[broken.Line] = 2
	r.ensureRespawn() // the third failure: 400 ms until the next try
	r.ensureRespawn()
	if tries != 1 {
		t.Fatalf("%d tries at once, want 1", tries)
	}
	clock = clock.Add(399 * time.Millisecond)
	r.ensureRespawn()
	if tries != 1 {
		t.Fatal("tried again before the pause was over")
	}
	clock = clock.Add(time.Millisecond)
	r.ensureRespawn()
	if tries != 2 {
		t.Fatal("not tried again after the pause")
	}
}

// TestArgumentsKeepTheirQuoting: "init sh -c 'echo a b'" runs these words, not
// a new shell line made of them. The output is complete when Run returns.
func TestArgumentsKeepTheirQuoting(t *testing.T) {
	none := t.TempDir() + "/none"
	for range 30 {
		var out, errb bytes.Buffer
		code := Run("init", []string{"-c", none, "/bin/sh", "-c", `echo "a  b;$0"; exit 3`, "x;y"}, &out, &errb)
		if code != 3 || out.String() != "a  b;x;y\n" {
			t.Fatalf("exit %d, output %q, stderr %q", code, out.String(), errb.String())
		}
	}
}

// TestSysinitMayLeaveADaemon: what a boot script starts in the background holds
// the output pipe; the services must start all the same.
func TestSysinitMayLeaveADaemon(t *testing.T) {
	tab := writeTab(t, "::sysinit:sleep 5 &\n::once:/bin/echo svc\n")
	var out, errb lockedBuffer
	start := time.Now()
	if code := Run("init", []string{"-c", tab}, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("waited %s for the daemon", took)
	}
	if !strings.Contains(out.String(), "svc") {
		t.Fatalf("output %q", out.String())
	}
}

// TestTwoLinesWithOneCommand: both services are kept alive, not one of them.
func TestTwoLinesWithOneCommand(t *testing.T) {
	r := New([]entry{
		{Action: respawn, Command: "/bin/x", Line: 1},
		{Action: respawn, Command: "/bin/x", Line: 2},
	}, &bytes.Buffer{}, &bytes.Buffer{})
	r.children[1] = &child{ent: r.Entries[0]}
	var started []int
	r.spawn = func(e entry) (*exec.Cmd, error) { started = append(started, e.Line); return nil, errFake }
	r.ensureRespawn()
	if len(started) != 1 || started[0] != 2 {
		t.Fatalf("started lines %v, want [2]", started)
	}
}

// lockedBuffer is a buffer a reader may still write to after init returned.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
