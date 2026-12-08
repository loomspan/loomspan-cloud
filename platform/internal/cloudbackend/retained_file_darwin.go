package cloudbackend

import (
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/unix"
)

func openRetainedFile(root *os.Root, namespace, name string) (*os.File, error) {
	file, err := openRetainedUnixFile(root, name)
	if err != nil {
		return nil, err
	}
	// F_GETPATH reports the spelling of the opened entry on case-insensitive APFS.
	var path [unix.PathMax]byte
	_, _, errno := unix.Syscall(unix.SYS_FCNTL, file.Fd(), unix.F_GETPATH, uintptr(unsafe.Pointer(&path[0])))
	if errno != 0 {
		file.Close()
		return nil, errno
	}
	actual := unix.ByteSliceToString(path[:])
	if filepath.Base(actual) != name || (namespace != "" && filepath.Base(filepath.Dir(actual)) != namespace) {
		file.Close()
		return nil, errRetainedNonCanonical
	}
	return file, nil
}
