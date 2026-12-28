package sqlite3

import (
	"errors"
	"strings"
	"testing"
)

// TestQuotedArgumentEscapes: "\\t" in double quotes is a tab, in single quotes
// two characters (measured against 3.50.2).
func TestQuotedArgumentEscapes(t *testing.T) {
	out, _, _ := run(t, []string{":memory:"}, `.separator "\t" "\r\n"`+"\nselect 1,2;\n"+
		`.print "a\\b\"c\101\x41\q" 's\t'`+"\n")
	if want := "1\t2\r\n" + `a\b"cAAq s\t` + "\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

// TestParameterTypes: a number stays a number in a comparison without affinity.
func TestParameterTypes(t *testing.T) {
	out, errs, _ := run(t, []string{":memory:", ".parameter set :i 5", ".parameter set :f 1.5", ".parameter set :s hello",
		".parameter set :b x'0041'", ".parameter set :n null", ".parameter set :q \"it's\"",
		"select :i=5, typeof(:f), :s, quote(:b), :n is null, :q"}, "")
	if out != "1|real|hello|X'0041'|1|it's\n" {
		t.Fatalf("got %q, %s", out, errs)
	}
}

// TestChangesAreReported, and .stats, which has nothing behind it, says so.
func TestChangesAreReported(t *testing.T) {
	out, _, _ := run(t, []string{":memory:"}, "create table t(a);\n.changes on\ninsert into t values(1),(2);\n")
	if out != "changes: 2   total_changes: 2\n" {
		t.Errorf("got %q", out)
	}
	if _, errs, code := run(t, []string{":memory:", ".stats on"}, ""); code == 0 || !strings.Contains(errs, "not supported") {
		t.Errorf(".stats on: code %d, %q", code, errs)
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// TestWriteErrorIsReported: a cut-off dump is not a success.
func TestWriteErrorIsReported(t *testing.T) {
	var errs strings.Builder
	if code := Run([]string{":memory:", ".dump"}, strings.NewReader(""), fullDisk{}, &errs); code == 0 || !strings.Contains(errs.String(), "no space") {
		t.Fatalf("code %d, %q", code, errs.String())
	}
}
