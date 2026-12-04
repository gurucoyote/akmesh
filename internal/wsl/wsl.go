// Package wsl talks to the Windows Subsystem for Linux: which distributions are
// registered, how to start a command inside one, and how to import or remove
// one. Nothing here is platform-tagged, so a test can drive the whole package
// with a stub script where wsl.exe would be - the same way the winget code does.
package wsl

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

// command is the program name, a variable so a test can put a stub there.
var command = "wsl.exe"

// SetCommandForTest points the package at a stub script and returns the way back.
// The tests for the commands live in another package, and a stub is the only way
// to check what these calls look like without a Windows host.
func SetCommandForTest(path string) (restore func()) {
	old := command
	command = path
	return func() { command = old }
}

// Distro is one line of "wsl.exe -l -v".
type Distro struct {
	Name    string
	State   string
	Version int
	Default bool
}

// Available reports whether the subsystem can be used at all. A machine without
// WSL, or with the feature switched off, fails here and not somewhere deeper.
func Available() error {
	if _, err := exec.LookPath(command); err != nil {
		return fmt.Errorf("wsl.exe is not available on this machine (%v)", err)
	}
	var out, errb bytes.Buffer
	c := exec.Command(command, "-l", "-q")
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(decode(errb.Bytes()))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("wsl.exe cannot list distributions: %s", msg)
	}
	return nil
}

// decode reads wsl.exe's output. The tool writes UTF-16LE, so every ASCII letter
// comes with a NUL byte next to it; some builds answer in the console code page
// instead, which this leaves alone.
func decode(b []byte) string {
	if !bytes.ContainsRune(b, 0) {
		return string(b)
	}
	var sb strings.Builder
	for i := 0; i+1 < len(b); i += 2 {
		r := rune(b[i]) | rune(b[i+1])<<8
		if r == 0 {
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// List parses "wsl.exe -l -v": a header line, then one line per distribution,
// the default one marked with a star in the first column.
func List() ([]Distro, error) {
	var out, errb bytes.Buffer
	c := exec.Command(command, "-l", "-v")
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(decode(errb.Bytes()))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("wsl.exe -l -v: %s", msg)
	}
	return parseList(decode(out.Bytes())), nil
}

func parseList(text string) []Distro {
	var out []Distro
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		d := Distro{}
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == "*" {
			d.Default = true
			fields = fields[1:]
		}
		if len(fields) == 0 {
			continue
		}
		// The header says NAME STATE VERSION; anything with a numeric last
		// field is a distribution.
		version, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil {
			continue
		}
		d.Name = fields[0]
		d.Version = version
		if len(fields) >= 3 {
			d.State = strings.Join(fields[1:len(fields)-1], " ")
		}
		out = append(out, d)
	}
	return out
}

// Names is the short form: just the distribution names, for messages.
func Names() ([]string, error) {
	ds, err := List()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(ds))
	for i, d := range ds {
		names[i] = d.Name
	}
	return names, nil
}

// Registered reports whether a distribution of that name exists.
func Registered(name string) (bool, error) {
	names, err := Names()
	if err != nil {
		return false, err
	}
	for _, n := range names {
		if strings.EqualFold(n, name) {
			return true, nil
		}
	}
	return false, nil
}

// Resolve picks the distribution to use: the one the caller named, otherwise a
// registered "akmesh", otherwise an error that lists what is there. A silent
// choice is a wrong choice - the caller may be about to put files into it.
func Resolve(explicit string) (string, error) {
	if explicit != "" {
		ok, err := Registered(explicit)
		if err != nil {
			return "", err
		}
		if !ok {
			names, _ := Names()
			return "", fmt.Errorf("no WSL distribution named %q; registered: %s", explicit, listOrNone(names))
		}
		return explicit, nil
	}
	ok, err := Registered("akmesh")
	if err != nil {
		return "", err
	}
	if ok {
		return "akmesh", nil
	}
	names, _ := Names()
	return "", fmt.Errorf("no akmesh distribution in WSL; registered: %s\ncreate one with: akmesh wsl install", listOrNone(names))
}

func listOrNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// Run starts a command inside a distribution and hands the three streams through.
// The exit code is the one the Linux side ended with.
func Run(distro, user string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	argv := []string{"-d", distro, "-u", user, "--"}
	argv = append(argv, args...)
	return run(argv, stdin, stdout, stderr)
}

func run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	exe, err := exec.LookPath(command)
	if err != nil {
		fmt.Fprintf(stderr, "wsl: cannot start %s: %v\n", command, err)
		return 127
	}
	c := exec.Command(exe, argv...)
	c.Stdin, c.Stdout, c.Stderr = stdin, stdout, stderr
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		fmt.Fprintf(stderr, "wsl: %v\n", err)
		return 1
	}
	return 0
}

// Import takes a rootfs tar and registers it as a new distribution.
func Import(name, dir, tar string, version int, stdout, stderr io.Writer) int {
	return run([]string{"--import", name, dir, tar, "--version", strconv.Itoa(version)}, nil, stdout, stderr)
}

// Unregister deletes a distribution, its VHD included.
func Unregister(name string, stdout, stderr io.Writer) int {
	return run([]string{"--unregister", name}, nil, stdout, stderr)
}

// SetDefault marks a distribution as the one a bare "wsl" starts.
func SetDefault(name string, stdout, stderr io.Writer) int {
	return run([]string{"--set-default", name}, nil, stdout, stderr)
}

// Terminate stops a distribution's processes. It is what makes /etc/wsl.conf take
// effect after an import: the file is read when the distribution starts.
func Terminate(name string, stdout, stderr io.Writer) int {
	return run([]string{"--terminate", name}, nil, stdout, stderr)
}
