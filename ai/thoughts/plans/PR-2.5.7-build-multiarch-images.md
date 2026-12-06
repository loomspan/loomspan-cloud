# Multi-platform Full Cloud images implementation plan

## Overview

- Ticket: `ai/thoughts/tickets/PR-2.5.7-build-multiarch-images.md`
- Research: `ai/thoughts/research/PR-2.5.7-build-multiarch-images.md`
- Outcome: Build and retain two verified OCI image indexes, and hand the same two digest references to both installer bundles. Each index resolves to one Linux amd64 image and one Linux arm64 image.

## Current State

The repository builds one host-native Cloud executable after locked Framework input validation and frontend asset verification. Setting cross-build variables around the entire existing command would also target its test binaries. The backend Dockerfile copies one host-selected binary and the engine Dockerfile consumes one Java wrapper. The pinned engine builder compares the embedded starter with the exact Framework build and records wrapper and starter hashes. The current installer can consume digest references but does not verify that they denote multi-platform indexes. [Cloud build tool](../../../platform/internal/buildtool/runner.go) · [Backend image](../../../platform/deploy/k3s/Dockerfile) · [Engine image](../../../execution-engine/Dockerfile) · [Pinned engine builder](../../../execution-engine/build-pinned.ps1) · [Installer options](../../../platform/deploy/k3s/initialize.go)

## Desired End State

The verified Full Cloud build produces both Linux target binaries from the same prepared browser assets and the same separately resolved Cloud and Framework versions. The maintained recipes assemble both workload indexes. An assembly receipt identifies the two index references, every child descriptor, and what was observed after pulling each index on both platforms. Exact portable OCI archives remain available so later promotion can copy verified content and compare digests after a registry change.

## Scope

### In scope

- Linux-target Cloud build outputs, platform-aware backend image assembly, and verification of the actual image contents.
- Local-only assembly and pulls, OCI archives and a structured receipt, and the runbook covering their preparation and handoff.

### Out of scope

- Installer bundle changes in PR 2.5.8, publication and GHCR verification in PRs 2.5.10 and 2.5.19, final beta candidate identity in PR 2.5.17, and native Arm deployment in PR 2.5.18.
- Application or diagnostics contract changes. The same Full Cloud binary and embedded UI serve the existing browser, REST and MCP interfaces regardless of architecture. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Active Project Guardrails

The design lens records no active project-specific guardrails. Preserve the exact verified Framework compatibility value, the separate Cloud product version, and the existing runtime image users, entrypoints, ports, dependencies and engine probe. Keep the source sequence local and make the image recipe change directly. [Design lens](../design-lens.md) · [Platform agent notes](../../../platform/AGENTS.md)

## Impact and Risk Analysis

- A build can claim arm64 while containing an amd64 binary if the recipe copies one host-selected file. Check ELF architecture and hash before assembly and verify the bytes retrieved from each pulled image.
- A digest string can name a platform image or an index. Check the media type and exact amd64 and arm64 descriptor set against actual registry content. Compare the digest and descriptor bytes with the retained OCI archive.
- The Cloud linker values and embedded web assets must match their distinct sources. The engine can carry a correct version string and an incorrect starter. Verify pulled contents against the exact Framework commit, version, wrapper hash and nested starter hash.
- Both recipes resolve base tags and install packages. A new build may produce a different candidate from identical source inputs. The archived content and receipt identify the candidate for later use.
- BuildKit and Docker Desktop use different network namespaces. Use a dedicated local registry connection and test a disposable push and pull before starting the two long builds. No public registry mutation or Kubernetes access is part of this path.

## Implementation Approach

Extend `build-cloud` with an explicit two-Linux-image target mode while reusing its toolchain, frontend, release linking and native test phases. Pass the target environment only to the two final Go build commands. The backend Dockerfile chooses a binary through BuildKit's `TARGETARCH`. Reuse one architecture-independent Java wrapper with a platform-selected JVM base. The assembly command consumes those verified prebuilt inputs and owns the short Docker and verification sequence. Keep the existing Java build and smoke scripts as the source and runtime hooks.

Use the registry and OCI output exporters from the same Buildx build with OCI media types and equivalent layer settings. Disable default attestations for these rehearsal indexes so the index consists of the two named platform manifests. The engine keeps its separately verified source proof. Compare the registry index and both platform manifests to preserved content and fail the run if the exports diverge. This makes saved-content verification independent of the continued life of the registry and avoids reconstructing an index from tags, which can change its bytes. A simple tag list or four flattened `docker save` images would lose that relationship. [Immutable release contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here)

The Linux Go links explicitly use `GOAMD64=v1` and `GOARM64=v8.0` on their respective targets. Assembly checks those settings in the input and copied backend payloads so each OCI platform describes binaries that run on its baseline CPUs. The retained local candidate binaries already have those settings and keep their verified hashes.

The local Docker Desktop rehearsal shares the registry container's network namespace with the dedicated BuildKit builder. The classic Docker image store binds one selected image to a digest reference. The command pulls Arm first, removes that invocation's local cache reference in its unique registry namespace, and pulls amd64 using the same registry digest. The OCI index and registry content remain available throughout.

## Phase 1 — Produce and verify the two Linux backend binaries

### Changes

- [x] `platform/internal/buildtool/main.go`, `pipeline.go`, `runner.go` — accept `build-cloud --linux-images` only in Cloud build mode. Pass target mode through the existing pipeline context. Retain the native output when the flag is absent. Run the normal asset generation, verification and host Go test phases once before final links. Reuse the same release linker value construction. With the flag, invoke `go build` once each for `GOOS=linux GOARCH=amd64 CGO_ENABLED=0` and `GOOS=linux GOARCH=arm64 CGO_ENABLED=0` and write `platform/build/linux/amd64/loomspan-cloud` and `platform/build/linux/arm64/loomspan-cloud` without a host executable suffix. Apply those variables only to the target build subprocess.
- [x] `platform/cmd/loomspan-cloud/main.go` and `main_test.go` — reuse normal startup's compatibility and embedded asset checks in a focused `--verify-assets` command. Verify all embedded manifest hashes against the linked Cloud product version. Emit the linked Cloud product and Framework compatibility versions in JSON only after validation so the caller can assert both declared sources. Keep this mode independent of cluster configuration, the application listener and network dependencies. Preserve the standard `--version` output.
- [x] `platform/deploy/k3s/Dockerfile` and `Dockerfile.dockerignore` — declare `ARG TARGETARCH` in the runtime stage and copy `build/linux/${TARGETARCH}/loomspan-cloud`. Allow only the expected architecture build directories and executable paths in the context. Update maintained command examples to produce that layout.
- [x] `platform/internal/buildtool/pipeline_test.go` and `runner_test.go` — verify target scope, phase order, supported output paths and shared independent link values. Verify the ordinary build keeps its current mode and name.

### Automated verification

- [x] `go -C platform test ./internal/buildtool ./cmd/loomspan-cloud -count=1` in a clean materialized snapshot.
- [x] `go -C platform run ./internal/buildtool build-cloud --expected-version $cloudVersion --linux-images` using the pinned toolchain in that snapshot. Both output files exist, parse as their respective Linux ELF architectures, and are assembled from the prepared Cloud assets.

### Optional developer checks

- None.

## Phase 2 — Build, pull, and retain both OCI image indexes

### Changes

- [x] `platform/internal/buildtool/main.go` and new `workload_images.go` — add `workload-images --builder NAME --registry 127.0.0.1:PORT --output DIRECTORY --expected-version VERSION`. This is the candidate assembly command. Read the expected Cloud version and verified Framework inputs from existing owners. Use `debug/elf` to prove each input's class and machine before invoking Docker. Read `execution-engine/target/pinned-framework.json` and use the current lock and verified POM version to check commitment and version. Verify the on-disk wrapper hash and the sole named nested starter entry's hash against that receipt. Fail on a wrong source commit even if its Framework version string matches.
- [x] `execution-engine/Dockerfile` and `.dockerignore` — continue to assemble the same verified JAR and shell probe for each platform and preserve the existing Framework commit label. No separate Java build per architecture is needed. Read proof from the verified wrapper build receipt in the assembly command rather than adding a second maker of Framework provenance.
- [x] Invoke the maintained Buildx recipes once each with `--platform linux/amd64,linux/arm64 --provenance=false --sbom=false`, matched OCI media and compression settings, export to the scoped local registry and a separate OCI tar at the same time, and record BuildKit metadata. Use `loomspan-management-backend` and `loomspan-execution-engine` local repository names under a per-run candidate namespace or tag. Only permit literal local loopback registry hosts for this assembly command. Select the explicit builder. Validate options before Docker. Use a new output directory so a failed or conflicting run cannot overwrite an earlier receipt or artifacts.
- [x] Add exact descriptor parsing and saved artifact checks in `workload_images.go`, separating archive handling into a second file if needed for readability. Resolve the registry index by digest and each child by digest and hash the raw bytes received without reserialization. OCI archives may wrap the candidate index in the layout entry point. Identify the actual candidate index by its digest, compare raw index and child blobs, and verify reachable child manifests, configs and layers exist and match their recorded sizes and SHA-256 values. Require exactly one descriptor for each supported platform, child image manifest media types, and the matching OS and architecture in the image configs. Reject a single image, duplicate or missing platform, or malformed/inconsistent digest. Use BuildKit metadata as an asserted input to verification rather than the sole proof.
- [x] Pull each `repository@index-digest` with Docker twice, each time with an explicit `--platform`. Inspect the resulting selected image identity against the child's config digest and platform. Copy the binary or JAR from that exact selected image from a temporary container, with cleanup scoped to its returned ID. For each Go child, compare its binary SHA-256 to the matching linked output and run `--version` and `--verify-assets` offline. Assert the reported product and compatibility versions against the Cloud source and verified Framework pin. For each Java child, verify the Framework commit image label, the extracted wrapper hash and the single nested starter hash. Invoke the host's available emulation for both backend asset probes, and treat build and emulation evidence separately from native Arm execution.
- [x] Only after both workloads and all four platform pulls pass, write `workload-images.json` in the output directory. Record `schemaVersion`, Cloud version, Framework commit and POM version, and separately `backend` and `engine` objects with immutable `reference` (local repository plus exact index digest), `indexDigest`, archive basename and SHA-256, and `platforms` keyed by `linux/amd64` and `linux/arm64`. For each platform record the child manifest and config digests and the verified workload payload SHA-256. Record the verified engine starter hash and keep the pinned-framework receipt alongside the images. Keep generated artifacts under a dedicated ignored output directory such as `platform/dist/workload-images/pr-2.5.7` for later tickets. Record the actual persistent path and index/platform mapping in the implementation verification section of the testing plan.

### Automated verification

- [x] `go -C platform test ./internal/buildtool -run '^(TestWorkloadImage|TestBackendLinux)' -count=1` for malformed inputs, descriptor sets and archive consistency.
- [x] Rehearse locally with a separately named registry and BuildKit instance. `go -C platform run ./internal/buildtool workload-images --builder $builder --registry $registry --output $candidateDir --expected-version $cloudVersion` passes the registry, archive and pull checks for all four workload/platform pairs. Keep the resulting OCI archives and complete receipt accessible after the build sandbox is cleaned.

### Optional developer checks

- Native Arm64 administration and K3s nodes belong to PR 2.5.18. The local dual-platform digest pull and content checks above remain required.

## Phase 3 — Document assembly and downstream handoff

### Changes

- [x] `platform/deploy/k3s/README.md`, `platform/README.md` and `platform/release/README.md` — document using a clean local Git snapshot, the current locked Framework source, the target build flag, the pinned Java build, and the candidate assembly command. Explain the local registry setup, required Docker/Buildx capabilities, recording the two immutable references, retention of verified OCI bytes and source proof, and the difference between a digest pull and a native deployment check.
- [x] Reconcile direct references to the old backend image layout in maintained docs and procedures. The Phase 1 test fixture has its own image recipe and continues to consume its own host-targeted binary. Keep the Docker build and image-smoke commands separate from installer and production operations.
- [x] Hand PR 2.5.8 the two complete local index references and mapping in the receipt. Hand PRs 2.5.10 and 2.5.17 the receipt, exact OCI archives and how to verify their identity after a promotion copy. Report the local registry lifecycle and host-only address. A future disposable K3s needs a registry endpoint reachable from its nodes, configured in PR 2.5.11 with the same content digest. [Bundle ticket](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Publisher ticket](../tickets/PR-2.5.10-publish-immutable-beta.md) · [Lifecycle ticket](../tickets/PR-2.5.11-verify-installer-cutover.md)

### Automated verification

- [x] Check referenced files and documented commands against the implementation. Inspect the final receipt and confirm both installer host architectures can consume the same two index strings without rewriting child digests.

### Optional developer checks

- The public registry, installer bundle and workload deployment observations are assigned to the downstream tickets above.

## Test Strategy

Use host-only Go tests for target planning, environment isolation, preflight and retained index and blob validation, with checked synthetic manifest and OCI layout fixtures. Rehearse real image assembly using the exact Cloud and Framework inputs, and run four digest-pull verifications against the dedicated local registry. Compare their observable outputs to the retained OCI blobs and receipt. See the [testing plan](PR-2.5.7-build-multiarch-images-testing.md).

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Relate all four combinations to candidate and platform manifests, verify backend/assets and record starter proof | `build-cloud --linux-images`, `--verify-assets`, maintained Dockerfiles, and assembly verification | Linux ELF input tests, descriptor and archive regressions, four real pull comparisons, two offline backend asset checks, and two nested starter hash checks |
| Hand off the registry and exact index pair | Receipt written after all verification with exact reference and mapping per workload, OCI archives retained | Inspect the JSON and archived indexes. Record locations and hashes suitable for unchanged use by PR 2.5.8 |
| Pull both workloads from a local registry by immutable index digest and observe their payloads | Explicit `docker pull --platform` per workload/platform and inspection of the pulled images | Local registry rehearsal provides the four observed references and config identities, backend version and embedded Java starter digest |

## Risks and Rollback/Recovery

No cluster state changes. A failed build or mismatch produces an unsuccessful output directory with no verified receipt. Keep any successful output and local registry volume when retrying; use a new scoped output and candidate tag. If Buildx's registry name-resolution or exporter settings fail, diagnose with a disposable local two-platform probe and match the OCI media settings, then rerun the candidate. Stop or remove only explicitly created fixtures, and retain the verified portable OCI archives before any registry cleanup. Record actual unavailable dependencies and affected checks. PR 2.5.17 builds the final candidate from committed release inputs. This ticket's successful local build provides rehearsal evidence for current sources.

## References

- [Ticket](../tickets/PR-2.5.7-build-multiarch-images.md) · [Research](../research/PR-2.5.7-build-multiarch-images.md) · [PR 2.5.6 executable verification](PR-2.5.6-version-cloud-independently-testing.md#implementation-verification)
- [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [K3s image build procedure](../../../platform/deploy/k3s/README.md#build-the-images) · [Pinned engine build](../../../execution-engine/build-pinned.ps1)
