package epubmd

import (
	"os"
	"path/filepath"
	"testing"
)

// TestForeignBook: what books from other tools look like - a chapter name with a
// space, a colophon of their own, code with pipes in it.
func TestForeignBook(t *testing.T) {
	book := buildEPUB(t, []string{"Kapitel%201.xhtml", "colophon.xhtml"}, map[string]string{
		// The manifest speaks URL, the archive holds the plain name.
		"Kapitel 1.xhtml": "<h1>Eins</h1><pre><code>a | b\nc | d\n</code></pre>",
		"colophon.xhtml":  "<p>Gesetzt aus der Garamond.</p>",
	})
	got, err := Convert(book)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# Eins\n\n```\na | b\nc | d\n```\n\nGesetzt aus der Garamond.\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestPicturesDoNotOverwriteEachOther: two folders of a book may both hold a
// "bild.png"; one of them ended up in both places.
func TestPicturesDoNotOverwriteEachOther(t *testing.T) {
	images := []Image{{Name: "bild.png", part: "a/bild.png"}}
	if got := imageName(images, "a/bild.png"); got != "bild.png" {
		t.Errorf("same picture: %q", got)
	}
	if got := imageName(images, "b/bild.png"); got != "bild-2.png" {
		t.Errorf("other picture: %q", got)
	}
}

// TestOutputTakesOneBook: the second book replaced the first one in the same
// file, and the exit code said that all was well.
func TestOutputTakesOneBook(t *testing.T) {
	out := filepath.Join(t.TempDir(), "o.html")
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if code := RunHTML([]string{"-o", out, "a.epub", "b.epub"}, null, null, null); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
}

func TestAttrValue(t *testing.T) {
	tag := `<img data-src="x" src='a&amp;b.png' alt="1 &lt; 2">`
	if src, alt := attrValue(tag, "src"), attrValue(tag, "alt"); src != "a&b.png" || alt != "1 < 2" {
		t.Errorf("src %q, alt %q", src, alt)
	}
}
