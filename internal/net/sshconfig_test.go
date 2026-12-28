package net

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// TestSSHConfigBlocks pins the rules of ssh_config that decide where a login
// goes and how the host is checked; "ssh -G" gives the same values.
func TestSSHConfigBlocks(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(file, []byte(`User early
Host web* !web9
  Port=2201
  IdentityFile /k1
Match user nobody
  StrictHostKeyChecking no
  Port 9
Host db?
  HostName = db.internal
Host *
  Port 2222
  User late
  IdentityFile /k2
  StrictHostKeyChecking accept-new
`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		host, name, port string
		keys             []string
	}{
		{"web1", "web1", "2201", []string{"/k1", "/k2"}},
		{"web9", "web9", "2222", []string{"/k2"}},
		{"db1", "db.internal", "2222", []string{"/k2"}},
	} {
		opts := sshOptions{Host: c.host, Port: "22", ConfigFile: file}
		if err := applyConfig(&opts); err != nil {
			t.Fatal(err)
		}
		if opts.Host != c.name || opts.Port != c.port || opts.User != "early" || !slices.Equal(opts.Keys, c.keys) {
			t.Errorf("%s: %s@%s:%s keys %v", c.host, opts.User, opts.Host, opts.Port, opts.Keys)
		}
		if opts.HostKeys != hostKeyAcceptNew {
			t.Errorf("%s: host key policy %v taken from a Match block that does not apply", c.host, opts.HostKeys)
		}
	}
}

// TestDevNullKnownHostsStillChecks: the empty file is not StrictHostKeyChecking=no.
func TestDevNullKnownHostsStillChecks(t *testing.T) {
	for range 20 { // the result used to depend on the map order
		opts := sshOptions{}
		applyOverrides(&opts, map[string]string{"stricthostkeychecking": "yes", "userknownhostsfile": "/dev/null"}, os.Stderr)
		if opts.HostKeys != hostKeyStrict {
			t.Fatal("UserKnownHostsFile=/dev/null switched the host key check off")
		}
	}
}

// TestBrokenKnownHostsIsNotEmpty: accept-new took any key when the file did not parse.
func TestBrokenKnownHostsIsNotEmpty(t *testing.T) {
	known := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(known, []byte("example.com ssh-ed25519 !!!\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := hostKeyCallback(sshOptions{HostKeys: hostKeyAcceptNew, KnownHosts: []string{known}}, os.Stderr); err == nil {
		t.Error("a known_hosts file that does not parse was treated as empty")
	}
}

// TestKnownKeyIsAskedFor: the server has two keys, known_hosts has one of them,
// and the line before it lacks its newline.
func TestKnownKeyIsAskedFor(t *testing.T) {
	var extra ssh.Signer
	port := startSSHServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil }
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if extra, err = ssh.NewSignerFromKey(key); err != nil {
			t.Fatal(err)
		}
		cfg.AddHostKey(extra)
	})
	addr := net.JoinHostPort("127.0.0.1", port)
	// Fetch the ed25519 key the way ssh-keyscan does.
	var ed ssh.PublicKey
	ssh.Dial("tcp", addr, &ssh.ClientConfig{HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error { ed = key; return nil }})
	for _, key := range []ssh.PublicKey{ed, extra.PublicKey()} {
		known := filepath.Join(t.TempDir(), "known_hosts")
		if err := os.WriteFile(known, []byte(knownhosts.Line([]string{"other"}, key)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := writeKnownHost(known, addr, key); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(known); strings.Count(string(data), "\n") != 2 {
			t.Fatalf("the new entry was glued to the last line: %q", data)
		}
		client, err := buildSSHClient(sshOptions{User: "u", Host: "127.0.0.1", Port: port, KnownHosts: []string{known}, BatchMode: true, Password: "x"}, os.Stderr)
		if err != nil {
			t.Errorf("only %s known: %v", key.Type(), err)
			continue
		}
		client.Close()
	}
}

// TestConnectTimeoutCoversASilentServer: it only covered the TCP connection.
func TestConnectTimeoutCoversASilentServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	done := make(chan error, 1)
	go func() {
		_, err := buildSSHClient(sshOptions{User: "u", Host: "127.0.0.1", Port: port, HostKeys: hostKeyInsecure, BatchMode: true, Password: "x", ConnectTime: 300 * time.Millisecond}, os.Stderr)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("connected to a server that never spoke")
		}
	case <-time.After(10 * time.Second):
		t.Error("still waiting after 10 s with a timeout of 0.3 s")
	}
}
