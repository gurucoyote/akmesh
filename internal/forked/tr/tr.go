// Copyright 2018 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// tr - translate or delete characters

// Synopsis:
//     tr [OPTION]... SET1 [SET2]

// Description:
//     Translate, squeeze, and/or delete characters from standard input, writing
//     to standard output.
//
//     -d, --delete: delete characters in SET1, do not translate
//
// SETs  are  specified  as  strings of characters. Most represent themselves.
// Interpreted sequences are:
//     \\        backslash
//     \a        audible BEL
//     \b        backspace
//     \f        form feed
//     \n        new line
//     \r        return
//     \t        horizontal tab
//     \v        vertical tab
//     [:alnum:] all letters and digits
//     [:alpha:] all letters
//     [:digit:] all digits
//     [:graph:] all printable characters
//     [:cntrl:] all control characters
//     [:lower:] all lower case letters
//     [:upper:] all upper case letters
//     [:space:] all whitespaces
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76, cmds/core/tr/tr.go.
// The rest of this file is the upstream source and keeps its copyright.
//
// Local changes, all of them for the way agents call tr:
//   - package tr and Run(args, stdin, stdout, stderr) instead of main();
//   - no flag package: an own parser, so the bundled -cd and -ds forms work;
//   - new: -s/--squeeze-repeats and -c/--complement. Without -c the complement
//     rule is GNU's: characters outside SET1 are translated with SET2 cycling,
//     and with -d they are what stays;
//   - sets are parsed as GNU tr does it: escapes, ranges, classes and [c*n]
//     anywhere in a set;
//   - without a non-ASCII character in the sets tr works on bytes, so "tr -cd
//     a-z" also removes bytes that are no valid UTF-8.

package tr

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gurucoyote/akmesh/internal/textout"
)

var escapeChars = map[rune]rune{
	'\\': '\\',
	'a':  '\a',
	'b':  '\b',
	'f':  '\f',
	'n':  '\n',
	'r':  '\r',
	't':  '\t',
	'v':  '\v',
}

type Set string

const (
	ALPHA  Set = "[:alpha:]"
	DIGIT  Set = "[:digit:]"
	GRAPH  Set = "[:graph:]"
	CNTRL  Set = "[:cntrl:]"
	PUNCT  Set = "[:punct:]"
	SPACE  Set = "[:space:]"
	ALNUM  Set = "[:alnum:]"
	LOWER  Set = "[:lower:]"
	UPPER  Set = "[:upper:]"
	PRINT  Set = "[:print:]"
	BLANK  Set = "[:blank:]"
	XDIGIT Set = "[:xdigit:]"
)

// The classes are the ASCII ones, as GNU has them in the C and C.UTF-8
// locales: "tr [:lower:] [:upper:]" leaves Ä as it is, because ä is not in the
// class there. Using unicode.IsUpper would also upper-case it and drift from
// the tool an agent knows (acmesh-49y).
func asciiRange(r rune, lo, hi rune) bool { return r >= lo && r <= hi }

var sets = map[Set]func(r rune) bool{
	ALNUM: func(r rune) bool {
		return asciiRange(r, '0', '9') || asciiRange(r, 'A', 'Z') || asciiRange(r, 'a', 'z')
	},
	ALPHA: func(r rune) bool { return asciiRange(r, 'A', 'Z') || asciiRange(r, 'a', 'z') },
	DIGIT: func(r rune) bool { return asciiRange(r, '0', '9') },
	GRAPH: func(r rune) bool { return r >= 0x21 && r <= 0x7e },
	CNTRL: func(r rune) bool { return r < 0x20 || r == 0x7f },
	PUNCT: func(r rune) bool {
		return r >= 0x21 && r <= 0x7e && !(asciiRange(r, '0', '9') || asciiRange(r, 'A', 'Z') || asciiRange(r, 'a', 'z'))
	},
	SPACE: func(r rune) bool { return r == ' ' || (r >= '\t' && r <= '\r') },
	LOWER: func(r rune) bool { return asciiRange(r, 'a', 'z') },
	UPPER: func(r rune) bool { return asciiRange(r, 'A', 'Z') },
	PRINT: func(r rune) bool { return r >= 0x20 && r <= 0x7e },
	BLANK: func(r rune) bool { return r == ' ' || r == '\t' },
	XDIGIT: func(r rune) bool {
		return asciiRange(r, '0', '9') || asciiRange(r, 'A', 'F') || asciiRange(r, 'a', 'f')
	},
}

// badByte marks a byte that is no part of valid UTF-8: it lies above every
// character, so no set contains it, and the byte can be written back.
const badByte = utf8.MaxRune + 1

// set is an expanded SET operand.
type set struct {
	chars []rune
	cases []int // where [:lower:] or [:upper:] starts in chars
	class bool  // a class was used
	ends  bool  // the set ends with a class
	other bool  // a class other than lower and upper was used
	fill  int   // where [c*] goes, -1 without one
	pad   rune  // its c
}

type member struct {
	r       rune
	escaped bool
}

// parseSet reads a SET operand. A character that was escaped has no special
// meaning, so ranges, classes and repeats are looked for with that in mind.
func parseSet(s string) (*set, error) {
	in := unescape(s)
	out := &set{fill: -1}
	is := func(i int, c rune) bool { return i < len(in) && in[i].r == c && !in[i].escaped }
	// closing finds c followed by "]" from i on.
	closing := func(i int, c rune) int {
		for ; i+1 < len(in); i++ {
			if is(i, c) && is(i+1, ']') {
				return i
			}
		}
		return -1
	}
	text := func(from, to int) string {
		var b strings.Builder
		for _, m := range in[from:to] {
			b.WriteRune(m.r)
		}
		return b.String()
	}
	for i := 0; i < len(in); i++ {
		out.ends = false
		if is(i, '[') {
			if end := closing(i+2, ':'); is(i+1, ':') && end > 0 {
				name := text(i, end+2)
				chars, ok := classChars(Set(name))
				if !ok {
					return nil, fmt.Errorf("invalid character class '%s'", name)
				}
				if Set(name) == LOWER || Set(name) == UPPER {
					out.cases = append(out.cases, len(out.chars))
				} else {
					out.other = true
				}
				out.class, out.ends = true, true
				out.chars = append(out.chars, chars...)
				i = end + 1
				continue
			}
			if is(i+1, '=') && is(i+3, '=') && is(i+4, ']') {
				out.chars = append(out.chars, in[i+2].r)
				i += 4
				continue
			}
			if is(i+2, '*') {
				end := i + 3
				for end < len(in) && !is(end, ']') {
					end++
				}
				if end < len(in) {
					count, err := repeatCount(text(i+3, end))
					if err != nil {
						return nil, err
					}
					if count == 0 {
						if out.fill >= 0 {
							return nil, errors.New("only one [c*] repeat construct may appear in string2")
						}
						out.fill, out.pad = len(out.chars), in[i+1].r
					}
					for range count {
						out.chars = append(out.chars, in[i+1].r)
					}
					i = end
					continue
				}
			}
		}
		if is(i+1, '-') && i+2 < len(in) {
			if in[i].r > in[i+2].r {
				return nil, fmt.Errorf("range-endpoints of '%s' are in reverse collating sequence order", text(i, i+3))
			}
			for r := in[i].r; r <= in[i+2].r; r++ {
				out.chars = append(out.chars, r)
			}
			i += 2
			continue
		}
		out.chars = append(out.chars, in[i].r)
	}
	return out, nil
}

// repeatCount reads the n of [c*n], octal with a leading zero. Empty and 0 both
// mean "as many as SET1 needs".
func repeatCount(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	base := 10
	if s[0] == '0' {
		base = 8
	}
	n, err := strconv.ParseUint(s, base, 20)
	if err != nil {
		return 0, fmt.Errorf("invalid repeat count '%s' in [c*n] construct", s)
	}
	return int(n), nil
}

func unescape(s string) []member {
	rs := []rune(s)
	var out []member
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r != '\\' || i+1 == len(rs) {
			// A lone backslash at the end stands for itself, as in GNU.
			out = append(out, member{r, false})
			continue
		}
		i++
		c := rs[i]
		if c >= '0' && c <= '7' {
			// An octal escape: \0 is a NUL byte, \12 a newline, \101 an "A".
			// GNU reads up to three digits; the value is taken modulo 256
			// (measured 24.11.2026, acmesh-bly: "tr '\0' '@'" replaces NUL).
			v := int(c - '0')
			for k := 0; k < 2 && i+1 < len(rs) && rs[i+1] >= '0' && rs[i+1] <= '7'; k++ {
				i++
				v = v*8 + int(rs[i]-'0')
			}
			out = append(out, member{rune(byte(v)), true})
			continue
		}
		if v, ok := escapeChars[c]; ok {
			c = v
		}
		out = append(out, member{c, true})
	}
	return out
}

// classChars returns the characters of a named class in ascending order.
func classChars(name Set) ([]rune, bool) {
	f, ok := sets[name]
	if !ok {
		return nil, false
	}
	var out []rune
	for r := range rune(256) {
		if f(r) {
			out = append(out, r)
		}
	}
	return out, true
}

// cmd says what happens to a character: deleted, else translated, and then
// dropped when it repeats the one before and is to be squeezed.
type cmd struct {
	bytes     bool // work on bytes, not on characters
	del       func(rune) bool
	translate func(rune) rune
	squeeze   func(rune) bool
}

func never(rune) bool { return false }

func command(args []string, p params) (*cmd, error) {
	narg := len(args)
	switch {
	case narg == 0:
		//lint:ignore ST1005 GNU-Wortlaut mit Zeilenumbruch, absichtlich so gedruckt
		return nil, fmt.Errorf("missing operand\nTry 'tr --help' for more information.")
	case narg == 1 && p.del && p.squeeze:
		//lint:ignore ST1005 GNU-Wortlaut mit Zeilenumbruch, absichtlich so gedruckt
		return nil, fmt.Errorf("missing operand after '%s'\nTwo strings must be given when both deleting and squeezing repeats.\nTry 'tr --help' for more information.", args[0])
	case narg == 1 && !p.del && !p.squeeze:
		//lint:ignore ST1005 GNU-Wortlaut mit Zeilenumbruch, absichtlich so gedruckt
		return nil, fmt.Errorf("missing operand after '%s'\nTwo strings must be given when translating.\nTry 'tr --help' for more information.", args[0])
	case narg > 1 && p.del && !p.squeeze:
		//lint:ignore ST1005 GNU-Wortlaut mit Zeilenumbruch, absichtlich so gedruckt
		return nil, fmt.Errorf("extra operand '%s'\nTry 'tr --help' for more information.", args[1])
	case narg > 2:
		return nil, fmt.Errorf("extra operand '%s'", args[2])
	}

	set1, err := parseSet(args[0])
	if err != nil {
		return nil, err
	}
	if set1.fill >= 0 {
		return nil, errors.New("the [c*] repeat construct may not appear in string1")
	}
	inSet1 := contains(set1.chars)
	if p.complement {
		listed := inSet1
		inSet1 = func(r rune) bool { return !listed(r) }
	}
	c := &cmd{
		bytes:     !strings.ContainsFunc(strings.Join(args, ""), func(r rune) bool { return r >= utf8.RuneSelf }),
		del:       never,
		translate: func(r rune) rune { return r },
		squeeze:   never,
	}
	if p.del {
		c.del = inSet1
	}
	if narg == 1 {
		if p.squeeze {
			c.squeeze = inSet1
		}
		return c, nil
	}

	set2, err := parseSet(args[1])
	if err != nil {
		return nil, err
	}
	if !p.del {
		if err := c.translation(set1, set2, p.complement); err != nil {
			return nil, err
		}
	}
	if p.squeeze {
		c.squeeze = contains(set2.chars)
	}
	return c, nil
}

func contains(chars []rune) func(rune) bool {
	in := make(map[rune]bool, len(chars))
	for _, r := range chars {
		in[r] = true
	}
	return func(r rune) bool { return in[r] }
}

// translation sets c.translate from the two sets and fills up set2.
func (c *cmd) translation(set1, set2 *set, complement bool) error {
	if set2.other {
		return errors.New("the only character classes that may appear in SET2 are 'upper' and 'lower'")
	}
	size := len(set1.chars)
	sorted := slices.Compact(slices.Sorted(slices.Values(set1.chars)))
	if complement {
		size = 256 - len(sorted)
	}
	if set2.fill >= 0 {
		missing := max(size-len(set2.chars), 0)
		set2.chars = slices.Insert(set2.chars, set2.fill, slices.Repeat([]rune{set2.pad}, missing)...)
	}
	for _, at := range set2.cases {
		if complement || !slices.Contains(set1.cases, at) {
			return errors.New("misaligned [:upper:] and/or [:lower:] construct")
		}
	}
	if len(set2.chars) == 0 {
		if size == 0 {
			return nil
		}
		return errors.New("SET2 must be non-empty")
	}
	if size > len(set2.chars) && set2.ends {
		return errors.New("when translating with string1 longer than string2,\nthe latter string must not end with a character class")
	}
	// SET2 is extended by repeating its last character.
	to := func(i int) rune { return set2.chars[min(i, len(set2.chars)-1)] }
	if complement {
		if set1.class && len(slices.Compact(slices.Clone(set2.chars))) > 1 {
			return errors.New("when translating with complemented character classes,\nstring2 must map all characters in the domain to one")
		}
		// The place of a character among those outside SET1 decides.
		c.translate = func(r rune) rune {
			before := sort.Search(len(sorted), func(i int) bool { return sorted[i] >= r })
			if before < len(sorted) && sorted[before] == r {
				return r
			}
			return to(int(r) - before)
		}
		return nil
	}
	table := make(map[rune]rune, size)
	for i, r := range set1.chars {
		table[r] = to(i)
	}
	c.translate = func(r rune) rune {
		if v, ok := table[r]; ok {
			return v
		}
		return r
	}
	return nil
}

func (c *cmd) run(stdin io.Reader, out *bufio.Writer) error {
	if c.bytes {
		return c.runBytes(stdin, out)
	}
	in := bufio.NewReader(stdin)
	prev := rune(-1)
	for {
		r, size, err := in.ReadRune()
		if err != nil {
			return ignoreEOF(err)
		}
		if r == utf8.RuneError && size == 1 {
			in.UnreadRune()
			b, _ := in.ReadByte()
			r = badByte + rune(b)
		}
		if c.del(r) {
			continue
		}
		r = c.translate(r)
		if r == prev && c.squeeze(r) {
			continue
		}
		prev = r
		if r >= badByte {
			err = out.WriteByte(byte(r - badByte))
		} else {
			_, err = out.WriteRune(r)
		}
		if err != nil {
			return nil // the caller reports it
		}
	}
}

// runBytes asks for each of the 256 bytes once, then only looks up.
func (c *cmd) runBytes(stdin io.Reader, out *bufio.Writer) error {
	var del, squeeze [256]bool
	var to [256]byte
	for r := range rune(256) {
		del[r], squeeze[r], to[r] = c.del(r), c.squeeze(r), byte(c.translate(r))
	}
	buf := make([]byte, 32*1024)
	prev := -1
	for {
		n, err := stdin.Read(buf)
		kept := buf[:0]
		for _, b := range buf[:n] {
			if del[b] {
				continue
			}
			b = to[b]
			if int(b) == prev && squeeze[b] {
				continue
			}
			prev = int(b)
			kept = append(kept, b)
		}
		if _, werr := out.Write(kept); werr != nil {
			return nil // the caller reports it
		}
		if err != nil {
			return ignoreEOF(err)
		}
	}
}

func ignoreEOF(err error) error {
	if err == io.EOF {
		return nil
	}
	return err
}

// params is what the command line asked for.
type params struct {
	del        bool
	squeeze    bool
	complement bool
}

// parseFlags reads -d, -s and -c, bundled as -ds or -cd like GNU allows.
func parseFlags(args []string) (params, []string, error) {
	var p params
	for i, a := range args {
		switch {
		case a == "--":
			return p, args[i+1:], nil
		case strings.HasPrefix(a, "--"):
			switch a {
			case "--delete":
				p.del = true
			case "--squeeze-repeats":
				p.squeeze = true
			case "--complement":
				p.complement = true
			default:
				return p, nil, fmt.Errorf("unknown option %q", a)
			}
		case strings.HasPrefix(a, "-") && len(a) > 1:
			for _, c := range a[1:] {
				switch c {
				case 'd':
					p.del = true
				case 's':
					p.squeeze = true
				case 'c', 'C':
					p.complement = true
				default:
					return p, nil, fmt.Errorf("unknown option %q", "-"+string(c))
				}
			}
		default:
			// As in GNU tr the options end here: SET2 may start with a dash.
			return p, args[i:], nil
		}
	}
	return p, nil, nil
}

// Run implements tr for the akmesh dispatcher.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	p, rest, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(stderr, "tr: %v\n", err)
		return 1
	}
	c, err := command(rest, p)
	if err != nil {
		fmt.Fprintf(stderr, "tr: %v\n", err)
		return 1
	}
	out := bufio.NewWriter(stdout)
	code := 0
	if err := c.run(stdin, out); err != nil {
		fmt.Fprintf(stderr, "tr: read error: %v\n", err)
		code = 1
	}
	return textout.Finish(out, "tr", stderr, code, 1)
}
