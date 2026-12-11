# PR 2.5.17 — Build the Cloud beta.10 candidate from the final Framework pin

## Outcome

The beta candidate can be built from local commits and tied to the exact Framework release source.

## Requirements

Set Cloud release metadata to `1.0.0-beta.10`, regenerate `platform/framework-inputs.lock` against the exact local Framework release-source commit from PR 2.5.16, and refresh the affected skill metadata and evaluation fixture hashes. The developer commits the changed inputs locally. Use that actual Cloud commit as the candidate identity for native verification and public tagging. Verify the POM and both corpus digests together, the byte identity of the starter embedded in the wrapper, and both profiles' build and diagnostic behavior. Local production of release candidates must not depend on fetching an unsynced public tag.

Hand the same verified files and image index/manifest digests to the Arm rehearsal and later public release. Distinguish evidence for the local build from actual hosted CI fetching the synced Framework commit. A subsequently changed candidate invalidates evidence for the changed artifact.

A working-tree rehearsal can precede the developer’s local commit. Bind the verified artifacts to the actual candidate commit after it exists, at the latest before PR 2.5.18 accepts them. Keep this evidence outside the source commit it identifies.

## Acceptance criteria

- [x] Tie the built artifacts to the final local source revisions. Record Cloud and Framework versions, Framework commit, both image indexes and platform entries, installer and native checksums, and actual macOS signing status. Verify the earlier independent-version rehearsal still applies.
- [x] Open a known run via standalone Console against the matching pinned target. Verify incompatible targets are rejected and Full Cloud browser diagnostics work through the signed-in application scope. Record which exact installer and workload images PR 2.5.18 will check locally.

## Context

Keep the verified artifact bytes available to PRs 2.5.18 and 2.5.19, including both installer bundles and the native archives. If a later local commit changes an artifact, rerun its affected checks and bind the final receipt to that commit before public tagging.

Depends on [PR 2.5.6](PR-2.5.6-version-cloud-independently.md), [PR 2.5.7](PR-2.5.7-build-multiarch-images.md), [PR 2.5.8](PR-2.5.8-bundle-linux-installers.md), [PR 2.5.9](PR-2.5.9-package-native-console.md), [PR 2.5.10](PR-2.5.10-publish-immutable-beta.md), [PR 2.5.11](PR-2.5.11-verify-installer-cutover.md), [PR 2.5.15](PR-2.5.15-redirect-downstream-consumers.md), [PR 2.5.16](PR-2.5.16-prepare-framework-beta.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Final integration joins the independent builds, version markers, fixture inputs and release pipeline.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

## Developer-approved verification deferral

The developer approved completing local review and committing the Cloud candidate source while deferring native macOS verification to a manual GitHub Actions run after Phase 5 local work. The developer later authorized syncing the two exact source commits and completing verification. The six-archive receipt is bound to the candidate source and recorded separately. [Hosted verification and receipt](https://github.com/loomspan/loomspan-cloud/blob/acb41bc3cb225b8b5a82de86f3eecf45288f3abd/ai/thoughts/plans/PR-2.5.17-pin-cloud-beta-candidate-testing.md#hosted-verification-and-final-receipt)
