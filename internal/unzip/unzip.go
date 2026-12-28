// Package unzip extracts zip archives with archive/zip: the deflate and store
// methods need nothing else, and Zip64 comes with the library. gzip and cpio do
// not read zip, and it is the second most used missing command (acmesh-f1e).
//
// What it does not do: encrypted entries (there is no zipcrypto in Go's
// standard library) and non-UTF-8 name guessing. Both are reported instead of
// producing half an archive.
package unzip

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Run implements unzip [-l] [-o] [-q] [-p] [-d DIR] FILE [MEMBER...]
func Run(cmd string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	list := false
	overwrite := false
	quiet := false
	toStdout := false
	dir := "."
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-l" || a == "--list":
			list = true
		case a == "-o" || a == "--overwrite":
			overwrite = true
		case a == "-q" || a == "--quiet":
			quiet = true
		case a == "-p":
			toStdout = true
			quiet = true
		case a == "-d":
			i++
			if i >= len(args) {
				fmt.Fprintln(stderr, "unzip: -d needs a directory")
				return 1
			}
			dir = args[i]
		case a == "--":
			rest = append(rest, args[i+1:]...)
			i = len(args)
		case len(a) > 1 && a[0] == '-':
			fmt.Fprintf(stderr, "unzip: unrecognized option '%s'\n", a)
			return 1
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "unzip: usage: unzip [-l] [-o] [-q] [-d DIR] FILE [MEMBER...]")
		return 1
	}
	archive, members := rest[0], rest[1:]
	r, err := zip.OpenReader(archive)
	if err != nil {
		fmt.Fprintf(stderr, "unzip: %v\n", err)
		return 1
	}
	defer r.Close()

	patterns := make([]*regexp.Regexp, len(members))
	matched := make([]bool, len(members))
	for i, m := range members {
		patterns[i] = glob(m)
	}
	want := func(name string) bool {
		found := len(members) == 0
		for i, m := range members {
			if m == name || strings.HasPrefix(name, strings.TrimSuffix(m, "/")+"/") || patterns[i].MatchString(name) {
				matched[i], found = true, true
			}
		}
		return found
	}
	// Exit 11 as in Info-ZIP: a misspelled member must not look like success.
	unmatched := func(code int) int {
		for i, m := range members {
			if !matched[i] {
				fmt.Fprintf(stderr, "caution: filename not matched:  %s\n", m)
				code = 11
			}
		}
		return code
	}

	if list {
		listArchive(r, want, stdout, stderr)
		return unmatched(0)
	}

	code := 0
	// Links come last: a link made early would redirect the entries after it to
	// wherever the archive likes.
	links := map[string]*zip.File{}
	var linkOrder []string
	for _, f := range r.File {
		if !want(f.Name) {
			continue
		}
		if f.FileInfo().IsDir() {
			if !toStdout {
				if err := os.MkdirAll(filepath.Join(dir, safeName(f.Name)), 0o755); err != nil {
					fmt.Fprintf(stderr, "unzip: %v\n", err)
					code = 1
				}
			}
			continue
		}
		if toStdout {
			if err := copyEntry(f, stdout); err != nil {
				fmt.Fprintf(stderr, "unzip: %s: %v\n", f.Name, err)
				code = 1
			}
			continue
		}
		target := filepath.Join(dir, safeName(f.Name))
		if !overwrite {
			if _, err := os.Lstat(target); err == nil {
				fmt.Fprintf(stderr, "unzip: %s already exists, not replaced (use -o)\n", target)
				code = 1
				continue
			}
		}
		if f.Mode()&os.ModeSymlink != 0 {
			if links[target] == nil {
				linkOrder = append(linkOrder, target)
			}
			links[target] = f
			continue
		}
		if err := extractOne(f, target); err != nil {
			fmt.Fprintf(stderr, "unzip: %s: %v\n", f.Name, err)
			code = 1
			continue
		}
		if !quiet {
			fmt.Fprintf(stdout, "  inflating: %s\n", target)
		}
	}
	for _, target := range linkOrder {
		to, err := makeLink(links[target], target)
		if err != nil {
			fmt.Fprintf(stderr, "unzip: %s: %v\n", links[target].Name, err)
			code = 1
			continue
		}
		if !quiet {
			fmt.Fprintf(stdout, "    linking: %s -> %s\n", target, to)
		}
	}
	return unmatched(code)
}

// glob turns a member pattern into a regular expression. As in Info-ZIP "*"
// also covers "/".
func glob(pattern string) *regexp.Regexp {
	expr := regexp.QuoteMeta(pattern)
	expr = strings.NewReplacer(`\*`, ".*", `\?`, ".", `\[`, "[", `\]`, "]", "[!", "[^").Replace(expr)
	re, err := regexp.Compile("(?s)^" + expr + "$")
	if err != nil {
		return regexp.MustCompile("^" + regexp.QuoteMeta(pattern) + "$")
	}
	return re
}

// makeLink creates the symbolic link an entry describes; its content is the target.
func makeLink(f *zip.File, target string) (string, error) {
	var to strings.Builder
	if err := copyEntry(f, &to); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return to.String(), os.Symlink(to.String(), target)
}

// listArchive prints the table unzip -l shows: lengths, date and name.
func listArchive(r *zip.ReadCloser, want func(string) bool, stdout, stderr io.Writer) {
	var total uint64
	count := 0
	fmt.Fprintln(stdout, "  Length      Date    Time    Name")
	for _, f := range r.File {
		if !want(f.Name) {
			continue
		}
		total += f.UncompressedSize64
		count++
		fmt.Fprintf(stdout, "%8d  %s  %s\n", f.UncompressedSize64,
			f.Modified.Format("2006-01-02 15:04"), f.Name)
	}
	fmt.Fprintf(stdout, "%8d  %d file(s)\n", total, count)
}

// copyEntry writes one member to a writer.
func copyEntry(f *zip.File, w io.Writer) error {
	rc, err := f.Open()
	if err != nil {
		return cleanErr(err)
	}
	defer rc.Close()
	_, err = io.Copy(w, rc)
	return cleanErr(err)
}

// extractOne writes one member to disk with its permissions and modification
// time, creating the directories it needs.
func extractOne(f *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	mode := f.Mode()
	if mode == 0 || mode.IsDir() {
		mode = 0o644
	}
	// Written beside the target and moved over it once the checksum was right: a
	// damaged entry must not cost the old file, and a link is replaced, not
	// written through.
	tmp := target + ".unzip-tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	err = copyEntry(f, out)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, target)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	// A file that says it is executable has to stay executable.
	if mode&0o111 != 0 {
		_ = os.Chmod(target, mode.Perm())
	}
	if !f.Modified.IsZero() {
		_ = os.Chtimes(target, f.Modified, f.Modified)
	}
	return nil
}

// safeName keeps an entry inside the target directory: an archive may carry
// "../" or an absolute path, and unpacking that is how a zip escapes its
// directory (zip slip).
func safeName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	parts := strings.Split(name, "/")
	var clean []string
	for _, p := range parts {
		switch p {
		case "", ".", "..":
			continue
		}
		// A Windows drive letter is not a directory.
		if len(p) == 2 && p[1] == ':' {
			continue
		}
		clean = append(clean, p)
	}
	return filepath.Join(clean...)
}

// cleanErr shortens the archive/zip error for an entry that cannot be read.
func cleanErr(err error) error {
	if err == nil {
		return nil
	}
	if err == io.ErrUnexpectedEOF {
		return fmt.Errorf("truncated entry")
	}
	return err
}
