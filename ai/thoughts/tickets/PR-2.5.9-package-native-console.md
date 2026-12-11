# PR 2.5.9 — Verify standalone Console distributions for beta testers

## Outcome

Users receive standalone Console and its matching runtime skill in each supported native download.

## Requirements

The Windows executable remains a native standalone download. Include the full runtime skill in every Console distribution. The published skill source is platform/agent-skills/loomspan-console at the installed Console's Cloud tag. Show the Framework version tested for that release. Users can choose a download from this information without an automated newest-compatible selector.

Use the existing ad-hoc macOS packaging path for the beta. Defer Apple Developer ID signing and notarization until closer to v1. PR 2.5.9 validation requires no Apple credentials or signing tests. Identify both macOS downloads as unnotarized in the publisher handoff.

Produce the Windows x86-64 ZIP, Linux x86-64 tarball, macOS arm64 tarball and DMG, plus their checksums. Keep manual non-publishing verification available.

## Acceptance criteria

- [ ] Compare the complete packaged skill to its tagged-source candidate and validate each artifact against its checksum. Exercise the packaged executable's normal startup on its supported host.
- [ ] Verify the macOS tarball and DMG using the normal package checks and record their checksums. Identify both as unnotarized for PR 2.5.10.

## Context

Verify the exact four distribution formats and checksum entries. Hand the actual macOS signing and notarization status to PR 2.5.10, which verifies the label beside the download. PR 2.5.9 can finish before the publisher exists.

Depends on [PR 2.5.6](PR-2.5.6-version-cloud-independently.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Package startup and checksum verification cover four distribution formats across three host platforms.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

## Post-phase verification

The developer approved committing the reviewed local implementation with native macOS verification deferred. Windows x86-64 and Linux x86-64 artifact checks ran locally. After sync, run **Console Native Package Verification** on the candidate branch before publishing. The manually dispatched workflow uses a macOS arm64 runner and produces workflow artifacts. Record the actual tarball and DMG checksums, exact packaged skill and linked versions, successful startup from both formats, and ad-hoc signing and unnotarized status. Carry the native artifacts and evidence into the publisher rehearsal and final candidate verification. [Testing evidence](https://github.com/loomspan/loomspan-cloud/blob/acb41bc3cb225b8b5a82de86f3eecf45288f3abd/ai/thoughts/plans/PR-2.5.9-package-native-console-testing.md#native-artifact-handoff)
