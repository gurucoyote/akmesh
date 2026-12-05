// Package sendmail is the sendmail(1) interface over SMTP submission: the
// message comes in on stdin, the recipients come from the command line and,
// with -t, from the To, Cc and Bcc headers, and the delivery goes to the
// server named by AKMESH_SMTP_HOST (default localhost, port 25).
//
// The flag shape follows the sendmail every agent knows (BusyBox upstream
// of postfix): -t, -f, -F, and -o/-i accepted and ignored. There is no
// local delivery and no alias expansion: without a server there is nowhere
// to deliver, and pretending otherwise would be the unattainable promise
// this project refuses to make (acmesh-0qo7).
package sendmail

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"time"

	"github.com/gurucoyote/akmesh/internal/policy"
)

const supported = "sendmail [-t] [-f SENDER] [-F NAME] [-i] [-o OPTION]... [RECIPIENT]..."

// Run reads the message from stdin, works out the recipients and delivers it
// over SMTP. Configuration comes from the environment only, never from a
// file with a password in it:
//
//	AKMESH_SMTP_HOST  server (default localhost)
//	AKMESH_SMTP_PORT  25 plain, 465 implicit TLS, 587 STARTTLS (default 25)
//	AKMESH_SMTP_USER  account for AUTH PLAIN, empty means no auth
//	AKMESH_SMTP_PASS  its password
func Run(args []string, stdin, stdout, stderr *os.File) int {
	opts, rcpts, code := parseArgs(args, stderr)
	if code >= 0 {
		return code
	}

	raw, err := io.ReadAll(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "sendmail: read stdin: %v\n", err)
		return 1
	}
	msg := string(raw)

	headers := parseHeaders(msg)

	if opts.fromName != "" && headers["from"] == "" {
		msg = "From: " + opts.fromName + " <" + envelopeOf(opts, headers) + ">\r\n" + msg
		headers = parseHeaders(msg)
	}

	var all []string
	all = append(all, rcpts...)
	if opts.headers {
		all = append(all, headerAddresses(headers, "to")...)
		all = append(all, headerAddresses(headers, "cc")...)
		all = append(all, headerAddresses(headers, "bcc")...)
	}
	if opts.headers {
		msg = stripHeader(msg, "bcc")
	}
	if len(all) == 0 {
		fmt.Fprintln(stderr, "sendmail: no recipient: give addresses on the command line or use -t")
		return 2
	}

	envelope := envelopeOf(opts, headers)
	if err := deliver(envelope, all, msg); err != nil {
		fmt.Fprintf(stderr, "sendmail: %v\n", err)
		return 1
	}
	return 0
}

type options struct {
	headers  bool
	from     string
	fromName string
}

// parseArgs reads the sendmail flags. A negative code means "proceed"; a
// non-negative one is the exit status to return. Unknown options list what
// is supported and exit 2: the error message is the documentation an agent
// gets, because agents do not read --help (measured: 0.16% of terminal
// commands, see AGENTS.md).
func parseArgs(args []string, stderr *os.File) (options, []string, int) {
	var opts options
	var rcpts []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-t":
			opts.headers = true
		case a == "-i" || strings.HasPrefix(a, "-o"):
			// -oi and friends: accepted and ignored, the way BusyBox
			// treats them. We read stdin to the end either way.
		case a == "-f" || a == "-F":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "sendmail: %s needs an argument\n%s\n", a, supported)
				return opts, nil, 2
			}
			i++
			if a == "-f" {
				opts.from = args[i]
			} else {
				opts.fromName = args[i]
			}
		case strings.HasPrefix(a, "-") && a != "-":
			fmt.Fprintf(stderr, "sendmail: unrecognized option '%s'\n%s\n", a, supported)
			return opts, nil, 2
		default:
			rcpts = append(rcpts, a)
		}
	}
	return opts, rcpts, -1
}

// parseHeaders reads the header block into a map of lower-case names to
// their values. Unfolding is left to textproto.
func parseHeaders(msg string) map[string]string {
	out := map[string]string{}
	tp := textproto.NewReader(bufio.NewReader(strings.NewReader(msg)))
	mime, err := tp.ReadMIMEHeader()
	if err != nil {
		return out
	}
	for k, v := range mime {
		if len(v) > 0 {
			out[strings.ToLower(k)] = v[0]
		}
	}
	return out
}

// headerAddresses extracts the bare addresses from a header value.
func headerAddresses(headers map[string]string, name string) []string {
	value := headers[name]
	if value == "" {
		return nil
	}
	list, err := mail.ParseAddressList(value)
	if err != nil {
		return []string{value}
	}
	var out []string
	for _, addr := range list {
		out = append(out, addr.Address)
	}
	return out
}

// envelopeOf is the MAIL FROM address: -f wins, then the From header, then
// the account on this machine.
func envelopeOf(opts options, headers map[string]string) string {
	if opts.from != "" {
		return opts.from
	}
	if from := headers["from"]; from != "" {
		if addr, err := mail.ParseAddress(from); err == nil {
			return addr.Address
		}
		if lt := strings.Index(from, "<"); lt >= 0 {
			if gt := strings.Index(from[lt:], ">"); gt >= 0 {
				return from[lt+1 : lt+gt]
			}
		}
		return strings.TrimSpace(from)
	}
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("USERNAME")
	}
	host, _ := os.Hostname()
	if user != "" {
		return user + "@" + host
	}
	return "akmesh@localhost"
}

// stripHeader removes one header (with its continuations) from the message,
// the way sendmail drops Bcc before delivery.
func stripHeader(msg, name string) string {
	head, rest := msg, ""
	if i := strings.Index(msg, "\r\n\r\n"); i >= 0 {
		head, rest = msg[:i], msg[i+4:]
	} else if i := strings.Index(msg, "\n\n"); i >= 0 {
		head, rest = msg[:i], msg[i+2:]
	}
	var lines []string
	skip := false
	for _, line := range strings.Split(head, "\n") {
		trimmed := strings.TrimRight(line, "\r")
		if strings.HasPrefix(trimmed, " ") || strings.HasPrefix(trimmed, "\t") {
			if !skip {
				lines = append(lines, trimmed)
			}
			continue
		}
		skip = strings.HasPrefix(strings.ToLower(trimmed), name+":")
		if !skip {
			lines = append(lines, trimmed)
		}
	}
	return strings.Join(lines, "\r\n") + "\r\n\r\n" + rest
}

func config() (host, port, user, pass string) {
	host = os.Getenv("AKMESH_SMTP_HOST")
	if host == "" {
		host = "localhost"
	}
	port = os.Getenv("AKMESH_SMTP_PORT")
	if port == "" {
		port = "25"
	}
	return host, port, os.Getenv("AKMESH_SMTP_USER"), os.Getenv("AKMESH_SMTP_PASS")
}

// deliver sends one message to every recipient over SMTP. The policy gate
// runs before the socket is opened, the same way curl and wget ask it.
func deliver(envelope string, rcpts []string, msg string) error {
	host, port, user, pass := config()
	addr := net.JoinHostPort(host, port)
	if err := policy.CheckHost(addr); err != nil {
		return err
	}

	dialer := net.Dialer{Timeout: 30 * time.Second}
	var client *smtp.Client
	var err error
	switch port {
	case "465":
		conn, dialErr := tls.DialWithDialer(&dialer, "tcp", addr, &tls.Config{ServerName: host})
		if dialErr != nil {
			return fmt.Errorf("connect %s: %w", addr, dialErr)
		}
		client, err = smtp.NewClient(conn, host)
	case "587":
		conn, dialErr := dialer.Dial("tcp", addr)
		if dialErr != nil {
			return fmt.Errorf("connect %s: %w", addr, dialErr)
		}
		client, err = smtp.NewClient(conn, host)
		if err == nil {
			err = client.StartTLS(&tls.Config{ServerName: host})
		}
	default:
		conn, dialErr := dialer.Dial("tcp", addr)
		if dialErr != nil {
			return fmt.Errorf("connect %s: %w", addr, dialErr)
		}
		client, err = smtp.NewClient(conn, host)
	}
	if err != nil {
		return fmt.Errorf("connect %s: %w", addr, err)
	}
	defer client.Close()

	if user != "" {
		if err := client.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
			return fmt.Errorf("auth: %w", err)
		}
	}
	if err := client.Mail(envelope); err != nil {
		return fmt.Errorf("mail from: %w", err)
	}
	for _, rcpt := range rcpts {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("rcpt to %s: %w", rcpt, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	if _, err := io.WriteString(w, msg); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("close data: %w", err)
	}
	_ = client.Quit()
	return nil
}
