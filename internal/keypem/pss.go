// RSASSA-PSS keys: same RSA material, wrapped in the OID id-RSASSA-PSS
// (1.2.840.113549.1.1.10), which OpenSSL 3 writes by default when a key is
// generated for PSS. crypto/x509 stops at that OID with
// "unknown public key algorithm", so the wrapper is unpacked here.

package keypem

import (
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"fmt"
)

var oidRSASSAPSS = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 10}

// parsePSSPrivate accepts a PKCS#8 PrivateKeyInfo whose algorithm is
// id-RSASSA-PSS and returns the RSA key inside. The returned key signs with
// PKCS#1 v1.5 or PSS alike; only the label in the file was different.
func parsePSSPrivate(der []byte) (*rsa.PrivateKey, error) {
	var pki struct {
		Version   int
		Algorithm struct {
			OID    asn1.ObjectIdentifier
			Params asn1.RawValue `asn1:"optional"`
		}
		PrivateKey []byte
	}
	if _, err := asn1.Unmarshal(der, &pki); err != nil {
		return nil, err
	}
	if !pki.Algorithm.OID.Equal(oidRSASSAPSS) {
		return nil, x509.ErrUnsupportedAlgorithm
	}
	return x509.ParsePKCS1PrivateKey(pki.PrivateKey)
}

// parsePSSPublic accepts an SPKI whose algorithm is id-RSASSA-PSS.
func parsePSSPublic(der []byte) (*rsa.PublicKey, error) {
	var spki struct {
		Algorithm struct {
			OID    asn1.ObjectIdentifier
			Params asn1.RawValue `asn1:"optional"`
		}
		PublicKey asn1.BitString
	}
	if _, err := asn1.Unmarshal(der, &spki); err != nil {
		return nil, err
	}
	if !spki.Algorithm.OID.Equal(oidRSASSAPSS) {
		return nil, x509.ErrUnsupportedAlgorithm
	}
	return x509.ParsePKCS1PublicKey(spki.PublicKey.Bytes)
}

// EncodePSSPrivate wraps an RSA key the way OpenSSL writes a PSS key, so a
// file that says PSS keeps saying PSS when it is written back. The PSS
// restrictions are left empty, which is also what OpenSSL's default does.
func EncodePSSPrivate(k *rsa.PrivateKey) ([]byte, error) {
	return asn1.Marshal(struct {
		Version   int
		Algorithm struct {
			OID    asn1.ObjectIdentifier
			Params asn1.RawValue `asn1:"optional"`
		}
		PrivateKey []byte
	}{
		Version: 0,
		Algorithm: struct {
			OID    asn1.ObjectIdentifier
			Params asn1.RawValue `asn1:"optional"`
		}{OID: oidRSASSAPSS},
		PrivateKey: x509.MarshalPKCS1PrivateKey(k),
	})
}

// Describe names what a key is in a form that fits one line: "rsa 3072",
// "ecdsa P-256", "ed25519", "x25519".
func Describe(key any) string {
	if signer, ok := key.(crypto.Signer); ok {
		key = signer.Public()
	}
	switch k := key.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("rsa %d", k.N.BitLen())
	case *ecdsa.PublicKey:
		return "ecdsa " + k.Curve.Params().Name
	case ed25519.PublicKey:
		return "ed25519"
	case *ecdh.PublicKey:
		switch k.Curve() {
		case ecdh.X25519():
			return "x25519"
		case ecdh.P384():
			return "ecdh P-384"
		case ecdh.P521():
			return "ecdh P-521"
		}
		return "ecdh"
	}
	return fmt.Sprintf("%T", key)
}
