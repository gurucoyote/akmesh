package docxmd

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func item(numID, level, body string) string {
	return `<w:p><w:pPr><w:numPr><w:ilvl w:val="` + level + `"/><w:numId w:val="` + numID + `"/></w:numPr></w:pPr>` + body + `</w:p>`
}

func run(props, s string) string {
	return `<w:r><w:rPr>` + props + `</w:rPr><w:t xml:space="preserve">` + s + `</w:t></w:r>`
}

// TestTextIsNotLost: every shape here is one Word writes, and each lost or
// damaged its text.
func TestTextIsNotLost(t *testing.T) {
	cell := func(s string) string { return `<w:tc>` + s + `</w:tc>` }
	p := func(s string) string { return para("", s) }
	for _, c := range []struct{ name, body, want string }{
		{"moved text", p(`<w:moveTo>` + text("hierher") + `</w:moveTo>`), "hierher\n"},
		{"field", p(text("Seite ") + `<w:fldSimple w:instr="PAGE">` + text("7") + `</w:fldSimple>`), "Seite 7\n"},
		{"hyphen", p(`<w:r><w:t>SON</w:t><w:noBreakHyphen/><w:t>7</w:t></w:r>`), "SON-7\n"},
		{"text box", p(`<w:r><mc:AlternateContent><mc:Choice><w:drawing><w:txbxContent>` + p(text("Kasten")) +
			`</w:txbxContent></w:drawing></mc:Choice><mc:Fallback><w:pict><w:txbxContent>` + p(text("Kasten")) +
			`</w:txbxContent></w:pict></mc:Fallback></mc:AlternateContent></w:r>`), "Kasten\n"},
		{"nested table", `<w:tbl><w:tr>` + cell(p(text("aussen"))+`<w:tbl><w:tr>`+cell(p(text("innen")))+`</w:tr></w:tbl>`) + `</w:tr></w:tbl>`,
			"| aussen innen |\n| --- |\n"},
		{"wrapped cell", `<w:tbl><w:tr>` + cell(`<w:sdt><w:sdtContent>`+p(text("a|b")+`<w:br/>`+run(`<w:rFonts w:ascii="Consolas"/>`, "c|d"))+`</w:sdtContent></w:sdt>`) + `</w:tr></w:tbl>`,
			"| a\\|b `c\\|d` |\n| --- |\n"},
		{"space in bold", p(run("<w:b/>", "Hinweis: ") + text("mehr")), "**Hinweis:** mehr\n"},
		{"code is verbatim", p(run(`<w:rFonts w:ascii="Consolas"/>`, "foo_bar`x")), "``foo_bar`x``\n"},
		{"numbered heading", `<w:p><w:pPr><w:pStyle w:val="Heading1"/><w:numPr><w:numId w:val="2"/></w:numPr></w:pPr>` + text("Titel") + `</w:p>`, "# Titel\n"},
		{"numId 0", item("0", "0", text("kein Punkt")), "kein Punkt\n"},
	} {
		if got := mustConvert(t, makeDocx(t, c.body, "")); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestSublistsStartOver: the counter of a sublist ran on through the next item,
// and an indent of two columns does not reach under the text of "1. ".
func TestSublistsStartOver(t *testing.T) {
	numbering := `<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:abstractNum w:abstractNumId="1">` +
		`<w:lvl w:ilvl="0"><w:start w:val="4"/><w:numFmt w:val="decimal"/></w:lvl><w:lvl w:ilvl="1"><w:numFmt w:val="decimal"/></w:lvl></w:abstractNum>` +
		`<w:num w:numId="1"><w:abstractNumId w:val="1"/></w:num></w:numbering>`
	body := item("1", "0", text("a")) + item("1", "1", text("b")) + item("1", "0", text("c")) + item("1", "1", text("d")) +
		item("1", "99999999999", text("e")) + item("1", "-5", text("f"))
	got := mustConvert(t, makeDocxWithNumbering(t, body, numbering))
	if want := "4. a\n   1. b\n5. c\n   1. d\n"; !strings.HasPrefix(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestPictureNameIsAPicture: the name comes from the document and the bytes go
// next to the output file, where ".bashrc" may already mean something.
func TestPictureNameIsAPicture(t *testing.T) {
	for target, want := range map[string]string{
		"media/.bashrc": "bild.bin", `media/..\..\x.png`: "x.png", "media/image1.PNG": "image1.PNG", "media/..": "bild.bin",
	} {
		if got := (&writer{}).imageName(target); got != want {
			t.Errorf("%s: got %q, want %q", target, got, want)
		}
	}
}

// TestHostilePackage: a small file must not take all the memory or the stack.
func TestHostilePackage(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("word/document.xml")
	chunk := bytes.Repeat([]byte(" "), 1<<20)
	for range maxPart>>20 + 1 {
		f.Write(chunk)
	}
	zw.Close()
	if _, err := Convert(buf.Bytes()); err == nil || !strings.Contains(err.Error(), "unpacks to more") {
		t.Errorf("bomb: %v", err)
	}
	if _, err := Convert(makeDocx(t, strings.Repeat("<w:p>", maxDepth)+strings.Repeat("</w:p>", maxDepth), "")); err == nil {
		t.Error("nesting is not bounded")
	}
}
