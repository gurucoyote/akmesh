// Copyright 2013-2017 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76, cmds/core/comm/comm.go.
//
// Local changes in akmesh (acmesh-y16), all measured against GNU coreutils 9.7:
//
//   - The flag package is gone, so the spellings GNU documents work: -12, -13,
//     -23, -123 as one argument, and the long forms --total, --check-order,
//     --nocheck-order and --output-delimiter=STR.
//   - Empty lines are printed. u-root dropped every record whose output would
//     have been two tabs, which is exactly an empty common line.
//   - A trailing tab is no longer trimmed: GNU keeps the tabs of the columns
//     before the printed one, so a common empty line is "\t\t".
//   - A suppressed column no longer indents the record: "comm -12" prints the
//     common lines without leading tabs, as GNU does.
//   - "-" means standard input, as in GNU.
//   - The two files are read in one loop instead of three goroutines; the
//     output order is the same and an error in one file no longer leaves
//     goroutines behind.

// comm compares two sorted files line by line.
//
// Synopsis:
//
//	comm [OPTION]... FILE1 FILE2
//
// Description:
//
//	Produce three tab separated columns: lines only in FILE1, lines only in
//	FILE2 and lines in both. A file name of - means standard input.
//
// Options:
//
//	-1              suppress column 1 (lines only in FILE1)
//	-2              suppress column 2 (lines only in FILE2)
//	-3              suppress column 3 (lines in both)
//	--output-delimiter=STR  separate columns with STR instead of a tab
//	--total         print a final line with the counts per column and the sum
//	--check-order   stop when a file is not sorted
//	--nocheck-order accept unsorted files; without either, an unsorted file is
//	                reported once a line had no partner, and the status is 1
package comm

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gurucoyote/akmesh/internal/textout"
)

// params is the parsed command line.
type params struct {
	sup        [3]bool
	total      bool
	checkOrder bool
	noOrder    bool
	delim      string
	files      []string
}

// parse reads the arguments the way GNU's getopt would: glued short flags
// (-12, -123) are one word, long options may carry =VALUE.
func parse(args []string) (*params, error) {
	p := &params{delim: "\t"}
	for i := range args {
		a := args[i]
		switch {
		case a == "--":
			p.files = append(p.files, args[i+1:]...)
			return p, nil
		case a == "--help" || a == "-h":
			return nil, errHelp
		case strings.HasPrefix(a, "--"):
			name, val, hasVal := strings.Cut(a[2:], "=")
			switch name {
			case "total":
				p.total = true
			case "check-order":
				p.checkOrder, p.noOrder = true, false
			case "nocheck-order":
				p.checkOrder, p.noOrder = false, true
			case "output-delimiter":
				if !hasVal {
					return nil, fmt.Errorf("option '--output-delimiter' requires an argument")
				}
				p.delim = val
			default:
				return nil, fmt.Errorf("unrecognized option '--%s'", name)
			}
		case len(a) > 1 && a[0] == '-':
			if a == "-" {
				p.files = append(p.files, a)
				continue
			}
			for _, c := range a[1:] {
				switch c {
				case '1', '2', '3':
					p.sup[c-'1'] = true
				default:
					return nil, fmt.Errorf("invalid option -- '%c'", c)
				}
			}
		default:
			p.files = append(p.files, a)
		}
	}
	return p, nil
}

// errHelp asks the caller to print the usage text.
var errHelp = fmt.Errorf("help requested")

// lines splits the input on line breaks and keeps an unterminated last line,
// as GNU does.
func lines(r io.Reader) ([]string, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	var out []string
	for {
		s, err := br.ReadString('\n')
		if s != "" {
			out = append(out, strings.TrimSuffix(s, "\n"))
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

// Run is the entry point for the dispatcher: it returns the exit status.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	p, err := parse(args)
	if err != nil {
		if err == errHelp {
			return 0
		}
		fmt.Fprintf(stderr, "comm: %v\n", err)
		fmt.Fprintf(stderr, "Try 'comm --help' for more information.\n")
		return 1
	}
	if len(p.files) != 2 {
		fmt.Fprintf(stderr, "comm: missing operand\n")
		fmt.Fprintf(stderr, "Try 'comm --help' for more information.\n")
		return 1
	}
	var lists [2][]string
	for i, name := range p.files {
		var r io.Reader = stdin
		if name != "-" {
			f, err := os.Open(name)
			if err != nil {
				fmt.Fprintf(stderr, "comm: %s\n", errText(err))
				return 1
			}
			defer f.Close()
			r = f
		}
		list, err := lines(r)
		if err != nil {
			fmt.Fprintf(stderr, "comm: %s: %v\n", name, err)
			return 1
		}
		lists[i] = list
	}

	// Column prefix: one delimiter for every earlier column that is not
	// suppressed. A record of a suppressed column is not printed at all.
	prefix := func(col int) string {
		var b strings.Builder
		for c := range col {
			if !p.sup[c] {
				b.WriteString(p.delim)
			}
		}
		return b.String()
	}
	w := bufio.NewWriter(stdout)
	var counts [3]int
	emit := func(col int, text string) {
		counts[col]++
		if p.sup[col] {
			return
		}
		w.WriteString(prefix(col))
		w.WriteString(text)
		w.WriteString("\n")
	}
	code := 0
	pos := [2]int{}
	unpaired := false
	var warned [2]bool
	// next steps to the following line of a file. As in GNU comm the order only
	// matters once a line had no partner, unless --check-order was given.
	next := func(file int) bool {
		list := lists[file]
		pos[file]++
		at := pos[file]
		if p.noOrder || warned[file] || at >= len(list) || list[at-1] <= list[at] || !(unpaired || p.checkOrder) {
			return true
		}
		warned[file] = true
		fmt.Fprintf(stderr, "comm: file %d is not in sorted order\n", file+1)
		code = 1
		return !p.checkOrder
	}
	a, b := lists[0], lists[1]
	for pos[0] < len(a) || pos[1] < len(b) {
		i, j := pos[0], pos[1]
		ok := true
		switch {
		case j == len(b) || (i < len(a) && a[i] < b[j]):
			emit(0, a[i])
			unpaired = true
			ok = next(0)
		case i == len(a) || a[i] > b[j]:
			emit(1, b[j])
			unpaired = true
			ok = next(1)
		default:
			emit(2, a[i])
			ok = next(0) && next(1)
		}
		if !ok {
			return textout.Finish(w, "comm", stderr, code, 1)
		}
	}
	if code != 0 {
		fmt.Fprintln(stderr, "comm: input is not in sorted order")
	}
	if p.total {
		// GNU prints all three counts with the delimiter, then the word
		// "total", even when a column is suppressed (measured 23.11.2026:
		// "4\t6\t0\ttotal").
		fmt.Fprintf(w, "%d%s%d%s%d%stotal\n", counts[0], p.delim, counts[1], p.delim, counts[2], p.delim)
	}
	return textout.Finish(w, "comm", stderr, code, 1)
}

// errText is GNU's wording for a file that cannot be opened.
func errText(err error) string {
	if pe, ok := err.(*os.PathError); ok {
		return fmt.Sprintf("%s: %v", pe.Path, pe.Err)
	}
	return err.Error()
}
