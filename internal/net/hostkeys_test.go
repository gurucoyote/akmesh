package net

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// TestAcceptNewLearnsThenRemembers covers acmesh-lyd0.2: the first contact writes
// exactly one known_hosts line, the second contact uses it and changes nothing.
func TestAcceptNewLearnsThenRemembers(t *testing.T) {
	port := startSSHServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = func(conn ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			return nil, nil
		}
	})
	known := filepath.Join(t.TempDir(), "known_hosts")
	opts := sshOptions{
		User:       "test",
		Host:       "127.0.0.1",
		Port:       port,
		HostKeys:   hostKeyAcceptNew,
		KnownHosts: []string{known},
		BatchMode:  true,
		Password:   "egal",
	}

	client, err := buildSSHClient(opts, os.Stderr)
	if err != nil {
		t.Fatalf("first contact failed: %v", err)
	}
	client.Close()
	first, err := os.ReadFile(known)
	if err != nil {
		t.Fatalf("known_hosts was not written: %v", err)
	}
	if lines := strings.Count(strings.TrimSpace(string(first)), "\n") + 1; lines != 1 {
		t.Fatalf("want exactly one line after the first contact, got %d: %q", lines, first)
	}

	client, err = buildSSHClient(opts, os.Stderr)
	if err != nil {
		t.Fatalf("second contact failed: %v", err)
	}
	client.Close()
	second, err := os.ReadFile(known)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("the second contact changed known_hosts:\nbefore %q\nafter  %q", first, second)
	}
}

// TestAcceptNewRefusesAChangedKey: a different key for the same host is an error
// with a hint, and the stored file stays as it is.
func TestAcceptNewRefusesAChangedKey(t *testing.T) {
	port := startSSHServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = func(conn ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			return nil, nil
		}
	})
	// A known_hosts entry for this very host and port, but with a different key.
	_, otherPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherPub, err := ssh.NewPublicKey(otherPriv.Public())
	if err != nil {
		t.Fatal(err)
	}
	known := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize("127.0.0.1:" + port)}, otherPub)
	if err := os.WriteFile(known, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := sshOptions{
		User:       "test",
		Host:       "127.0.0.1",
		Port:       port,
		HostKeys:   hostKeyAcceptNew,
		KnownHosts: []string{known},
		BatchMode:  true,
		Password:   "egal",
	}
	_, err = buildSSHClient(opts, os.Stderr)
	if err == nil {
		t.Fatal("a changed host key must not be accepted")
	}
	if !strings.Contains(err.Error(), "does not match") || !strings.Contains(err.Error(), "ssh-keygen -R") {
		t.Fatalf("want the mismatch error with the ssh-keygen hint, got %v", err)
	}
	after, err := os.ReadFile(known)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != line+"\n" {
		t.Fatalf("the stored file changed: %q", after)
	}
}

// TestStrictNoWritesNothing: "no" keeps trusting blindly and must not write.
func TestStrictNoWritesNothing(t *testing.T) {
	port := startSSHServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = func(conn ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			return nil, nil
		}
	})
	known := filepath.Join(t.TempDir(), "known_hosts")
	opts := sshOptions{
		User:       "test",
		Host:       "127.0.0.1",
		Port:       port,
		HostKeys:   hostKeyInsecure,
		KnownHosts: []string{known},
		BatchMode:  true,
		Password:   "egal",
	}
	client, err := buildSSHClient(opts, os.Stderr)
	if err != nil {
		t.Fatalf("StrictHostKeyChecking=no failed: %v", err)
	}
	client.Close()
	if _, err := os.Stat(known); !os.IsNotExist(err) {
		t.Fatalf("StrictHostKeyChecking=no wrote a known_hosts file: %v", err)
	}
}

// TestStrictStillRefusesAnUnknownHost: the default stays strict.
func TestStrictStillRefusesAnUnknownHost(t *testing.T) {
	port := startSSHServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = func(conn ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			return nil, nil
		}
	})
	known := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(known, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	opts := sshOptions{
		User:       "test",
		Host:       "127.0.0.1",
		Port:       port,
		KnownHosts: []string{known},
		BatchMode:  true,
		Password:   "egal",
	}
	if _, err := buildSSHClient(opts, os.Stderr); err == nil {
		t.Fatal("strict mode let an unknown host in")
	}
}
