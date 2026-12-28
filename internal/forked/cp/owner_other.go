//go:build !windows

// Local addition, no upstream source: the owner part of cp -p on unix.

package cp

import (
	"os"
	"syscall"
)

// copyOwner hands dst to the owner of the source. Only root can do that fully;
// for everybody else cp -p keeps what it can and says nothing, as GNU does.
func copyOwner(dst string, src os.FileInfo) {
	if st, ok := src.Sys().(*syscall.Stat_t); ok && os.Lchown(dst, int(st.Uid), int(st.Gid)) != nil {
		os.Lchown(dst, -1, int(st.Gid))
	}
}

func sameOwner(dst string, src os.FileInfo) bool {
	fi, err := os.Stat(dst)
	if err != nil {
		return false
	}
	a, okA := fi.Sys().(*syscall.Stat_t)
	b, okB := src.Sys().(*syscall.Stat_t)
	return okA && okB && a.Uid == b.Uid && a.Gid == b.Gid
}
