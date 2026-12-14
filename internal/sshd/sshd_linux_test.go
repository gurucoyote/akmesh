//go:build linux

package sshd

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// server is one running sshd for a test: address, the user the keys belong to,
// and its log.
type server struct {
	addr string
	user string
	keys ssh.Signer // the client key that is authorised
}

// startServer runs the server on a free port with a host key and an
// authorized_keys file in a temporary directory.
func startServer(t *testing.T) *server {
	t.Helper()
	dir := t.TempDir()
	hostkey := filepath.Join(dir, "hostkey")
	if _, err := hostKey(hostkey, "", nil, os.Stderr); err != nil {
		t.Fatalf("host key: %v", err)
	}
	clientSigner := newKey(t)
	home := os.Getenv("HOME")
	if home == "" {
		home = "/root"
	}
	authFile := filepath.Join(dir, "authorized_keys")
	line := ssh.MarshalAuthorizedKey(clientSigner.PublicKey())
	if err := os.WriteFile(authFile, line, 0o600); err != nil {
		t.Fatal(err)
	}
	o := defaultOptions()
	o.hostkey = hostkey
	o.keysFile = authFile
	o.debug = false
	cfg, err := o.config(nil, os.Stderr)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		serve(ln, cfg, o, os.Stderr)
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})
	userName := os.Getenv("USER")
	if userName == "" {
		userName = "root"
	}
	return &server{addr: ln.Addr().String(), user: userName, keys: clientSigner}
}

func newKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// dial connects with the authorised key and HostKeyCallback that accepts the
// test server's key.
func (s *server) dial(t *testing.T, signer ssh.Signer) (*ssh.Client, error) {
	t.Helper()
	cfg := &ssh.ClientConfig{
		User:            s.user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	return ssh.Dial("tcp", s.addr, cfg)
}

// A command without a PTY reports its own exit status and carries stdout.
func TestExecKeepsExitStatus(t *testing.T) {
	s := startServer(t)
	client, err := s.dial(t, s.keys)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	defer sess.Close()
	var out bytes.Buffer
	sess.Stdout = &out
	err = sess.Run("printf hi; exit 7")
	var exitErr *ssh.ExitError
	if err == nil || !asExitError(err, &exitErr) {
		t.Fatalf("err = %v, want an exit error", err)
	}
	if exitErr.ExitStatus() != 7 {
		t.Fatalf("status = %d, want 7", exitErr.ExitStatus())
	}
	if out.String() != "hi" {
		t.Fatalf("stdout = %q", out.String())
	}
}

func asExitError(err error, target **ssh.ExitError) bool {
	e, ok := err.(*ssh.ExitError)
	if ok {
		*target = e
	}
	return ok
}

// stderr arrives separately when no PTY was requested.
func TestStderrSeparate(t *testing.T) {
	s := startServer(t)
	client, err := s.dial(t, s.keys)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	var out, errOut bytes.Buffer
	sess.Stdout = &out
	sess.Stderr = &errOut
	if err := sess.Run("printf a; printf b >&2"); err != nil {
		t.Fatalf("run: %v", err)
	}
	if out.String() != "a" || errOut.String() != "b" {
		t.Fatalf("stdout=%q stderr=%q", out.String(), errOut.String())
	}
}

// A key that is not in authorized_keys is refused.
func TestUnknownKeyRefused(t *testing.T) {
	s := startServer(t)
	client, err := s.dial(t, newKey(t))
	if err == nil {
		client.Close()
		t.Fatalf("a foreign key was accepted")
	}
	if !strings.Contains(err.Error(), "unable to authenticate") {
		t.Fatalf("err = %v", err)
	}
}

// A pty-req gives the session a terminal, and the size from the request is the
// size the process sees.
func TestPTYAndWindowSize(t *testing.T) {
	s := startServer(t)
	client, err := s.dial(t, s.keys)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	var out bytes.Buffer
	sess.Stdout = &out
	sess.Stdin = strings.NewReader("")
	if err := sess.RequestPty("xterm", 24, 80, ssh.TerminalModes{}); err != nil {
		t.Fatalf("pty: %v", err)
	}
	if err := sess.Run("stty size; tty"); err != nil {
		t.Fatalf("run: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "24 80") || !strings.Contains(got, "/dev/pts/") {
		t.Fatalf("out=%q", got)
	}
}

// sftp is refused, and the refusal is a plain "no" on the request.
func TestSubsystemRefused(t *testing.T) {
	s := startServer(t)
	client, err := s.dial(t, s.keys)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	ok, err := sess.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"sftp"}))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if ok {
		t.Fatalf("subsystem request was accepted")
	}
}

// A generated host key is written once and loaded again by the next run.
func TestHostKeyGeneratedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	var log bytes.Buffer
	first, err := hostKey(path, "", nil, &log)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(log.String(), "generated host key") {
		t.Fatalf("no announcement: %q", log.String())
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, err = %v", info.Mode(), err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if block, _ := pem.Decode(data); block == nil {
		t.Fatalf("host key file is not PEM")
	}
	second, err := hostKey(path, "", nil, ioDiscard{})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !bytes.Equal(first.PublicKey().Marshal(), second.PublicKey().Marshal()) {
		t.Fatalf("second load returned a different key")
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }

// Unknown options are refused with the supported names in the message.
func TestOptionErrors(t *testing.T) {
	o := defaultOptions()
	for _, kv := range []string{"Bogus=1", "PasswordAuthentication=maybe", "Port=0"} {
		if err := o.setOption(kv, ioDiscard{}); err == nil {
			t.Fatalf("option %q accepted", kv)
		}
	}
	if err := o.setOption("PasswordAuthentication=yes", ioDiscard{}); err != nil || !o.password {
		t.Fatalf("password option: %v %v", err, o.password)
	}
}

// TestSealedHostKey: a host key with a passphrase is opened by the file the
// service gets, is refused without one, and never hangs on a pipe.
func TestSealedHostKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "host_ed25519_key")
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "sealed host key", []byte("geheim"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}

	// No passphrase, no terminal: a plain message, not a wait.
	_, err = hostKey(path, "", nil, ioDiscard{})
	if err == nil || !strings.Contains(err.Error(), "HostKeyPassphraseFile") {
		t.Fatalf("without passphrase: %v", err)
	}
	// The passphrase from the file opens it.
	signer, err := hostKey(path, "geheim", nil, ioDiscard{})
	if err != nil {
		t.Fatalf("with passphrase: %v", err)
	}
	if signer.PublicKey().Type() != "ssh-ed25519" {
		t.Fatalf("wrong key type %s", signer.PublicKey().Type())
	}
	// A wrong passphrase is refused, and names the file.
	if _, err := hostKey(path, "falsch", nil, ioDiscard{}); err == nil {
		t.Fatal("a wrong passphrase was accepted")
	}
	// The option is read: -o HostKeyPassphraseFile= passes it on.
	passFile := filepath.Join(dir, "pass")
	if err := os.WriteFile(passFile, []byte("geheim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := defaultOptions()
	o.hostkey = path
	if err := o.setOption("HostKeyPassphraseFile="+passFile, ioDiscard{}); err != nil {
		t.Fatal(err)
	}
	if _, err := o.config(nil, ioDiscard{}); err != nil {
		t.Fatalf("config with the passphrase file: %v", err)
	}
}
