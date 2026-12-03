//go:build !unix && !windows

package cloudbackend

import (
	"errors"
	"os"
)

func openRetentionLockFile(*os.Root) (*os.File, error) {
	return nil, errors.New("retention pass locking is unavailable on this platform")
}

func tryRetentionLock(*os.File) (bool, error) {
	return false, errors.New("retention pass locking is unavailable on this platform")
}
