// Copyright 2013-2017 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// find finds files the way GNU find does it: start paths, then an expression
// built from predicates, operators and actions.
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76 (cmds/core/find,
// pkg/find); the licence above stays. The walk and the expression are new,
// because upstream has a flat list of matchers, no -o, no parentheses and no
// negation tree.
//
// Measured against GNU find 4.9 and kept:
//   - the start path is optional and defaults to ".";
//   - entries come in directory order, not sorted (acmesh-kgi);
//   - a path under the root "." keeps its "./" prefix, also for -exec {};
//   - -maxdepth 0 reports the root alone and does not descend;
//   - precedence ! > -a > -o, "(" ")" group, an action suppresses -print;
//   - a broken expression exits 2 with the usage line, an unreadable directory
//     or a failing -exec exits 1.
package find

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: find [PATH...] [EXPRESSION]")
	fmt.Fprintln(w, "  tests:      -name PAT -iname PAT -path PAT -ipath PAT -regex RE")
	fmt.Fprintln(w, "              -type f|d|l|s|p|c|b -size N[cwbkMG] -empty")
	fmt.Fprintln(w, "              -newer FILE -mtime N -mmin N -user NAME -group NAME")
	fmt.Fprintln(w, "              -perm [-]MODE -mode OCTAL")
	fmt.Fprintln(w, "  options:    -maxdepth N -mindepth N -depth -xdev -follow")
	fmt.Fprintln(w, "  actions:    -print -print0 -printf FORMAT -exec CMD {} ; -exec CMD {} +")
	fmt.Fprintln(w, "              -delete -quit")
	fmt.Fprintln(w, "  operators:  ! / -not, -a / -and (implied), -o / -or, ( )")
}

// entry is what the expression is evaluated against.
type entry struct {
	path  string // the path as printed: the start path as given, then the names
	name  string // base name
	depth int
	info  os.FileInfo
}

// runner carries the state of one find invocation.
type runner struct {
	out    io.Writer
	errOut io.Writer
	stdin  io.Reader
	opts   options
	now    time.Time
	quit   bool
	code   int
	dev    uint64
	hasDev bool
}

// batch collects the matches of one "-exec CMD {} +". Every such action has its
// own: "-name a -exec rm {} + -o -name b -exec ls {} +" must not mix them.
type batch struct {
	argv  []string
	paths []string
	size  int
}

// maxBatchBytes keeps a command line below the kernel's limit; 128 KiB is what
// GNU uses.
const maxBatchBytes = 128 << 10

// printf writes one entry formatted with -printf.
func (r *runner) printf(format string, e *entry) {
	fmt.Fprint(r.out, printfFormat(unescapeFormat(format), e))
}

func (r *runner) print(e *entry, nul bool) {
	if nul {
		fmt.Fprintf(r.out, "%s\x00", e.path)
		return
	}
	fmt.Fprintln(r.out, e.path)
}

// isEmpty is -empty: a zero-length file or a directory without entries.
func (r *runner) isEmpty(e *entry) bool {
	if e.info.IsDir() {
		f, err := os.Open(e.path)
		if err != nil {
			return false
		}
		defer f.Close()
		names, err := f.Readdirnames(1)
		return err != nil || len(names) == 0
	}
	return e.info.Mode().IsRegular() && e.info.Size() == 0
}

func (r *runner) delete(e *entry) bool {
	if e.path == "." {
		// No system can remove ".", and GNU skips it without a word.
		return true
	}
	if err := os.Remove(e.path); err != nil {
		fmt.Fprintf(r.errOut, "find: %v\n", err)
		r.code = 1
		return false
	}
	return true
}

// exec runs a command once per match, with {} replaced by the path. It is true
// when the command succeeded, so "-exec test ... ; -delete" deletes only what
// passed the test.
func (r *runner) exec(argv []string, e *entry) bool {
	replaced := make([]string, len(argv))
	for i, a := range argv {
		replaced[i] = strings.ReplaceAll(a, "{}", e.path)
	}
	err := r.command(replaced)
	if err == nil {
		return true
	}
	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		fmt.Fprintf(r.errOut, "find: %v\n", err)
		r.code = 1
	}
	return false
}

func (r *runner) command(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = r.stdin, r.out, r.errOut
	return cmd.Run()
}

// add collects one match and runs the command when the line is long enough.
func (r *runner) add(b *batch, e *entry) {
	if b.size+len(e.path) > maxBatchBytes {
		r.runBatch(b)
	}
	b.paths = append(b.paths, e.path)
	b.size += len(e.path) + 1
}

// runBatch runs what was collected. Unlike with ";", a failing command makes
// find itself fail.
func (r *runner) runBatch(b *batch) {
	if len(b.paths) == 0 {
		return
	}
	if err := r.command(append(slices.Clone(b.argv), b.paths...)); err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			fmt.Fprintf(r.errOut, "find: %v\n", err)
		}
		r.code = 1
	}
	b.paths, b.size = nil, 0
}

// walk evaluates the expression over one path and, for a directory, over its
// contents. The order comes from Readdirnames, which does not sort, and that is
// the order GNU prints. parents are the directories above, for -L only: a
// symlink that leads back into one of them would never end.
func (r *runner) walk(path, name string, depth int, expr node, info os.FileInfo, parents []os.FileInfo) {
	e := &entry{path: path, name: name, depth: depth, info: info}
	if r.opts.follow && info.IsDir() {
		for _, p := range parents {
			if os.SameFile(p, info) {
				fmt.Fprintf(r.errOut, "find: File system loop detected at %s\n", path)
				r.code = 1
				return
			}
		}
		parents = append(slices.Clip(parents), info)
	}
	if depth >= r.opts.minDepth && !r.opts.depthAlt {
		expr.eval(r, e)
		if r.quit {
			return
		}
	}
	if info.IsDir() && (r.opts.maxDepth < 0 || depth < r.opts.maxDepth) && !r.otherDevice(info) {
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintf(r.errOut, "find: %v\n", err)
			r.code = 1
			r.finish(e, expr)
			return
		}
		names, err := f.Readdirnames(-1)
		f.Close()
		if err != nil {
			fmt.Fprintf(r.errOut, "find: %v\n", err)
			r.code = 1
			r.finish(e, expr)
			return
		}
		for _, child := range names {
			if r.quit {
				break
			}
			childPath := join(path, child)
			childInfo, cerr := os.Lstat(childPath)
			if cerr != nil {
				fmt.Fprintf(r.errOut, "find: %v\n", cerr)
				r.code = 1
				continue
			}
			if r.opts.follow && childInfo.Mode()&os.ModeSymlink != 0 {
				if followed, ferr := os.Stat(childPath); ferr == nil {
					childInfo = followed
				}
			}
			r.walk(childPath, child, depth+1, expr, childInfo, parents)
		}
	}
	r.finish(e, expr)
}

// finish evaluates a directory in -depth mode, after its contents.
func (r *runner) finish(e *entry, expr node) {
	if !r.opts.depthAlt || r.quit {
		return
	}
	if e.depth >= r.opts.minDepth {
		expr.eval(r, e)
	}
}

// otherDevice reports a mount point under -xdev: it is listed, not entered.
func (r *runner) otherDevice(info os.FileInfo) bool {
	dev, ok := devOf(info)
	return r.opts.xdev && ok && r.hasDev && dev != r.dev
}

// join appends a name without cleaning the path: "./a" and "a/" keep their
// spelling in everything below them, because agents compare that text with
// GNU's output.
func join(path, name string) string {
	switch {
	case path == ".":
		return "./" + name
	case os.IsPathSeparator(path[len(path)-1]):
		return path + name
	}
	return path + string(os.PathSeparator) + name
}

// Run implements find for the akmesh dispatcher.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	p, expr, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "find: %v\n", err)
		usage(stderr)
		return 2
	}
	r := &runner{out: stdout, errOut: stderr, stdin: stdin, opts: p.opts, now: time.Now()}
	// -delete works on a directory only after its contents, so GNU turns
	// -depth on for it.
	if usesDelete(expr) {
		r.opts.depthAlt = true
	}
	for _, root := range p.roots {
		info, lerr := os.Lstat(root)
		if lerr == nil && (r.opts.follow || r.opts.followRoots) {
			if followed, serr := os.Stat(root); serr == nil {
				info = followed
			}
		}
		if lerr != nil {
			fmt.Fprintf(stderr, "find: %v\n", lerr)
			r.code = 1
			continue
		}
		if dev, ok := devOf(info); ok {
			r.dev, r.hasDev = dev, true
		}
		r.walk(root, filepath.Base(root), 0, expr, info, nil)
		if r.quit {
			break
		}
	}
	for _, b := range p.batches {
		r.runBatch(b)
	}
	return r.code
}

// usesDelete reports whether the expression carries -delete.
func usesDelete(n node) bool {
	switch v := n.(type) {
	case *andNode:
		return usesDelete(v.left) || usesDelete(v.right)
	case *orNode:
		return usesDelete(v.left) || usesDelete(v.right)
	case *notNode:
		return usesDelete(v.inner)
	case *actionNode:
		return v.deletes
	}
	return false
}
