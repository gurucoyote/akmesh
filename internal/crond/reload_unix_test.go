//go:build !windows

package crond

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestReloadKeepsWhatWorks: a broken file on reload keeps the old schedule
// running - it was stopped before, and the next reload crashed - and @reboot
// jobs do not run again.
func TestReloadKeepsWhatWorks(t *testing.T) {
	dir := t.TempDir()
	tab, log := filepath.Join(dir, "tab"), filepath.Join(dir, "log")
	good := "@reboot echo boot >> " + log + "\n@every 1s echo tick >> " + log + "\n"
	write := func(body string) {
		if err := os.WriteFile(tab, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	count := func(word string) int {
		data, _ := os.ReadFile(log)
		return strings.Count(string(data), word)
	}
	waitForTick := func(what string) {
		t.Helper()
		before := count("tick")
		for end := time.Now().Add(5 * time.Second); count("tick") == before; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("no job runs %s", what)
			}
		}
	}
	write(good)
	d := &daemon{Files: []string{tab}, Stdout: io.Discard, Stderr: io.Discard}
	d.Shell = func(command string) []string { return []string{"/bin/sh", "-c", command} }
	done := make(chan int, 1)
	go func() { done <- d.run("crond") }()
	waitForTick("after the start")
	write("broken\n")
	for range 2 {
		_ = syscall.Kill(syscall.Getpid(), syscall.SIGHUP)
		time.Sleep(100 * time.Millisecond)
	}
	waitForTick("after a reload that failed")
	write(good)
	_ = syscall.Kill(syscall.Getpid(), syscall.SIGHUP)
	time.Sleep(100 * time.Millisecond)
	waitForTick("after the file was repaired")
	_ = syscall.Kill(syscall.Getpid(), syscall.SIGTERM)
	if code := <-done; code != 0 {
		t.Fatalf("exit %d", code)
	}
	if n := count("boot"); n != 1 {
		t.Fatalf("@reboot ran %d times", n)
	}
}
