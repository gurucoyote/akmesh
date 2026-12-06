package sqlite3

import (
	"bytes"
	"strings"
)

// header writes the column names of a result set in the current mode.
func (p *printer) header(names []string) {
	vals := make([][]byte, len(names))
	nulls := make([]bool, len(names))
	for i, n := range names {
		vals[i] = []byte(n)
	}
	switch p.o.mode {
	case "line":
		// line mode prints the name with every value, no header row.
		return
	default:
		p.row(vals, nulls)
	}
}

// row writes one result row. In list and csv mode the columns are joined by
// the separator; line mode is the aligned "name = value" shape.
func (p *printer) row(vals [][]byte, nulls []bool) {
	switch p.o.mode {
	case "list":
		p.w.Write(join(vals, p.o.colSep))
		p.w.WriteString(p.o.rowSep)
	case "tabs":
		p.w.Write(join(vals, "\t"))
		p.w.WriteString(p.o.rowSep)
	case "csv":
		for i, v := range vals {
			if i > 0 {
				p.w.WriteByte(',')
			}
			if i < len(nulls) && nulls[i] {
				// A NULL prints as the null value, unquoted, as sqlite3 does.
				p.w.Write(v)
				continue
			}
			p.w.Write(csvField(v, ','))
		}
		p.w.WriteString(p.o.rowSep)
	case "line":
		if !p.lineFirst {
			p.w.WriteByte('\n')
		}
		p.lineFirst = false
		width := 0
		for _, n := range p.cols {
			if len(n) > width {
				width = len(n)
			}
		}
		for i, v := range vals {
			name := p.nameFor(i)
			if pad := width - len(name); pad > 0 {
				p.w.WriteString(strings.Repeat(" ", pad))
			}
			p.w.WriteString(name)
			p.w.WriteString(" = ")
			p.w.Write(v)
			p.w.WriteByte('\n')
		}
	}
}

// nameFor exists because line mode needs the column name at row time. The
// runSQL loop stores the names of the current result set on the printer.
func (p *printer) nameFor(i int) string {
	if i < len(p.cols) {
		return p.cols[i]
	}
	return ""
}

func join(vals [][]byte, sep string) []byte {
	var b bytes.Buffer
	for i, v := range vals {
		if i > 0 {
			b.WriteString(sep)
		}
		b.Write(v)
	}
	return b.Bytes()
}

// csvField quotes a field the way sqlite3's csv mode does (measured against
// 3.50.2): quote it when it is empty or holds a space, a control character,
// anything non-ASCII, a quote, an apostrophe or the separator. Punctuation
// such as + / : ; | stays unquoted.
func csvField(v []byte, sep byte) []byte {
	need := len(v) == 0
	for _, c := range v {
		if c <= ' ' || c >= 0x7f || c == '"' || c == '\'' || c == sep {
			need = true
			break
		}
	}
	if !need {
		return v
	}
	var b bytes.Buffer
	b.WriteByte('"')
	for _, c := range v {
		if c == '"' {
			b.WriteByte('"')
		}
		b.WriteByte(c)
	}
	b.WriteByte('"')
	return b.Bytes()
}
