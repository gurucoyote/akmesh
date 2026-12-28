// Local addition, no upstream source: touch -h sets the times of a symlink itself.

package touch

import "golang.org/x/sys/unix"

func (c *cmd) touchLink(path string) error {
	when := unix.NsecToTimespec(c.time.UnixNano())
	times := []unix.Timespec{when, when}
	if !c.access {
		times[0].Nsec = unix.UTIME_OMIT
	}
	if !c.modification {
		times[1].Nsec = unix.UTIME_OMIT
	}
	return unix.UtimesNanoAt(unix.AT_FDCWD, path, times, unix.AT_SYMLINK_NOFOLLOW)
}
