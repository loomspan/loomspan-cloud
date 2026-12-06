# Linux installer bundles implementation plan

## Overview

- Ticket — [PR 2.5.8](../tickets/PR-2.5.8-bundle-linux-installers.md)
- Research — [Linux installer bundle research](../research/PR-2.5.8-bundle-linux-installers.md)
- Outcome — Package the existing installer for Linux amd64 and arm64 with the same verified workload image defaults and instructions an operator can follow from either unpacked archive.

## Current State

`platform/cmd/loomspan-installer/main.go` injects the backend and engine image defaults into `k3s.Run`. A checkout build supplies those through linker flags. The command has no version output. `initializeOptions.selectRuntime` uses the selected default or override per workload and the Go installer embeds and renders its tracked Kubernetes manifests. There is no installer bundle build command.

`platform/internal/buildtool/workload_images.go` writes a completed receipt with the Cloud version, Framework version and commit, both multi-platform index digests, their platform mappings and preserved OCI archive hashes. The PR 2.5.7 candidate is on disk at `platform/dist/workload-images/pr-2.5.7/workload-images.json`, with both OCI archives alongside it. The current Console packaging has reusable deterministic tar and checksum primitives, as well as strict extraction. [Installer entry point](../../../platform/cmd/loomspan-installer/main.go) · [Image assembler](../../../platform/internal/buildtool/workload_images.go) · [Packaging helpers](../../../platform/internal/buildtool/package.go)

`docs/runbook-k3s.md` begins with source-checkout PowerShell and image-build instructions. `docs/runbook-supabase.md` already has the SQL and YAML links needed from a bundle. The detailed installer README contains the Go lifecycle and operating procedures as well as source-only build and historical PowerShell instructions. [K3s runbook](../../../docs/runbook-k3s.md) · [Supabase runbook](../../../docs/runbook-supabase.md) · [Detailed procedures](../../../platform/deploy/k3s/README.md)

## Desired End State

- Build two `loomspan-installer-<Cloud version>-linux-<amd64|arm64>.tar.gz` archives and a matching `.sha256` file for each. Each archive has a matching top-level directory. Only the native executable differs between the extracted payloads.
- Each executable reports the Cloud product version with `--version`, with neither a kubeconfig nor kubectl needed for that command. Both binaries default to the same two `ghcr.io/loomspan/` index references. The Kubernetes nodes select the platform manifests. Existing image flags select reachable local or other operator-provided images per workload.
- Both bundles carry the tracked manifest YAMLs for inspection, `cloud.example.yaml`, `supabase-cloud-auth.sql`, and the K3s and Supabase operator instructions, plus a small machine-readable record of the same index references. The executable continues to apply its embedded copies of the shipped manifests.
- A source-free rehearsal checks both archives and executes the actual unpacked CLI. The operator configures Supabase and applies auth SQL. The backend performs application migrations. All public Full Cloud interfaces continue to use the same HTTPS hostname through the backend.

## Scope

### In scope

- Installer version command, architecture-specific cross-build, offline receipt and archive validation, deterministic installer archives and their checksums.
- Shipped runbooks and their relative links, inspectable embedded-manifest inputs, and standalone rehearsal with verified bundles and fixture kubectl.
- Stable artifact names and a shared image reference record that downstream publisher and candidate checks can read.

### Out of scope

- Publishing assets, promoting OCI images or selecting public registry tags. PR 2.5.10 owns publisher integration and PR 2.5.19 owns the anonymous published pulls.
- Real K3s lifecycle and first install from WSL2, final runbook cutover, and retiring PowerShell. PR 2.5.11 owns those gates. No container runtime is needed on the administration host to operate the bundle.
- Native Arm hardware acceptance and final source commit binding. PRs 2.5.17 and 2.5.18 own that evidence.
- Changes to deployment behavior, application surfaces, existing Console-native package formats, or hosted Supabase project setup.

## Active Project Guardrails

None recorded in the [design lens](../design-lens.md). Keep the installation bootstrap an operator workflow and preserve the authorized browser, REST and MCP application surfaces through the same backend. Source and packaging privileges do not authorize syncing or publishing this candidate. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 5 release order](../phases/go-backend-phase-5-console-cutover-and-distribution.md#release-order)

## Impact and Risk Analysis

| Risk | Control and proof |
| --- | --- |
| A child digest, stale input receipt, or edited mapping gets accepted as an installer default | Bind the completed PR 2.5.7 receipt to the exact Cloud version and verified Framework lock. Check the saved archive digest, OCI index closure, and both recorded platform mappings offline. Reuse the existing image role names. |
| The bundle host architecture accidentally limits workload image selection or an ambient CPU setting raises the minimum | Cross-link against explicit baseline Linux targets and link the identical reference pair into both. Inspect ELF and Go build settings. Run the packaged version command for each target on an appropriate executable environment. |
| Bundled files depend on a checkout or omit an operator input | Build an explicit common file set, retain the relative source tree layout for linked docs, and check extracted links and input ownership. Verify actual CLI behavior from an empty working directory. |
| Packaging gathers local configuration, passwords or previous source artifacts | Take only the built CLI, the tracked license and docs, the specific sample YAML and SQL, generated reference data and the embedded manifest set. Preserve the secret-input boundary by construction. |
| A build or checksum error leaves a pair of partial artifacts that looks ready | Build and verify in temporary staging, use a fresh explicit output directory, and expose the final pair only after all four files verify. Avoid replacing a previous receipt or bundle. |

## Implementation Approach

Extend the Go build tool with a dedicated `installer-bundles` command. It accepts the existing workload receipt, verifies its retained OCI content offline and uses that same verified value for both linked defaults and `workload-images.json` in each archive. The release repository names follow the image assembler’s `backendImageName` and `engineImageName`. A local candidate receipt carries the same content through a loopback repository locator, so only the canonical repository prefix changes when constructing the release default. Local rehearsals exercise that same executable with both overrides. Publishing, attempting GHCR pulls, or generating a special local-default bundle would not prove this artifact path. [Phase 5 distribution contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here) · [Publisher handoff](../tickets/PR-2.5.10-publish-immutable-beta.md)

Reuse deterministic tar and checksum helpers, native build tooling, and offline OCI verification. Keep a single version value from `internal/release.ProductVersion()`. Do not start the Console build, build a second copy of the engine, or require browser assets for the installer. Verify the exact Go toolchain and preserve the installed Framework pin as packaging provenance. The detailed procedures remain available in the original README. The packaged K3s runbook leads directly with Go commands, clearly identifying detailed source-build and PowerShell sections as source-checkout material until PR 2.5.11.

The build verifies each archive's hash and OCI closure through the same file handle. It stages the pair in a private directory beside the destination and exposes both archives and checksums together. The two runbooks outside `platform/` use explicit LF Git attributes so their source bytes stay consistent across build hosts.

## Phase 1 — Bind release defaults to the verified image receipt

### Changes

- [x] `platform/internal/buildtool/main.go` and new `installer_bundles.go` — Register `installer-bundles --workload-receipt PATH --output DIR --expected-version VERSION`, with help and no extra positional arguments. Validate Cloud product version via `readCloudVersion`, read the framework lock and its verified local POM and fixture inputs, and verify the receipt before building or writing final output. Use a new output directory. The command does not consult a registry.
- [x] `platform/internal/buildtool/workload_images.go` and `workload_oci.go` — Reuse `workloadImageReceipt`, `imageReceipt`, `hashFile`, and OCI verification. Parse schema 1, verify Cloud and Framework identity fields, require two valid and distinct lowercase SHA-256 index digests, and require the reference suffix and role to match each recorded index. Require the known role-specific OCI archive basename in the receipt directory and verify the archive SHA-256. Resolve an expected index digest against the encoded layout entry, require an OCI index and exactly the two supported Linux descriptors, and compare each observed manifest and config digest to the receipt's platform mapping. The offline verifier must still check the encoded manifest, config and layer chain. Share that logic with the existing PR 2.5.7 registry comparison, which must continue comparing when its reader is supplied.
- [x] `installer_bundles.go` — Derive an internal typed reference pair from the verified indexes using `ghcr.io/loomspan/loomspan-management-backend@sha256:…` and `ghcr.io/loomspan/loomspan-execution-engine@sha256:…`. Generate the identical top-level `workload-images.json` payload for both archives with schema version, Cloud version, and `backend` and `engine` digest references. Keep this record separate from the input receipt with its loopback locators and archive mappings. PRs 2.5.10 and 2.5.17 can validate it against that input.
- [x] `platform/internal/buildtool/installer_bundles_test.go` — Test stale Cloud/Framework inputs, a child used as an index, mismatched platform mapping and reference, corrupt OCI bytes, and invalid archive paths. Reuse `workloadOCIFixture` and `writeOCIFixture` with appropriate role-specific fixture indexes.

### Automated verification

- [x] `go -C platform test ./internal/buildtool -run '^(TestInstallerBundleReceipt|TestWorkloadImageArchiveIndexAndBlobValidation)$' -count=1` — The complete two-workload fixture passes and each inconsistent receipt/archive pair fails before cross-building or writing the final directory. The existing online comparison fixture retains its registry-byte failure case.

### Optional developer checks

None.

## Phase 2 — Build and verify both standalone archives

### Changes

- [x] `platform/deploy/k3s/cli.go` — Add exact `--version` handling alongside top-level help using `release.ProductVersion()`, independent of context and other command setup. Reject extra arguments to the version invocation. Update usage and test the version path in `platform/deploy/k3s/cli_test.go`; the shipped binary is linked to Cloud product version, not to the Framework compatibility value for that output.
- [x] `platform/internal/buildtool/runner.go` and `installer_bundles.go` — Share the existing cross-build environment or executable link invocation where useful. Build `./cmd/loomspan-installer` twice using `-trimpath`, `GOOS=linux`, `CGO_ENABLED=0`, `amd64/v1` and `arm64/v8.0`, and explicit version and image linker arguments. Check ELF64 endianness and target machine and Go build settings before packaging. Carry exact Go 1.26.5 verification without forcing Node/npm or browser builds into this release step.
- [x] `installer_bundles.go` and `platform/internal/buildtool/package.go` — Assemble the shared sorted entry list once using `packageFile`, `writeDeterministicTarGzip` and `writeChecksumSidecar`. Include root `loomspan-installer` at `0755` and the shared `0644` files: `LICENSE`, `workload-images.json`, `docs/runbook-k3s.md`, `docs/runbook-supabase.md`, `platform/deploy/k3s/README.md`, `platform/deploy/k3s/cloud.example.yaml`, `platform/deploy/k3s/supabase-cloud-auth.sql`, and the 21 current tracked manifest YAMLs under `platform/deploy/k3s/manifests/`. Use an explicit approved manifest inventory and verify the directory against it before linking, so an unexpected YAML cannot enter either the binary's existing embed glob or the inspectable archive. Missing or unexpected files in that glob should name the unchecked path. Keep the inventory and its archive test in step when deliberately changing the embed set in later tickets. Use existing strict extraction and checksum validation to check the archives against the layout, including entry modes, target executable, and common file bytes. Stage outside the final directory. Preserve previous artifacts on retries and on verification failure.
- [x] `platform/internal/buildtool/installer_bundles_test.go` — Add deterministic archive, checksum, architecture and file allowlist coverage with exact source byte parity and a broken offline-link case. Test archive and checksum tampering, missing required payload and wrong ELF target.

### Automated verification

- [x] `go -C platform test ./internal/buildtool ./cmd/loomspan-installer ./deploy/k3s -run '^(TestInstallerBundle.*|TestGoInstallerArguments|TestGoInstallerInitializeImageSelection)$' -count=1 -timeout=15m` — Exercise version with no kubectl, both filesets and modes, wrong targets or inputs, checksums, and existing fixture selection.
- [x] Execute the exact real-asset build and extract both archives per the [testing plan](PR-2.5.8-bundle-linux-installers-testing.md). Match both canonical digest references and SHA-256 sidecars to the retained PR 2.5.7 indexes.

### Optional developer checks

None for archive or process verification. PR 2.5.18 owns subsequent native Arm candidate runtime evidence.

## Phase 3 — Make the unpacked runbooks self-contained

### Changes

- [x] `docs/runbook-k3s.md` — Make this the unpacked entry guide. Use `./loomspan-installer` from the bundle root in POSIX-shell examples and a named kubeconfig context from the actual Linux or WSL2 shell. Explain architecture choice, archive checksum and version proof, where to inspect manifests and the reference record, cluster prerequisites, optional read-only Check, Prepare before Secret creation, Initialize with bundled defaults, ordinary Reconcile, Recover with restored volumes or explicit empty history, and observation after readiness. Show both independent workload override flags at the same entry point for the local registry. Require image availability from eligible K3s nodes, avoiding loopback examples that assume the admin host and nodes share networking.
- [x] `docs/runbook-supabase.md` — Update the installer flags to Go spelling and retain valid relative links to the sample YAML and auth SQL. Explicitly assign the hosted project and auth SQL to the operator, and application migrations to the backend. Preserve hostname/audience, publishable key, issuer, CA and password responsibilities.
- [x] `platform/deploy/k3s/README.md` — Link bundled operators to the K3s runbook before source-build procedures, distinguish source-only sections without removing their operational coverage, and fix relative links that would require shipping unrelated repository build docs. Keep cross-node verification and recovery details linked. `platform/README.md` and `platform/release/README.md` — Document the real receipt-to-bundle command and artifact contract for the publisher. Keep archived runbooks identical to their checked-out canonical files.
- [x] `platform/deploy/k3s/deployment_test.go` — Add an opt-in Linux archive smoke around the existing fake kubectl harness and `assertSelectedImages`, using an explicitly supplied extracted executable, real fixture config, recorded digest expectations, and a fresh working directory. Run that same executable on the default and dual-override paths. Preserve existing source tests, and keep the opt-in smoke from contacting a real kubectl context.

### Automated verification

- [x] Run version and help from both unpacked archives and the ref-selection fixture on native amd64 Ubuntu WSL2 with the exact packaged CLI. Use arm64 emulation for arm64 version and help if no native Arm host is available. Compare the shared files byte for byte, validate the offline runbook links from the extracted tree, and record both artifact checksums. Commands and fixture setup are in the [testing plan](PR-2.5.8-bundle-linux-installers-testing.md).
- [x] Run the related local Go package suite and whitespace checks per the testing plan. Verify the only version reported by either packaged executable is the expected Cloud value.

### Optional developer checks

- Actual first installation through WSL2 kubectl, Linux lifecycle and two-node shared storage observation belong to PR 2.5.11. Rebuild these archives with the final checked-out runbooks for PR 2.5.17.

## Test Strategy

Use inexpensive receipt/tar fixtures for fail-closed cases and cross-target Go build tests with isolated outputs. Verify the actual retained OCI provenance once for the real bundle build, then open and compare its two archives from a clean directory. Use a fixture process for kubectl so the linked binary exercises the normal argument and rendering paths. Use WSL2 and emulation as labeled in the test report. The local registry only supplies the PR 2.5.7 proof and the override names for this ticket. The test does not delegate image pulls or cluster writes to a real cluster.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Two checksummed bundles with distinct native CLIs, the same Cloud version and identical workload references | `installer-bundles`, version command, baseline cross-link and common payload | Real bundle pair, SHA-256 sidecars, distinct ELF headers and Go build settings, native and emulated executable outputs, shared-file comparison, exact OCI mapping |
| Operate the unpacked package with working runbook links, operator prerequisites, defaults and overrides | Packaged K3s and Supabase runbooks, embedded manifests, sample YAML and auth SQL, existing `selectRuntime` | Offline links and exact source bytes from each extracted tree, packaged CLI invoked from outside the repository through fake kubectl with defaults and both overrides |

## Risks and Rollback/Recovery

Build to a new output path after any change to source, inputs, or docs. An unusable receipt should be regenerated through PR 2.5.7’s verified local workflow. Inspect the mismatched archive or pin named by the error and preserve the prior verified inputs. A build or smoke failure does not require changing the operator’s kubeconfig, registry trust or any cluster state. PR 2.5.10 uses the two archive/sidecar pairs and the bundled reference record. PR 2.5.11 repeats the bundle check with final operator instructions and PR 2.5.17 binds rebuilt candidate bytes to the final source commits.

## References

- [Installer bundle ticket](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Research](../research/PR-2.5.8-bundle-linux-installers.md) · [Testing plan](PR-2.5.8-bundle-linux-installers-testing.md)
- [Phase 5 installer contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Application interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Database configuration contract](../future/go-backend-roadmap.md#go-backend-configuration)
- [Verified image handoff](PR-2.5.7-build-multiarch-images-testing.md#implementation-verification) · [Publisher](../tickets/PR-2.5.10-publish-immutable-beta.md) · [Lifecycle cutover](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Candidate binding](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md)
