package docxgen

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// document converts and returns word/document.xml, checked to be well-formed.
func document(t *testing.T, markdown string) string {
	t.Helper()
	doc := convertWithBase(t, markdown, t.TempDir())["word/document.xml"]
	dec := xml.NewDecoder(strings.NewReader(doc))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return doc
		} else if err != nil {
			t.Fatalf("document.xml: %v", err)
		}
	}
}

// TestBlocksInsideListsAndQuotesKeepTheirText: a code block under a list item is
// the most common shape of a README, and it was dropped without a word.
func TestBlocksInsideListsAndQuotesKeepTheirText(t *testing.T) {
	doc := document(t, "1. eins\n\n   ```sh\n   make all\n   ```\n\n   danach\n\n2. zwei\n\n> - li1\n> - li2\n>\n> ```\n> zitatcode\n> ```\n")
	for _, want := range []string{"make all", "zitatcode"} {
		if !strings.Contains(doc, `<w:pStyle w:val="Code"/></w:pPr><w:r><w:t xml:space="preserve">`+want) {
			t.Errorf("code %q is missing", want)
		}
	}
	// "danach" belongs to item one and must not become item two.
	if n := strings.Count(doc, `<w:numId w:val="3"/>`); n != 2 {
		t.Errorf("numbered paragraphs: %d, want 2", n)
	}
	if n := strings.Count(doc, `<w:numId w:val="2"/>`); n != 2 {
		t.Errorf("bullets inside the quote: %d, want 2", n)
	}
}

// TestEveryNumberedListCountsForItself: the second list went on with the number
// the first one stopped at.
func TestEveryNumberedListCountsForItself(t *testing.T) {
	parts := convertWithBase(t, "1. a\n2. b\n\nText\n\n5. c\n   1. tief\n", t.TempDir())
	if doc := parts["word/document.xml"]; strings.Count(doc, `<w:numId w:val="3"/>`) != 2 ||
		strings.Count(doc, `<w:numId w:val="4"/>`) != 2 {
		t.Errorf("the lists share a numId: %s", doc)
	}
	num := parts["word/numbering.xml"]
	if !strings.Contains(num, `<w:num w:numId="4"><w:abstractNumId w:val="1"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="5"/>`) {
		t.Errorf("the second list does not start at 5")
	}
}

// TestInlineTextIsResolved: the source spelling of an escape or an entity is not
// text, a wrapped line is a space, and nested formatting adds up.
func TestInlineTextIsResolved(t *testing.T) {
	doc := document(t, "a\\*b &amp; &copy; \\&amp; `c\\*d`\n\n**fetter\nUmbruch** ***beides*** ~~weg~~ ei\x1bn\n")
	for _, want := range []string{
		">a*b &amp; © &amp;amp; <", `>c\*d<`, ">fetter <",
		`<w:rPr><w:b/><w:i/></w:rPr><w:t xml:space="preserve">beides<`,
		`<w:rPr><w:strike/></w:rPr><w:t xml:space="preserve">weg<`, " ein<",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document lacks %q:\n%s", want, doc)
		}
	}
}

// TestPictureBeforeLink: the id of a picture was counted from the links written
// so far, so a link further down took the same one.
func TestPictureBeforeLink(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.png"), pngData(t, 2, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	parts := convertWithBase(t, "![B](x.png) [L](https://example.org)\n", dir)
	id := strings.SplitN(strings.SplitN(parts["word/document.xml"], `r:embed="`, 2)[1], `"`, 2)[0]
	rels := parts["word/_rels/document.xml.rels"]
	if strings.Count(rels, `Id="`+id+`"`) != 1 || !strings.Contains(rels, `Id="`+id+`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"`) {
		t.Errorf("%s is not the picture:\n%s", id, rels)
	}
}
