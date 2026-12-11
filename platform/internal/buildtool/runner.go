package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/loomspan/loomspan-cloud/platform/internal/agentskills"
	"github.com/loomspan/loomspan-cloud/platform/internal/webassets"
)

type realRunner struct{}

func (realRunner) run(current phase, context pipelineContext) error {
	switch current {
	case phaseToolchains:
		versions, err := readToolchainVersions(context.paths.module)
		if err != nil {
			return err
		}
		goVersion, err := commandOutput(context.paths.module, nil, "go", "version")
		if err != nil {
			return err
		}
		nodeVersion, err := commandOutput(context.paths.module, nil, "node", "--version")
		if err != nil {
			return err
		}
		npmVersion, err := commandOutput(context.paths.module, nil, "npm", "--version")
		if err != nil {
			return err
		}
		return versions.validate(goVersion, nodeVersion, npmVersion)
	case phaseNPMCI:
		return runCommand(context.paths.web, nil, "npm", "ci", "--allow-remote=all")
	case phaseAgentSkill:
		if err := agentskills.ValidateRuntimeDebugging(filepath.Join(context.paths.agentSkills, agentskills.RuntimeDebuggingSkillName), context.productVersion); err != nil {
			return err
		}
		return agentskills.ValidateCloudInstaller(filepath.Join(context.paths.agentSkills, agentskills.CloudInstallerSkillName), context.productVersion)
	case phaseAgentEval:
		return runAgentEval([]string{"verify-replay", "--results", filepath.Join(context.paths.agentEvals, "results", "2026-09-05")})
	case phaseFrontendTypecheck:
		return runCommand(context.paths.web, nil, "npm", "run", "typecheck")
	case phaseFrontendCoverage:
		return runCommand(context.paths.web, nil, "npm", "run", "test:coverage")
	case phaseCleanAssets:
		return cleanGeneratedAssets(context.paths)
	case phaseViteBuild:
		return runCommand(context.paths.web, nil, "npm", "run", "build:web")
	case phaseGenerateManifest:
		return generateManifest(context.paths.generated, context.productVersion)
	case phaseVerifyManifest:
		_, err := webassets.Verify(os.DirFS(context.paths.generated), context.productVersion)
		return err
	case phaseGoTests:
		return runCommand(context.paths.module, nil, "go", "test", "-timeout=20m", "./...")
	case phaseGoBuild:
		return buildExecutable(context, "loomspan-console")
	case phaseCloudBuild:
		if context.linuxImages {
			for _, target := range workloadArchitectures {
				build := backendLinuxBuild(context, target)
				if err := buildExecutableAt(context, "loomspan-cloud", build.output, build.environment); err != nil {
					return err
				}
			}
			return nil
		}
		return buildExecutable(context, "loomspan-cloud")
	default:
		return fmt.Errorf("unknown pipeline phase %q", current)
	}
}

func buildExecutable(context pipelineContext, target string) error {
	name := target
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return buildExecutableAt(context, target, filepath.Join(context.paths.build, name), nil)
}

var workloadArchitectures = [...]string{"amd64", "arm64"}

type linuxBuild struct {
	output      string
	environment []string
}

func backendLinuxBuild(context pipelineContext, architecture string) linuxBuild {
	return linuxBuild{
		output:      filepath.Join(context.paths.build, "linux", architecture, "loomspan-cloud"),
		environment: linuxBuildEnvironment(architecture),
	}
}

var linuxArchitectureTuning = map[string]string{"amd64": "GOAMD64=v1", "arm64": "GOARM64=v8.0"}

func linuxBuildEnvironment(architecture string) []string {
	return []string{"GOOS=linux", "GOARCH=" + architecture, "CGO_ENABLED=0", linuxArchitectureTuning[architecture]}
}

func buildExecutableAt(context pipelineContext, target, output string, environment []string) error {
	return buildLinkedExecutable(context.paths.module, target, output, releaseLinkFlags(context), environment)
}

func buildLinkedExecutable(directory, target, output, linkFlags string, environment []string) error {
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	return runCommand(directory, environment, "go", "build", "-trimpath", "-ldflags", linkFlags, "-o", output, "./cmd/"+target)
}

func releaseLinkFlags(context pipelineContext) string {
	const releasePackage = "github.com/loomspan/loomspan-cloud/platform/internal/release."
	return "-X=" + releasePackage + "productVersion=" + context.productVersion +
		" -X=" + releasePackage + "frameworkCompatibilityVersion=" + context.frameworkCompatibilityVersion
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "loomspan-console.exe"
	}
	return "loomspan-console"
}

func commandOutput(directory string, environment []string, name string, arguments ...string) (string, error) {
	command := exec.Command(name, arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(), environment...)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %v failed: %w\n%s", name, arguments, err, output)
	}
	return string(output), nil
}

func runCommand(directory string, environment []string, name string, arguments ...string) error {
	command := exec.Command(name, arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(), environment...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s %v failed: %w", name, arguments, err)
	}
	return nil
}
