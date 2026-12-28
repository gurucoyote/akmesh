// Package mkcert issues test certificates: a leaf for the names you give, and on
// request a small CA of your own that signs it.
//
// It writes PEM, in the clear or - on request - sealed with a passphrase read
// from a file (PBES2, through internal/keypem); no PKCS#12, no hardware token.
// What it cannot do it refuses in plain words instead of failing somewhere in a
// library.
package mkcert

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gurucoyote/akmesh/internal/appname"
	"github.com/gurucoyote/akmesh/internal/keypem"
	"github.com/gurucoyote/akmesh/internal/winmode"
)

// caLife is how long a CA made here lasts: a test CA is not renewed every month,
// and a leaf that outlives it would be unusable.
const caLife = 10 * 365 * 24 * time.Hour

type options struct {
	hosts   []string
	days    int
	keyType string
	out     string
	ca      string
	// caDomains are the DNS suffixes a new CA may sign for. A CA with them can
	// vouch for nothing else, which is what makes a trusted local root safe to
	// keep on a machine (acmesh-816).
	caDomains []string
	// org is the organisation in the certificate subject: the issuer a reader
	// sees. mkcert -org sets it; the default is the build name plus " mkcert".
	// An existing CA keeps the issuer it was made with, because its subject is
	// part of what everyone already trusts.
	org string
	// keyPassphrase and caPassphrase seal the key that is written. They come
	// from a file because a passphrase on a command line is visible in ps.
	keyPassphrase string
	caPassphrase  string
	// cipher names the PBES2 cipher; empty means aes-256-cbc.
	cipher string
	// askKey and askCA read the passphrases from a terminal instead of a file.
	askKey bool
	askCA  bool
	// install puts the CA into the system trust store, uninstall takes it out.
	install   bool
	uninstall bool
}

func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	o := options{days: 365, keyType: "ecdsa"}
	for i := 0; i < len(args); i++ {
		a := args[i]
		value := func() (string, bool) {
			if j := strings.IndexByte(a, '='); j > 0 {
				return a[j+1:], true
			}
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "mkcert: option '%s' requires an argument\n", a)
				return "", false
			}
			i++
			return args[i], true
		}
		name := a
		if j := strings.IndexByte(a, '='); j > 0 {
			name = a[:j]
		}
		switch name {
		case "-host", "--host", "-H":
			v, ok := value()
			if !ok {
				return 1
			}
			for h := range strings.SplitSeq(v, ",") {
				if h = strings.TrimSpace(h); h != "" {
					o.hosts = append(o.hosts, h)
				}
			}
		case "-days", "--days":
			v, ok := value()
			if !ok {
				return 1
			}
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 || n > 3650 {
				fmt.Fprintf(stderr, "mkcert: -days needs a number between 1 and 3650, got '%s'\n", v)
				return 1
			}
			o.days = n
		case "-key-type", "--key-type", "-key":
			v, ok := value()
			if !ok {
				return 1
			}
			switch v {
			case "ecdsa", "rsa", "ed25519":
				o.keyType = v
			default:
				fmt.Fprintf(stderr, "mkcert: -key-type must be ecdsa, rsa or ed25519, got '%s'\n", v)
				return 1
			}
		case "-out", "--out", "-o":
			v, ok := value()
			if !ok {
				return 1
			}
			o.out = v
		case "-ca", "--ca":
			v, ok := value()
			if !ok {
				return 1
			}
			o.ca = v
		case "-org", "--org":
			v, ok := value()
			if !ok {
				return 1
			}
			if v = strings.TrimSpace(v); v == "" {
				fmt.Fprintln(stderr, "mkcert: -org needs a name, for example 'Test GmbH'")
				return 1
			}
			o.org = v
		case "-install", "--install":
			o.install = true
		case "-uninstall", "--uninstall":
			o.uninstall = true
		case "-ca-domains", "--ca-domains":
			v, ok := value()
			if !ok {
				return 1
			}
			for d := range strings.SplitSeq(v, ",") {
				if d = strings.TrimSpace(d); d != "" {
					if !strings.HasPrefix(d, ".") {
						// Handing out "local" would also allow "notlocal"; the
						// dot is what makes it a suffix, so say it instead of
						// quietly adding one.
						fmt.Fprintf(stderr, "mkcert: -ca-domains needs a suffix with a leading dot, got '%s'\n", d)
						return 1
					}
					o.caDomains = append(o.caDomains, d)
				}
			}
			if len(o.caDomains) == 0 {
				fmt.Fprintln(stderr, "mkcert: -ca-domains needs at least one suffix, for example .local")
				return 1
			}
		case "-key-passphrase-file", "--key-passphrase-file", "-ca-passphrase-file", "--ca-passphrase-file":
			v, ok := value()
			if !ok {
				return 1
			}
			pass, err := keypem.ReadPassphraseFile(v)
			if err != nil {
				fmt.Fprintf(stderr, "mkcert: %v\n", err)
				return 1
			}
			if name == "-ca-passphrase-file" || name == "--ca-passphrase-file" {
				o.caPassphrase = pass
			} else {
				o.keyPassphrase = pass
			}
		case "-ask-key-passphrase", "--ask-key-passphrase":
			o.askKey = true
		case "-ask-ca-passphrase", "--ask-ca-passphrase":
			o.askCA = true
		case "-key-cipher", "--key-cipher":
			v, ok := value()
			if !ok {
				return 1
			}
			known := false
			for _, c := range keypem.CipherNames() {
				if c == v {
					known = true
				}
			}
			if !known {
				fmt.Fprintf(stderr, "mkcert: -key-cipher must be one of %s, got '%s'\n", strings.Join(keypem.CipherNames(), ", "), v)
				return 1
			}
			o.cipher = v
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "mkcert: unrecognized option '%s'\n", a)
				fmt.Fprintln(stderr, "Try 'mkcert --help' for more information.")
				return 1
			}
			fmt.Fprintf(stderr, "mkcert: unexpected operand '%s'\n", a)
			return 1
		}
	}
	if o.askKey && o.keyPassphrase != "" {
		fmt.Fprintln(stderr, "mkcert: -ask-key-passphrase and -key-passphrase-file say where the passphrase comes from; pick one")
		return 1
	}
	if o.askCA && o.caPassphrase != "" {
		fmt.Fprintln(stderr, "mkcert: -ask-ca-passphrase and -ca-passphrase-file say where the passphrase comes from; pick one")
		return 1
	}
	if o.cipher != "" && !o.askKey && !o.askCA && o.keyPassphrase == "" && o.caPassphrase == "" {
		fmt.Fprintln(stderr, "mkcert: -key-cipher seals nothing without a passphrase; give -key-passphrase-file or -ca-passphrase-file")
		return 1
	}
	if o.askKey {
		pass, err := keypem.ReadPassphraseTerminal(stdin, stderr, "passphrase for the new key: ")
		if err != nil {
			fmt.Fprintf(stderr, "mkcert: %v\n", err)
			return 1
		}
		o.keyPassphrase = pass
	}
	if o.askCA {
		pass, err := keypem.ReadPassphraseTerminal(stdin, stderr, "passphrase for the CA key: ")
		if err != nil {
			fmt.Fprintf(stderr, "mkcert: %v\n", err)
			return 1
		}
		o.caPassphrase = pass
	}
	if o.org == "" {
		// The environment is for a whole session (a build or a test rig that
		// mints certificates all day); the flag wins over it.
		o.org = strings.TrimSpace(os.Getenv("AKMESH_CERT_ORG"))
	}
	if o.org == "" {
		o.org = appname.Org()
	}

	if o.install || o.uninstall {
		// Installing has nothing to certify; the CA is the subject.
		if o.ca == "" {
			fmt.Fprintln(stderr, "mkcert: -install needs -ca BASE")
			return 1
		}
		if o.ca != "" && strings.HasSuffix(o.ca, ".pem") {
			o.ca = strings.TrimSuffix(o.ca, ".pem")
		}
		if o.uninstall {
			// The name is enough; a CA must not be made just to take it out.
			if err := uninstallCA(o.ca); err != nil {
				fmt.Fprintf(stderr, "mkcert: %v\n", err)
				return 2
			}
			return 0
		}
		// -ca-domains applies here too: the certificate that gets installed is
		// the one that carries the constraint.
		if _, _, err := loadOrCreateCA(o.ca, o.caDomains, o.org, o.cipher, o.caPassphrase); err != nil {
			fmt.Fprintf(stderr, "mkcert: %v\n", err)
			return 1
		}
		if err := installCA(o.ca, o.ca+"-cert.pem"); err != nil {
			fmt.Fprintf(stderr, "mkcert: %v\n", err)
			return 2
		}
		return 0
	}
	if len(o.hosts) == 0 {
		fmt.Fprintln(stderr, "mkcert: no name to certify, use -host NAME[,NAME...]")
		return 1
	}
	if len(o.caDomains) > 0 && o.ca == "" {
		fmt.Fprintln(stderr, "mkcert: -ca-domains only applies to a CA, so it needs -ca BASE")
		return 1
	}
	if o.ca != "" && strings.HasSuffix(o.ca, ".pem") {
		// A CA is addressed by its base name, so the two files can be found.
		o.ca = strings.TrimSuffix(o.ca, ".pem")
	}
	if o.out == "" {
		o.out = strings.NewReplacer("*", "wildcard", ":", "_", "/", "_").Replace(o.hosts[0])
	}

	if o.ca != "" && filepath.Clean(o.out) == filepath.Clean(o.ca) {
		fmt.Fprintf(stderr, "mkcert: the certificate would overwrite the CA %s; give another -out\n", o.ca)
		return 1
	}

	if err := issue(o, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "mkcert: %v\n", err)
		return 1
	}
	return 0
}

// issue makes the leaf, and the CA first when one is asked for or needed.
func issue(o options, stdout, stderr *os.File) error {
	var parent *x509.Certificate
	var parentKey crypto.Signer

	if o.ca != "" {
		caCert, caKey, err := loadOrCreateCA(o.ca, o.caDomains, o.org, o.cipher, o.caPassphrase)
		if err != nil {
			return err
		}
		parent, parentKey = caCert, caKey
		// A CA that already exists cannot change its issuer: its subject is in
		// every certificate and in every trust store that already holds it.
		// Saying so is better than issuing leaves that quietly say something
		// else than the caller asked for.
		if len(caCert.Subject.Organization) > 0 && caCert.Subject.Organization[0] != o.org {
			fmt.Fprintf(stderr, "mkcert: %s-cert.pem keeps its issuer %q; -org applies to a new CA\n",
				o.ca, caCert.Subject.Organization[0])
		}
	} else {
		// Without -ca the certificate signs itself; it is honest about that and
		// still carries the names, which is what a quick test needs.
		parent = nil
	}

	signer, err := newKey(o.keyType)
	if err != nil {
		return err
	}

	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: o.hosts[0], Organization: []string{o.org}},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Duration(o.days) * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	for _, h := range o.hosts {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}

	signWith, signKey := tmpl, crypto.Signer(signer)
	if parent != nil {
		signWith, signKey = parent, parentKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signWith, signer.Public(), signKey)
	if err != nil {
		return err
	}

	certPath := o.out + "-cert.pem"
	keyPath := o.out + "-key.pem"
	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return err
	}
	// 0600 before anything is written: the key must never exist as a readable
	// file, not even for a moment.
	if err := writeKey(keyPath, signer, o.cipher, o.keyPassphrase); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s\nwrote %s\n", certPath, keyPath)
	if parent != nil && isSelfSigned(parent) {
		fmt.Fprintf(stdout, "signed by %s-cert.pem\n", o.ca)
	}
	return nil
}

// loadOrCreateCA reads BASE-cert.pem and BASE-key.pem, or makes both. An existing
// half pair is an error: guessing which half is meant would issue certificates
// nobody can verify.
func loadOrCreateCA(base string, domains []string, org, cipher, passphrase string) (*x509.Certificate, crypto.Signer, error) {
	certPath, keyPath := base+"-cert.pem", base+"-key.pem"
	certPEM, certErr := os.ReadFile(certPath)
	keyPEM, keyErr := os.ReadFile(keyPath)
	switch {
	case certErr == nil && keyErr == nil:
		cert, err := parseFirstCert(certPEM)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", certPath, err)
		}
		if !cert.IsCA {
			return nil, nil, fmt.Errorf("%s is not a CA certificate; nothing would accept what it signs", certPath)
		}
		key, err := parseKey(keyPEM, passphrase)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", keyPath, err)
		}
		// A CA that already exists keeps its constraints: adding them later
		// would need a new CA and a new trust entry, so say that instead of
		// writing a certificate nobody expects.
		if len(domains) > 0 && len(cert.PermittedDNSDomains) == 0 {
			return nil, nil, fmt.Errorf("%s exists without name constraints; make a new CA under another name to get -ca-domains", certPath)
		}
		if len(domains) > 0 && !slices.Equal(slices.Sorted(slices.Values(domains)), slices.Sorted(slices.Values(cert.PermittedDNSDomains))) {
			return nil, nil, fmt.Errorf("%s exists for %s; make a new CA under another name for other -ca-domains", certPath, strings.Join(cert.PermittedDNSDomains, ","))
		}
		return cert, key, nil
	case certErr != nil && keyErr != nil:
		// Fall through to creating the pair.
	case certErr != nil:
		return nil, nil, fmt.Errorf("%s exists but %s does not", keyPath, certPath)
	default:
		return nil, nil, fmt.Errorf("%s exists but %s does not", certPath, keyPath)
	}

	signer, err := newKey("ecdsa")
	if err != nil {
		return nil, nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: appname.Name + " test CA " + filepath.Base(base), Organization: []string{org}},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(caLife),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        false,
	}
	if len(domains) > 0 {
		// PermittedDNSDomains notices (.local) and, because the CA is meant for
		// names on a local network, no IP address at all: an excluded 0.0.0.0/0
		// and ::/0 also keeps it away from https://192.168.1.1.
		tmpl.PermittedDNSDomains = domains
		tmpl.PermittedDNSDomainsCritical = true
		for _, cidr := range []string{"0.0.0.0/0", "::/0"} {
			if _, n, err := net.ParseCIDR(cidr); err == nil {
				tmpl.ExcludedIPRanges = append(tmpl.ExcludedIPRanges, n)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, signer.Public(), signer)
	if err != nil {
		return nil, nil, err
	}
	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return nil, nil, err
	}
	if err := writeKey(keyPath, signer, cipher, passphrase); err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}
	return cert, signer, nil
}

func newKey(kind string) (crypto.Signer, error) {
	switch kind {
	case "rsa":
		return rsa.GenerateKey(rand.Reader, 2048)
	case "ed25519":
		_, k, err := ed25519.GenerateKey(rand.Reader)
		return k, err
	default:
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
}

// serial is a random 128-bit number: guessing it is what turns a test CA into a
// liability, so it is not a counter.
func serial() *big.Int {
	max := new(big.Int).Lsh(big.NewInt(1), 128)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return n
}

func writePEM(path, kind string, der []byte, perm os.FileMode) error {
	return writePEMBytes(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), perm)
}

// writePEMBytes writes an already encoded PEM block with the mode set before a
// single byte is on disk.
func writePEMBytes(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// os.Chmod above only toggles the read-only attribute on Windows; the mode
	// itself is recorded the way chmod records it (acmesh-m6x).
	return winmode.SetQuiet(path, perm)
}

// writeKey writes the private key as PKCS#8: in the clear, or sealed with the
// passphrase when one was given. The 0600 is real on Windows too, through the
// same ACL winmode records for chmod (acmesh-m6x); on a filesystem without
// DACLs nothing can be done, and that is the one case that stays quiet.
func writeKey(path string, key crypto.Signer, cipher, passphrase string) error {
	if cipher == "" {
		cipher = "aes-256-cbc"
	}
	pemBytes, err := keypem.EncodePrivatePEM(key, "", passphrase)
	if passphrase != "" {
		pemBytes, err = keypem.EncodePrivatePEM(key, cipher, passphrase)
	}
	if err != nil {
		return err
	}
	if err := writePEMBytes(path, pemBytes, 0o600); err != nil {
		return err
	}
	return winmode.SetQuiet(path, 0o600)
}

func parseFirstCert(data []byte) (*x509.Certificate, error) {
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("no certificate found")
		}
		if block.Type == "CERTIFICATE" {
			return x509.ParseCertificate(block.Bytes)
		}
	}
}

// parseKey reads PKCS#8, PKCS#1, SEC1 and RSA-PSS keys, sealed or not. An
// encrypted key without a passphrase says which flag would help.
func parseKey(data []byte, passphrase string) (crypto.Signer, error) {
	key, err := keypem.ParsePrivateKey(data, passphrase)
	if err != nil {
		return nil, err
	}
	return key, nil
}

func isSelfSigned(c *x509.Certificate) bool {
	return c.Issuer.String() == c.Subject.String()
}
