//go:build unix && !darwin

package cloudbackend

import "os"

func openRetainedFile(root *os.Root, _, name string) (*os.File, error) {
	return openRetainedUnixFile(root, name)
}
