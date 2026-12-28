// Package cut implements cut, selecting fields, bytes and characters.

package cut

import (
	"bufio"
	"fmt"
	"github.com/gurucoyote/akmesh/internal/textout"
	akusage "github.com/gurucoyote/akmesh/internal/usage"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// badUsage prints the message in GNU's shape and returns its exit status. cut
// uses 1 for a bad command line, not 2.
func badUsage(stderr *os.File, msg string) int {
	fmt.Fprintf(stderr, "cut: %s\n", msg)
	fmt.Fprintln(stderr, "Try 'cut --help' for more information.")
	return 1
}

func inSpans(ranges []span, n int) bool {
	for _, sp := range ranges {
		if n >= sp.from && n <= sp.to {
			return true
		}
	}
	return false
}

func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	var delim string
	var fields, chars string
	onlyDelimited := false
	bytesMode := false
	complement := false
	outDelim, outSet := "", false
	var files []string
	getValue := func(i *int, attached string) (string, bool) {
		if attached != "" {
			return attached, true
		}
		if *i+1 >= len(args) {
			return "", false
		}
		*i++
		return args[*i], true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		attached := ""
		switch {
		case strings.HasPrefix(a, "--delimiter="):
			a, attached = "-d", strings.TrimPrefix(a, "--delimiter=")
		case strings.HasPrefix(a, "--fields="):
			a, attached = "-f", strings.TrimPrefix(a, "--fields=")
		case strings.HasPrefix(a, "--characters="):
			a, attached = "-c", strings.TrimPrefix(a, "--characters=")
		case strings.HasPrefix(a, "--bytes="):
			a, attached = "-b", strings.TrimPrefix(a, "--bytes=")
		case a == "--output-delimiter=":
			outDelim, outSet = "\x00", true // as in GNU cut
			continue
		case strings.HasPrefix(a, "--output-delimiter="):
			a, attached = "-o", strings.TrimPrefix(a, "--output-delimiter=")
		case strings.HasPrefix(a, "--delimiter"):
			a = "-d"
		case strings.HasPrefix(a, "--fields"):
			a = "-f"
		case strings.HasPrefix(a, "--characters"):
			a = "-c"
		case len(a) > 2 && (a[:2] == "-d" || a[:2] == "-f" || a[:2] == "-c" || a[:2] == "-b"):
			a, attached = a[:2], a[2:]
		}
		switch a {
		case "-d":
			v, ok := getValue(&i, attached)
			if !ok {
				return badUsage(stderr, "option requires an argument -- '"+a[1:]+"'")
			}
			delim = v
			if len([]rune(delim)) != 1 {
				return badUsage(stderr, "the delimiter must be a single character")
			}
		case "-f":
			v, ok := getValue(&i, attached)
			if !ok {
				return badUsage(stderr, "option requires an argument -- '"+a[1:]+"'")
			}
			if fields != "" {
				return badUsage(stderr, "only one list may be specified")
			}
			fields = v
		case "-c", "-b":
			v, ok := getValue(&i, attached)
			if !ok {
				return badUsage(stderr, "option requires an argument -- '"+a[1:]+"'")
			}
			if chars != "" {
				// GNU refuses two kinds of list instead of letting the last win.
				return badUsage(stderr, "only one list may be specified")
			}
			chars = v
			bytesMode = args[i] == "-b" || a == "-b"
		case "-o":
			v, ok := getValue(&i, attached)
			if !ok {
				return badUsage(stderr, "option requires an argument -- '"+a[1:]+"'")
			}
			outDelim, outSet = v, true
		case "--complement":
			complement = true
		case "-s", "--only-delimited":
			onlyDelimited = true
		default:
			if strings.HasPrefix(args[i], "-") && args[i] != "-" {
				return akusage.BadOption("cut", args[i], stderr, 1)
			}
			files = append(files, args[i])
		}
	}
	if (fields == "") == (chars == "") {
		return badUsage(stderr, "you must specify a list of bytes, characters, or fields")
	}
	var ranges []span
	var err error
	if fields != "" {
		ranges, err = parseList(fields)
	} else {
		ranges, err = parseList(chars)
	}
	if err != nil {
		fmt.Fprintf(stderr, "cut: %v\n", err)
		return 2
	}
	if fields != "" && delim == "" {
		delim = "\t"
	}

	join := delim
	if outSet {
		join = outDelim
	}
	// selected reports whether unit n (counted from 1) is printed, and whether
	// a new range starts there; -c and -b put the output delimiter between
	// ranges, not between characters.
	selected := func(n int) (in, starts bool) {
		for _, sp := range ranges {
			if n >= sp.from && n <= sp.to {
				in, starts = true, n == sp.from
				break
			}
		}
		if complement {
			return !in, !in && (n == 1 || inSpans(ranges, n-1))
		}
		return in, starts
	}
	w := bufio.NewWriter(stdout)
	cutLine := func(line string) {
		if fields != "" {
			parts := strings.Split(line, delim)
			if len(parts) == 1 {
				// A line without the delimiter is printed whole, as GNU
				// does, instead of leaving an empty line behind.
				if !onlyDelimited {
					w.WriteString(line)
					w.WriteByte('\n')
				}
				return
			}
			first := true
			for n, part := range parts {
				if inSpans(ranges, n+1) == complement {
					continue
				}
				if !first {
					w.WriteString(join)
				}
				first = false
				w.WriteString(part)
			}
			w.WriteByte('\n')
			return
		}
		// -c counts characters, -b counts bytes. Pieces of the line keep the
		// bytes as they are, also those that are no valid UTF-8.
		first := true
		for n := 1; line != ""; n++ {
			size := 1
			if !bytesMode {
				_, size = utf8.DecodeRuneInString(line)
			}
			if in, starts := selected(n); in {
				if starts && !first {
					w.WriteString(outDelim)
				}
				first = false
				w.WriteString(line[:size])
			}
			line = line[size:]
		}
		w.WriteByte('\n')
	}

	if len(files) == 0 {
		files = []string{"-"}
	}
	code := 0
	for _, name := range files {
		in := stdin
		if name != "-" {
			f, err := os.Open(name)
			if err != nil {
				fmt.Fprintf(stderr, "cut: %v\n", err)
				code = 1
				continue
			}
			in = f
		}
		r := bufio.NewReaderSize(in, 64*1024)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				cutLine(strings.TrimSuffix(line, "\n"))
			}
			if err != nil {
				if err != io.EOF {
					fmt.Fprintf(stderr, "cut: %v\n", err)
					code = 1
				}
				break
			}
			if _, err := w.Write(nil); err != nil {
				break // Finish reports it
			}
		}
		if in != stdin {
			in.Close()
		}
	}
	return textout.Finish(w, "cut", stderr, code, 1)
}

type span struct {
	from int
	to   int
}

// parseList parses cut-style lists: "1", "1,3", "2-4", "5-".
func parseList(list string) ([]span, error) {
	var spans []span
	const open = 1 << 30
	for part := range strings.SplitSeq(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i := strings.Index(part, "-"); i >= 0 {
			// "-2" means one to two, GNU's open start.
			from := 1
			if i > 0 {
				n, err := strconv.Atoi(part[:i])
				if err != nil || n < 1 {
					return nil, fmt.Errorf("bad list %q", list)
				}
				from = n
			}
			to := open
			if part[i+1:] != "" {
				n, err := strconv.Atoi(part[i+1:])
				if err != nil || n < 1 {
					return nil, fmt.Errorf("bad list %q", list)
				}
				to = n
			}
			if to < from {
				return nil, fmt.Errorf("decreasing range %q", part)
			}
			spans = append(spans, span{from, to})
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("bad list %q", list)
		}
		spans = append(spans, span{n, n})
	}
	if len(spans) == 0 {
		return nil, fmt.Errorf("empty list")
	}
	// GNU prints the selection in increasing order and each field once, so
	// "3,1" gives "a c" and "1-2,2-3" is the same as "1-3".
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].from != spans[j].from {
			return spans[i].from < spans[j].from
		}
		return spans[i].to < spans[j].to
	})
	merged := []span{spans[0]}
	for _, sp := range spans[1:] {
		last := &merged[len(merged)-1]
		if sp.from <= last.to {
			if sp.to > last.to {
				last.to = sp.to
			}
			continue
		}
		merged = append(merged, sp)
	}
	return merged, nil
}
