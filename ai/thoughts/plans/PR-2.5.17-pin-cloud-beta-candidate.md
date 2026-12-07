# Cloud beta.10 candidate implementation plan

## Overview

- Ticket [PR 2.5.17](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md)
- Research [exact Framework inputs and candidate verification](../research/PR-2.5.17-pin-cloud-beta-candidate.md)
- Outcome. Build and verify Cloud beta.10 from the exact local Framework release source and retain the files that PRs 2.5.18 and 2.5.19 will use.

## Current State

Cloud started from clean `5b09cabadc58a39fe5b140b80bd5104d071a0f65`. Its product, skill and engine Maven default identified beta.10-SNAPSHOT. Its Framework input lock selected `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The Framework release source is `a46d1f65a5f4d0f5683fd444845e18db976a7927`, tree `d3bd3b3e423b98df26292240d140a591175629a0`. The pin change replaces the POM and changes 80 Console fixture blobs across an unchanged 233-path inventory. The variable corpus remains byte-identical. Four changed Framework trace hashes appear in the active evaluation manifest and six case files. [Input lock tool](../../../platform/internal/buildtool/frameworkinputs.go) · [Current evaluation packaging](../../../platform/agent-evals/README.md)

`realRunner.run` independently links Cloud and Framework versions. `build-pinned.ps1` verifies the Framework POM bytes, builds the starter from its local commit and compares the nested wrapper starter with that locally built JAR. `readCandidateSource` resolves a clean Cloud Git revision and verifies the locked Framework input. `release-candidate prepare` validates a flat set with six real archives, six sidecars, both OCI tars and both receipts. The earlier snapshot artifacts and lack of native macOS results constrained the initial local verification. [Go build](../../../platform/internal/buildtool/runner.go) · [Wrapper build](../../../execution-engine/build-pinned.ps1) · [Candidate verification](../../../platform/internal/buildtool/release_candidate.go)

## Desired End State

Both profile binaries and the matching packaged skill report Cloud beta.10. Compatibility comes from the exact Framework pin and accepts a matching target and rejects an incompatible target. Full Cloud diagnostics apply the selected application's permissions in the signed-in browser and through the shared REST and MCP operations. The release archive and OCI receipt identify the actual Cloud candidate commit and exact Framework source. The native receipts record observed signing status and the Arm check uses the retained candidate installer and image digests. [Deployment profiles](../future/roadmap.md#console-deployment-profiles) · [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces)

## Scope

### In scope

- Cloud version, skill version, Framework lock, wrapper Maven default, current evaluation hash references and fixture-bound tests.
- Exact local acquisition, all available builds and artifact proofs, diagnostics in both profiles and candidate identity handoff.
- Native macOS arm64 tarball and DMG smoke and signing observations and the six-archive prerelease rehearsal when its inputs exist.

### Out of scope

- Framework source changes, deployment behavior changes and compatibility shims.
- PR 2.5.18 hardware validation and PR 2.5.19 Framework publication, hosted pin fetch, public Cloud tag, release, anonymous GHCR verification and externally configured sign-in.

## Active Project Guardrails

None recorded in the design lens. Phase 5 governs separate Cloud and Framework version sources, exact target compatibility, disposable tester data and the release sequence. Verification initially used local Git objects and commits. The developer later authorized syncing the exact candidates for hosted verification. [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md)

## Impact and Risk Analysis

- Updating the Go version marker alone leaves stale trace hashes, wrapper dependencies or a stale packaged skill. Verify each consumer through its existing owner.
- Digests can agree across name or platform checks while input provenance differs. Establish exact source, nested starter bytes and source-to-archive payload checks before recording download or image identities.
- Go VCS metadata and generated assets can differ across builds. A scratch commit supplies reproducible working-tree evidence. Record its exact tree and revision and inspect embedded VCS metadata before treating its artifacts as eligible for the actual source commit.
- Browser evidence must use the real diagnostic operations. Local signed sessions require disposable PostgreSQL and the pinned Java wrapper. Registry rehearsal requires a dedicated loopback fixture and can temporarily duplicate OCI data.

## Implementation Approach

Use existing release input, linker, Maven, packaging and receipt entry points. Change the default Framework dependency coordinate in `execution-engine/pom.xml` to match the lock. Preserve the wrapper script's explicit pin-derived override and isolated build from local source. Derive checks that consume current producer fixtures from the relevant materialized marker when an existing per-package helper provides it or a shared fixture reader is justified by repeated uses. In a test intentionally converting a producer fixture to a synthetic marker, replace the exact header field and fail if the expected source field is missing. Keep fixture condition setup local to tests, including explicit synthetic and historical snapshot versions. The following phases distinguish runnable local commands from required native inputs.

## Phase 1: Update and verify release inputs

### Changes

- [x] Change `platform/VERSION` and `metadata.loomspan-version` in `platform/agent-skills/loomspan-console/SKILL.md` to `1.0.0-beta.10`. Set `loomspan.version` in `execution-engine/pom.xml` to the matching release coordinate.
- [x] Generate `platform/framework-inputs.lock` with `framework-inputs lock --source $frameworkSource --commit a46d1f65a5f4d0f5683fd444845e18db976a7927`. Capture canonical generator output with UTF-8 and LF and validate it before replacing the lock. From exact blobs, independently compare the full map and POM and corpus summary digests recorded in research.
- [x] Refresh `platform/agent-evals/fixtures.json` and `platform/agent-evals/cases/{bounded,finalized,imported}-{skill-assisted,tools-only}.json` for the four traces listed in research. Match both bytes and manifest-to-case references. Retain the archived replay package, records and Cloud-owned fixture bytes.
- [x] Check fixture-bound version arguments in `platform/internal/agenteval/server_test.go`, current trace rewrites in `platform/internal/mcpadapter/{trace_semantic_fixtures,executor_diagnostics}_test.go`, and the `savedUploadFixtureBytesForVersion`, MCP saved-upload fixture and startup fixture in `platform/internal/cloudbackend`. The canonical Go suite also identified current fixture consumers in `browserapi`, `console` and `savedupload`. They use the same test-only Framework fixture reader. Keep the intentionally pinned baseline in `TestNamespaceDrainPinnedBaselineMissingField`, synthetic version tests and published history as their own cases.

### Automated verification

- [x] Run `go -C platform run ./internal/buildtool cloud-version --expected-tag v1.0.0-beta.10`, then `framework-inputs materialize --source $frameworkSource`, `framework-inputs verify`, `framework-inputs version` and `framework-inputs commit` using the same entry point. Require both version flags to resolve beta.10 and the full pin to resolve to `a46d1f65a5f4d0f5683fd444845e18db976a7927`.
- [x] Run `go -C platform run ./internal/buildtool agent-eval verify-replay --results agent-evals/results/2026-09-05` and the focused Go packages from the testing plan. Rehearse workflow pin acquisition with `bash ../.github/scripts/materialize-framework-inputs.sh --local-source "$frameworkSource"` under `platform/` with a private `RUNNER_TEMP` and the Framework read token unset.

### Optional developer checks

None.

## Phase 2: Build and exercise both profiles and the wrapper

### Changes

- [x] Use the current controlled source tree and canonical `realRunner.run` for the standalone `build` and for `build-cloud --linux-images`. Run the actual Linux amd64 Full Cloud executable on its native host to verify the Full Cloud profile. For a clean Git rehearsal, copy only ticket source inputs into an isolated local repository based on the same baseline and report its Git tree and scratch revision. Prefer a single native source location per OS with equivalent tracked trees and pin. Keep the staging branch and index of the user's source checkout untouched.
- [x] Run `execution-engine/build-pinned.ps1` with the absolute local Framework checkout. Capture `execution-engine/target/pinned-framework.json` and the exact wrapper hash. Verify the same wrapper is exercised by the signed browser and included unmodified in both image payloads.
- [x] Run the standalone known-run smoke and Playwright mismatch case against the built executable. Run the signed Full Cloud Go, PostgreSQL, Java and browser scenario and record publication, a selected known run, the Manager diagnostics outcome and Caller access boundaries. Check the build and version changes against the previously verified unequal-version test. Repeat the unequal-version scenario in an isolated Cloud-only rehearsal if the smoke paths or separate link inputs changed.

### Automated verification

- [x] Run `go -C platform run ./internal/buildtool build --expected-version 1.0.0-beta.10` and `build-cloud --expected-version 1.0.0-beta.10 --linux-images` through the same buildtool. Observe product/version output and embedded assets from the produced native binaries.
- [x] Run `pwsh -NoProfile -File ./execution-engine/build-pinned.ps1 -FrameworkSource $frameworkSource`, the standalone browser smoke and exact signed integration commands from the testing plan. Each opt-in test must execute and report its expected checks.

### Optional developer checks

None.

## Phase 3: Assemble and verify candidate artifacts

### Changes

- [x] Build both workload indexes from the freshly linked Linux executables and the verified wrapper. Verify registry-to-OCI digest and executable payload identity for both architectures. Build both installer bundles from that verified workload receipt. Verify embedded defaults, actual executable architectures, archive digests and common payloads.
- [x] Create and smoke the exact Windows x64 and Linux x64 native packages on their supported hosts. Use existing retained-file validation across those four real archives. Verify the exact workload copies with pinned Skopeo in a disposable loopback registry. Retain the verified files and concise receipts needed to resume. Record native package skill and payload evidence.
- [x] On native macOS arm64 use the same canonical package path, keep the tarball and DMG and individual sidecars, and run both native smokes. Record actual app signature, DMG signature and notarization observations. The beta contract calls for an ad-hoc signed app inside each package, an unsigned DMG container and unnotarized downloads.
- [x] Finish candidate approval once the source has passed review, the actual local Cloud candidate commit exists and all six genuine archive pairs are available. Compare its tree with rehearsal inputs and use the actual checkout for final provenance. Inspect `go version -m` where applicable and rebuild and reverify any artifact whose embedded provenance or input changed. Keep `candidate.json`, verified archive checksums, native receipts and OCI identities outside the source commit they identify. Retain the exact verified Arm64 bundle, both workloads with both platform entries, and the complete promotion input set.

### Automated verification

- [x] Run `workload-images`, `installer-bundles`, both local `package` and `smoke` runs, and `TestReleaseCandidateRetainedFiles` as specified in the testing plan. Require recorded actual local file SHA-256s and both workloads' verified OCI index and platform references.
- [x] On native macOS run `go run ./internal/buildtool package --expected-version 1.0.0-beta.10` and `go run ./internal/buildtool smoke --expected-version 1.0.0-beta.10 --archive "$archive"` for each format from `platform/`. With the actual clean Cloud commit and all files, run `release-candidate prepare` and `release-candidate verify` against the flat set and `v1.0.0-beta.10`. Require receipt consistency and all six real checksum lines before PR 2.5.18 final acceptance.

### Optional developer checks

None. Native macOS and the six genuine archives are required. PR 2.5.19 owns the separately authorized public steps.

## Test Strategy

Use the existing agent evaluation and Go fixture tests, canonical checked profile builds, native package smoke, signed browser checks, exact Java output verification and existing workload and release verifiers. Keep signing and actual archives tied to their observed host and source. The testing plan names the runnable commands and gates.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Both version identities and final source revision | Cloud VERSION and skill, generated Framework lock, wrapper POM and exact source script | Independent blob inventory, POM/corpus digests, exact wrapper receipt, isolated checkout tree and actual clean commit comparison |
| Workload bytes and platform identities, installer and native checksums, signing | Existing workload, installer, native package and candidate builders | Both OCI indexes and child entries, archive sidecars, four native smokes and observed Mac signing status, final six-archive receipt |
| Earlier independent-version rehearsal applies | Independently linked product/Framework inputs and separate skill version check | Review PR 2.5.6's actual unequal-version results and affected code, test exact published inputs and mismatch through the built app |
| Standalone known run and incompatible-target rejection | Paired browser, exact target protocol, Framework source fixture | Actual pinned Framework JVM smoke and focused mismatch Playwright test |
| Signed Full Cloud application diagnostics | Existing signed integration and shared REST/MCP operations | Maintained Go/PostgreSQL/Java/Chromium fixture with permitted scoped Manager run and Caller access boundaries |
| Exact PR 2.5.18 input handoff | Verified installer, both OCI receipts, actual candidate receipt | Arm64 archive SHA-256, both canonical GHCR index and arm64 child digests, retained paths and local override digest equivalence |

## Risks and Rollback/Recovery

Use a private scratch root, unique output child directories and a read-only inventory of older artifacts. Confirm free space before builds and after Windows/Linux packaging and OCI creation. The prior two OCI exports used roughly 467 MiB together before registry layers and intermediate build caches. Allow several additional GiB for dependency and build cache growth. Reuse healthy existing PR-scoped infrastructure when it can be isolated and release checks can start with empty version tags. Prefer new private fixtures when ownership is unclear. Clear credential files, test containers, extraction trees and failed/unneeded outputs owned by this run after resolving their paths. Retain the exact handoff artifacts and relevant older comparison evidence. Recover from a partial build using a fresh output directory with the same verified sources. At the native Mac gate record the remaining commands, exact reasons and owner, then leave the incomplete ticket and its verified local evidence for resumption.

## Implementation handoff

The verified Cloud source is commit `980a1593f9f763367f57fd16318ad20de40d6404`. Hosted pin acquisition, native Mac smoke and signing observations, and final verification of all six real archives passed. The receipt at `platform/dist/p2517-final/approved-candidate/candidate.json` has SHA-256 `eb9a9ec09830ba8bc73aef7ba1dd1b6f3ab6889e3ea98054245e6c8d785e11b9`. PR 2.5.18 compared its Arm64 evidence with that receipt. [Developer decision](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md#developer-approved-verification-deferral) · [Hosted verification and receipt](PR-2.5.17-pin-cloud-beta-candidate-testing.md#hosted-verification-and-final-receipt)

## References

- [Testing plan](PR-2.5.17-pin-cloud-beta-candidate-testing.md) · [Local build and promotion runbook](../../../platform/README.md#cloud-prerelease-promotion)
- [Native Mac deferral](../tickets/PR-2.5.9-package-native-console.md#post-phase-verification) · [Six-archive deferral](../tickets/PR-2.5.10-publish-immutable-beta.md#developer-approved-rehearsal-deferral)
- [Earlier independent-version rehearsal](PR-2.5.6-version-cloud-independently-testing.md#implementation-verification) · [Arm handoff](../tickets/PR-2.5.18-verify-native-arm-beta.md) · [Authorized public release](../tickets/PR-2.5.19-verify-public-beta.md)
