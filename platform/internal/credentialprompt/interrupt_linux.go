package credentialprompt

import (
	"bytes"
	"context"
	"errors"
	"io"

	"golang.org/x/sys/unix"
)

func readPasswordContext(ctx context.Context, fd int) ([]byte, error) {
	original, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err != nil {
		return nil, err
	}
	// Keep canonical editing and signals while hiding the entered line.
	hidden := *original
	hidden.Lflag &^= unix.ECHO | unix.ECHONL
	hidden.Lflag |= unix.ICANON | unix.ISIG
	hidden.Iflag |= unix.ICRNL
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &hidden); err != nil {
		return nil, err
	}
	defer func() {
		request := uint(unix.TCSETS)
		if ctx.Err() != nil {
			// A partially entered passphrase must not reach the shell on exit.
			request = unix.TCSETSF
		}
		_ = unix.IoctlSetTermios(fd, request, original)
	}()
	if _, err := unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags|unix.O_NONBLOCK); err != nil {
		return nil, err
	}
	defer unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags)

	ready := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	var line [4096]byte // Linux's canonical terminal line limit includes the newline.
	defer clear(line[:])
	for ctx.Err() == nil {
		count, err := unix.Poll(ready, 100)
		if errors.Is(err, unix.EINTR) || (err == nil && count == 0) {
			continue
		}
		if err != nil {
			return nil, err
		}
		n, err := unix.Read(fd, line[:])
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.EOF
		}
		return bytes.Clone(bytes.TrimSuffix(line[:n], []byte{'\n'})), nil
	}
	return nil, ctx.Err()
}
