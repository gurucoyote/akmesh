package keycrypt

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/akmesh/internal/keypem"
)

// harness runs the command with real files, the way a shell would: stdin and the
// outputs are files, so nothing here depends on a terminal.
func harness(t *testing.T, dir string, stdin []byte, args ...string) (string, string, int) {
	t.Helper()
	var in *os.File
	if stdin != nil {
		path := filepath.Join(dir, "stdin")
		if err := os.WriteFile(path, stdin, 0o600); err != nil {
			t.Fatal(err)
		}
		var err error
		in, err = os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer in.Close()
	}
	outPath, errPath := filepath.Join(dir, "out"), filepath.Join(dir, "err")
	out, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	erf, err := os.Create(errPath)
	if err != nil {
		t.Fatal(err)
	}
	defer erf.Close()
	code := Run(args, in, out, erf)
	o, _ := os.ReadFile(outPath)
	e, _ := os.ReadFile(errPath)
	return string(o), string(e), code
}

// plainKey writes an unsealed RSA key and returns its path.
func plainKey(t *testing.T, dir string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func passFile(t *testing.T, dir, name, pass string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(pass+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestReportAndSeal is the whole way round: report plain, seal, report sealed
// without opening it, report sealed after opening it, and unseal back to the
// same key the certificate would have been made from.
func TestReportAndSeal(t *testing.T) {
	dir := t.TempDir()
	keyPath := plainKey(t, dir)
	pass := passFile(t, dir, "pass", "geheim")

	out, _, code := harness(t, dir, nil, keyPath)
	if code != 0 || !strings.Contains(out, "rsa 2048, plain") {
		t.Fatalf("report: exit %d, %q", code, out)
	}

	sealed := filepath.Join(dir, "sealed.pem")
	if _, stderr, code := harness(t, dir, nil, "-encrypt", "-new-passphrase-file", pass, "-out", sealed, keyPath); code != 0 {
		t.Fatalf("encrypt: exit %d, %q", code, stderr)
	}
	data, err := os.ReadFile(sealed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "BEGIN ENCRYPTED PRIVATE KEY") {
		t.Fatalf("not sealed:\n%s", data)
	}
	if st, _ := os.Stat(sealed); st.Mode().Perm() != 0o600 {
		t.Fatalf("sealed file mode %o, want 600", st.Mode().Perm())
	}

	// Without a passphrase the type is not guessed.
	out, _, code = harness(t, dir, nil, sealed)
	if code != 0 || !strings.Contains(out, "sealed with a passphrase") {
		t.Fatalf("sealed report: exit %d, %q", code, out)
	}
	out, _, code = harness(t, dir, nil, "-passphrase-file", pass, sealed)
	if code != 0 || !strings.Contains(out, "rsa 2048, sealed") {
		t.Fatalf("opened report: exit %d, %q", code, out)
	}

	// Unsealing gives back the same key, checked by comparing the PKCS#1 DER.
	plain := filepath.Join(dir, "back.pem")
	if _, stderr, code := harness(t, dir, nil, "-decrypt", "-passphrase-file", pass, "-out", plain, sealed); code != 0 {
		t.Fatalf("decrypt: exit %d, %q", code, stderr)
	}
	before, err := keypem.ParsePrivateKey(mustRead(t, keyPath), "")
	if err != nil {
		t.Fatal(err)
	}
	after, err := keypem.ParsePrivateKey(mustRead(t, plain), "")
	if err != nil {
		t.Fatal(err)
	}
	if string(x509.MarshalPKCS1PrivateKey(before.(*rsa.PrivateKey))) != string(x509.MarshalPKCS1PrivateKey(after.(*rsa.PrivateKey))) {
		t.Fatal("the key that came back is not the one that went in")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestRefusals pins the messages a caller depends on: exit 2 for usage, exit 1
// for a file or a passphrase that does not fit.
func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	keyPath := plainKey(t, dir)
	pass := passFile(t, dir, "pass", "geheim")
	sealedPath := filepath.Join(dir, "sealed.pem")
	if _, _, code := harness(t, dir, nil, "-encrypt", "-new-passphrase-file", pass, "-out", sealedPath, keyPath); code != 0 {
		t.Fatal("setup: sealing failed")
	}
	wrong := passFile(t, dir, "wrong", "falsch")

	cases := []struct {
		args []string
		want string
		code int
	}{
		{[]string{}, "missing key file", 2},
		{[]string{"-info", "-decrypt", keyPath}, "exclude each other", 2},
		{[]string{"-bogus", keyPath}, "unrecognized option '-bogus'", 2},
		{[]string{"-cipher", "aes-1-cbc", "-encrypt", keyPath}, "-cipher must be one of", 2},
		{[]string{"-encrypt", keyPath}, "-encrypt needs -new-passphrase-file", 1},
		{[]string{"-decrypt", keyPath}, "not sealed", 1},
		{[]string{"-encrypt", "-new-passphrase-file", pass, sealedPath}, "sealed: give -passphrase-file", 1},
		{[]string{"-decrypt", "-passphrase-file", wrong, sealedPath}, "wrong passphrase", 1},
		{[]string{filepath.Join(dir, "nope.pem")}, "no such file", 1},
	}
	for _, c := range cases {
		_, stderr, code := harness(t, dir, nil, c.args...)
		if code != c.code {
			t.Fatalf("%v: exit %d, want %d (stderr %q)", c.args, code, c.code, stderr)
		}
		if c.want != "" && !strings.Contains(stderr, c.want) {
			t.Fatalf("%v: stderr %q, want %q", c.args, stderr, c.want)
		}
	}
}

// TestStdinAndHelp: the key can come from stdin, and both spellings of help
// answer with the usage line and exit 0, as scripts/help-audit.sh demands.
func TestStdinAndHelp(t *testing.T) {
	dir := t.TempDir()
	keyPath := plainKey(t, dir)
	out, stderr, code := harness(t, dir, mustRead(t, keyPath), "-")
	if code != 0 || !strings.Contains(out, "rsa 2048, plain") {
		t.Fatalf("stdin: exit %d, out %q, err %q", code, out, stderr)
	}
	for _, flag := range []string{"-h", "--help"} {
		out, _, code := harness(t, dir, nil, flag)
		if code != 0 || !strings.Contains(out, "usage: keycrypt") {
			t.Fatalf("%s: exit %d, %q", flag, code, out)
		}
	}
}

// TestOpenSSLLikeSealedFile: a key sealed by a foreign tool (here our own
// encoder with a different cipher) is opened and reported as before.
func TestOtherCipher(t *testing.T) {
	dir := t.TempDir()
	keyPath := plainKey(t, dir)
	pass := passFile(t, dir, "pass", "geheim")
	key, err := keypem.ParsePrivateKey(mustRead(t, keyPath), "")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := keypem.EncodePrivatePEM(key, "des-ede3-cbc", "geheim")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "3des.pem")
	if err := os.WriteFile(path, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := harness(t, dir, nil, "-passphrase-file", pass, path)
	if code != 0 || !strings.Contains(out, "rsa 2048, sealed") {
		t.Fatalf("3des: exit %d, out %q, err %q", code, out, stderr)
	}
}

// TestPSSKeyStaysOne: sealing turned an RSA-PSS key into a plain RSA key.
func TestPSSKeyStaysOne(t *testing.T) {
	dir := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := keypem.EncodePSSPrivate(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "pss.pem")
	before := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(path, before, 0o600); err != nil {
		t.Fatal(err)
	}
	pass := passFile(t, dir, "pass", " ge heim ")
	if _, stderr, code := harness(t, dir, nil, "-encrypt", "-new-passphrase-file", pass, "-out", path, path); code != 0 {
		t.Fatal(stderr)
	}
	// Blanks are part of the passphrase, as for openssl.
	if _, err := keypem.ParsePrivateKey(mustRead(t, path), " ge heim "); err != nil {
		t.Error(err)
	}
	if _, stderr, code := harness(t, dir, nil, "-decrypt", "-passphrase-file", pass, "-out", path, path); code != 0 {
		t.Fatal(stderr)
	}
	if after := mustRead(t, path); string(after) != string(before) {
		t.Errorf("the key changed:\n%s", after)
	}
}
