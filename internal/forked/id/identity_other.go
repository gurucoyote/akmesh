//go:build !windows

package id

// platformIdentity is empty outside Windows: there the process already carries
// a real uid and gid, and syscall answers it.
func platformIdentity() (uid int, gid int, user string, group string, ok bool) {
	return 0, 0, "", "", false
}
