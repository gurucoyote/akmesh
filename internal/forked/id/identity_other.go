//go:build !windows

// Local addition, no upstream source: the Windows identity comes from the
// process token, which u-root's id never looked at (acmesh-1779).

package id

// platformIdentity is empty outside Windows: there the process already carries
// a real uid and gid, and syscall answers it.
func platformIdentity() (uid int, gid int, user string, group string, ok bool) {
	return 0, 0, "", "", false
}
