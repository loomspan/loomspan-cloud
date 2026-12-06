package main

import (
	"errors"
	"reflect"
	"testing"
)

func TestRunPipelineStopsWhenFrontendTestsFail(t *testing.T) {
	frontendFailure := errors.New("frontend coverage failed")
	var calls []phase
	deps := pipelineDependencies{
		run: func(current phase, _ pipelineContext) error {
			calls = append(calls, current)
			if current == phaseFrontendCoverage {
				return frontendFailure
			}
			return nil
		},
	}

	err := runPipeline(modeVerify, pipelineContext{productVersion: "1.0.0-beta.10-SNAPSHOT"}, deps)

	if !errors.Is(err, frontendFailure) {
		t.Fatalf("runPipeline() error = %v, want %v", err, frontendFailure)
	}
	want := []phase{
		phaseToolchains,
		phaseNPMCI,
		phaseAgentSkill,
		phaseAgentEval,
		phaseFrontendTypecheck,
		phaseFrontendCoverage,
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("phases = %v, want %v", calls, want)
	}
}

func TestRunPipelineExecutesRequiredOrder(t *testing.T) {
	var calls []phase
	deps := pipelineDependencies{run: func(current phase, _ pipelineContext) error {
		calls = append(calls, current)
		return nil
	}}
	if err := runPipeline(modeBuild, pipelineContext{}, deps); err != nil {
		t.Fatal(err)
	}
	want := []phase{
		phaseToolchains, phaseNPMCI, phaseAgentSkill, phaseAgentEval, phaseFrontendTypecheck, phaseFrontendCoverage,
		phaseCleanAssets, phaseViteBuild, phaseGenerateManifest, phaseVerifyManifest,
		phaseGoTests, phaseGoBuild,
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("phases = %v, want %v", calls, want)
	}
}

func TestFullCloudBuildVerifiesAssetsBeforeLinking(t *testing.T) {
	var calls []phase
	err := runPipeline(modeBuildCloud, pipelineContext{}, pipelineDependencies{run: func(current phase, _ pipelineContext) error {
		calls = append(calls, current)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []phase{
		phaseToolchains, phaseNPMCI, phaseAgentSkill, phaseAgentEval, phaseFrontendTypecheck, phaseFrontendCoverage,
		phaseCleanAssets, phaseViteBuild, phaseGenerateManifest, phaseVerifyManifest, phaseGoTests, phaseCloudBuild,
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("Full Cloud phases = %v, want %v", calls, want)
	}
}

func TestBackendLinuxImagesUseOneHostVerificationRun(t *testing.T) {
	var calls []phase
	pipeline := pipelineContext{linuxImages: true, productVersion: "1.0.0-beta.11", frameworkCompatibilityVersion: "1.0.0-beta.10"}
	err := runPipeline(modeBuildCloud, pipeline, pipelineDependencies{run: func(current phase, context pipelineContext) error {
		if context != pipeline {
			t.Fatalf("pipeline context = %+v", context)
		}
		calls = append(calls, current)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[phase]int{}
	for _, phase := range calls {
		counts[phase]++
	}
	if counts[phaseGoTests] != 1 || counts[phaseVerifyManifest] != 1 || counts[phaseCloudBuild] != 1 ||
		calls[len(calls)-3] != phaseVerifyManifest || calls[len(calls)-2] != phaseGoTests || calls[len(calls)-1] != phaseCloudBuild {
		t.Fatalf("Linux image phases = %v", calls)
	}
}

func TestRunPipelineStopsAtEveryFailedPhase(t *testing.T) {
	all := []phase{
		phaseToolchains, phaseNPMCI, phaseAgentSkill, phaseAgentEval, phaseFrontendTypecheck, phaseFrontendCoverage,
		phaseCleanAssets, phaseViteBuild, phaseGenerateManifest, phaseVerifyManifest,
		phaseGoTests, phaseGoBuild,
	}
	for failureIndex, failing := range all {
		t.Run(string(failing), func(t *testing.T) {
			var calls []phase
			sentinel := errors.New("sentinel")
			deps := pipelineDependencies{run: func(current phase, _ pipelineContext) error {
				calls = append(calls, current)
				if current == failing {
					return sentinel
				}
				return nil
			}}
			err := runPipeline(modeBuild, pipelineContext{}, deps)
			if !errors.Is(err, sentinel) {
				t.Fatalf("error = %v", err)
			}
			if !reflect.DeepEqual(calls, all[:failureIndex+1]) {
				t.Fatalf("phases = %v, want %v", calls, all[:failureIndex+1])
			}
		})
	}
}

func TestVerifyModeDoesNotBuildBinary(t *testing.T) {
	var calls []phase
	err := runPipeline(modeVerify, pipelineContext{}, pipelineDependencies{run: func(current phase, _ pipelineContext) error {
		calls = append(calls, current)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range calls {
		if current == phaseGoBuild {
			t.Fatal("verify mode requested a binary build")
		}
	}
}
