//go:build !linux

package credentialprompt

import (
	"context"

	"golang.org/x/term"
)

func readPasswordContext(_ context.Context, fd int) ([]byte, error) {
	return term.ReadPassword(fd)
}
