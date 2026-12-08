//go:build unix

package cloudbackend

import (
	"os"
	"syscall"
)

func openRetainedUnixFile(root *os.Root, name string) (*os.File, error) {
	// A regular candidate can be replaced by a FIFO between Lstat and open.
	return root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}
