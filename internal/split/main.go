// Package split implements split, cutting a file into pieces.

package split

import (
	"github.com/gurucoyote/akmesh/internal/shared"

	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	lines := 1000
	bytes := int64(0)
	suffixLen := 2
	suffixSet := false
	numeric := false
	numericFrom := 0
	additional := ""
	chunks := 0
	verbose := false
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-d" || a == "--numeric-suffixes":
			numeric = true
			continue
		case strings.HasPrefix(a, "--numeric-suffixes="):
			numeric = true
			fmt.Sscanf(strings.TrimPrefix(a, "--numeric-suffixes="), "%d", &numericFrom)
			continue
		case a == "--additional-suffix":
			if i+1 >= len(args) {
				return 2
			}
			i++
			additional = args[i]
			continue
		case strings.HasPrefix(a, "--additional-suffix="):
			additional = strings.TrimPrefix(a, "--additional-suffix=")
			continue
		case a == "-n" || a == "--number":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				fmt.Fprintln(stderr, "split: bad number of chunks")
				return 2
			}
			chunks = n
			continue
		case strings.HasPrefix(a, "-n") && len(a) > 2:
			n, err := strconv.Atoi(a[2:])
			if err != nil || n <= 0 {
				fmt.Fprintln(stderr, "split: bad number of chunks")
				return 2
			}
			chunks = n
			continue
		}
		switch args[i] {
		case "-l", "--lines":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				fmt.Fprintln(stderr, "split: bad line count")
				return 2
			}
			lines = n
		case "-b", "--bytes":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, err := shared.ParseSize(args[i], 0)
			if err != nil || n <= 0 {
				fmt.Fprintln(stderr, "split: bad byte count")
				return 2
			}
			bytes = n
		case "--verbose":
			// GNU says which file it creates, on stdout; agents use it to
			// follow a long split.
			verbose = true
		case "-a", "--suffix-length":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 || n > 8 {
				fmt.Fprintln(stderr, "split: bad suffix length")
				return 2
			}
			suffixLen = n
			suffixSet = true
		default:
			if strings.HasPrefix(args[i], "-") && args[i] != "-" {
				fmt.Fprintf(stderr, "split: unknown option %q\n", args[i])
				return 2
			}
			positional = append(positional, args[i])
		}
	}
	input := "-"
	prefix := "x"
	if len(positional) > 0 {
		input = positional[0]
	}
	if len(positional) > 1 {
		prefix = positional[1]
	}
	var r *os.File = stdin
	if input != "-" {
		f, err := os.Open(input)
		if err != nil {
			fmt.Fprintf(stderr, "split: %v\n", err)
			return 1
		}
		defer f.Close()
		r = f
	}

	if !suffixSet {
		for chunks > capacity(suffixLen, numeric) {
			suffixLen++
		}
	}
	// Without -a the suffix grows when it runs out, as in GNU split.
	widen := !suffixSet && chunks == 0 && numericFrom == 0
	inInfo, _ := r.Stat()
	index := numericFrom
	next := func() (*os.File, error) {
		suffix, ok := suffixName(index, suffixLen, numeric, widen)
		if !ok {
			return nil, fmt.Errorf("output file suffixes exhausted")
		}
		name := prefix + suffix + additional
		index++
		if info, err := os.Stat(name); err == nil && os.SameFile(info, inInfo) {
			return nil, fmt.Errorf("'%s' would overwrite input; aborting", name)
		}
		f, err := os.Create(name)
		if err == nil && verbose {
			fmt.Fprintf(stdout, "creating file '%s'\n", name)
		}
		return f, err
	}
	var err error
	switch {
	case chunks > 0:
		err = splitChunks(r, chunks, next)
	case bytes > 0:
		err = splitBytes(r, bytes, next)
	default:
		err = splitLines(r, lines, next)
	}
	if err != nil {
		fmt.Fprintf(stderr, "split: %v\n", err)
		return 1
	}
	return 0
}

// splitChunks divides the input into chunks files of equal size, the first
// ones a byte longer when it does not divide evenly. There are always that many
// files, empty ones for a short input.
func splitChunks(r io.Reader, chunks int, next func() (*os.File, error)) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	for i := range chunks {
		size := len(data) / (chunks - i)
		if len(data)%(chunks-i) > 0 {
			size++
		}
		out, err := next()
		if err != nil {
			return err
		}
		_, err = out.Write(data[:size])
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		data = data[size:]
	}
	return nil
}

// splitLines copies the bytes as they are: a CR and a missing final newline
// belong to the content, and a line may be longer than any buffer.
func splitLines(r io.Reader, lines int, next func() (*os.File, error)) error {
	in := bufio.NewReaderSize(r, 64*1024)
	for {
		if _, err := in.Peek(1); err != nil {
			return ignoreEOF(err)
		}
		f, err := next()
		if err != nil {
			return err
		}
		out := bufio.NewWriterSize(f, 64*1024)
		var rerr error
		for count := 0; count < lines && rerr == nil; {
			var part []byte
			part, rerr = in.ReadSlice('\n')
			out.Write(part) // Flush reports the error
			if rerr == bufio.ErrBufferFull {
				rerr = nil
			} else {
				count++
			}
		}
		err = out.Flush()
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = ignoreEOF(rerr)
		}
		if err != nil {
			return err
		}
	}
}

func splitBytes(r io.Reader, size int64, next func() (*os.File, error)) error {
	in := bufio.NewReader(r)
	for {
		if _, err := in.Peek(1); err != nil {
			return ignoreEOF(err)
		}
		out, err := next()
		if err != nil {
			return err
		}
		_, err = io.CopyN(out, in, size)
		if cerr := out.Close(); ignoreEOF(err) == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
}

func ignoreEOF(err error) error {
	if err == io.EOF {
		return nil
	}
	return err
}

const suffixAlphabet = "abcdefghijklmnopqrstuvwxyz"

func alphabet(numeric bool) string {
	if numeric {
		return "0123456789"
	}
	return suffixAlphabet
}

// capacity is the number of suffixes of the given length.
func capacity(length int, numeric bool) int {
	n := 1
	for range length {
		n *= len(alphabet(numeric))
	}
	return n
}

// suffixName returns the suffix of file index. With widen the last letter of
// the alphabet in front announces a longer suffix, so the names keep sorting in
// order: xyz is followed by xzaaa.
func suffixName(index, length int, numeric, widen bool) (string, bool) {
	letters := alphabet(numeric)
	lead := ""
	if widen {
		for index >= capacity(length, numeric)/len(letters)*(len(letters)-1) {
			index -= capacity(length, numeric) / len(letters) * (len(letters) - 1)
			lead += letters[len(letters)-1:]
			length++
		}
	} else if index >= capacity(length, numeric) {
		return "", false
	}
	out := make([]byte, length)
	for i := length - 1; i >= 0; i-- {
		out[i] = letters[index%len(letters)]
		index /= len(letters)
	}
	return lead + string(out), true
}
