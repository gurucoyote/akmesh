//go:build unix

package userdb

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// chownLike gives f the owner and group of the file st describes.
func chownLike(f *os.File, st os.FileInfo) error {
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return f.Chown(int(sys.Uid), int(sys.Gid))
}

// Lock takes the lock every account tool of the system uses (lckpwdf:
// .pwd.lock beside the account file), so two package scripts that add users at the
// same moment do not hand out one id twice or lose each other's line. It waits
// 15 seconds, as lckpwdf does; the returned function releases it.
func Lock(file string) (func(), error) {
	path := filepath.Join(filepath.Dir(file), ".pwd.lock")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	lk := syscall.Flock_t{Type: syscall.F_WRLCK}
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		err = syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &lk)
		if err == nil {
			return func() { f.Close() }, nil
		}
		if !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EACCES) || time.Now().After(deadline) {
			f.Close()
			return nil, &os.PathError{Op: "lock", Path: path, Err: err}
		}
	}
}
