package apkscript

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func run(t *testing.T, body string, root string) (string, string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(Script{Kind: ".post-install", Body: []byte(body), Package: "scprog", Version: "1.0.0-r0"}, root, &out, &errb)
	return out.String(), errb.String(), err
}

// TestPathsLandInTheRoot is the core promise: a script may use "/etc/foo" and
// the file appears in the target root, not on the host.
func TestPathsLandInTheRoot(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "etc/scprog"), 0o755)
	if _, _, err := run(t, "cd /etc/scprog\necho hallo > /etc/scprog/marke.txt\necho zweite > marke2.txt\n", root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc/scprog/marke2.txt")); err != nil {
		t.Fatalf("relative Datei nicht im Zielbaum: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "etc/scprog/marke.txt"))
	if err != nil {
		t.Fatalf("Datei liegt nicht im Zielbaum: %v", err)
	}
	if strings.TrimSpace(string(got)) != "hallo" {
		t.Fatalf("Inhalt: %q", got)
	}
	if _, err := os.Stat("/etc/scprog/marke.txt"); err == nil {
		t.Fatal("Skript hat auf dem Host geschrieben")
	}
}

// TestVersionIsFirstArgument: apk passes the package version as $1.
func TestVersionIsFirstArgument(t *testing.T) {
	root := t.TempDir()
	if _, _, err := run(t, "echo \"v=$1 name=$PKG_NAME\" > /v.txt\n", root); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "v.txt"))
	if strings.TrimSpace(string(got)) != "v=1.0.0-r0 name=scprog" {
		t.Fatalf("Argumente: %q", got)
	}
}

// TestNoWayOutOfTheRoot: ".." ends at the root and links count from it, as in a
// chroot. Quoted and computed paths used to reach the host.
func TestNoWayOutOfTheRoot(t *testing.T) {
	host, root := t.TempDir(), filepath.Join(t.TempDir(), "root")
	os.MkdirAll(filepath.Join(root, "etc"), 0o755)
	os.WriteFile(filepath.Join(root, "etc/passwd"), []byte("target\n"), 0o644)
	os.WriteFile(filepath.Join(host, "f"), []byte("host\n"), 0o644)
	if err := os.Symlink(host, filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	for body, want := range map[string]string{
		"read l < ../../etc/passwd; echo $l":                   "target",
		"read l < '/etc/passwd'; echo $l":                      "target",
		"cd /; cd ../..; read l < etc/passwd; echo $l":         "target",
		"[ -e '" + host + "/f' ] || echo no":                   "no",
		"[ -e /link/f ] || echo no":                            "no",
		"d=/et; for f in \"${d}c\"/*; do echo $f; done":        "/etc/passwd",
		"cd '" + host + "' 2>/dev/null || echo no":             "no",
		"mkdir -p /x; cd \"/etc\"; echo new > made; echo $PWD": "/etc",
	} {
		out, errText, err := run(t, body, root)
		if got := strings.TrimSpace(out); got != want {
			t.Errorf("%s: %q %q %v, want %q", body, got, errText, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "etc/made")); err != nil {
		t.Error(err)
	}
}

// TestTextStaysText: the root prefix does not leak into what a script writes.
func TestTextStaysText(t *testing.T) {
	root := t.TempDir()
	if _, _, err := run(t, "shell=/bin/ash\necho /bin/sh $shell > /etc/shells\n", root); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "etc/shells")); string(got) != "/bin/sh /bin/ash\n" {
		t.Fatalf("%q", got)
	}
}

// TestOwnToolGetsMappedPaths: what one of our tools gets for the script's words.
func TestOwnToolGetsMappedPaths(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "etc"), 0o755)
	os.WriteFile(filepath.Join(root, "etc/f"), nil, 0o644)
	os.Symlink("/run", filepath.Join(root, "var"))
	defer func() { OwnTool = nil }()
	var got, dir string
	OwnTool = func(name string, args []string, d string, _ io.Reader, _, _ io.Writer) (int, bool) {
		got, dir = strings.ReplaceAll(strings.Join(args, " "), root, "R"), strings.ReplaceAll(d, root, "R")
		return 0, true
	}
	for body, want := range map[string]string{
		`rm -f '/etc/x'`:                "-f R/etc/x",
		`cd /etc; rm x ../../../y`:      "x R/y",
		`rm /var/pid var/pid`:           "R/run/pid R/run/pid",
		`ln -sf /usr/lib/a /usr/bin/a`:  "-sf /usr/lib/a R/usr/bin/a",
		`sed -i '/^x/d' /etc/f`:         "-i /^x/d R/etc/f",
		`cp --target-directory=/etc /a`: "--target-directory=R/etc R/a",
		`basename /usr/x`:               "/usr/x",
	} {
		if _, errText, err := run(t, body, root); err != nil || got != want {
			t.Errorf("%s: got %q (%q %v), want %q", body, got, errText, err, want)
		}
		if strings.HasPrefix(body, "cd /etc") && dir != "R/etc" {
			t.Errorf("%s ran in %s", body, dir)
		}
	}
}

// TestFailureIsReported: a failing script must not look like success.
func TestFailureIsReported(t *testing.T) {
	root := t.TempDir()
	if _, _, err := run(t, "echo egal\nexit 3\n", root); err == nil {
		t.Fatal("Exit 3 wurde verschluckt")
	}
}

// TestMissingExternalCommandSaysWhy: the message must name the reason and the way
// out, whether the tree lacks the program or only root could run it.
func TestMissingExternalCommandSaysWhy(t *testing.T) {
	root := t.TempDir()
	check := func(reason string) {
		t.Helper()
		_, errText, err := run(t, "ldconfig\n", root)
		if err == nil {
			t.Fatal("fehlendes Binary nicht gemeldet")
		}
		if !strings.Contains(errText, "--no-scripts") || !strings.Contains(errText, reason) {
			t.Fatalf("Hinweis fehlt: %q", errText)
		}
	}
	if runtime.GOOS == "windows" {
		check("not supported on Windows")
		return
	}
	check("not in the target root's PATH")
	if os.Geteuid() == 0 {
		return // root runs it in a chroot
	}
	os.MkdirAll(filepath.Join(root, "sbin"), 0o755)
	os.WriteFile(filepath.Join(root, "sbin/ldconfig"), nil, 0o755)
	check("needs root")
}
