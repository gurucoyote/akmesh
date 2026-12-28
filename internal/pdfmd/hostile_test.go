package pdfmd

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"testing"
	"time"
)

func stream(dict, body string) string {
	return fmt.Sprintf("<<%s /Length %d>>\nstream\n%s\nendstream", dict, len(body), body)
}

// rawPDF joins objects that carry their own numbers.
func rawPDF(objects ...string) []byte {
	return []byte("%PDF-1.4\n" + strings.Join(objects, "\n") + "\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")
}

func deflate(s string) string {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return b.String()
}

func mustEnd(t *testing.T, name string, f func()) {
	t.Helper()
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		f()
	}()
	select {
	case p := <-done:
		if p != nil {
			t.Errorf("%s: panic: %v", name, p)
		}
	case <-time.After(20 * time.Second):
		// The goroutine may be eating memory: do not go on.
		panic(name + ": does not end")
	}
}

// TestDamagedContentEnds: brackets that do not match ended in a panic or an endless loop.
func TestDamagedContentEnds(t *testing.T) {
	for _, c := range []string{"BT (", "BT [(a", "BT [ ) ] TJ", "BT [ > ] TJ", "BT [ [ ] TJ", "BT <", "BT <<", "( \\"} {
		mustEnd(t, c, func() { _, _ = Convert(pageWith("", c)) })
	}
	for _, c := range []string{"[ > ]", "[ < ]", "[ ) ]", "[<<", "["} {
		mustEnd(t, c, func() { arrayItems(c) })
	}
}

// TestFormsThatDrawForms: the nesting is limited, but five levels of a hundred
// drawings each are still 10^8 forms and more.
func TestFormsThatDrawForms(t *testing.T) {
	objs := []string{
		"1 0 obj\n<</Type/Catalog/Pages 2 0 R>>\nendobj",
		"2 0 obj\n<</Type/Pages/Kids[3 0 R]/Count 1>>\nendobj",
		"3 0 obj\n<</Type/Page/Parent 2 0 R/Contents 4 0 R/Resources<</XObject<</X 10 0 R>>>>>>\nendobj",
		"4 0 obj\n" + stream("", "/X Do") + "\nendobj",
	}
	for i := 10; i < 16; i++ {
		objs = append(objs, fmt.Sprintf("%d 0 obj\n%s\nendobj", i,
			stream(fmt.Sprintf("/Type/XObject/Subtype/Form/Resources<</XObject<</X %d 0 R>>>>", i+1), strings.Repeat("/X Do ", 100))))
	}
	mustEnd(t, "forms", func() { _, _ = Convert(rawPDF(objs...)) })
}

// TestTreeInACircle: elements that name each other as children.
func TestTreeInACircle(t *testing.T) {
	objs := []string{
		"1 0 obj\n<</Type/Catalog/Pages 2 0 R/StructTreeRoot 5 0 R>>\nendobj",
		"2 0 obj\n<</Type/Pages/Kids[3 0 R]/Count 1>>\nendobj",
		"3 0 obj\n<</Type/Page/Parent 2 0 R/Contents 4 0 R>>\nendobj",
		"4 0 obj\n" + stream("", "BT (x) Tj ET") + "\nendobj",
		"5 0 obj\n<</Type/StructTreeRoot/K[6 0 R 7 0 R]>>\nendobj",
		"6 0 obj\n<</Type/StructElem/S/Sect/K[7 0 R 7 0 R 6 0 R]>>\nendobj",
		"7 0 obj\n<</Type/StructElem/S/Sect/K[6 0 R 6 0 R 7 0 R]>>\nendobj",
	}
	mustEnd(t, "tree", func() { _, _ = Convert(rawPDF(objs...)) })
}

// TestStreamsAreReadAsFarAsTheyGo: a bomb stops at the limit, a cut stream still
// gives the text in front of the cut.
func TestStreamsAreReadAsFarAsTheyGo(t *testing.T) {
	bomb := &object{dict: "<</Filter/FlateDecode>>", stream: []byte(deflate(strings.Repeat("\x00", maxStream+1000)))}
	if n := len(decoded(bomb)); n > maxStream {
		t.Errorf("%d bytes unpacked", n)
	}
	whole := deflate("BT /F1 12 Tf (Anfang) Tj ET " + strings.Repeat("% rest ", 3))
	cutOff := &object{dict: "<</Filter/FlateDecode>>", stream: []byte(whole[:len(whole)-4])}
	if got := string(decoded(cutOff)); !strings.Contains(got, "(Anfang)") {
		t.Errorf("a stream without its checksum gave %q", got)
	}
}

// TestLaterVersionOfAnObjectCounts: a file edited in place holds the old page
// text in an object stream and the new one behind it.
func TestLaterVersionOfAnObjectCounts(t *testing.T) {
	head := "4 0 "
	old := "<</Alt/Alt>>"
	d := parseObjects(rawPDF(
		"9 0 obj\n"+stream(fmt.Sprintf("/Type/ObjStm/N 1/First %d", len(head)), head+old)+"\nendobj",
		"4 0 obj\n<</Neu/Neu>>\nendobj",
	))
	if o := d["4 0"]; o == nil || !strings.Contains(o.dict, "Neu") {
		t.Errorf("object 4 is %+v", o)
	}
}
