// Package shared holds the file helpers several small commands need, so that
// they are written once and not copied into each command (acmesh-mq1).

package shared

import (
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

func OpenInputs(names []string, stdin *os.File, stderr *os.File, cmd string) ([]io.Reader, int) {
	if len(names) == 0 {
		return []io.Reader{stdin}, 0
	}
	var readers []io.Reader
	for _, name := range names {
		if name == "-" {
			readers = append(readers, stdin)
			continue
		}
		f, err := os.Open(name)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return nil, 1
		}
		readers = append(readers, f)
	}
	return readers, 0
}

func CloseInputs(readers []io.Reader) {
	for _, r := range readers {
		if c, ok := r.(io.Closer); ok && c != os.Stdin {
			c.Close()
		}
	}
}

func ReadAllLines(r io.Reader) ([]string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	text := string(data)
	if text == "" {
		return nil, nil
	}
	text = strings.TrimSuffix(text, "\n")
	text = strings.TrimSuffix(text, "\r")
	return strings.Split(text, "\n"), nil
}

// ParseSize reads a size operand: plain bytes, K/M/G suffixes, and the
// + and - forms that grow or shrink an existing file.
func ParseSize(s string, cur int64) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	rel := byte(0)
	switch s[0] {
	case '+', '-':
		rel = s[0]
		s = s[1:]
	}
	mult := int64(1)
	if len(s) > 0 {
		switch s[len(s)-1] {
		case 'K', 'k':
			mult = 1024
			s = s[:len(s)-1]
		case 'M', 'm':
			mult = 1024 * 1024
			s = s[:len(s)-1]
		case 'G', 'g':
			mult = 1024 * 1024 * 1024
			s = s[:len(s)-1]
		}
	}
	// Unsigned: the sign is gone already, "+-5" is no size.
	u, err := strconv.ParseUint(s, 10, 63)
	if err != nil || int64(u) > (math.MaxInt64-max(cur, 0))/mult {
		return 0, fmt.Errorf("bad size %q", s)
	}
	n := int64(u) * mult
	switch rel {
	case '+':
		return cur + n, nil
	case '-':
		return cur - n, nil
	}
	return n, nil
}
