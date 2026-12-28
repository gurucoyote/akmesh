//go:build !nonet

package net

import (
	"bufio"
	"cmp"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"os/user"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/term"
)

// hostKeyPolicy is StrictHostKeyChecking.
type hostKeyPolicy int

const (
	hostKeyStrict hostKeyPolicy = iota
	hostKeyAcceptNew
	hostKeyInsecure
)

// sshOptions is what a command line can set. It exists so ssh and scp share the
// same connection rules and the same config parsing.
type sshOptions struct {
	User string
	// userSet is true when the command line named the user (-l, -o User or
	// user@host). Only then does it win over User in ~/.ssh/config; a default
	// user must not (acmesh-lyd0.5).
	userSet    bool
	Host       string
	Port       string
	Keys       []string
	ConfigFile string
	KnownHosts []string
	// Jumps is the ProxyJump chain, in order; empty means a direct connection.
	Jumps []jumpHop
	// HostKeys is the StrictHostKeyChecking policy: strict by default,
	// accept-new learns a host on first contact, insecure trusts blindly.
	HostKeys    hostKeyPolicy
	BatchMode   bool
	ConnectTime time.Duration
	Verbose     bool
	ForceTTY    bool
	NoTTY       bool
	Password    string
}

// sshConfigKey is the parsed ~/.ssh/config subset. Only the keys an agent needs
// are honoured, and unknown keys are ignored on purpose: a hand-written config on
// the machine it runs on should not make the tool refuse to start.
type sshConfigKey struct {
	Patterns  []string
	HostName  string
	Port      string
	User      string
	Identity  []string
	Strict    string
	KnownFile string
	Timeout   string
	Proxy     string
}

func defaultSSHConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ssh", "config")
}

// readSSHConfig parses the small subset of ssh_config this tool understands.
func readSSHConfig(path string) []sshConfigKey {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	// What stands before the first Host line holds for every host.
	current := sshConfigKey{Patterns: []string{"*"}}
	var out []sshConfigKey
	set := func(field *string, value string) {
		if *field == "" {
			*field = value
		}
	}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// "Key value" and "Key=value" are the same line.
		end := strings.IndexAny(line, " \t=")
		if end < 0 {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[end:]), "="))
		value = strings.Trim(value, `"`)
		switch strings.ToLower(line[:end]) {
		case "host":
			out = append(out, current)
			current = sshConfigKey{Patterns: strings.Fields(value)}
		case "match":
			// Conditions are not evaluated, so the block applies to nobody. It
			// must not run on into the Host block above it.
			out = append(out, current)
			current = sshConfigKey{}
			if strings.EqualFold(value, "all") {
				current.Patterns = []string{"*"}
			}
		case "hostname":
			set(&current.HostName, value)
		case "port":
			set(&current.Port, value)
		case "user":
			set(&current.User, value)
		case "identityfile":
			current.Identity = append(current.Identity, value)
		case "proxyjump":
			set(&current.Proxy, value)
		case "stricthostkeychecking":
			set(&current.Strict, strings.ToLower(value))
		case "userknownhostsfile":
			set(&current.KnownFile, value)
		case "connecttimeout":
			set(&current.Timeout, value)
		}
	}
	return append(out, current)
}

// matches applies the patterns of a Host line: * and ?, and !pattern to exclude.
func (k *sshConfigKey) matches(host string) bool {
	found := false
	for _, pattern := range k.Patterns {
		pattern, negated := strings.CutPrefix(strings.ToLower(pattern), "!")
		if ok, _ := path.Match(pattern, strings.ToLower(host)); ok {
			if negated {
				return false
			}
			found = true
		}
	}
	return found
}

// configFor collects the settings of every block that matches the host. As in
// OpenSSH the first value of a key wins; only IdentityFile adds up.
func configFor(blocks []sshConfigKey, host string) *sshConfigKey {
	merged := &sshConfigKey{}
	for i := range blocks {
		b := &blocks[i]
		if !b.matches(host) {
			continue
		}
		merged.HostName = cmp.Or(merged.HostName, b.HostName)
		merged.Port = cmp.Or(merged.Port, b.Port)
		merged.User = cmp.Or(merged.User, b.User)
		merged.Identity = append(merged.Identity, b.Identity...)
		merged.Strict = cmp.Or(merged.Strict, b.Strict)
		merged.KnownFile = cmp.Or(merged.KnownFile, b.KnownFile)
		merged.Timeout = cmp.Or(merged.Timeout, b.Timeout)
		merged.Proxy = cmp.Or(merged.Proxy, b.Proxy)
	}
	return merged
}

// expandHome replaces a leading ~/, which no shell expands in a config file or
// behind the = of an -o option.
func expandHome(name string) string {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, rest)
	}
	return name
}

// authTracer records which method the server accepted last. ssh tries the
// methods in order and only returns on success, so the last one asked is the one
// that worked; -v names it (acmesh-lyd0.1).
type authTracer struct {
	mu   sync.Mutex
	last string
}

func (t *authTracer) use(name string) {
	t.mu.Lock()
	t.last = name
	t.mu.Unlock()
}

func (t *authTracer) winner() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.last
}

// agentAuths offers the keys held by ssh-agent, if SSH_AUTH_SOCK points at one.
// The agent answers with its own prompts for a passphrase, which is why nothing
// is asked here.
func agentAuths(trace *authTracer, stderr *os.File, verbose bool) []ssh.AuthMethod {
	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil
	}
	conn, err := net.Dial("unix", sock)
	if err != nil {
		if verbose {
			fmt.Fprintf(stderr, "ssh: ssh-agent at %s: %v\n", sock, err)
		}
		return nil
	}
	ag := agent.NewClient(conn)
	return []ssh.AuthMethod{
		ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			trace.use("ssh-agent")
			return ag.Signers()
		}),
	}
}

// buildSSHClient assembles authentication and host key checking. The result is
// the same for ssh and for every scp transfer.
//
// Order as in OpenSSH: ssh-agent, the named keys, the default keys, the
// password, then keyboard-interactive with the same password. Are -i or
// IdentityFile given, only those keys are offered (IdentitiesOnly) and the agent
// stays out of the way.
func buildSSHClient(opts sshOptions, stderr *os.File) (*ssh.Client, error) {
	trace := &authTracer{}
	var auths []ssh.AuthMethod

	explicit := len(opts.Keys) > 0
	if !explicit {
		auths = append(auths, agentAuths(trace, stderr, opts.Verbose)...)
	}
	keys := opts.Keys
	if !explicit {
		home, _ := os.UserHomeDir()
		for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
			path := filepath.Join(home, ".ssh", name)
			if _, err := os.Stat(path); err == nil {
				keys = append(keys, path)
			}
		}
	}
	for _, path := range keys {
		data, err := os.ReadFile(path)
		if err != nil {
			if opts.Verbose {
				fmt.Fprintf(stderr, "ssh: cannot read key %s: %v\n", path, err)
			}
			continue
		}
		signer, err := keySigner(path, data, os.Stdin, stderr, opts.BatchMode)
		if err != nil {
			switch {
			case errors.Is(err, errPassphraseNoTerminal):
				// ssh's own rule: -o BatchMode=yes never asks, and neither does
				// a run whose stdin is a pipe. Say which key stayed out and why.
				fmt.Fprintf(stderr, "ssh: key %s is passphrase-protected and no terminal is attached; skipped\n", path)
			case errors.Is(err, errWrongPassphrase):
				fmt.Fprintf(stderr, "ssh: key %s: incorrect passphrase, skipped\n", path)
			default:
				fmt.Fprintf(stderr, "ssh: cannot use key %s: %v\n", path, err)
			}
			continue
		}
		keyPath := path
		auths = append(auths, ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			trace.use(keyPath)
			return []ssh.Signer{signer}, nil
		}))
	}

	password := opts.Password
	// OpenSSH asks for a password only after the keys had their turn, so the
	// question is deferred to the moment the method is tried. A prompt that
	// appears although the key worked is noise on a screenreader.
	lazyPassword := password == "" && !opts.BatchMode && term.IsTerminal(int(os.Stdin.Fd()))
	asked := false
	askOnce := func() (string, error) {
		if !asked {
			asked = true
			password = askPassword(stderr)
		}
		if password == "" {
			return "", errors.New("no password given")
		}
		return password, nil
	}
	if lazyPassword {
		auths = append(auths,
			ssh.PasswordCallback(func() (string, error) {
				trace.use("password")
				return askOnce()
			}),
			ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
				trace.use("keyboard-interactive")
				pw, err := askOnce()
				if err != nil {
					return nil, err
				}
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = pw
				}
				return answers, nil
			}),
		)
	} else if password != "" {
		pw := password
		auths = append(auths,
			ssh.PasswordCallback(func() (string, error) {
				trace.use("password")
				return pw, nil
			}),
			ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
				trace.use("keyboard-interactive")
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = pw
				}
				return answers, nil
			}),
		)
	}

	if len(auths) == 0 {
		return nil, fmt.Errorf("no usable key and no password; a non-interactive run cannot ask for one")
	}

	callback, err := hostKeyCallback(opts, stderr)
	if err != nil {
		return nil, err
	}

	cfg := &ssh.ClientConfig{
		User:            opts.User,
		Auth:            auths,
		HostKeyCallback: callback,
		Timeout:         opts.ConnectTime,
	}
	order := func(addr string) []string { return hostKeyOrder(opts, addr) }
	addr := net.JoinHostPort(opts.Host, opts.Port)
	var client *ssh.Client
	if len(opts.Jumps) == 0 {
		client, err = dialFirst(addr, cfg, order)
	} else {
		client, err = dialThrough(opts.Jumps, addr, cfg, order)
	}
	if err != nil {
		return nil, err
	}
	if opts.Verbose {
		fmt.Fprintf(stderr, "ssh: authenticated with %s\n", trace.winner())
	}
	return client, nil
}

// dialFirst is ssh.Dial with two additions: the host key order, and a timeout
// that also covers a server that accepts the connection and then says nothing.
func dialFirst(addr string, cfg *ssh.ClientConfig, order func(string) []string) (*ssh.Client, error) {
	conn, err := net.DialTimeout("tcp", addr, cfg.Timeout)
	if err != nil {
		return nil, err
	}
	own := *cfg
	own.HostKeyAlgorithms = order(addr)
	if cfg.Timeout > 0 {
		conn.SetDeadline(time.Now().Add(cfg.Timeout))
		own.HostKeyCallback = func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			// From here on a person may be typing a password.
			conn.SetDeadline(time.Time{})
			return cfg.HostKeyCallback(hostname, remote, key)
		}
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, &own)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// jumpHop is one ProxyJump step: [user@]host[:port].
type jumpHop struct {
	user string
	host string
	port string
}

func (h jumpHop) addr() string { return net.JoinHostPort(h.host, h.port) }

// parseJumpChain reads -J or -o ProxyJump: comma-separated [user@]host[:port],
// with IPv6 addresses in brackets. "none" clears the chain.
func parseJumpChain(spec string) ([]jumpHop, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	if strings.EqualFold(spec, "none") {
		return nil, nil
	}
	var hops []jumpHop
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		hop := jumpHop{port: "22"}
		if idx := strings.LastIndex(part, "@"); idx >= 0 {
			hop.user = part[:idx]
			part = part[idx+1:]
		}
		host, port, err := net.SplitHostPort(part)
		if err == nil {
			hop.host, hop.port = host, port
		} else {
			hop.host = strings.TrimSuffix(strings.TrimPrefix(part, "["), "]")
		}
		if hop.host == "" {
			return nil, fmt.Errorf("ProxyJump: %q has no host", part)
		}
		hops = append(hops, hop)
	}
	return hops, nil
}

// dialThrough walks the ProxyJump chain: the first hop is dialled directly, every
// later hop and the target itself through the connection before it. Each hop gets
// its own user, but the same auth rules as the target, and its host key is checked
// under the hop's own name (acmesh-lyd0.3).
func dialThrough(hops []jumpHop, target string, cfg *ssh.ClientConfig, order func(string) []string) (*ssh.Client, error) {
	first := hops[0]
	firstCfg := *cfg
	if first.user != "" {
		firstCfg.User = first.user
	}
	client, err := dialFirst(first.addr(), &firstCfg, order)
	if err != nil {
		return nil, fmt.Errorf("jump host %s: %v", first.addr(), err)
	}
	for _, hop := range hops[1:] {
		next, err := dialNext(client, hop, hop.addr(), cfg, order)
		if err != nil {
			client.Close()
			return nil, fmt.Errorf("jump host %s: %v", hop.addr(), err)
		}
		// The connection carries the next one, so it stays open; closing the
		// outermost client at the end unwinds the whole chain.
		client = next
	}
	next, err := dialNext(client, jumpHop{}, target, cfg, order)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("through %s: %v", hops[len(hops)-1].addr(), err)
	}
	return next, nil
}

// dialNext opens the next connection through prev. A hop without a user keeps the
// target's user; the address is what ssh hands to the host key check.
func dialNext(prev *ssh.Client, hop jumpHop, addr string, cfg *ssh.ClientConfig, order func(string) []string) (*ssh.Client, error) {
	raw, err := prev.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	nextCfg := *cfg
	nextCfg.HostKeyAlgorithms = order(addr)
	if hop.user != "" {
		nextCfg.User = hop.user
	}
	conn, chans, reqs, err := ssh.NewClientConn(raw, addr, &nextCfg)
	if err != nil {
		raw.Close()
		return nil, err
	}
	return ssh.NewClient(conn, chans, reqs), nil
}

// askPassword reads one password from the terminal.
var (
	// errPassphraseNoTerminal says the key needs a passphrase but nobody could
	// type it: -o BatchMode=yes, or stdin is a pipe.
	errPassphraseNoTerminal = errors.New("key needs a passphrase and no terminal is attached")
	// errWrongPassphrase says three attempts were made and none fit.
	errWrongPassphrase = errors.New("incorrect passphrase")
)

// keySigner loads one private key. A key that is sealed is opened by asking on
// the terminal, the way ssh does it: the prompt names the key, the terminal
// echo stays off, and three attempts are allowed. Without a person to answer
// (BatchMode, or stdin is not a terminal) it gives up with a plain reason
// instead of waiting.
func keySigner(path string, data []byte, stdin, stderr *os.File, batch bool) (ssh.Signer, error) {
	signer, err := ssh.ParsePrivateKey(data)
	if err == nil {
		return signer, nil
	}
	var missing *ssh.PassphraseMissingError
	if !errors.As(err, &missing) {
		return nil, err
	}
	if batch || stdin == nil || !term.IsTerminal(int(stdin.Fd())) {
		return nil, errPassphraseNoTerminal
	}
	for attempt := 1; attempt <= 3; attempt++ {
		fmt.Fprintf(stderr, "Enter passphrase for key '%s': ", path)
		line, rerr := term.ReadPassword(int(stdin.Fd()))
		fmt.Fprintln(stderr)
		if rerr != nil {
			return nil, rerr
		}
		if len(line) == 0 {
			continue
		}
		if s, err := ssh.ParsePrivateKeyWithPassphrase(data, line); err == nil {
			return s, nil
		}
	}
	return nil, errWrongPassphrase
}

func askPassword(stderr *os.File) string {
	fmt.Fprint(stderr, "password: ")
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(stderr)
	if err != nil {
		return ""
	}
	return string(b)
}

func knownHostsOf(opts sshOptions) []string {
	if len(opts.KnownHosts) > 0 {
		return opts.KnownHosts
	}
	return []string{expandHome("~/.ssh/known_hosts")}
}

// hostKeyCallback applies the StrictHostKeyChecking policy.
func hostKeyCallback(opts sshOptions, stderr *os.File) (ssh.HostKeyCallback, error) {
	files := knownHostsOf(opts)
	switch opts.HostKeys {
	case hostKeyInsecure:
		return ssh.InsecureIgnoreHostKey(), nil
	case hostKeyAcceptNew:
		return acceptNewHostKeys(files, stderr)
	}
	for _, name := range files {
		if _, err := os.Stat(name); err != nil {
			return nil, fmt.Errorf("known_hosts %s: %v (use -o StrictHostKeyChecking=accept-new to learn the first key, or -o UserKnownHostsFile=...)", name, err)
		}
	}
	return knownhosts.New(files...)
}

// acceptNewHostKeys learns a host key on first contact and writes it to the first
// known_hosts file, as StrictHostKeyChecking=accept-new does in OpenSSH. A key
// that differs from the stored one is an error, never a silent rewrite
// (acmesh-lyd0.2).
func acceptNewHostKeys(files []string, stderr *os.File) (ssh.HostKeyCallback, error) {
	var existing []string
	for _, name := range files {
		if _, err := os.Stat(name); err == nil {
			existing = append(existing, name)
		}
	}
	var check ssh.HostKeyCallback
	if len(existing) > 0 {
		cb, err := knownhosts.New(existing...)
		if err != nil {
			// Going on without the file would accept a changed key as a new one.
			return nil, err
		}
		check = cb
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if check != nil {
			err := check(hostname, remote, key)
			if err == nil {
				return nil
			}
			var keyErr *knownhosts.KeyError
			if !errors.As(err, &keyErr) {
				return err
			}
			if len(keyErr.Want) > 0 {
				return fmt.Errorf("host key for %s does not match the one in %s (if the host really changed, remove the old line with ssh-keygen -R %s)",
					hostname, files[0], knownhosts.Normalize(hostname))
			}
		}
		if err := writeKnownHost(files[0], hostname, key); err != nil {
			return fmt.Errorf("host key for %s is unknown and could not be stored: %v", hostname, err)
		}
		fmt.Fprintf(stderr, "ssh: learned host key for %s\n", hostname)
		return nil
	}, nil
}

// hostKeyOrder lists the host key algorithms with the types known for addr in
// front. A server has several keys but shows one, and known_hosts often holds
// only one of them: without the order an honest server looks like a changed key.
func hostKeyOrder(opts sshOptions, addr string) []string {
	var existing []string
	for _, name := range knownHostsOf(opts) {
		if _, err := os.Stat(name); err == nil {
			existing = append(existing, name)
		}
	}
	check, err := knownhosts.New(existing...)
	if err != nil {
		return nil // hostKeyCallback reports it
	}
	// A key nobody has makes the lookup answer with the keys it wants instead.
	probe, err := ssh.NewPublicKey(ed25519.PublicKey(make([]byte, ed25519.PublicKeySize)))
	if err != nil {
		return nil
	}
	var keyErr *knownhosts.KeyError
	if !errors.As(check(addr, &net.TCPAddr{}, probe), &keyErr) || len(keyErr.Want) == 0 {
		return nil
	}
	var order []string
	for _, known := range keyErr.Want {
		if known.Key.Type() == ssh.KeyAlgoRSA {
			order = append(order, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
			continue
		}
		order = append(order, known.Key.Type())
	}
	for _, algo := range ssh.SupportedAlgorithms().HostKeys {
		if !slices.Contains(order, algo) {
			order = append(order, algo)
		}
	}
	return order
}

// writeKnownHost appends one line to the file, creating it with 0600 and its
// directory if needed. O_APPEND keeps parallel runs from overwriting each other,
// and existing lines are never touched.
func writeKnownHost(path, hostname string, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key) + "\n"
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err == nil && last[0] != '\n' {
			line = "\n" + line
		}
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// runSSH is the ssh front: options, a destination and an optional remote command.
func runSSH(args []string, stdin *os.File, stdout, stderr *os.File) int {
	opts := sshOptions{
		Port:        "22",
		ConfigFile:  defaultSSHConfigPath(),
		BatchMode:   !term.IsTerminal(int(stdin.Fd())),
		ConnectTime: 0,
	}
	var dest string
	var remoteCommand []string
	var overrides = map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func(what string) (string, bool) {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "ssh: %s needs a value\n", what)
				return "", false
			}
			i++
			return args[i], true
		}
		switch {
		case a == "--help" || a == "-h":
			printSSHHelp(stdout)
			return 0
		case a == "-V":
			fmt.Fprintln(stdout, "ssh (akmesh, golang.org/x/crypto/ssh)")
			return 0
		case a == "-p":
			v, ok := next("-p")
			if !ok {
				return 255
			}
			opts.Port = v
		case strings.HasPrefix(a, "-p") && len(a) > 2:
			opts.Port = a[2:]
		case a == "-i":
			v, ok := next("-i")
			if !ok {
				return 255
			}
			opts.Keys = append(opts.Keys, v)
		case strings.HasPrefix(a, "-i") && len(a) > 2:
			opts.Keys = append(opts.Keys, a[2:])
		case a == "-J":
			v, ok := next("-J")
			if !ok {
				return 255
			}
			hops, err := parseJumpChain(v)
			if err != nil {
				fmt.Fprintf(stderr, "ssh: %v\n", err)
				return 255
			}
			opts.Jumps = hops
		case strings.HasPrefix(a, "-J") && len(a) > 2:
			hops, err := parseJumpChain(a[2:])
			if err != nil {
				fmt.Fprintf(stderr, "ssh: %v\n", err)
				return 255
			}
			opts.Jumps = hops
		case a == "-F":
			v, ok := next("-F")
			if !ok {
				return 255
			}
			opts.ConfigFile = v
		case a == "-l":
			v, ok := next("-l")
			if !ok {
				return 255
			}
			opts.User = v
			opts.userSet = true
		case a == "-o":
			v, ok := next("-o")
			if !ok {
				return 255
			}
			name, value, ok := strings.Cut(v, "=")
			if !ok {
				fmt.Fprintf(stderr, "ssh: -o needs Key=Value, got %q\n", v)
				return 255
			}
			overrides[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
		case a == "-v":
			opts.Verbose = true
		case a == "-t":
			opts.ForceTTY = true
		case a == "-T":
			opts.NoTTY = true
		case a == "-N", a == "-q", a == "-C", a == "-A", a == "-X":
			fmt.Fprintf(stderr, "ssh: %s is not supported by this build\n", a)
			return 255
		case strings.HasPrefix(a, "-") && len(a) > 1:
			fmt.Fprintf(stderr, "ssh: unsupported option %q\n", a)
			return 255
		default:
			if dest == "" {
				dest = a
			} else {
				remoteCommand = append(remoteCommand, args[i:]...)
				i = len(args)
			}
		}
	}
	if dest == "" {
		fmt.Fprintln(stderr, "usage: ssh [options] [user@]host[:port] [command...]")
		return 255
	}
	if err := applyDestination(&opts, dest); err != nil {
		fmt.Fprintf(stderr, "ssh: %v\n", err)
		return 255
	}
	if err := applyConfig(&opts); err != nil {
		fmt.Fprintf(stderr, "ssh: %v\n", err)
		return 255
	}
	applyOverrides(&opts, overrides, stderr)
	applyDefaultUser(&opts)

	if opts.Verbose {
		fmt.Fprintf(stderr, "ssh: %s@%s:%s\n", opts.User, opts.Host, opts.Port)
	}
	client, err := buildSSHClient(opts, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "ssh: %v\n", err)
		return 255
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		fmt.Fprintf(stderr, "ssh: %v\n", err)
		return 255
	}
	defer session.Close()
	session.Stdin = stdin
	session.Stdout = stdout
	session.Stderr = stderr

	useTTY := opts.ForceTTY || (!opts.NoTTY && len(remoteCommand) == 0 && term.IsTerminal(int(stdin.Fd())))
	if useTTY {
		width, height := 80, 24
		if w, h, err := term.GetSize(int(stdout.Fd())); err == nil && w > 0 {
			width, height = w, h
		}
		if err := session.RequestPty(os.Getenv("TERM"), height, width, ssh.TerminalModes{
			ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400,
		}); err != nil {
			fmt.Fprintf(stderr, "ssh: pty: %v\n", err)
			return 255
		}
	}
	if fd := int(stdin.Fd()); useTTY && term.IsTerminal(fd) {
		// The far terminal echoes and edits; a local one in its normal mode
		// would show every password typed at a remote prompt.
		if old, err := term.MakeRaw(fd); err == nil {
			defer term.Restore(fd, old)
		}
	}
	// Ctrl-C or SIGTERM must end the remote command, not leave it running and
	// block the caller (acmesh-lyd0.4).
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	return runWithAbort(session, client, remoteCommand, sigs, stderr)
}

// killGrace is how long a remote command gets after SIGTERM before the
// connection is cut, like OpenSSH's own patience.
const killGrace = 5 * time.Second

// runWithAbort runs the session and watches for a signal. SIGTERM goes to the
// remote side; if nothing happens within killGrace, SIGKILL follows and the
// connection is closed. Status 130 for Ctrl-C, 255 otherwise, as in OpenSSH.
func runWithAbort(session *ssh.Session, client *ssh.Client, remoteCommand []string, sigs <-chan os.Signal, stderr *os.File) int {
	done := make(chan error, 1)
	go func() { done <- runRemote(session, remoteCommand) }()
	select {
	case runErr := <-done:
		return sshExitStatus(runErr, stderr)
	case sig := <-sigs:
		_ = session.Signal(ssh.SIGTERM)
		select {
		case <-done:
		case <-time.After(killGrace):
			// The far side ignored SIGTERM; stop waiting and cut the line.
			_ = session.Signal(ssh.SIGKILL)
			session.Close()
			client.Close()
			fmt.Fprintln(stderr, "ssh: terminated")
			return 255
		}
		fmt.Fprintf(stderr, "ssh: terminated by %v\n", sig)
		if sig == os.Interrupt {
			return 130
		}
		return 255
	}
}

// runRemote runs the command, or the interactive shell when there is none.
func runRemote(session *ssh.Session, remoteCommand []string) error {
	if len(remoteCommand) > 0 {
		return session.Run(strings.Join(remoteCommand, " "))
	}
	if err := session.Shell(); err != nil {
		return err
	}
	return session.Wait()
}

// sshExitStatus turns what the session returned into the process status a script
// expects: the remote status when there is one, 255 for anything else.
func sshExitStatus(runErr error, stderr *os.File) int {
	if runErr == nil {
		return 0
	}
	if exitErr, ok := runErr.(*ssh.ExitError); ok {
		// The remote status is the status: this is what a script branches on.
		if exitErr.Signal() != "" && exitErr.ExitStatus() == -1 {
			fmt.Fprintf(stderr, "ssh: remote command killed by %s\n", exitErr.Signal())
			return 255
		}
		return exitErr.ExitStatus()
	}
	fmt.Fprintf(stderr, "ssh: %v\n", runErr)
	return 255
}

// applyDestination splits [user@]host[:port] out of the positional argument.
func applyDestination(opts *sshOptions, dest string) error {
	dest = strings.TrimPrefix(dest, "ssh://")
	if idx := strings.LastIndex(dest, "@"); idx >= 0 {
		opts.User = dest[:idx]
		opts.userSet = true
		dest = dest[idx+1:]
	}
	host, port, err := net.SplitHostPort(dest)
	if err == nil {
		opts.Host = host
		opts.Port = port
	} else {
		opts.Host = strings.TrimSuffix(strings.TrimPrefix(dest, "["), "]")
	}
	if opts.Host == "" {
		return fmt.Errorf("no host given")
	}
	return nil
}

// applyDefaultUser fills the user only after the config file was read, so a
// "User" there is not overwritten by the default (acmesh-lyd0.5).
func applyDefaultUser(opts *sshOptions) {
	if opts.User != "" {
		return
	}
	if u, err := user.Current(); err == nil {
		opts.User = u.Username
	}
	if opts.User == "" {
		opts.User = "root"
	}
}

// applyConfig fills what the command line left open from ~/.ssh/config.
func applyConfig(opts *sshOptions) error {
	blocks := readSSHConfig(opts.ConfigFile)
	block := configFor(blocks, opts.Host)
	if block.HostName != "" {
		opts.Host = block.HostName
	}
	if block.Port != "" && opts.Port == "22" {
		opts.Port = block.Port
	}
	if block.User != "" && !opts.userSet {
		opts.User = block.User
	}
	if len(opts.Keys) == 0 && len(block.Identity) > 0 {
		for _, name := range block.Identity {
			opts.Keys = append(opts.Keys, expandHome(name))
		}
	}
	switch strings.ToLower(block.Strict) {
	case "no", "off", "false":
		opts.HostKeys = hostKeyInsecure
	case "accept-new":
		opts.HostKeys = hostKeyAcceptNew
	}
	if block.Proxy != "" && len(opts.Jumps) == 0 {
		if hops, err := parseJumpChain(block.Proxy); err == nil {
			opts.Jumps = hops
		}
	}
	if block.KnownFile != "" && len(opts.KnownHosts) == 0 {
		opts.KnownHosts = knownHostsFiles(block.KnownFile)
	}
	if block.Timeout != "" && opts.ConnectTime == 0 {
		if secs, err := strconv.Atoi(block.Timeout); err == nil && secs > 0 {
			opts.ConnectTime = time.Duration(secs) * time.Second
		}
	}
	return nil
}

// knownHostsFiles splits UserKnownHostsFile. /dev/null is an empty list of hosts,
// not a permission to skip the check: that is StrictHostKeyChecking=no.
func knownHostsFiles(value string) []string {
	var files []string
	for item := range strings.FieldsSeq(value) {
		if item == "/dev/null" {
			item = os.DevNull
		}
		files = append(files, expandHome(item))
	}
	return files
}

// applyOverrides applies -o Key=Value, which wins over the config file.
func applyOverrides(opts *sshOptions, overrides map[string]string, stderr *os.File) {
	for name, value := range overrides {
		switch name {
		case "port":
			opts.Port = value
		case "identityfile":
			opts.Keys = append(opts.Keys, expandHome(value))
		case "user":
			opts.User = value
		case "stricthostkeychecking":
			switch strings.ToLower(value) {
			case "no", "off", "false":
				opts.HostKeys = hostKeyInsecure
			case "accept-new":
				opts.HostKeys = hostKeyAcceptNew
			default:
				opts.HostKeys = hostKeyStrict
			}
		case "proxyjump":
			hops, err := parseJumpChain(value)
			if err != nil {
				fmt.Fprintf(stderr, "ssh: %v\n", err)
				continue
			}
			opts.Jumps = hops
		case "userknownhostsfile":
			opts.KnownHosts = knownHostsFiles(value)
		case "batchmode":
			opts.BatchMode = value == "yes" || value == "true"
		case "connecttimeout":
			if secs, err := strconv.Atoi(value); err == nil && secs > 0 {
				opts.ConnectTime = time.Duration(secs) * time.Second
			}
		case "logLevel", "loglevel":
			opts.Verbose = strings.EqualFold(value, "verbose") || strings.EqualFold(value, "debug")
		case "pubkeyauthentication", "passwordauthentication":
			// accepted and ignored: the build uses key auth, password only with a tty
		default:
			fmt.Fprintf(stderr, "ssh: ignoring unsupported option %s\n", name)
		}
	}
}

func printSSHHelp(stdout *os.File) {
	fmt.Fprint(stdout, `usage: ssh [options] [user@]host[:port] [command...]

  -p PORT         port (also user@host:port)
  -l USER         user
  -i KEY          private key, repeatable
  -o Key=Value    Port, User, IdentityFile, StrictHostKeyChecking=no|accept-new,
                  UserKnownHostsFile, BatchMode, ConnectTimeout
  -F FILE         config file (default ~/.ssh/config)
  -t              force a terminal
  -T              no terminal
  -v              verbose

A key that is passphrase-protected is asked for on the terminal, the way ssh
does it: the prompt names the key, the echoed text stays off, three tries are
allowed. With BatchMode or when stdin is not a terminal there is nobody to ask,
so the key is skipped by name and a missing key is an error, not a question. The remote exit status is
returned as the exit status of this command.
`)
}
