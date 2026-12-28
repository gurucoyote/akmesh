// Package htmlmd turns an HTML fragment into Markdown.
//
// The file exists twice, identical: as internal/htmlmd/htmlmd.go in akmesh and
// in rekr. One implementation, two copies; a fix goes into both, and a diff
// between the two files has to be empty. What each project adds around it lives
// beside this file (rekr: page.go with the header and the blocked
// constructs).
//
// It is meant for what a hull meets in practice: a saved page, a mail body, a
// caption. The rules follow Turndown (the converter every JavaScript tool uses)
// and JohannesKaufmann/html-to-markdown, so the output is what an agent expects
// from "html to markdown", not a house dialect:
//
//	h1..h6 -> "#".."######", strong/b -> **, em/i -> *, del/s/strike -> ~~,
//	code -> `, pre -> fenced block, a -> [text](url), img -> ![alt](src),
//	ul/li -> "- ", ol/li -> "1. ", blockquote -> "> ", hr -> "---",
//	br -> two spaces and a newline.
//
// Text is escaped with the same set Turndown uses ("\" first, then the
// characters Markdown would read as markup), so a paragraph that contained
// "a*b" comes back as "a*b" and does not turn into emphasis.
//
// No library: the fragment is tokenized here, about a hundred lines, because
// the only thing needed is tags, attributes and text. Entity references are
// resolved by the standard library (html.UnescapeString).
package htmlmd

import (
	"bytes"
	"html"
	"regexp"
	"strings"
)

// Convert turns one HTML fragment into Markdown. Unknown elements keep their
// text but lose their tag, except pre and code, which carry content that must
// not be mangled.
func Convert(fragment string) string {
	return convert(fragment, false)
}

// ConvertGFM is Convert with tables written as a GFM table: a header row, a
// separator row, then the body. For reading a page the plain form is nicer, but
// a writer that has to build a real table needs the separator - without it a
// Markdown table is a run of lines with pipes in it.
func ConvertGFM(fragment string) string {
	return convert(fragment, true)
}

func convert(fragment string, gfm bool) string {
	p := &parser{src: fragment, lineStart: true, gfmTables: gfm, itemPos: -1}
	p.run()
	p.endCode()
	if p.inPre {
		p.endPre()
	}
	p.closeLinks()
	return p.finish()
}

// parser walks the fragment once and writes Markdown as it goes.
type parser struct {
	src string
	pos int
	raw string // the tag being handled, as it stands in the source
	out bytes.Buffer
	// state that the handlers need
	listOrdered []bool
	newList     bool   // a list outside any other has opened, its first item has not
	itemPos     int    // length of out right after an item marker, -1 before the first
	marks       []mark // emphasis that is open
	inPre       bool
	inCode      bool
	codePos     int // length of out where the open pre or code began
	inRow       bool
	layout      []bool // per open table: it only arranges other tables
	cells       int
	cellPos     int // length of out where the current cell began
	hrefs       []string
	quoteDepth  int
	lineStart   bool
	cdata       string // "script" or "style" while inside one
	gfmTables   bool   // write a GFM table with its separator row
	rowIndex    int    // which row of the current table is being written
}

// mark is an emphasis element that was opened and not closed yet. The markers
// are written when it closes: only then is it known what they go around.
type mark struct {
	marker string
	pos    int
}

func (p *parser) run() {
	for p.pos < len(p.src) {
		if p.cdata != "" {
			p.skipCDATA()
			continue
		}
		switch {
		case strings.HasPrefix(p.src[p.pos:], "<!--"):
			end := strings.Index(p.src[p.pos:], "-->")
			if end < 0 {
				p.pos = len(p.src)
			} else {
				p.pos += end + 3
			}
		case p.src[p.pos] == '<':
			start := p.pos
			name, closing, selfClosing, attrs, next := parseTag(p.src, p.pos)
			if next < 0 {
				// A "<" that starts no tag is text.
				p.text("<")
				p.pos = start + 1
				continue
			}
			p.pos = next
			p.raw = p.src[start:next]
			p.tag(name, closing, selfClosing, attrs)
		default:
			next := strings.IndexByte(p.src[p.pos:], '<')
			if next < 0 {
				next = len(p.src) - p.pos
			}
			p.text(html.UnescapeString(p.src[p.pos : p.pos+next]))
			p.pos += next
		}
	}
}

// skipCDATA advances past the content of script or style. A browser shows none
// of it; written out as text it would put JavaScript and URLs on the page.
// pos stops at the closing tag, which the normal loop then handles.
func (p *parser) skipCDATA() {
	end := "</" + p.cdata
	for p.pos < len(p.src) {
		if rest := p.src[p.pos:]; len(rest) >= len(end) && strings.EqualFold(rest[:len(end)], end) {
			break
		}
		p.pos++
	}
	p.cdata = ""
}

// text writes text, escaping what Markdown would otherwise read as markup, and
// leaves the content of pre alone.
func (p *parser) text(s string) {
	if s == "" {
		return
	}
	// A saved page from Windows carries CRLF, and a stray CR is a line break
	// in some editors: both become the LF Markdown expects.
	if strings.ContainsRune(s, '\r') {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
	}
	if p.inPre || p.inCode {
		p.out.WriteString(s)
		p.lineStart = strings.HasSuffix(s, "\n")
		return
	}
	if p.inRow {
		// A row ends at the line end, a cell does not: in HTML that is a space.
		s = strings.ReplaceAll(s, "\n", " ")
	}
	// Whitespace at a line start is layout, not text: four spaces or a tab
	// would make a code block out of the line (CommonMark 4.4), and an empty
	// line would leave a bare quote marker behind.
	if p.lineStart || p.out.Len() == p.itemPos || p.inRow && p.cellStart() {
		s = strings.TrimLeft(s, " \t\n")
	}
	if s == "" {
		return
	}
	p.startLine()
	if i := strings.Index(s, "\n"); i >= 0 {
		s = trimLineIndents(s)
	}
	p.out.WriteString(escapeText(s))
	if s != "" {
		last := s[len(s)-1]
		p.lineStart = last == '\n'
	}
}

// Escape protects text that is about to be written as Markdown, so that what
// looked like a character stays a character. Other converters in this binary
// (docxmd) write the same kind of output and use the same rules.
func Escape(text string) string { return escapeText(text) }

// EscapeMidLine is Escape for text that does not start a line: the rules for
// "#", "-" and "1." only apply at the start of a line, and applying them
// everywhere turns "11. Juni" into "11\\. Juni".
func EscapeMidLine(text string) string { return escapeTextOpt(text, false) }

// Mark puts an emphasis marker around text. The space a word processor formats
// along with a word goes outside: "**bold **" is not bold in Markdown, it shows
// its asterisks.
func Mark(text, marker string) string {
	inner := strings.TrimSpace(text)
	if inner == "" {
		return text
	}
	start := strings.Index(text, inner)
	return text[:start] + marker + inner + marker + text[start+len(inner):]
}

// CodeSpan writes text as inline code. Nothing is escaped in there, so a text
// with backticks needs a longer run of them around it.
func CodeSpan(text string) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	ticks := "`"
	for strings.Contains(text, ticks) {
		ticks += "`"
	}
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		text = " " + text + " "
	}
	return ticks + text + ticks
}

// "a < b" and "a & b" are text to every Markdown reader; "<b>" and "&lt;" are
// not, and the words between them would be gone.
var (
	tagStart    = regexp.MustCompile(`^<[A-Za-z/!?]`)
	entityStart = regexp.MustCompile(`^&#?[A-Za-z0-9]+;`)
)

// escapeText is Turndown's escaping: the characters that would start markup are
// escaped, and nothing else, so that "x := 1" stays readable.
func escapeText(s string) string { return escapeTextOpt(s, true) }

// escapeTextOpt is escapeText with the line start as a parameter.
func escapeTextOpt(s string, startOfLine bool) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	lineStart := startOfLine
	// digitsOnLine says whether everything on this line so far is a number that
	// began it: only then is a dot a list marker.
	digitsOnLine := startOfLine
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\n':
			b.WriteByte(c)
			lineStart = true
			digitsOnLine = true
			continue
		case strings.IndexByte("\\`*_[]|", c) >= 0,
			c == '<' && tagStart.MatchString(s[i:min(i+2, len(s))]),
			c == '&' && entityStart.MatchString(s[i:min(i+40, len(s))]):
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '#' && lineStart:
			b.WriteByte('\\')
			b.WriteByte(c)
		case (c == '-' || c == '+' || c == '=' || c == '>') && lineStart:
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '.' && digitsOnLine && digitsBefore(b.String()):
			// "1." at the start of a line would become an ordered list item;
			// "11. Juni" in the middle of a sentence is a date.
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
		if c != ' ' && c != '\t' {
			lineStart = false
		}
		if c < '0' || c > '9' {
			if c != ' ' && c != '\t' {
				digitsOnLine = false
			}
		}
	}
	return b.String()
}

// digitsBefore says whether the text on this line is only digits so far, which
// is what makes a following dot a list marker.
func digitsBefore(s string) bool {
	if s == "" {
		return false
	}
	line := s
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		line = s[i+1:]
	}
	if line == "" {
		return false
	}
	for i := 0; i < len(line); i++ {
		if line[i] < '0' || line[i] > '9' {
			return false
		}
	}
	return true
}

// block ends the current paragraph and starts a new one.
func (p *parser) block() {
	if p.out.Len() == p.itemPos {
		return // the first paragraph of an item stands next to its marker
	}
	b := p.out.Bytes()
	if len(b) == 0 || bytes.HasSuffix(b, []byte("\n\n")) {
		p.lineStart = true
		return
	}
	if !bytes.HasSuffix(b, []byte("\n")) {
		p.out.WriteString("\n")
	}
	p.out.WriteString("\n")
	p.lineStart = true
}

// itemBreak starts a new list item or table row: one newline, not a paragraph
// break, or every entry would get a blank line between them.
func (p *parser) itemBreak() {
	if p.out.Len() == 0 {
		return
	}
	// Whitespace between two rows or items is one newline, however much of it
	// the source had: a blank line in the middle of a table ends the table.
	p.out.Truncate(len(bytes.TrimRight(p.out.Bytes(), "\n")))
	p.out.WriteString("\n")
	p.lineStart = true
}

// prefix is what goes in front of a line inside the first n open lists: quote
// markers and the indentation that reaches under the text of an item.
func (p *parser) prefix(n int) string {
	var b strings.Builder
	for i := 0; i < p.quoteDepth; i++ {
		b.WriteString("> ")
	}
	for _, ordered := range p.listOrdered[:n] {
		if ordered {
			b.WriteString("   ") // under "1. "
		} else {
			b.WriteString("  ") // under "- "
		}
	}
	return b.String()
}

// startLine writes the prefix when the next thing written starts a line.
func (p *parser) startLine() {
	if !p.lineStart || p.out.Len() == p.itemPos {
		return
	}
	p.out.WriteString(p.prefix(len(p.listOrdered)))
}

// inline starts an inline element, whose own marker comes before any text.
func (p *parser) inline() {
	p.startLine()
	p.lineStart = false
}

// closeMark writes the markers of the innermost open element with that marker.
func (p *parser) closeMark(marker string) {
	for i := len(p.marks) - 1; i >= 0; i-- {
		m := p.marks[i]
		if m.marker != marker {
			continue
		}
		text := string(p.out.Bytes()[m.pos:])
		p.out.Truncate(m.pos)
		p.out.WriteString(Mark(text, marker))
		p.marks = p.marks[:i]
		return
	}
}

// endCode closes an inline code element.
func (p *parser) endCode() {
	if !p.inCode {
		return
	}
	p.inCode = false
	text := string(p.out.Bytes()[p.codePos:])
	p.out.Truncate(p.codePos)
	p.out.WriteString(CodeSpan(strings.ReplaceAll(text, "\n", " ")))
}

// endPre writes the fences around a pre element, longer than any inside it.
func (p *parser) endPre() {
	p.inPre = false
	text := strings.TrimSuffix(string(p.out.Bytes()[p.codePos:]), "\n")
	p.out.Truncate(p.codePos)
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	first, indent := p.prefix(len(p.listOrdered)), p.prefix(len(p.listOrdered))
	if p.out.Len() == p.itemPos {
		first = ""
	}
	p.out.WriteString(first + fence + "\n")
	if text != "" {
		p.out.WriteString(indent + strings.ReplaceAll(text, "\n", "\n"+indent) + "\n")
	}
	p.out.WriteString(indent + fence + "\n\n")
	p.lineStart = true
}

// cellEnds says whether nothing but a cell end follows: a paragraph that fills
// its cell is not a paragraph of its own.
func (p *parser) cellEnds() bool {
	rest := strings.TrimLeft(p.src[p.pos:min(p.pos+200, len(p.src))], " \t\r\n")
	return len(rest) > 4 && (strings.EqualFold(rest[:4], "</td") || strings.EqualFold(rest[:4], "</th"))
}

// arrangesTables says whether a table opens inside the table that starts here.
// Such a table lays out a page or a mail; it has no rows a reader could use.
func (p *parser) arrangesTables() bool {
	m := tableTag.FindStringIndex(p.src[p.pos:])
	return m != nil && p.src[p.pos+m[0]+1] != '/'
}

var tableTag = regexp.MustCompile(`(?i)</?table\b`)

// tag handles one start or end tag.
func (p *parser) tag(name string, closing, selfClosing bool, attrs map[string]string) {
	if p.inPre && name != "pre" {
		switch name {
		case "code":
			// The fence already says that this is code.
		case "br":
			p.out.WriteString("\n")
		default:
			// Inside pre the text is taken verbatim; tags keep their raw form
			// so that nothing in a code block is lost.
			p.out.WriteString(p.raw)
		}
		return
	}
	if p.inCode && name != "code" {
		if !isBlock(name) {
			return // no markup works inside a code span
		}
		p.endCode()
	}
	if isBlock(name) {
		p.marks = nil // emphasis does not reach over a block
	}
	layout := len(p.layout) > 0 && p.layout[len(p.layout)-1]
	switch name {
	case "tr", "td", "th", "thead", "tbody", "tfoot":
		if layout {
			name = "div"
		}
	case "table":
	default:
		if !p.inRow || !isBlock(name) && name != "br" {
			break
		}
		if p.gfmTables {
			// A GFM row is one line, whatever stands in its cells.
			p.text(" ")
			return
		}
		if name == "p" || name == "div" {
			if closing && p.cellEnds() || !closing && p.cellStart() {
				return
			}
		}
	}

	switch name {
	case "p", "div", "section", "article", "header", "footer", "main", "h1", "h2", "h3", "h4", "h5", "h6",
		"table", "thead", "tbody", "tfoot", "tr", "td", "th", "ul", "ol", "blockquote", "pre":
		if closing {
			p.closeBlock(name)
		} else if !selfClosing {
			p.openBlock(name, attrs)
		}
	case "br":
		p.out.WriteString("  \n")
		p.lineStart = true
	case "hr":
		p.block()
		p.startLine()
		p.out.WriteString("---\n\n")
		p.lineStart = true
	case "a":
		if closing {
			if href := p.popHref(); href != "" {
				p.out.WriteString("](" + linkTarget(href) + ")")
			}
			return
		}
		// An anchor without href is text in a box: no brackets at all.
		href := attrs["href"]
		if href != "" && len(p.hrefs) > 0 {
			// A link inside a link is invalid; the inner one starts after the
			// outer one has ended.
			p.closeLinks()
		}
		p.hrefs = append(p.hrefs, href)
		if href != "" {
			p.inline()
			p.out.WriteString("[")
		}
	case "img":
		alt := attrs["alt"]
		src := attrs["src"]
		if src == "" {
			return
		}
		p.inline()
		p.out.WriteString("![" + EscapeMidLine(strings.Join(strings.Fields(alt), " ")) + "](" + linkTarget(src) + ")")
	case "strong", "b", "em", "i", "del", "s", "strike":
		marker := map[string]string{"strong": "**", "b": "**", "em": "*", "i": "*"}[name]
		if marker == "" {
			marker = "~~"
		}
		if closing {
			p.closeMark(marker)
		} else if !selfClosing {
			p.inline()
			p.marks = append(p.marks, mark{marker, p.out.Len()})
		}
	case "code":
		if closing {
			p.endCode()
		} else if !selfClosing && !p.inCode {
			p.inline()
			p.inCode, p.codePos = true, p.out.Len()
		}
	case "li":
		if closing {
			return
		}
		if p.newList {
			p.block()
		} else {
			p.itemBreak()
		}
		p.newList = false
		marker := "- "
		if n := len(p.listOrdered); n > 0 && p.listOrdered[n-1] {
			marker = "1. "
		}
		p.out.WriteString(p.prefix(max(len(p.listOrdered)-1, 0)) + marker)
		p.lineStart = false
		p.itemPos = p.out.Len()
	case "script", "style":
		// A browser shows nothing of either, so neither the element nor its
		// content belongs in the Markdown.
		if !closing && !selfClosing {
			p.cdata = name
		}
		return
	case "span", "font", "small", "big", "u", "sup", "sub", "center", "body", "html", "head", "title":
		// Structure without a Markdown counterpart: keep the text.
	default:
		// Unknown element: keep the text, drop the tag. A block-level
		// unknown (custom elements) ends the paragraph like a div would.
		if !closing && !selfClosing && isBlockUnknown(name) {
			p.block()
		}
	}
}

// openBlock starts a block element.
func (p *parser) openBlock(name string, attrs map[string]string) {
	p.closeLinks()
	switch name {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		p.block()
		level := int(name[1] - '0')
		p.startLine()
		p.out.WriteString(strings.Repeat("#", level) + " ")
		p.lineStart = false
	case "ul", "ol":
		if p.out.Len() == p.itemPos {
			p.itemPos = -1 // an item that is a list: the marker line stays empty
		}
		p.block()
		p.listOrdered = append(p.listOrdered, name == "ol")
		p.newList = len(p.listOrdered) == 1
	case "blockquote":
		p.block()
		p.quoteDepth++
	case "pre":
		p.block()
		p.inPre, p.codePos = true, p.out.Len()
	case "table":
		p.block()
		p.rowIndex = 0
		p.layout = append(p.layout, p.arrangesTables())
		p.inRow = false
	case "thead", "tbody", "tfoot":
		// A table section groups rows; it is not a block of its own. Breaking
		// the block here puts a blank line between the head row and the rows
		// below, and Markdown sees no table any more.
	case "tr":
		if p.rowIndex == 0 {
			p.block()
		} else {
			p.itemBreak()
		}
		p.inRow = true
		p.cells = 0
	case "td", "th":
		p.trimSpaces()
		if p.cells > 0 {
			p.out.WriteString(" | ")
		} else {
			p.startLine()
			if p.gfmTables {
				// The outer pipes keep an empty first cell and a table of one
				// column.
				p.out.WriteString("| ")
			}
		}
		p.cells++
		p.cellPos = p.out.Len()
		p.lineStart = false
	default:
		p.block()
	}
}

// closeBlock ends a block element.
func (p *parser) closeBlock(name string) {
	p.closeLinks()
	switch name {
	case "ul", "ol":
		if n := len(p.listOrdered); n > 0 {
			p.listOrdered = p.listOrdered[:n-1]
		}
		p.block()
	case "blockquote":
		if p.quoteDepth > 0 {
			p.quoteDepth--
		}
		p.block()
	case "pre":
		if p.inPre {
			p.endPre()
		}
	case "table":
		if n := len(p.layout); n > 0 {
			p.layout = p.layout[:n-1]
		}
		p.inRow = false
		p.block()
	case "thead", "tbody", "tfoot":
		// A table section is a grouping, not a paragraph: breaking the block
		// here would put a blank line between the head row and the separator
		// below it, and the table would stop being a table.
	case "td", "th":
		// Closing a cell changes nothing: the separator went in at its start.
	case "tr":
		p.trimSpaces()
		if p.gfmTables && p.cells > 0 {
			p.out.WriteString(" |")
		}
		p.out.WriteString("\n")
		// The first row of a GFM table is its head; the separator below it is
		// what makes a Markdown reader see a table at all.
		if p.gfmTables && p.rowIndex == 0 && p.cells > 0 {
			p.out.WriteString(p.prefix(len(p.listOrdered)) + "|" + strings.Repeat(" --- |", p.cells) + "\n")
		}
		p.rowIndex++
		p.inRow = false
		p.cells = 0
		p.lineStart = true
	default:
		p.block()
	}
}

// cellStart says whether the current cell is still empty.
func (p *parser) cellStart() bool { return p.out.Len() == p.cellPos }

// trimSpaces takes back the layout between two cells.
func (p *parser) trimSpaces() {
	p.out.Truncate(max(len(bytes.TrimRight(p.out.Bytes(), " ")), p.cellPos))
}

// isBlock says whether an element stands on lines of its own.
func isBlock(name string) bool {
	switch name {
	case "p", "div", "section", "article", "header", "footer", "main", "h1", "h2", "h3", "h4", "h5", "h6",
		"table", "thead", "tbody", "tfoot", "tr", "td", "th", "ul", "ol", "li", "blockquote", "pre", "hr":
		return true
	}
	return isBlockUnknown(name)
}

// hrefs is the stack of link targets being written.
func (p *parser) popHref() string {
	if n := len(p.hrefs); n > 0 {
		h := p.hrefs[n-1]
		p.hrefs = p.hrefs[:n-1]
		return h
	}
	return ""
}

// closeLinks ends every link that is still open. A page loses its </a> now and
// then; without this the rest of the page would become link text.
func (p *parser) closeLinks() {
	for len(p.hrefs) > 0 {
		target := p.popHref()
		if target == "" {
			continue
		}
		p.out.WriteString("](" + linkTarget(target) + ")")
	}
}

// linkTarget makes a link or image target Markdown can read. A parenthesis in
// the target would end it early and the whole link would show up as text, so
// such a target goes in angle brackets, which allow it.
func linkTarget(target string) string {
	t := strings.ReplaceAll(target, " ", "%20")
	if strings.ContainsAny(t, "()<>") || strings.ContainsAny(t, "\n\r") {
		t = "<" + strings.ReplaceAll(strings.ReplaceAll(t, ">", "%3E"), "<", "%3C") + ">"
	}
	return t
}

// trimLineIndents removes the indentation of every line after the first. It is
// layout from the source, not text: four spaces or a tab at a line start would
// make a code block out of the line (CommonMark 4.4).
func trimLineIndents(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lineStart := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if lineStart && (c == ' ' || c == '	') {
			continue
		}
		b.WriteByte(c)
		lineStart = c == '\n'
	}
	return b.String()
}

// finish tidies the result: no trailing spaces before a newline unless they are
// a hard line break, no more than one blank line, one final newline.
func (p *parser) finish() string {
	s := p.out.String()
	// A hard line break is two spaces and a newline; it has to survive the
	// cleanup, so it is parked under a marker that cannot occur in text.
	s = strings.ReplaceAll(s, "  \n", "\x00HARD\x00")
	s = regexp.MustCompile("[ \t]+\n").ReplaceAllString(s, "\n")
	// "  \n" is a hard break and must survive, so it is restored after the
	// cleanup above removed its spaces.
	s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	s = strings.ReplaceAll(s, "\x00HARD\x00", "  \n")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return s + "\n"
}

// isBlockUnknown says whether an unknown element should end the paragraph. A
// custom element is treated like a div, which is what an agent expects from a
// saved page.
func isBlockUnknown(name string) bool {
	switch name {
	case "video", "audio", "figure", "figcaption", "details", "summary", "dl", "dt", "dd", "nav", "aside", "form", "noscript", "iframe", "canvas", "svg":
		return true
	}
	return false
}

// parseTag reads one tag at s[i] and returns its name, direction, self-closing
// flag, attributes, and the position after it. next is -1 when s[i] does not
// start a tag.
func parseTag(s string, i int) (name string, closing, selfClosing bool, attrs map[string]string, next int) {
	if i >= len(s) || s[i] != '<' {
		return "", false, false, nil, -1
	}
	j := i + 1
	if j < len(s) && s[j] == '/' {
		closing = true
		j++
	}
	start := j
	for j < len(s) && isNameByte(s[j]) {
		j++
	}
	if j == start {
		return "", false, false, nil, -1 // "<" followed by nothing usable
	}
	name = strings.ToLower(s[start:j])
	attrs = map[string]string{}

	// Attributes up to the closing '>'.
	for j < len(s) {
		for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
			j++
		}
		if j >= len(s) {
			return "", false, false, nil, -1 // unterminated tag
		}
		if s[j] == '<' {
			return "", false, false, nil, -1 // the next tag starts, this one never ended
		}
		if s[j] == '>' {
			return name, closing, selfClosing, attrs, j + 1
		}
		if s[j] == '/' {
			selfClosing = true
			j++
			continue
		}
		kStart := j
		for j < len(s) && isNameByte(s[j]) {
			j++
		}
		if j == kStart {
			// Stray character inside a tag: skip it rather than loop forever.
			j++
			continue
		}
		k := strings.ToLower(s[kStart:j])
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j < len(s) && s[j] == '=' {
			j++
			for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
				j++
			}
			var v string
			v, j = readAttrValue(s, j)
			attrs[k] = v
		} else {
			attrs[k] = ""
		}
	}
	return "", false, false, nil, -1
}

// readAttrValue reads a quoted or unquoted attribute value.
func readAttrValue(s string, i int) (string, int) {
	if i >= len(s) {
		return "", i
	}
	if q := s[i]; q == '"' || q == '\'' {
		j := i + 1
		for j < len(s) && s[j] != q {
			j++
		}
		v := html.UnescapeString(s[i+1 : min(j, len(s))])
		if j < len(s) {
			j++
		}
		return v, j
	}
	j := i
	for j < len(s) && s[j] != '>' && s[j] != ' ' && s[j] != '\t' && s[j] != '\n' {
		j++
	}
	return html.UnescapeString(s[i:j]), j
}

func isNameByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b == '-' || b == '_' || b == ':' || b == '.':
		return true
	}
	return false
}
