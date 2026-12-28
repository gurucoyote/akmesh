package sqlite3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCloneQuotedNames: the object name is found behind the CREATE keywords,
// not anywhere in the statement, and the source is left alone.
func TestCloneQuotedNames(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.db"), filepath.Join(dir, "b.db")
	run(t, []string{src, `create table "my t"(a); insert into "my t" values(1); create table E(a); insert into E values(2);` +
		`create unique index A on E(a); create view V as select * from "my t"; create trigger "t r" after insert on E begin select 1; end`}, "")
	before, _, _ := run(t, []string{src, ".schema"}, "")
	if _, errs, code := run(t, []string{src, ".clone " + dst}, ""); code != 0 || errs != "" {
		t.Fatalf("code %d: %s", code, errs)
	}
	if after, _, _ := run(t, []string{src, ".schema"}, ""); after != before {
		t.Errorf("the source changed: %q", after)
	}
	if got, _, _ := run(t, []string{dst, ".schema"}, ""); got != before {
		t.Errorf("clone schema %q, want %q", got, before)
	}
	if got, _, _ := run(t, []string{dst, `select * from V; select * from E`}, ""); got != "1\n2\n" {
		t.Errorf("clone rows %q", got)
	}
}

// TestRestoreFromMissingFile keeps the database.
func TestRestoreFromMissingFile(t *testing.T) {
	dir := t.TempDir()
	db, missing := filepath.Join(dir, "a.db"), filepath.Join(dir, "missing.db")
	run(t, []string{db, "create table t(a); insert into t values(7)"}, "")
	if _, errs, code := run(t, []string{db, ".restore " + missing}, ""); code == 0 || !strings.Contains(errs, "missing.db") {
		t.Errorf("code %d, %q", code, errs)
	}
	if out, _, _ := run(t, []string{db, "select a from t"}, ""); out != "7\n" {
		t.Errorf("rows are gone: %q", out)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("an empty file was created")
	}
}

// TestBackupNamedSchema: ".backup DB FILE" copies DB, not main.
func TestBackupNamedSchema(t *testing.T) {
	dir := t.TempDir()
	other, out := filepath.Join(dir, "x.db"), filepath.Join(dir, "out.db")
	run(t, []string{":memory:", "create table m(a)", "attach '" + other + "' as x", "create table x.u(b)", ".backup x " + out}, "")
	if got, _, _ := run(t, []string{out, ".tables"}, ""); got != "u\n" {
		t.Errorf("backup of x holds %q", got)
	}
	if got, errs, _ := run(t, []string{":memory:", "attach ':memory:' as y", ".restore y " + out, "select name from y.sqlite_schema", ".tables"}, ""); got != "u\n" {
		t.Errorf("restore into y: %q %s", got, errs)
	}
	if _, _, code := run(t, []string{":memory:", ".backup --append " + out}, ""); code == 0 {
		t.Error("an unknown option was ignored")
	}
}
