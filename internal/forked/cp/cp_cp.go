// Copyright 2018 the u-root Authors. All rights reserved
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package cp implements routines to copy files.
//
// CopyTree in particular copies entire trees of files.
//
// Only directories, symlinks, and regular files are currently supported.
//
// Forked from u-root 869f00f6b224ce02b1db51806159d6cd9c246f76, pkg/cp/cp.go.
// Local changes are listed below this note; the rest of this file is the
// upstream source and keeps its copyright.
package cp

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrSkip can be returned by PreCallback to skip a file.
var ErrSkip = errors.New("skip")

// Local change against upstream: Options.Preserve keeps the mode and the
// modification time of the source, which is what "cp -p" and "cp -a" promise.
// CopyTree is written anew: filepath.Walk followed a new directory inside its own
// source without end, stopped at the first error and left links as empty
// directories.
//
// Options are configuration options for how copying files should behave.
type Options struct {
	// If NoFollowSymlinks is set, Copy copies the symlink itself rather
	// than following the symlink and copying the file it points to.
	NoFollowSymlinks bool

	// If Preserve is set, the mode and the modification time are copied along.
	Preserve bool

	// If Force is set, a destination that cannot be opened is removed first.
	Force bool

	// PreCallback is called on each file to be copied before it is copied
	// if specified.
	//
	// If PreCallback returns ErrSkip, the file is skipped and Copy returns
	// nil.
	//
	// If PreCallback returns another non-nil error, the file is not copied
	// and Copy returns the error.
	PreCallback func(src, dst string, srcfi os.FileInfo) error

	// PostCallback is called on each file after it is copied if specified.
	PostCallback func(src, dst string)
}

// Default are the default options. Default follows symlinks.
var Default = Options{}

// NoFollowSymlinks is the default options with following symlinks turned off.
var NoFollowSymlinks = Options{
	NoFollowSymlinks: true,
}

func (o Options) stat(path string) (os.FileInfo, error) {
	if o.NoFollowSymlinks {
		return os.Lstat(path)
	}
	return os.Stat(path)
}

// Copy copies a file at src to dst.
func (o Options) Copy(src, dst string) error {
	srcInfo, err := o.stat(src)
	if err != nil {
		return err
	}

	if o.PreCallback != nil {
		if err := o.PreCallback(src, dst, srcInfo); err == ErrSkip {
			return nil
		} else if err != nil {
			return err
		}
	}
	if err := o.copyFile(src, dst, srcInfo); err != nil {
		return err
	}
	if !srcInfo.IsDir() {
		if err := o.finish(dst, srcInfo); err != nil {
			return err
		}
	}
	if o.PostCallback != nil {
		o.PostCallback(src, dst)
	}
	return nil
}

// finish gives dst what Preserve promises. A directory gets it, and its final
// mode, only after its contents: writing into it changes its time and needs
// write access.
func (o Options) finish(dst string, srcInfo os.FileInfo) error {
	if !o.Preserve {
		return nil
	}
	copyOwner(dst, srcInfo)
	if srcInfo.Mode()&os.ModeSymlink != 0 {
		// Chmod and Chtimes would follow the link and change its target.
		return nil
	}
	const special = os.ModeSetuid | os.ModeSetgid | os.ModeSticky
	mode := srcInfo.Mode() & (os.ModePerm | special)
	if !sameOwner(dst, srcInfo) {
		// The file belongs to somebody else now; setuid would hand out the
		// wrong identity.
		mode &^= os.ModeSetuid | os.ModeSetgid
	}
	if err := os.Chmod(dst, mode); err != nil {
		return err
	}
	return os.Chtimes(dst, srcInfo.ModTime(), srcInfo.ModTime())
}

// CopyTree recursively copies all files in the src tree to dst. A file that
// fails is part of the returned error, the rest is still copied.
func (o Options) CopyTree(src, dst string) error {
	srcInfo, err := o.stat(src)
	if err != nil {
		return err
	}
	if !srcInfo.IsDir() {
		return o.Copy(src, dst)
	}
	if inside(srcInfo, dst) {
		return fmt.Errorf("cannot copy a directory, '%s', into itself, '%s'", src, dst)
	}
	_, statErr := os.Stat(dst)
	if err := o.Copy(src, dst); err != nil {
		return err
	}
	if fi, err := os.Stat(dst); err != nil || !fi.IsDir() {
		// The callback skipped the directory.
		return err
	}
	entries, err := os.ReadDir(src)
	errs := []error{err}
	for _, e := range entries {
		errs = append(errs, o.CopyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())))
	}
	if os.IsNotExist(statErr) {
		// Undo the write access copyFile added.
		errs = append(errs, restoreMode(dst, srcInfo))
	}
	errs = append(errs, o.finish(dst, srcInfo))
	return errors.Join(errs...)
}

// restoreMode takes the write access away again that a read-only directory got
// while it was filled. The umask has already been applied to the other bits.
func restoreMode(dst string, srcInfo os.FileInfo) error {
	want := srcInfo.Mode().Perm()
	if want&0o700 == 0o700 {
		return nil
	}
	fi, err := os.Stat(dst)
	if err != nil {
		return err
	}
	return os.Chmod(dst, fi.Mode()&^(0o700&^want))
}

// inside reports whether path lies in the directory dir or is it.
func inside(dir os.FileInfo, path string) bool {
	path, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for {
		if fi, err := os.Stat(path); err == nil {
			// From the first part that exists on, the real parents count.
			if path, err = filepath.EvalSymlinks(path); err != nil {
				return false
			}
			if os.SameFile(fi, dir) {
				return true
			}
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

// Copy src file to dst file using Default's config.
func Copy(src, dst string) error {
	return Default.Copy(src, dst)
}

// CopyTree recursively copies all files in the src tree to dst using Default's
// config.
func CopyTree(src, dst string) error {
	return Default.CopyTree(src, dst)
}

func (o Options) copyFile(src, dst string, srcInfo os.FileInfo) error {
	m := srcInfo.Mode()
	switch {
	case m.IsDir():
		return os.MkdirAll(dst, srcInfo.Mode().Perm()|0o700)

	case m.IsRegular(), !o.NoFollowSymlinks:
		// Without -r a device or a pipe is read, as in "cp /dev/stdin f".
		return o.copyRegularFile(src, dst, srcInfo)

	case m&os.ModeSymlink == os.ModeSymlink:
		// Yeah, this may not make any sense logically. But this is how
		// cp does it.
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if fi, err := os.Lstat(dst); err == nil && !fi.IsDir() {
			if err := os.Remove(dst); err != nil {
				return err
			}
		}
		return os.Symlink(target, dst)

	default:
		return &os.PathError{
			Op:   "copy",
			Path: src,
			Err:  fmt.Errorf("unsupported file mode %s", m),
		}
	}
}

func (o Options) copyRegularFile(src, dst string, srcfi os.FileInfo) error {
	srcf, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcf.Close()

	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	dstf, err := os.OpenFile(dst, flags, srcfi.Mode().Perm())
	if err != nil && o.Force {
		// -f: a file that cannot be opened is replaced.
		if fi, serr := os.Lstat(dst); serr == nil && !fi.IsDir() && os.Remove(dst) == nil {
			dstf, err = os.OpenFile(dst, flags, srcfi.Mode().Perm())
		}
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(dstf, srcf)
	// A full disk may show up only here.
	return errors.Join(err, dstf.Close())
}
