//go:build windows

// Local addition, no upstream source: Windows has no owner to copy for cp -p.

package cp

import "os"

func copyOwner(string, os.FileInfo) {}

func sameOwner(string, os.FileInfo) bool { return true }
