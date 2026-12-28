package pdfmd

import (
	"maps"
	"strings"
	"testing"
)

// TestCMapShapes: a ligature is several characters, some writers put a section
// on one line, others end lines with CR.
func TestCMapShapes(t *testing.T) {
	for name, c := range map[string]struct {
		in   string
		want map[uint32]string
	}{
		"ligature":  {"1 beginbfchar\n<01> <00660069>\nendbfchar", map[uint32]string{1: "fi"}},
		"surrogate": {"1 beginbfchar\n<01> <D83DDE00>\nendbfchar", map[uint32]string{1: "😀"}},
		"one line":  {"2 beginbfchar <01><0041> <02><0042> endbfchar", map[uint32]string{1: "A", 2: "B"}},
		"cr":        {"1 beginbfrange\r<01> <03> <0061>\rendbfrange\r", map[uint32]string{1: "a", 2: "b", 3: "c"}},
		"list":      {"1 beginbfrange <01> <02> [<0078> <0079>] endbfrange", map[uint32]string{1: "x", 2: "y"}},
	} {
		if got := parseCMap(c.in); !maps.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

func TestWidthsOfAnArray(t *testing.T) {
	got := map[uint32]float64{}
	parseW("[3 [500 600 700] 10 12 250]", got)
	want := map[uint32]float64{3: 500, 4: 600, 5: 700, 10: 250, 11: 250, 12: 250}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTextString(t *testing.T) {
	for in, want := range map[string]string{
		"(Ein Bild)":            "Ein Bild",
		"<FEFF00C400660066>":    "Äff",
		"(\\376\\377\\000A)":    "A",
		"(Gr\xfc\xdfe \\(x\\))": "Grüße (x)",
	} {
		if got := textString(value("<</Alt "+in+"/Pg 3 0 R>>", "Alt")); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

// TestInheritedFonts: the resources may stand at the Pages node.
func TestInheritedFonts(t *testing.T) {
	cmap := "1 beginbfchar\n<41> <00DC>\nendbfchar"
	got, err := Convert(rawPDF(
		"1 0 obj\n<</Type/Catalog/Pages 2 0 R>>\nendobj",
		"2 0 obj\n<</Type/Pages/Kids[3 0 R]/Count 1/Resources<</Font<</F1 5 0 R>>>>>>\nendobj",
		"3 0 obj\n<</Type/Page/Parent 2 0 R/Contents 4 0 R>>\nendobj",
		"4 0 obj\n"+stream("", "BT /F1 12 Tf (A) Tj ET")+"\nendobj",
		"5 0 obj\n<</Type/Font/Subtype/TrueType/ToUnicode 6 0 R>>\nendobj",
		"6 0 obj\n"+stream("", cmap)+"\nendobj",
	))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != "Ü" {
		t.Errorf("got %q, want Ü", got)
	}
}

// taggedPDF is a page with a structure tree made of the given elements, which
// are numbered from 10; the root holds the kids named.
func taggedPDF(content, root string, elems ...string) []byte {
	objs := []string{
		"1 0 obj\n<</Type/Catalog/Pages 2 0 R/StructTreeRoot 5 0 R>>\nendobj",
		"2 0 obj\n<</Type/Pages/Kids[3 0 R]/Count 1>>\nendobj",
		"3 0 obj\n<</Type/Page/Parent 2 0 R/Contents 4 0 R/Resources<</Font<</F1 6 0 R>>>>>>\nendobj",
		"4 0 obj\n" + stream("", content) + "\nendobj",
		"5 0 obj\n<</Type/StructTreeRoot" + root + ">>\nendobj",
		"6 0 obj\n<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>\nendobj",
	}
	for i, e := range elems {
		objs = append(objs, itoa(10+i)+" 0 obj\n<</Type/StructElem/Pg 3 0 R"+e+">>\nendobj")
	}
	return rawPDF(objs...)
}

func block(id int, text string) string {
	return "/P <</MCID " + itoa(id) + ">> BDC BT /F1 12 Tf (" + text + ") Tj ET EMC\n"
}

// TestTreeKeepsAllText: what Word and LibreOffice write - paragraphs in cells and
// list items, role names of their own, several elements at the root.
func TestTreeKeepsAllText(t *testing.T) {
	content := block(0, "Titel") + block(1, "Punkt") + block(2, "Tief") + block(3, "Zelle") + block(4, "Wert") +
		"/P <</MCID 5>> BDC /Span <</Lang (de)>> BDC BT /F1 12 Tf (Innen) Tj ET EMC EMC\n"
	data := taggedPDF(content, "/RoleMap<</Ueberschrift/H1/Kreis/Rund/Rund/Kreis>>/K[10 0 R 11 0 R 18 0 R 24 0 R 25 0 R]",
		"/S/Ueberschrift/K 0", // 10
		"/S/L/K[12 0 R]",      // 11
		"/S/LI/K[13 0 R]",
		"/S/LBody/K[14 0 R 15 0 R]",
		"/S/P/K 1",
		"/S/L/K[16 0 R]", // 15
		"/S/LI/K[17 0 R]",
		"/S/P/K 2",
		"/S/Table/K[19 0 R]", // 18
		"/S/TR/K[20 0 R 22 0 R]",
		"/S/TD/K[21 0 R]", // 20
		"/S/P/K 3",
		"/S/TD/K[23 0 R]",
		"/S/P/K 4",
		"/S/Kreis/K 5",                // 24
		"/S/Figure/Alt(Ein Bild)/K[]", // 25
	)
	md, err := Convert(data)
	if err != nil {
		t.Fatal(err)
	}
	page, err := HTML(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Titel\n", "- Punkt\n  - Tief\n", "| Zelle | Wert |", "\nInnen\n", "Ein Bild"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	for _, want := range []string{"<h1>Titel</h1>", "<li>Punkt", "<li>Tief</li>", "<td>Zelle</td><td>Wert</td>", "Innen", "Ein Bild"} {
		if !strings.Contains(page, want) {
			t.Errorf("html lacks %q:\n%s", want, page)
		}
	}
	for _, once := range []string{"Titel", "Punkt", "Tief", "Zelle", "Innen"} {
		if n := strings.Count(md, once); n != 1 {
			t.Errorf("%q stands %d times in the markdown:\n%s", once, n, md)
		}
	}
}

// TestLinesOfOneBlock: T* and Td start at the line start, not where the last
// string ended, and the last word of a line is not glued to the next.
func TestLinesOfOneBlock(t *testing.T) {
	text := "BT /F1 12 Tf 14 TL 50 700 Td (eins) Tj T* (zwei) Tj 0 -14 Td (drei) Tj ET"
	for name, data := range map[string][]byte{
		"plain":  pageWith("", text),
		"tagged": taggedPDF("/P <</MCID 0>> BDC "+text+" EMC", "/K 10 0 R", "/S/P/K 0"),
	} {
		got, err := Convert(data)
		if err != nil {
			t.Fatal(err)
		}
		if f := strings.Fields(got); len(f) != 3 || f[0] != "eins" || f[1] != "zwei" || f[2] != "drei" {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
