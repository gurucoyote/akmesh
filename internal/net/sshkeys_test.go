package net

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

// sealedKey writes an OpenSSH key with a passphrase and returns its path and bytes.
func sealedKey(t *testing.T) (string, []byte) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "sealed", []byte("geheim"))
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(block)
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, data
}

// TestKeySignerAsksOnlyWithTerminal: the passphrase is asked for when a person
// can answer, and never otherwise. BatchMode and a pipe both end in the same
// plain reason, with no prompt written.
func TestKeySignerAsksOnlyWithTerminal(t *testing.T) {
	path, data := sealedKey(t)
	logPath := filepath.Join(t.TempDir(), "err")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	readLog := func() string {
		b, _ := os.ReadFile(logPath)
		return string(b)
	}
	logFile.Truncate(0)

	// A pipe is not a terminal.
	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatal(perr)
	}
	defer r.Close()
	defer w.Close()
	_, err = keySigner(path, data, r, logFile, false)
	if !errors.Is(err, errPassphraseNoTerminal) {
		t.Fatalf("pipe: %v, want errPassphraseNoTerminal", err)
	}
	if got := readLog(); got != "" {
		t.Fatalf("prompted (%q) although nobody could answer", got)
	}

	// BatchMode never asks, even with a terminal.
	logFile.Truncate(0)
	if _, err := logFile.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := keySigner(path, data, os.Stdin, logFile, true); !errors.Is(err, errPassphraseNoTerminal) {
		t.Fatalf("batch: %v", err)
	}
	if got := readLog(); got != "" {
		t.Fatalf("BatchMode wrote a prompt: %q", got)
	}

	// A broken key is reported as such, not as "needs a passphrase".
	if _, err := keySigner(path, []byte("nonsense"), r, logFile, false); err == nil || errors.Is(err, errPassphraseNoTerminal) {
		t.Fatalf("nonsense key: %v", err)
	}

	// An open key needs no prompt at all.
	_, open, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	openBlock, err := ssh.MarshalPrivateKey(open, "open")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := keySigner(path, pem.EncodeToMemory(openBlock), r, logFile, true)
	if err != nil {
		t.Fatalf("open key: %v", err)
	}
	if signer.PublicKey().Type() != "ssh-ed25519" {
		t.Fatalf("open key type %s", signer.PublicKey().Type())
	}
}
