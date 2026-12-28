//go:build linux

package sshd

import (
	"bytes"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func openSession(t *testing.T) *ssh.Session {
	t.Helper()
	s := startServer(t)
	client, err := s.dial(t, s.keys)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func waitFor(t *testing.T, sess *ssh.Session, what string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: the session still hangs after 10 s", what)
		return nil
	}
}

// TestSessionIsTheUsers: home directory and environment of the account, not
// those the server was started with.
func TestSessionIsTheUsers(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("USER", me.Username)
	t.Setenv("HOME", t.TempDir())
	sess := openSession(t)
	out, err := sess.Output(`echo "$HOME $LOGNAME $(pwd -P)"`)
	home, _ := filepath.EvalSymlinks(me.HomeDir)
	if want := me.HomeDir + " " + me.Username + " " + home + "\n"; err != nil || string(out) != want {
		t.Errorf("%q, %v, want %q", out, err, want)
	}
}

// TestExecEndsWithOpenStdin: a client on a terminal never closes its side.
func TestExecEndsWithOpenStdin(t *testing.T) {
	sess := openSession(t)
	if _, err := sess.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := sess.Start("exit 3"); err != nil {
		t.Fatal(err)
	}
	if err, ok := waitFor(t, sess, "stdin open").(*ssh.ExitError); !ok || err.ExitStatus() != 3 {
		t.Errorf("%v, want status 3", err)
	}
}

// TestRequestsDuringTheCommand (from a client without TERM): the new window size and the signal arrive, and
// more requests than the queue holds do not block the connection.
func TestRequestsDuringTheCommand(t *testing.T) {
	sess := openSession(t)
	var out bytes.Buffer
	sess.Stdout = &out
	if err := sess.RequestPty("", 24, 80, nil); err != nil {
		t.Fatal(err)
	}
	if err := sess.Start(`trap 'stty size; exit 5' TERM; while :; do sleep 0.1; done`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	for i := range 50 {
		if err := sess.WindowChange(30+i, 100); err != nil {
			t.Fatal(err)
		}
	}
	if err := sess.Signal(ssh.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err, ok := waitFor(t, sess, "SIGTERM").(*ssh.ExitError); !ok || err.ExitStatus() != 5 {
		t.Errorf("%v, want status 5", err)
	}
	if !strings.Contains(out.String(), "79 100") {
		t.Errorf("the size stayed: %q", out.String())
	}
}

// TestSilentConnectionIsClosed: nobody may hold a connection without a login.
func TestSilentConnectionIsClosed(t *testing.T) {
	defer func(d time.Duration) { loginGrace = d }(loginGrace)
	loginGrace = 200 * time.Millisecond
	s := startServer(t)
	conn, err := net.Dial("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.Copy(io.Discard, conn); err != nil {
		t.Errorf("the server keeps the connection: %v", err)
	}
}

// TestAuthorizedKeysLimits: a limited key is no full login, and neither is a file
// that others can write.
func TestAuthorizedKeysLimits(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	key := newKey(t).PublicKey()
	line := string(ssh.MarshalAuthorizedKey(key))
	dir := t.TempDir()
	o := defaultOptions()
	o.keysFile = filepath.Join(dir, "authorized_keys")
	for _, c := range []struct {
		text      string
		file, dir os.FileMode
		anyOwner  bool
		want      bool
	}{
		{line, 0o600, 0o700, false, true},
		{"no-pty-typo\nssh-ed25519 broken\n" + line, 0o600, 0o700, false, true},
		{"no-port-forwarding,no-X11-forwarding " + line, 0o600, 0o700, false, true},
		{`command="/bin/true" ` + line, 0o600, 0o700, false, false},
		{`from="10.0.0.1" ` + line, 0o600, 0o700, false, false},
		{"restrict " + line, 0o600, 0o700, false, false},
		{line, 0o620, 0o700, false, false},
		{line, 0o600, 0o777, false, false},
		{line, 0o620, 0o777, true, true},
	} {
		if err := os.WriteFile(o.keysFile, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chmod(o.keysFile, c.file)
		os.Chmod(dir, c.dir)
		o.anyOwner = c.anyOwner
		if ok, err := authorized(me.Username, key, o); ok != c.want {
			t.Errorf("%.30q file %o dir %o: %v (%v), want %v", c.text, c.file, c.dir, ok, err, c.want)
		}
	}
	if os.Geteuid() != 0 {
		o.anyOwner = true
		if ok, _ := authorized("root", key, o); ok {
			t.Error("a login as root was given a session of the server's own user")
		}
	}
}

// TestForeignEnvironment: secrets of the server stay with the server.
func TestForeignEnvironment(t *testing.T) {
	t.Setenv("DB_PASSWORD", "x")
	t.Setenv("AKMESH_POLICY", "/p")
	env := strings.Join(sessionEnv(&user.User{Username: "u", HomeDir: "/h"}, "/bin/sh", "", true), "\n") + "\n"
	if strings.Contains(env, "DB_PASSWORD") || !strings.Contains(env, "AKMESH_POLICY=/p\n") || !strings.Contains(env, "HOME=/h\n") {
		t.Errorf("%s", env)
	}
}
