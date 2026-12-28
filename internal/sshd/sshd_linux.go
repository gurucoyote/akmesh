//go:build linux

// Package sshd is the SSH server: a small sshd that speaks to our own ssh, to
// scp (the legacy protocol) and to OpenSSH, and does nothing else.
//
// Why our own and not u-root's: u-root's server is a foreign tree that the
// build does not ship, and it cannot run a session the way an agent expects
// (exit status, no PTY when none was asked for). The client already speaks
// x/crypto/ssh (internal/net), so the server uses the same library.
//
// What it deliberately does not do: no SFTP subsystem (decided 07.12.2026, so
// "scp" needs -O on the client's side), no root special case, no password
// authentication unless it is switched on, no daemonising - it runs in the
// foreground under whatever supervises it (AGENTS.md, "no traces in the host").
package sshd

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"

	"github.com/gurucoyote/akmesh/internal/keypem"
	"golang.org/x/term"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

// options are the flags of one run.
type options struct {
	port     int
	hostkey  string
	keysFile string // AuthorizedKeysFile, %h is replaced by the home directory
	password bool
	debug    bool
	// anyOwner is StrictModes=no: use authorized_keys whoever may write it.
	anyOwner bool
	// hostKeyPassFile holds the passphrase of a sealed host key. A service
	// needs the file; started by hand from a terminal, sshd asks instead.
	hostKeyPassFile string
}

func defaultOptions() *options {
	return &options{
		port:     22,
		keysFile: "%h/.ssh/authorized_keys",
	}
}

// logf writes a line when -d was given; without it the server stays quiet, as
// an sshd does.
func (o *options) logf(w io.Writer, format string, args ...any) {
	if o.debug {
		fmt.Fprintf(w, format+"\n", args...)
	}
}

// Run is the command: sshd [-d] [-p PORT] [-h HOSTKEY] [-o OPTION]...
func Run(args []string, stdin, stdout, stderr *os.File) int {
	o := defaultOptions()
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--help":
			fmt.Fprintln(stdout, "usage: sshd [-d] [-p PORT] [-h HOSTKEY] [-o OPTION]...")
			fmt.Fprintln(stdout, "  -p PORT      listen on PORT (default 22)")
			fmt.Fprintln(stdout, "  -h HOSTKEY   host key file (default /etc/ssh/ssh_host_ed25519_key);")
			fmt.Fprintln(stdout, "               a missing key is generated once and named on stderr")
			fmt.Fprintln(stdout, "  -d           log to stderr")
			fmt.Fprintln(stdout, "  -o OPTION    AuthorizedKeysFile=PATH, PasswordAuthentication=yes|no,")
			fmt.Fprintln(stdout, "               Port=N, HostKey=PATH, HostKeyPassphraseFile=PATH, StrictModes=yes|no")
			fmt.Fprintln(stdout, "               A sealed host key is opened with HostKeyPassphraseFile; without")
			fmt.Fprintln(stdout, "               one, sshd asks on the terminal it was started from.")
			fmt.Fprintln(stdout, "  Public-key logins only; no SFTP, no root special case.")
			return 0
		case a == "-d":
			o.debug = true
		case a == "-p" && i+1 < len(args):
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 65535 {
				fmt.Fprintf(stderr, "sshd: bad port %q\n", args[i])
				return 1
			}
			o.port = n
		case strings.HasPrefix(a, "-p") && len(a) > 2:
			n, err := strconv.Atoi(a[2:])
			if err != nil || n < 1 || n > 65535 {
				fmt.Fprintf(stderr, "sshd: bad port %q\n", a[2:])
				return 1
			}
			o.port = n
		case a == "-h" && i+1 < len(args):
			// -h is the host key file, as in OpenSSH; the help is --help.
			i++
			o.hostkey = args[i]
		case a == "-o" && i+1 < len(args):
			i++
			if err := o.setOption(args[i], stderr); err != nil {
				fmt.Fprintf(stderr, "sshd: %v\n", err)
				return 1
			}
		case strings.HasPrefix(a, "-o") && len(a) > 2:
			if err := o.setOption(a[2:], stderr); err != nil {
				fmt.Fprintf(stderr, "sshd: %v\n", err)
				return 1
			}
		default:
			fmt.Fprintf(stderr, "sshd: unknown argument %q\n", a)
			fmt.Fprintln(stderr, "usage: sshd [-d] [-p PORT] [-h HOSTKEY] [-o OPTION]...")
			return 2
		}
	}
	cfg, err := o.config(stdin, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "sshd: %v\n", err)
		return 1
	}
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(o.port))
	if err != nil {
		fmt.Fprintf(stderr, "sshd: %v\n", err)
		return 1
	}
	defer ln.Close()
	o.logf(stderr, "sshd: listening on %s", ln.Addr())
	return serve(ln, cfg, o, stderr)
}

// setOption reads one -o key=value. Unknown keys are refused with the names
// that work, so a rejected call teaches the shape.
func (o *options) setOption(kv string, stderr io.Writer) error {
	key, value, ok := strings.Cut(kv, "=")
	if !ok {
		return fmt.Errorf("option %q needs key=value (AuthorizedKeysFile=, PasswordAuthentication=)", kv)
	}
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "authorizedkeysfile":
		o.keysFile = value
	case "passwordauthentication":
		switch strings.ToLower(value) {
		case "yes", "true":
			o.password = true
		case "no", "false":
			o.password = false
		default:
			return fmt.Errorf("PasswordAuthentication takes yes or no, not %q", value)
		}
	case "strictmodes":
		switch strings.ToLower(value) {
		case "yes", "true":
			o.anyOwner = false
		case "no", "false":
			o.anyOwner = true
		default:
			return fmt.Errorf("StrictModes takes yes or no, not %q", value)
		}
	case "port":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("bad port %q", value)
		}
		o.port = n
	case "hostkey":
		o.hostkey = value
	case "hostkeypassphrasefile":
		o.hostKeyPassFile = value
	default:
		return fmt.Errorf("option %q is not supported (AuthorizedKeysFile=, PasswordAuthentication=, Port=, HostKey=, HostKeyPassphraseFile=, StrictModes=)", key)
	}
	return nil
}

// config builds the ssh.ServerConfig: host key loaded or generated, and the
// callbacks for the authentication that was allowed.
func (o *options) config(stdin *os.File, stderr io.Writer) (*ssh.ServerConfig, error) {
	passphrase := ""
	if o.hostKeyPassFile != "" {
		pass, err := keypem.ReadPassphraseFile(o.hostKeyPassFile)
		if err != nil {
			return nil, err
		}
		passphrase = pass
	}
	signer, err := hostKey(o.hostkey, passphrase, stdin, stderr)
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-akmesh_sshd",
		// Three attempts, as OpenSSH allows six by default; a key that is not
		// in the file is simply refused, the client retries with the next.
		MaxAuthTries: 6,
	}
	if o.password {
		cfg.PasswordCallback = func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			return nil, fmt.Errorf("password authentication is not implemented; use a key")
		}
	}
	cfg.PublicKeyCallback = func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		ok, err := authorized(c.User(), key, o)
		if err != nil {
			o.logf(stderr, "sshd: %s: %v", c.User(), err)
			return nil, err
		}
		if !ok {
			o.logf(stderr, "sshd: refused %s key %s for %s", key.Type(), ssh.FingerprintSHA256(key), c.User())
			return nil, fmt.Errorf("key not in authorized_keys")
		}
		o.logf(stderr, "sshd: accepted key for %s from %s", c.User(), c.RemoteAddr())
		return &ssh.Permissions{}, nil
	}
	cfg.AddHostKey(signer)
	return cfg, nil
}

// hostKey loads the host key, generating it once when the file does not exist.
// The generated key is announced on stderr, because a new fingerprint breaks
// every known_hosts entry and the caller has to know.
func hostKey(path, passphrase string, stdin *os.File, stderr io.Writer) (ssh.Signer, error) {
	if path == "" {
		path = "/etc/ssh/ssh_host_ed25519_key"
	}
	data, err := os.ReadFile(path)
	if err == nil {
		signer, err := ssh.ParsePrivateKey(data)
		if err == nil {
			return signer, nil
		}
		var missing *ssh.PassphraseMissingError
		if !errors.As(err, &missing) {
			return nil, fmt.Errorf("host key %s: %v", path, err)
		}
		pass := passphrase
		if pass == "" {
			// Started by hand, a server may ask; run from a service, it may not,
			// because nobody would answer and the start would hang.
			if stdin == nil || !term.IsTerminal(int(stdin.Fd())) {
				return nil, fmt.Errorf("host key %s is passphrase-protected: give -o HostKeyPassphraseFile=PATH, or start sshd from a terminal to be asked", path)
			}
			for attempt := 1; attempt <= 3 && pass == ""; attempt++ {
				fmt.Fprintf(stderr, "Enter passphrase for host key '%s': ", path)
				line, rerr := term.ReadPassword(int(stdin.Fd()))
				fmt.Fprintln(stderr)
				if rerr != nil {
					return nil, rerr
				}
				if len(line) > 0 {
					pass = string(line)
				}
			}
			if pass == "" {
				return nil, fmt.Errorf("host key %s: no passphrase given", path)
			}
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(pass))
		if err != nil {
			return nil, fmt.Errorf("host key %s: %v", path, err)
		}
		return signer, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("host key %s: %v", path, err)
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	block, err := ssh.MarshalPrivateKey(priv, "akmesh sshd host key")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return nil, err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(stderr, "sshd: generated host key %s (%s)\n", path, ssh.FingerprintSHA256(signer.PublicKey()))
	return signer, nil
}

// authorized reports whether key is listed in the user's authorized_keys.
func authorized(username string, key ssh.PublicKey, o *options) (bool, error) {
	u, err := user.Lookup(username)
	if err != nil {
		return false, err
	}
	// Without root the session could only run as ourselves, which is not the
	// account that was asked for.
	if euid := os.Geteuid(); euid != 0 && u.Uid != strconv.Itoa(euid) {
		return false, fmt.Errorf("cannot log in %s: the server runs as uid %d", username, euid)
	}
	path := keysPath(u, o.keysFile)
	if !o.anyOwner {
		if err := safePath(path, u); err != nil {
			return false, err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("authorized_keys %s: %v", path, err)
	}
	want := key.Marshal()
	var refused error
	for len(data) > 0 {
		candidate, _, options, rest, err := ssh.ParseAuthorizedKey(data)
		if err != nil {
			break // it skips broken lines itself; nothing usable is left
		}
		data = rest
		if !bytes.Equal(candidate.Marshal(), want) {
			continue
		}
		if name := unsupportedOption(options); name != "" {
			// A key limited to one command or one address must not become a
			// key for everything.
			refused = fmt.Errorf("authorized_keys %s: the option %q is not supported, the key is refused", path, name)
			continue
		}
		return true, nil
	}
	return false, refused
}

// unsupportedOption names the first option of a key line that this server cannot
// honour. The ones let through forbid or allow what it does not have.
func unsupportedOption(options []string) string {
	for _, option := range options {
		switch strings.ToLower(option) {
		case "no-port-forwarding", "no-agent-forwarding", "no-x11-forwarding", "no-user-rc",
			"port-forwarding", "agent-forwarding", "x11-forwarding", "user-rc", "pty":
			continue
		}
		name, _, _ := strings.Cut(option, "=")
		return name
	}
	return ""
}

// safePath is OpenSSH's StrictModes: whoever can write the file, or swap one of
// the directories above it, can log in as the user.
func safePath(path string, u *user.User) error {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	home, err := filepath.EvalSymlinks(u.HomeDir)
	if err != nil {
		home = u.HomeDir
	}
	for name := real; ; name = filepath.Dir(name) {
		info, err := os.Stat(name)
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 && strconv.Itoa(int(st.Uid)) != u.Uid {
			return fmt.Errorf("%s belongs to another user (-o StrictModes=no accepts it)", name)
		}
		// In a sticky directory such as /tmp nobody can swap a foreign entry.
		if info.Mode().Perm()&0o022 != 0 && (!info.IsDir() || info.Mode()&os.ModeSticky == 0) {
			return fmt.Errorf("%s can be written by others (-o StrictModes=no accepts it)", name)
		}
		if name == home || name == filepath.Dir(name) {
			return nil
		}
	}
}

// keysPath resolves AuthorizedKeysFile for a user, with %h the home directory
// and %u the user name (the two tokens OpenSSH documents for this option).
// A relative path starts in the home directory.
func keysPath(u *user.User, keysFile string) string {
	path := strings.TrimPrefix(keysFile, "~/")
	path = strings.ReplaceAll(path, "%h", u.HomeDir)
	path = strings.ReplaceAll(path, "%u", u.Username)
	if !filepath.IsAbs(path) {
		path = filepath.Join(u.HomeDir, path)
	}
	return path
}

// loginGrace is how long a connection may take to log in, OpenSSH's
// LoginGraceTime; without it idle connections pile up.
var loginGrace = 2 * time.Minute

// serve accepts connections until the listener fails.
func serve(ln net.Listener, cfg *ssh.ServerConfig, o *options, stderr io.Writer) int {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		conn, err := ln.Accept()
		if err != nil {
			o.logf(stderr, "sshd: %v", err)
			if errors.Is(err, net.ErrClosed) {
				return 1
			}
			// A client that hangs up early or a moment without file descriptors
			// must not end the server for everybody.
			time.Sleep(100 * time.Millisecond)
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			handle(conn, cfg, o, stderr)
		}()
	}
}

// handle runs one connection: authenticate, refuse everything that is not a
// session, and hand each session its own goroutine.
func handle(conn net.Conn, cfg *ssh.ServerConfig, o *options, stderr io.Writer) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(loginGrace))
	sconn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		o.logf(stderr, "sshd: handshake: %v", err)
		return
	}
	defer sconn.Close()
	conn.SetDeadline(time.Time{})
	o.logf(stderr, "sshd: connection from %s as %s", sconn.RemoteAddr(), sconn.User())
	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(ssh.UnknownChannelType, "only session channels are supported")
			continue
		}
		ch, chReqs, err := newCh.Accept()
		if err != nil {
			continue
		}
		go session(sconn, ch, chReqs, o, stderr)
	}
}

// ptyRequest is the payload of a pty-req request (RFC 4254, section 6.2).
type ptyRequest struct {
	Term   string
	Cols   uint32
	Rows   uint32
	Width  uint32
	Height uint32
	Modes  string
}

// session answers the requests of one session channel and runs the command.
func session(sconn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request, o *options, stderr io.Writer) {
	defer ch.Close()
	var (
		tty  bool // a client without TERM still asked for a terminal
		term string
		win  pty.Winsize
	)
	for req := range reqs {
		switch req.Type {
		case "pty-req":
			var p ptyRequest
			if err := ssh.Unmarshal(req.Payload, &p); err != nil {
				_ = req.Reply(false, nil)
				continue
			}
			tty, term = true, p.Term
			win = pty.Winsize{Cols: uint16(p.Cols), Rows: uint16(p.Rows)}
			_ = req.Reply(true, nil)
		case "window-change":
			var p struct{ Cols, Rows, Width, Height uint32 }
			if err := ssh.Unmarshal(req.Payload, &p); err != nil {
				continue
			}
			win = pty.Winsize{Cols: uint16(p.Cols), Rows: uint16(p.Rows)}
		case "env":
			// AcceptEnv is empty in OpenSSH by default; refuse so the client
			// does not wait for an answer.
			_ = req.Reply(false, nil)
		case "subsystem":
			// No SFTP in v1 (decided 07.12.2026); the name goes to the log
			// so a failed scp can be explained.
			var p struct{ Name string }
			_ = ssh.Unmarshal(req.Payload, &p)
			o.logf(stderr, "sshd: refused subsystem %q", p.Name)
			_ = req.Reply(false, nil)
		case "shell", "exec":
			var cmdline string
			if req.Type == "exec" {
				var payload struct{ Command string }
				if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
					_ = req.Reply(false, nil)
					continue
				}
				cmdline = payload.Command
			}
			_ = req.Reply(true, nil)
			code := runCommand(sconn, ch, reqs, cmdline, tty, term, win, o, stderr)
			status := struct{ Status uint32 }{uint32(code)}
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(&status))
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}

// runCommand starts the command as the user who logged in and shovels bytes until
// it ends. Without a pty-req there is no terminal: stdin, stdout and stderr are
// the channel, as in OpenSSH.
func runCommand(sconn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request, cmdline string, wantTTY bool, term string, win pty.Winsize, o *options, stderr io.Writer) int {
	u, err := user.Lookup(sconn.User())
	if err != nil {
		fmt.Fprintf(ch.Stderr(), "sshd: %v\r\n", err)
		return 255
	}
	shell := loginShell(u)
	cmd := exec.Command(shell)
	if cmdline != "" {
		cmd = exec.Command(shell, "-c", cmdline)
	}
	// A session of its own, so that a signal reaches everything it started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.SysProcAttr.Credential, err = credential(u); err != nil {
		fmt.Fprintf(ch.Stderr(), "sshd: %v\r\n", err)
		return 255
	}
	cmd.Env = sessionEnv(u, shell, term, cmd.SysProcAttr.Credential != nil)
	cmd.Dir = u.HomeDir
	if info, err := os.Stat(u.HomeDir); err != nil || !info.IsDir() {
		fmt.Fprintf(ch.Stderr(), "sshd: no home directory %s, starting in /\r\n", u.HomeDir)
		cmd.Dir = "/"
	}
	o.logf(stderr, "sshd: %s@%s runs %q (pty=%v term=%s)", sconn.User(), sconn.RemoteAddr(), cmdline, wantTTY, term)

	if !wantTTY {
		cmd.Stdout = ch
		cmd.Stderr = ch.Stderr()
		// A pipe, not cmd.Stdin: Wait would wait for the client to close its
		// side, and a terminal never does.
		in, err := cmd.StdinPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			return statusOf(err, ch)
		}
		go func() { _, _ = io.Copy(in, ch); in.Close() }()
		go sessionRequests(reqs, cmd.Process.Pid, nil)
		return statusOf(cmd.Wait(), ch)
	}

	f, tty, err := pty.Open()
	if err != nil {
		fmt.Fprintf(ch.Stderr(), "sshd: pty: %v\r\n", err)
		return 255
	}
	defer f.Close()
	_ = pty.Setsize(f, &win)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr.Setctty = true
	if c := cmd.SysProcAttr.Credential; c != nil {
		// The user has to be able to open their own terminal again.
		err = tty.Chown(int(c.Uid), -1)
	}
	if err == nil {
		err = cmd.Start()
	}
	tty.Close()
	if err != nil {
		return statusOf(err, ch)
	}
	go func() { _, _ = io.Copy(f, ch) }()
	go sessionRequests(reqs, cmd.Process.Pid, f)
	_, _ = io.Copy(ch, f)
	return statusOf(cmd.Wait(), ch)
}

// sessionRequests answers what the client sends while the command runs: a new
// window size, a signal. Unread, the requests would block the whole connection.
// When the client is gone the terminal goes too, and the shell with it.
func sessionRequests(reqs <-chan *ssh.Request, pid int, terminal *os.File) {
	for req := range reqs {
		switch req.Type {
		case "window-change":
			var p struct{ Cols, Rows, Width, Height uint32 }
			if err := ssh.Unmarshal(req.Payload, &p); err == nil && terminal != nil {
				_ = pty.Setsize(terminal, &pty.Winsize{Cols: uint16(p.Cols), Rows: uint16(p.Rows)})
			}
		case "signal":
			var p struct{ Name string }
			if err := ssh.Unmarshal(req.Payload, &p); err == nil {
				if sig := unix.SignalNum("SIG" + p.Name); sig != 0 {
					_ = syscall.Kill(-pid, sig)
				}
			}
		}
		_ = req.Reply(false, nil)
	}
	if terminal != nil {
		terminal.Close()
	}
}

// credential is the identity of the session, or nil when the server already is
// that user.
func credential(u *user.User) (*syscall.Credential, error) {
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return nil, err
	}
	if int(uid) == os.Geteuid() {
		return nil, nil
	}
	gid, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return nil, err
	}
	names, err := u.GroupIds()
	if err != nil {
		return nil, err
	}
	c := &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
	for _, name := range names {
		n, err := strconv.ParseUint(name, 10, 32)
		if err != nil {
			return nil, err
		}
		c.Groups = append(c.Groups, uint32(n))
	}
	return c, nil
}

// sessionEnv describes the account that logged in. Another user than the
// server's gets only what is not private to the server: its environment often
// holds passwords. The AKMESH_ settings stay, or a login would leave the policy.
func sessionEnv(u *user.User, shell, term string, foreign bool) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "HOME", "USER", "LOGNAME", "SHELL", "TERM", "PWD", "OLDPWD":
			continue
		case "PATH", "LANG", "TZ":
		default:
			if foreign && !strings.HasPrefix(name, "LC_") && !strings.HasPrefix(name, "AKMESH_") {
				continue
			}
		}
		env = append(env, kv)
	}
	env = append(env, "HOME="+u.HomeDir, "USER="+u.Username, "LOGNAME="+u.Username, "SHELL="+shell)
	if term != "" {
		env = append(env, "TERM="+term)
	}
	return env
}

// loginShell is the user's shell from /etc/passwd, with /bin/sh as the fallback
// OpenSSH also uses when the entry is empty.
func loginShell(u *user.User) string {
	// os/user does not expose the shell, so read it from the passwd file.
	data, err := os.ReadFile("/etc/passwd")
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Split(line, ":")
			if len(f) >= 7 && f[0] == u.Username && f[6] != "" {
				return f[6]
			}
		}
	}
	return "/bin/sh"
}

// statusOf turns the error of a finished command into the exit status the
// client sees: the command's own, 127 when it cannot start.
func statusOf(err error, ch ssh.Channel) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	fmt.Fprintf(ch.Stderr(), "sshd: %v\r\n", err)
	return 127
}
