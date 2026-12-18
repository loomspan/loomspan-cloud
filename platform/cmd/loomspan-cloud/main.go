package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudbackend"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/webassets"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--network-probe" {
		result := networkProbe(os.Args[2:])
		if os.WriteFile("/dev/termination-log", []byte(result), 0600) != nil || len(os.Args) != 10 || result != os.Args[2] {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--run-retention-pass" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := runScheduledRetention(ctx, time.Now, time.Sleep, cloudbackend.RunRetentionPass)
		stop()
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("Retention pass stopped", "error", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(release.ProductVersion())
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--verify-assets" {
		if err := printVerifiedAssetVersions(os.Stdout, webassets.Embedded, release.ProductVersion(), release.FrameworkCompatibilityVersion()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--print-invoke-budgets" {
		if err := printInvokeBudgets(os.Stdout, cloudconfig.DefaultPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--check-restored-variable-key" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := cloudbackend.CheckRestoredVariableKey(ctx, cloudconfig.DefaultPath)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && (os.Args[1] == "--initialize-history" || os.Args[1] == "--check-history") {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		operation := cloudbackend.CheckApplicationHistory
		if os.Args[1] == "--initialize-history" {
			operation = cloudbackend.InitializeApplicationHistory
		}
		err := operation(ctx, cloudconfig.ApplicationHistoryPath)
		cancel()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	deps, err := startupArguments(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	deps.PublicOrigin = os.Getenv("LOOMSPAN_PUBLIC_ORIGIN")
	deps.RetentionListenAddress = os.Getenv(cloudbackend.RetentionListenAddressEnv)
	deps.SavedAnalysisWorkspace = os.Getenv("LOOMSPAN_SAVED_ANALYSIS_WORKSPACE")
	if !strings.HasPrefix(deps.PublicOrigin, "https://") {
		fmt.Fprintln(os.Stderr, "Set LOOMSPAN_PUBLIC_ORIGIN to the installation's HTTPS public origin.")
		os.Exit(2)
	}
	files, err := verifiedAssets(webassets.Embedded, release.ProductVersion(), release.FrameworkCompatibilityVersion())
	if err != nil {
		slog.Error("Full Cloud browser assets failed verification", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cloudbackend.NewInCluster(files), cloudbackend.DefaultListenAddress, cloudconfig.DefaultPath, deps); err != nil {
		slog.Error("Full Cloud server stopped", "error", err)
		os.Exit(1)
	}
}

func verifiedAssets(embedded func() (fs.FS, error), productVersion, frameworkVersion string) (fs.FS, error) {
	if err := release.ValidateFrameworkCompatibilityVersion(frameworkVersion); err != nil {
		return nil, fmt.Errorf("Full Cloud Framework compatibility version: %w", err)
	}
	files, err := embedded()
	if err != nil {
		return nil, err
	}
	if _, err := webassets.Verify(files, productVersion); err != nil {
		return nil, err
	}
	return files, nil
}

func printVerifiedAssetVersions(out io.Writer, embedded func() (fs.FS, error), productVersion, frameworkVersion string) error {
	if _, err := verifiedAssets(embedded, productVersion, frameworkVersion); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		ProductVersion         string `json:"productVersion"`
		FrameworkCompatibility string `json:"frameworkCompatibilityVersion"`
	}{productVersion, frameworkVersion})
}

func startupArguments(args []string) (cloudbackend.StartupDependencies, error) {
	if len(args) == 0 {
		return cloudbackend.StartupDependencies{}, nil
	}
	if len(args) != 3 || args[0] != "--expect-mission-timeout" {
		return cloudbackend.StartupDependencies{}, fmt.Errorf("usage: loomspan-cloud [--version | --verify-assets | --print-invoke-budgets | --initialize-history | --check-history | --check-restored-variable-key | --run-retention-pass | --expect-mission-timeout DEFAULT MAXIMUM]")
	}
	defaultTimeout, defaultErr := time.ParseDuration(args[1])
	maximum, maximumErr := time.ParseDuration(args[2])
	policy := cloudconfig.MissionTimeoutPolicy{Default: defaultTimeout, Maximum: maximum}
	if defaultErr != nil || maximumErr != nil || policy.Validate() != nil {
		return cloudbackend.StartupDependencies{}, fmt.Errorf("expected a valid installed default and maximum mission timeout")
	}
	return cloudbackend.StartupDependencies{ExpectedMissionTimeout: &policy}, nil
}

func runScheduledRetention(ctx context.Context, now func() time.Time, wait func(time.Duration),
	pass func(context.Context, *slog.Logger) (bool, error),
) error {
	admitted, err := pass(ctx, slog.Default())
	if admitted {
		finish := now()
		tick := finish.UTC().Truncate(5 * time.Minute)
		// The Job may span a tick even if its pod starts after it.
		// Keep it active until the CronJob can no longer backfill that tick.
		if finish.Sub(tick) <= 10*time.Second {
			wait(tick.Add(15 * time.Second).Sub(finish))
		}
	}
	return err
}

func printInvokeBudgets(out io.Writer, path string) error {
	policy, err := cloudconfig.ReadMissionTimeoutPolicy(path)
	if err != nil {
		return err
	}
	canonical := func(duration time.Duration) string {
		if duration%time.Second == 0 {
			return strconv.FormatInt(int64(duration/time.Second), 10) + "s"
		}
		return strconv.FormatInt(duration.Nanoseconds(), 10) + "ns"
	}
	return json.NewEncoder(out).Encode(struct {
		Default           string `json:"default"`
		Maximum           string `json:"maximum"`
		Engine            string `json:"engine"`
		Public            string `json:"public"`
		PublicNanoseconds string `json:"publicNanoseconds"`
	}{
		Default: canonical(policy.Default), Maximum: canonical(policy.Maximum),
		Engine: canonical(policy.EngineInvokeBudget()), Public: canonical(policy.PublicInvokeBudget()),
		PublicNanoseconds: strconv.FormatInt(policy.PublicInvokeBudget().Nanoseconds(), 10),
	})
}

func run(ctx context.Context, backend *cloudbackend.Backend, address, configPath string, deps cloudbackend.StartupDependencies) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("open Full Cloud listener: %w", err)
	}
	return backend.Serve(ctx, listener, configPath, slog.Default(), deps)
}
