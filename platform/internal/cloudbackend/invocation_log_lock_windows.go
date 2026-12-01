//go:build windows

package cloudbackend

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Lock one byte at offset 1<<62. Windows enforces byte-range locks on reads,
// so use a position far beyond the log contents.
const invocationLockOffsetHigh = 1 << 30

func tryInvocationLogLock(file *os.File) (bool, error) {
	region := windows.Overlapped{OffsetHigh: invocationLockOffsetHigh}
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &region)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}

func releaseInvocationLogLock(file *os.File) error {
	region := windows.Overlapped{OffsetHigh: invocationLockOffsetHigh}
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &region)
}
