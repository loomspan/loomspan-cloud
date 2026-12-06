package credentialprompt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestVolumePassphraseInterrupt(t *testing.T) {
	const childPrompt = "LOOMSPAN_TEST_CHILD_VOLUME_PASSPHRASE"
	if os.Getenv(childPrompt) == "1" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		value, err := ReadInterruptible(ctx, os.Stdin, os.Stderr, "Saved Longhorn volume passphrase", "Longhorn volume passphrase")
		clear(value)
		if !errors.Is(err, context.Canceled) {
			t.Fatal("expected interruption of the volume passphrase prompt")
		}
		return
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) { verifyPassphraseInterrupt(t, childPrompt, sig) })
	}
}

func verifyPassphraseInterrupt(t *testing.T, childPrompt string, sig syscall.Signal) {
	t.Helper()
	master, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Skipf("local pseudoterminal unavailable: %v", err)
	}
	defer unix.Close(master)
	if err := unix.IoctlSetPointerInt(master, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(master, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer slave.Close()
	fd := int(slave.Fd())
	before, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestVolumePassphraseInterrupt$")
	cmd.Env = append(os.Environ(), childPrompt+"=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	for {
		mode, err := unix.IoctlGetTermios(fd, unix.TCGETS)
		if err != nil {
			t.Fatal(err)
		}
		if mode.Lflag&unix.ECHO == 0 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("volume passphrase prompt did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := unix.Write(master, []byte("partial input")); err != nil {
		t.Fatal(err)
	}
	if sig == syscall.SIGINT {
		if _, err := unix.Write(master, []byte{before.Cc[unix.VINTR]}); err != nil {
			t.Fatal(err)
		}
	} else if err := cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("interrupt did not exit the prompt without another line: %v", err)
	}
	after, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil || *after != *before {
		t.Fatal("interrupt did not restore the original terminal settings")
	}
	if _, err := unix.Write(master, []byte("next line\n")); err != nil {
		t.Fatal(err)
	}
	if ready, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 1000); err != nil || ready != 1 {
		t.Fatal("terminal was not ready after interrupt")
	}
	var line [128]byte
	n, err := unix.Read(fd, line[:])
	if err != nil || string(line[:n]) != "next line\n" {
		t.Fatal("interrupt left passphrase input in the terminal")
	}
}
