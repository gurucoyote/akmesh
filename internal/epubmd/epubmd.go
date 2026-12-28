// Package epubmd reads an EPUB into Markdown.
//
// An EPUB is a ZIP whose parts point at each other: META-INF/container.xml names
// the package document, the package document lists the chapters in its manifest
// and orders them in its spine. The spine is the book; a reader that sorts file
// names instead gets the chapters in whatever order the author's tool happened to
// save them.
//
// The chapters themselves are XHTML. They are handed to the same converter that
// reads an HTML page, so an EPUB chapter and its HTML source produce the same
// Markdown - one piece of code, one set of rules about links, lists and tables.
package epubmd

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/gurucoyote/akmesh/internal/htmlmd"
)

// Convert returns the Markdown of an EPUB book. Chapters are joined by a blank
// line, in the order the package declares them.
func Convert(data []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("not a zip archive: %w", err)
	}
	files := map[string]*zip.File{}
	for _, f := range r.File {
		files[f.Name] = f
	}

	rootfile, err := rootFilePath(files)
	if err != nil {
		return "", err
	}
	opf, err := readFile(files, rootfile)
	if err != nil {
		return "", err
	}
	var pkg packageDoc
	if err := xml.Unmarshal(opf, &pkg); err != nil {
		return "", fmt.Errorf("package document %s: %w", rootfile, err)
	}

	base := path.Dir(rootfile)
	// id -> item, so the spine can name chapters by id.
	byID := map[string]item{}
	for _, it := range pkg.Manifest.Items {
		byID[it.ID] = it
	}

	var chapters []string
	for _, ref := range pkg.Spine.ItemRefs {
		it, ok := byID[ref.IDRef]
		if !ok {
			continue
		}
		// The nav document is the table of contents, not a chapter; printing it
		// puts the contents into the book twice.
		if strings.Contains(it.Properties, "nav") {
			continue
		}
		// The licence page this tool writes itself (internal/epubgen) is not
		// the author's text. Read back, it must not become a chapter, or a book
		// made from a book carries the licence twice.
		body, err := readFile(files, path.Join(base, it.Href))
		if err != nil {
			// A missing chapter must not silently shorten the book.
			return "", err
		}
		if isOwnColophon(it.Href, body) {
			continue
		}
		md := strings.TrimSpace(htmlmd.ConvertGFM(bodyOf(string(body))))
		if md == "" {
			continue
		}
		chapters = append(chapters, md)
	}
	if len(chapters) == 0 {
		return "", errors.New("no readable chapter in the spine")
	}
	return strings.Join(chapters, "\n\n") + "\n", nil
}

// isOwnColophon recognizes that page by its heading as well: other books have a
// colophon.xhtml too, and theirs is text.
func isOwnColophon(href string, body []byte) bool {
	return path.Base(href) == "colophon.xhtml" && bytes.Contains(body, []byte("<h1>Schriften und Lizenzen</h1>"))
}

// bodyOf returns what stands between <body> and </body>.
//
// A chapter file is a whole XHTML document: XML declaration, doctype, head with a
// title and the stylesheet. Only the body is text. Handing the file to the HTML
// converter unchanged puts the declaration, the title and every CSS rule into the
// book - readable-looking output and wrong.
func bodyOf(xhtml string) string {
	start := strings.Index(strings.ToLower(xhtml), "<body")
	if start < 0 {
		// A fragment without <body> is already what we want.
		return xhtml
	}
	open := strings.Index(xhtml[start:], ">")
	if open < 0 {
		return xhtml
	}
	rest := xhtml[start+open+1:]
	if end := strings.Index(strings.ToLower(rest), "</body>"); end >= 0 {
		return rest[:end]
	}
	return rest
}

// rootFilePath follows META-INF/container.xml to the package document.
func rootFilePath(files map[string]*zip.File) (string, error) {
	body, err := readFile(files, "META-INF/container.xml")
	if err != nil {
		return "", errors.New("no META-INF/container.xml: this zip is not an EPUB")
	}
	var c container
	if err := xml.Unmarshal(body, &c); err != nil {
		return "", fmt.Errorf("container.xml: %w", err)
	}
	for _, rf := range c.Rootfiles {
		if rf.FullPath != "" {
			return rf.FullPath, nil
		}
	}
	return "", errors.New("container.xml names no package document")
}

// maxPart is the most one part may unpack to. Deflate reaches 1000:1, so a book
// of a few megabytes could otherwise take all the memory there is.
const maxPart = 128 << 20

// readFile returns the content of one part. A reference is a URL, so a chapter
// called "Kapitel 1.xhtml" is asked for as "Kapitel%201.xhtml".
func readFile(files map[string]*zip.File, name string) ([]byte, error) {
	f, ok := files[name]
	if !ok {
		if plain, err := url.PathUnescape(name); err == nil {
			f, ok = files[plain]
		}
	}
	if !ok {
		return nil, fmt.Errorf("part %s is missing", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxPart+1))
	if err == nil && len(data) > maxPart {
		err = fmt.Errorf("part %s unpacks to more than %d MiB", name, maxPart>>20)
	}
	return data, err
}

type container struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type item struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type packageDoc struct {
	Metadata struct {
		Title    string `xml:"title"`
		Language string `xml:"language"`
	} `xml:"metadata"`
	Manifest struct {
		Items []item `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		ItemRefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}
