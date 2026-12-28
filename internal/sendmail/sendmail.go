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
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"slices"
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
	head, body := splitMessage(string(raw))

	if opts.fromName != "" && len(headerValues(head, "from")) == 0 {
		// Address.String quotes the name; as typed, a comma or a line break in
		// it would be another address or another header.
		quoted, _ := strings.CutSuffix((&mail.Address{Name: opts.fromName, Address: "x@x"}).String(), "<x@x>")
		head = append([]string{"From: " + quoted + "<" + envelopeOf(opts, head) + ">"}, head...)
	}

	all := rcpts
	if opts.headers {
		for _, name := range []string{"to", "cc", "bcc"} {
			found, err := headerAddresses(head, name)
			if err != nil {
				fmt.Fprintf(stderr, "sendmail: %v\n", err)
				return 1
			}
			all = append(all, found...)
		}
	}
	envelope := envelopeOf(opts, head)
	// Always, not only with -t: everybody else would read who got a blind copy.
	head = dropHeader(dropHeader(head, "bcc"), "resent-bcc")
	msg := strings.Join(append(head, "", body), "\n") // the DATA writer makes CRLF of it
	if len(all) == 0 {
		fmt.Fprintln(stderr, "sendmail: no recipient: give addresses on the command line or use -t")
		return 2
	}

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

// splitMessage separates the header fields, each with its continuation lines,
// from the body. The first line that is no header starts the body, with or
// without the empty line that should stand there.
func splitMessage(msg string) (head []string, body string) {
	rest := strings.ReplaceAll(msg, "\r\n", "\n")
	for rest != "" {
		line, after, _ := strings.Cut(rest, "\n")
		if line == "" {
			return head, after
		}
		name, _, isField := strings.Cut(line, ":")
		switch {
		case (line[0] == ' ' || line[0] == '\t') && len(head) > 0:
			head[len(head)-1] += "\n" + line
		case isField && name != "" && !strings.ContainsAny(name, " \t"):
			head = append(head, line)
		default:
			return head, rest
		}
		rest = after
	}
	return head, ""
}

// headerValues returns the value of every field with this lower-case name.
func headerValues(head []string, name string) []string {
	var out []string
	for _, field := range head {
		key, value, _ := strings.Cut(field, ":")
		if strings.ToLower(key) == name {
			out = append(out, strings.TrimSpace(strings.ReplaceAll(value, "\n", "")))
		}
	}
	return out
}

func dropHeader(head []string, name string) []string {
	return slices.DeleteFunc(head, func(field string) bool {
		key, _, _ := strings.Cut(field, ":")
		return strings.ToLower(key) == name
	})
}

// headerAddresses extracts the bare addresses from all fields of that name.
func headerAddresses(head []string, name string) ([]string, error) {
	var out []string
	for _, value := range headerValues(head, name) {
		if list, err := mail.ParseAddressList(value); err == nil {
			for _, addr := range list {
				out = append(out, addr.Address)
			}
			continue
		}
		// net/mail knows no local names ("To: root") and no empty group
		// ("undisclosed-recipients:;").
		if group, ok := strings.CutSuffix(value, ";"); ok {
			_, value, _ = strings.Cut(group, ":")
		}
		for part := range strings.SplitSeq(value, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if addr, err := mail.ParseAddress(part); err == nil {
				part = addr.Address
			} else if _, inner, ok := strings.Cut(part, "<"); ok {
				part = strings.TrimSuffix(inner, ">")
			}
			if part == "" || strings.ContainsAny(part, " \t<>\"") {
				return nil, fmt.Errorf("cannot read the addresses in %q", name+": "+value)
			}
			out = append(out, part)
		}
	}
	return out, nil
}

// envelopeOf is the MAIL FROM address: -f wins, then the From header, then
// the account on this machine.
func envelopeOf(opts options, head []string) string {
	if opts.from != "" {
		return opts.from
	}
	if values := headerValues(head, "from"); len(values) > 0 && values[0] != "" {
		from := values[0]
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

// deliverTime ends a delivery to a server that stops answering.
var deliverTime = 10 * time.Minute

// deliver sends one message to every recipient over SMTP. The policy gate
// runs before the socket is opened, the same way curl and wget ask it.
func deliver(envelope string, rcpts []string, msg string) error {
	host, port, user, pass := config()
	addr := net.JoinHostPort(host, port)
	if err := policy.CheckHost(addr); err != nil {
		return err
	}

	conn, err := net.DialTimeout("tcp", addr, 30*time.Second)
	if err != nil {
		return fmt.Errorf("connect %s: %w", addr, err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(deliverTime))
	if port == "465" {
		conn = tls.Client(conn, &tls.Config{ServerName: host})
	}
	client, err := smtp.NewClient(conn, host)
	if err == nil && port == "587" {
		err = client.StartTLS(&tls.Config{ServerName: host})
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
