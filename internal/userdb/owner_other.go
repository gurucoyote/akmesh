//go:build !unix

package userdb

import "os"

// Windows and wasm have no owner to keep and no account tools to wait for.
func chownLike(f *os.File, st os.FileInfo) error { return nil }

// Lock has nothing to do there.
func Lock(file string) (func(), error) { return func() {}, nil }
