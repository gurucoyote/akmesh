package epubgen

import (
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestChaptersAreWellFormed: a reader shows an error page instead of a chapter
// that is not XML, and a page from the web never is.
func TestChaptersAreWellFormed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.png"), testPNG(t, 2, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	page := "<BODY class=a><div id=x>\n<h1>Eins &amp; mehr</h1><p>a&nbsp;b &copy; 1 < 2 & 3<p>zwei<br>drei<hr>" +
		"<ul><li>eins<ul><li>tief</ul><li>zwei</ul><!-- a -- b --><script>if (a<b) {}</script>" +
		"<table><tr><td>1<td>2<tr><td>3</table><input disabled value='a\"b' @click=\"f()\">" +
		"<img src='x.png' alt='Ein \"Bild\"'></div>\x1b\n<h1>Zwei</h1></section><div><div>innen</div>danach</div></BODY>"
	var buf bytes.Buffer
	if err := ConvertHTML(&buf, []byte(page), Options{BaseDir: dir}); err != nil {
		t.Fatal(err)
	}
	parts := bookParts(t, buf.Bytes())
	for name, body := range parts {
		if !strings.HasSuffix(name, "html") && !strings.HasSuffix(name, ".opf") {
			continue
		}
		dec := xml.NewDecoder(strings.NewReader(body))
		for {
			if _, err := dec.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Errorf("%s: %v\n%s", name, err, body)
				break
			}
		}
	}
	two := parts["OEBPS/chapter2.xhtml"]
	for _, want := range []string{
		"a\u00a0b © 1 &lt; 2 &amp; 3</p><p>zwei<br/>drei</p><hr/>",
		"<ul><li>eins<ul><li>tief</li></ul></li><li>zwei</li></ul>",
		"<tr><td>1</td><td>2</td></tr><tr><td>3</td></tr></table>",
		`<img src="images/bild1.png" alt="Ein &quot;Bild&quot;"/>`,
	} {
		if !strings.Contains(two, want) {
			t.Errorf("chapter 2 lacks %q:\n%s", want, two)
		}
	}
	if three := parts["OEBPS/chapter3.xhtml"]; !strings.Contains(three, "<div><div>innen</div>danach</div>") {
		t.Errorf("chapter 3: %s", three)
	}
}
