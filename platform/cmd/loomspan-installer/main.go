package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/loomspan/loomspan-cloud/platform/deploy/k3s"
)

var defaultBackendImage, defaultEngineImage string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	images := k3s.DeploymentImages{Backend: defaultBackendImage, Engine: defaultEngineImage}
	code := k3s.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, images)
	stop()
	os.Exit(code)
}
