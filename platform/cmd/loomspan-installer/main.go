package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/loomspan/loomspan-cloud/platform/deploy/k3s"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := k3s.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
