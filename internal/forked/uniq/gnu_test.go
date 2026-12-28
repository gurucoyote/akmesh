package uniq

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// TestEndlessInput: a group goes out as soon as it is complete.
func TestEndlessInput(t *testing.T) {
	in, feed := io.Pipe()
	r, w := io.Pipe()
	go func() {
		for i := 0; ; i++ {
			if _, err := io.WriteString(feed, strings.Repeat("x", i%2+1)+"\n"); err != nil {
				return
			}
		}
	}()
	done := make(chan int, 1)
	go func() { done <- Run(nil, in, w, io.Discard) }()
	buf := make([]byte, 5)
	if _, err := io.ReadFull(r, buf); err != nil || string(buf) != "x\nxx\n" {
		t.Fatalf("%q, %v", buf, err)
	}
	r.Close()
	<-done
	in.Close()
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run(nil, strings.NewReader("a\n"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
