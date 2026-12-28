package rtfmd

import (
	"strings"
	"testing"
	"time"
)

// TestNothingIsLost: text and characters that word processors write in other
// ways than as plain letters.
func TestNothingIsLost(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"quotes", `\pard \ldblquote a\rdblquote  \endash  b\rquote s\emdash c\par`, "“a” – b’s—c\n"},
		{"hyphen", `\pard E\_Mail Donau\-dampf\par`, "E-Mail Donaudampf\n"},
		{"surrogates", `\pard \u-10179?\u-8704? \uc0\u-10179\u-8704 x\par`, "😀 😀x\n"},
		{"uc ends with its group", `\pard {\uc3\u228???}\u246?b\par`, "äöb\n"},
		{"fallback ends with its group", `\pard {\u228}bc\par`, "äbc\n"},
		{"raw bytes", "\\pard Gr\xfc\xdfe\\par", "Grüße\n"},
		{"binary", "\\pard a{\\pict\\wmetafile8\\bin5 }}{{x}b\\par", "ab\n"},
		{"section", `\pard eins\sect\pard zwei\page drei\par`, "eins\n\nzwei\n\ndrei\n"},
		{"field in a footer", `{\footer Seite {\field{\*\fldinst PAGE}{\fldrslt 7}}\par}{\headerf Kopf\par}\pard Text\par`, "Text\n"},
		{"footnote in a sentence", `\pard vor{\footnote \pard\plain Fuss\par} nach\par`, "vor nach\n"},
		{"link inside the document", `\pard {\field{\*\fldinst HYPERLINK \\l "_Toc1"}{\fldrslt Kapitel}}\par`, "Kapitel\n"},
		{"bold in pieces", `\pard {\b\fs24 a}{\b\fs28 b }c\par`, "**ab** c\n"},
		{"indent", `\pard\tab Text\par`, "Text\n"},
		{"break in a heading", `{\stylesheet{\s1 heading 1;}}\pard\s1 a\line b\par`, "# a b\n"},
		{"word list", `\pard\ls1{\listtext\f3\'b7\tab}eins\par\pard\ls2{\listtext 1.\tab}zwei\par{\listtext 2.\tab}drei\par\pard Ende\par`,
			"- eins\n1. zwei\n2. drei\n\nEnde\n"},
		{"sublists start over", `\pard\li720{\listtext 1.\tab}a\par\pard\li1440{\listtext a)\tab}b\par\pard\li720{\listtext 2.\tab}c\par\pard\li1440{\listtext a)\tab}d\par`,
			"1. a\n   1. b\n2. c\n   1. d\n"},
		{"cells", `\trowd\cellx1\cellx2\pard\intbl a\par b\cell x|y\cell\row\pard\intbl c\cell d\cell\row\pard Ende\par`,
			"| a b | x\\|y |\n| --- | --- |\n| c | d |\n\nEnde\n"},
	} {
		if got := mustConvert(t, rtf(c.in)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// TestBrokenMarkupEnds: a length that points behind the end, a text that stops in
// the middle of a control word.
func TestBrokenMarkupEnds(t *testing.T) {
	for _, s := range []string{`\bin99999999 x`, `\bin-5 x`, `\'`, `\'9`, `\u`, `\u99999999999 x`, `}}}} x`, strings.Repeat("{", 100000), `\uc-1\u228 x`, `\uc99999\u228 x`} {
		_, _ = Convert([]byte(`{\rtf1 ` + s))
	}
}

// TestLongParagraphIsLinear: every escaped letter is a piece of its own, and
// 200 kB of them took more than ten seconds.
func TestLongParagraphIsLinear(t *testing.T) {
	start := time.Now()
	got := mustConvert(t, rtf(strings.Repeat(`\'e4`, 400000)))
	if len(got) != 800001 {
		t.Errorf("%d bytes", len(got))
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}
