# PR 2.5.9 Native Console Distributions Implementation Plan

## Overview

- Ticket [PR 2.5.9](../tickets/PR-2.5.9-package-native-console.md).
- Research [Native package assembly and evidence](../research/PR-2.5.9-package-native-console.md).
- Outcome. Each of the four native downloads has its own checksum, the exact Cloud-owned runtime skill, and startup evidence from its supported host. The manual workflow retains the same verified downloads for review.

## Current State

The working tree is on `c239c25aa11995703d06693a2728af711e7b5629` with the research artifact as the sole untracked change. The archive smoke checks the checksum, exact skill, linked Cloud and Framework versions, and loopback startup for Windows ZIP, Linux tarball, and macOS tarball. `createMacOSDiskImage` uses the same staged app and canonical skill but its workflow step checks only image integrity. The separate workflow aggregation step receives checksum text from each runner. [Archive smoke](../../../platform/internal/buildtool/smoke.go) · [Disk image assembly](../../../platform/internal/buildtool/macos_package.go) · [Manual native workflow](../../../.github/workflows/console-release.yml)

## Desired End State

The same `buildtool smoke --archive` entry point accepts the exact native distribution filenames, including the macOS arm64 DMG on its native host. Both macOS formats exercise the complete shipped skill, embedded compatibility, and the Console process. The DMG path mounts the verified image read-only, inspects the actual payload, starts the mounted executable with disposable state, and detaches the image. The manual workflow retains the verified package bytes and an aggregate `SHA256SUMS`, and reports Cloud version, tested Framework version and commit, and the two unnotarized macOS download labels. [Phase 5 release contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)

## Scope

### In scope

- Native package assembly and consumer verification for Windows amd64 ZIP, Linux amd64 tarball, macOS arm64 tarball, and macOS arm64 DMG.
- Source-to-package comparison of every file under the canonical `platform/agent-skills/loomspan-console/` distribution inventory, exact version and Framework pin checks, native startup, and verified package handoff.
- Manual read-only workflow, repository assertions, standalone package documentation, and the macOS signing and notarization status evidence.

### Out of scope

- PR 2.5.10 owns release publication, combined Console and Full Cloud asset handling, and retries. PR 2.5.13 owns separate skill acquisition. PR 2.5.17 owns final candidate construction, and PR 2.5.19 owns public release verification. Apple Developer ID signing and notarization are scheduled closer to v1. [Release sequence](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)

## Active Project Guardrails

None recorded in the design lens. The existing standalone profile governs loopback browser, REST, and MCP access. Package verification starts the normal standalone executable with its isolated pairing listener. Target compatibility uses the exact linked Framework value, and public product identity follows the Cloud version. [Design lens](../design-lens.md) · [Console profiles](../future/roadmap.md#console-deployment-profiles)

## Impact and Risk Analysis

| Risk | Verification and handling |
| --- | --- |
| A valid DMG checksum masks a wrong skill or wrong embedded executable | Validate the mounted filesystem and exact skill bytes before calling the same version and startup checks as archive smoke. |
| A disk image supplies links that escape the mounted app or leaves a mount and process behind | Use a private read-only mount, reject nonregular package payload paths and linked parents, reserve the deliberate top-level `Applications` shortcut, and detach after child cleanup. |
| A mutable reconstruction replaces verified native bytes or attaches a wrong version | Upload exact files verified on the native runners, hash all artifacts again during aggregation, and record the source revision and tested Framework pin independently. Preserve the observed DMG bytes because the image builder does not promise reproducibility. |
| A local host gap becomes a false acceptance result | Produce Windows and Linux evidence independently. Native macOS startup, checksum, and mounted skill verification remain required evidence. A compiled Darwin test or a workflow declaration does not exercise those artifacts. |

## Implementation Approach

Extend the existing smoke command and reuse its checks for exact skill contents and startup. Keep DMG attachment at the native boundary and verify only approved payload paths, allowing filesystem metadata at the volume root and the deliberately generated `Applications` shortcut. Existing signing options remain available for the later signing track. Run these beta artifacts with the environment-driven signing and notary inputs unset, and record the observed ad-hoc app signature and absence of stapled tickets. The current Cloud tree still supplies a snapshot version. Record the source commit and exact working-tree input for the local candidate. Use the actual Cloud tag as the source comparison only during release execution. [Signing policy](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities) · [Versioned source rules](../tickets/PR-2.5.13-resolve-console-skill.md)

## Phase 1 — Verify the mounted macOS package through the existing smoke command

### Changes

- [ ] `platform/internal/buildtool/smoke.go` — Preserve strict ZIP and tarball selection, and route the exact `loomspan-console-$VERSION-macos-arm64.dmg` name to a native Darwin arm64 branch. Require the existing sidecar check before invoking any mount helper. Share the current skill validation and byte-comparison logic, macOS app checks, exact version and Framework assertion, and loopback `smokeStartup` rather than adding an alternate smoke protocol. Keep existing strict archive extraction.
- [ ] `platform/internal/buildtool/macos_package.go` — Verify the image through `hdiutil verify`, and attach it with `-readonly`, `-nobrowse`, and an explicit mountpoint under a fresh symlink-resolved private temporary directory. Locate the app, `README.md`, `LICENSE`, and skill under that mount. Require the expected package paths to have real parents and regular file entries, with an executable app payload. Validate the exact skill inventory through `agentskills.ValidateRuntimeDebugging` and compare it with canonical source. Reuse app plist, ICNS and signature integrity checks for both formats. Scope attach/detach to the same mount, stop the executable before detach, and report detach errors alongside primary failures. Keep the writable profile and workspace under a sibling directory outside the mounted volume. Avoid recursively cleaning a directory that remains mounted.
- [ ] `platform/internal/buildtool/smoke_test.go` and `platform/internal/buildtool/macos_package_test.go` — Exercise mounted payload validation with ordinary local directories and negative skill and symlink cases. Extend `TestMacOSNativeApplicationAndDiskImage` to exercise the actual mount helper and its cleanup on a callback failure using its existing native test-built image. Native package smoke separately launches the packaged Console rather than the test executable.

### Automated verification

- [ ] `go -C platform test ./internal/buildtool -run '^(TestArchiveSidecarMismatchFailsClosed|TestStrictSmokeRequiresExactRuntimeDebuggingSkill|TestSmokeRequiresExactExecutableVersion|TestMacOS.*)$' -count=1` plus the new focused DMG payload test described in the testing plan. The existing native-only test executes on Darwin arm64.

### Optional developer checks

- None. Actual macOS tarball and DMG startup belongs to required acceptance.

## Phase 2 — Retain all four verified downloads in the manual workflow

### Changes

- [ ] `.github/workflows/console-release.yml` — Invoke canonical `smoke` on the `macos-arm64.dmg` in the Darwin matrix job after building the app. Leave the manual workflow and read-only scope in place. Upload the native job's explicit archive and sidecar paths under a target-qualified artifact name. In `aggregate`, require exactly four distinct archives and their four matching sidecars, check each strict sidecar and hash the exact downloaded bytes, then write the deterministic combined `SHA256SUMS`. Report Cloud version and source revision, the separately verified Framework version and commit, and the names of both macOS downloads with their unnotarized status in job evidence. Use `framework-inputs commit` after validating the inputs alongside the existing Framework version command. An ordinary manual run publishes no release or registry state.
- [ ] `platform/internal/buildtool/projectdeclarations_test.go` — Add the red workflow assertion that ties DMG verification to canonical smoke and requires aggregation to validate full files. Update stale checks that require bare `hdiutil verify` and checksum-only handling. Keep pins, exact native target matrix, guarded Cloud version wiring, read-only permission and the manual-only trigger. Use explicit asset paths or validated inventory and preserve the existing refusal of broad publication inputs.
- [ ] `platform/README.md` and `platform/release/README.md` — Explain verifying both macOS formats through normal package checks, that both are unnotarized for the beta, and how to find the tested Framework version and complete skill source from the exact Cloud release identity. Document use of the `SHA256SUMS` entry for the specific archive a user downloaded. Keep Console and Full Cloud installer asset guidance distinct in the existing sections.

### Automated verification

- [ ] `go -C platform test ./internal/buildtool -run '^(TestConsoleWorkflows.*|TestReleaseDocumentationReferencesCanonicalSkillContract)$' -count=1` verifies manual workflow declarations, asset and checksum check requirements, and distribution guidance.

### Optional developer checks

- None. The local evidence is applicable while the workflows are unsynced. Hosted dispatch belongs to release-path verification.

## Phase 3 — Build and smoke the native distributions using exact local source

### Changes

- [ ] Use isolated candidate snapshots of the current Cloud tree with the ticket changes, and materialize the same exact Framework commit from the sibling Git object store using `framework-inputs materialize --source`. Build and smoke on Windows x86-64, Linux x86-64 in WSL2, and authorized macOS arm64 when available. Keep `platform/VERSION` at its current snapshot value for this ticket. Preserve unrelated generated Framework outputs in the source checkout and all earlier artifacts.
- [ ] Keep the actual archive and sidecar for each format under an ignored, ticket-specific candidate directory such as `platform/dist/native-console/pr-2.5.9/`; transfer only the observed bytes and evidence from any native host. Update the testing plan with the source commit and ticket inputs, Cloud version, verified Framework version and commit, archive paths, per-archive checksums, complete skill comparison and exact startup outcomes. Record macOS ad-hoc/unnotarized evidence per format. Feed this handoff to PR 2.5.10 and PR 2.5.17.
- [ ] If an authorized Darwin arm64 host remains unavailable, record the specific unrun tarball and DMG commands, which evidence is missing, and the acceptance owner. Windows, Linux, portable disjoint tests, and Darwin cross-compilation can still finish. Preserve the evidence and return the remaining host dependency to the orchestrator with PR 2.5.9 open unless the developer explicitly changes its acceptance requirements.

### Automated verification

- [ ] `go -C platform run ./internal/buildtool package --expected-version $VERSION` and `go -C platform run ./internal/buildtool smoke --expected-version $VERSION --archive $ARCHIVE` on each host with its exact packages. Repeat `smoke` on the DMG. Targeted and full relevant tests, independent checksums, and source parity commands are in the testing plan.

### Optional developer checks

- A normal Finder launch and drag-to-Applications interaction provide additional UI evidence after the required executable and mount checks.

## Test Strategy

Start with the workflow regression, then exercise checksum/name dispatch and mounted skill/payload validation in portable tests. Use the existing native macOS packager test for attachment lifecycle and the canonical package commands for native versions, isolated process startup, and all four observed checksums. Keep any live publisher or remote target out of local verification. [Testing plan](PR-2.5.9-package-native-console-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Compare the complete packaged skill to source, verify each checksum, and exercise normal startup on each supported host | Existing strict extraction and shared smoke assertions extended to mounted DMG, exact asset aggregation | Actual native packages and paired startup on Windows, Linux, and both macOS formats, direct SHA-256 and skill byte comparisons |
| Run normal tarball and DMG package checks, retain their hashes, and identify both macOS downloads as unnotarized | Darwin DMG dispatch, verified mounted app, manual workflow labels and docs | Both native macOS artifacts and observed app signing and notarization status, with exact recorded digests |

## Execution checkpoint

The buildtool now routes the exact macOS DMG through checksum verification,
read-only attachment, mounted payload verification, startup, and detach. It
uses a separate temporary directory for the Console profile and workspace.
The manual workflow retains the exact archives and their sidecars and checks
all four payload hashes in the aggregate job. Its Bash inventory and byte
checks ran locally in WSL2 without a hosted dispatch.

Use the [testing results](PR-2.5.9-package-native-console-testing.md#implementation-verification)
and [native artifact handoff](PR-2.5.9-package-native-console-testing.md#native-artifact-handoff)
when continuing. The available host results and portable fixtures do not
establish the real Darwin arm64 artifact checksums, mount lifecycle, skill
contents, startup, or signing state. The two native macOS formats remain
required for this ticket.

## Risks and Rollback/Recovery

Use fresh artifact directories to keep each result identified by its original source and byte digest. Regenerate a disposable snapshot and rerun native smoke after package input changes. If a mount detach fails, report the exact private mountpoint for scoped cleanup without deleting a mounted directory. If macOS evidence is unavailable, record both formats as unverified and preserve the independently verified Windows and Linux results.

## References

- [Native distribution ticket](../tickets/PR-2.5.9-package-native-console.md) · [Research](../research/PR-2.5.9-package-native-console.md) · [Testing plan](PR-2.5.9-package-native-console-testing.md)
- [Build tool](../../../platform/internal/buildtool/smoke.go) · [Release verification workflow](../../../.github/workflows/console-release.yml) · [Publisher handoff](../tickets/PR-2.5.10-publish-immutable-beta.md)
