package sqlite3

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestDumpCanBeReadBack: names and values that need care survive .dump into a
// second database.
func TestDumpCanBeReadBack(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.db"), filepath.Join(dir, "b.db")
	setup := `create table "order"(a); insert into "order" values(1e999),(-1e999),(0.1+0.2),(x'00ff'),('it''s');` +
		`create table sqlitedata(a); insert into sqlitedata values(1);` +
		`create table my_shadow(a);` +
		`create table seq(id integer primary key autoincrement); insert into seq values(7);`
	if _, errs, code := run(t, []string{src, setup}, ""); code != 0 {
		t.Fatal(errs)
	}
	dump, errs, code := run(t, []string{src, ".dump"}, "")
	if code != 0 {
		t.Fatal(errs)
	}
	if _, errs, code := run(t, []string{dst}, dump); code != 0 {
		t.Fatalf("reading the dump back: %s", errs)
	}
	query := `select quote(a) from "order"; select a from sqlitedata; select id from seq; select name from sqlite_schema where name='my_shadow'`
	want, _, _ := run(t, []string{src, query}, "")
	if got, _, _ := run(t, []string{dst, query}, ""); got != want || !strings.Contains(got, "my_shadow") {
		t.Fatalf("got %q, want %q", got, want)
	}
	if out, _, _ := run(t, []string{src, ".tables"}, ""); !strings.Contains(out, "sqlitedata") || !strings.Contains(out, "my_shadow") {
		t.Errorf(".tables hides a user table: %q", out)
	}
	if out, _, _ := run(t, []string{src, ".dump order"}, ""); strings.Contains(out, "sqlite_sequence") {
		t.Errorf("a dump by name carries the sequence of another table: %q", out)
	}
	if out, _, code := run(t, []string{src, ".dump --data-only"}, ""); code == 0 || out != "" {
		t.Errorf("unknown .dump option: code %d, %q", code, out)
	}
}

// TestHeadersAreNotData: -header must not add a row of names to the modes
// that carry the names themselves.
func TestHeadersAreNotData(t *testing.T) {
	sql := "select 1 as a, 2 as \"b c\""
	for mode, want := range map[string]string{
		"json":         `[{"a":1,"b c":2}]` + "\n",
		"line":         "    a = 1\n  b c = 2\n",
		"insert order": `INSERT INTO "order"(a,"b c") VALUES(1,2);` + "\n",
		"html":         "<TR><TH>a</TH>\n<TH>b c</TH>\n</TR>\n<TR><TD>1</TD>\n<TD>2</TD>\n</TR>\n",
	} {
		out, _, code := run(t, []string{"-header", ":memory:", ".mode " + mode, sql}, "")
		if code != 0 || out != want {
			t.Errorf("%s: code %d\ngot  %q\nwant %q", mode, code, out, want)
		}
	}
}

// TestJSONIsAlwaysValid: infinities and bytes that are not UTF-8.
func TestJSONIsAlwaysValid(t *testing.T) {
	out, _, _ := run(t, []string{"-json", ":memory:", "select 1e999 a, cast(x'ff41c3a4c3' as text) b, char(127) c"}, "")
	if want := `[{"a":9.0e+999,"b":"\u00ffAä\u00c3","c":"\u007f"}]` + "\n"; out != want || !json.Valid([]byte(out)) {
		t.Fatalf("got %q, want %q", out, want)
	}
}
