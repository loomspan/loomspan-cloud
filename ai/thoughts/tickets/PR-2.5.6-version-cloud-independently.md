# PR 2.5.6 — Release Cloud independently of its Framework pin

## Outcome

A Cloud-only fix can ship under a new version against the same tested Framework commit.

## Requirements

The first two tags happen to be v1.0.0-beta.10. Subsequent Cloud tags may advance for an installer-only fix while the tested Framework commit, POM version and compatibility value remain identical. Account for product identity in standalone Console, Full Cloud, build/link metadata, UI, filenames, native package checks and the runtime skill. PR 2.5.8 consumes that version for the installer CLI.

Keep the POM and Framework-owned Console and variable fixture corpora pinned as one verified unit. Console must still reject a target with a different consoleCompatibilityVersion. Both Cloud profiles continue to build from platform/. Preserve the standalone local security model and the Full Cloud application-scoped interfaces.

Update the missing handoff link and the Cloud build and release instructions when changing the product version source.

## Acceptance criteria

- [ ] Using a local unequal-version example, verify displayed/reported product versions, archive and skill metadata follow Cloud, while the engine starter and compatibility checks follow the locked Framework input. Exercise a matching target and a target advertising a different `consoleCompatibilityVersion`. Accept the former and reject the latter even when Cloud’s own product version differs from the Framework POM. Reject an inconsistent Cloud tag or a tampered Framework input.
- [ ] Update product-version and workflow assertions plus the Cloud build/release documentation to explain source versions, snapshots and pin refresh. Confirm the stale migration-handoff reference is replaced with a reachable source.

## Context

When a pin refresh changes fixture bytes, update and verify the Cloud-owned evaluation hashes against those bytes. Build, package and smoke-test a Cloud-only bump (for example Cloud beta.11 with Framework beta.10) without a new Maven publication.

Can start from the current local checkouts. [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Product identity currently crosses the build, target compatibility check and package metadata.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
