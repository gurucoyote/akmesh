package apkcore

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

// TestSignatureCoversTheFiles: the package signature covers the control segment
// only. "apk add ./x.apk" called a package trusted whose files had been swapped
// or that carried a second, unsigned control segment with its own scripts.
func TestSignatureCoversTheFiles(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keys := []*Key{{Name: "k.rsa.pub", Pub: &priv.PublicKey}}
	control := func(data []byte) []byte {
		return tarGz(t, 0o644, map[string]string{".PKGINFO": fmt.Sprintf(
			"pkgname = x\npkgver = 1-r0\ndatahash = %x\n", sha256.Sum256(data))})
	}
	good, evil := tarGz(t, 0o755, map[string]string{"bin/x": "good"}), tarGz(t, 0o755, map[string]string{"bin/x": "evil"})
	ctl := control(good)
	sum := sha1.Sum(ctl)
	raw, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA1, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := tarGz(t, 0o644, map[string]string{".SIGN.RSA.k.rsa.pub": string(raw)})
	join := func(parts ...[]byte) []byte {
		var out []byte
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	if _, trusted, err := ParsePackageFile(join(sig, ctl, good), "x.apk", keys); err != nil || !trusted {
		t.Fatalf("good package: trusted=%v err=%v", trusted, err)
	}
	if _, _, err := ParsePackageFile(join(sig, ctl, evil), "x.apk", keys); err == nil || !strings.Contains(err.Error(), "data mismatch") {
		t.Fatalf("swapped files accepted: %v", err)
	}
	if _, _, err := ParsePackageFile(join(sig, control(evil), ctl, good), "x.apk", keys); err == nil {
		t.Fatal("a second control segment was accepted")
	}
}
