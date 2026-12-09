//go:build linux

package tools

import "testing"

func TestSSAddrIPv4(t *testing.T) {
	got, err := ssAddr("0100007F:1F90")
	if err != nil {
		t.Fatal(err)
	}
	if got != "127.0.0.1:8080" {
		t.Errorf("got %q", got)
	}
}

func TestSSAddrWildcard(t *testing.T) {
	got, err := ssAddr("00000000:0050")
	if err != nil {
		t.Fatal(err)
	}
	if got != "0.0.0.0:80" {
		t.Errorf("got %q", got)
	}
}

func TestSSReadsOwnTables(t *testing.T) {
	// The kernel tables exist on every Linux; whether rows appear depends on
	// the host, so only the parse contract is checked here.
	socks, err := ssRead("/proc/net/tcp", "tcp")
	if err != nil {
		t.Skipf("no /proc/net/tcp here: %v", err)
	}
	for _, s := range socks {
		if s.local == "" || s.state == "" {
			t.Fatalf("incomplete row parsed: %+v", s)
		}
		if s.listener != (s.state == "LISTEN") {
			t.Fatalf("listener flag wrong for state %s", s.state)
		}
	}
}
