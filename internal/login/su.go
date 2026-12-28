//go:build !windows

package login

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// RunSu is su: verify the target user's password (unless the caller already is
// root), then run that user's shell in this process. An agent that needs one
// command as another user writes "su -c 'cmd' user"; the one-shot form is what
// su is used for here, not a lasting session (acmesh-a4d).
//
//	su [-] [-c COMMAND] [USER [ARG...]]
func RunSu(cmd string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	command := ""
	session := false
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-" || a == "-l" || a == "--login":
			session = true
		case a == "-c" || a == "--command":
			i++
			if i >= len(args) {
				fmt.Fprintln(stderr, "su: -c needs a command")
				return 1
			}
			command = args[i]
		case a == "--":
			rest = append(rest, args[i+1:]...)
			i = len(args)
		case len(a) > 1 && a[0] == '-':
			fmt.Fprintf(stderr, "su: unrecognized option '%s'\n", a)
			return 1
		default:
			rest = append(rest, a)
		}
	}
	name := "root"
	if len(rest) > 0 {
		name = rest[0]
	}
	acct, err := lookup(name)
	if err != nil {
		fmt.Fprintf(stderr, "su: %v\n", err)
		return 1
	}
	if getuid() != 0 {
		if err := authenticate(acct.Name, stdin, stderr); err != nil {
			fmt.Fprintf(stderr, "su: Authentication failure\n")
			return 1
		}
	}
	if err := setIDs(acct); err != nil {
		fmt.Fprintf(stderr, "su: %v\n", err)
		return 1
	}
	// The environment has to match the user; the directory changes only for a
	// login session, so "su -c 'cat file' user" finds the caller's file.
	os.Setenv("HOME", acct.Home)
	os.Setenv("USER", acct.Name)
	os.Setenv("LOGNAME", acct.Name)
	os.Setenv("SHELL", acct.Shell)
	argv := []string{acct.Shell}
	if session {
		if acct.Home != "" {
			_ = os.Chdir(acct.Home)
		}
		// A login shell is called with a leading dash in argv[0], which is how
		// it knows to read the profile files.
		argv[0] = "-" + filepath.Base(acct.Shell)
	}
	if command != "" {
		argv = append(argv, "-c", command)
	}
	if len(rest) > 1 {
		argv = append(argv, rest[1:]...)
	}
	// The shell replaces this process, so its exit status and the signals it
	// gets are its own.
	if err := execShell(acct.Shell, argv, os.Environ()); err != nil {
		fmt.Fprintf(stderr, "su: %v\n", err)
		return 1
	}
	return 0
}
