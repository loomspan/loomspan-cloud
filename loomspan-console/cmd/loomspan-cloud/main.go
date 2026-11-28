package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudbackend"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudconfig"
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
	if err := run(ctx, cloudbackend.DefaultListenAddress, cloudconfig.DefaultPath, cloudbackend.StartupDependencies{}); err != nil {
		slog.Error("Full Cloud server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, address, configPath string, deps cloudbackend.StartupDependencies) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("open Full Cloud listener: %w", err)
	}
	return serve(ctx, listener, configPath, deps)
}

func serve(ctx context.Context, listener net.Listener, configPath string, deps cloudbackend.StartupDependencies) error {
	return cloudbackend.New().Serve(ctx, listener, configPath, slog.Default(), deps)
}
