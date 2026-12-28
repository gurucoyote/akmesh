// Package keycrypt opens, seals and describes a private key file.
//
// It is the fourth of the key tools, next to mkcert, certinfo and verify, and it
// exists because a key that is sealed with a passphrase is normal outside a test
// CA: a CA key, a TLS key or an apk signing key comes as PBES2 and has to be
// readable, changeable and checkable without a library round trip. The reader
// and writer are internal/keypem, the same ones mkcert uses.
//
// It never prompts: a passphrase comes from a file (-passphrase-file,
// -new-passphrase-file), because a command that waits for a terminal hangs every
// harness that calls it.
package keycrypt

import (
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gurucoyote/akmesh/internal/keypem"
)

type options struct {
	file      string
	out       string
	inPass    string
	newPass   string
	cipher    string
	report    bool
	decrypt   bool
	encrypt   bool
	help      bool
	seenModes int
	ask       bool
	askNew    bool
}

func usageText() string {
	return `usage: keycrypt [option]... FILE

Read, seal or open a private key file (PEM: PKCS#8, PKCS#1, SEC1, RSA-PSS).

  -info                            say what the key is (the default)
  -decrypt                         write the unsealed key
  -encrypt                         seal the key with -new-passphrase-file
  -passphrase-file FILE            passphrase that opens the key as it is
  -ask-passphrase                  type it instead; needs a terminal, no echo
  -ask-new-passphrase              type the new one with -encrypt
  -new-passphrase-file FILE        passphrase to seal it with
  -cipher NAME                     with -encrypt: aes-256-cbc (default),
                                   aes-128-cbc, aes-192-cbc, des-ede3-cbc
  -out FILE                        write there instead of stdout (0600)
  -h, --help                       this text

FILE may be - for stdin. A passphrase on the command line is visible in ps,
which is why it is read from a file and nowhere else.
`
}

func Run(args []string, stdin, stdout, stderr *os.File) int {
	o := options{report: true}
	value := func(i *int, a string) (string, bool) {
		if j := strings.IndexByte(a, '='); j > 0 {
			return a[j+1:], true
		}
		if *i+1 >= len(args) {
			fmt.Fprintf(stderr, "keycrypt: option '%s' requires an argument\n", a)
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
		case "-ask-passphrase", "--ask-passphrase":
			o.ask = true
		case "-ask-new-passphrase", "--ask-new-passphrase":
			o.askNew = true
		case "-info", "--info":
			o.seenModes += 1
		case "-decrypt", "--decrypt":
			o.decrypt, o.report = true, false
			o.seenModes += 1
		case "-encrypt", "--encrypt":
			o.encrypt, o.report = true, false
			o.seenModes += 1
		case "-passphrase-file", "--passphrase-file":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			pass, err := keypem.ReadPassphraseFile(v)
			if err != nil {
				fmt.Fprintf(stderr, "keycrypt: %v\n", err)
				return 1
			}
			o.inPass = pass
		case "-new-passphrase-file", "--new-passphrase-file":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			pass, err := keypem.ReadPassphraseFile(v)
			if err != nil {
				fmt.Fprintf(stderr, "keycrypt: %v\n", err)
				return 1
			}
			o.newPass = pass
		case "-cipher", "--cipher":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			known := false
			for _, c := range keypem.CipherNames() {
				if c == v {
					known = true
				}
			}
			if !known {
				fmt.Fprintf(stderr, "keycrypt: -cipher must be one of %s, got '%s'\n", strings.Join(keypem.CipherNames(), ", "), v)
				return 2
			}
			o.cipher = v
		case "-out", "--out", "-o":
			v, ok := value(&i, a)
			if !ok {
				return 2
			}
			o.out = v
		default:
			if strings.HasPrefix(a, "-") && a != "-" {
				fmt.Fprintf(stderr, "keycrypt: unrecognized option '%s'\n", a)
				fmt.Fprintln(stderr, "The options are -info -decrypt -encrypt -passphrase-file -new-passphrase-file -cipher -out; try 'keycrypt --help'.")
				return 2
			}
			if o.file != "" {
				fmt.Fprintf(stderr, "keycrypt: extra operand '%s' (one key file at a time)\n", a)
				return 2
			}
			o.file = a
		}
	}
	if o.seenModes > 1 {
		fmt.Fprintln(stderr, "keycrypt: -info, -decrypt and -encrypt exclude each other")
		return 2
	}
	if o.file == "" {
		fmt.Fprintln(stderr, "keycrypt: missing key file")
		fmt.Fprintln(stderr, "Try 'keycrypt --help' for more information.")
		return 2
	}
	if o.ask && o.inPass != "" {
		fmt.Fprintln(stderr, "keycrypt: -ask-passphrase and -passphrase-file say where the passphrase comes from; pick one")
		return 2
	}
	if o.askNew && o.newPass != "" {
		fmt.Fprintln(stderr, "keycrypt: -ask-new-passphrase and -new-passphrase-file say where the passphrase comes from; pick one")
		return 2
	}
	if o.askNew && !o.encrypt {
		fmt.Fprintln(stderr, "keycrypt: -ask-new-passphrase only means something with -encrypt")
		return 2
	}
	if (o.ask || o.askNew) && o.file == "-" {
		fmt.Fprintln(stderr, "keycrypt: -ask-passphrase reads stdin, so FILE cannot be - too")
		return 2
	}
	if err := run(o, stdin, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "keycrypt: %v\n", err)
		return 1
	}
	return 0
}

func run(o options, stdin, stdout, stderr *os.File) error {
	if o.ask {
		pass, err := keypem.ReadPassphraseTerminal(stdin, stderr, "passphrase for "+o.file+": ")
		if err != nil {
			return err
		}
		o.inPass = pass
	}
	if o.askNew {
		pass, err := keypem.ReadPassphraseTerminal(stdin, stderr, "new passphrase: ")
		if err != nil {
			return err
		}
		o.newPass = pass
	}
	data, err := readFile(o.file, stdin)
	if err != nil {
		return err
	}
	sealed := isSealed(data)
	if o.encrypt && sealed && o.inPass == "" {
		// Re-sealing is allowed on purpose (that is how a passphrase is
		// changed), but it needs the old one first.
		return fmt.Errorf("%s is sealed: give -passphrase-file to open it before sealing it again", o.file)
	}
	if o.report && sealed && o.inPass == "" {
		// The type is inside the envelope; without opening it the honest
		// answer is "sealed", not a guessed key type.
		fmt.Fprintf(stdout, "%s: sealed with a passphrase\n", o.file)
		return nil
	}
	key, err := keypem.ParsePrivateKey(data, o.inPass)
	if err != nil {
		if errors.Is(err, keypem.ErrBadPassphrase) {
			return fmt.Errorf("%s: wrong passphrase", o.file)
		}
		return fmt.Errorf("%s: %v", o.file, err)
	}
	switch {
	case o.report:
		state := "plain"
		if sealed {
			state = "sealed"
		}
		line := fmt.Sprintf("%s: %s, %s\n", o.file, keypem.Describe(key), state)
		if rk, ok := key.(*rsa.PrivateKey); ok && rk.N.BitLen() < 2048 {
			line = strings.TrimSuffix(line, "\n") + " (short: under 2048 bits)\n"
		}
		fmt.Fprint(stdout, line)
		return nil
	case o.decrypt:
		if !sealed {
			return fmt.Errorf("%s is not sealed; there is nothing to open", o.file)
		}
		pemBytes, err := keypem.Rewrap(data, o.inPass, "", "")
		if err != nil {
			return err
		}
		return write(o.out, pemBytes, stdout)
	default: // encrypt
		if o.newPass == "" {
			return errors.New("-encrypt needs -new-passphrase-file")
		}
		cipher := o.cipher
		if cipher == "" {
			cipher = "aes-256-cbc"
		}
		pemBytes, err := keypem.Rewrap(data, o.inPass, cipher, o.newPass)
		if err != nil {
			return err
		}
		return write(o.out, pemBytes, stdout)
	}
}

// isSealed reports whether the first PEM block is an encrypted key. A file with
// a certificate in front still counts: the look runs over every block.
func isSealed(data []byte) bool {
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return false
		}
		if block.Type == "ENCRYPTED PRIVATE KEY" {
			return true
		}
		if strings.Contains(block.Type, "PRIVATE KEY") {
			return false
		}
	}
}

// readFile reads the key, with '-' meaning stdin, and keeps the size in check:
// a key file that is megabytes long is not a key.
func readFile(path string, stdin *os.File) ([]byte, error) {
	var data []byte
	var err error
	if path == "-" {
		if stdin == nil {
			return nil, errors.New("no stdin")
		}
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, fmt.Errorf("%s: larger than 1 MiB, not a key file", path)
	}
	return data, nil
}

func write(path string, data []byte, stdout *os.File) error {
	if path == "" || path == "-" {
		_, err := stdout.Write(data)
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
