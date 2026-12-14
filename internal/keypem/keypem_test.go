package keypem

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sha256Sum(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}

func genRSA(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func testKeys(t *testing.T) map[string]crypto.Signer {
	t.Helper()
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]crypto.Signer{"rsa": genRSA(t), "ecdsa": ec, "ed25519": ed}
}

// TestEncodeParse runs the real encoder and the real reader on both ends, for
// every key type and every cipher. A key that comes back as a different type
// or size would pass a mere "it parses" check, so the description is compared.
func TestEncodeParse(t *testing.T) {
	for name, key := range testKeys(t) {
		for _, cipher := range append([]string{""}, CipherNames()...) {
			pass := ""
			if cipher != "" {
				pass = "geheim"
			}
			pemBytes, err := EncodePrivatePEM(key, cipher, pass)
			if err != nil {
				t.Fatalf("%s/%s: encode: %v", name, cipher, err)
			}
			got, err := ParsePrivateKey(pemBytes, pass)
			if err != nil {
				t.Fatalf("%s/%s: parse: %v", name, cipher, err)
			}
			if Describe(got) != Describe(key) {
				t.Fatalf("%s/%s: came back as %s, want %s", name, cipher, Describe(got), Describe(key))
			}
			// The signature is the real proof: the reopened key must sign
			// something its public half verifies.
			if err := signsAndVerifies(got); err != nil {
				t.Fatalf("%s/%s: %v", name, cipher, err)
			}
		}
	}
}

func signsAndVerifies(key crypto.Signer) error {
	msg := []byte("knoten")
	var sig []byte
	var err error
	switch k := key.(type) {
	case *rsa.PrivateKey:
		sig, err = rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sha256Sum(msg))
		if err != nil {
			return err
		}
		return rsa.VerifyPKCS1v15(&k.PublicKey, crypto.SHA256, sha256Sum(msg), sig)
	case *ecdsa.PrivateKey:
		sig, err = ecdsa.SignASN1(rand.Reader, k, sha256Sum(msg))
		if err != nil {
			return err
		}
		if !ecdsa.VerifyASN1(&k.PublicKey, sha256Sum(msg), sig) {
			return errors.New("signature does not verify")
		}
		return nil
	case ed25519.PrivateKey:
		if !ed25519.Verify(k.Public().(ed25519.PublicKey), msg, ed25519.Sign(k, msg)) {
			return errors.New("signature does not verify")
		}
		return nil
	}
	return errors.New("unexpected key type")
}

// TestPassphraseErrors holds the two failures a caller must tell apart.
func TestPassphraseErrors(t *testing.T) {
	pemBytes, err := EncodePrivatePEM(genRSA(t), "aes-256-cbc", "richtig")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePrivateKey(pemBytes, ""); !errors.Is(err, ErrPassphraseRequired) {
		t.Fatalf("without passphrase: %v, want ErrPassphraseRequired", err)
	}
	if _, err := ParsePrivateKey(pemBytes, "falsch"); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("wrong passphrase: %v, want ErrBadPassphrase", err)
	}
	if _, err := ParsePrivateKey(pemBytes, "richtig"); err != nil {
		t.Fatalf("right passphrase: %v", err)
	}
}

// TestOptionChecks: a passphrase without a cipher and the other way round are
// refused instead of writing a key that says it is sealed and is not.
func TestOptionChecks(t *testing.T) {
	if _, err := EncodePrivatePEM(genRSA(t), "", "geheim"); err == nil {
		t.Fatal("a passphrase without a cipher was accepted")
	}
	if _, err := EncodePrivatePEM(genRSA(t), "aes-256-cbc", ""); err == nil {
		t.Fatal("a cipher without a passphrase was accepted")
	}
	if _, err := EncodePrivatePEM(genRSA(t), "aes-999-cbc", "geheim"); err == nil || !strings.Contains(err.Error(), "unknown cipher") {
		t.Fatalf("unknown cipher: %v", err)
	}
}

// TestScryptIsNamed builds a PBES2 envelope with the scrypt KDF and insists the
// reader says so instead of calling it a wrong passphrase.
func TestScryptIsNamed(t *testing.T) {
	salt := []byte("0123456789abcdef")
	kdfParams, err := asn1.Marshal(struct {
		Salt []byte
		N    int
		R    int
		P    int
	}{salt, 16384, 8, 1})
	if err != nil {
		t.Fatal(err)
	}
	ivDER, err := asn1.Marshal(make([]byte, 8))
	if err != nil {
		t.Fatal(err)
	}
	pbes2ParamsDER, err := asn1.Marshal(pbes2Params{
		KDF:    pkix.AlgorithmIdentifier{Algorithm: oidScrypt, Parameters: asn1.RawValue{FullBytes: kdfParams}},
		Scheme: pkix.AlgorithmIdentifier{Algorithm: oidE3DESCBC, Parameters: asn1.RawValue{FullBytes: ivDER}},
	})
	if err != nil {
		t.Fatal(err)
	}
	der, err := asn1.Marshal(encryptedPrivateKeyInfo{
		Algorithm:     pkix.AlgorithmIdentifier{Algorithm: oidPBES2, Parameters: asn1.RawValue{FullBytes: pbes2ParamsDER}},
		EncryptedData: make([]byte, 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: der})
	_, err = ParsePrivateKey(pemBytes, "egal")
	if err == nil || !strings.Contains(err.Error(), "scrypt") {
		t.Fatalf("scrypt key: %v, want a message naming scrypt", err)
	}
}

// TestPSSKey parses an RSASSA-PSS PKCS#8 the way OpenSSL 3 writes one.
func TestPSSKey(t *testing.T) {
	key := genRSA(t)
	der, err := EncodePSSPrivate(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		t.Fatal("x509 accepted the PSS wrapper; the test no longer covers the gap")
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	got, err := ParsePrivateKey(pemBytes, "")
	if err != nil {
		t.Fatalf("PSS key: %v", err)
	}
	if Describe(got) != "rsa 2048" {
		t.Fatalf("PSS key came back as %s", Describe(got))
	}
	// The same key sealed must also open: the wrapper sits inside the envelope.
	sealed, err := EncodePrivatePEM(got, "aes-256-cbc", "geheim")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePrivateKey(sealed, "geheim"); err != nil {
		t.Fatalf("encrypted PSS key: %v", err)
	}
}

// TestOpenSSLCrossCheck is the proof that the bytes are OpenSSL's: a key sealed
// here has to open with openssl, and one sealed by openssl has to open here.
func TestOpenSSLCrossCheck(t *testing.T) {
	openssl, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("no openssl on PATH; the cross-check needs both sides")
	}
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.pem")
	pemBytes, err := EncodePrivatePEM(genRSA(t), "aes-256-cbc", "geheim")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ours, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(openssl, "pkey", "-in", ours, "-passin", "pass:geheim", "-noout", "-text")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("openssl could not read the key sealed here: %v\n%s", err, out)
	}

	plain := filepath.Join(dir, "plain.pem")
	if out, err := exec.Command(openssl, "pkey", "-in", ours, "-passin", "pass:geheim", "-out", plain).CombinedOutput(); err != nil {
		t.Fatalf("openssl could not decrypt our key: %v\n%s", err, out)
	}
	theirs := filepath.Join(dir, "theirs.pem")
	if out, err := exec.Command(openssl, "pkey", "-in", plain, "-aes-256-cbc", "-passout", "pass:geheim", "-out", theirs).CombinedOutput(); err != nil {
		t.Fatalf("openssl could not seal its own key: %v\n%s", err, out)
	}
	data, err := os.ReadFile(theirs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePrivateKey(data, "geheim"); err != nil {
		t.Fatalf("a key sealed by openssl did not open here: %v", err)
	}
	if _, err := ParsePrivateKey(data, "falsch"); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("wrong passphrase on an openssl key: %v, want ErrBadPassphrase", err)
	}
}

// TestTerminalPassphraseNeedsATerminal: a pipe is not a person. Without a real
// terminal the call refuses instead of waiting for a line that never comes.
func TestTerminalPassphraseNeedsATerminal(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	var prompt strings.Builder
	if _, err := ReadPassphraseTerminal(r, &prompt, "passphrase: "); !errors.Is(err, ErrNotATerminal) {
		t.Fatalf("pipe: %v, want ErrNotATerminal", err)
	}
	if prompt.String() != "" {
		t.Fatalf("prompted (%q) before knowing that nobody can answer", prompt.String())
	}
	if _, err := ReadPassphraseTerminal(nil, &prompt, "x"); !errors.Is(err, ErrNotATerminal) {
		t.Fatalf("nil stdin: %v", err)
	}
}
