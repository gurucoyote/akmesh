package seq

import (
	"io"
	"strings"
	"testing"
	"time"
)

// TestMatchesGNU: every expected value is the output of GNU seq 9.4.
func TestMatchesGNU(t *testing.T) {
	cases := []struct{ args, want string }{
		{"3", "1 2 3"},
		{"1 2.5", "1 2"},
		{"1.5e1 17", "15 16 17"},
		{"1 0.1 1.3", "1.0 1.1 1.2 1.3"},
		{"-w 1 10 5", "1"},
		{"-w .5 2", "0.5 1.5"},
		{"-w -- -5 5 5", "-5 00 05"},
		{"3 -1 1", "3 2 1"},
		{"9007199254740993 9007199254740994", "9007199254740993 9007199254740994"},
		{"9223372036854775806 9223372036854775807", "9223372036854775806 9223372036854775807"},
		{"-f %g 999999 1000000", "999999 1e+06"},
		{"-f %03g 2", "001 002"},
		{"-f a%%b%.2f 1", "a%b1.00"},
	}
	for _, c := range cases {
		var out, errOut strings.Builder
		code := Run(strings.Fields(c.args), nil, &out, &errOut)
		if got := strings.Join(strings.Fields(out.String()), " "); code != 0 || got != c.want {
			t.Errorf("seq %s = %d, %q, %s; want %q", c.args, code, got, errOut.String(), c.want)
		}
	}
	for _, args := range []string{"-f x 2", "-f %d 2", "-f %g%g 2", "nan", "1 0 2"} {
		var out, errOut strings.Builder
		if code := Run(strings.Fields(args), nil, &out, &errOut); code != 1 || out.Len() > 0 || errOut.Len() == 0 {
			t.Errorf("seq %s = %d, %q, %q; want an error", args, code, out.String(), errOut.String())
		}
	}
}

// TestEndsWithItsReader: "seq 1000000000 | head -1" used to build all numbers
// in memory first.
func TestEndsWithItsReader(t *testing.T) {
	for _, last := range []string{"1000000000000", "inf"} {
		r, w := io.Pipe()
		done := make(chan int, 1)
		go func() { done <- Run([]string{last}, nil, w, io.Discard) }()
		buf := make([]byte, 2)
		if _, err := io.ReadFull(r, buf); err != nil || string(buf) != "1\n" {
			t.Fatalf("read %q, %v", buf, err)
		}
		r.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("seq %s goes on without a reader", last)
		}
	}
}
