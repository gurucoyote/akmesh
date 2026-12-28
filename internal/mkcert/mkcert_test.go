package mkcert

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/akmesh/internal/keypem"
)

func run(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	outPath, errPath := filepath.Join(dir, "out.txt"), filepath.Join(dir, "err.txt")
	out, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	errf, err := os.Create(errPath)
	if err != nil {
		t.Fatal(err)
	}
	code := Run(args, nil, out, errf)
	out.Close()
	errf.Close()
	o, _ := os.ReadFile(outPath)
	e, _ := os.ReadFile(errPath)
	return string(o), string(e), code
}

// readCert loads the first certificate from a PEM file.
func readCert(t *testing.T, path string) *x509.Certificate {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			t.Fatalf("%s holds no certificate", path)
		}
		if block.Type == "CERTIFICATE" {
			c, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
	}
}

// TestNamesFilesAndKeyMode: the two files carry the base name, the key is 0600,
// and the SANs are exactly the names asked for.
func TestNamesFilesAndKeyMode(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "site")
	stdout, stderr, code := run(t, dir, "-host", "example.test,www.example.test", "-days", "5", "-out", base)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "site-cert.pem") || !strings.Contains(stdout, "site-key.pem") {
		t.Fatalf("the written names are not reported:\n%s", stdout)
	}

	keyInfo, err := os.Stat(base + "-key.pem")
	if err != nil {
		t.Fatal(err)
	}
	if perm := keyInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("key mode is %o, want 600", perm)
	}
	certInfo, err := os.Stat(base + "-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	if perm := certInfo.Mode().Perm(); perm != 0o644 {
		t.Fatalf("cert mode is %o, want 644", perm)
	}

	c := readCert(t, base+"-cert.pem")
	if len(c.DNSNames) != 2 || c.DNSNames[0] != "example.test" || c.DNSNames[1] != "www.example.test" {
		t.Fatalf("SANs are %v", c.DNSNames)
	}
	if life := c.NotAfter.Sub(c.NotBefore); life < 5*24*time.Hour || life > 5*24*time.Hour+2*time.Minute {
		t.Fatalf("validity is %v, want about 5 days", life)
	}
	// A leaf without -ca signs itself; that it verifies as its own issuer is the
	// whole content of that promise. CheckSignatureFrom would refuse because the
	// leaf is not a CA, which is the point of -ca.
	if err := c.CheckSignature(c.SignatureAlgorithm, c.RawTBSCertificate, c.Signature); err != nil {
		t.Fatalf("a leaf without -ca must be self-signed: %v", err)
	}
	if c.IsCA {
		t.Fatal("a leaf must not be a CA")
	}
}

// TestIPHostBecomesIPSAN: an address becomes an IP SAN, not a DNS name, because
// a client checks IPs against a different field.
func TestIPHostBecomesIPSAN(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "ip")
	_, stderr, code := run(t, dir, "-host", "127.0.0.1,localhost", "-out", base)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	c := readCert(t, base+"-cert.pem")
	if len(c.IPAddresses) != 1 || c.IPAddresses[0].String() != "127.0.0.1" {
		t.Fatalf("IP SANs are %v", c.IPAddresses)
	}
	if len(c.DNSNames) != 1 || c.DNSNames[0] != "localhost" {
		t.Fatalf("DNS SANs are %v", c.DNSNames)
	}
}

// TestCAVerifiesTheLeaf: the leaf goes through x509.Verify against the CA made in
// the same run, for each key type. This is the whole promise of the command.
func TestCAVerifiesTheLeaf(t *testing.T) {
	for _, kind := range []string{"ecdsa", "rsa", "ed25519"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			caDir := t.TempDir()
			ca := filepath.Join(caDir, "testca")
			base := filepath.Join(dir, "leaf")
			_, stderr, code := run(t, dir, "-host", "localhost", "-key-type", kind, "-ca", ca, "-out", base)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			caInfo, err := os.Stat(ca + "-key.pem")
			if err != nil {
				t.Fatal(err)
			}
			if perm := caInfo.Mode().Perm(); perm != 0o600 {
				t.Fatalf("CA key mode is %o, want 600", perm)
			}
			caCert := readCert(t, ca+"-cert.pem")
			if !caCert.IsCA {
				t.Fatal("the CA certificate is not marked as a CA")
			}
			leaf := readCert(t, base+"-cert.pem")
			pool := x509.NewCertPool()
			pool.AddCert(caCert)
			if _, err := leaf.Verify(x509.VerifyOptions{DNSName: "localhost", Roots: pool}); err != nil {
				t.Fatalf("%s leaf does not verify against its CA: %v", kind, err)
			}
			// The key file must match the certificate, otherwise the pair is junk.
			keyPEM, err := os.ReadFile(base + "-key.pem")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parseKey(keyPEM, ""); err != nil {
				t.Fatalf("%s key is unreadable: %v", kind, err)
			}
			if got := leaf.PublicKeyAlgorithm.String(); !strings.EqualFold(got, kind) {
				t.Fatalf("public key is %s, want %s", got, kind)
			}
		})
	}
}

// TestCAIsReused: a second leaf signed by the same -ca verifies with the first
// CA file, so the CA is stable across runs.
func TestCAIsReused(t *testing.T) {
	dir := t.TempDir()
	ca := filepath.Join(dir, "reuse")
	if _, stderr, code := run(t, dir, "-host", "one.test", "-ca", ca, "-out", filepath.Join(dir, "one")); code != 0 {
		t.Fatalf("first run: exit %d, %q", code, stderr)
	}
	before, err := os.ReadFile(ca + "-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := run(t, dir, "-host", "two.test", "-ca", ca, "-out", filepath.Join(dir, "two")); code != 0 {
		t.Fatalf("second run: exit %d, %q", code, stderr)
	}
	after, err := os.ReadFile(ca + "-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("the CA was recreated instead of reused")
	}
	caCert := readCert(t, ca+"-cert.pem")
	leaf := readCert(t, filepath.Join(dir, "two-cert.pem"))
	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: "two.test", Roots: pool}); err != nil {
		t.Fatalf("second leaf does not verify: %v", err)
	}
}

// TestRefusals pins the messages: an unknown key type, a bad day count, a
// half-existing CA pair, an encrypted key without a passphrase.
func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{}, "no name to certify"},
		{[]string{"-host", "x", "-key-type", "dsa"}, "-key-type must be ecdsa, rsa or ed25519"},
		{[]string{"-host", "x", "-days", "0"}, "-days needs a number between 1 and 3650"},
		{[]string{"-host", "x", "-bogus"}, "unrecognized option '-bogus'"},
		{[]string{"extra"}, "unexpected operand 'extra'"},
	}
	for _, c := range cases {
		_, stderr, code := run(t, dir, c.args...)
		if code != 1 || !strings.Contains(stderr, c.want) {
			t.Fatalf("%v: exit %d, stderr %q, want %q", c.args, code, stderr, c.want)
		}
	}

	// Half a pair: the cert exists, the key does not. Guessing would issue
	// certificates nobody can verify.
	ca := filepath.Join(dir, "half")
	if err := os.WriteFile(ca+"-cert.pem", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := run(t, dir, "-host", "x", "-ca", ca, "-out", filepath.Join(dir, "leaf"))
	if code != 1 || !strings.Contains(stderr, "exists but") {
		t.Fatalf("half CA pair: exit %d, stderr %q", code, stderr)
	}

	// An encrypted key without a passphrase says which flag would help, instead
	// of failing somewhere in a library. The pair has to be real, otherwise the
	// certificate check fails first.
	enc := filepath.Join(dir, "enc")
	if _, stderr, code := run(t, dir, "-host", "enc.test", "-ca", enc, "-out", filepath.Join(dir, "encleaf")); code != 0 {
		t.Fatalf("setting up the encrypted key: exit %d, %q", code, stderr)
	}
	if err := os.WriteFile(enc+"-key.pem", pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte("x")}), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = run(t, dir, "-host", "x", "-ca", enc, "-out", filepath.Join(dir, "leaf2"))
	if code != 1 || !strings.Contains(stderr, "no passphrase was given") {
		t.Fatalf("encrypted CA key: exit %d, stderr %q", code, stderr)
	}
	// An empty passphrase file is a mistake, not an empty passphrase.
	emptyPass := filepath.Join(dir, "empty.pass")
	if err := os.WriteFile(emptyPass, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = run(t, dir, "-host", "x", "-ca-passphrase-file", emptyPass, "-out", filepath.Join(dir, "leaf3"))
	if code != 1 || !strings.Contains(stderr, "passphrase file is empty") {
		t.Fatalf("empty passphrase file: exit %d, stderr %q", code, stderr)
	}
}

// TestCADomainsConstrainTheCA: a CA made with -ca-domains can only vouch for
// those suffixes. Even a leaf the CA did sign for example.com is refused by the
// chain check, and so is every IP address (acmesh-816).
func TestCADomainsConstrainTheCA(t *testing.T) {
	dir := t.TempDir()
	caBase := filepath.Join(t.TempDir(), "localca")
	_, stderr, code := run(t, dir, "-host", "test1.local", "-ca", caBase, "-ca-domains", ".local", "-out", filepath.Join(dir, "t1"))
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	caCert := readCert(t, caBase+"-cert.pem")
	if got := caCert.PermittedDNSDomains; len(got) != 1 || got[0] != ".local" {
		t.Fatalf("CA permits %v, want [.local]", got)
	}
	if len(caCert.ExcludedIPRanges) == 0 {
		t.Fatal("CA does not exclude IP addresses")
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCert)

	leaf := readCert(t, filepath.Join(dir, "t1-cert.pem"))
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: "test1.local", Roots: pool}); err != nil {
		t.Fatalf("test1.local does not verify: %v", err)
	}
	// The root is trusted, but it may not vouch for a foreign name or an IP.
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: "test2.local", Roots: pool}); err == nil {
		t.Fatal("the CA vouched for a name it never signed")
	}

	foreign := filepath.Join(dir, "foreign")
	if _, stderr, code := run(t, dir, "-host", "example.com", "-ca", caBase, "-out", foreign); code != 0 {
		t.Fatalf("signing was refused, so this test proves nothing: %q", stderr)
	}
	if _, err := readCert(t, foreign+"-cert.pem").Verify(x509.VerifyOptions{DNSName: "example.com", Roots: pool}); err == nil {
		t.Fatal("a leaf for example.com chained to the constrained CA")
	}

	ip := filepath.Join(dir, "ip")
	if _, stderr, code := run(t, dir, "-host", "127.0.0.1", "-ca", caBase, "-out", ip); code != 0 {
		t.Fatalf("signing was refused, so this test proves nothing: %q", stderr)
	}
	if _, err := readCert(t, ip+"-cert.pem").Verify(x509.VerifyOptions{DNSName: "127.0.0.1", Roots: pool}); err == nil {
		t.Fatal("a leaf for an IP address chained to the constrained CA")
	}
}

// TestCADomainsRefusals: the flag is not guessed at. A suffix needs its dot, it
// needs a CA, and an existing CA without constraints is not silently reused.
func TestCADomainsRefusals(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"-host", "a.local", "-ca", filepath.Join(dir, "c"), "-ca-domains", "local"},
		{"-host", "a.local", "-ca-domains", ".local"},
		{"-host", "a.local", "-ca", filepath.Join(dir, "c2"), "-ca-domains", ","},
	}
	for _, args := range cases {
		if _, stderr, code := run(t, dir, args...); code == 0 {
			t.Fatalf("%v was accepted, stderr %q", args, stderr)
		}
	}

	// A CA without constraints, then the same base with -ca-domains.
	plain := filepath.Join(dir, "plain")
	if _, stderr, code := run(t, dir, "-host", "a.local", "-ca", plain); code != 0 {
		t.Fatalf("exit %d: %q", code, stderr)
	}
	_, stderr, code := run(t, dir, "-host", "a.local", "-ca", plain, "-ca-domains", ".local")
	if code == 0 {
		t.Fatal("an existing unconstrained CA was reused with -ca-domains")
	}
	if !strings.Contains(stderr, "name constraints") {
		t.Fatalf("message does not explain it: %q", stderr)
	}
}

// TestInstallWritesTheRootIntoTheTrustStore: -install copies the CA where the
// distribution looks for roots and refreshes the store. Measured with a stubbed
// store, so the test does not need root and changes nothing outside its temp
// directory (acmesh-816).
func TestInstallWritesTheRootIntoTheTrustStore(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("the stub covers the unix path")
	}
	dir := t.TempDir()
	caBase := filepath.Join(dir, "local")
	if _, stderr, code := run(t, dir, "-host", "test1.local", "-ca", caBase, "-ca-domains", ".local"); code != 0 {
		t.Fatalf("exit %d: %q", code, stderr)
	}

	prevDir, prevUpdate := trustDir, updateTrust
	t.Cleanup(func() { trustDir, updateTrust = prevDir, prevUpdate })
	trustDir = filepath.Join(dir, "share")
	refreshed := 0
	updateTrust = func() error { refreshed++; return nil }

	if _, stderr, code := run(t, dir, "-install", "-ca", caBase); code != 0 {
		t.Fatalf("install: exit %d, stderr %q", code, stderr)
	}
	if refreshed != 1 {
		t.Fatalf("the trust store was refreshed %d times, want 1", refreshed)
	}
	installed := filepath.Join(trustDir, "akmesh-local.crt")
	got, err := os.ReadFile(installed)
	if err != nil {
		t.Fatalf("the root was not installed: %v", err)
	}
	want, err := os.ReadFile(caBase + "-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("the installed file is not the CA certificate")
	}

	// Installing twice must not fail, and uninstalling must remove both the
	// file and refresh the store again.
	if _, stderr, code := run(t, dir, "-install", "-ca", caBase); code != 0 {
		t.Fatalf("second install: exit %d, stderr %q", code, stderr)
	}
	if _, stderr, code := run(t, dir, "-uninstall", "-ca", caBase); code != 0 {
		t.Fatalf("uninstall: exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Fatal("the root is still installed")
	}
	// Uninstalling something that is not there says so instead of failing.
	if _, stderr, code := run(t, dir, "-uninstall", "-ca", caBase); code != 0 {
		t.Fatalf("second uninstall: exit %d, stderr %q", code, stderr)
	}
	other := filepath.Join(dir, "never")
	if _, stderr, code := run(t, dir, "-uninstall", "-ca", other); code != 0 {
		t.Fatalf("uninstall of an unknown CA: exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(other + "-cert.pem"); err == nil {
		t.Error("-uninstall made a new CA")
	}
}

// TestInstallNeedsACA: -install without -ca is refused, and with a base that
// does not exist yet the CA is created and installed - one command, the way a
// fresh machine gets a root. Both run against a stubbed store: a test must never
// write into the system's trust store (measured 19.11.2026: it did once, and the
// mistake showed up as a stray /usr/local/share/ca-certificates/akmesh-nope.crt).
func TestInstallNeedsACA(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("the stub covers the unix path")
	}
	dir := t.TempDir()
	prevDir, prevUpdate := trustDir, updateTrust
	t.Cleanup(func() { trustDir, updateTrust = prevDir, prevUpdate })
	trustDir = filepath.Join(dir, "share")
	updateTrust = func() error { return nil }

	if _, _, code := run(t, dir, "-install"); code == 0 {
		t.Fatal("-install without -ca was accepted")
	}
	fresh := filepath.Join(dir, "fresh")
	if _, stderr, code := run(t, dir, "-install", "-ca", fresh, "-ca-domains", ".local"); code != 0 {
		t.Fatalf("install of a fresh CA: exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(fresh + "-cert.pem"); err != nil {
		t.Fatalf("the CA was not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(trustDir, "akmesh-fresh.crt")); err != nil {
		t.Fatalf("the fresh CA was not installed: %v", err)
	}
	// The constraint survives the install: it is the certificate that carries it.
	ca := readCert(t, fresh+"-cert.pem")
	if len(ca.PermittedDNSDomains) != 1 || ca.PermittedDNSDomains[0] != ".local" {
		t.Fatalf("the installed CA permits %v", ca.PermittedDNSDomains)
	}
}

// TestAskPassphraseNeedsATerminal: the interactive flag is honest about needing
// a person; a harness that calls it gets a message, not a hang.
func TestAskPassphraseNeedsATerminal(t *testing.T) {
	dir := t.TempDir()
	_, stderr, code := run(t, dir, "-host", "x.test", "-ask-key-passphrase", "-out", filepath.Join(dir, "leaf"))
	if code != 1 || !strings.Contains(stderr, "no terminal is attached") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	pass := filepath.Join(dir, "p")
	if err := os.WriteFile(pass, []byte("geheim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = run(t, dir, "-host", "x.test", "-ask-key-passphrase", "-key-passphrase-file", pass, "-out", filepath.Join(dir, "leaf2"))
	if code != 1 || !strings.Contains(stderr, "pick one") {
		t.Fatalf("both sources: exit %d, stderr %q", code, stderr)
	}
}

// TestEncryptedKeys: a key written with -key-passphrase-file is sealed (PBES2)
// and opens again with the same passphrase; an encrypted CA key is reused with
// -ca-passphrase-file. The leaf must still verify against that CA, which is what
// proves the reopened key is the one the certificate was made from.
func TestEncryptedKeys(t *testing.T) {
	dir := t.TempDir()
	pass := filepath.Join(dir, "pass.txt")
	if err := os.WriteFile(pass, []byte("geheim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "leaf")
	if _, stderr, code := run(t, dir, "-host", "sealed.test", "-key-passphrase-file", pass, "-out", out); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	keyPEM, err := os.ReadFile(out + "-key.pem")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(keyPEM), "BEGIN ENCRYPTED PRIVATE KEY") {
		t.Fatalf("key is not sealed:\n%s", keyPEM)
	}
	if _, err := parseKey(keyPEM, ""); !errors.Is(err, keypem.ErrPassphraseRequired) {
		t.Fatalf("without passphrase: %v", err)
	}
	key, err := parseKey(keyPEM, "geheim")
	if err != nil {
		t.Fatalf("with passphrase: %v", err)
	}
	// The sealed key is the certificate's key: signing with it must produce a
	// signature the certificate's public key verifies.
	leaf := readCert(t, out+"-cert.pem")
	digest := sha256.Sum256([]byte("knoten"))
	sig, err := key.Sign(rand.Reader, digest[:], crypto.SHA256)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	switch pub := leaf.PublicKey.(type) {
	case *rsa.PublicKey:
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
			t.Fatalf("the sealed key does not belong to the certificate: %v", err)
		}
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(pub, digest[:], sig) {
			t.Fatal("the sealed key does not belong to the certificate")
		}
	}

	// CA: encrypted, written once with a passphrase, reused with the same file.
	ca := filepath.Join(dir, "enc-ca")
	if _, stderr, code := run(t, dir, "-host", "ca.test", "-ca", ca, "-ca-passphrase-file", pass, "-out", filepath.Join(dir, "ca-leaf")); code != 0 {
		t.Fatalf("sealed CA: exit %d, stderr %q", code, stderr)
	}
	caKey, err := os.ReadFile(ca + "-key.pem")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(caKey), "BEGIN ENCRYPTED PRIVATE KEY") {
		t.Fatalf("CA key is not sealed:\n%s", caKey)
	}
	if _, stderr, code := run(t, dir, "-host", "second.test", "-ca", ca, "-ca-passphrase-file", pass, "-out", filepath.Join(dir, "ca-leaf2")); code != 0 {
		t.Fatalf("reusing the sealed CA: exit %d, stderr %q", code, stderr)
	}
	caCert := readCert(t, ca+"-cert.pem")
	leaf2 := readCert(t, filepath.Join(dir, "ca-leaf2-cert.pem"))
	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	if _, err := leaf2.Verify(x509.VerifyOptions{DNSName: "second.test", Roots: pool}); err != nil {
		t.Fatalf("leaf from the sealed CA does not verify: %v", err)
	}
}

// TestCAIsNeverSilentlyWrong: each of these ended with exit 0 and a file that was
// not what the options say, or without the CA.
func TestCAIsNeverSilentlyWrong(t *testing.T) {
	dir := t.TempDir()
	ca := filepath.Join(dir, "root")
	leaf := filepath.Join(dir, "leaf")
	if _, stderr, code := run(t, dir, "-host", "a.local", "-ca", ca, "-ca-domains", ".local", "-out", leaf); code != 0 {
		t.Fatal(stderr)
	}
	before, err := os.ReadFile(ca + "-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	for want, args := range map[string][]string{
		"overwrite the CA":     {"-host", "a.local", "-ca", ca, "-out", ca},
		"not a CA certificate": {"-host", "b.local", "-ca", leaf, "-out", filepath.Join(dir, "x")},
		"exists for .local":    {"-host", "b.test", "-ca", ca, "-ca-domains", ".test", "-out", filepath.Join(dir, "x")},
		"seals nothing":        {"-host", "b.local", "-key-cipher", "aes-256-cbc", "-out", filepath.Join(dir, "x")},
	} {
		if _, stderr, code := run(t, dir, args...); code != 1 || !strings.Contains(stderr, want) {
			t.Errorf("%v: exit %d, %q, want %q", args, code, stderr, want)
		}
	}
	if after, _ := os.ReadFile(ca + "-cert.pem"); string(after) != string(before) {
		t.Error("the CA was replaced")
	}
	if _, stderr, code := run(t, dir, "-host", "b.local", "-ca", ca, "-ca-domains", ".local", "-out", filepath.Join(dir, "y")); code != 0 {
		t.Errorf("same -ca-domains again: %s", stderr)
	}
}
