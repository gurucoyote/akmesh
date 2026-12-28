package tools

// zstd: the compressor the container world settled on. gzip is here, xz is a
// ticket; without zstd a .tar.zst cannot be opened at all, and `tar --zstd`
// fails in a way that looks like a broken archive.
//
// The flags are the original's (zstd 1.5): -d/--decompress, -c/--stdout,
// -k/--keep, --rm, -f/--force, -t/--test, -o FILE, -#level, -q/--quiet.
// Unlike gzip, zstd keeps the source file; only --rm removes it (measured with
// zstd 1.5.5).
//
// The codec is the pure-Go one already in the module tree
// (github.com/klauspost/compress/zstd), so the binary stays static.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

func runZstd(args []string, stdin, stdout, stderr *os.File) int {
	decompress := false
	toStdout := false
	remove := false
	force := false
	test := false
	quiet := false
	level := zstd.SpeedDefault
	outName := ""
	var files []string

	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			files = append(files, args[i+1:]...)
			break
		}
		if a == "-" || !strings.HasPrefix(a, "-") {
			files = append(files, a)
			continue
		}
		if strings.HasPrefix(a, "--") {
			switch a {
			case "--decompress", "--uncompress":
				decompress = true
			case "--stdout":
				toStdout = true
			case "--keep":
				remove = false
			case "--rm":
				remove = true
			case "--force":
				force = true
			case "--test":
				test = true
			case "--quiet":
				quiet = true
			case "--version":
				fmt.Fprintln(stdout, "zstd (klauspost/compress, pure Go)")
				return 0
			case "--help":
				return zstdUsage(stdout)
			default:
				return zstdBadFlag(stderr, a)
			}
			continue
		}
		// short flags, possibly joined, possibly with a level number
		if lvl, ok := zstdLevel(a); ok {
			level = lvl
			continue
		}
		for j := 1; j < len(a); j++ {
			switch a[j] {
			case 'd':
				decompress = true
			case 'c':
				toStdout = true
			case 'k':
				remove = false
			case 'f':
				force = true
			case 't':
				test = true
			case 'q':
				quiet = true
			case 'o':
				rest := a[j+1:]
				if rest == "" {
					i++
					if i >= len(args) {
						return zstdBadFlag(stderr, "-o needs a file name")
					}
					rest = args[i]
				}
				outName = rest
				j = len(a)
			case 'h':
				return zstdUsage(stdout)
			default:
				return zstdBadFlag(stderr, fmt.Sprintf("unknown option -%c", a[j]))
			}
		}
	}
	if outName != "" && len(files) != 1 {
		return zstdBadFlag(stderr, "-o needs exactly one input file")
	}

	fail := false
	if len(files) == 0 {
		files = []string{"-"}
	}
	for _, name := range files {
		if err := zstdOne(name, outName, decompress, toStdout, remove, force, test, quiet, level, stdin, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "zstd: %v\n", err)
			fail = true
		}
	}
	if fail {
		return 1
	}
	return 0
}

func zstdOne(name, outName string, decompress, toStdout, remove, force, test, quiet bool, level zstd.EncoderLevel, stdin, stdout, stderr *os.File) error {
	in := stdin
	if name == "-" {
		remove = false
		toStdout = toStdout || outName == ""
	} else {
		var err error
		if in, err = os.Open(name); err != nil {
			return err
		}
		defer in.Close()
	}
	st, err := in.Stat()
	if err != nil {
		return err
	}
	if st.IsDir() {
		return fmt.Errorf("%s is a directory -- ignored", name)
	}

	if test {
		if err := zstdStream(in, io.Discard, true, level); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if !quiet {
			fmt.Fprintf(stderr, "%s: ok\n", name)
		}
		return nil
	}

	if toStdout || outName == "-" {
		if err := zstdStream(in, stdout, decompress, level); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}

	target := outName
	if target == "" {
		if decompress {
			target = zstdStripped(name)
			if target == name {
				return fmt.Errorf("%s: not a compressed file name (use -c or -o)", name)
			}
		} else {
			target = name + ".zst"
		}
	}
	old, err := os.Stat(target)
	if err == nil && os.SameFile(old, st) {
		return fmt.Errorf("%s: input and output are the same file", target)
	}
	if err == nil && !force && old.Mode().IsRegular() {
		return fmt.Errorf("%s exists; use -f to overwrite", target)
	}
	if err == nil && !old.Mode().IsRegular() {
		// /dev/null and the like are written to, not replaced or removed.
		out, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		return errors.Join(zstdStream(in, out, decompress, level), out.Close())
	}
	// Written beside the target: a damaged archive must not cost the old file.
	mode := os.FileMode(0o644)
	if st.Mode().IsRegular() {
		mode = st.Mode().Perm()
	}
	out, err := os.CreateTemp(filepath.Dir(target), ".zstd-*")
	if err != nil {
		return err
	}
	err = zstdStream(in, out, decompress, level)
	if err == nil {
		err = out.Chmod(mode)
	}
	if err = errors.Join(err, out.Close()); err == nil {
		if st.Mode().IsRegular() {
			_ = os.Chtimes(out.Name(), st.ModTime(), st.ModTime())
		}
		err = os.Rename(out.Name(), target)
	}
	if err != nil {
		os.Remove(out.Name())
		return fmt.Errorf("%s: %w", name, err)
	}
	if !quiet {
		fmt.Fprintf(stderr, "%s -> %s\n", name, target)
	}
	if remove {
		in.Close()
		if err := os.Remove(name); err != nil {
			return fmt.Errorf("%s: compressed, but the source stayed: %w", name, err)
		}
	}
	return nil
}

func zstdStream(in io.Reader, out io.Writer, decompress bool, level zstd.EncoderLevel) error {
	if decompress {
		dec, err := zstd.NewReader(nil)
		if err != nil {
			return err
		}
		defer dec.Close()
		first := &firstByte{r: in}
		if err := dec.Reset(first); err != nil {
			return err
		}
		if _, err = io.Copy(out, dec); err == nil && !first.seen {
			err = io.ErrUnexpectedEOF // nothing at all is no archive
		}
		return err
	}
	enc, err := zstd.NewWriter(out, zstd.WithEncoderLevel(level))
	if err != nil {
		return err
	}
	if _, err := io.Copy(enc, in); err != nil {
		enc.Close()
		return err
	}
	return enc.Close()
}

// firstByte notes whether there was any input.
type firstByte struct {
	r    io.Reader
	seen bool
}

func (f *firstByte) Read(p []byte) (int, error) {
	n, err := f.r.Read(p)
	f.seen = f.seen || n > 0
	return n, err
}

// zstdStripped maps a compressed name to its original: a.tzst -> a.tar,
// a.zst -> a, and anything else stays itself so the caller can complain.
func zstdStripped(name string) string {
	for _, suffix := range []string{".tzst", ".zst"} {
		if strings.HasSuffix(name, suffix) {
			out := strings.TrimSuffix(name, suffix)
			if suffix == ".tzst" {
				return out + ".tar"
			}
			return out
		}
	}
	return name
}

// zstdLevel reads "-19", "-3" or "--fast" as the compression level.
func zstdLevel(a string) (zstd.EncoderLevel, bool) {
	body := strings.TrimPrefix(a, "-")
	if body == "" {
		return 0, false
	}
	for _, c := range body {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	switch {
	case len(body) >= 2 || body == "9":
		return zstd.SpeedBestCompression, true
	case body == "8" || body == "7" || body == "6":
		return zstd.SpeedBetterCompression, true
	case body == "4" || body == "5":
		return zstd.SpeedDefault, true
	default:
		return zstd.SpeedFastest, true
	}
}

func zstdBadFlag(stderr *os.File, msg string) int {
	fmt.Fprintf(stderr, "zstd: %s\n", msg)
	fmt.Fprintln(stderr, "usage: zstd [-d] [-c] [-k] [--rm] [-f] [-t] [-q] [-o FILE] [-1..-19] [FILE...]")
	return 2
}

func zstdUsage(w io.Writer) int {
	fmt.Fprintln(w, "usage: zstd [-d] [-c] [-k] [--rm] [-f] [-t] [-q] [-o FILE] [-1..-19] [FILE...]")
	fmt.Fprintln(w, "  -d, --decompress  decompress instead of compress")
	fmt.Fprintln(w, "  -c, --stdout      write to stdout, keep every source")
	fmt.Fprintln(w, "  -k, --keep        keep the source file (default)")
	fmt.Fprintln(w, "  --rm              remove the source file afterwards")
	fmt.Fprintln(w, "  -f, --force       overwrite an existing target")
	fmt.Fprintln(w, "  -t, --test        check a compressed file, write nothing")
	fmt.Fprintln(w, "  -o FILE           write to FILE (one input only)")
	fmt.Fprintln(w, "  -1..-19           compression level (default -3)")
	fmt.Fprintln(w, "  -q, --quiet       no progress line per file")
	fmt.Fprintln(w, "With no FILE, stdin is compressed or decompressed to stdout.")
	return 0
}
