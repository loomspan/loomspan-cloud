# PR 2.5.9 — Verify standalone Console distributions for beta testers

## Outcome

Users receive standalone Console and its matching runtime skill in each supported native download.

## Requirements

The Windows executable remains a native standalone download. Include the full runtime skill in every Console distribution. The published skill source is platform/agent-skills/loomspan-console at the installed Console's Cloud tag. Show the Framework version tested for that release. Users can choose a download from this information without an automated newest-compatible selector.

Keep the existing beta macOS paths. A release with no Apple credentials may ship verified ad-hoc-signed/unnotarized artifacts. Incomplete credentials or a failed signing operation are different from a successful signed release. Pass the actual resulting status to the publisher for display beside the macOS downloads.

Produce the Windows x86-64 ZIP, Linux x86-64 tarball, macOS arm64 tarball and DMG, plus their checksums. Keep manual non-publishing verification available.

## Acceptance criteria

- [ ] Compare the complete packaged skill to its tagged-source candidate and validate each artifact against its checksum. Exercise the packaged executable's normal startup on its supported host.
- [ ] Capture verification evidence for the credentials-absent macOS package and, when configured, the signing/notarization results. The information handed to PR 2.5.10 identifies which artifacts were actually notarized.

## Context

Verify the exact four distribution formats and checksum entries. Hand the actual macOS signing and notarization status to PR 2.5.10, which verifies the label beside the download. PR 2.5.9 can finish before the publisher exists.

Depends on [PR 2.5.6](PR-2.5.6-version-cloud-independently.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Native packaging spans signing credentials, several hosts and distribution integrity.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
