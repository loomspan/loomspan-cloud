//go:build !unix && !windows

package cloudbackend

import "os"

func openRetainedFile(root *os.Root, _, name string) (*os.File, error) {
	return root.Open(name)
}
