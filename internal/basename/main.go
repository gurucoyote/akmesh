// Package basename implements basename, the name without its directory.

package basename

import (
	"fmt"
	"os"
	"strings"
)

// seps are the separators of this platform: a backslash is an ordinary
// character in a unix file name.
const seps = "/" + string(os.PathSeparator)

// Run implements basename [-a] [-s SUFFIX] NAME...
func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	var suffix string
	var names []string
	multiple := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			names = args[i+1:]
			break
		}
		if len(a) < 2 || a[0] != '-' {
			// The options end at the first name, as in GNU.
			names = args[i:]
			break
		}
		if v, ok := strings.CutPrefix(a, "--suffix="); ok {
			suffix, multiple = v, true
			continue
		}
		if len(a) > 2 && a[:2] == "-s" {
			suffix, multiple = a[2:], true
			continue
		}
		switch a {
		case "-a", "--multiple":
			multiple = true
		case "-s", "--suffix":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "basename: option needs an argument")
				return 2
			}
			i++
			suffix, multiple = args[i], true
		case "-z", "--zero":
			fmt.Fprintln(stderr, "basename: -z is not supported")
			return 2
		default:
			fmt.Fprintf(stderr, "basename: unknown option %q\n", a)
			return 2
		}
	}
	if len(names) == 0 {
		fmt.Fprintln(stderr, "basename: missing operand")
		return 2
	}
	// basename NAME SUFFIX: the second bare operand is a suffix, not a name.
	if len(names) == 2 && !multiple {
		suffix = names[1]
		names = names[:1]
	}
	for _, name := range names {
		base := strings.TrimRight(name, seps)
		if base == "" && name != "" {
			base = "/"
		} else if i := strings.LastIndexAny(base, seps); i >= 0 {
			base = base[i+1:]
		}
		if suffix != "" && base != suffix && strings.HasSuffix(base, suffix) {
			base = strings.TrimSuffix(base, suffix)
		}
		fmt.Fprintln(stdout, base)
	}
	return 0
}
