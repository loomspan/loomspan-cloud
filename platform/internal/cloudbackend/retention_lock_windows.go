package cloudbackend

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func openRetentionLockFile(root *os.Root) (*os.File, error) {
	return root.OpenFile(retentionLockName, os.O_CREATE|os.O_RDWR, 0600)
}

func tryRetentionLock(file *os.File) (bool, error) {
	var overlapped windows.Overlapped
	err := windows.LockFileEx(windows.Handle(file.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &overlapped)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}
