# Independent Cloud versioning implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.5.6-version-cloud-independently.md`
- Research `ai/thoughts/research/PR-2.5.6-version-cloud-independently.md`
- Baseline Cloud commit `4b5cb18`. The only starting working-tree addition is the research artifact.
- A Cloud-only version change produces independently versioned Cloud executables, browser metadata, native archives and runtime skill with the same verified Framework commit, starter and exact compatibility requirements.

## Current State

- `platform/internal/buildtool/main.go` obtains the product version through `verifiedFrameworkVersion`. `runner.go` links only `release.productVersion` and uses the same value for the asset manifest. Native packaging and its expected version check therefore depend on the Framework POM. [Build dispatch](../../../platform/internal/buildtool/main.go) · [Runner](../../../platform/internal/buildtool/runner.go)
- The standalone target factory, Full Cloud's Console proxy and the default trace processor obtain their expected Framework marker from `release.ProductVersion()`. The standalone API and sidebar, both MCP servers and both CLI version commands also use that function for product identity. [Standalone](../../../platform/internal/console/service.go) · [Full Cloud](../../../platform/internal/cloudbackend/backend.go) · [Trace processor](../../../platform/internal/traceanalysis/processor.go)
- Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f` supplies `1.0.0-beta.10-SNAPSHOT` from the locked POM. The skill marker presently happens to equal it. Package validation checks skill shape and smoke checks byte equality without comparing the marker to the expected Cloud version. The existing ignored engine receipt identifies an older Framework commit and cannot prove this ticket's pin. [Framework lock](../../../platform/framework-inputs.lock) · [Skill](../../../platform/agent-skills/loomspan-console/SKILL.md) · [Smoke](../../../platform/internal/buildtool/smoke.go)

## Desired End State

- Builds resolve version identity from a checked-in Cloud source and obtain the complete Framework compatibility marker from the POM after verifying the entire lock. Both linked values keep their full suffixes. Cloud and Framework version verification can report separate values.
- Cloud CLI and MCP product reporting, the existing standalone browser version field, both profiles' embedded asset manifests, native package metadata and the canonical skill use the Cloud product version. Observability target and trace compatibility throughout the two profiles use exact equality to the locked Framework version. Full Cloud REST, browser and MCP retain the same authorized application operations and the same incompatibility diagnostics. [Console profiles](../future/roadmap.md#console-deployment-profiles) · [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- A local Cloud beta.11 rehearsal accepts the unchanged beta.10 snapshot target, rejects a target claiming the Cloud beta.11 value, packages Cloud beta.11 and builds the same pinned Java starter. A bad Cloud tag, changed locked input or mismatched skill fails before the relevant artifact can be accepted.

## Scope

### In scope

- Cloud version declaration and query, package and tag assertions, dual linker metadata, exact compatibility consumers and their fixtures, existing UI version and the released skill marker, native smoke, manual workflow wiring and build/release documentation.
- The active Phase 1 K3s verification script's direct Linux Go build and its existing version assertions. Local testing proves the script consumes both roles. Cluster lifecycle rehearsal stays with PR 2.5.11.

### Out of scope

- Framework publication, pin refresh for beta.10, new Cloud publishing or installer bundle commands, skill installation resolver changes, or modifying saved artifacts. PR 2.5.8 consumes the Cloud version for the installer, PR 2.5.10 adds publishing, PR 2.5.13 resolves separately installed skills, and PR 2.5.17 sets the actual release metadata and refreshes the final pin and applicable evaluation hashes. [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#ticketing-handoff)
- Additional product-reporting routes or product chrome. The existing CLI, MCP metadata, asset manifests, and standalone sidebar are the current product-reporting surfaces. Application compatibility continues across all of its existing interfaces.

## Active Project Guardrails

None recorded in the design lens. The Console profile, interface parity and saved-upload rules govern behavior. Full Cloud authorization and standalone paired-browser and loopback access keep their existing scopes. A stored incompatible artifact keeps original-byte download and deletion under its existing access rules. [Design lens](../design-lens.md) · [Console profiles](../future/roadmap.md#console-deployment-profiles)

## Impact and Risk Analysis

- Conflating the two values can reject a correctly pinned engine, accept a target claiming the Cloud version, or make valid saved traces unreadable after a Cloud-only bump. Update consumers, their test fixture producers and version assertions by semantic role in the same change.
- A valid but stale skill marker can pass current structural validation. Check exact equality before packaging and at archive smoke while retaining the exact six-file and byte-identity checks expected by the later standalone skill installer.
- Source version strings travel into linker arguments, filenames and workflow output. Read one path-safe version from the checked-in file, treat caller values as assertions, and preserve the full marker exactly. A release tag is `v` followed by the exact Cloud release version. Snapshots are identified by immutable Cloud commit in the release contract.
- The original workspace contains ignored `.framework-inputs/target`. The verification snapshot must start without generated inputs and materialize the exact pin locally. Existing Windows ACL and frontend/Maven tool availability affect verification, beyond the intended product behavior.

## Implementation Approach

Add `platform/VERSION` as the Cloud release source, starting at the existing `1.0.0-beta.10-SNAPSHOT` identity. A one-line file fits the single value, the same human bump workflow, and the later immutable-commit skill resolution. The checked-in starting value avoids advancing the public candidate prematurely. Change the value and the canonical skill marker together for a deliberate Cloud bump, with the independent rehearsal done only in a temporary source snapshot. Share the POM reader and Framework lock verifier already used by the engine. Inject two independent values into `internal/release` and change readers according to their role. This keeps one canonical Go build path for each profile and avoids coupling runtime compatibility to a new environment variable, package name or arbitrary branch/tag text.

## Phase 1 — Resolve each source and assert tags

### Changes

- [x] Add `platform/VERSION` containing `1.0.0-beta.10-SNAPSHOT`. Add `cloudVersion` path in `platform/internal/buildtool/paths.go` and a `readCloudVersion` reader separate from the POM reader in `productversion.go`. Accept a single literal numeric three-part version with optional dot-separated ASCII prerelease and build qualifiers, including `-SNAPSHOT`, and an optional one-line LF or CRLF terminator. Reject blank, padded, multiline, path-bearing or unresolved values. Use the established literal validation where useful and keep existing POM semantics.
- [x] In `platform/internal/buildtool/main.go`, add `cloud-version [--expected-tag TAG]` with one plain version on stdout. Accept no other arguments and allow an ordinary query before Framework materialization. When the option is supplied, require the exact `v`-prefixed Cloud release value and reject blank tags and snapshot-tag assertions. Build, verify, native package and smoke still verify the complete POM and corpora through `verifiedFrameworkVersion`. Keep `--expected-version` as an assertion of the checked-in Cloud value, with the existing package and smoke requirement. Neither assertion selects a version.
- [x] Use the two resolved values in `platform/internal/buildtool/pipeline.go` and `runner.go`, plus two named linker arguments for `release.productVersion` and `release.frameworkCompatibilityVersion` in `platform/internal/release/version.go`. Add `FrameworkCompatibilityVersion()`. Give each unlinked test value its own explicit default, with no lookup of product identity from the compatibility accessor. Check the compatibility linker value before normal serving in both executable entry points alongside their existing asset validation. Keep dedicated Full Cloud helper modes operating as they do today.
- [x] Add version reader, tag, source mismatch and invocation tests in `platform/internal/buildtool/productversion_test.go` and `smoke_test.go`. Extend Framework lock tests in `frameworkinputs_test.go` to check both corpora and the POM at version resolution. Keep engine, evaluator fixture serving and any Framework-only command on `framework-inputs version` or `verifiedFrameworkVersion`.

### Automated verification

- [x] `go -C platform test ./internal/buildtool ./internal/release -run 'Test(Read|CloudVersion|FrameworkInputs|PackageMode|ValidateProductVersion)' -count=1` in a clean materialized snapshot.
- [x] The committed snapshot query and verified Framework query each produce a single complete value. With rehearsal Cloud version `1.0.0-beta.11`, `cloud-version --expected-tag v1.0.0-beta.11` succeeds. A wrong or blank tag fails, and package `--expected-version 1.0.0-beta.10-SNAPSHOT` fails even though it equals the locked Framework version. Each tampered locked input causes `framework-inputs version` and product package preflight to fail.

### Optional developer checks

- None.

## Phase 2 — Route linked metadata to its consumers

### Changes

- [x] In `platform/internal/console/service.go`, `platform/internal/cloudbackend/backend.go`, and `platform/internal/traceanalysis/processor.go`, use `release.FrameworkCompatibilityVersion()` for target and artifact checks. Trace the Full Cloud reader from `startup.go` through the proxy's expected value. Keep the exact match in `applicationclient`, existing protocol schemas, trace diagnostics and original-byte access behavior. Update compatibility fixture producers and assertions in `console/saved_uploads_integration_test.go`, `cloudbackend/{backend_test.go,mcp_saved_uploads_integration_test.go,saved_uploads_integration_test.go,startup_test.go}` and any other test where a `ProductVersion()` call stands in for a target or trace marker.
- [x] Keep `ProductVersion()` wired into both Go `--version` outputs, both MCP initialization metadata constructors, the standalone paired bootstrap and asset-manifest product verification. Confirm frontend `App.tsx` still renders `bootstrap.consoleVersion`. Replace the historical pinned-looking default UI test string in `BrowserSessionProvider.tsx` with an explicitly synthetic value and update `routes.test.tsx` to describe product version. Keep Framework-version diagnostics in the existing target panels. In `frontend_integration_test.go` generate the manifest from Cloud metadata while preserving verified Framework input checks.
- [x] In `platform/deploy/k3s/phase1-acceptance/verify.py`, resolve both versions from the staged source in its build path. Use Framework for starter archive and receipt checks, Cloud for the built image and live backend `--version`, and both in Go linker arguments and evidence. Preserve build architecture, cluster guardrails and command scope. Update the image version example and distinction in `platform/deploy/k3s/README.md`.
- [x] Extend `platform/web/e2e/target-context.spec.ts` using its loopback target fixture and actual Console process. Check that the displayed product version equals the built Cloud source and that a pinned target succeeds, while a different marker fails. During the unequal-version rehearsal, explicitly advertise the actual Cloud value as the wrong marker. Exercise the Full Cloud target using the configured proxy's constructor and a local fixture as well as saved-upload compatibility through existing REST and MCP test paths.

### Automated verification

- [x] Run version-focused linked integration tests for `internal/console`, `internal/cloudbackend`, `internal/browserapi`, `internal/mcpadapter`, `internal/traceanalysis` and `internal/applicationclient`, passing unequal build flags as in the testing plan.
- [x] Run the existing target-context Playwright suite for the built standalone executable. It reports the expected product version and independent target compatibility. Full Cloud acceptance relies on its linked binary, asset manifest, and existing metadata and authorization paths.

### Optional developer checks

- The configured K3s Phase 1 live workload run remains outside routine verification. PR 2.5.11 owns live operator rehearsal and PR 2.5.17 owns the final candidate build proof.

## Phase 3 — Verify packages, skill, manual workflow and documentation

### Changes

- [x] In `platform/internal/agentskills/validate.go`, extend the runtime skill validator with an exact expected version and compare the typed manifest field while preserving shape and content rules. Update each caller and targeted fixture, including `runner.go`, `package.go`, `smoke.go` and their tests. Verify the canonical `platform/agent-skills/loomspan-console/SKILL.md` against `platform/VERSION`. Preserve its deployable bytes during packaging and the recorded historical replay package.
- [x] Update native package and smoke tests to prove archive names, sidecar layout and macOS plist version fields are driven by Cloud. In `macos_package.go`, keep Apple version fields on the numeric core even with `+` build metadata and assert the exact full value for `LoomspanProductVersion`. Verify native smoke compares exact, trimmed executable version output and exact skill marker and bytes. Preserve archive, checksum and signature checks.
- [x] In `.github/workflows/console-release.yml` keep `workflow_dispatch` and read-only operations. Export separate Cloud and verified Framework metadata in validation. If manual verification is run on a tag ref, pass `GITHUB_REF_NAME` to `cloud-version --expected-tag` via a safely quoted environment value. Pass Cloud to native package and smoke `--expected-version`, all output names, and checksum aggregation. Update `platform/internal/buildtool/projectdeclarations_test.go` to require this provenance and the tag-assertion behavior and keep the existing publication prohibition for this ticket.
- [x] Update `platform/README.md`, `platform/release/README.md` and the K3s build instructions. Explain Cloud snapshot/commit and release-tag identity, verified Framework input and exact compatibility, changing the canonical skill marker on a Cloud bump, and how a pin refresh verifies lock membership and refreshes affected current evaluation input hashes. Fix the missing migration handoff link to `ai/thoughts/tickets/PR-2.1.1-console-home.md#handoff-and-deferred-work`. Clarify `execution-engine/build-pinned.ps1` diagnostics if they still describe the POM as the Console release instead of Framework compatibility.

### Automated verification

- [x] In the isolated snapshot with Cloud `1.0.0-beta.11`, build both profiles via `go run ./internal/buildtool package --expected-version 1.0.0-beta.11` and `go run ./internal/buildtool build-cloud --expected-version 1.0.0-beta.11` from `platform/`. Smoke the current host archive with `go run ./internal/buildtool smoke --expected-version 1.0.0-beta.11 --archive dist/loomspan-console-1.0.0-beta.11-windows-x86_64.zip` on Windows, or the corresponding native target from the testing plan.
- [x] Build the pinned engine via `execution-engine/build-pinned.ps1` from local Framework Git objects, or independently verify an already available exact-pin receipt and wrapper against the lock. Require the proof's full Framework version and commit, wrapper digest and embedded starter match. The observed older local wrapper does not qualify. Keep the Cloud lock identical and leave the rehearsal version outside Git.

### Optional developer checks

- PR 2.5.9 owns the full native runner matrix and signing variants. PR 2.5.17 owns proof for the final release candidate. Record any local tool or native-platform check that could not run and its receiving ticket without reporting it as a pass.

## Test Strategy

Begin with a deterministic mismatched-skill package rejection. Verify literal sources and tag assertions, both output and compatibility paths with unequal linker values, the existing browser target fixture, and the canonical native build and smoke. Run the broadest safe module test from a clean local snapshot. A temporary source tree protects already generated artifacts and allows tamper cases, current native package smoke and deliberate unequal source versions without a Git commit, tag or publication. Use `PR-2.5.6-version-cloud-independently-testing.md` for controlled commands and exact exit conditions.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Independently verify Cloud reporting, artifacts and skill, the pinned starter and exact target match, and refusal of inconsistent tag/input | `platform/VERSION`, `cloud-version`, dual linker values, product/compatibility call sites, canonical skill and package verification | Unequal linked Go and browser tests, negative version and locked-input tests, both CLI outputs and asset manifest, native package and smoke with Cloud `1.0.0-beta.11`, and independently verified engine receipt using unchanged Framework source |
| Update version/workflow assertions, instructions, and the migration link | Manual workflow produces separate metadata. Cloud platform, native runtime and K3s instructions explain snapshots and pin refresh. The migration link points to the tracked handoff. | Workflow contract test, source-link existence check and docs reviewed against actual commands. |

## Risks and Rollback/Recovery

Keep tests for both possible value confusions. Treat the unchanged digest of `platform/framework-inputs.lock` and the two actual version outputs as rehearsal evidence. Pin verification stays strict even when only Cloud identity changes. To back out the development change, revert this ticket's coherent source and workflow changes together. There is no on-disk migration. Separation of runtime values retains existing artifact checks and permissions, so a Cloud-only version change does not invalidate valid saved trace data. PR 2.5.17 repeats verification with the final Framework release pin and rehashes current evaluation inputs only where producer bytes change.

## Implementation Decisions

- `readFrameworkPOMVersion` retains the existing literal POM handling and identifies its Framework ownership in both callers and validation errors. The Console product query reads `platform/VERSION` without materializing the pin. Production build and archive smoke still verify the full locked inputs.
- Archive smoke passes the verified Framework compatibility value to the extracted Console alongside `--version`. The Console treats it as an assertion and retains its product-only version output. This catches an archive built with the requested Cloud version against a different Framework version.
- The native build runs `go test -timeout=20m ./...`. The existing local Go and PowerShell installer fixtures took more than twelve minutes for PR 2.5.5 on Windows. The longer test deadline allows the same suite to run inside both canonical product builds.
- The existing browser shell and target-context fixtures share the Cloud version declaration for product assertions. The target-context fixture still reads the Framework compatibility marker from the locked producer trace.

## References

- [Ticket](../tickets/PR-2.5.6-version-cloud-independently.md) · [Research](../research/PR-2.5.6-version-cloud-independently.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md)
- [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Console profiles](../future/roadmap.md#console-deployment-profiles) · [Existing migration handoff](../tickets/PR-2.1.1-console-home.md#handoff-and-deferred-work)
- [Build phases](../../../platform/internal/buildtool/pipeline.go) · [Framework inputs](../../../platform/internal/buildtool/frameworkinputs.go) · [Engine build](../../../execution-engine/build-pinned.ps1) · [Manual package verification](../../../.github/workflows/console-release.yml)
