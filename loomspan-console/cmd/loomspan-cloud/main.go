package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudbackend"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/release"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(release.ProductVersion())
		return
	}
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: loomspan-cloud [--version]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run(ctx)
}

func run(ctx context.Context) {
	backend := cloudbackend.New()
	// Deployable startup will serve backend.Handler after readiness checks.
	<-ctx.Done()
	runtime.KeepAlive(backend)
}
