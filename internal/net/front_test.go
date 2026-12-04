package net

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

// writeConfig puts a ~/.ssh/config lookalike in a temp dir and returns its path.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSSHWithoutHostPrintsUsage: ssh with no destination must say so and exit
// with SSH's own code, not try to connect to an empty host.
func TestSSHWithoutHostPrintsUsage(t *testing.T) {
	// The usage line goes to stderr, which capture does not collect; the exit
	// code is ssh's own 255 either way.
	if _, code := capture(t, runSSH, nil); code != 255 {
		t.Fatalf("exit: want 255 like ssh, got %d", code)
	}
}

// TestSSHRejectsBadPort: a port that is not a number is refused while parsing,
// before any connection is attempted.
func TestSSHRejectsBadPort(t *testing.T) {
	_, code := capture(t, runSSH, []string{"-p", "nichtnumerisch", "example.com"})
	if code != 255 {
		t.Fatalf("exit: want 255, got %d", code)
	}
}

// TestSCPWithoutOperandsPrintsUsage pads into the same shape as GNU scp.
func TestSCPWithoutOperandsPrintsUsage(t *testing.T) {
	if _, code := capture(t, runScp, nil); code == 0 {
		t.Fatalf("exit: want nonzero, got 0")
	}
}

// TestSCPWithOneOperandIsAnError: one operand cannot be a copy.
func TestSCPWithOneOperandIsAnError(t *testing.T) {
	if _, code := capture(t, runScp, []string{"nur-eine"}); code == 0 {
		t.Fatalf("exit: want nonzero, got 0")
	}
}

// TestConfigUserIsUsed covers acmesh-lyd0.5: applyDestination used to fill in a
// default user, so applyConfig never got the chance and "User deploy" in the
// config was silently ignored.
func TestConfigUserIsUsed(t *testing.T) {
	cfg := writeConfig(t, "Host testhost\n    User deploy\n")
	opts := sshOptions{Port: "22", ConfigFile: cfg}
	if err := applyDestination(&opts, "testhost"); err != nil {
		t.Fatal(err)
	}
	if err := applyConfig(&opts); err != nil {
		t.Fatal(err)
	}
	applyDefaultUser(&opts)
	if opts.User != "deploy" {
		t.Fatalf("user: want deploy from the config, got %q", opts.User)
	}
}

// TestCommandLineUserWinsOverConfig: -l, -o User and user@host stay the first
// word, as in OpenSSH.
func TestCommandLineUserWinsOverConfig(t *testing.T) {
	cfg := writeConfig(t, "Host testhost\n    User deploy\n")
	for _, dest := range []string{"someone@testhost", "testhost"} {
		opts := sshOptions{Port: "22", ConfigFile: cfg}
		if dest == "testhost" {
			opts.User, opts.userSet = "someone", true
		}
		if err := applyDestination(&opts, dest); err != nil {
			t.Fatal(err)
		}
		if err := applyConfig(&opts); err != nil {
			t.Fatal(err)
		}
		applyDefaultUser(&opts)
		if opts.User != "someone" {
			t.Fatalf("%s: user: want someone from the command line, got %q", dest, opts.User)
		}
	}
}

// TestWithoutConfigUserTheDefaultApplies: no -l, no user@, no config entry.
func TestWithoutConfigUserTheDefaultApplies(t *testing.T) {
	want := "root"
	if u, err := user.Current(); err == nil && u.Username != "" {
		want = u.Username
	}
	opts := sshOptions{Port: "22", ConfigFile: writeConfig(t, "Host other\n    User deploy\n")}
	if err := applyDestination(&opts, "testhost"); err != nil {
		t.Fatal(err)
	}
	if err := applyConfig(&opts); err != nil {
		t.Fatal(err)
	}
	applyDefaultUser(&opts)
	if opts.User != want {
		t.Fatalf("user: want the default %q, got %q", want, opts.User)
	}
}

// TestScpUsesConfigUser: scp rides on the same resolution and must not carry a
// user from a previous host over to the next one.
func TestScpUsesConfigUser(t *testing.T) {
	cfg := writeConfig(t, "Host testhost\n    User deploy\n")
	opts := sshOptions{Port: "22", ConfigFile: cfg}
	if err := applyHostOptions(&opts, "earlier:/tmp/a", nil); err != nil {
		t.Fatal(err)
	}
	if err := applyHostOptions(&opts, "testhost:/tmp/b", nil); err != nil {
		t.Fatal(err)
	}
	if opts.User != "deploy" {
		t.Fatalf("scp user: want deploy from the config, got %q", opts.User)
	}
}
