package sqlite3

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"modernc.org/libc"
	sqlite "modernc.org/sqlite/lib"
)

// dotParameter implements .parameter set|list|unset|clear, the named
// parameters the shell binds before running a statement.
func (p *printer) dotParameter(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Usage: .parameter set NAME VALUE")
		fmt.Fprintln(stderr, "       .parameter unset NAME")
		fmt.Fprintln(stderr, "       .parameter list")
		fmt.Fprintln(stderr, "       .parameter clear")
		return 1
	}
	switch args[0] {
	case "set":
		if len(args) < 2 {
			fmt.Fprintln(stderr, "Usage: .parameter set NAME VALUE")
			return 1
		}
		name := args[1]
		value := ""
		if len(args) > 2 {
			value = strings.Join(args[2:], " ")
		}
		if !strings.HasPrefix(name, ":") && !strings.HasPrefix(name, "@") && !strings.HasPrefix(name, "$") {
			name = ":" + name
		}
		p.o.params[name] = p.e.evalParam(value)
		return 0
	case "unset":
		if len(args) < 2 {
			fmt.Fprintln(stderr, "Usage: .parameter unset NAME")
			return 1
		}
		name := args[1]
		if !strings.HasPrefix(name, ":") && !strings.HasPrefix(name, "@") && !strings.HasPrefix(name, "$") {
			name = ":" + name
		}
		delete(p.o.params, name)
		return 0
	case "clear":
		p.o.params = map[string]cell{}
		return 0
	case "list":
		names := make([]string, 0, len(p.o.params))
		for n := range p.o.params {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(p.w, "%s = %s\n", n, p.o.params[n].disp)
		}
		return 0
	default:
		fmt.Fprintf(stderr, "Error: unknown parameter command %q\n", args[0])
		return 1
	}
}

// evalParam reads the VALUE of ".parameter set" as an SQL expression, so that 5
// is a number and x'00' a BLOB, and as text when it is none (measured).
func (e *engine) evalParam(value string) cell {
	if stmt, tail, rc := e.prepare("SELECT " + value); rc == resOK && stmt != 0 {
		defer e.finalize(stmt)
		if tail == "" && e.columnCount(stmt) == 1 && e.step(stmt) == resRow {
			raw, typ, isNull := e.column(stmt, 0)
			return cell{disp: raw, raw: raw, typ: typ, null: isNull}
		}
	}
	return cell{disp: []byte(value), raw: []byte(value), typ: typeText}
}

// bindNamed binds the current .parameter values to the statement and returns
// the C strings that must stay alive until the statement is finalized.
func (e *engine) bindNamed(stmt uintptr, params map[string]cell) []uintptr {
	var held []uintptr
	for name, value := range params {
		if value.null {
			continue // an unbound parameter is NULL
		}
		zName, err := libc.CString(name)
		if err != nil {
			continue
		}
		idx := sqlite.Xsqlite3_bind_parameter_index(e.tls, stmt, zName)
		libc.Xfree(e.tls, zName)
		if idx == 0 {
			continue
		}
		switch value.typ {
		case typeInteger:
			n, _ := strconv.ParseInt(string(value.raw), 10, 64)
			sqlite.Xsqlite3_bind_int64(e.tls, stmt, idx, n)
			continue
		case typeFloat:
			// ParseFloat reads SQLite's Inf and -Inf as well.
			f, _ := strconv.ParseFloat(string(value.raw), 64)
			sqlite.Xsqlite3_bind_double(e.tls, stmt, idx, f)
			continue
		}
		z, err := libc.CString(string(value.raw))
		if err != nil {
			continue
		}
		if value.typ == typeBlob {
			sqlite.Xsqlite3_bind_blob(e.tls, stmt, idx, z, int32(len(value.raw)), 0)
		} else {
			sqlite.Xsqlite3_bind_text(e.tls, stmt, idx, z, int32(len(value.raw)), 0)
		}
		held = append(held, z)
	}
	return held
}
