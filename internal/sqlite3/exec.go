package sqlite3

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

const supportedModes = "list, csv, tabs, line"
const supportedDots = ".exit, .help, .quit, .version"

const helpText = `Usage: sqlite3 [OPTIONS] FILENAME [SQL...]
FILENAME is the name of an SQLite database. A new database is created
if the file does not previously exist. Defaults to :memory:.

OPTIONS include:
   -bail                stop after hitting an error
   -cmd COMMAND         run COMMAND before reading stdin
   -csv                 set output mode to 'csv'
   -echo                print inputs before execution
   -header              turn headers on
   -help                show this message
   -init FILENAME       read/process named file
   -line                set output mode to 'line'
   -list                set output mode to 'list'
   -newline SEP         set output row separator
   -noheader            turn headers off
   -nofollow            refuse to open symbolic links
   -nullvalue TEXT      text for NULL, default empty
   -readonly            open the database read-only
   -separator SEP       set output column separator
   -tabs                set output mode to 'tabs'
   -version             show the SQLite version

Dot commands: ` + supportedDots + `
Output modes: ` + supportedModes + `
`

// printer writes result rows and dot command answers.
type printer struct {
	w         *bufio.Writer
	o         *options
	e         *engine
	cols      []string
	lineFirst bool
}

// parseLines feeds text line by line through the same path as stdin, so that
// a script file and a pipe behave identically.
func (p *printer) runScriptReader(r io.Reader, stderr io.Writer) int {
	br := bufio.NewReader(r)
	var buf strings.Builder
	startLine := 0
	lineNo := 0
	exit := 0

	for {
		line, err := br.ReadString('\n')
		if line != "" {
			lineNo++
			if p.o.echo {
				p.w.WriteString(line)
			}
		}
		text := strings.TrimRight(line, "\r\n")

		if buf.Len() == 0 {
			trimmed := strings.TrimSpace(text)
			switch {
			case trimmed == "":
				// nothing to do
			case strings.HasPrefix(trimmed, "."):
				code, stop := p.dot(trimmed, stderr)
				if stop {
					return code
				}
				if code != 0 {
					exit = code
					if p.o.bail {
						return exit
					}
				}
			default:
				startLine = lineNo
				buf.WriteString(text)
				buf.WriteString("\n")
			}
		} else {
			buf.WriteString(text)
			buf.WriteString("\n")
		}

		if buf.Len() > 0 && p.e.complete(buf.String()) {
			if code := p.runSQL(buf.String(), startLine, false, stderr); code != 0 {
				exit = code
				if p.o.bail {
					return exit
				}
			}
			buf.Reset()
		}
		if err != nil {
			break
		}
	}

	// A statement without its final semicolon still runs, as it does in the C
	// shell. A trailing comment leaves an empty statement and is harmless.
	if buf.Len() > 0 {
		if code := p.runSQL(buf.String(), startLine, false, stderr); code != 0 {
			exit = code
		}
	}
	return exit
}

// runScript is the -init path: the whole file, same rules as stdin.
func (p *printer) runScript(text string, stderr io.Writer) int {
	return p.runScriptReader(strings.NewReader(text), stderr)
}

// runLine handles one -cmd argument: a dot command or SQL.
func (p *printer) runLine(line string, lineNo int, stderr io.Writer) int {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, ".") {
		code, stop := p.dot(trimmed, stderr)
		if stop {
			return code
		}
		return 0
	}
	return p.runSQL(line, lineNo, false, stderr)
}

// runSQL prepares and runs every statement in sql. argv names the case where
// the SQL came from the command line: the C shell words its error differently
// there and returns the statement's result code instead of 1.
func (p *printer) runSQL(sql string, lineNo int, argv bool, stderr io.Writer) int {
	exit := 0
	for {
		stmt, tail, rc := p.e.prepare(sql)
		if rc != resOK {
			p.report(stderr, argv, lineNo, "in prepare", p.e.errmsg(), 0)
			if argv {
				return int(rc)
			}
			return 1
		}
		if stmt == 0 {
			if strings.TrimSpace(tail) == "" {
				break
			}
			sql = tail
			continue
		}

		n := p.e.columnCount(stmt)
		names := make([]string, n)
		for i := range names {
			names[i] = p.e.columnName(stmt, i)
		}
		p.cols = names
		p.lineFirst = true
		headerDone := false

		for {
			rc = p.e.step(stmt)
			if rc == resRow {
				if p.o.headers && !headerDone {
					p.header(names)
					headerDone = true
				}
				vals := make([][]byte, n)
				nulls := make([]bool, n)
				for i := range vals {
					vals[i], nulls[i] = p.e.columnValue(stmt, i, p.o.nullValue)
				}
				p.row(vals, nulls)
				continue
			}
			if rc == resDone {
				break
			}
			msg := fmt.Sprintf("%s (%d)", p.e.errmsg(), rc)
			p.report(stderr, argv, lineNo, "stepping", msg, rc)
			if argv {
				exit = int(rc)
			} else {
				exit = 1
			}
			break
		}
		p.e.finalize(stmt)

		if strings.TrimSpace(tail) == "" {
			break
		}
		sql = tail
		if exit != 0 && p.o.bail {
			return exit
		}
	}
	return exit
}

// report writes a statement error in the shape the C shell uses.
func (p *printer) report(stderr io.Writer, argv bool, lineNo int, phase, msg string, rc int32) {
	if argv {
		fmt.Fprintf(stderr, "Error: %s, %s\n", phase, msg)
		return
	}
	if phase == "in prepare" {
		fmt.Fprintf(stderr, "Parse error near line %d: %s\n", lineNo, msg)
		return
	}
	fmt.Fprintf(stderr, "Runtime error near line %d: %s\n", lineNo, msg)
}

// dot runs one dot command. stop reports that the program must end with code.
func (p *printer) dot(line string, stderr io.Writer) (code int, stop bool) {
	fields := strings.Fields(line)
	name := strings.TrimPrefix(fields[0], ".")
	args := fields[1:]

	switch name {
	case "help":
		p.w.WriteString(helpText)
		return 0, false
	case "version":
		p.w.WriteString(version() + "\n")
		return 0, false
	case "quit", "exit":
		if len(args) > 0 {
			var c int
			fmt.Sscanf(args[0], "%d", &c)
			return c, true
		}
		return 0, true
	default:
		fmt.Fprintf(stderr, ".%s: not supported by akmesh sqlite3 (supported: %s)\n", name, supportedDots)
		return 2, true
	}
}

// supportedMode tells whether the output mode exists in this build.
func supportedMode(mode string) bool {
	switch mode {
	case "list", "csv", "tabs", "line":
		return true
	}
	return false
}

// osReadFile is os.ReadFile behind a variable, so the -init path can be
// exercised without the file system in tests.
var osReadFile = os.ReadFile
