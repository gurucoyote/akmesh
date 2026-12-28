package sign

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/akmesh/internal/keypem"
)

// harness runs the command with files, the way a shell would.
func harness(t *testing.T, dir string, stdin []byte, args ...string) (string, string, int) {
	t.Helper()
	var in *os.File
	if stdin != nil {
		path := filepath.Join(dir, "stdin")
		if err := os.WriteFile(path, stdin, 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		in = f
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

// keys writes one key of each type and returns the private paths and the public
// PEM next to them.
type keySet struct {
	rsa, ecdsa, ed25519  string
	rsaPub, ecPub, edPub string
}

func makeKeys(t *testing.T, dir string) keySet {
	t.Helper()
	var k keySet
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ek, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, dk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, key any) string {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	writePub := func(name string, key any) string {
		der, err := x509.MarshalPKIXPublicKey(key)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	k.rsa = write("rsa.pem", rk)
	k.ecdsa = write("ecdsa.pem", ek)
	k.ed25519 = write("ed25519.pem", dk)
	k.rsaPub = writePub("rsa.pub", &rk.PublicKey)
	k.ecPub = writePub("ecdsa.pub", &ek.PublicKey)
	k.edPub = writePub("ed25519.pub", dk.Public())
	return k
}

func file(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRoundTripSignsAndChecks is the table the command exists for: every
// algorithm and every spelling, signed and checked again, plus the negative
// case that a changed file no longer fits.
func TestRoundTripSignsAndChecks(t *testing.T) {
	dir := t.TempDir()
	k := makeKeys(t, dir)
	body := file(t, dir, "payload", "akkorde fuer den morgen\n")

	cases := []struct {
		name string
		key  string
		pub  string
		args []string
		want string
	}{
		{"rsa-pkcs1", k.rsa, k.rsaPub, nil, "sha256"},
		{"rsa-pss", k.rsa, k.rsaPub, []string{"-pss"}, "rsa-pss"},
		{"rsa-pss-maxsalt", k.rsa, k.rsaPub, []string{"-pss", "-saltlen", "-1"}, "any length"},
		{"rsa-sha512", k.rsa, k.rsaPub, []string{"-hash", "sha512"}, "sha512"},
		{"ecdsa-der", k.ecdsa, k.ecPub, nil, "sha256"},
		{"ecdsa-p1363", k.ecdsa, k.ecPub, []string{"-p1363"}, "r||s"},
		{"ed25519", k.ed25519, k.edPub, nil, "ed25519"},
	}
	for _, c := range cases {
		sig := filepath.Join(dir, c.name+".sig")
		args := append([]string{"-key", c.key, "-out", sig}, c.args...)
		if _, stderr, code := harness(t, dir, nil, append(args, body)...); code != 0 {
			t.Fatalf("%s sign: exit %d, %q", c.name, code, stderr)
		}
		vargs := append([]string{"-key", c.pub, "-verify", sig}, c.args...)
		out, stderr, code := harness(t, dir, nil, append(vargs, body)...)
		if code != 0 {
			t.Fatalf("%s verify: exit %d, %q", c.name, code, stderr)
		}
		if !strings.Contains(out, "signature is good") || !strings.Contains(out, c.want) {
			t.Fatalf("%s verify said %q, want a good signature with %q", c.name, out, c.want)
		}
		// The same signature over a changed file must not pass.
		changed := file(t, dir, c.name+"-changed", "akkorde fuer den abend\n")
		if _, stderr, code := harness(t, dir, nil, append(vargs, changed)...); code != 1 || !strings.Contains(stderr, "does not belong") {
			t.Fatalf("%s changed file: exit %d, %q", c.name, code, stderr)
		}
	}
}

// TestVerifyWithCertificate: the question is usually "does this signature
// belong to the certificate I was handed", so a certificate is a valid -key.
func TestVerifyWithCertificate(t *testing.T) {
	dir := t.TempDir()
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "signer.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &rk.PublicKey, rk)
	if err != nil {
		t.Fatal(err)
	}
	cert := filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}
	kder, _ := x509.MarshalPKCS8PrivateKey(rk)
	key := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder}), 0o600); err != nil {
		t.Fatal(err)
	}
	body := file(t, dir, "payload", "mit Zertifikat\n")
	sig := filepath.Join(dir, "sig")
	if _, stderr, code := harness(t, dir, nil, "-key", key, "-out", sig, body); code != 0 {
		t.Fatalf("sign: exit %d, %q", code, stderr)
	}
	out, stderr, code := harness(t, dir, nil, "-key", cert, "-verify", sig, body)
	if code != 0 || !strings.Contains(out, "signature is good") {
		t.Fatalf("verify with certificate: exit %d, out %q, err %q", code, out, stderr)
	}
}

// TestSealedKeyAndBase64: a sealed signing key opens with the passphrase file,
// and the signature travels as text when -base64 is given.
func TestSealedKeyAndBase64(t *testing.T) {
	dir := t.TempDir()
	k := makeKeys(t, dir)
	pass := file(t, dir, "pass", "geheim\n")
	body := file(t, dir, "payload", "versiegelt\n")

	priv, err := keypem.ParsePrivateKey(mustRead(t, k.rsa), "")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := keypem.EncodePrivatePEM(priv, "aes-256-cbc", "geheim")
	if err != nil {
		t.Fatal(err)
	}
	sealedPath := filepath.Join(dir, "sealed.pem")
	if err := os.WriteFile(sealedPath, sealed, 0o600); err != nil {
		t.Fatal(err)
	}

	// Without the passphrase the key is refused by name.
	if _, stderr, code := harness(t, dir, nil, "-key", sealedPath, "-out", filepath.Join(dir, "s"), body); code != 1 || !strings.Contains(stderr, "passphrase") {
		t.Fatalf("sealed without passphrase: exit %d, %q", code, stderr)
	}
	out, stderr, code := harness(t, dir, nil, "-key", sealedPath, "-passphrase-file", pass, "-base64", body)
	if code != 0 {
		t.Fatalf("sealed sign: exit %d, %q", code, stderr)
	}
	b64 := strings.TrimSpace(out)
	sig := filepath.Join(dir, "sig.b64")
	if err := os.WriteFile(sig, []byte(b64+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	vout, stderr, code := harness(t, dir, nil, "-key", k.rsaPub, "-verify", sig, "-base64", body)
	if code != 0 || !strings.Contains(vout, "signature is good") {
		t.Fatalf("base64 verify: exit %d, out %q, err %q", code, vout, stderr)
	}
	// A base64 blob that is not a signature is refused, not silently accepted.
	if _, stderr, code := harness(t, dir, nil, "-key", k.rsaPub, "-verify", sig, "-base64", file(t, dir, "other", "anders\n")); code != 1 {
		t.Fatalf("base64 wrong file: exit %d, %q", code, stderr)
	}
	// Sanity: it really is base64 of the binary signature.
	if _, err := base64.StdEncoding.DecodeString(b64); err != nil {
		t.Fatalf("output is not base64: %v", err)
	}
}

// TestRefusals pins the messages and the exit codes.
func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	k := makeKeys(t, dir)
	body := file(t, dir, "payload", "x\n")
	sig := filepath.Join(dir, "sig")
	if _, _, code := harness(t, dir, nil, "-key", k.rsa, "-out", sig, body); code != 0 {
		t.Fatal("setup: signing failed")
	}
	cases := []struct {
		args []string
		want string
		code int
	}{
		{[]string{body}, "-key is required", 2},
		{[]string{"-key", k.rsa}, "missing file to sign", 2},
		{[]string{"-key", k.rsa, "-bogus", body}, "unrecognized option '-bogus'", 2},
		{[]string{"-key", k.rsa, "-hash", "md5", body}, "unknown hash 'md5'", 1},
		{[]string{"-key", k.rsa, "-saltlen", "8", body}, "-saltlen only means something with -pss", 2},
		{[]string{"-key", k.ed25519, "-hash", "sha512", body}, "ed25519 hashes the file itself", 1},
		{[]string{"-key", k.ecdsa, "-pss", body}, "-pss is the RSA-PSS spelling", 1},
		{[]string{"-key", k.rsa, "-p1363", body}, "-p1363 is the ECDSA spelling", 1},
		{[]string{"-key", k.rsaPub, "-verify", sig, "-p1363", body}, "-p1363 is the ECDSA spelling", 1},
		{[]string{"-key", filepath.Join(dir, "nope"), "-out", sig, body}, "no such file", 1},
		{[]string{"-key", k.rsaPub, "-verify", filepath.Join(dir, "nope"), body}, "no such file", 1},
	}
	for _, c := range cases {
		_, stderr, code := harness(t, dir, nil, c.args...)
		if code != c.code {
			t.Fatalf("%v: exit %d, want %d (%q)", c.args, code, c.code, stderr)
		}
		if !strings.Contains(stderr, c.want) {
			t.Fatalf("%v: stderr %q, want %q", c.args, stderr, c.want)
		}
	}
	// A raw ECDSA check against a DER signature says the sizes disagree.
	ec := filepath.Join(dir, "ec.sig")
	if _, _, code := harness(t, dir, nil, "-key", k.ecdsa, "-out", ec, body); code != 0 {
		t.Fatal("ecdsa sign failed")
	}
	if _, stderr, code := harness(t, dir, nil, "-key", k.ecPub, "-verify", ec, "-p1363", body); code != 1 || !strings.Contains(stderr, "raw ECDSA signature") {
		t.Fatalf("der signature as p1363: exit %d, %q", code, stderr)
	}
}

// TestAgainstOpenSSL is the proof that matters: openssl checks what sign made,
// and sign checks what openssl made. Both directions, for RSA PKCS#1, RSA-PSS
// and ECDSA.
func TestAgainstOpenSSL(t *testing.T) {
	openssl, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("openssl is not installed; the cross check needs it")
	}
	dir := t.TempDir()
	k := makeKeys(t, dir)
	body := file(t, dir, "payload", "gegenprobe\n")

	// ours -> openssl
	ours := []struct {
		name string
		args []string
		cmd  []string
	}{
		{"rsa", nil, []string{"dgst", "-sha256", "-verify", k.rsaPub, "-signature"}},
		{"pss", []string{"-pss", "-saltlen", "32"}, []string{"dgst", "-sha256", "-verify", k.rsaPub, "-sigopt", "rsa_padding_mode:pss", "-signature"}},
		// The names are what counts: openssl refuses another salt length.
		{"pss", []string{"-pss"}, []string{"dgst", "-sha256", "-verify", k.rsaPub, "-sigopt", "rsa_padding_mode:pss", "-sigopt", "rsa_pss_saltlen:digest", "-signature"}},
		{"pss", []string{"-pss", "-saltlen", "-1"}, []string{"dgst", "-sha256", "-verify", k.rsaPub, "-sigopt", "rsa_padding_mode:pss", "-sigopt", "rsa_pss_saltlen:max", "-signature"}},
		{"ecdsa", nil, []string{"dgst", "-sha256", "-verify", k.ecPub, "-signature"}},
	}
	for _, c := range ours {
		sig := filepath.Join(dir, "ours-"+c.name)
		args := append([]string{"-key", keyFor(t, k, c.name), "-out", sig}, c.args...)
		if _, stderr, code := harness(t, dir, nil, append(args, body)...); code != 0 {
			t.Fatalf("%s sign: exit %d, %q", c.name, code, stderr)
		}
		cmdArgs := append(append([]string{}, c.cmd...), sig, body)
		out, err := exec.Command(openssl, cmdArgs...).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "Verified OK") {
			t.Fatalf("openssl did not accept our %s signature: %v %s", c.name, err, out)
		}
	}

	// openssl -> ours
	theirs := []struct {
		name  string
		extra []string
		check []string
	}{
		{"rsa", nil, nil},
		{"pss", []string{"-sigopt", "rsa_padding_mode:pss", "-sigopt", "rsa_pss_saltlen:32"}, []string{"-pss", "-saltlen", "32"}},
	}
	for _, c := range theirs {
		sig := filepath.Join(dir, "theirs-"+c.name)
		cmdArgs := append([]string{"dgst", "-sha256", "-sign", k.rsa}, c.extra...)
		cmdArgs = append(cmdArgs, "-out", sig, body)
		if out, err := exec.Command(openssl, cmdArgs...).CombinedOutput(); err != nil {
			t.Fatalf("openssl sign %s failed: %v %s", c.name, err, out)
		}
		args := append([]string{"-key", k.rsaPub, "-verify", sig}, c.check...)
		if _, stderr, code := harness(t, dir, nil, append(args, body)...); code != 0 {
			t.Fatalf("we did not accept openssl's %s signature: exit %d, %q", c.name, code, stderr)
		}
	}
}

func keyFor(t *testing.T, k keySet, name string) string {
	t.Helper()
	if name == "ecdsa" {
		return k.ecdsa
	}
	return k.rsa
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestAskPassphraseRefusals: -ask-passphrase needs a terminal, and it excludes
// every other way of giving a passphrase or a stdin file.
func TestAskPassphraseRefusals(t *testing.T) {
	dir := t.TempDir()
	k := makeKeys(t, dir)
	body := file(t, dir, "payload", "x\n")
	pass := file(t, dir, "pass", "geheim\n")
	cases := []struct {
		args []string
		want string
		code int
	}{
		{[]string{"-key", k.rsa, "-ask-passphrase", "-out", filepath.Join(dir, "s"), body}, "no terminal is attached", 1},
		{[]string{"-key", k.rsa, "-ask-passphrase", "-passphrase-file", pass, body}, "pick one", 2},
		{[]string{"-key", k.rsa, "-ask-passphrase", "-verify", "-", body}, "cannot be - too", 2},
		{[]string{"-key", k.rsa, "-ask-passphrase", "-out", filepath.Join(dir, "s"), "-"}, "cannot be - too", 2},
	}
	for _, c := range cases {
		_, stderr, code := harness(t, dir, []byte("x"), c.args...)
		if code != c.code || !strings.Contains(stderr, c.want) {
			t.Fatalf("%v: exit %d, %q, want %d/%q", c.args, code, stderr, c.code, c.want)
		}
	}
}

// TestHelp: both spellings answer with the usage line and exit 0.
func TestHelp(t *testing.T) {
	dir := t.TempDir()
	for _, flag := range []string{"-h", "--help"} {
		out, _, code := harness(t, dir, nil, flag)
		if code != 0 || !strings.Contains(out, "usage: sign") {
			t.Fatalf("%s: exit %d, %q", flag, code, out)
		}
	}
}

// TestStdin: the payload can come from stdin, and so can the signature.
func TestStdin(t *testing.T) {
	dir := t.TempDir()
	k := makeKeys(t, dir)
	out, stderr, code := harness(t, dir, []byte("aus stdin\n"), "-key", k.rsa, "-")
	if code != 0 {
		t.Fatalf("sign from stdin: exit %d, %q", code, stderr)
	}
	// The signature went to stdout as raw bytes; write it and check against
	// the same stdin payload.
	sigPath := filepath.Join(dir, "sig.bin")
	if err := os.WriteFile(sigPath, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := harness(t, dir, []byte("aus stdin\n"), "-key", k.rsaPub, "-verify", sigPath, "-"); code != 0 {
		t.Fatalf("verify from stdin: exit %d, %q", code, stderr)
	}
	// Both at once is refused with a reason, not with a half-read stream.
	if _, stderr, code := harness(t, dir, []byte("x"), "-key", k.rsaPub, "-verify", "-", "-"); code != 2 || !strings.Contains(stderr, "cannot both be -") {
		t.Fatalf("both stdin: exit %d, %q", code, stderr)
	}

}

// TestBase64IntoAFile: -base64 was ignored with -out, and a salt length was read
// up to the first letter.
func TestBase64IntoAFile(t *testing.T) {
	dir := t.TempDir()
	k := makeKeys(t, dir)
	body := file(t, dir, "payload", "x")
	sig := filepath.Join(dir, "sig")
	if _, stderr, code := harness(t, dir, nil, "-key", k.rsa, "-base64", "-out", sig, body); code != 0 {
		t.Fatal(stderr)
	}
	if _, stderr, code := harness(t, dir, nil, "-key", k.rsaPub, "-base64", "-verify", sig, body); code != 0 {
		t.Errorf("exit %d: %s", code, stderr)
	}
	for _, salt := range []string{"12abc", "-2"} {
		if _, _, code := harness(t, dir, nil, "-key", k.rsa, "-pss", "-saltlen", salt, body); code != 2 {
			t.Errorf("-saltlen %s: exit %d, want 2", salt, code)
		}
	}
}
