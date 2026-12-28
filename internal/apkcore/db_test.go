package apkcore

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWriteInstalledKeepsOneEntryPerName is the regression for 24.11.2026: a
// downgrade appended the new entry and left the old one, so the database held
// three P: lines for one package and every report counted it three times.
func TestWriteInstalledKeepsOneEntryPerName(t *testing.T) {
	root := t.TempDir()
	pkgs := []*Installed{
		{Name: "rotest", Version: "1.0.0-r0"},
		{Name: "anderes", Version: "1.0.0-r0"},
		{Name: "rotest", Version: "2.0.0-r0"},
	}
	if err := WriteInstalled(root, pkgs); err != nil {
		t.Fatal(err)
	}
	got, err := ReadInstalled(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%d Eintraege, erwartet 2: %+v", len(got), got)
	}
	if got[0].Name != "rotest" || got[0].Version != "2.0.0-r0" {
		t.Fatalf("der letzte Stand muss gewinnen: %+v", got[0])
	}
	body, _ := os.ReadFile(filepath.Join(root, "lib/apk/db/installed"))
	if n := len(splitLines(body, "P:rotest")); n != 1 {
		t.Fatalf("P:rotest kommt %d mal vor", n)
	}
}

// TestDatabaseKeepsWhatApkWrote: the record is apk's own shape (alpine:3.24). A
// directory line carries several files, modes are octal and unknown fields stay.
// Before, a rewrite kept one file per directory and turned 755 into 1363.
func TestDatabaseKeepsWhatApkWrote(t *testing.T) {
	const record = `C:Q1Hg8ExlQOV/FmrvpoAJ01kmV8BzM=
P:probe
V:1.0-r0
A:x86_64
S:4686
I:14384
D:so:libc.musl-x86_64.so.1
i:busybox=1.37.0-r31 libssl3
q:1000
F:etc
R:motd
Z:Q1SLkS9hBidUbPwwrw+XR0Whv3ww8=
R:shadow
a:0:42:640
Z:Q1ltrPIAW2zHeDiajsex2Bdmq3uqA=
F:tmp
M:0:0:1777
F:usr
F:usr/lib
R:libz.so.1
a:0:0:777
Z:Q1tB+V0rGZ237TINW/WVwfykixU6w=

`
	root := t.TempDir()
	path := InstalledPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		pkgs, err := ReadInstalled(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := WriteInstalled(root, pkgs); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != record {
		t.Fatalf("the database changed:\n%s", got)
	}
}

func splitLines(b []byte, want string) []string {
	var out []string
	for _, l := range splitBytes(b) {
		if string(l) == want {
			out = append(out, want)
		}
	}
	return out
}

func splitBytes(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			out = append(out, b[start:i])
			start = i + 1
		}
	}
	return out
}
