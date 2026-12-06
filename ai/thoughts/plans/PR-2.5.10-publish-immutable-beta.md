# Publish an immutable Cloud prerelease

## Overview

- Ticket [PR 2.5.10](../tickets/PR-2.5.10-publish-immutable-beta.md)
- Research [Publisher research](../research/PR-2.5.10-publish-immutable-beta.md)
- Outcome. A non-publishing run verifies the release inputs. During PR 2.5.19, the approved Cloud tag triggers a prerelease of those exact inputs and supports recovery of a partial upload.

## Current State

`8599392` is the Cloud baseline. Pending PR 2.5.11 changes and PR 2.5.13 artifacts belong to concurrent work. The current matrix verifies and retains the four native artifacts on supported runners, then rehashes their bytes. The Go tool verifies two workload OCI archives and embeds public index references in both installer bundles. Neither path selects an approved cross-run artifact set or persists publication identity. Retained Windows and Linux snapshot downloads, both installer bundles, both OCI archives and the earlier unequal-version Windows artifact are available. The actual Mac tarball and DMG remain a developer-approved post-phase check for PR 2.5.9. [Current workflow](../../../.github/workflows/console-release.yml) · [Bundle verifier](../../../platform/internal/buildtool/installer_bundles.go) · [Mac follow-up](../tickets/PR-2.5.9-package-native-console.md#post-phase-verification)

## Desired End State

Local verification ties one Cloud commit and non-snapshot prerelease version to the locked Framework commit, POM version, embedded starter digest, the two OCI indexes and their platform digests, and a fixed asset inventory. Maintainers can carry the proof and files from PR 2.5.17 to promotion without rebuilding. The public prerelease contains the four native downloads, both installer bundles and `SHA256SUMS`. Its notes show both source identities, both digest references, both unnotarized Mac downloads and the pre-v1 fresh-install and data policy. A partial run resumes only from the original approved set. A reused version with differing input, a changed remote tag or a conflicting upload fails before further promotion. [Phase 5 contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities) · [Exact-byte handoff](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md) · [Hosted promotion](../tickets/PR-2.5.19-verify-public-beta.md)

## Scope

### In scope

- Candidate receipt materialization, strict local verification, release notes and combined checksum generation.
- Non-publishing rehearsal, manual verification, protected tag-triggered publication, and tests of exact retries, conflicts and overlapping attempts.
- Build and verification documentation for staging, release and recovery.

### Out of scope

- GitHub or GHCR writes, public tags, source sync, package visibility changes or workflow dispatch during this ticket.
- Actual beta candidate native evidence for PR 2.5.17, native Arm acceptance for PR 2.5.18, and public execution and observation for PR 2.5.19.
- Product application operations across browser, REST and MCP. This work concerns release administration. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Active Project Guardrails

The Cloud design lens records no active guardrails. Preserve diagnostic and input fidelity, keep credentials inside their access boundaries, make the direct pre-release change, and retain exact files needed later. Remove ticket-owned scratch copies after their last verification use. [Platform instructions](../../../platform/AGENTS.md) · [Design lens](../design-lens.md)

## Impact and Risk Analysis

| Risk | Implementation control |
| --- | --- |
| A rebuilt candidate with the same version is mistaken for the approved bytes | Compute a canonical receipt from approved files after the Cloud commit exists. The protected annotated version tag binds the receipt SHA-256 and an authenticated staging-draft ID. |
| A partial release mixes candidates across separate systems | Inspect tag, release, assets and both registry tags before any mutation. Serialize production publishing per version. Record the receipt digest in the actual prerelease draft before registry writes. |
| A missing item hides a conflict elsewhere | Preflight the whole inventory. Rehash all six archives and both OCI tars, verify OCI closure, compare both installer bundles and inspect both remote tags and all assets. |
| A timeout or cancellation obscures the prior outcome | Re-read the exact affected object. Continue only from confirmed state and preserve successful uploads. |
| OCI tags exist while the repositories are private | Verify both workloads without credentials. Withhold release publication until both answer anonymously. |
| Manual inputs or a fork gain production rights | Keep manual jobs read-only. Restrict the write job to version-tag pushes in the canonical Cloud repository and the protected release environment. Isolate rehearsal from production credentials and recipients. |

## Implementation Approach

Use one candidate validator and one release state machine with small GitHub Releases and OCI adapters. The approved annotated version tag and the prerelease draft agree on the receipt digest. Tag protection rules prevent replacement before publication. GitHub immutable releases protect the public tag and release assets after publication. The OCI manifest-write API does not provide a portable create-only tag operation. Restrict version-tag writes in the two GHCR repositories to the serialized release path, and keep publisher operations create-or-compare. Both installer bundles consume digest-qualified references that select those indexes. [GitHub immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases) · [Workflow concurrency](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency) · [OCI manifest writes](https://github.com/opencontainers/distribution-spec/blob/main/spec.md#pushing-manifests)

Use a separate unpublished staging draft in the Cloud repository as the transport. During authorized PR 2.5.19, the operator stages the already verified local per-file bytes under a non-version placeholder name and records the draft's numeric ID. The approval tag identifies that exact draft and candidate digest. The actual release is a second, distinct draft for the version tag and contains only consumer assets. This uses existing repository access controls without a new storage service or privileged self-hosted runner. Document GitHub's per-asset size limit and preflight it before staging. Local verification uses isolated fixtures and untouched local archives. [GitHub draft access](https://docs.github.com/en/rest/releases/releases#list-releases) · [Release asset limits](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases#storage-and-bandwidth-quotas)

### Candidate identity

Define a deterministic, versioned `candidate.json` after the release candidate source commit exists. Include Cloud commit, version and tag, Framework commit and exact POM version, starter SHA-256, both canonical public refs and architecture-specific manifest/config mappings, and each staged file's basename, byte length and SHA-256 in sorted order. Hash the four Console archives, two installers, both OCI tars, `workload-images.json`, `pinned-framework.json` and generated `SHA256SUMS`. The latter names all six public archives. The approval tag authenticates `candidate.json` by its raw-byte SHA-256, so its inventory does not hash itself. Include both beta Mac signing observations. Render release notes deterministically from the receipt, with a machine-readable receipt-digest marker for retry.

### Hosted identity and retry

Use the annotated `v<VERSION>` as the sole approval ref. Require exactly one `Cloud-Candidate-SHA256` and one numeric `Cloud-Candidate-Draft-ID` in its annotation. Verify the live remote ref identifies the checked-out annotated tag object, its peeled commit matches the candidate and checkout, and both versions agree independently. Align every production write path on the exact version-ref concurrency group with cancellation disabled. Configure a tag ruleset that allows approved maintainers to create release tags and prevents updates and deletions. Restrict production writes to one protected GitHub environment. The tag binds complete bytes before the first write and actual-release draft notes record that identity before registry writes.

Read both remote version tags, prerelease metadata and all existing assets before mutation. A destination is missing only on a confirmed absence response. If an image tag exists, compare its raw index digest and both child manifests. If missing, copy the retained OCI archive with digest preservation, then re-read it. For every uploaded asset, compare name, size and SHA-256. If GitHub lacks a digest, hash authenticated download bytes. Refuse unexpected assets, wrong release type, wrong receipt marker or duplicate matching releases. An exact completed release returns success with zero mutations. A confirmed zero-byte `starter` asset from an interrupted request may be removed only from the matching private actual-release draft after rechecking its exact ID and state. Retry the same file after that placeholder is gone. Preserve any other ambiguous upload state for inspection. Before publication, recheck tag binding, both anonymous registry responses and all seven release assets. Publish the matching draft as a prerelease without setting it as latest. [GitHub asset upload and state](https://docs.github.com/en/rest/releases/assets) · [GitHub prerelease fields](https://docs.github.com/en/rest/releases/releases)

## Phase 1 — Verify candidate source, artifacts and metadata

### Changes

- [x] `platform/internal/buildtool/main.go` and new `release_candidate.go` — Add `release-candidate prepare --input-dir DIR --output NEW_DIR --expected-tag vVERSION` and `release-candidate verify --candidate-dir DIR --expected-tag vVERSION`. Resolve the Cloud commit and use clean source for candidate approval, `cloudVersionQuery` to check the exact canonical non-snapshot prerelease tag, and existing Framework verification for the pin and POM. Reject mismatched declared identities, unknown or duplicate receipt fields, missing or extra files, symlinks, unsafe basenames and duplicate names. Stage atomically in a new destination and emit the receipt digest and notes. Local rehearsal uses isolated Git sources and fixture tag state.
- [x] `platform/internal/buildtool/release_candidate.go`, `installer_bundles.go`, `workload_oci.go` — Reuse image receipt, file hash and OCI closure validation. Check the engine pin proof against the Framework and starter identities and check both installer targets and their common public refs against the verified OCI proof. Exercise linked defaults from actual bundles using the existing installer fixture. Reuse native sidecar and archive checks where applicable. Require six original archive files at prepare and rehash each file during verify. Native startup and signing evidence accompanies the approved candidate. The publisher verifies those bytes without attempting to execute a foreign binary.
- [x] `platform/internal/buildtool/release_candidate.go` — Generate combined sums and notes in deterministic order. Notes carry Cloud version and commit, separately tested Framework version and commit, both digest-qualified references, both unnotarized names, and explicit fresh-install and no data-preservation or migration guarantee between betas. Only the six fixed archive names plus `SHA256SUMS` become release assets.
- [x] `platform/internal/buildtool/release_candidate_test.go` — Cover complete-byte changes, independent versions, a stable receipt, both installer archives and unsafe input paths.

### Automated verification

- [x] `go -C platform test ./internal/buildtool -run '^TestReleaseCandidate' -count=1` — exact six-file, two-index and distinct-version contract.

### Optional developer checks

None. The physical macOS archives are a deferred required acceptance item.

## Phase 2 — Wire trusted byte promotion and repeatable recovery

### Changes

- [x] `platform/internal/buildtool/main.go` and new `release_publisher.go` — Add `publish-cloud` for the guarded workflow. Use the candidate verifier with the receipt digest from the live approved tag. Keep one preflight/promote/finalize state machine used with fake destinations in tests and real adapters in the production job. Confirm identities before the first write, after ambiguous outcomes, and immediately before publication.
- [x] `platform/internal/buildtool/release_github.go` — Implement Git ref and annotated tag lookup, authenticated staging-draft read by ID, paginated release and asset inspection, actual draft creation, exact asset upload without replacement, and publication against one verified release ID. Require the staging release to be an unpublished draft distinctly named for candidate transport. Use canonical GitHub API and upload hosts and authenticated asset endpoints with safe redirects. Use private temporary storage for staged input, discard it on return, and exclude the workflow token from redirected storage requests and receipts. The publishing job uses scoped `contents: write`. Test with a loopback HTTP server.
- [x] `platform/internal/buildtool/release_registry.go` — Use Skopeo on the Linux publisher for `copy --all --preserve-digests` from retained Buildx OCI tars to canonical version locators. Read raw manifests over the Registry API to verify the index and both children, including during retry. Continue on a missing destination only after an authenticated probe returns HTTP 404 with registry manifest-unknown or repository-unknown proof. Transport, permission and ambiguous errors fail closed. Restrict registry and token endpoints to the canonical HTTPS service, with separately injected loopback endpoints for tests. Use a temporary isolated auth file for Skopeo writes. Anonymous Registry API probes use a fresh credential-free client and obtain a scoped anonymous token only if required. Exercise local loopback copies with retained Buildx archives as an adapter gate. If the selected tool cannot preserve manifest bytes, fix the promotion adapter before reporting a successful copy.
- [x] `.github/workflows/console-release.yml` — Keep the manual native matrix and aggregate, gated on `workflow_dispatch`. Add a version-tag push event and one publishing job gated to that event in `loomspan/loomspan-cloud`. Use existing pinned checkout and Go actions, exact tag object checkout, a protected `cloud-release` environment, and per-version concurrency without cancellation. Keep default read permissions and grant `contents: write` and `packages: write` only to publishing. Use the existing hosted Framework materializer before promotion. Pass event values through step environment and validate the tag object as data.
- [x] `.github/scripts/materialize-framework-inputs.sh` — Keep production source fixed to the canonical Framework repository. Support an explicitly selected absolute local Git source in the rehearsal without the hosted credential. Use the same temporary bare repo and fetch the full pin with `--depth=1 --no-tags`, including for a local `file://` source. Verify the actual script and Git argv against a temporary repository with an untagged, unsynced commit.
- [x] `platform/internal/buildtool/release_publisher_test.go` and `projectdeclarations_test.go` — Cover partial state, immutable conflicts, overlapping candidate attempts, exact retry, authorization errors and workflow trigger, permission and concurrency boundaries. Preserve the current manual archive and aggregate-shell assertions.

### Automated verification

- [x] `go -C platform test ./internal/buildtool -run '^(TestReleasePublisher|TestConsoleWorkflows|TestHostedFrameworkFetch)' -count=1` — exact retry and workflow routing using local adapters and Git.

### Optional developer checks

None. Hosted pin reachability and real anonymous pulls are required public verification in PR 2.5.19.

## Phase 3 — Rehearse and document the handoff

### Changes

- [x] `platform/README.md` and `platform/release/README.md` — Document local verification and staged promotion. In the authorized release window, make the Framework commit reachable first, stage the exact verified files in the separate draft, retain the receipt digest, approve the annotated product tag and publish through the protected job. Document package visibility administration and retry with the same original tag and files. Document the repository tag rules, immutable release setting, environment requirements, authoritative GitHub draft identity and evidence preservation.
- [x] `ai/thoughts/plans/PR-2.5.10-publish-immutable-beta-testing.md` — Record actual retained hashes, fixture archive bytes, local receipt identity, exact fetch, interrupted and exact resumed call histories, and conflicts. Give PRs 2.5.17 and 2.5.19 the receipt format and actual-input requirements. Complete the local rehearsal with unequal versions and four full synthetic native archive files, plus complete installer and OCI test fixtures. Independently verify the real retained snapshot files and exercise retained Buildx bytes in a new loopback-only registry repository. Native macOS evidence and the genuine rehearsal carry forward under the [developer-approved deferral](../tickets/PR-2.5.10-publish-immutable-beta.md#developer-approved-rehearsal-deferral).
- [x] Remove unused task-created scratch trees, archive extractions, temporary credentials and explicitly owned loopback fixtures after their last verification use. Retain needed archives, receipts, checksums, OCI streams, and durable observations for PRs 2.5.17–19. Preserve PRs 2.5.11 and 2.5.13 work and shared caches.

### Automated verification

- [x] `go -C platform test ./internal/buildtool -count=1 -timeout=20m` — publisher and adjacent declaration, archive, pin and OCI coverage in an exact Framework snapshot.
- [x] `git diff --check` — no whitespace errors or unrelated diff attribution. Use the [testing plan](PR-2.5.10-publish-immutable-beta-testing.md) for executable fixture and loopback checks.

### Optional developer checks

None. External publication requires the separately authorized release window.

The checked items cover implementation and local verification. The developer approved independent review and a local implementation commit. Native macOS verification and the genuine rehearsal remain required for final candidate approval. [Observed local rehearsal](PR-2.5.10-publish-immutable-beta-testing.md#observed-local-rehearsal) · [Approved deferral](../tickets/PR-2.5.10-publish-immutable-beta.md#developer-approved-rehearsal-deferral)

- [ ] Before approving the PR 2.5.17 receipt, run the rehearsal with all six real archives and both OCI indexes from the same candidate. Include both verified native macOS archives and check that the two installer bundles name those indexes.
## Test Strategy

Demonstrate the missing publisher with a failing workflow test, then verify the candidate validator and state machine through deterministic fake responses. Exercise the real Bash fetch script with a disposable local Git repository and the selected OCI copy adapter against an isolated loopback registry using retained Buildx archives. Independently compare physical retained archives and keep missing native or hosted evidence tied to its receiving ticket.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Unequal Cloud and Framework versions, inconsistent metadata refusal, shared references | Candidate verification and release notes | Exact unequal fixture, mutated source cases, both unpacked bundles, matching notes |
| Partial retries preserve the same assets and tags under overlapping attempts | Protected annotated approval, per-ref concurrency, draft digest check, no-replacement state machine | Interrupted fixture, existing asset and index identities, overlap, ambiguous responses and changed-artifact refusals |
| Manual exact Framework fetch with an unsynced commit | Common hosted materialization script accepts explicit local rehearsal source | Bash invocation and Git argv transcript using an untagged local object |
| Anonymous distribution and canonical GHCR refs without public pushes | Fixed public refs, auth-free verification, loopback-only rehearsal | Local raw registry digest equality and anonymous probe fixtures, with actual GHCR observations assigned to PR 2.5.19 |

## Risks and Rollback/Recovery

Before public release, revert workflow changes as needed while retaining the verified receipt and archives. After approval, preserve mismatched destinations and identify the differing commit or SHA. For an unchanged candidate, retry the original tag and bytes against the same draft and indexes. Resolve provider visibility or transient access before trying again. If corrected source or artifacts change their byte identity, use a new Cloud version under the release contract. An approved draft or published release stays bound to its original identity. Actual native Mac archive evidence must accompany the candidate before the real publisher rehearsal passes.

## References

- [PR 2.5.10 ticket](../tickets/PR-2.5.10-publish-immutable-beta.md) · [Publisher research](../research/PR-2.5.10-publish-immutable-beta.md)
- [Phase 5 repository responsibilities and release order](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)
- [Current workflow](../../../.github/workflows/console-release.yml) · [Framework materialization](../../../.github/scripts/materialize-framework-inputs.sh) · [Installer reference verifier](../../../platform/internal/buildtool/installer_bundles.go)
- [GitHub release API](https://docs.github.com/en/rest/releases/releases) · [GitHub asset API](https://docs.github.com/en/rest/releases/assets) · [Immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases) · [Skopeo copy](https://github.com/podman-container-tools/skopeo/blob/main/docs/skopeo-copy.1.md)
