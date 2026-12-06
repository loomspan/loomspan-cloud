package credentialprompt

import (
	"context"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

type terminal interface {
	Fd() uintptr
	Write([]byte) (int, error)
}

type functions struct {
	isTerminal   func(int) bool
	readPassword func(int) ([]byte, error)
}

func Read(input *os.File, output *os.File, label, promptName string) ([]byte, error) {
	if input == nil || output == nil {
		return nil, fmt.Errorf("interactive %s prompt is unavailable", promptName)
	}
	return read(input, output, label, promptName, functions{isTerminal: term.IsTerminal, readPassword: term.ReadPassword})
}

// ReadInterruptible lets the Linux installer cancel a blocking terminal read.
func ReadInterruptible(ctx context.Context, input, output *os.File, label, promptName string) ([]byte, error) {
	if input == nil || output == nil {
		return nil, fmt.Errorf("interactive %s prompt is unavailable", promptName)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%s prompt interrupted: %w", promptName, err)
	}
	value, err := read(input, output, label, promptName, functions{
		isTerminal: term.IsTerminal,
		readPassword: func(fd int) ([]byte, error) {
			return readPasswordContext(ctx, fd)
		},
	})
	if canceled := ctx.Err(); canceled != nil {
		clear(value)
		return nil, fmt.Errorf("%s prompt interrupted: %w", promptName, canceled)
	}
	return value, err
}

func read(input terminal, output terminal, label, promptName string, calls functions) ([]byte, error) {
	if input == nil || output == nil || calls.isTerminal == nil || calls.readPassword == nil {
		return nil, fmt.Errorf("interactive %s prompt is unavailable", promptName)
	}
	if !calls.isTerminal(int(input.Fd())) || !calls.isTerminal(int(output.Fd())) {
		return nil, fmt.Errorf("%s prompt requires an interactive terminal", promptName)
	}
	if _, err := output.Write([]byte(label + ": ")); err != nil {
		return nil, fmt.Errorf("%s prompt could not be displayed", promptName)
	}
	value, err := calls.readPassword(int(input.Fd()))
	_, newlineErr := output.Write([]byte("\n"))
	if err != nil {
		clear(value)
		return nil, fmt.Errorf("%s could not be read", strings.ToLower(label))
	}
	if newlineErr != nil {
		clear(value)
		return nil, fmt.Errorf("%s prompt could not be completed", promptName)
	}
	return value, nil
}
