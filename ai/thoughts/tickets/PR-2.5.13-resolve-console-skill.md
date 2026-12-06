# PR 2.5.13 — Install Console guidance from its owning Cloud version

## Outcome

Developers can use the skill in a Console download or separately install the exact same skill from Cloud.

## Requirements

Update the simulated source trees and skill-install contract tests along with the Framework skills. In the release case, resolve the skill at platform/agent-skills/loomspan-console/ from the installed Console version's Cloud tag. In the snapshot case, resolve an immutable Cloud commit and verify its Framework pin and skill marker. Keep the Framework and Sidecar components' existing resolution rules.

For beta, publish the tested Framework version so a human can select a Console release. The shipped package already includes its matching skill. Update Framework setup, index and maintainer release docs to explain ownership while preserving instructions for enabling and authenticating the Java target.

If only the Framework version is known, direct the user to the tested Framework version listed on each Cloud release so they can choose a download. Do not infer a Cloud version, search for a newest-compatible release, or fall back to Framework’s deleted skill path.

## Acceptance criteria

- [ ] Use separate local Cloud and Framework sources with different product versions. Verify the bundled skill and a separately installed skill from the chosen Cloud revision agree, and that an incomplete or mismatched skill source fails before host installation.
- [ ] Resolve a snapshot to one Cloud commit, and check active install examples plus their contract fixtures no longer use the old Framework module path or infer a Cloud tag from a Framework version.

## Context

Update `agent-skills/loomspan-install/SKILL.md`, the root router and relevant `loomspan-docs` references, `scripts/tests` skill-install fixtures, and setup and maintainer guidance. Keep the existing installer’s refusal to install a mismatched component marker. Verify its outcome from a clean sample project.

Depends on [PR 2.5.6](PR-2.5.6-version-cloud-independently.md), [PR 2.5.9](PR-2.5.9-package-native-console.md), [PR 2.5.12](PR-2.5.12-preserve-framework-checks.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Skill resolution is a cross-repository version and installation contract.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
