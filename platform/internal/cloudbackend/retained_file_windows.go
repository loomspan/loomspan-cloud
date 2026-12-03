package cloudbackend

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func openRetainedFile(root *os.Root, namespace, name string) (*os.File, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	// An exact hint must accept the same spelling as directory enumeration.
	// Windows opens can otherwise accept a differently cased path.
	var initial [512]uint16
	path := initial[:]
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(file.Fd()), &path[0], uint32(len(path)), 0)
	if err == nil && n >= uint32(len(path)) {
		path = make([]uint16, n)
		n, err = windows.GetFinalPathNameByHandle(windows.Handle(file.Fd()), &path[0], uint32(len(path)), 0)
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	if n >= uint32(len(path)) {
		file.Close()
		return nil, errRetainedChanged
	}
	actual := windows.UTF16ToString(path[:n])
	if filepath.Base(actual) != name || (namespace != "" && filepath.Base(filepath.Dir(actual)) != namespace) {
		file.Close()
		return nil, errRetainedNonCanonical
	}
	return file, nil
}
