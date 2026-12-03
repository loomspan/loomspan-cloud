package traceanalysis

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func fileIdentity(file *os.File, _ os.FileInfo) (string, error) {
	var info windows.ByHandleFileInformation
	conn, err := file.SyscallConn()
	if err != nil {
		return "", err
	}
	var queryErr error
	if err := conn.Control(func(handle uintptr) {
		queryErr = windows.GetFileInformationByHandle(windows.Handle(handle), &info)
	}); err != nil {
		return "", err
	}
	if queryErr != nil {
		return "", queryErr
	}
	return fmt.Sprintf("%d:%d:%d", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}
