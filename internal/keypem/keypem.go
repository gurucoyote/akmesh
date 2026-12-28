// Package keypem reads and writes PEM private keys the standard library leaves
// out: PKCS#8 encrypted with PBES2 (RFC 8018), and keys under id-RSASSA-PSS,
// which OpenSSL 3 writes by default for RSA keys that are meant for PSS.
//
// It exists because four places in akmesh open a key file - mkcert for its CA,
// httpd for its TLS key, apkbuild for its signing key, keycrypt for the user -
// and all of them used to stop at exactly these two kinds. The code is the same
// PBES2 implementation that runs in kuhl (internal/nodejs/pbes2.go), which is
// proven against OpenSSL and node in both directions; there is no third-party
// code and nothing is added to go.mod.
package keypem

import (
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// The two ways opening a key can fail for a reason the caller should tell
// apart: one needs a passphrase, the other got the wrong one.
var (
	ErrPassphraseRequired = errors.New("the key is encrypted and no passphrase was given")
	ErrBadPassphrase      = errors.New("the passphrase does not open this key")
)

// ParsePrivateKey reads the first private key a PEM file holds. It takes
// PKCS#8 (plain or PBES2-encrypted), PKCS#1, SEC1 and RSA-PSS keys.
func ParsePrivateKey(data []byte, passphrase string) (crypto.Signer, error) {
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return nil, errors.New("no PEM private key found")
		}
		switch block.Type {
		case "PRIVATE KEY", "ENCRYPTED PRIVATE KEY", "RSA PRIVATE KEY", "EC PRIVATE KEY":
			return parseDER(block, passphrase)
		}
		// Certificates and other blocks may come first in the same file.
	}
}

// ParsePrivateKeyBlock parses one decoded PEM block, for callers that already
// walked the file themselves.
func ParsePrivateKeyBlock(block *pem.Block, passphrase string) (crypto.Signer, error) {
	return parseDER(block, passphrase)
}

func parseDER(block *pem.Block, passphrase string) (crypto.Signer, error) {
	der := block.Bytes
	if block.Type == "ENCRYPTED PRIVATE KEY" {
		if passphrase == "" {
			return nil, ErrPassphraseRequired
		}
		plain, err := decryptPKCS8(der, []byte(passphrase))
		if err != nil {
			return nil, err
		}
		der = plain
	}
	return signerFromDER(der)
}

// signerFromDER parses one unencrypted key in DER form, in the order a reader
// should try: PKCS#8 first (it holds the type in its algorithm), then the
// two type-specific wrappers, then RSASSA-PSS, whose OID
// x509.ParsePKCS8PrivateKey does not know.
func signerFromDER(der []byte) (crypto.Signer, error) {
	if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		return signerOf(k)
	}
	if k, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return k, nil
	}
	if k, err := x509.ParseECPrivateKey(der); err == nil {
		return k, nil
	}
	if k, err := parsePSSPrivate(der); err == nil {
		return k, nil
	}
	return nil, errors.New("unreadable private key")
}

func signerOf(k any) (crypto.Signer, error) {
	s, ok := k.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("this key type (%T) cannot sign", k)
	}
	return s, nil
}

// ParsePublicKey reads the first public key a PEM file holds: SPKI, RSA-PKCS#1
// or an RSASSA-PSS SPKI.
func ParsePublicKey(data []byte) (crypto.PublicKey, error) {
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return nil, errors.New("no PEM public key found")
		}
		switch block.Type {
		case "PUBLIC KEY":
			if k, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
				return k, nil
			}
			if k, err := parsePSSPublic(block.Bytes); err == nil {
				return k, nil
			}
		case "RSA PUBLIC KEY":
			if k, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
				return k, nil
			}
		}
	}
}

// ReadPassphraseFile reads a passphrase from the first line of a file: the one
// way a command can take a secret without it showing up in ps or a shell
// history. An empty file is a mistake, not an empty passphrase.
func ReadPassphraseFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(data), "\n")
	// Only the line end: blanks belong to the passphrase, for openssl too.
	line = strings.TrimSuffix(line, "\r")
	if line == "" {
		return "", fmt.Errorf("%s: the passphrase file is empty", path)
	}
	return line, nil
}

// ErrNotATerminal says a passphrase was to be typed but nobody is typing.
var ErrNotATerminal = errors.New("no terminal is attached, so a typed passphrase would wait forever; use -passphrase-file")

// ReadPassphraseTerminal reads a passphrase a person types. It insists on a real
// terminal: without one a prompt would hang whatever called us, which is exactly
// the failure a harness cannot report. The prompt goes to stderr so stdout stays
// clean, and the terminal echo is off, because an echoed secret is a secret read
// aloud by a screenreader and left in the scrollback.
func ReadPassphraseTerminal(stdin *os.File, stderr io.Writer, prompt string) (string, error) {
	if stdin == nil {
		return "", ErrNotATerminal
	}
	st, err := stdin.Stat()
	if err != nil {
		return "", err
	}
	if st.Mode()&os.ModeCharDevice == 0 {
		return "", ErrNotATerminal
	}
	fmt.Fprint(stderr, prompt)
	line, err := term.ReadPassword(int(stdin.Fd()))
	fmt.Fprintln(stderr)
	if err != nil {
		return "", err
	}
	pass := string(line)
	if pass == "" {
		return "", errors.New("empty passphrase")
	}
	return pass, nil
}

// CipherNames lists what EncodePrivateKey accepts, default first.
func CipherNames() []string {
	names := make([]string, len(pbeCiphers))
	for i, c := range pbeCiphers {
		names[i] = c.name
	}
	return names
}

// EncodePrivateKey returns the key as PKCS#8 DER. With an empty cipher the key
// is plain; with a cipher and a passphrase it is wrapped in PBES2 with the
// parameters OpenSSL 3 and node write: PBKDF2-HMAC-SHA-256, 2048 rounds, a
// 16-byte salt.
func EncodePrivateKey(key crypto.Signer, cipherName, passphrase string) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return sealDER(der, cipherName, passphrase)
}

func sealDER(der []byte, cipherName, passphrase string) ([]byte, error) {
	if cipherName == "" {
		if passphrase != "" {
			return nil, errors.New("a passphrase needs a cipher (aes-256-cbc and friends)")
		}
		return der, nil
	}
	if passphrase == "" {
		return nil, errors.New("this cipher needs a passphrase")
	}
	return encryptPKCS8(der, cipherName, passphrase)
}

// EncodePrivatePEM is EncodePrivateKey plus the PEM envelope, so a caller can
// write the file without knowing the block name.
func EncodePrivatePEM(key crypto.Signer, cipherName, passphrase string) ([]byte, error) {
	der, err := EncodePrivateKey(key, cipherName, passphrase)
	if err != nil {
		return nil, err
	}
	return privatePEM(der, cipherName), nil
}

// Rewrap opens the first private key of a PEM file and writes it with another
// protection. Unlike parsing and encoding it keeps the type of an RSA-PSS key,
// which would come back as a plain RSA key without its restriction.
func Rewrap(data []byte, passphrase, cipherName, newPassphrase string) ([]byte, error) {
	var block *pem.Block
	for {
		if block, data = pem.Decode(data); block == nil {
			return nil, errors.New("no PEM private key found")
		}
		if strings.HasSuffix(block.Type, "PRIVATE KEY") {
			break
		}
	}
	key, err := parseDER(block, passphrase)
	if err != nil {
		return nil, err
	}
	der := block.Bytes
	if block.Type == "ENCRYPTED PRIVATE KEY" {
		if der, err = decryptPKCS8(der, []byte(passphrase)); err != nil {
			return nil, err
		}
	}
	if _, err := parsePSSPrivate(der); err != nil {
		if der, err = x509.MarshalPKCS8PrivateKey(key); err != nil {
			return nil, err
		}
	}
	if der, err = sealDER(der, cipherName, newPassphrase); err != nil {
		return nil, err
	}
	return privatePEM(der, cipherName), nil
}

func privatePEM(der []byte, cipherName string) []byte {
	blockType := "PRIVATE KEY"
	if cipherName != "" {
		blockType = "ENCRYPTED PRIVATE KEY"
	}
	return pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
}
