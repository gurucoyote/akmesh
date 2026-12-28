package sedawk

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/benhoyt/goawk/interp"
	"github.com/benhoyt/goawk/lexer"
	"github.com/benhoyt/goawk/parser"
	"github.com/rwtodd/Go.Sed/sed"
)

// runSed implements sed through the Go.Sed engine: -e, -f, -n, -i and -E.
//
// The engine is forked (scripts/apply-go-sed-fork.sh): a basic regular
// expression is translated to Go's syntax, so \(...\)/\1 and & work, the
// leftmost longest match wins, and "." matches a newline. Without -E the
// pattern is read the way GNU sed reads it; with -E the operators are written
// unescaped and nothing is translated. What stays open: back references inside
// the search pattern (\(a\)\1) need an engine with backtracking, and the error
// says so.
func runSed(args []string, stdin *os.File, stdout, stderr *os.File) int {
	var programs []string
	quiet := false
	extended := false
	inPlace := false
	suffix := ""
	zeroTerminated := false
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case "-e", "--expression":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "sed: -e needs an argument")
				return 2
			}
			i++
			programs = append(programs, args[i])
		case "-f", "--file":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "sed: -f needs an argument")
				return 2
			}
			i++
			data, err := os.ReadFile(args[i])
			if err != nil {
				fmt.Fprintf(stderr, "sed: %v\n", err)
				return 1
			}
			programs = append(programs, string(data))
		case "-E", "-r", "--regexp-extended":
			extended = true
		case "-n", "--quiet", "--silent":
			quiet = true
		case "-i", "--in-place":
			inPlace = true
		case "-z", "--zero-terminated", "--null-data":
			// GNU -z: records end at NUL instead of a line break, and the
			// output is separated by NUL too (acmesh-d9e).
			zeroTerminated = true
		default:
			if script, ok := strings.CutPrefix(args[i], "--expression="); ok {
				programs = append(programs, script)
				continue
			}
			if strings.HasPrefix(args[i], "-") && args[i] != "-" && !strings.HasPrefix(args[i], "--") && len(args[i]) > 2 {
				// Glued short flags, as an agent writes them: -zn, -nE, -Ez.
				// -i takes the rest as the backup suffix, so -in is not -i -n: that
				// reading would leave an empty file behind.
				arg := args[i]
				bad := false
			letters:
				for j, letter := range arg[1:] {
					switch letter {
					case 'n':
						quiet = true
					case 'E', 'r':
						extended = true
					case 'z':
						zeroTerminated = true
					case 'e':
						script := arg[j+2:]
						if script == "" {
							if i+1 >= len(args) {
								fmt.Fprintln(stderr, "sed: -e needs an argument")
								return 2
							}
							i++
							script = args[i]
						}
						programs = append(programs, script)
						break letters
					case 'i':
						inPlace = true
						suffix = arg[j+2:]
						break letters
					default:
						bad = true
					}
				}
				if bad {
					fmt.Fprintf(stderr, "sed: unknown option %q\n", args[i])
					return 2
				}
				continue
			}
			if strings.HasPrefix(args[i], "-") && args[i] != "-" {
				fmt.Fprintf(stderr, "sed: unknown option %q\n", args[i])
				return 2
			}
			files = append(files, args[i])
		}
	}
	if len(programs) == 0 {
		if len(files) == 0 {
			fmt.Fprintln(stderr, "sed: no program")
			return 2
		}
		programs = append(programs, files[0])
		files = files[1:]
	}
	program := strings.Join(programs, "\n")
	var eng *sed.Engine
	var err error
	switch {
	case quiet && extended:
		eng, err = sed.NewQuietExtended(strings.NewReader(program))
	case quiet:
		eng, err = sed.NewQuiet(strings.NewReader(program))
	case extended:
		eng, err = sed.NewExtended(strings.NewReader(program))
	default:
		eng, err = sed.New(strings.NewReader(program))
	}
	if err != nil {
		fmt.Fprintf(stderr, "sed: %v\n", err)
		return 1
	}
	if zeroTerminated {
		eng.Delim = 0
	}
	in := &inputs{names: files, stdin: stdin, stderr: stderr, sep: eng.Delim}
	if !inPlace {
		// Several files are one stream: line numbers go on and "$" is the last
		// line of the last file.
		if len(files) == 0 {
			in.names = []string{"-"}
		}
		if _, err := io.Copy(stdout, eng.Wrap(in)); err != nil {
			fmt.Fprintf(stderr, "sed: %v\n", err)
			return 1
		}
		return in.code
	}
	code := 0
	for _, name := range files {
		in.names, in.code = []string{name}, 0
		in.last = in.sep
		var out bytes.Buffer
		_, err := io.Copy(&out, eng.Wrap(in))
		if err == nil && in.code == 0 {
			err = writeInPlace(name, suffix, out.Bytes())
		}
		if err != nil {
			fmt.Fprintf(stderr, "sed: %v\n", err)
			in.code = 1
		}
		code = max(code, in.code)
	}
	return code
}

// inputs reads the named files as one stream and supplies the record separator
// when a file ends without one and another follows. A file that cannot be read
// is reported and skipped.
type inputs struct {
	names  []string
	stdin  io.Reader
	stderr io.Writer
	sep    byte
	cur    *bufio.Reader
	file   *os.File // nil for stdin
	name   string
	last   byte // the last byte handed out
	any    bool // whether there was one
	code   int
}

func (in *inputs) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if in.cur == nil {
			if len(in.names) == 0 {
				return 0, io.EOF
			}
			in.name, in.names = in.names[0], in.names[1:]
			var src io.Reader = in.stdin
			if in.name != "-" {
				f, err := os.Open(in.name)
				if err != nil {
					fmt.Fprintf(in.stderr, "sed: %v\n", err)
					in.code = 2
					continue
				}
				in.file, src = f, f
			}
			in.cur = bufio.NewReader(src)
			if in.any && in.last != in.sep {
				if _, err := in.cur.Peek(1); err == nil {
					p[0], in.last = in.sep, in.sep
					return 1, nil
				}
			}
		}
		n, err := in.cur.Read(p)
		if n > 0 {
			in.last, in.any = p[n-1], true
			return n, nil
		}
		if err == nil {
			continue
		}
		if err != io.EOF {
			fmt.Fprintf(in.stderr, "sed: %v\n", err)
			in.code = 2
		}
		if in.file != nil {
			in.file.Close()
			in.file = nil
		}
		in.cur = nil
	}
}

// writeInPlace replaces the content of name. The file keeps its inode, so
// owner, links and a bind mount survive; because that means truncating it, the
// new content goes to a file beside it first. A full disk then fails before
// anything is lost.
func writeInPlace(name, suffix string, data []byte) error {
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	dir := filepath.Dir(name)
	if suffix != "" {
		// GNU: a "*" stands for the file name, otherwise the suffix is appended.
		backup := filepath.Base(name) + suffix
		if strings.Contains(suffix, "*") {
			backup = strings.ReplaceAll(suffix, "*", filepath.Base(name))
		}
		if !strings.Contains(backup, "/") {
			backup = filepath.Join(dir, backup)
		}
		old, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(backup, old, info.Mode().Perm()); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".sed-*")
	if err != nil {
		// The directory may be read-only while the file is not.
		return os.WriteFile(name, data, info.Mode().Perm())
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.WriteFile(name, data, info.Mode().Perm()); err != nil {
		if os.IsPermission(err) {
			os.Remove(tmp.Name()) // name was not touched
			return err
		}
		return fmt.Errorf("%w (the new content is in %s)", err, tmp.Name())
	}
	return os.Remove(tmp.Name())
}

// awkParseError turns goawk's parse message into the one mawk prints, where
// they differ: mawk says "function xor never defined", goawk "parse error at
// 1:11: undefined function \"xor\"" (measured 24.11.2026, acmesh-3xs). The
// rest of goawk's messages stay as they are.
func awkParseError(err error) string {
	msg := err.Error()
	const marker = "undefined function "
	if _, after, ok := strings.Cut(msg, marker); ok {
		name := strings.Trim(after, `\"`)
		if j := strings.IndexAny(name, " \t"); j >= 0 {
			name = name[:j]
		}
		if name != "" {
			return "function " + name + " never defined"
		}
	}
	return msg
}

// runAwk implements awk through goawk: -F, -v, -f, program and files.
func runAwk(args []string, stdin *os.File, stdout, stderr *os.File) int {
	var progFiles, vars []string
	fieldSep := ""
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" && len(positional) == 0 {
			positional = args[i+1:]
			break
		}
		attached := ""
		if len(a) > 2 && (a[:2] == "-F" || a[:2] == "-v" || a[:2] == "-f") {
			a, attached = a[:2], a[2:]
		}
		switch a {
		case "-F":
			if attached == "" {
				if i+1 >= len(args) {
					fmt.Fprintln(stderr, "awk: -F needs an argument")
					return 2
				}
				i++
				attached = args[i]
			}
			fieldSep = attached
		case "-v":
			if attached == "" {
				if i+1 >= len(args) {
					fmt.Fprintln(stderr, "awk: -v needs an argument")
					return 2
				}
				i++
				attached = args[i]
			}
			name, value, ok := strings.Cut(attached, "=")
			if !ok {
				fmt.Fprintf(stderr, "awk: -v wants name=value, got %q\n", attached)
				return 2
			}
			if s, err := lexer.Unescape(value); err == nil { // POSIX: -v reads \t and the like
				value = s
			}
			vars = append(vars, name, value)
		case "-f":
			if attached == "" {
				if i+1 >= len(args) {
					fmt.Fprintln(stderr, "awk: -f needs an argument")
					return 2
				}
				i++
				attached = args[i]
			}
			data, err := os.ReadFile(attached)
			if err != nil {
				fmt.Fprintf(stderr, "awk: %v\n", err)
				return 1
			}
			progFiles = append(progFiles, string(data))
		default:
			if strings.HasPrefix(args[i], "-") && args[i] != "-" && len(positional) == 0 {
				fmt.Fprintf(stderr, "awk: unknown option %q\n", args[i])
				return 2
			}
			positional = append(positional, args[i])
		}
	}
	source := strings.Join(progFiles, "\n")
	if source == "" {
		if len(positional) == 0 {
			fmt.Fprintln(stderr, "awk: no program")
			return 2
		}
		source = positional[0]
		positional = positional[1:]
	}
	prog, err := parser.ParseProgram([]byte(source), &parser.ParserConfig{})
	if err != nil {
		fmt.Fprintf(stderr, "awk: %s\n", awkParseError(err))
		return 2
	}
	if fieldSep != "" {
		vars = append(vars, "FS", fieldSep)
	}
	cfg := &interp.Config{
		Stdin:  stdin,
		Output: stdout,
		Error:  stderr,
		Argv0:  "awk",
		Args:   positional,
		Vars:   vars,
	}
	status, err := interp.ExecProgram(prog, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "awk: %v\n", err)
		return 2 // the library leaves status at 0
	}
	return status
}
