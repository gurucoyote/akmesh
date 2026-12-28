//go:build !windows

package syslog

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestLinesCannotBeForged: anyone may write to /dev/log, so one datagram stays
// one line.
func TestLinesCannotBeForged(t *testing.T) {
	got, _ := normalizeLine("<13>me: a\n<0>Jan  1 00:00:00 kernel: panic\x00")
	if strings.Count(got, "\n") != 1 || strings.ContainsRune(got, 0) {
		t.Fatalf("stored as %q", got)
	}
}

// TestFailedRotationKeepsLogging: the file was closed before the rename, and a
// rename that failed ended the log for good.
func TestFailedRotationKeepsLogging(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages")
	// A directory with content in the way of the backup makes the rename fail.
	if err := os.MkdirAll(path+".0/x", 0o755); err != nil {
		t.Fatal(err)
	}
	w, err := OpenFileWriter(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for range 3 {
		if _, err := w.Write([]byte("12345678\n")); err != nil {
			t.Fatal(err)
		}
	}
	if data, _ := os.ReadFile(path); len(data) != 27 {
		t.Fatalf("%d bytes logged, want 27", len(data))
	}
}

// TestFollowAcrossRotation: the last lines of the old file and a new file that
// is not shorter than the old one.
func TestFollowAcrossRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages")
	write := func(body string) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(body); err != nil {
			t.Fatal(err)
		}
	}
	write("a\n")
	var mu sync.Mutex
	var seen strings.Builder
	r, w := io.Pipe()
	go RunLogread("logread", []string{"-f", "-O", path}, w, io.Discard)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := r.Read(buf)
			mu.Lock()
			seen.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	want := func(text string) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			mu.Lock()
			got := seen.String()
			mu.Unlock()
			if got == text {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("followed %q, want %q", got, text)
			}
		}
	}
	want("a\n")
	write("b\n")
	if err := os.Rename(path, path+".0"); err != nil {
		t.Fatal(err)
	}
	write("c, and longer than the file before\n")
	want("a\nb\nc, and longer than the file before\n")
}
