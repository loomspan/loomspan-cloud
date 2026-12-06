package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "loomspan-console build:", err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if len(arguments) > 0 && arguments[0] == "cloud-version" {
		paths, err := resolveProjectPaths()
		if err != nil {
			return err
		}
		version, err := cloudVersionQuery(paths.cloudVersion, arguments[1:])
		if err != nil {
			return err
		}
		fmt.Println(version)
		return nil
	}
	if len(arguments) > 0 && arguments[0] == "framework-inputs" {
		return runFrameworkInputs(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == "workload-images" {
		return runWorkloadImages(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == "installer-bundles" {
		return runInstallerBundles(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == "release-candidate" {
		return runReleaseCandidate(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == "publish-cloud" {
		return runPublishCloud(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == "agent-eval" {
		return runAgentEval(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == "mcp-conformance" {
		if len(arguments) != 1 {
			return fmt.Errorf("mcp-conformance accepts no arguments")
		}
		paths, err := resolveProjectPaths()
		if err != nil {
			return err
		}
		return runMCPConformance(paths)
	}
	if len(arguments) == 0 || (arguments[0] != string(modeVerify) && arguments[0] != string(modeBuild) && arguments[0] != string(modePackage) && arguments[0] != string(modeSmoke) && arguments[0] != string(modeBuildCloud)) {
		return fmt.Errorf("usage: go run ./internal/buildtool <verify|build|build-cloud|package|smoke|cloud-version|framework-inputs|mcp-conformance|agent-eval|workload-images|installer-bundles|release-candidate|publish-cloud> [options]")
	}
	mode := buildMode(arguments[0])
	flags := flag.NewFlagSet("buildtool", flag.ContinueOnError)
	expected := flags.String("expected-version", "", "require Cloud VERSION to equal this value")
	archive := flags.String("archive", "", "release archive to verify in smoke mode")
	var linuxImages bool
	if mode == modeBuildCloud {
		flags.BoolVar(&linuxImages, "linux-images", false, "build Linux amd64 and arm64 binaries")
	}
	if err := flags.Parse(arguments[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if mode != modeSmoke && *archive != "" {
		return fmt.Errorf("--archive is valid only in smoke mode")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		return err
	}
	version, err := readCloudVersion(paths.cloudVersion)
	if err != nil {
		return err
	}
	if *expected != "" && *expected != version {
		return fmt.Errorf("expected version %q does not match Cloud VERSION %q", *expected, version)
	}
	if (mode == modePackage || mode == modeSmoke) && *expected == "" {
		return fmt.Errorf("%s requires --expected-version", mode)
	}
	frameworkVersion, err := verifiedFrameworkVersion(paths)
	if err != nil {
		return err
	}
	if mode == modeSmoke {
		if *archive == "" {
			return fmt.Errorf("smoke requires --archive")
		}
		return smokeReleaseArchive(*archive, version, frameworkVersion)
	}
	fmt.Printf("loomspan Console %s: %s (Framework compatibility %s)\n", mode, version, frameworkVersion)
	context := pipelineContext{paths: paths, productVersion: version, frameworkCompatibilityVersion: frameworkVersion, linuxImages: linuxImages}
	if err := runPipeline(mode, context, pipelineDependencies{run: realRunner{}.run}); err != nil {
		return err
	}
	if mode == modePackage {
		result, err := packageCurrentTarget(context)
		if err != nil {
			return err
		}
		fmt.Printf("Created %s\nCreated %s\n", result.archive, result.sidecar)
		for _, artifact := range result.additional {
			fmt.Printf("Created %s\nCreated %s\n", artifact.file, artifact.sidecar)
		}
	}
	return nil
}

func cloudVersionQuery(filename string, arguments []string) (string, error) {
	flags := flag.NewFlagSet("cloud-version", flag.ContinueOnError)
	var tag *string
	flags.Func("expected-tag", "require the exact Cloud release tag", func(value string) error {
		if tag != nil {
			return fmt.Errorf("--expected-tag may be supplied only once")
		}
		tag = &value
		return nil
	})
	if err := flags.Parse(arguments); err != nil {
		return "", err
	}
	if flags.NArg() != 0 {
		return "", fmt.Errorf("unexpected cloud-version arguments: %v", flags.Args())
	}
	version, err := readCloudVersion(filename)
	if err != nil {
		return "", err
	}
	if tag != nil {
		if err := requireCloudTag(version, *tag); err != nil {
			return "", err
		}
	}
	return version, nil
}
