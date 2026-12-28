package sendmail

import (
	"net"
	"strings"
	"testing"
	"time"
)

// TestMessagesOnTheWire: envelope and data for messages that scripts send.
func TestMessagesOnTheWire(t *testing.T) {
	for name, c := range map[string]struct {
		msg   string
		args  []string
		rcpts string
		data  string
	}{
		"repeated headers": {"From: f@x\nTo: a@x\nTo: b@x\nBcc: c@x\nBcc: d@x\n\nb\n", []string{"-t"},
			"<a@x> <b@x> <c@x> <d@x>", "From: f@x\r\nTo: a@x\r\nTo: b@x\r\n\r\nb\r\n"},
		"Bcc without -t": {"From: f@x\nBcc: c@x,\n  d@x\nSubject: s\n\nb\n", []string{"a@x"},
			"<a@x>", "From: f@x\r\nSubject: s\r\n\r\nb\r\n"},
		"no blank line": {"From: f@x\nSubject: s\nplain text: here\n\nBcc: stays\n", []string{"a@x"},
			"<a@x>", "From: f@x\r\nSubject: s\r\n\r\nplain text: here\r\n\r\nBcc: stays\r\n"},
		"LF header, CRLF in the body": {"From: f@x\nTo: a@x\n\nb\r\n\r\nTo: z@x\r\n", []string{"-t"},
			"<a@x>", "From: f@x\r\nTo: a@x\r\n\r\nb\r\n\r\nTo: z@x\r\n"},
		"empty group and local name": {"From: f@x\nTo: undisclosed-recipients:;\nCc: root, B <b@x>\n\nb\n", []string{"-t"},
			"<root> <b@x>", "From: f@x\r\nTo: undisclosed-recipients:;\r\nCc: root, B <b@x>\r\n\r\nb\r\n"},
		"name with a comma": {"Subject: s\n\nb\n", []string{"-f", "f@x", "-F", "Doe, Jo", "a@x"},
			"<a@x>", "From: \"Doe, Jo\" <f@x>\r\nSubject: s\r\n\r\nb\r\n"},
	} {
		t.Run(name, func(t *testing.T) {
			f := startFakeSMTP(t)
			pointAt(t, f)
			if _, stderr, code := run(t, c.msg, c.args...); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			<-f.done
			if got := strings.Join(f.rcpts, " "); got != c.rcpts {
				t.Errorf("recipients %s, want %s", got, c.rcpts)
			}
			if f.data != c.data {
				t.Errorf("data %q\nwant %q", f.data, c.data)
			}
		})
	}
}

// TestNameCannotAddAHeader: -F often carries what a visitor typed into a form.
func TestNameCannotAddAHeader(t *testing.T) {
	f := startFakeSMTP(t)
	pointAt(t, f)
	run(t, "Subject: s\n\nb\n", "-f", "f@x", "-F", "x\r\nReply-To: evil@x\r\n", "a@x")
	<-f.done
	if strings.Contains(f.data, "\nReply-To:") {
		t.Errorf("%q", f.data)
	}
}

// TestSilentServerEnds: a server that accepts and says nothing held cron jobs for ever.
func TestSilentServerEnds(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	pointAt(t, &fakeSMTP{addr: ln.Addr().String()})
	defer func(d time.Duration) { deliverTime = d }(deliverTime)
	deliverTime = 200 * time.Millisecond
	if _, _, code := run(t, "To: a@x\n\nb\n", "-t"); code != 1 {
		t.Errorf("exit %d", code)
	}
}
