// Package sign makes and checks a signature over a file.
//
// It is the fifth key tool, next to mkcert, keycrypt, certinfo and verify, and
// it closes the gap those four leave: verify checks a certificate chain, certinfo
// reads a certificate, keycrypt moves a key, but nothing could say "this
// signature belongs to this file and this key". That is the one thing a release
// or an API answer needs before it is trusted.
//
// The algorithms are the ones akmesh keys come in: RSA with PKCS#1 v1.5 or PSS
// (salt length as a choice, because node, OpenSSL and Go disagree on the
// default), ECDSA as DER or raw r||s (the two spellings a protocol uses), and
// Ed25519, which hashes on its own and therefore takes the data, not a digest.
//
// A signature never passes without a key. There is no "looks fine" mode.
package sign

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/gurucoyote/akmesh/internal/keypem"
)

// hashByName maps the flag value to the crypto.Hash and the name openssl uses.
func hashByName(name string) (crypto.Hash, error) {
	switch strings.ToLower(name) {
	case "sha256", "sha-256":
		return crypto.SHA256, nil
	case "sha384", "sha-384":
		return crypto.SHA384, nil
	case "sha512", "sha-512":
		return crypto.SHA512, nil
	}
	return 0, fmt.Errorf("unknown hash '%s': sha256, sha384 and sha512 are the ones akmesh signs with", name)
}

// parms is everything a signature needs besides the data.
type parms struct {
	hash    crypto.Hash
	pss     bool
	saltLen int
	p1363   bool
}

// Signing makes the signature. A nil error means the bytes are ready to write.
func signing(key crypto.Signer, p parms, data []byte) ([]byte, error) {
	switch k := key.(type) {
	case ed25519.PrivateKey:
		// ed25519 hashes internally; a hash flag here would be a lie.
		return k.Sign(rand.Reader, data, crypto.Hash(0))
	case *rsa.PrivateKey:
		digest, err := digestOf(p.hash, data)
		if err != nil {
			return nil, err
		}
		if p.pss {
			return rsa.SignPSS(rand.Reader, k, p.hash, digest, &rsa.PSSOptions{SaltLength: p.saltLen, Hash: p.hash})
		}
		return rsa.SignPKCS1v15(rand.Reader, k, p.hash, digest)
	case *ecdsa.PrivateKey:
		digest, err := digestOf(p.hash, data)
		if err != nil {
			return nil, err
		}
		if !p.p1363 {
			return ecdsa.SignASN1(rand.Reader, k, digest)
		}
		r, s, err := ecdsa.Sign(rand.Reader, k, digest)
		if err != nil {
			return nil, err
		}
		return rawECDSA(k.Curve.Params().BitSize, r, s), nil
	}
	return nil, fmt.Errorf("%s cannot sign", keypem.Describe(key))
}

// checking answers nil only when the signature fits the data and the key. The
// error says what was wrong, in the words a caller can print.
func checking(key crypto.PublicKey, p parms, data, sig []byte) error {
	switch k := key.(type) {
	case ed25519.PublicKey:
		if len(sig) != ed25519.SignatureSize {
			return fmt.Errorf("ed25519 signatures are %d bytes, this one is %d", ed25519.SignatureSize, len(sig))
		}
		if !ed25519.Verify(k, data, sig) {
			return errors.New("the signature does not belong to this key and this file")
		}
		return nil
	case *rsa.PublicKey:
		digest, err := digestOf(p.hash, data)
		if err != nil {
			return err
		}
		var verr error
		if p.pss {
			verr = rsa.VerifyPSS(k, p.hash, digest, sig, &rsa.PSSOptions{SaltLength: p.saltLen, Hash: p.hash})
		} else {
			verr = rsa.VerifyPKCS1v15(k, p.hash, digest, sig)
		}
		if verr != nil {
			// Go's text is "crypto/rsa: verification error"; say what it means.
			return fmt.Errorf("the signature does not belong to this key and this file (%v)", verr)
		}
		return nil
	case *ecdsa.PublicKey:
		digest, err := digestOf(p.hash, data)
		if err != nil {
			return err
		}
		if p.p1363 {
			size := (k.Curve.Params().BitSize + 7) / 8
			if len(sig) != 2*size {
				return fmt.Errorf("a raw ECDSA signature on %s is %d bytes, this one is %d", curveName(k), 2*size, len(sig))
			}
			r := new(big.Int).SetBytes(sig[:size])
			s := new(big.Int).SetBytes(sig[size:])
			if !ecdsa.Verify(k, digest, r, s) {
				return errors.New("the signature does not belong to this key and this file")
			}
			return nil
		}
		if !ecdsa.VerifyASN1(k, digest, sig) {
			return errors.New("the signature does not belong to this key and this file")
		}
		return nil
	}
	return fmt.Errorf("%s cannot check a signature", keypem.Describe(key))
}

func curveName(k *ecdsa.PublicKey) string {
	if k.Curve == nil || k.Curve.Params() == nil {
		return "curve"
	}
	return k.Curve.Params().Name
}

// rawECDSA spells the signature as the protocol's r||s, each as wide as the
// curve: P-256 gives 64 bytes, P-384 96, P-521 132.
func rawECDSA(bits int, r, s *big.Int) []byte {
	size := (bits + 7) / 8
	out := make([]byte, 2*size)
	r.FillBytes(out[:size])
	s.FillBytes(out[size:])
	return out
}

func digestOf(h crypto.Hash, data []byte) ([]byte, error) {
	if !h.Available() {
		return nil, fmt.Errorf("hash %v is not linked into this build", h)
	}
	hw := h.New()
	hw.Write(data)
	return hw.Sum(nil), nil
}

// loadPrivate reads a signing key: PEM PKCS#8/PKCS#1/SEC1/PSS, sealed or not.
func loadPrivate(data []byte, passphrase string) (crypto.Signer, error) {
	return keypem.ParsePrivateKey(data, passphrase)
}

// loadPublic accepts a public key or a certificate, because "does this
// signature belong to the certificate I was given" is the actual question.
func loadPublic(data []byte) (crypto.PublicKey, error) {
	pub, err := keypem.ParsePublicKey(data)
	if err == nil {
		return pub, nil
	}
	block, _ := pem.Decode(data)
	if block != nil && block.Type == "CERTIFICATE" {
		cert, cerr := x509.ParseCertificate(block.Bytes)
		if cerr == nil {
			return cert.PublicKey, nil
		}
	}
	return nil, err
}

// publicOf turns a private key into the public key the check needs, so a caller
// can sign and check with the same file while developing.
func publicOf(key any) crypto.PublicKey {
	if s, ok := key.(crypto.Signer); ok {
		return s.Public()
	}
	return key
}
