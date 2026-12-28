package sqlite3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestArgumentsRunOneByOne: each argument is a statement or a dot command of
// its own, and the first failure ends the call.
func TestArgumentsRunOneByOne(t *testing.T) {
	out, errs, code := run(t, []string{":memory:", "create table t(a)", "insert into t values(5)", ".tables", "select a from t"}, "")
	if code != 0 || out != "t\n5\n" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	out, _, code = run(t, []string{":memory:", "select 1", "select * from nope", "select 2"}, "")
	if code != 1 || out != "1\n" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

// TestFailedStatementEndsItsGroup: what follows a failure on the same line is
// not run, the next line is.
func TestFailedStatementEndsItsGroup(t *testing.T) {
	script := "create table t(a unique); insert into t values(1);\n" +
		"insert into t values(1); delete from t;\nselect count(*) from t;\n"
	out, _, code := run(t, []string{":memory:"}, script)
	if code != 1 || out != "1\n" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

// TestOnceCoversOneCommand: .once catches a dot command as well as a statement,
// all statements of one line, and an argument call.
func TestOnceCoversOneCommand(t *testing.T) {
	f := filepath.Join(t.TempDir(), "f")
	for _, c := range []struct{ in, file, out string }{
		{".once F\n.print x\nselect 3;\n", "x\n", "3\n"},
		{".once F\nselect 4;select 5;\nselect 6;\n", "4\n5\n", "6\n"},
	} {
		out, _, _ := run(t, []string{":memory:"}, strings.ReplaceAll(c.in, "F", f))
		if data, _ := os.ReadFile(f); string(data) != c.file || out != c.out {
			t.Errorf("%q: file %q, stdout %q", c.in, data, out)
		}
	}
	out, _, _ := run(t, []string{":memory:", ".once " + f, "select 7"}, "")
	if data, _ := os.ReadFile(f); string(data) != "7\n" || out != "" {
		t.Errorf("argument: file %q, stdout %q", data, out)
	}
}

// TestLongStatementIsNotQuadratic: a dump-like INSERT over many lines.
func TestLongStatementIsNotQuadratic(t *testing.T) {
	const n = 60000
	start := time.Now()
	out, errs, code := run(t, []string{":memory:"},
		"create table t(a);\ninsert into t values(0)"+strings.Repeat(",\n(1)", n)+";\nselect sum(a) from t;\n")
	if code != 0 || out != "60000\n" {
		t.Fatalf("code=%d out=%q err=%.200q", code, out, errs)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("took %v", d)
	}
}
