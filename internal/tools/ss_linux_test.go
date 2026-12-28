//go:build linux

package tools

import (
	"os"
	"path/filepath"
	"testing"
)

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
		if s.listener != (s.state == "LISTEN" || s.state == "UNCONN") {
			t.Fatalf("listener flag wrong for state %s", s.state)
		}
	}
}

// TestSSRows reads tables as the kernel writes them. UDP listeners were missing
// with -l, the two queues were swapped, and of two holders only one was named.
func TestSSRows(t *testing.T) {
	table := filepath.Join(t.TempDir(), "table")
	const head = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	row := func(proto, line string) ssSocket {
		t.Helper()
		if err := os.WriteFile(table, []byte(head+line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ssRead(table, proto)
		if err != nil || len(got) != 1 {
			t.Fatalf("%v, %v", got, err)
		}
		return got[0]
	}
	udp := row("udp", "  1: 0100007F:487C 00000000:0000 07 00000000:00000000 00:00000000 00000000  1000        0 77 2 0 0")
	if udp.state != "UNCONN" || !udp.listener || udp.peer != "0.0.0.0:*" {
		t.Errorf("%+v", udp)
	}
	tcp := row("tcp6", "  1: 00000000000000000000000001000000:487D 00000000000000000000000001000000:D0AA 01 00000001:000004D2 00:00000000 00000000  1000        0 78 1 0 20")
	if tcp.local != "[::1]:18557" || tcp.recvQ != "1234" || tcp.sendQ != "1" || tcp.listener {
		t.Errorf("%+v", tcp)
	}
}
