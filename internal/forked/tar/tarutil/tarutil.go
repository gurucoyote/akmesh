// Copyright 2019-2021 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package tarutil carries the u-root tar helpers, forked with the tar command.
// Local changes: ListArchive hands the headers to the caller, VerboseFilterTo
// takes a writer, Opts knows StripComponents, Exclude and Members, and links are
// extracted.
package tarutil

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gurucoyote/akmesh/internal/forked/tar/upath"
)

// Opts contains options for creating and extracting tar files.
type Opts struct {
	// Filters are applied to each file while creating or extracting a tar
	// archive. The filter can modify the tar.Header struct. If the filter
	// returns false, the file is omitted.
	Filters []Filter

	// By default, when creating a tar archive, all directories are walked
	// to include all sub-directories. Set to true to prevent this
	// behavior.
	NoRecursion bool

	// Change to this directory before any operations. This is equivalent
	// to "tar -C DIR".
	ChangeDirectory string

	// StripComponents drops that many leading path elements while
	// extracting, like "tar --strip-components=N".
	StripComponents int

	// Exclude holds patterns, like "tar --exclude=PATTERN": a path is left out
	// with everything below it when the pattern matches it or its end.
	Exclude []string

	// Members restricts reading to these names and what lies below them; empty
	// means all. One that never turns up is an error.
	Members []string

	// Self identifies the archive being written. A tar file inside the tree it
	// packs would otherwise be read while it grows, which produces an archive
	// that contains a truncated copy of itself (acmesh-vc3). GNU tar leaves it
	// out and warns.
	Self os.FileInfo

	// OnSelf is called with the path of the skipped archive, so the caller can
	// print the warning.
	OnSelf func(name string)

	// OnAbs is called once when a leading "/" has to be dropped from member
	// names, so the caller can print GNU's warning.
	OnAbs func()

	// OnSkip is called for a file whose header cannot be written (a Windows
	// special file, for instance); the archive continues without it.
	OnSkip func(name string, err error)
}

// excluded reports whether a pattern matches the path. As in GNU tar it may start
// at any element, "*" covers "/", and what lies below a match is out as well.
func excluded(name string, patterns []string) bool {
	// path.Match stops "*" at a slash only, so slashes become something else.
	flat := func(s string) string { return strings.ReplaceAll(filepath.ToSlash(s), "/", "\x01") }
	parts := strings.Split(strings.TrimSuffix(filepath.ToSlash(name), "/"), "/")
	for _, pattern := range patterns {
		for from := range parts {
			for to := from + 1; to <= len(parts); to++ {
				if ok, _ := path.Match(flat(pattern), flat(strings.Join(parts[from:to], "/"))); ok {
					return true
				}
			}
		}
	}
	return false
}

// selector picks the members the caller asked for.
type selector struct {
	opts    *Opts
	matched []bool
}

func newSelector(opts *Opts) *selector {
	return &selector{opts: opts, matched: make([]bool, len(opts.Members))}
}

func (s *selector) wants(stored string) bool {
	if excluded(stored, s.opts.Exclude) {
		return false
	}
	if len(s.opts.Members) == 0 {
		return true
	}
	// GNU drops the leading "/" from a member name, so a request for the absolute
	// path has to be matched without it.
	norm := func(n string) string { return strings.Trim(filepath.ToSlash(n), "/") }
	clean, found := norm(stored), false
	for i, n := range s.opts.Members {
		if n = norm(n); clean == n || strings.HasPrefix(clean, n+"/") {
			s.matched[i], found = true, true
		}
	}
	return found
}

// missing names the members that never turned up.
func (s *selector) missing() error {
	var errs []error
	for i, n := range s.opts.Members {
		if !s.matched[i] {
			errs = append(errs, fmt.Errorf("%s: Not found in archive", n))
		}
	}
	return errors.Join(errs...)
}

// stripPath removes n leading elements from a header name. It returns an empty
// string when nothing is left, and the caller skips that file.
func stripPath(name string, n int) string {
	parts := strings.Split(filepath.ToSlash(name), "/")
	if len(parts) <= n {
		return ""
	}
	return filepath.Join(parts[n:]...)
}

// passesFilters returns true if the given file passes all filters, false otherwise.
func passesFilters(hdr *tar.Header, filters []Filter) bool {
	for _, filter := range filters {
		if !filter(hdr) {
			return false
		}
	}
	return true
}

// applyToArchive applies function f to all files in the given archive
func applyToArchive(tarFile io.Reader, f func(tr *tar.Reader, hdr *tar.Header) error) error {
	tr := tar.NewReader(tarFile)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if err := f(tr, hdr); err != nil {
			return err
		}
	}
	// The checksum of a gzip stream sits behind the last tar block; whoever stops
	// before it never learns that the data was damaged.
	if _, err := io.Copy(io.Discard, tarFile); err != nil && err != gzip.ErrHeader {
		return err // ErrHeader is padding after the stream, which gzip ignores
	}
	return nil
}

// ExtractToStdout writes the regular files of an archive to w instead of to
// disk, which is what "tar -xO" does (acmesh-vc3).
func ExtractToStdout(r io.Reader, w io.Writer, opts *Opts) error {
	sel := newSelector(opts)
	err := applyToArchive(r, func(tr *tar.Reader, hdr *tar.Header) error {
		if !sel.wants(hdr.Name) || !passesFilters(hdr, opts.Filters) || hdr.Typeflag != tar.TypeReg {
			return nil
		}
		_, err := io.Copy(w, tr)
		return err
	})
	return errors.Join(err, sel.missing())
}

// ListArchive calls show for every member the options select.
func ListArchive(r io.Reader, opts *Opts, show func(*tar.Header) error) error {
	sel := newSelector(opts)
	err := applyToArchive(r, func(_ *tar.Reader, hdr *tar.Header) error {
		if !sel.wants(hdr.Name) {
			return nil
		}
		return show(hdr)
	})
	return errors.Join(err, sel.missing())
}

// ExtractDir extracts the selected contents of the tar file to the given
// directory. A member that cannot be written does not stop the others; all
// errors are returned together.
func ExtractDir(tarFile io.Reader, dir string, opts *Opts) error {
	if opts == nil {
		opts = &Opts{}
	}

	// Simulate a "cd" to another directory.
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(opts.ChangeDirectory, dir)
	}

	fi, err := os.Stat(dir)
	if os.IsNotExist(err) {
		if err := os.Mkdir(dir, os.ModePerm); err != nil {
			return fmt.Errorf("could not create directory %s: %w", dir, err)
		}
	} else if err != nil {
		return err
	} else if !fi.IsDir() {
		return fmt.Errorf("%s: Not a directory", dir)
	}

	var errs []error
	sel := newSelector(opts)
	x := &extractor{root: dir, links: map[string]func() error{}}
	err = applyToArchive(tarFile, func(tr *tar.Reader, hdr *tar.Header) error {
		if !sel.wants(hdr.Name) {
			return nil
		}
		original := hdr.Name
		if opts.StripComponents > 0 {
			hdr.Name = stripPath(hdr.Name, opts.StripComponents)
			if hdr.Typeflag == tar.TypeLink {
				hdr.Linkname = stripPath(hdr.Linkname, opts.StripComponents)
			}
			if hdr.Name == "" {
				return nil
			}
		}
		shown := *hdr
		shown.Name = original
		if !passesFilters(&shown, opts.Filters) {
			return nil
		}
		if err := x.extract(hdr, tr); err != nil {
			errs = append(errs, err)
		}
		return nil
	})
	errs = append(errs, err)
	errs = append(errs, x.finish()...)
	return errors.Join(append(errs, sel.missing())...)
}

// CreateTar creates a new tar file with all the contents of a directory.
func CreateTar(tarFile io.Writer, files []string, opts *Opts) error {
	if opts == nil {
		opts = &Opts{}
	}

	// A file that cannot be read does not stop the others, as in GNU tar.
	var errs []error
	tw := tar.NewWriter(tarFile)
	for _, bFile := range files {
		// Simulate a "cd" to another directory. There are 3 parts to
		// the file path:
		// a) The path passed to ChangeDirectory
		// b) The path passed in files
		// c) The path in the current walk
		// I prefixed corresponding a/b/c onto the variable name as an
		// aid. For example abFile is the filepath of a+b.
		abFile := filepath.Join(opts.ChangeDirectory, bFile)
		if filepath.IsAbs(bFile) {
			// "cd" does nothing if the file is absolute.
			abFile = bFile
		}

		walk := filepath.Walk
		if opts.NoRecursion {
			// This "walk" function does not recurse.
			walk = func(root string, walkFn filepath.WalkFunc) error {
				fi, err := os.Lstat(root)
				return walkFn(root, fi, err)
			}
		}

		err := walk(abFile, func(abcPath string, info os.FileInfo, err error) error {
			if err != nil {
				errs = append(errs, err)
				return nil
			}

			// The record should not contain the ChangeDirectory
			// path, so we need to derive bc from abc.
			bcPath, relErr := filepath.Rel(opts.ChangeDirectory, abcPath)
			if relErr != nil {
				// Rel cannot express a relative path to an absolute source (or
				// the other way round); the absolute name is the answer GNU
				// gives too, minus the leading slash.
				bcPath = abcPath
			}
			if filepath.IsAbs(bFile) {
				// "cd" does nothing if the file is absolute.
				bcPath = abcPath
			}
			if filepath.IsAbs(bcPath) || strings.HasPrefix(bcPath, "/") {
				// GNU drops the leading "/" and says so once. On Windows the
				// volume name ("C:") goes with it, because an archive entry
				// cannot carry a drive letter.
				if opts.OnAbs != nil {
					opts.OnAbs()
				}
				bcPath = strings.TrimLeft(filepath.ToSlash(bcPath), "/")
				if vol := filepath.VolumeName(bcPath); vol != "" {
					bcPath = strings.TrimLeft(strings.TrimPrefix(bcPath, vol), "/")
				}
			}

			// A member name cannot climb; GNU drops a leading "../" as well.
			if bcPath = filepath.ToSlash(bcPath); bcPath == ".." {
				bcPath = "."
			}
			for strings.HasPrefix(bcPath, "../") {
				bcPath = bcPath[len("../"):]
			}

			// GNU keeps the spelling of the argument: "tar -cf x.tar ." stores
			// "./a.txt", and "tar -cf x.tar dir" stores "dir/a.txt".
			if bFile == "." || strings.HasPrefix(filepath.ToSlash(bFile), "./") {
				if bcPath == "." {
					bcPath = "./"
				} else if !strings.HasPrefix(bcPath, "./") {
					bcPath = "./" + bcPath
				}
			}

			if excluded(bcPath, opts.Exclude) {
				if info.IsDir() && !opts.NoRecursion {
					return filepath.SkipDir
				}
				return nil
			}

			if opts.Self != nil && os.SameFile(opts.Self, info) {
				// The archive must not be packed into itself.
				if opts.OnSelf != nil {
					opts.OnSelf(bcPath)
				}
				return nil
			}

			var symlink string
			if info.Mode()&os.ModeSymlink == os.ModeSymlink {
				if symlink, err = os.Readlink(abcPath); err != nil {
					errs = append(errs, err)
					return nil
				}
			}
			hdr, err := tar.FileInfoHeader(info, symlink)
			if err != nil {
				// A socket has no place in an archive.
				if opts.OnSkip != nil {
					opts.OnSkip(bcPath, err)
				}
				return nil
			}
			// A tar archive stores "/" separators whatever the host does;
			// "d\a.txt" from a Windows build would be unreadable by GNU tar.
			hdr.Name = filepath.ToSlash(bcPath)
			if hdr.Typeflag == tar.TypeDir && !strings.HasSuffix(hdr.Name, "/") {
				// GNU stores a directory as "dir/", and "." as "./".
				hdr.Name += "/"
			}
			if !passesFilters(hdr, opts.Filters) {
				return nil
			}
			switch hdr.Typeflag {
			case tar.TypeLink, tar.TypeSymlink, tar.TypeChar, tar.TypeBlock, tar.TypeDir, tar.TypeFifo:
				if err := tw.WriteHeader(hdr); err != nil {
					if opts.OnSkip != nil && errors.Is(err, tar.ErrHeader) {
						opts.OnSkip(bcPath, err)
						return nil
					}
					return err
				}
			default:
				f, err := os.Open(abcPath)
				if err != nil {
					errs = append(errs, err)
					return nil
				}
				defer f.Close()

				var r io.Reader = f
				if hdr.Size == 0 {
					// Some files don't report their size correctly
					// (ex: procfs), so we use an intermediary
					// buffer to determine size.
					b := &bytes.Buffer{}
					if _, err := io.Copy(b, f); err != nil {
						return err
					}
					hdr.Size = int64(b.Len())
					r = b
				}

				if err := tw.WriteHeader(hdr); err != nil {
					return err
				}
				// The header is out, so exactly that many bytes have to follow, even
				// when somebody writes to the file meanwhile.
				src := &fileReader{r: io.LimitReader(r, hdr.Size)}
				n, err := io.Copy(tw, src)
				if err != nil && src.err == nil {
					return err // the archive cannot be written
				}
				if n < hdr.Size {
					errs = append(errs, cmp.Or(src.err, fmt.Errorf("%s: File shrank by %d bytes; padding with zeros", abcPath, hdr.Size-n)))
					if _, err := io.CopyN(tw, zeros{}, hdr.Size-n); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return errors.Join(append(errs, tw.Close())...)
}

// fileReader remembers a read error, to tell it from one of the archive.
type fileReader struct {
	r   io.Reader
	err error
}

func (f *fileReader) Read(p []byte) (int, error) {
	n, err := f.r.Read(p)
	if err != io.EOF {
		f.err = err
	}
	return n, err
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// extractor writes members below root. Symbolic links wait until the end, so that
// none can send a later member out of root; modes and times of directories wait,
// too, because a read-only directory could not be filled.
type extractor struct {
	root  string
	links map[string]func() error // by path; a later member of that name wins
	order []string                // of links
	dirs  []func() error
}

func (x *extractor) finish() []error {
	var errs []error
	for _, path := range x.order {
		if link := x.links[path]; link != nil {
			delete(x.links, path)
			if err := link(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	for i := len(x.dirs) - 1; i >= 0; i-- {
		if err := x.dirs[i](); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (x *extractor) later(path string, link func() error) {
	x.links[path] = link
	x.order = append(x.order, path)
}

// clearWay removes what has the name now: a link there must be replaced, not
// written through, and other names of a hard linked file keep their content.
func clearWay(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (x *extractor) extract(hdr *tar.Header, r io.Reader) error {
	fi := hdr.FileInfo()
	path, err := upath.SafeFilepathJoin(x.root, strings.TrimLeft(filepath.ToSlash(hdr.Name), "/"))
	if err != nil {
		return err
	}
	delete(x.links, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}

	switch hdr.Typeflag {
	case tar.TypeSymlink:
		x.later(path, func() error {
			if err := clearWay(path); err != nil {
				return err
			}
			return os.Symlink(hdr.Linkname, path)
		})
		return nil

	case tar.TypeLink:
		source, err := upath.SafeFilepathJoin(x.root, strings.TrimLeft(filepath.ToSlash(hdr.Linkname), "/"))
		if err != nil {
			return err
		}
		link := func() error {
			if source == path {
				return nil
			}
			if _, err := os.Lstat(source); err != nil {
				return err
			}
			if err := clearWay(path); err != nil {
				return err
			}
			return os.Link(source, path)
		}
		if x.links[source] != nil {
			x.later(path, link)
			return nil
		}
		return link()

	case tar.TypeDir:
		// The archive's mode comes at the end.
		if err := os.MkdirAll(path, 0o777); err != nil {
			return err
		}
		if err := os.Chmod(path, fi.Mode().Perm()|0o700); err != nil {
			return err
		}
		x.dirs = append(x.dirs, func() error {
			_ = os.Chtimes(path, hdr.ModTime, hdr.ModTime)
			return os.Chmod(path, fi.Mode().Perm())
		})
		return nil

	case tar.TypeReg, tar.TypeGNUSparse:
		if err := clearWay(path); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, r); err != nil {
			f.Close()
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := f.Close(); err != nil {
			return err
		}

	default:
		return fmt.Errorf("%s: devices and pipes are not supported", hdr.Name)
	}

	if err := os.Chmod(path, fi.Mode()&os.ModePerm); err != nil {
		return fmt.Errorf("error setting mode %#o on %q: %w",
			fi.Mode()&os.ModePerm, path, err)
	}
	_ = os.Chtimes(path, hdr.ModTime, hdr.ModTime)
	// TODO: also set ownership, etc...
	return nil
}

// Filter is applied to each file while creating or extracting a tar archive.
// The filter can modify the tar.Header struct. If the filter returns false,
// the file is omitted.
type Filter func(hdr *tar.Header) bool

// VerboseFilter prints the name of every file.
// VerboseFilterTo prints each name to w while the archive is written or read.
func VerboseFilterTo(w io.Writer) Filter {
	return func(hdr *tar.Header) bool {
		fmt.Fprintln(w, hdr.Name)
		return true
	}
}

func VerboseFilter(hdr *tar.Header) bool {
	fmt.Println(hdr.Name)
	return true
}

// VerboseLogFilter logs the name of every file.
func VerboseLogFilter(hdr *tar.Header) bool {
	log.Println(hdr.Name)
	return true
}

// SafeFilter filters out all files which are not regular and not directories.
// It also sets appropriate permissions.
func SafeFilter(hdr *tar.Header) bool {
	if hdr.Typeflag == tar.TypeDir {
		hdr.Mode = 0o770
		return true
	}
	if hdr.Typeflag == tar.TypeReg {
		hdr.Mode = 0o660
		return true
	}
	return false
}
