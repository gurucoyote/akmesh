package sqlite3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImportKeepsTheData runs the shapes real CSV files come in; the expected
// rows are what sqlite3 3.50.2 stores.
func TestImportKeepsTheData(t *testing.T) {
	const newTable, oldTable = "", "create table t(a unique, b)"
	for _, c := range []struct {
		name, setup, opt, data, want, errs string
		code                               int
	}{
		{"crlf", newTable, "--csv", "a,b\r\n1,x\r\n2,\"y\"\r\n", "'1','x'\n'2','y'\n", "", 0},
		{"cr inside quotes", newTable, "--csv", "a,b\n1,\"x\r\n\"\n", "'1',unistr('x\\u000d\\u000a')\n", "", 0},
		{"inch mark", newTable, "--csv", "a,b\n5\" pipe,x\n6\" pipe,y\n", "'5\" pipe','x'\n'6\" pipe','y'\n", "", 0},
		{"byte order mark", newTable, "--csv", "\xef\xbb\xbfa,b\n1,2\n", "'1','2'\n", "", 0},
		{"last field quoted empty", oldTable, "--csv", "1,2\n3,\"\"", "'1','2'\n'3',''\n", "", 0},
		{"ascii has no quotes", newTable, "--ascii", "a\x1fb\x1e\"x\x1f3\x1e", "'\"x','3'\n", "", 0},
		{"short and long rows", oldTable, "--csv", "1\n2,3,4\n", "'1',NULL\n'2','3'\n", "F:1: expected 2 columns but found 1", 0},
		{"refused row", oldTable, "--csv", "1,2\n1,3\n4,5\n", "'1','2'\n'4','5'\n", "F:2: INSERT failed: UNIQUE", 1},
		{"empty file", newTable, "--csv", "", "", "F: empty file", 1},
	} {
		dir := t.TempDir()
		db, f := filepath.Join(dir, "a.db"), filepath.Join(dir, "f")
		if err := os.WriteFile(f, []byte(c.data), 0o600); err != nil {
			t.Fatal(err)
		}
		if c.setup != "" {
			run(t, []string{db, c.setup}, "")
		}
		_, errs, code := run(t, []string{db, ".import " + c.opt + " " + f + " t"}, "")
		if code != c.code || !strings.Contains(errs, strings.ReplaceAll(c.errs, "F", f)) || c.errs == "" && errs != "" {
			t.Errorf("%s: code %d, stderr %q", c.name, code, errs)
		}
		if out, _, _ := run(t, []string{db, ".mode insert x", "select a, b from t"}, ""); c.want != "" &&
			strings.NewReplacer("INSERT INTO x VALUES(", "", ");\n", "\n").Replace(out) != c.want {
			t.Errorf("%s: rows %q, want %q", c.name, out, c.want)
		}
	}
}

// TestImportInsideTransaction leaves the caller's transaction open.
func TestImportInsideTransaction(t *testing.T) {
	f := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(f, []byte("1\n2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errs, _ := run(t, []string{":memory:", "create table t(a)", "begin", ".import " + f + " t", "rollback", "select count(*) from t"}, "")
	if out != "0\n" || errs != "" {
		t.Fatalf("out %q, stderr %q", out, errs)
	}
}
