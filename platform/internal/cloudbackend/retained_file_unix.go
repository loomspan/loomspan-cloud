//go:build unix

package cloudbackend

import (
	"os"
	"syscall"
)

func openRetainedFile(root *os.Root, _, name string) (*os.File, error) {
	// A regular candidate can be replaced by a FIFO between Lstat and open.
	return root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}
