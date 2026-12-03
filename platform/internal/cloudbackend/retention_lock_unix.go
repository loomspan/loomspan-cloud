//go:build unix

package cloudbackend

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func openRetentionLockFile(root *os.Root) (*os.File, error) {
	return root.OpenFile(retentionLockName, os.O_CREATE|os.O_RDWR|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0600)
}

func tryRetentionLock(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
