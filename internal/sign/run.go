package sign

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/gurucoyote/akmesh/internal/keypem"
)

type options struct {
	key      string
	verify   string
	hash     string
	salt     int
	out      string
	inPass   string
	pss      bool
	p1363    bool
	base64   bool
	file     string
	seenSalt bool
	hashSet  bool
	ask      bool
}

func usageText() string {
	return `usage: sign -key KEY [option]... FILE
       sign -key KEY -verify SIG [option]... FILE

Make a signature over FILE, or check one.

  -key FILE            the private key to sign with; for -verify a public key
                       or a certificate (a private key works too)
  -verify SIG          check SIG instead of signing
  -hash NAME           sha256 (default), sha384, sha512; Ed25519 hashes itself
                       and refuses this flag
  -pss                 RSA-PSS instead of PKCS#1 v1.5
  -saltlen N           PSS salt: 0 is the digest length (default), -1 uses as
                       much as fits, any other number is taken literally;
                       -verify without it accepts every length
  -p1363               ECDSA as raw r||s instead of the DER SEQUENCE
  -passphrase-file F   passphrase for a sealed key, read from a file
  -ask-passphrase      type the passphrase instead; needs a real terminal and
                       reads it without echo
  -out FILE            write the signature there instead of stdout
  -base64              print or read the signature as base64 text
  -h, --help           this text

FILE may be - for stdin, and -verify - reads the signature from stdin; both at
once is refused, because one stream cannot be two things. Verify exits 0 only
when the signature fits; anything else prints the reason and exits 1. There is
no mode that passes without a key.
`
}

func Run(args []string, stdin, stdout, stderr *os.File) int {
	o := options{hash: "sha256"}
	value := func(i *int, a string) (string, bool) {
		if j := strings.IndexByte(a, '='); j > 0 {
			return a[j+1:], true
		}
		if *i+1 >= len(args) {
			fmt.Fprintf(stderr, "sign: option '%s' requires an argument\n", a)
			return "", false
		}
		*i++
		return args[*i], true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name := a
		if j := strings.IndexByte(a, '='); j > 0 {
			name = a[:j]
		}
		switch name {
		case "-h", "--help", "-help":
			fmt.Fprint(stdout, usageText())
			return 0
		case "-key", "--key":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			o.key = v
		case "-verify", "--verify":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			o.verify = v
		case "-hash", "--hash":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			o.hash, o.hashSet = v, true
		case "-saltlen", "--saltlen":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < -1 {
				fmt.Fprintf(stderr, "sign: -saltlen wants a number, got '%s'\n", v)
				return 2
			}
			o.salt, o.seenSalt = n, true
		case "-passphrase-file", "--passphrase-file":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			pass, err := keypem.ReadPassphraseFile(v)
			if err != nil {
				fmt.Fprintf(stderr, "sign: %v\n", err)
				return 1
			}
			o.inPass = pass
		case "-out", "--out", "-o":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			o.out = v
		case "-ask-passphrase", "--ask-passphrase":
			o.ask = true
		case "-pss", "--pss":
			o.pss = true
		case "-p1363", "--p1363":
			o.p1363 = true
		case "-base64", "--base64":
			o.base64 = true
		default:
			if strings.HasPrefix(a, "-") && a != "-" {
				fmt.Fprintf(stderr, "sign: unrecognized option '%s'\n", a)
				fmt.Fprintln(stderr, "The options are -key -verify -hash -pss -saltlen -p1363 -passphrase-file -out -base64; try 'sign --help'.")
				return 2
			}
			if o.file != "" {
				fmt.Fprintf(stderr, "sign: extra operand '%s' (one file at a time)\n", a)
				return 2
			}
			o.file = a
		}
	}
	if o.key == "" {
		fmt.Fprintln(stderr, "sign: -key is required: a signature is never checked without one")
		fmt.Fprintln(stderr, "Try 'sign --help' for more information.")
		return 2
	}
	if o.file == "" {
		fmt.Fprintln(stderr, "sign: missing file to sign")
		fmt.Fprintln(stderr, "Try 'sign --help' for more information.")
		return 2
	}
	if o.file == "-" && o.verify == "-" {
		fmt.Fprintln(stderr, "sign: FILE and -verify cannot both be - (one stdin, one thing to read)")
		return 2
	}
	if o.ask && o.inPass != "" {
		fmt.Fprintln(stderr, "sign: -ask-passphrase and -passphrase-file say where the passphrase comes from; pick one")
		return 2
	}
	if o.ask && (o.file == "-" || o.verify == "-") {
		fmt.Fprintln(stderr, "sign: -ask-passphrase reads the passphrase from stdin, so FILE and -verify cannot be - too")
		return 2
	}
	if o.seenSalt && !o.pss {
		fmt.Fprintln(stderr, "sign: -saltlen only means something with -pss")
		return 2
	}
	if err := run(o, stdin, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	return 0
}

func run(o options, stdin, stdout, stderr *os.File) error {
	if o.ask {
		pass, err := keypem.ReadPassphraseTerminal(stdin, stderr, "passphrase for "+o.key+": ")
		if err != nil {
			return err
		}
		o.inPass = pass
	}
	data, err := readOrStdin(o.file, stdin)
	if err != nil {
		return err
	}
	keyData, err := os.ReadFile(o.key)
	if err != nil {
		return err
	}

	if o.verify != "" {
		key, err := checkKey(keyData, o)
		if err != nil {
			return err
		}
		p, err := parmsFor(key, o)
		if err != nil {
			return err
		}
		var sig []byte
		if o.verify == "-" {
			sig, err = readOrStdin("-", stdin)
		} else {
			sig, err = os.ReadFile(o.verify)
		}
		if err != nil {
			return err
		}
		if o.base64 {
			sig, err = base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
			if err != nil {
				return fmt.Errorf("%s is not base64: %v", o.verify, err)
			}
		}
		if err := checking(key, p, data, sig); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "signature is good (%s, %s)\n", keypem.Describe(key), describeParms(p))
		return nil
	}

	key, err := loadPrivate(keyData, o.inPass)
	if err != nil {
		return fmt.Errorf("%s: %v", o.key, err)
	}
	p, err := parmsFor(key.Public(), o)
	if err != nil {
		return err
	}
	sig, err := signing(key, p, data)
	if err != nil {
		return err
	}
	if o.base64 {
		sig = []byte(base64.StdEncoding.EncodeToString(sig) + "\n")
	}
	return write(o.out, sig, stdout)
}

// checkKey is the verification side: a public key, a certificate, or a private
// key whose public half is taken. A sealed private key is opened only when a
// passphrase was given.
func checkKey(data []byte, o options) (crypto.PublicKey, error) {
	if pub, err := loadPublic(data); err == nil {
		return pub, nil
	}
	priv, perr := loadPrivate(data, o.inPass)
	if perr != nil {
		return nil, fmt.Errorf("%s is neither a public key, a certificate nor an openable private key: %v", o.key, perr)
	}
	return priv.Public(), nil
}

// parmsFor turns the flags into the signature parameters the key type allows.
// Ed25519 hashes inside and refuses an explicit -hash, because taking a digest
// first and signing that would be a different, unverifiable thing.
func parmsFor(key any, o options) (parms, error) {
	p := parms{pss: o.pss, saltLen: o.salt, p1363: o.p1363}
	// crypto/rsa numbers them the other way round: its 0 is "as much as fits",
	// and "any length" when it verifies.
	switch {
	case o.salt == -1 || o.verify != "" && !o.seenSalt:
		p.saltLen = rsa.PSSSaltLengthAuto
	case o.salt == 0:
		p.saltLen = rsa.PSSSaltLengthEqualsHash
	}
	if isEd25519(key) {
		if o.hashSet {
			return p, fmt.Errorf("ed25519 hashes the file itself; -hash does not apply")
		}
		if o.pss || o.p1363 || o.seenSalt {
			return p, fmt.Errorf("-pss, -saltlen and -p1363 belong to RSA and ECDSA; ed25519 needs none of them")
		}
		return p, nil
	}
	h, err := hashByName(o.hash)
	if err != nil {
		return p, err
	}
	p.hash = h
	if o.p1363 {
		if _, ok := key.(*ecdsa.PublicKey); !ok {
			return p, fmt.Errorf("-p1363 is the ECDSA spelling; this is %s", keypem.Describe(key))
		}
	}
	if o.pss {
		if _, ok := key.(*rsa.PublicKey); !ok {
			return p, fmt.Errorf("-pss is the RSA-PSS spelling; this is %s", keypem.Describe(key))
		}
	}
	return p, nil
}

func isEd25519(key any) bool {
	switch key.(type) {
	case ed25519.PublicKey, ed25519.PrivateKey:
		return true
	}
	return false
}

func describeParms(p parms) string {
	switch {
	case p.pss:
		salt := "salt = digest length"
		if p.saltLen == rsa.PSSSaltLengthAuto {
			salt = "salt of any length"
		} else if p.saltLen > 0 {
			salt = fmt.Sprintf("salt = %d bytes", p.saltLen)
		}
		return "rsa-pss, " + hashLabel(p.hash) + ", " + salt
	case p.p1363:
		return hashLabel(p.hash) + ", ecdsa r||s"
	}
	return hashLabel(p.hash)
}

func hashLabel(h crypto.Hash) string {
	switch h {
	case crypto.SHA256:
		return "sha256"
	case crypto.SHA384:
		return "sha384"
	case crypto.SHA512:
		return "sha512"
	}
	return "ed25519"
}

func readOrStdin(path string, stdin *os.File) ([]byte, error) {
	if path == "-" {
		if stdin == nil {
			return nil, errors.New("no stdin")
		}
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

func write(path string, data []byte, stdout *os.File) error {
	if path == "" || path == "-" {
		_, err := stdout.Write(data)
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
