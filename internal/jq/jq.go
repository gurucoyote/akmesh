package jq

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/itchyny/gojq"

	"github.com/gurucoyote/akmesh/internal/appname"
)

// jqExit codes, as in jq: 3 for a program that does not compile, 5 for an error
// while running.
const (
	jqExitCompile = 3
	jqExitRuntime = 5
)

// runJq is jq on top of gojq. The switches are the ones agents write: -r, -c,
// -e, -n, -s, -j, -R, --arg, --argjson, --slurpfile and -f.
func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	var (
		rawOutput bool
		compact   bool
		exitStat  bool
		nullInput bool
		slurp     bool
		joinOut   bool
		rawInput  bool
		progFile  string
		varNames  []string
		varValues []any
		files     []string
		program   string
		haveProg  bool
		slurpVars = map[string]any{}
	)
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func(what string) (string, bool) {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "jq: %s needs a value\n", what)
				return "", false
			}
			i++
			return args[i], true
		}
		switch {
		case a == "--help" || a == "-h":
			printJqHelp(stdout)
			return 0
		case a == "--version" || a == "-V":
			fmt.Fprintln(stdout, "jq-"+appname.Name+"-1.0 (gojq)")
			return 0
		case a == "-r" || a == "--raw-output":
			rawOutput = true
		case a == "-c" || a == "--compact-output":
			compact = true
		case a == "-e" || a == "--exit-status":
			exitStat = true
		case a == "-n" || a == "--null-input":
			nullInput = true
		case a == "-s" || a == "--slurp":
			slurp = true
		case a == "-j" || a == "--join-output":
			joinOut = true
			rawOutput = true
		case a == "-R" || a == "--raw-input":
			rawInput = true
		case a == "-f" || a == "--from-file":
			v, ok := next(a)
			if !ok {
				return 2
			}
			progFile = v
		case a == "--arg":
			name, ok := next("--arg")
			if !ok {
				return 2
			}
			value, ok := next("--arg")
			if !ok {
				return 2
			}
			varNames = append(varNames, "$"+name)
			varValues = append(varValues, value)
		case a == "--argjson":
			name, ok := next("--argjson")
			if !ok {
				return 2
			}
			text, ok := next("--argjson")
			if !ok {
				return 2
			}
			parsed, err := parseJSON(text)
			if err != nil {
				fmt.Fprintf(stderr, "jq: invalid JSON for --argjson %s: %v\n", name, err)
				return 2
			}
			varNames = append(varNames, "$"+name)
			varValues = append(varValues, parsed)
		case a == "--slurpfile":
			name, ok := next("--slurpfile")
			if !ok {
				return 2
			}
			path, ok := next("--slurpfile")
			if !ok {
				return 2
			}
			values, err := readJSONValues(path)
			if err != nil {
				fmt.Fprintf(stderr, "jq: %v\n", err)
				return 2
			}
			slurpVars[name] = values
			varNames = append(varNames, "$"+name)
			varValues = append(varValues, values)
		case strings.HasPrefix(a, "-") && len(a) > 1 && !isJqUrl(a):
			// Combined short switches such as -rc.
			for _, ch := range a[1:] {
				switch ch {
				case 'r':
					rawOutput = true
				case 'c':
					compact = true
				case 'e':
					exitStat = true
				case 'n':
					nullInput = true
				case 's':
					slurp = true
				case 'j':
					joinOut = true
					rawOutput = true
				case 'R':
					rawInput = true
				default:
					fmt.Fprintf(stderr, "jq: unsupported option -%c\n", ch)
					return 2
				}
			}
		default:
			if !haveProg && progFile == "" {
				program = a
				haveProg = true
			} else {
				files = append(files, a)
			}
		}
	}

	if progFile != "" {
		if haveProg {
			// "jq FILE -f PROG": the operand came before -f was seen.
			files = append([]string{program}, files...)
		}
		data, err := os.ReadFile(progFile)
		if err != nil {
			fmt.Fprintf(stderr, "jq: %v\n", err)
			return 2
		}
		program = string(data)
	}
	if program == "" && !haveProg {
		fmt.Fprintln(stderr, "usage: jq [options] FILTER [FILE...]")
		return 2
	}

	query, err := gojq.Parse(program)
	if err != nil {
		fmt.Fprintf(stderr, "jq: error: %v\n", err)
		return jqExitCompile
	}
	in := &inputs{files: files, stdin: stdin, stderr: stderr}
	switch {
	case rawInput:
		in.lines = bufio.NewReader(in)
	default:
		in.values = json.NewDecoder(in)
		in.values.UseNumber()
	}
	in.slurp = slurp
	opts := []gojq.CompilerOption{gojq.WithEnvironLoader(os.Environ), gojq.WithInputIter(in)}
	if len(varNames) > 0 {
		opts = append(opts, gojq.WithVariables(varNames))
	}
	code, err := gojq.Compile(query, opts...)
	if err != nil {
		fmt.Fprintf(stderr, "jq: error: %v\n", err)
		return jqExitCompile
	}

	lastOutput := false
	hadOutput := false
	exit := 0
	for {
		var input any
		if !nullInput {
			v, ok := in.Next()
			if !ok {
				break
			}
			if err, isErr := v.(error); isErr {
				fmt.Fprintf(stderr, "jq: %v\n", err)
				return 2
			}
			input = v
		}
		iter := code.Run(input, varValues...)
		for {
			v, ok := iter.Next()
			if !ok {
				break
			}
			if halt, isHalt := v.(*gojq.HaltError); isHalt {
				return writeHalt(stderr, halt)
			}
			if e, isErr := v.(error); isErr {
				// The next input still gets its turn, as in jq.
				fmt.Fprintf(stderr, "jq: error: %v\n", e)
				exit = jqExitRuntime
				break
			}
			hadOutput = true
			lastOutput = v != nil && v != false
			if err := writeJqValue(stdout, v, rawOutput, compact, joinOut); err != nil {
				fmt.Fprintf(stderr, "jq: %v\n", err)
				return 5
			}
		}
		if nullInput {
			break
		}
	}
	if in.missing {
		return 2
	}
	if exit != 0 {
		return exit
	}
	if exitStat {
		switch {
		case hadOutput && lastOutput:
			return 0
		case hadOutput && !lastOutput:
			return 1
		default:
			return 4
		}
	}
	return 0
}

// isJqUrl keeps a lone "-" and things that look like URLs from being eaten as
// switches.
func isJqUrl(a string) bool { return a == "-" || strings.Contains(a, "://") }

func writeJqValue(stdout *os.File, v any, raw, compact, join bool) error {
	if s, ok := v.(string); ok && raw {
		if _, err := stdout.WriteString(s); err != nil {
			return err
		}
		if !join {
			_, err := stdout.WriteString("\n")
			return err
		}
		return nil
	}
	data, err := gojq.Marshal(v)
	if err != nil {
		return err
	}
	if !compact {
		var buf bytes.Buffer
		if err := json.Indent(&buf, data, "", "  "); err != nil {
			buf.Reset()
			buf.Write(data)
		}
		data = buf.Bytes()
	}
	if _, err := stdout.Write(data); err != nil {
		return err
	}
	if !join {
		_, err = stdout.WriteString("\n")
	}
	return err
}

// writeHalt ends the program for halt and halt_error: a string goes to stderr
// as it stands, any other value as JSON.
func writeHalt(stderr *os.File, halt *gojq.HaltError) int {
	switch v := halt.Value().(type) {
	case nil:
	case string:
		stderr.WriteString(v)
	default:
		if data, err := gojq.Marshal(v); err == nil {
			fmt.Fprintf(stderr, "%s\n", data)
		}
	}
	return halt.ExitCode()
}

// inputs hands out the input values one at a time, to the main loop and to
// input/inputs alike: JSON documents from files or stdin, one string per line
// with -R, everything as one value with -s. Reading ahead would keep the output
// of "tail -f log | jq ." back until the end of the input.
type inputs struct {
	files   []string
	stdin   *os.File
	stderr  io.Writer
	cur     io.Reader
	started bool
	missing bool // a file could not be read; the others still are
	values  *json.Decoder
	lines   *bufio.Reader
	slurp   bool
	done    bool
}

// Read joins the files. Between JSON files a newline keeps the last number of
// one from running into the next.
func (in *inputs) Read(p []byte) (int, error) {
	for {
		if in.cur != nil {
			n, err := in.cur.Read(p)
			if n > 0 || err == nil {
				return n, nil
			}
			if err != io.EOF {
				return 0, err
			}
			if f, ok := in.cur.(*os.File); ok && f != in.stdin {
				f.Close()
				in.cur = nil
				if in.values != nil {
					in.cur = strings.NewReader("\n")
				}
				continue
			}
			in.cur = nil
		}
		if len(in.files) == 0 {
			if in.started {
				return 0, io.EOF
			}
			in.started, in.cur = true, in.stdin
			continue
		}
		in.started = true
		f, err := os.Open(in.files[0])
		in.files = in.files[1:]
		if err != nil {
			fmt.Fprintf(in.stderr, "jq: %v\n", err)
			in.missing = true
			continue
		}
		in.cur = f
	}
}

// Next returns the next input value, or an error as the value and then nothing.
func (in *inputs) Next() (any, bool) {
	if in.done {
		return nil, false
	}
	if !in.slurp {
		v, err := in.one()
		if err != nil {
			in.done = true
			return err, err != io.EOF
		}
		return v, true
	}
	in.done = true
	if in.lines != nil {
		data, err := io.ReadAll(in.lines)
		if err != nil {
			return err, true
		}
		return string(data), true
	}
	all := []any{}
	for {
		v, err := in.one()
		if err == io.EOF {
			return all, true
		}
		if err != nil {
			return err, true
		}
		all = append(all, v)
	}
}

func (in *inputs) one() (any, error) {
	if in.lines != nil {
		line, err := in.lines.ReadString('\n')
		if err != nil && (err != io.EOF || line == "") {
			return nil, err
		}
		return strings.TrimSuffix(line, "\n"), nil
	}
	var v any
	err := in.values.Decode(&v)
	if err != nil && err != io.EOF {
		err = fmt.Errorf("invalid JSON: %v", err)
	}
	return v, err
}

// parseJSON reads exactly one JSON value and keeps its numbers as written:
// gojq computes with json.Number and prints an untouched one unchanged.
func parseJSON(text string) (any, error) {
	if !json.Valid([]byte(text)) {
		var v any
		return nil, json.Unmarshal([]byte(text), &v)
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	err := dec.Decode(&v)
	return v, err
}

// readJSONValues reads every JSON value in a file, for --slurpfile.
func readJSONValues(path string) ([]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out []any
	for {
		var v any
		err := dec.Decode(&v)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: invalid JSON: %v", path, err)
		}
		out = append(out, v)
	}
	return out, nil
}

func printJqHelp(stdout *os.File) {
	fmt.Fprint(stdout, `usage: jq [options] FILTER [FILE...]

  -r, --raw-output      strings without quotes
  -c, --compact-output  one line per value
  -j, --join-output     like -r, no newline after each value
  -e, --exit-status     0 if the last value is truthy, 1 if false or null, 4 if none
  -n, --null-input      run the filter without input
  -s, --slurp           read all input into one array
  -R, --raw-input       each input line is a string
  -f, --from-file FILE  read the filter from FILE
      --arg NAME VALUE      string variable
      --argjson NAME JSON   JSON variable
      --slurpfile NAME FILE array variable from a file

Short switches may be combined: -rc. Built on gojq.
`)
}
