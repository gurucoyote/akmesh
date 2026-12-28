//go:build linux

package tools

// ss: sockets as iproute2 prints them. netstat (u-root) is here and answers the
// same question in a different shape; an agent types "ss -tlnp", so that is the
// shape this speaks. Everything comes from /proc/net, no netlink socket, so no
// special capability beyond reading the kernel tables.
//
// Flags: -t tcp, -u udp, -l listening, -a all, -n numeric (always on: the
// output is numeric by design), -p show the process, -H no header, -h help.
//
// Without -l or -a this prints established connections only, which is what the
// original does and what "is anything connected" means.

import (
	"encoding/binary"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type ssSocket struct {
	netid    string
	state    string
	recvQ    string
	sendQ    string
	local    string
	peer     string
	inode    string
	uid      string
	listener bool
}

func runSS(args []string, stdin, stdout, stderr *os.File) int {
	tcp, udp := false, false
	listenOnly, all, withProc, noHeader := false, false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" {
			return ssUsage(stdout)
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			return ssBadFlag(stderr, fmt.Sprintf("unexpected argument %q", a))
		}
		for j := 1; j < len(a); j++ {
			switch a[j] {
			case 't':
				tcp = true
			case 'u':
				udp = true
			case 'l':
				listenOnly = true
			case 'a':
				all = true
			case 'p':
				withProc = true
			case 'n':
				// numeric everywhere, nothing to switch
			case 'H':
				noHeader = true
			case 'h':
				return ssUsage(stdout)
			default:
				return ssBadFlag(stderr, fmt.Sprintf("unknown option -%c", a[j]))
			}
		}
	}
	if !tcp && !udp {
		tcp, udp = true, true
	}

	var sockets []ssSocket
	files := map[string]string{}
	if tcp {
		files["tcp"] = "/proc/net/tcp"
		files["tcp6"] = "/proc/net/tcp6"
	}
	if udp {
		files["udp"] = "/proc/net/udp"
		files["udp6"] = "/proc/net/udp6"
	}
	for _, proto := range []string{"tcp", "tcp6", "udp", "udp6"} {
		path, ok := files[proto]
		if !ok {
			continue
		}
		got, err := ssRead(path, proto)
		if err != nil {
			// A kernel without IPv6 tables is not an error worth reporting.
			if os.IsNotExist(err) {
				continue
			}
			fmt.Fprintf(stderr, "ss: %v\n", err)
			return 1
		}
		sockets = append(sockets, got...)
	}

	procs := map[string]string{}
	if withProc {
		procs = ssProcesses()
	}

	if !noHeader {
		fmt.Fprintln(stdout, "Netid State  Recv-Q Send-Q Local Address:Port   Peer Address:Port   Process")
	}
	sort.SliceStable(sockets, func(i, j int) bool {
		if sockets[i].netid != sockets[j].netid {
			return sockets[i].netid < sockets[j].netid
		}
		return sockets[i].local < sockets[j].local
	})
	for _, s := range sockets {
		if listenOnly && !s.listener {
			continue
		}
		if !listenOnly && !all && (s.listener || s.state == "TIME-WAIT" || s.state == "SYN-RECV") {
			continue
		}
		proc := ""
		if withProc {
			if p, ok := procs[s.inode]; ok {
				proc = p
			}
		}
		fmt.Fprintf(stdout, "%-5s %-6s %6s %6s %-22s %-22s %s\n",
			s.netid, strings.TrimSpace(s.state), s.recvQ, s.sendQ, s.local, s.peer, proc)
	}
	return 0
}

var ssStates = map[string]string{
	"01": "ESTAB", "02": "SYN-SENT", "03": "SYN-RECV", "04": "FIN-WAIT-1",
	"05": "FIN-WAIT-2", "06": "TIME-WAIT", "07": "CLOSE", "08": "CLOSE-WAIT",
	"09": "LAST-ACK", "0A": "LISTEN", "0B": "CLOSING",
}

func ssRead(path, proto string) ([]ssSocket, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []ssSocket
	lines := strings.Split(string(data), "\n")
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		local, err := ssAddr(f[1])
		if err != nil {
			continue
		}
		peer, err := ssAddr(f[2])
		if err != nil {
			continue
		}
		state := ssStates[strings.ToUpper(f[3])]
		if state == "" {
			state = "UNKNOWN"
		}
		if strings.HasPrefix(proto, "udp") && state == "CLOSE" {
			// A bound UDP socket without a peer: what listening means for UDP.
			state = "UNCONN"
		}
		send, recv, _ := strings.Cut(f[4], ":") // tx_queue:rx_queue
		out = append(out, ssSocket{
			netid:    proto,
			state:    state,
			recvQ:    ssDec(recv),
			sendQ:    ssDec(send),
			local:    local,
			peer:     strings.TrimSuffix(peer, ":0") + anyPort(peer),
			uid:      f[7],
			inode:    f[9],
			listener: state == "LISTEN" || state == "UNCONN",
		})
	}
	return out, nil
}

// anyPort is what stands for port 0, which means "any" and not a number.
func anyPort(addr string) string {
	if strings.HasSuffix(addr, ":0") {
		return ":*"
	}
	return ""
}

// ssAddr turns "0100007F:1F90" into "127.0.0.1:8080" (IPv4 and IPv6).
func ssAddr(s string) (string, error) {
	host, portHex, ok := strings.Cut(s, ":")
	if !ok {
		return "", fmt.Errorf("bad address %q", s)
	}
	port, err := strconv.ParseUint(portHex, 16, 32)
	if err != nil {
		return "", err
	}
	switch len(host) {
	case 8:
		var b [4]byte
		for i := 0; i < 4; i++ {
			v, err := strconv.ParseUint(host[2*i:2*i+2], 16, 8)
			if err != nil {
				return "", err
			}
			// /proc/net writes each 32-bit word little-endian.
			b[i] = byte(v)
		}
		return fmt.Sprintf("%d.%d.%d.%d:%d", b[3], b[2], b[1], b[0], port), nil
	case 32:
		var ip [16]byte
		for w := range 4 {
			v, err := strconv.ParseUint(host[8*w:8*w+8], 16, 32)
			if err != nil {
				return "", err
			}
			binary.LittleEndian.PutUint32(ip[4*w:], uint32(v))
		}
		return netip.AddrPortFrom(netip.AddrFrom16(ip), uint16(port)).String(), nil
	}
	return "", fmt.Errorf("bad address %q", s)
}

func ssDec(hex string) string {
	v, err := strconv.ParseUint(strings.TrimSpace(hex), 16, 64)
	if err != nil {
		return "0"
	}
	return strconv.FormatUint(v, 10)
}

// ssProcesses maps a socket inode to "users:(("name",pid=N,fd=M))", the way
// iproute2 prints it. Reading another process's fds needs root, so an empty
// table is a normal outcome, not an error.
func ssProcesses() map[string]string {
	out := map[string]string{}
	procs, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		return out
	}
	for _, dir := range procs {
		pid := filepath.Base(dir)
		name := pid
		if b, err := os.ReadFile(filepath.Join(dir, "comm")); err == nil {
			name = strings.TrimSpace(string(b))
		}
		fds, err := os.ReadDir(filepath.Join(dir, "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(dir, "fd", fd.Name()))
			if err != nil {
				continue
			}
			if !strings.HasPrefix(target, "socket:[") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
			// Several processes share a socket after a fork, all of them hold it.
			holders := strings.TrimSuffix(out[inode], ")")
			if holders == "" {
				holders = "users:("
			} else {
				holders += ","
			}
			out[inode] = holders + fmt.Sprintf("(\"%s\",pid=%s,fd=%s))", name, pid, fd.Name())
		}
	}
	return out
}

func ssBadFlag(stderr *os.File, msg string) int {
	fmt.Fprintf(stderr, "ss: %s\n", msg)
	fmt.Fprintln(stderr, "usage: ss [-t] [-u] [-l] [-a] [-p] [-n] [-H]")
	return 2
}

func ssUsage(w io.Writer) int {
	fmt.Fprintln(w, "usage: ss [-t] [-u] [-l] [-a] [-p] [-n] [-H]")
	fmt.Fprintln(w, "  -t   TCP sockets")
	fmt.Fprintln(w, "  -u   UDP sockets")
	fmt.Fprintln(w, "  -l   listening sockets only")
	fmt.Fprintln(w, "  -a   all sockets (listening and connected)")
	fmt.Fprintln(w, "  -p   show the process holding the socket")
	fmt.Fprintln(w, "  -n   numeric output (the only output this has)")
	fmt.Fprintln(w, "  -H   no header line")
	fmt.Fprintln(w, "Without -l or -a, established connections are listed.")
	return 0
}
