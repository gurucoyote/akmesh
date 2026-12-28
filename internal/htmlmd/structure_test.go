package htmlmd

import (
	"strings"
	"testing"
	"time"

	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// render is what a Markdown reader makes of the result.
func render(t *testing.T, md string) string {
	t.Helper()
	var b bytes.Buffer
	if err := goldmark.New(goldmark.WithExtensions(extension.GFM)).Convert([]byte(md), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestStructureSurvives: the shapes goldmark, a browser and a word processor
// write, each of which came out as something else.
func TestStructureSurvives(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"loose list", "<ol>\n<li>\n<p>a</p>\n<pre><code>x\ny\n</code></pre>\n</li>\n<li>\n<p>b</p>\n</li>\n</ol>", "1. a\n\n   ```\n   x\n   y\n   ```\n1. b\n"},
		{"list in ordered list", "<ol><li>a<ul><li>b</li></ul></li></ol>", "1. a\n   - b\n"},
		{"code block", "<pre><code>a | b\nc &lt; d\n</code></pre>", "```\na | b\nc < d\n```\n"},
		{"fence in code", "<pre>```\nx\n```</pre>", "````\n```\nx\n```\n````\n"},
		{"br in code", "<pre>a<br>b</pre>", "```\na\nb\n```\n"},
		{"markup in code", "<p><code>f(<em>x</em>, <a href=\"u\">`y`</a>)</code></p>", "``f(x, `y`)``\n"},
		{"space in bold", "<p><b>fett </b>und <i></i>mehr</p>", "**fett** und mehr\n"},
		{"unclosed bold", "<p><b>a</p><p>b</b></p>", "a\n\nb\n"},
		{"quote", "<blockquote>\n<p><b>a</b></p>\n<p><a href=\"u\">b</a></p>\n</blockquote>", "> **a**\n\n> [b](u)\n"},
		{"tag as text", "<p>List&lt;String&gt; &amp;amp; a &lt; b &amp; c</p>", "List\\<String> \\&amp; a < b & c\n"},
	} {
		if got := Convert(c.in); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// TestGFMTableIsAlwaysATable: a paragraph or a break in a cell tore the table
// apart, an empty first cell shifted the columns, and a table of one column
// became a heading.
func TestGFMTableIsAlwaysATable(t *testing.T) {
	for in, want := range map[string]string{
		"<p>vor</p><table>\n <tr>\n  <td><p>a</p></td>\n  <td>b<br>c\n </td>\n </tr>\n</table>": "vor\n\n| a | b c |\n| --- | --- |\n",
		"<table><tr><th></th><th>x</th></tr><tr><td>1</td><td></td></tr></table>":               "|  | x |\n| --- | --- |\n| 1 |  |\n",
		"<table><tr><td>eins</td></tr></table>":                                                 "| eins |\n| --- |\n",
	} {
		got := ConvertGFM(in)
		if got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
		if html := render(t, got); strings.Count(html, "<table>") != 1 {
			t.Errorf("%q is not a table:\n%s", got, html)
		}
	}
	// A table that only holds another one is the layout of a mail, not data.
	got := ConvertGFM("<table><tr><td><h1>Titel</h1><table><tr><td>a</td></tr></table></td></tr></table>")
	if want := "# Titel\n\n| a |\n| --- |\n"; got != want {
		t.Errorf("layout table: got %q, want %q", got, want)
	}
}

// TestLargeAndBrokenInputIsLinear: each of these took time with the square of
// its length.
func TestLargeAndBrokenInputIsLinear(t *testing.T) {
	start := time.Now()
	Convert("<ul>" + strings.Repeat("<li>eintrag mit text</li>", 200000) + "</ul>")
	Convert(strings.Repeat("<a ", 200000))
	Convert(strings.Repeat("<script>x</script>", 50000))
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}
