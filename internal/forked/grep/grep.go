// Copyright 2012-2017 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// grep searches file contents using regular expressions.
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76, cmds/core/grep/grep.go.
// The rest of this file is the upstream source and keeps its copyright.
//
// Local changes, all of them for the way agents call grep:
//   - package grep and Run(args, stdin, stdout, stderr) instead of main();
//   - no flag package and no unixflag: the parser accepts combined short
//     options (-rn) and the GNU long names itself, so the single dependency of
//     this file can go;
//   - new: -E and -r as synonyms GNU knows, -w, -o, -A NUM, -B NUM, -C NUM;
//   - an invalid pattern is reported and exits 2 (upstream panicked through
//     regexp.MustCompile);
//   - the exit status follows GNU: 0 if something matched, 1 if nothing did,
//     2 on a broken pattern or an unreadable file (upstream returned 0 when
//     nothing matched and 1 only in quiet mode);
//   - -c counts per file, and with several files the count carries the name;
//   - context lines use "-" as the separator and groups are separated by "--",
//     as GNU prints them.
package grep

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gurucoyote/akmesh/internal/pcre"
	"github.com/gurucoyote/akmesh/internal/textout"
	akusage "github.com/gurucoyote/akmesh/internal/usage"
)

// params is what the command line asked for.
type params struct {
	patterns        []string
	invert          bool
	recursive       bool
	followAll       bool // -R: follow every symlink, -r only the start path
	caseInsensitive bool
	fixed           bool
	noShowMatch     bool // -l
	filesWithout    bool // -L: name the files where nothing matched
	quiet           bool // -q
	count           bool // -c
	number          bool // -n
	noFilename      bool // -h
	extended        bool // -E: the pattern is an ERE already
	pcreEngine      bool // -P: PCRE2 instead of RE2 (\K, lookbehind, a++)
	wordMatch       bool // -w
	onlyMatch       bool // -o
	before, after   int
	maxCount        int      // -m: stop after N matching lines per file, -1 without a limit
	noMessages      bool     // -s: no word about unreadable files
	nullName        bool     // -Z: NUL after a file name
	wholeLine       bool     // -x: the pattern has to match the whole line
	forceName       bool     // -H: always print the file name
	textMode        bool     // -a: read binary files as text
	binaryWithout   bool     // -I: a binary file counts as no match
	nullSep         bool     // -z: NUL instead of newline
	includes        []string // --include=GLOB
	excludes        []string // --exclude=GLOB
	files           []string
}

// sep is the record separator both for reading and for writing: a newline, or a
// NUL with -z.
func (p *params) sep() byte {
	if p.nullSep {
		return 0
	}
	return '\n'
}

// wanted reports whether a file found inside a directory passes --include and
// --exclude. GNU matches the base name against the globs.
func (p *params) wanted(name string) bool {
	base := filepath.Base(name)
	for _, g := range p.excludes {
		if ok, _ := filepath.Match(g, base); ok {
			return false
		}
	}
	if len(p.includes) == 0 {
		return true
	}
	for _, g := range p.includes {
		if ok, _ := filepath.Match(g, base); ok {
			return true
		}
	}
	return false
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: grep [-E] [-F] [-P] [-i] [-v] [-c] [-n] [-l] [-q] [-h] [-H] [-r] [-R]")
	fmt.Fprintln(w, "            [-w] [-o] [-x] [-a] [-z] [-m NUM] [-A NUM] [-B NUM] [-C NUM]")
	fmt.Fprintln(w, "            [--include=GLOB] [--exclude=GLOB] [-e PATTERN] PATTERN [FILE...]")
}

// unknownOption carries the option as the user wrote it, so the message can
// name the whole token instead of a guessed prefix.
type unknownOption struct{ opt string }

func (e unknownOption) Error() string { return "unrecognized option '" + e.opt + "'" }

// errText turns a *os.PathError into the wording GNU prints: the bare reason,
// first letter capitalised, without the Go "stat " or "open " prefix.
func errText(err error) string {
	if pe, ok := errors.AsType[*os.PathError](err); ok {
		err = pe.Err
	}
	s := err.Error()
	if s != "" {
		s = strings.ToUpper(s[:1]) + s[1:]
	}
	return s
}

// parse reads the argument list the way GNU does: combined short options, long
// names with their own value, and -e for a pattern that starts with a dash.
func parse(args []string) (*params, error) {
	p := &params{maxCount: -1}
	var files []string
	needValue := func(i *int, name string) (string, error) {
		if *i+1 >= len(args) {
			return "", fmt.Errorf("option %s needs a value", name)
		}
		*i++
		return args[*i], nil
	}
	setDepth := func(kind string, value string) error {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return fmt.Errorf("%s: invalid context length %q", kind, value)
		}
		switch kind {
		case "-A":
			p.after = n
		case "-B":
			p.before = n
		default:
			p.after, p.before = n, n
		}
		return nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case a == "-e" || a == "--regexp":
			v, err := needValue(&i, a)
			if err != nil {
				return nil, err
			}
			p.patterns = append(p.patterns, v)
		case strings.HasPrefix(a, "--regexp="):
			p.patterns = append(p.patterns, strings.TrimPrefix(a, "--regexp="))
		case a == "-A" || a == "--after-context":
			v, err := needValue(&i, a)
			if err != nil {
				return nil, err
			}
			if err := setDepth("-A", v); err != nil {
				return nil, err
			}
		case a == "-B" || a == "--before-context":
			v, err := needValue(&i, a)
			if err != nil {
				return nil, err
			}
			if err := setDepth("-B", v); err != nil {
				return nil, err
			}
		case a == "-C" || a == "--context":
			v, err := needValue(&i, a)
			if err != nil {
				return nil, err
			}
			if err := setDepth("-C", v); err != nil {
				return nil, err
			}
		case a == "--after-context=" || strings.HasPrefix(a, "--after-context="):
			if err := setDepth("-A", strings.TrimPrefix(a, "--after-context=")); err != nil {
				return nil, err
			}
		case strings.HasPrefix(a, "--before-context="):
			if err := setDepth("-B", strings.TrimPrefix(a, "--before-context=")); err != nil {
				return nil, err
			}
		case strings.HasPrefix(a, "--context="):
			if err := setDepth("-C", strings.TrimPrefix(a, "--context=")); err != nil {
				return nil, err
			}
		case strings.HasPrefix(a, "--binary-files="):
			switch strings.TrimPrefix(a, "--binary-files=") {
			case "text":
				p.textMode = true
			case "without-match":
				p.binaryWithout = true
			case "binary":
				p.binaryWithout = false
			default:
				return nil, unknownOption{opt: a}
			}
		case strings.HasPrefix(a, "--include="), strings.HasPrefix(a, "--exclude="), strings.HasPrefix(a, "--max-count="):
			opt, val, _ := strings.Cut(a, "=")
			switch opt {
			case "--include":
				p.includes = append(p.includes, val)
			case "--exclude":
				p.excludes = append(p.excludes, val)
			default:
				n, err := strconv.Atoi(val)
				if err != nil || n < 0 {
					return nil, fmt.Errorf("invalid max count %q", val)
				}
				p.maxCount = n
			}
		case strings.HasPrefix(a, "--"):
			switch a {
			case "--ignore-case":
				p.caseInsensitive = true
			case "--invert-match":
				p.invert = true
			case "--recursive":
				p.recursive = true
			case "--files-with-matches":
				p.noShowMatch = true
			case "--count":
				p.count = true
			case "--line-number":
				p.number = true
			case "--no-filename":
				p.noFilename = true
			case "--quiet", "--silent":
				p.quiet = true
			case "--fixed-strings":
				p.fixed = true
			case "--word-regexp":
				p.wordMatch = true
			case "--only-matching":
				p.onlyMatch = true
			case "--text":
				p.textMode = true
			case "--binary-files":
				if i+1 >= len(args) {
					return nil, unknownOption{opt: args[i]}
				}
				i++
				switch args[i] {
				case "text":
					p.textMode = true
				case "without-match":
					p.binaryWithout = true
				case "binary":
					p.binaryWithout = false
				default:
					return nil, unknownOption{opt: "--binary-files=" + args[i]}
				}
			case "-I":
				p.binaryWithout = true
			case "--null":
				p.nullName = true
			case "--no-messages":
				p.noMessages = true
			case "--files-without-match":
				p.filesWithout = true
			case "--null-data":
				p.nullSep = true
			case "--line-regexp":
				p.wholeLine = true
			case "--with-filename":
				p.forceName = true
			case "--perl-regexp":
				p.pcreEngine = true
			case "--include", "--exclude", "--max-count":
				// --include=GLOB is the usual spelling; the bare form takes the
				// next argument.
				v, err := needValue(&i, a)
				if err != nil {
					return nil, err
				}
				switch a {
				case "--include":
					p.includes = append(p.includes, v)
				case "--exclude":
					p.excludes = append(p.excludes, v)
				default:
					n, err := strconv.Atoi(v)
					if err != nil || n < 0 {
						return nil, fmt.Errorf("invalid max count %q", v)
					}
					p.maxCount = n
				}
			case "--extended-regexp":
				p.extended = true
			case "--basic-regexp":
				// the default; explicit -G is the same as nothing
			default:
				return nil, unknownOption{a}
			}
		case strings.HasPrefix(a, "-") && len(a) > 1:
			// Combined short flags, "-rn" like "-r -n".
			rest := a[1:]
			for j := 0; j < len(rest); j++ {
				switch rest[j] {
				case 'i':
					p.caseInsensitive = true
				case 'v':
					p.invert = true
				case 'r', 'R':
					p.recursive = true
					if rest[j] == 'R' {
						p.followAll = true
					}
				case 'l':
					p.noShowMatch = true
				case 'c':
					p.count = true
				case 'n':
					p.number = true
				case 'h':
					p.noFilename = true
				case 'q':
					p.quiet = true
				case 's':
					p.noMessages = true
				case 'F':
					p.fixed = true
				case 'Z':
					p.nullName = true
				case 'P':
					p.pcreEngine = true
				case 'x':
					p.wholeLine = true
				case 'H':
					p.forceName = true
				case 'a':
					p.textMode = true
				case 'I':
					p.binaryWithout = true
				case 'L':
					p.filesWithout = true
				case 'z':
					p.nullSep = true
				case 'm':
					// -m N, also glued as -m5
					v := rest[j+1:]
					if v == "" {
						got, err := needValue(&i, "-m")
						if err != nil {
							return nil, err
						}
						v = got
					}
					n, err := strconv.Atoi(v)
					if err != nil || n < 0 {
						return nil, fmt.Errorf("invalid max count %q", v)
					}
					p.maxCount = n
					j = len(rest)
				case 'w':
					p.wordMatch = true
				case 'o':
					p.onlyMatch = true
				case 'E':
					p.extended = true
				case 'G':
					p.extended = false
				case 'e':
					// -e takes the rest of the token or the next argument.
					if j+1 < len(rest) {
						p.patterns = append(p.patterns, rest[j+1:])
						j = len(rest)
					} else {
						v, err := needValue(&i, "-e")
						if err != nil {
							return nil, err
						}
						p.patterns = append(p.patterns, v)
					}
				case 'A', 'B', 'C':
					v := rest[j+1:]
					if v == "" {
						got, err := needValue(&i, "-"+string(rest[j]))
						if err != nil {
							return nil, err
						}
						v = got
					}
					if err := setDepth("-"+string(rest[j]), v); err != nil {
						return nil, err
					}
					j = len(rest)
				default:
					return nil, fmt.Errorf("unknown option %q", "-"+string(rest[j]))
				}
			}
		default:
			files = append(files, a)
		}
	}
	if len(p.patterns) == 0 {
		if len(files) == 0 {
			return nil, fmt.Errorf("no pattern given")
		}
		p.patterns, files = files[:1], files[1:]
	}
	p.files = files
	return p, nil
}

// matcher is what grep needs from a regex engine: does this line match, and
// which parts of it match. Both engines below satisfy it, so the scan loop does
// not care which one the command line asked for.
type matcher interface {
	Match(string) (bool, error)
	FindAll(string, int) ([]string, error)
}

// reMatcher is Go's RE2 engine, the default and the fast path.
type reMatcher struct {
	re *regexp.Regexp
	// next is set for -w. Go has no lookaround, so the characters around the
	// word are part of the match and group 1 is the word; next is re without
	// the start of the line, for the search after a first match.
	next *regexp.Regexp
}

func (m reMatcher) Match(s string) (bool, error) { return m.re.MatchString(s), nil }
func (m reMatcher) FindAll(s string, n int) ([]string, error) {
	if m.next == nil {
		return m.re.FindAllString(s, n), nil
	}
	var out []string
	re, from := m.re, 0
	for n < 0 || len(out) < n {
		at := re.FindStringSubmatchIndex(s[from:])
		if at == nil {
			break
		}
		start, end := from+at[2], from+at[3]
		out = append(out, s[start:end])
		if end == start {
			_, size := utf8.DecodeRuneInString(s[end:])
			if size == 0 {
				break
			}
			end += size
		}
		if end == 0 {
			break
		}
		// The last character of this match is the one before the next.
		_, size := utf8.DecodeLastRuneInString(s[:end])
		re, from = m.next, end-size
	}
	return out, nil
}

// pcreMatcher is PCRE2 behind -P. It is slower and can backtrack, which is why
// it is never the default (docs/pcre-recherche.md).
type pcreMatcher struct{ re *pcre.Regexp }

func (m pcreMatcher) Match(s string) (bool, error) { return m.re.Match(s) }
func (m pcreMatcher) FindAll(s string, n int) ([]string, error) {
	return m.re.FindAll(s, n)
}

// compile turns the patterns into one matcher. A newline separates patterns, -w
// wants no word character on either side, -x the whole line, -i adds the case
// flag, -F takes the text as it is, -P switches to PCRE2.
func (p *params) compile() (matcher, error) {
	var pats []string
	for _, pattern := range p.patterns {
		if p.pcreEngine {
			pats = append(pats, pattern)
			continue
		}
		for part := range strings.SplitSeq(pattern, "\n") {
			// Each pattern is its own BRE in GNU, so the rewrite happens per
			// pattern; the alternation that joins them is ERE either way.
			if p.fixed {
				part = regexp.QuoteMeta(part)
			} else {
				part = translate(part, p.extended)
			}
			pats = append(pats, part)
		}
	}
	expr := strings.Join(pats, "|")
	flags := ""
	if p.caseInsensitive {
		flags = "(?i)"
	}
	if p.wholeLine {
		expr = `^(?:` + expr + `)$`
	}
	inWord := p.wordMatch && !p.wholeLine
	if p.pcreEngine {
		if inWord {
			expr = `(?<!\w)(?:` + expr + `)(?!\w)`
		}
		re, err := pcre.Compile(flags + expr)
		if err != nil {
			return nil, err
		}
		return pcreMatcher{re}, nil
	}
	m := reMatcher{}
	var err error
	if inWord {
		const other = `[^` + word + `]`
		if m.next, err = regexp.Compile(flags + other + `(` + expr + `)(?:` + other + `|$)`); err != nil {
			return nil, err
		}
		m.next.Longest()
		expr = `(?:^|` + other + `)(` + expr + `)(?:` + other + `|$)`
	}
	if m.re, err = regexp.Compile(flags + expr); err != nil {
		return nil, err
	}
	if p.onlyMatch {
		m.re.Longest() // which part matches: POSIX wants the longest
	}
	return m, nil
}

// printer writes the matches of one input.
type printer struct {
	p        *params
	re       matcher
	out      *bufio.Writer
	name     string
	show     bool
	before   []string
	after    int
	last     int
	groups   *int // over all files: "--" also stands between them
	hits     int
	suppress bool // binary file: count the matches, print none of them
}

func (pr *printer) prefix(num int, context bool) {
	if pr.show {
		pr.out.WriteString(pr.name)
		switch {
		case pr.p.nullName:
			pr.out.WriteByte(0)
		case context:
			pr.out.WriteByte('-')
		default:
			pr.out.WriteByte(':')
		}
	}
	if pr.p.number {
		pr.out.WriteString(strconv.Itoa(num))
		if context {
			pr.out.WriteByte('-')
		} else {
			pr.out.WriteByte(':')
		}
	}
}

func (pr *printer) emit(line string, num int, context bool) {
	if pr.suppress {
		return
	}
	if pr.p.count || pr.p.noShowMatch || pr.p.filesWithout || pr.p.quiet || pr.p.onlyMatch {
		return
	}
	pr.prefix(num, context)
	pr.out.WriteString(line)
	pr.out.WriteByte(pr.p.sep())
	pr.last = num
}

// scan reads one file (or stdin) and prints what matches.
func (pr *printer) scan(r io.Reader) error {
	sep := pr.p.sep()
	// handle processes one record and reports whether scanning stops early
	// (-m, -q and -l all end the file).
	handle := func(line string, num int) (bool, error) {
		hit, err := pr.re.Match(line)
		if err != nil {
			return true, err
		}
		match := hit != pr.p.invert
		if pr.atLimit() {
			// Only the after-context of the last match is still missing.
			// GNU counts a further matching line as context as well.
			if pr.after == 0 {
				return true, nil
			}
			pr.emit(line, num, true)
			pr.after--
			return pr.after == 0, nil
		}
		if !match {
			if pr.after > 0 {
				// Inside the after-context of an earlier match.
				pr.emit(line, num, true)
				pr.after--
			}
			if pr.p.before > 0 {
				pr.before = append(pr.before, line)
				if len(pr.before) > pr.p.before {
					pr.before = pr.before[1:]
				}
			}
			return false, nil
		}
		pr.hits++
		if pr.p.quiet {
			return true, nil
		}
		if (pr.p.noShowMatch || pr.p.filesWithout) && !pr.p.count {
			// -l and -L: the name is printed by the caller, one hit settles it.
			return true, nil
		}
		if pr.p.count {
			pr.after = 0
			pr.before = pr.before[:0]
			return pr.atLimit(), nil
		}
		// Only lines that were not already printed as after-context of the
		// previous match: those sit in the ring and would appear twice.
		first := num - len(pr.before)
		if pr.last > 0 && first <= pr.last {
			first = pr.last + 1
		}
		// A group is separated from the previous one only when a line is really
		// missing between them. Without context there are no groups to
		// separate, which is why GNU prints no "--" for plain -r.
		if (pr.p.before > 0 || pr.p.after > 0) && *pr.groups > 0 && (pr.last == 0 || first > pr.last+1) {
			fmt.Fprintln(pr.out, "--")
		}
		*pr.groups++
		for i := first - (num - len(pr.before)); i < len(pr.before); i++ {
			pr.emit(pr.before[i], num-len(pr.before)+i, true)
		}
		pr.before = pr.before[:0]
		pr.after = pr.p.after
		if pr.suppress {
			// A binary file: the hit is counted, the line stays unprinted.
			pr.last = num
			return pr.atLimit(), nil
		}
		if pr.p.onlyMatch {
			matches, err := pr.re.FindAll(line, -1)
			if err != nil {
				return true, err
			}
			for _, m := range matches {
				if m == "" {
					continue // GNU grep prints no empty matches
				}
				pr.prefix(num, false)
				pr.out.WriteString(m)
				pr.out.WriteByte(sep)
			}
			pr.last = num
			return pr.done(), nil
		}
		pr.prefix(num, false)
		pr.out.WriteString(line)
		pr.out.WriteByte(sep)
		pr.last = num
		return pr.done(), nil
	}

	br := bufio.NewReaderSize(r, 64*1024)
	for num := 1; ; num++ {
		line, rerr := br.ReadString(sep)
		if line != "" {
			line = strings.TrimSuffix(line, string([]byte{sep}))
			if sep == '\n' {
				line = strings.TrimSuffix(line, "\r")
			}
			stop, err := handle(line, num)
			if stop || err != nil {
				return err
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
		if br.Buffered() == 0 && pr.out.Flush() != nil {
			// Flushed because the next read may wait ("tail -f x | grep y"). An
			// error is sticky, the end of run reports it.
			return nil
		}
	}
}

// sniff reports whether the start of the file holds a NUL byte. It returns a
// reader for the whole content: a pipe such as <(cmd) cannot be read twice.
func sniff(f io.Reader) (io.Reader, bool) {
	head := make([]byte, 8192)
	n, _ := f.Read(head) // an error comes back at the next read
	return io.MultiReader(bytes.NewReader(head[:n]), f), bytes.IndexByte(head[:n], 0) >= 0
}

// done reports whether nothing of this file can be printed any more.
func (pr *printer) done() bool { return pr.atLimit() && pr.after == 0 }

// atLimit reports whether -m has been satisfied for this file.
func (pr *printer) atLimit() bool {
	return pr.p.maxCount >= 0 && pr.hits >= pr.p.maxCount
}

func (p *params) run(stdin io.Reader, stdout, stderr io.Writer) int {
	re, err := p.compile()
	if err != nil {
		fmt.Fprintf(stderr, "grep: %v\n", err)
		return 2
	}
	out := bufio.NewWriter(stdout)
	hit, failed := false, false
	fail := func(name string, err error) {
		failed = true
		if !p.noMessages {
			out.Flush()
			fmt.Fprintf(stderr, "grep: %s: %s\n", name, errText(err))
		}
	}
	groups := 0
	// search reads one input. inTree says that the file was found below a
	// directory, which makes GNU print its name even for a single operand.
	search := func(in io.Reader, name string, binary, inTree bool) error {
		pr := &printer{p: p, re: re, out: out, name: name, groups: &groups}
		pr.show = (len(p.files) > 1 || inTree || p.forceName) && !p.noFilename
		// GNU's binary rule (measured 23.11.2026 against grep 3.11): a NUL
		// inside the first 8 KiB makes the file binary. Without -a the lines
		// are not printed; if something matched, GNU says on stderr
		// "grep: NAME: binary file matches" and exits 0. -I calls such a file
		// a non-match, -c and -l still count and name it.
		if binary && !p.textMode {
			if p.binaryWithout {
				return nil
			}
			// GNU counts a binary file record by record with NUL as the
			// separator, even without -z: "grep -c x" on "xxx\0xxx\0xxx\n"
			// prints 3 where -a -c prints 1 (measured 24.11.2026 against grep
			// 3.11). The rest of the scan is the one -z uses, so -v, -w and -x
			// keep their meaning.
			if p.count && !p.nullSep {
				p.nullSep = true
				defer func() { p.nullSep = false }()
			}
			pr.suppress = !p.count && !p.noShowMatch && !p.quiet && !p.filesWithout
		}
		err := pr.scan(in)
		hit = hit || pr.hits > 0
		switch {
		case p.quiet:
		case p.noShowMatch || p.filesWithout:
			// The name once: -l as soon as one line matched, -L when none did.
			if (pr.hits > 0) == p.noShowMatch && err == nil {
				out.WriteString(name)
				if p.nullName {
					out.WriteByte(0)
				} else {
					out.WriteByte('\n')
				}
			}
		case p.count:
			if pr.show {
				out.WriteString(name)
				if p.nullName {
					out.WriteByte(0)
				} else {
					out.WriteByte(':')
				}
			}
			fmt.Fprintf(out, "%d\n", pr.hits)
		case pr.suppress && pr.hits > 0:
			out.Flush()
			fmt.Fprintf(stderr, "grep: %s: binary file matches\n", name)
		}
		out.Flush()
		return err
	}
	walkOne := func(name string, inTree bool) error {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		in, binary := sniff(f)
		return search(in, name, binary, inTree)
	}

	here := false // -r without an operand: names come without "./"
	if len(p.files) == 0 {
		// GNU searches the working directory with -r and reads stdin without.
		p.files = []string{"-"}
		if p.recursive {
			p.files, here = []string{"."}, true
		}
	}
	for _, path := range p.files {
		if p.maxCount == 0 || (p.quiet && hit) {
			break // nothing left to find out
		}
		if path == "-" {
			if err := search(stdin, "(standard input)", false, false); err != nil {
				fail("(standard input)", err)
			}
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			fail(path, err)
			continue
		}
		if !info.IsDir() {
			if err := walkOne(path, false); err != nil {
				fail(path, err)
			}
			continue
		}
		if !p.recursive {
			fail(path, errors.New("is a directory"))
			continue
		}
		// walkPath walks one subtree. root is what the filesystem is asked for,
		// shown is what the output names, so a followed symlink keeps its own
		// name instead of leaking the target path. seen holds the resolved
		// directories, because -R follows links and would otherwise loop.
		seen := map[string]bool{}
		var walkPath func(root, shown string) error
		walkPath = func(root, shown string) error {
			if real, rerr := filepath.EvalSymlinks(root); rerr == nil {
				abs, aerr := filepath.Abs(real)
				if aerr == nil {
					if seen[abs] {
						return nil
					}
					seen[abs] = true
				}
			}
			return filepath.Walk(root, func(name string, fi os.FileInfo, werr error) error {
				display := shown
				if name != root {
					// filepath.Walk hands out cleaned names (".git/HEAD", not
					// "./.git/HEAD"), so trimming the root as a string prefix ate
					// the dot of a hidden directory and appended an absolute root
					// a second time when os.PathSeparator differed from the
					// root's spelling. Rel does the relative part properly; the
					// display separator is always "/", as rg prints it, and the
					// file is opened under that name on both platforms.
					rel, rerr := filepath.Rel(root, name)
					if rerr != nil {
						rel = name
					}
					display = filepath.ToSlash(rel)
					if !here {
						display = shown + "/" + display
					}
				}
				if werr != nil {
					fail(display, werr)
					return nil
				}
				if p.quiet && hit {
					return filepath.SkipAll
				}
				if fi.IsDir() {
					return nil
				}
				if !p.wanted(name) {
					// --include/--exclude, applied to files found inside a
					// directory; a file named on the command line is always
					// searched, as in GNU. Directories already returned above.
					return nil
				}
				if fi.Mode()&os.ModeSymlink != 0 {
					// -r leaves a link alone and never reads through it; -R
					// follows it, a directory as a subtree, a file as a file.
					if !p.followAll {
						return nil
					}
					target, terr := os.Stat(name)
					if terr != nil {
						fail(display, terr)
						return nil
					}
					if target.IsDir() {
						if real, rerr := filepath.EvalSymlinks(name); rerr == nil {
							return walkPath(real, display)
						}
						return nil
					}
				}
				if err := walkOne(display, true); err != nil {
					fail(display, err)
				}
				return nil
			})
		}
		if err := walkPath(path, path); err != nil {
			fail(path, err)
		}
	}
	// A line that matched decides, also for -L (measured against grep 3.11). An
	// error outranks it, except with -q.
	code := 1
	if hit {
		code = 0
	}
	if failed && !(p.quiet && hit) {
		code = 2
	}
	return textout.Finish(out, "grep", stderr, code, 2)
}

// Run implements grep for the akmesh dispatcher.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	p, err := parse(args)
	if err != nil {
		if uo, ok := errors.AsType[unknownOption](err); ok {
			return akusage.BadOption("grep", uo.opt, stderr, 2)
		}
		fmt.Fprintf(stderr, "grep: %v\n", err)
		usage(stderr)
		return 2
	}
	return p.run(stdin, stdout, stderr)
}
