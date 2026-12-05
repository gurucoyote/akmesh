package sendmail

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSMTP is a one-shot SMTP server: it records the envelope and the data
// of the first message it receives.
type fakeSMTP struct {
	addr     string
	mailFrom string
	rcpts    []string
	data     string
	conns    int
	done     chan struct{}
}

func startFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{addr: ln.Addr().String(), done: make(chan struct{})}
	go func() {
		defer close(f.done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		f.conns++
		r := bufio.NewReader(conn)
		write := func(s string) { fmt.Fprint(conn, s+"\r\n") }
		write("220 fake ESMTP ready")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					f.data = data.String()
					write("250 OK queued")
					inData = false
					continue
				}
				data.WriteString(strings.TrimPrefix(line, "..") + "\r\n")
				continue
			}
			up := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(up, "EHLO") || strings.HasPrefix(up, "HELO"):
				write("250-fake greets you")
				write("250 AUTH PLAIN")
			case strings.HasPrefix(up, "MAIL FROM:"):
				f.mailFrom = strings.TrimSpace(line[len("MAIL FROM:"):])
				write("250 OK")
			case strings.HasPrefix(up, "RCPT TO:"):
				f.rcpts = append(f.rcpts, strings.TrimSpace(line[len("RCPT TO:"):]))
				write("250 OK")
			case strings.HasPrefix(up, "DATA"):
				write("354 End data with <CR><LF>.<CR><LF>")
				inData = true
			case strings.HasPrefix(up, "QUIT"):
				write("221 Bye")
				return
			default:
				write("250 OK")
			}
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return f
}

// run feeds message to Run on stdin and returns stdout, stderr and the code.
func run(t *testing.T, message string, args ...string) (string, string, int) {
	t.Helper()
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in")
	if err := os.WriteFile(inPath, []byte(message), 0o644); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(inPath)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	errf, err := os.Create(filepath.Join(dir, "err"))
	if err != nil {
		t.Fatal(err)
	}
	defer errf.Close()
	code := Run(args, in, out, errf)
	outBytes, _ := os.ReadFile(filepath.Join(dir, "out"))
	errBytes, _ := os.ReadFile(filepath.Join(dir, "err"))
	return string(outBytes), string(errBytes), code
}

func pointAt(t *testing.T, f *fakeSMTP) {
	t.Helper()
	_, port, err := net.SplitHostPort(f.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AKMESH_SMTP_HOST", "127.0.0.1")
	t.Setenv("AKMESH_SMTP_PORT", port)
	t.Setenv("AKMESH_SMTP_USER", "")
	t.Setenv("AKMESH_SMTP_PASS", "")
}

func TestSendmailTRecipientsFromHeaders(t *testing.T) {
	f := startFakeSMTP(t)
	pointAt(t, f)
	msg := "From: alice@example.org\r\nTo: bob@example.net, Carol <carol@example.net>\r\n" +
		"Cc: dave@example.net\r\nBcc: erin@example.net\r\nSubject: hi\r\n\r\nbody text\r\n"
	_, stderr, code := run(t, msg, "-t")
	if code != 0 {
		t.Fatalf("code = %d, want 0 (stderr: %s)", code, stderr)
	}
	<-f.done
	if f.mailFrom != "<alice@example.org>" {
		t.Errorf("MAIL FROM = %q, want <alice@example.org>", f.mailFrom)
	}
	want := []string{"<bob@example.net>", "<carol@example.net>", "<dave@example.net>", "<erin@example.net>"}
	if strings.Join(f.rcpts, ",") != strings.Join(want, ",") {
		t.Errorf("RCPT = %v, want %v", f.rcpts, want)
	}
	if strings.Contains(f.data, "Bcc:") {
		t.Errorf("data still carries the Bcc header:\n%s", f.data)
	}
	if !strings.Contains(f.data, "body text") {
		t.Errorf("data lost the body:\n%s", f.data)
	}
}

func TestSendmailArgsAndEnvelopeFlag(t *testing.T) {
	f := startFakeSMTP(t)
	pointAt(t, f)
	msg := "Subject: direct\r\n\r\nhello\r\n"
	_, stderr, code := run(t, msg, "-f", "sender@example.org", "rcpt@example.net")
	if code != 0 {
		t.Fatalf("code = %d, want 0 (stderr: %s)", code, stderr)
	}
	<-f.done
	if f.mailFrom != "<sender@example.org>" {
		t.Errorf("MAIL FROM = %q, want <sender@example.org>", f.mailFrom)
	}
	if len(f.rcpts) != 1 || f.rcpts[0] != "<rcpt@example.net>" {
		t.Errorf("RCPT = %v, want [<rcpt@example.net>]", f.rcpts)
	}
}

func TestSendmailNoRecipientsIsUsageError(t *testing.T) {
	f := startFakeSMTP(t)
	pointAt(t, f)
	_, stderr, code := run(t, "Subject: nobody\r\n\r\nhello\r\n")
	if code != 2 {
		t.Errorf("code = %d, want 2 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stderr, "no recipient") {
		t.Errorf("stderr = %q, want it to name the problem", stderr)
	}
	// Give the server a moment: it must never be contacted.
	time.Sleep(100 * time.Millisecond)
	if f.conns != 0 {
		t.Errorf("server saw %d connections, want 0", f.conns)
	}
}

func TestSendmailUnknownOptionListsSupported(t *testing.T) {
	_, stderr, code := run(t, "To: a@b\r\n\r\nx\r\n", "-Z")
	if code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
	if !strings.Contains(stderr, "-t") || !strings.Contains(stderr, "-f") {
		t.Errorf("stderr = %q, want the supported flags listed", stderr)
	}
}

func TestSendmailIgnoredOptionsAreAccepted(t *testing.T) {
	f := startFakeSMTP(t)
	pointAt(t, f)
	msg := "To: bob@example.net\r\nFrom: alice@example.org\r\n\r\nhello\r\n"
	_, stderr, code := run(t, msg, "-t", "-oem", "-oi", "-odb", "-i")
	if code != 0 {
		t.Fatalf("code = %d, want 0 (stderr: %s)", code, stderr)
	}
	<-f.done
	if len(f.rcpts) != 1 {
		t.Errorf("RCPT = %v, want one recipient", f.rcpts)
	}
}
