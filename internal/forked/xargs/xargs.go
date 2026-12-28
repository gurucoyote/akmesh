// Copyright 2013-2023 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// xargs reads space, tab, newline and end-of-file delimited strings from the
// standard input and executes utility with the strings as arguments.
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76, cmds/core/xargs/xargs.go.
// The rest of this file is the upstream source and keeps its copyright.
//
// Local changes, all of them for the way agents call xargs and all of them
// measured against GNU findutils 4.9.0 (23.11.2026, acmesh-ji5):
//   - package xargs and Run(args, stdin, stdout, stderr) instead of main();
//   - no flag package: -I{} and -d, attach their value to the switch, which the
//     flag package reads as an unknown name;
//   - the options end at the first word that is not one, so
//     "xargs sh -c 'code'" works: upstream read -c as an own option and failed;
//   - quotes and backslashes in the default mode: 'a b' is one item, as in GNU.
//     Upstream passed the quote characters through;
//   - new: -a FILE, -E EOF / -e EOF, -L NUM / -l, -i REPL (from -I), the long
//     spellings (--max-args=, --max-lines=, --delimiter=, --arg-file=,
//     --eof=, --replace=, --max-procs=), -r / --no-run-if-empty, -d DELIM,
//     -P NUM (run that many at once);
//   - the whole input is read before the first command starts, so a child never
//     steals the bytes meant for the next one (upstream passed the same reader
//     down to every child);
//   - the exit status follows GNU: 123 when a command failed; 124 when it
//     failed with 255, 125 when a signal killed it, 126 when it could not be
//     run and 127 when it was not found, and these four stop the run.
package xargs

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// defaultMaxChars is GNU's default for -s. The kernel refuses a longer command
// line sooner or later, so long names must split into more runs.
const defaultMaxChars = 128 << 10

var errHelp = errors.New("help requested")

const usage = "usage: xargs [-0|-d DELIM] [-n NUM] [-L NUM] [-I REPL] [-a FILE] [-E EOF] [-P NUM] [-r] [-t] [COMMAND [ARGS]...]"

type params struct {
	maxArgs  int
	maxLines int
	maxChars int
	trace    bool
	prompt   bool
	null     bool
	delim    string
	replace  string
	noRun    bool
	parallel int
	argFile  string
	eof      string
}

type cmd struct {
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	tty    string
	params
}

// lockedWriter serialises the parallel children's writes into one stream. A
// mutex per Write keeps each chunk whole; the lock is shared by stdout and
// stderr so a message never lands inside another one.
type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func command(stdin io.Reader, stdout, stderr io.Writer, p params) *cmd {
	return &cmd{
		stdin:  stdin,
		stdout: stdout,
		stderr: stderr,
		tty:    "/dev/tty",
		params: p,
	}
}

// opt is one option word, split into its name and an optional attached value.
// short is the letter of a single dash option (-n2), long the name of a double
// dash one (--max-args), so the same switch serves --max-args=2 and -n 2.
type opt struct {
	short   byte
	long    string
	val     string
	hasVal  bool
	wasLong bool
}

// parseOpt parses one word as an option and reports false when the word is not
// one.
func parseOpt(a string) (opt, bool) {
	switch {
	case a == "-" || a == "--":
		return opt{}, false
	case strings.HasPrefix(a, "--"):
		name, val, has := strings.Cut(a[2:], "=")
		return opt{long: name, val: val, hasVal: has, wasLong: true}, true
	case strings.HasPrefix(a, "-") && len(a) > 1:
		o := opt{short: a[1]}
		if len(a) > 2 {
			o.val = a[2:]
			o.hasVal = true
		}
		return o, true
	}
	return opt{}, false
}

// value returns the attached value or takes the next word.
func (o opt) value(args []string, i *int) (string, error) {
	if o.hasVal {
		return o.val, nil
	}
	if *i+1 >= len(args) {
		return "", fmt.Errorf("option requires an argument -- %s", o.spelling())
	}
	*i++
	return args[*i], nil
}

func (o opt) spelling() string {
	if o.wasLong {
		return "--" + o.long
	}
	return "-" + string(o.short)
}

// parse reads the options and stops at the first word that is not one. GNU
// xargs reads its command and everything after it as the command line, options
// included, so "xargs sh -c 'exit 5'" must not look at -c.
func parse(args []string) (rest []string, p params, err error) {
	p.maxArgs = math.MaxInt
	p.maxChars = defaultMaxChars
	p.parallel = 1
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(rest, args[i+1:]...), p, nil
		}
		o, ok := parseOpt(a)
		if !ok {
			// Everything from here on is the command, options included.
			return append(rest, args[i:]...), p, nil
		}
		// "-0n1" and "-rI{}": letters without a value may stand in front.
		for !o.wasLong && o.hasVal && p.flag(o.short) {
			o, _ = parseOpt("-" + o.val)
		}
		number := func() (int, error) {
			v, err := o.value(args, &i)
			if err != nil {
				return 0, err
			}
			n, err := strconv.Atoi(v)
			// -P 0 means as many as possible.
			if err != nil || n < 0 || n == 0 && o.short != 'P' && o.long != "max-procs" {
				return 0, fmt.Errorf("invalid number %q for %s", v, o.spelling())
			}
			return n, nil
		}
		if o.wasLong {
			switch o.long {
			case "help":
				return nil, p, errHelp
			case "null":
				p.null = true
			case "no-run-if-empty":
				p.noRun = true
			case "verbose":
				p.trace = true
			case "interactive":
				p.prompt = true
				p.trace = true
			case "max-args":
				n, err := number()
				if err != nil {
					return nil, p, err
				}
				p.maxArgs = n
			case "max-lines":
				n, err := number()
				if err != nil {
					return nil, p, err
				}
				p.maxLines = n
			case "max-procs":
				n, err := number()
				if err != nil {
					return nil, p, err
				}
				p.parallel = n
			case "delimiter":
				v, err := o.value(args, &i)
				if err != nil {
					return nil, p, err
				}
				p.delim = unescapeDelim(v)
			case "arg-file":
				v, err := o.value(args, &i)
				if err != nil {
					return nil, p, err
				}
				p.argFile = v
			case "eof":
				v, err := o.value(args, &i)
				if err != nil {
					return nil, p, err
				}
				p.eof = v
			case "replace":
				p.replace = "{}"
				if o.hasVal {
					p.replace = o.val
				}
			default:
				return nil, p, fmt.Errorf("unrecognized option %q", a)
			}
			continue
		}
		if p.flag(o.short) {
			continue
		}
		switch o.short {
		case 'n':
			n, err := number()
			if err != nil {
				return nil, p, err
			}
			p.maxArgs = n
		case 'l':
			// The number of -l is optional and always attached.
			if !o.hasVal {
				o.val, o.hasVal = "1", true
			}
			fallthrough
		case 'L':
			n, err := number()
			if err != nil {
				return nil, p, err
			}
			p.maxLines = n
		case 'P':
			n, err := number()
			if err != nil {
				return nil, p, err
			}
			p.parallel = n
		case 'd':
			v, err := o.value(args, &i)
			if err != nil {
				return nil, p, err
			}
			p.delim = unescapeDelim(v)
		case 'a':
			v, err := o.value(args, &i)
			if err != nil {
				return nil, p, err
			}
			p.argFile = v
		case 'E':
			v, err := o.value(args, &i)
			if err != nil {
				return nil, p, err
			}
			p.eof = v
		case 'e':
			// The deprecated spelling: an attached value sets the end string,
			// a bare -e disables it. The next word is already the command.
			p.eof = o.val
		case 'I':
			v, err := o.value(args, &i)
			if err != nil {
				return nil, p, err
			}
			p.replace = v
		case 'i':
			// -i is the deprecated -I with a default of {}.
			p.replace = "{}"
			if o.hasVal {
				p.replace = o.val
			}
		case 's':
			n, err := number()
			if err != nil {
				return nil, p, err
			}
			p.maxChars = n
		default:
			return nil, p, fmt.Errorf("unknown option %q", a)
		}
	}
	return rest, p, nil
}

// flag takes a letter that has no value and reports false for every other.
func (p *params) flag(c byte) bool {
	switch c {
	case '0':
		p.null = true
	case 'r':
		p.noRun = true
	case 't':
		p.trace = true
	case 'p':
		p.prompt = true
		p.trace = true
	default:
		return false
	}
	return true
}

// unescapeDelim reads the C escapes of -d: agents write -d '\n', and the shell
// hands that over as two characters.
func unescapeDelim(s string) string {
	if s == `\0` {
		return "\x00"
	}
	if u, err := strconv.Unquote(`"` + s + `"`); err == nil {
		return u
	}
	return s
}

// source returns the reader the items come from: the -a file or stdin.
func (c *cmd) source() (io.Reader, func(), error) {
	if c.argFile == "" {
		return c.stdin, func() {}, nil
	}
	f, err := os.Open(c.argFile)
	if err != nil {
		return nil, nil, err
	}
	return f, func() { f.Close() }, nil
}

// item is one argument; endsLine says that an input line ended behind it, which
// is what -L counts.
type item struct {
	text     string
	endsLine bool
}

// splitQuoted splits text the way GNU's default mode does: blanks separate
// items, single and double quotes keep blanks inside an item, and a backslash
// outside of quotes takes the next character literally. With wholeLines (-I)
// only a newline separates, and the blanks in front of an item are dropped. A
// quote has to close on its line; an apostrophe in a file name would otherwise
// glue lines together.
func splitQuoted(text string, wholeLines bool) ([]item, error) {
	var out []item
	var cur strings.Builder
	inItem := false
	flush := func() {
		if inItem {
			out = append(out, item{text: cur.String()})
			cur.Reset()
			inItem = false
		}
	}
	for i := 0; i < len(text); i++ {
		switch ch := text[i]; ch {
		case '\n':
			flush()
			// A blank at the end of a line continues it, for -L.
			if len(out) > 0 && (text[i-1] != ' ' && text[i-1] != '\t') {
				out[len(out)-1].endsLine = true
			}
		case ' ', '\t':
			if wholeLines && inItem {
				cur.WriteByte(ch)
			} else {
				flush()
			}
		case '\'', '"':
			inItem = true
			n := strings.IndexAny(text[i+1:], "\n"+string(rune(ch)))
			if n < 0 || text[i+1+n] == '\n' {
				name := "single"
				if ch == '"' {
					name = "double"
				}
				return nil, fmt.Errorf("unmatched %s quote; by default quotes are special to xargs unless you use the -0 option", name)
			}
			cur.WriteString(text[i+1 : i+1+n])
			i += 1 + n
		case '\\':
			if i+1 < len(text) {
				i++
				cur.WriteByte(text[i])
				inItem = true
			}
		default:
			cur.WriteByte(ch)
			inItem = true
		}
	}
	flush()
	return out, nil
}

// readText reads the whole source once; no child ever sees the reader.
func (c *cmd) readText() (string, error) {
	src, closeSrc, err := c.source()
	if err != nil {
		return "", err
	}
	defer closeSrc()
	data, err := io.ReadAll(src)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// records splits the text into items. With -0 and -d the delimiter is literal,
// no quoting happens and there is no end string; in the default mode blanks
// separate and quotes group.
func (c *cmd) records(text string) ([]item, error) {
	delim := c.delim
	if c.null {
		delim = "\x00"
	}
	if delim != "" {
		if text == "" {
			return nil, nil
		}
		parts := strings.Split(strings.TrimSuffix(text, delim), delim)
		items := make([]item, len(parts))
		for i, part := range parts {
			items[i] = item{part, true}
		}
		return items, nil
	}
	items, err := splitQuoted(text, c.replace != "")
	if err != nil || c.eof == "" {
		return items, err
	}
	if i := slices.IndexFunc(items, func(it item) bool { return it.text == c.eof }); i >= 0 {
		items = items[:i]
	}
	return items, nil
}

// batches groups the items into the argument lists to run.
func (c *cmd) batches(args []string, items []item) [][]string {
	var out [][]string
	if c.replace != "" {
		for _, it := range items {
			argv := make([]string, len(args))
			for i, a := range args {
				argv[i] = strings.ReplaceAll(a, c.replace, it.text)
			}
			out = append(out, argv)
		}
		return out
	}
	fixed := 0
	for _, a := range args {
		fixed += len(a) + 1
	}
	argv, size, lines := slices.Clone(args), fixed, 0
	flush := func() {
		if len(argv) > len(args) {
			out = append(out, argv)
			argv, size, lines = slices.Clone(args), fixed, 0
		}
	}
	for _, it := range items {
		if size+len(it.text)+1 > c.maxChars {
			flush()
		}
		argv = append(argv, it.text)
		size += len(it.text) + 1
		if it.endsLine {
			lines++
		}
		if c.maxLines > 0 && lines == c.maxLines || c.maxLines == 0 && len(argv)-len(args) == c.maxArgs {
			flush()
		}
	}
	flush()
	return out
}

func (c *cmd) run(args ...string) int {
	text, err := c.readText()
	if err != nil {
		fmt.Fprintf(c.stderr, "xargs: %v\n", err)
		return 1
	}
	items, err := c.records(text)
	if err != nil {
		fmt.Fprintf(c.stderr, "xargs: %v\n", err)
		return 1
	}
	if len(args) == 0 {
		args = []string{"echo"}
	}
	if len(items) == 0 && (c.noRun || c.replace != "") {
		return 0
	}
	batches := c.batches(args, items)
	if len(batches) == 0 {
		// Nothing to append still means one run of the plain command, as GNU
		// does without -r.
		batches = [][]string{args}
	}

	var promptScanner *bufio.Scanner
	if c.prompt {
		f, err := os.Open(c.tty)
		if err != nil {
			fmt.Fprintf(c.stderr, "xargs: %v\n", err)
			return 1
		}
		defer f.Close()
		promptScanner = bufio.NewScanner(f)
	}

	code := 0
	// With -P, several children write to the same stdout at the same time. The
	// akmesh binary passes os.Stdout (safe), but Run is part of a library a
	// harness calls with any io.Writer, and a plain bytes.Buffer or
	// strings.Builder loses output when two goroutines append at once
	// (measured: one lost line in 21 runs, and a reported data race). One lock
	// around both streams keeps every write whole and the writer safe.
	if c.parallel != 1 {
		var wmu sync.Mutex
		c.stdout = &lockedWriter{mu: &wmu, w: c.stdout}
		c.stderr = &lockedWriter{mu: &wmu, w: c.stderr}
	}
	var mu sync.Mutex
	// record keeps the first fatal status (124 to 127); no command starts after
	// one, as in GNU.
	record := func(name string, err error) {
		if err == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if code > 123 {
			return
		}
		exitErr, exited := errors.AsType[*exec.ExitError](err)
		switch {
		case !exited && (errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)):
			code = 127
		case !exited:
			code = 126
		case exitErr.ExitCode() == 255:
			code = 124
		case exitErr.ExitCode() < 0:
			code = 125
		default:
			code = 123
			return
		}
		fmt.Fprintf(c.stderr, "xargs: %s: %v; aborting\n", name, err)
	}
	stopped := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return code > 123
	}

	if c.parallel == 0 {
		c.parallel = len(batches)
	}
	sem := make(chan struct{}, c.parallel)
	var wg sync.WaitGroup
	for _, argv := range batches {
		// Take the slot before writing the trace line: with -P1 GNU prints
		// "echo a", then a's output, then "echo b" (measured 23.11.2026);
		// tracing before the slot put both trace lines first.
		sem <- struct{}{}
		if stopped() {
			break
		}
		if c.prompt {
			fmt.Fprintf(c.stderr, "%s ...?", strings.Join(argv, " "))
			if !promptScanner.Scan() {
				<-sem
				break
			}
			answer := promptScanner.Text()
			if !strings.HasPrefix(answer, "y") && !strings.HasPrefix(answer, "Y") {
				<-sem
				continue
			}
		} else if c.trace {
			fmt.Fprintf(c.stderr, "%s\n", strings.Join(argv, " "))
		}
		wg.Add(1)
		go func(argv []string) {
			defer wg.Done()
			defer func() { <-sem }()
			child := exec.Command(argv[0], argv[1:]...)
			child.Stdout = c.stdout
			child.Stderr = c.stderr
			if c.argFile != "" {
				// The items came from the file, stdin is the command's.
				child.Stdin = c.stdin
			}
			record(argv[0], child.Run())
		}(argv)
	}
	wg.Wait()
	return code
}

// Run implements xargs for the akmesh dispatcher.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest, p, err := parse(args)
	if err != nil {
		if errors.Is(err, errHelp) {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		fmt.Fprintf(stderr, "xargs: %v\n", err)
		return 1
	}
	c := command(stdin, stdout, stderr, p)
	return c.run(rest...)
}
