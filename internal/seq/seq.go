// Package seq implements seq, printing a sequence of numbers, the GNU way.
// seq prints a sequence of numbers the way GNU seq does.
//
// akmesh's own implementation: the u-root command rejects "-s," (the flag
// package reads it as an unknown flag), writes Go's raw number formatting, and
// reports a bad number with a timestamp (measured 24.11.2026, acmesh-efg).
//
// GNU prints the numbers with the precision of its arguments: "seq 1.0 3"
// gives 1.0 2.0 3.0, "seq 0.5 0.5 2" gives 0.5 1.0 1.5 2.0, and only plain
// integers when every argument is one.
package seq

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/gurucoyote/akmesh/internal/textout"
)

// decimals counts the digits after the decimal point in a literal, moved by its
// exponent: 1.5e1 has none, 1e-2 has two.
func decimals(s string) int {
	mantissa, exp, _ := strings.Cut(strings.ToLower(s), "e")
	e, _ := strconv.Atoi(exp)
	_, frac, _ := strings.Cut(mantissa, ".")
	return max(len(frac)-e, 0)
}

// formatNumber writes v with exactly d decimals.
func formatNumber(v float64, d int) string {
	return strconv.FormatFloat(v, 'f', d, 64)
}

// padZero pads s with leading zeros to n characters, after the minus sign.
func padZero(s string, n int) string {
	if len(s) >= n {
		return s
	}
	zeros := strings.Repeat("0", n-len(s))
	if strings.HasPrefix(s, "-") {
		return "-" + zeros + s[1:]
	}
	return zeros + s
}

// parseFormat turns the -f format into one for Go's fmt. Like GNU it wants
// exactly one directive for a floating point number.
func parseFormat(format string) (string, error) {
	var b strings.Builder
	found := false
	for i := 0; i < len(format); i++ {
		b.WriteByte(format[i])
		if format[i] != '%' {
			continue
		}
		if strings.HasPrefix(format[i+1:], "%") {
			i++
			b.WriteByte('%')
			continue
		}
		if found {
			return "", fmt.Errorf("format '%s' has too many %% directives", format)
		}
		found = true
		spec := format[i+1:]
		n := len(spec) - len(strings.TrimLeft(spec, "-+#0 "))
		n += len(spec[n:]) - len(strings.TrimLeft(spec[n:], "0123456789"))
		precision := false
		if strings.HasPrefix(spec[n:], ".") {
			precision = true
			n++
			n += len(spec[n:]) - len(strings.TrimLeft(spec[n:], "0123456789"))
		}
		if n == len(spec) {
			return "", fmt.Errorf("format '%s' ends in %%", format)
		}
		if !strings.ContainsRune("feEgG", rune(spec[n])) {
			return "", fmt.Errorf("format '%s' has unknown %%%c directive", format, spec[n])
		}
		b.WriteString(spec[:n])
		if !precision {
			b.WriteString(".6") // C's default, Go prints as many digits as needed
		}
		b.WriteByte(spec[n])
		i += n + 1
	}
	if !found {
		return "", fmt.Errorf("format '%s' has no %% directive", format)
	}
	return b.String(), nil
}

// Run is the command.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	sep := "\n"
	format := ""
	sameWidth := false
	var operands []string
	bad := func(err error) int {
		fmt.Fprintf(stderr, "seq: %v\n", err)
		fmt.Fprintf(stderr, "Try 'seq --help' for more information.\n")
		return 1
	}
	take := func(i *int, glued, opt string) (string, error) {
		if glued != "" {
			return glued, nil
		}
		*i++
		if *i >= len(args) {
			return "", fmt.Errorf("option requires an argument -- '%s'", opt)
		}
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			operands = append(operands, args[i+1:]...)
			i = len(args)
		case a == "--help":
			fmt.Fprint(stdout, `Usage: seq [OPTION]... LAST
  or:  seq [OPTION]... FIRST LAST
  or:  seq [OPTION]... FIRST INCREMENT LAST
Print numbers from FIRST to LAST, in steps of INCREMENT.

  -f, --format=FORMAT      use printf style floating point FORMAT
  -s, --separator=STRING   separate numbers with STRING (default newline)
  -w, --equal-width        pad numbers with leading zeros to equal width
`)
			return 0
		case a == "-w" || a == "--equal-width":
			sameWidth = true
		case a == "-s" || a == "--separator" || strings.HasPrefix(a, "--separator=") || (strings.HasPrefix(a, "-s") && len(a) > 2):
			glued := ""
			switch {
			case strings.HasPrefix(a, "--separator="):
				glued = strings.TrimPrefix(a, "--separator=")
			case a != "-s":
				glued = a[2:]
			}
			v, err := take(&i, glued, "s")
			if err != nil {
				return bad(err)
			}
			sep = v
		case a == "-f" || a == "--format" || strings.HasPrefix(a, "--format=") || (strings.HasPrefix(a, "-f") && len(a) > 2):
			glued := ""
			switch {
			case strings.HasPrefix(a, "--format="):
				glued = strings.TrimPrefix(a, "--format=")
			case a != "-f":
				glued = a[2:]
			}
			v, err := take(&i, glued, "f")
			if err != nil {
				return bad(err)
			}
			format = v
		case len(a) > 1 && a[0] == '-' && a != "-" && !isNumber(a):
			return bad(fmt.Errorf("invalid option -- '%s'", strings.TrimPrefix(a, "-")))
		default:
			operands = append(operands, a)
		}
	}
	if len(operands) == 0 {
		return bad(fmt.Errorf("missing operand"))
	}
	if len(operands) > 3 {
		return bad(fmt.Errorf("extra operand: '%s'", operands[3]))
	}
	// FIRST and INCREMENT decide how many decimals are printed, LAST does not.
	texts := [3]string{"1", "1", operands[len(operands)-1]}
	if len(operands) > 1 {
		texts[0] = operands[0]
	}
	if len(operands) > 2 {
		texts[1] = operands[1]
	}
	var nums [3]float64
	var ints [3]int64
	whole := true
	for i, s := range texts {
		v, err := parse(s)
		if err != nil {
			return bad(err)
		}
		nums[i] = v
		if ints[i], err = strconv.ParseInt(s, 10, 64); err != nil {
			whole = false
		}
	}
	first, step, last := nums[0], nums[1], nums[2]
	if step == 0 {
		return bad(fmt.Errorf("invalid Zero increment value: '%s'", texts[1]))
	}
	if format != "" {
		f, err := parseFormat(format)
		if err != nil {
			return bad(err)
		}
		if sameWidth {
			return bad(fmt.Errorf("format string may not be specified when printing equal width strings"))
		}
		format = f
	}
	d := max(decimals(texts[0]), decimals(texts[1]))

	// The width that -w pads to: the longer of the endpoints as printed.
	w := 0
	if sameWidth {
		w = max(len(formatNumber(first, d)), len(formatNumber(last, d)))
	}

	// The numbers go out as they are made: the range may be endless, and the
	// reader may leave early.
	out := bufio.NewWriter(stdout)
	any := false
	put := func(s string) bool {
		if any {
			out.WriteString(sep)
		}
		any = true
		if sameWidth {
			s = padZero(s, w)
		}
		_, err := out.WriteString(s)
		return err == nil
	}
	if whole && format == "" {
		// A float64 loses digits from 2^53 on.
		by := ints[1]
		for v := ints[0]; (by > 0 && v <= ints[2]) || (by < 0 && v >= ints[2]); v += by {
			if !put(strconv.FormatInt(v, 10)) || (by > 0 && v > math.MaxInt64-by) || (by < 0 && v < math.MinInt64-by) {
				break
			}
		}
	} else {
		// Steps drift; count them and multiply, as GNU does.
		n := math.Floor((last-first)/step+1e-9) + 1
		for i := 0.0; i < n; i++ {
			v := first + i*step
			s := formatNumber(v, d)
			if format != "" {
				s = fmt.Sprintf(format, v)
			}
			if !put(s) {
				break
			}
		}
	}
	if any {
		out.WriteString("\n")
	}
	return textout.Finish(out, "seq", stderr, 0, 1)
}

// parse reads a number the way GNU reads one, with its own error text.
func parse(s string) (float64, error) {
	v, err := strconv.ParseFloat(s, 64)
	if err == nil && math.IsNaN(v) {
		return 0, fmt.Errorf("invalid 'not-a-number' argument: '%s'", s)
	}
	if err != nil {
		return 0, fmt.Errorf("invalid floating point argument: '%s'", s)
	}
	return v, nil
}

// isNumber reports whether s is a number, so that "-3" is an operand and not
// an option.
func isNumber(s string) bool {
	if s == "" {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}
