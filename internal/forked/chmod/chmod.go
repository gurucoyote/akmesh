// Copyright 2016-2020 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// chmod changes mode bits (e.g. permissions) of a file.
//
// Synopsis:
//
//	chmod MODE FILE...
//
// Description:
//
//	MODE is a three character octal value or a string like a=rwx
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76, cmds/core/chmod/chmod.go.
// The rest of this file is the upstream source and keeps its copyright. The
// copy includes the patch scripts/patch-uroot.sh applies in the checkout
// (missing mode class defaults to "a", so +x works) - a fork must not lose it.
//
// Local changes:
//   - package chmod and Run(args, stdin, stdout, stderr) instead of main();
//   - no flag package: -R/-r, -v and -c are read by an own parser, because the
//     flag package only knew --recursive and --reference and refused the GNU
//     spellings agents type;
//   - -v and -c print the mode change in GNU's wording;
//   - a recursive walk reports the failing path and keeps going (exit 1), and
//     a missing operand prints the usage with exit 1, as GNU does.
package chmod

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gurucoyote/akmesh/internal/ls"
)

const usage = "chmod: chmod [mode] filepath"

var (
	errBadUsage = errors.New(usage)
	// errReported: the message is out already, only the exit status is left.
	errReported = errors.New("some files could not be changed")
)

func usageText(w io.Writer) {
	fmt.Fprintln(w, "usage: chmod [-R] [-v|-c] [--reference FILE] MODE FILE...")
}

// tryText is the hint GNU prints after an error. Agents read it, so it is the
// same wording, not our own.
func tryText(w io.Writer) {
	fmt.Fprintln(w, "Try 'chmod --help' for more information.")
}

type cmd struct {
	stderr    io.Writer
	stdout    io.Writer
	reference string
	recursive bool
	verbose   bool
	changed   bool
}

func command(stdin io.Reader, stdout, stderr io.Writer, recursive, verbose, changedOnly bool, reference string) *cmd {
	return &cmd{
		stderr:    stderr,
		stdout:    stdout,
		recursive: recursive,
		verbose:   verbose,
		changed:   changedOnly,
		reference: reference,
	}
}

func changeMode(path string, change modeChange) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	mode := modeBits(uint64(change(ls.UnixPerm(info.Mode()), info.IsDir())))
	if err := os.Chmod(path, mode); err != nil {
		return err
	}
	return recordMode(path, mode)
}

// modeBits translates an octal mode the way the shell and GNU chmod spell it
// (0755, 4755, 2755, 1777) into the bit layout Go uses, where setuid, setgid and
// the sticky bit live above the nine permission bits.
func modeBits(v uint64) os.FileMode {
	m := os.FileMode(v & 0o777)
	if v&0o4000 != 0 {
		m |= os.ModeSetuid
	}
	if v&0o2000 != 0 {
		m |= os.ModeSetgid
	}
	if v&0o1000 != 0 {
		m |= os.ModeSticky
	}
	return m
}

// modeChange computes the new permission word from the old one.
type modeChange func(old uint32, isDir bool) uint32

const setIDs = 0o6000

// parseMode reads a mode operand: octal, or clauses like "u+x,go-w", "a=rX",
// "g=u". A change starts from the present mode, so the bits it does not name
// stay as they are, setuid, setgid and sticky included.
func parseMode(text string) (modeChange, error) {
	if octval, err := strconv.ParseUint(text, 8, 32); err == nil {
		// akmesh: 4755 is what "make su setuid" looks like, and GNU accepts it.
		// Refusing anything above 0777 made a setuid bit impossible to set.
		if octval > 0o7777 {
			return nil, fmt.Errorf("%w: invalid octal value %0o. Value should be less than or equal to 07777", strconv.ErrRange, octval)
		}
		return func(old uint32, isDir bool) uint32 {
			if isDir && len(text) < 5 {
				// GNU: "chmod 755 dir" does not take setgid away.
				return uint32(octval) | old&setIDs
			}
			return uint32(octval)
		}, nil
	}

	var changes []modeChange
	for clause := range strings.SplitSeq(text, ",") {
		n := strings.IndexAny(clause, "+-=")
		if n < 0 {
			return nil, fmt.Errorf("invalid mode: '%s'", text)
		}
		var affected uint32
		for _, c := range clause[:n] {
			switch c {
			case 'u':
				affected |= 0o4700
			case 'g':
				affected |= 0o2070
			case 'o':
				affected |= 0o1007
			case 'a':
				affected |= 0o7777
			default:
				return nil, fmt.Errorf("invalid mode: '%s'", text)
			}
		}
		allowed := uint32(0o7777)
		if n == 0 {
			// Without a class it is "a", but the umask holds back its bits.
			affected = 0o7777
			allowed &^= umask()
		}
		for rest := clause[n:]; rest != ""; {
			op := rest[0]
			rest = rest[1:]
			end := strings.IndexAny(rest, "+-=")
			if end < 0 {
				end = len(rest)
			}
			perms := rest[:end]
			rest = rest[end:]
			if strings.Trim(perms, "rwxXst") != "" && perms != "u" && perms != "g" && perms != "o" {
				return nil, fmt.Errorf("invalid mode: '%s'", text)
			}
			changes = append(changes, func(old uint32, isDir bool) uint32 {
				bits := permBits(perms, old, isDir) & affected & allowed
				switch op {
				case '+':
					return old | bits
				case '-':
					return old &^ bits
				}
				keep := ^affected
				if isDir && !strings.Contains(perms, "s") {
					keep |= setIDs
				}
				return old&keep | bits
			})
		}
	}
	return func(old uint32, isDir bool) uint32 {
		for _, change := range changes {
			old = change(old, isDir)
		}
		return old
	}, nil
}

// permBits is what a permission list stands for, for all three classes.
func permBits(perms string, old uint32, isDir bool) uint32 {
	var bits uint32
	for _, c := range perms {
		switch c {
		case 'r':
			bits |= 0o444
		case 'w':
			bits |= 0o222
		case 'x':
			bits |= 0o111
		case 'X':
			if isDir || old&0o111 != 0 {
				bits |= 0o111
			}
		case 's':
			bits |= setIDs
		case 't':
			bits |= 0o1000
		case 'u':
			bits |= old >> 6 & 7 * 0o111
		case 'g':
			bits |= old >> 3 & 7 * 0o111
		case 'o':
			bits |= old & 7 * 0o111
		}
	}
	return bits
}

func (c *cmd) run(args ...string) error {
	if len(args) < 1 {
		return errBadUsage
	}

	if len(args) < 2 && c.reference == "" {
		return errBadUsage
	}

	var (
		change   modeChange
		fileList []string
	)

	if c.reference != "" {
		fi, err := os.Stat(c.reference)
		if err != nil {
			return fmt.Errorf("bad reference file: %w", err)
		}
		want := ls.UnixPerm(fi.Mode())
		change = func(uint32, bool) uint32 { return want }
		fileList = args
	} else {
		var err error
		if change, err = parseMode(args[0]); err != nil {
			return err
		}
		fileList = args[1:]
	}

	var finalErr error
	one := func(path string, err error) {
		if err == nil {
			err = c.changeOne(path, change)
		}
		if err != nil {
			finalErr = errReported
			fmt.Fprintln(c.stderr, "chmod:", err)
		}
	}

	for _, name := range fileList {
		if !c.recursive {
			one(name, nil)
			continue
		}
		// The callback never returns an error: one file that fails must not
		// keep the rest of the tree from being changed.
		filepath.WalkDir(name, func(path string, d fs.DirEntry, err error) error {
			// WalkDir doesn't descend into symlinks but still reports
			// them, and os.Chmod follows them. Like GNU chmod, skip
			// any met during the traversal.
			if err == nil && path != name && d.Type()&fs.ModeSymlink == fs.ModeSymlink {
				return nil
			}
			one(path, err)
			return nil
		})
	}
	return finalErr
}

// changeOne changes one file and reports it for -v and -c.
func (c *cmd) changeOne(path string, change modeChange) error {
	before, _ := os.Stat(path)
	if err := changeMode(path, change); err != nil {
		return err
	}
	if before != nil && (c.verbose || c.changed) {
		after, err := os.Stat(path)
		if err == nil && (c.verbose || before.Mode() != after.Mode()) {
			describe(c.stdout, path, before.Mode(), after.Mode())
		}
	}
	return nil
}

// describe prints a mode the way GNU does in -v and -c:
//
//	mode of 'f.txt' changed from 0755 (rwxr-xr-x) to 0655 (rw-r-xr-x)
func describe(stdout io.Writer, path string, before, after os.FileMode) {
	// GNU prints "rwxr-xr-x", without the type character.
	perm := func(m os.FileMode) string { return ls.ModeString(m)[1:] }
	if before == after {
		fmt.Fprintf(stdout, "mode of '%s' retained as %04o (%s)\n", path, ls.UnixPerm(after), perm(after))
		return
	}
	fmt.Fprintf(stdout, "mode of '%s' changed from %04o (%s) to %04o (%s)\n",
		path, ls.UnixPerm(before), perm(before), ls.UnixPerm(after), perm(after))
}

// parse reads the switches GNU chmod knows in the form agents write them.
func parse(args []string) (rest []string, recursive, verbose, changedOnly bool, reference string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return append(rest, args[i+1:]...), recursive, verbose, changedOnly, reference, nil
		case a == "--recursive":
			recursive = true
		case a == "--verbose":
			verbose = true
		case a == "--changes":
			changedOnly = true
		case a == "--silent" || a == "--quiet":
			// nothing is printed for a failing file either; kept quiet
		case a == "--reference":
			if i+1 >= len(args) {
				return nil, false, false, false, "", errors.New("--reference needs a file")
			}
			i++
			reference = args[i]
		case strings.HasPrefix(a, "--reference="):
			reference = strings.TrimPrefix(a, "--reference=")
		case strings.HasPrefix(a, "-") && len(a) > 1 && a != "-r" && strings.Trim(a, "-+=,rwxXstugoa") == "":
			// "chmod -x file": a mode that takes something away, not an option.
			rest = append(rest, a)
		case strings.HasPrefix(a, "-") && len(a) > 1:
			for _, c := range a[1:] {
				switch c {
				case 'R', 'r':
					recursive = true
				case 'v':
					verbose = true
				case 'c':
					changedOnly = true
				case 'f':
					// -f silences the error messages; nothing else to do here
				default:
					return nil, false, false, false, "", fmt.Errorf("unknown option %q", "-"+string(c))
				}
			}
		default:
			rest = append(rest, a)
		}
	}
	return rest, recursive, verbose, changedOnly, reference, nil
}

// Run implements chmod for the akmesh dispatcher.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		usageText(stdout)
		return 0
	}
	rest, recursive, verbose, changedOnly, reference, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "chmod: %v\n", err)
		tryText(stderr)
		return 1
	}
	c := command(stdin, stdout, stderr, recursive, verbose, changedOnly, reference)
	if err := c.run(rest...); err != nil {
		if errors.Is(err, errBadUsage) {
			if len(rest) > 0 {
				fmt.Fprintf(stderr, "chmod: missing operand after '%s'\n", rest[0])
			} else {
				fmt.Fprintln(stderr, "chmod: missing operand")
			}
			tryText(stderr)
			return 1
		}
		if !errors.Is(err, errReported) {
			fmt.Fprintln(stderr, "chmod:", err)
			tryText(stderr)
		}
		return 1
	}
	return 0
}
