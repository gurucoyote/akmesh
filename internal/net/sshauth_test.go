package net

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// startSSHServer runs an in-process ssh server on 127.0.0.1 and returns the port
// it listens on. It lives in the test binary so the auth paths can be exercised
// without a sshd, PAM or an account on this machine.
func startSSHServer(t *testing.T, configure func(*ssh.ServerConfig)) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{ServerVersion: "SSH-2.0-akmeshtest"}
	configure(cfg)
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				sconn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				defer sconn.Close()
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					// A session is enough for "does the login work".
					if newChan.ChannelType() != "session" {
						newChan.Reject(ssh.UnknownChannelType, "sessions only")
						continue
					}
					ch, _, err := newChan.Accept()
					if err != nil {
						return
					}
					ch.Close()
				}
			}()
		}
	}()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// testKey writes a fresh ed25519 key as PEM into dir and returns path and signer.
func testKey(t *testing.T, dir, name string) (string, ssh.Signer, ed25519.PrivateKey) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return path, signer, priv
}

// TestKeyboardInteractiveAuth covers acmesh-lyd0.1: a server that refuses
// passwords and only offers keyboard-interactive must let us in when a password
// is known.
func TestKeyboardInteractiveAuth(t *testing.T) {
	const password = "geheim"
	port := startSSHServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = nil
		cfg.KeyboardInteractiveCallback = func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			answers, err := challenge("", "", []string{"Password: "}, []bool{false})
			if err != nil {
				return nil, err
			}
			if len(answers) == 1 && answers[0] == password {
				return nil, nil
			}
			return nil, os.ErrPermission
		}
	})
	opts := sshOptions{
		User:      "test",
		Host:      "127.0.0.1",
		Port:      port,
		HostKeys:  hostKeyInsecure,
		BatchMode: true,
		Password:  password,
	}
	client, err := buildSSHClient(opts, os.Stderr)
	if err != nil {
		t.Fatalf("keyboard-interactive login failed: %v", err)
	}
	client.Close()
}

// TestAgentKeyIsOffered covers acmesh-lyd0.1: a key only ssh-agent holds must be
// enough. HOME points at an empty directory, so no default key file can help.
func TestAgentKeyIsOffered(t *testing.T) {
	dir := t.TempDir()
	_, signer, priv := testKey(t, dir, "agentkey")

	sockDir := t.TempDir()
	sock := filepath.Join(sockDir, "agent.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("no unix socket here: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: priv}); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go agent.ServeAgent(keyring, conn)
		}
	}()

	pub := signer.PublicKey()
	port := startSSHServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PublicKeyCallback = func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if key.Type() == pub.Type() && string(key.Marshal()) == string(pub.Marshal()) {
				return nil, nil
			}
			return nil, os.ErrPermission
		}
	})

	t.Setenv("SSH_AUTH_SOCK", sock)
	t.Setenv("HOME", t.TempDir())
	opts := sshOptions{User: "test", Host: "127.0.0.1", Port: port, HostKeys: hostKeyInsecure, BatchMode: true}
	client, err := buildSSHClient(opts, os.Stderr)
	if err != nil {
		t.Fatalf("agent login failed: %v", err)
	}
	client.Close()

	// With -i the agent stays out: only the named key is offered, so the login
	// against the same server must fail (acmesh-lyd0.1, IdentitiesOnly).
	otherDir := t.TempDir()
	otherPath, _, _ := testKey(t, otherDir, "otherkey")
	opts.Keys = []string{otherPath}
	if _, err := buildSSHClient(opts, os.Stderr); err == nil {
		t.Fatal("-i was given, yet the agent key still let us in")
	}
}

// TestNoAuthMethodsIsAClearError keeps the old promise for a script: no key, no
// password, nothing to ask.
func TestNoAuthMethodsIsAClearError(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	t.Setenv("HOME", t.TempDir())
	opts := sshOptions{User: "test", Host: "127.0.0.1", Port: "22", HostKeys: hostKeyInsecure, BatchMode: true}
	_, err := buildSSHClient(opts, os.Stderr)
	if err == nil || !strings.Contains(err.Error(), "no usable key") {
		t.Fatalf("want the clear no-auth error, got %v", err)
	}
}
