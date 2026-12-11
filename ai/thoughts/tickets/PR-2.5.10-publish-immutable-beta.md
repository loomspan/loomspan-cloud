# PR 2.5.10 — Publish a complete, retryable Cloud prerelease

## Outcome

Testers can obtain one identifiable set of packages and images for each public Cloud version.

## Requirements

Implement and rehearse the publisher locally in this ticket. When the later authorized release runs for Cloud tag `v1.0.0-beta.10`, the publisher must produce a public GitHub prerelease. Its asset inventory consists of Windows x86-64 ZIP, Linux x86-64 tarball, macOS arm64 tarball and DMG for Console, plus both Linux installer bundles and the verified checksums. Release notes identify the tested Framework POM version and commit separately from the Cloud version, link the two GHCR index digests, label unnotarized macOS downloads, and explain that installations and data are disposable until v1.

A manual rehearsal must work before either repo is synced. Record the verified candidate files and index identities for promotion. A retry may fill in a missing upload from those exact bytes. A reused version cannot acquire a replacement Git commit, image index or release asset, including during overlapping attempts.

Extend the existing Cloud Console workflow to support tag-triggered publication and manual verification. Both workload packages must be public under ghcr.io/loomspan/.

## Acceptance criteria

- [ ] Rehearse with a Cloud version different from the locked Framework version. Accept the correct pairing, reject inconsistent source metadata and confirm the resulting page and both bundles identify the same two indexes.
- [ ] With a partial release, show exact retries preserve uploaded assets and tags, and that one changed archive or image digest prevents a conflicting publication. Include the complete native archives, not just checksum sidecars, in verification.
- [ ] Rehearse exact-commit acquisition against a local Git source containing the unsynced Framework commit. Verify the workflow requests that commit. PR 2.5.19 owns observing the real hosted fetch and anonymous GHCR pulls after sync.
- [ ] A release rehearsal verifies both the default public GHCR references and anonymous distribution requirements without pushing candidate tags to public destinations.

## Context

The release page must explicitly say new pre-v1 versions can require a fresh install and provide no migration or data-preservation guarantee across betas. Stable promotion is a later decision. PRs 2.5.17 and 2.5.18 supply candidate identity and local Arm check results, including any hardware-dependent checks deferred before the operator tags Cloud. PR 2.5.19 owns public execution and verification.

Depends on [PR 2.5.7](PR-2.5.7-build-multiarch-images.md), [PR 2.5.8](PR-2.5.8-bundle-linux-installers.md), [PR 2.5.9](PR-2.5.9-package-native-console.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Publication across GitHub and registries requires partial-failure and provenance guarantees.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

## Developer-approved rehearsal deferral

The developer approved independent review and a local implementation commit with the genuine six-archive rehearsal deferred to the macOS follow-up. Preserve the requirement to run the full rehearsal before final candidate approval. Use all six real archives and both workload indexes from the same candidate, with both installer bundles referencing those indexes. Use the genuine macOS tarball and DMG from the native verification workflow. PR 2.5.17 must record that evidence for the final receipt. [Local rehearsal](https://github.com/loomspan/loomspan-cloud/blob/acb41bc3cb225b8b5a82de86f3eecf45288f3abd/ai/thoughts/plans/PR-2.5.10-publish-immutable-beta-testing.md#observed-local-rehearsal) · [Native follow-up](PR-2.5.9-package-native-console.md#post-phase-verification)
