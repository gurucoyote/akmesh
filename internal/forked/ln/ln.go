// Copyright 2016-2017 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76, cmds/core/ln/ln.go.
// The rest of this file is the upstream source and keeps its copyright.
//
// Local changes, all of them for agent compatibility (acmesh-kf91):
//   - package main and main() became package ln and Run(args, stdin, stdout,
//     stderr), so the binary's dispatcher can call it;
//   - the flag package is gone: it refused -sf and -sv, the spelling every man
//     page uses. Short flags may now be bundled (-sfv), and the long GNU names
//     (--symbolic, --force, --verbose, --relative, --no-dereference,
//     --target-directory) are understood;
//   - -v prints "link -> target" like GNU, not %q-quoted;
//   - a missing operand and an unknown option print the usage and exit 2
//     (upstream logged and kept going);
//   - -r without -s is refused before anything is touched, and -r no longer
//     chdirs the whole process: in a multicall binary that would move the cwd
//     for every later command;
//   - -i reads from the given stdin and asks on stdout.

package ln

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type config struct {
	symlink  bool
	verbose  bool
	force    bool
	nondir   bool
	prompt   bool
	logical  bool
	physical bool
	relative bool
	noDeref  bool
	dirtgt   string
}

const usageText = `usage: ln [-sfivrnT] [-L|-P] [-t DIR] TARGET... [LINK]
  -s, --symbolic        make symbolic links instead of hard links
  -f, --force           remove existing destination files
  -i, --interactive     ask before removing an existing destination
  -v, --verbose         print each link as "link -> target"
  -r, --relative        with -s: link relative to the link's directory
  -t, --target-directory=DIR  put every link into DIR
  -n, --no-dereference  treat LINK as a normal name if it is a symlink to a directory
  -T, --no-target-directory   treat LINK as a normal name, never a directory
  -L, --logical         follow a symlink target
  -P, --physical        link the symlink itself (hard links)
`

// parse reads the options and returns the operands. Short flags may be bundled,
// which is the whole point of the fork.
func parse(args []string, conf *config) ([]string, error) {
	var operands []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return append(operands, args[i+1:]...), nil
		case a == "--help":
			return nil, errHelp
		case strings.HasPrefix(a, "--"):
			name, value, hasValue := strings.Cut(a[2:], "=")
			switch name {
			case "symbolic", "force", "verbose", "interactive", "relative", "logical", "physical", "no-target-directory", "no-dereference":
				if hasValue {
					return nil, fmt.Errorf("option --%s takes no argument", name)
				}
				setLong(conf, name)
			case "target-directory":
				if !hasValue {
					i++
					if i >= len(args) {
						return nil, errors.New("option --target-directory needs an argument")
					}
					value = args[i]
				}
				conf.dirtgt = value
			default:
				return nil, fmt.Errorf("unrecognized option --%s", name)
			}
		case len(a) > 1 && a[0] == '-' && a != "-":
			for j := 1; j < len(a); j++ {
				switch c := a[j]; c {
				case 's':
					conf.symlink = true
				case 'f':
					conf.force = true
				case 'v':
					conf.verbose = true
				case 'i':
					conf.prompt = true
				case 'r':
					conf.relative = true
				case 'n':
					conf.noDeref = true
				case 'T':
					conf.nondir = true
				case 'L':
					conf.logical = true
				case 'P':
					conf.physical = true
				case 't':
					rest := a[j+1:]
					if rest == "" {
						i++
						if i >= len(args) {
							return nil, errors.New("option requires an argument -- 't'")
						}
						rest = args[i]
					}
					conf.dirtgt = rest
					j = len(a) // the rest of the cluster belongs to -t
				default:
					return nil, fmt.Errorf("invalid option -- '%c'", c)
				}
			}
		default:
			operands = append(operands, a)
		}
	}
	return operands, nil
}

func setLong(conf *config, name string) {
	switch name {
	case "symbolic":
		conf.symlink = true
	case "force":
		conf.force = true
	case "verbose":
		conf.verbose = true
	case "interactive":
		conf.prompt = true
	case "relative":
		conf.relative = true
	case "logical":
		conf.logical = true
	case "physical":
		conf.physical = true
	case "no-target-directory":
		conf.nondir = true
	case "no-dereference":
		conf.noDeref = true
	}
}

// errHelp is returned by parse for --help: the caller prints the usage and
// reports success.
var errHelp = errors.New("help")

// exists reports whether the name is already taken. A broken symlink counts:
// ln must not replace it silently.
func exists(fname string) bool {
	_, err := os.Lstat(fname)
	return err == nil || !os.IsNotExist(err)
}

// evalArgs picks the operands apart: with -t or a single operand every operand
// is a target; otherwise the last one is the link name, unless it is a directory,
// which then takes the links.
func (conf *config) evalArgs(args []string) (targets []string, linkName string) {
	if conf.dirtgt != "" || len(args) <= 1 {
		return args, ""
	}
	targets = args[:len(args)-1]
	last := args[len(args)-1]
	stat := os.Stat
	if conf.noDeref {
		stat = os.Lstat
	}
	if fi, err := stat(last); !conf.nondir && err == nil && fi.IsDir() {
		conf.dirtgt = last
	} else {
		linkName = last
	}
	return targets, linkName
}

// relLink is the target as seen from the link's directory, which is what -r is
// for. The link name itself is never shortened here, so no chdir is needed.
// Both directories are resolved: seen through a symlink, ".." is another place.
func relLink(target, linkName string) (string, error) {
	dir, err := realPath(filepath.Dir(linkName))
	if err != nil {
		return "", err
	}
	abs, err := realPath(target)
	if err != nil {
		return "", err
	}
	return filepath.Rel(dir, abs)
}

// realPath resolves the symlinks in the part of the path that exists.
func realPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real, nil
	}
	parent := filepath.Dir(abs)
	if parent == abs {
		return abs, nil
	}
	if parent, err = realPath(parent); err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(abs)), nil
}

// sameName reports whether both paths are one directory entry; linking it to
// itself would destroy the file.
func sameName(a, b string) bool {
	if filepath.Base(a) != filepath.Base(b) {
		return false
	}
	da, errA := os.Stat(filepath.Dir(a))
	db, errB := os.Stat(filepath.Dir(b))
	return errA == nil && errB == nil && os.SameFile(da, db)
}

// replace puts the new link under a temporary name and renames it over the old
// file, so a link that cannot be made leaves the old file alone.
func replace(linkFunc func(string, string) error, to, link string) error {
	for i := 0; ; i++ {
		tmp := filepath.Join(filepath.Dir(link), fmt.Sprintf(".ln%d.%d", os.Getpid(), i))
		err := linkFunc(to, tmp)
		if errors.Is(err, os.ErrExist) && i < 100 {
			continue
		}
		if err != nil {
			return err
		}
		err = os.Rename(tmp, link)
		// rename(2) does nothing when both names are one file already.
		os.Remove(tmp)
		return err
	}
}

func (conf config) ask(stdin io.Reader, stdout io.Writer, name string) bool {
	fmt.Fprintf(stdout, "ln: overwrite '%s'? ", name)
	answer, err := bufio.NewReader(stdin).ReadString('\n')
	return err == nil && len(answer) > 0 && (answer[0] == 'y' || answer[0] == 'Y')
}

// run makes the links and returns the exit status.
func (conf config) run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 && conf.dirtgt == "" {
		fmt.Fprintf(stderr, "ln: missing file operand\n%s", usageText)
		return 2
	}
	if conf.relative && !conf.symlink {
		fmt.Fprintf(stderr, "ln: cannot do -r without -s\n")
		return 1
	}

	linkFunc := os.Link
	if conf.symlink {
		linkFunc = os.Symlink
	}

	status := 0
	targets, linkName := conf.evalArgs(args)
	if len(targets) > 1 && linkName != "" {
		fmt.Fprintf(stderr, "ln: target '%s': Not a directory\n", linkName)
		return 1
	}
	for _, target := range targets {
		link := linkName
		if link == "" {
			link = filepath.Base(target)
		}
		if conf.dirtgt != "" {
			link = filepath.Join(conf.dirtgt, filepath.Base(link))
		}

		makeLink := linkFunc
		if exists(link) && (conf.force || conf.prompt && conf.ask(stdin, stdout, link)) {
			if sameName(target, link) {
				fmt.Fprintf(stderr, "ln: '%s' and '%s' are the same file\n", target, link)
				status = 1
				continue
			}
			makeLink = func(to, link string) error { return replace(linkFunc, to, link) }
		}

		to := target
		if conf.logical {
			if resolved, err := filepath.EvalSymlinks(target); err == nil {
				to = resolved
			}
		}
		if conf.relative {
			rel, err := relLink(to, link)
			if err != nil {
				fmt.Fprintf(stderr, "ln: %v\n", err)
				status = 1
				continue
			}
			to = rel
		}

		if err := makeLink(to, link); err != nil {
			fmt.Fprintf(stderr, "ln: failed to create link '%s': %v\n", link, err)
			status = 1
			continue
		}
		if conf.verbose {
			fmt.Fprintf(stdout, "%s -> %s\n", link, to)
		}
	}
	return status
}

// Run is the entry point the dispatcher and cmd/ln call.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var conf config
	operands, err := parse(args, &conf)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "ln: %v\n%s", err, usageText)
		return 2
	}
	return conf.run(operands, stdin, stdout, stderr)
}
