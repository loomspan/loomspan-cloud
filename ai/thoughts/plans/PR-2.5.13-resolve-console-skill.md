# Console skill source resolution implementation plan

## Overview

- Ticket [PR 2.5.13](../tickets/PR-2.5.13-resolve-console-skill.md)
- Research [Console skill source resolution](../research/PR-2.5.13-resolve-console-skill.md)
- Outcome. An installed standalone Console's package supplies its complete matching skill. A separate installation resolves the same complete folder from the exact Cloud release or verified snapshot commit.

## Current State

Framework `main` is clean at `4d6d2e59da70f81ece87970d838fb0d738d50178`. Its Markdown installer selects Java or Sidecar, reads the exact Framework version, and currently selects the Console marker and folder from that version in Framework. The root Python tests check source and fixture integrity. The separate replay reads the actual instructions and simulates host calls. [Installer](../../../../loomspan-framework/agent-skills/loomspan-install/SKILL.md) · [Framework contract tests](../../../../loomspan-framework/scripts/tests/test_skill_install_contract.py) · [Replay protocol](../../../../loomspan-framework/scripts/tests/fixtures/skill-install/README.md)

Cloud `8599392b28c6daecdf28e0395113819fb7e50acd` packages the complete six-file skill from its canonical path. `platform/VERSION` defines Cloud product identity, while `platform/framework-inputs.lock` selects the Framework build dependency by commit and file digests. The lock pins Framework `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, earlier than the Framework guidance worktree. Cloud's pending PR 2.5.11 modifications and evidence are independent. [Cloud version and build contract](../../../platform/README.md#cloud-and-framework-versions) · [Package source](../../../platform/internal/buildtool/package.go) · [Framework pin](../../../platform/framework-inputs.lock)

## Desired End State

The instruction-only resolver identifies Console separately on both the Java and Sidecar paths. The packaged skill can be installed through the host as a complete folder. For separate release installation, installed Console product version `X` selects official Cloud tag `vX`, and the host validates `platform/VERSION` plus the complete canonical skill at one resolved revision. For separate snapshot installation, the host resolves provenance tied to the build to one immutable Cloud commit and verifies the exact product version, lock-selected Framework commit and POM version/digest, and complete skill at that revision.

With only the Framework version, the resolver directs users to the tested Framework version on the Cloud release pages and asks for their Console choice before installing a complete set. A snapshot version alone cannot establish its Cloud commit. Missing resources, inconsistent markers or source evidence, and unresolved selections stop the requested set before host writes. The router recommends using the packaged skill or the version-specific install guidance when unavailable. [Phase 5 product and source contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here)

## Scope

### In scope

- Framework instruction-only installation, the router, relevant docs skill references, Framework setup and documentation indexes, and maintainer guidance.
- Local fixture sources, scenarios, rubric, root contract tests, blind host replay, and byte comparison using actual Cloud packages and Git objects.

### Out of scope

- Console executable flags, archive schema, producer fixtures, Framework runtime behavior, and application Browser, REST or MCP contracts. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- Legacy tree and publisher removal in PR 2.5.14, active downstream consumer edits in PR 2.5.15, public verification in PR 2.5.19, and the developer-approved macOS follow-up. [Retirement](../tickets/PR-2.5.14-retire-framework-console.md) · [Consumers](../tickets/PR-2.5.15-redirect-downstream-consumers.md) · [Public verification](../tickets/PR-2.5.19-verify-public-beta.md) · [Native package follow-up](../tickets/PR-2.5.9-package-native-console.md#post-phase-verification)

## Active Project Guardrails

The Cloud design lens records none. Framework `AGENTS.md` preserves diagnostic and content fidelity and limits supported Java surface changes. This ticket only updates guidance and test fixtures. Keep the existing host scope and authorization rules, Java target security and exact `consoleCompatibilityVersion` checks. The developer authorized direct breaking cutover, local commits after review, and cleanup of unused task-created verification artifacts. [Framework instructions](../../../../loomspan-framework/AGENTS.md) · [Console deployment profiles](../future/roadmap.md#console-deployment-profiles)

## Impact and Risk Analysis

| Risk | Planned control |
| --- | --- |
| Initially equal product versions hide selection from the wrong source | Test asymmetric real Cloud/Framework versions and a synthetic release case with different values on both Java and Sidecar paths. |
| An unchanged snapshot version spans different commits | Obtain build-linked revision evidence, resolve once, verify the committed lock's exact Framework object and POM bytes, and use the same Cloud commit for every skill resource. Replay a changed alias and missing provenance. |
| A complete-looking manifest causes premature host writes | Verify exact name, `console` component, Cloud product marker and complete required resources before the whole requested set can write. Replay deleted and mismatched sources with zero writes. |
| A Markdown fixture test verifies data but misses behavior | Run root executable tests for fixture integrity, a blind evaluator for ordered host actions from the actual candidate Markdown, and independent real archive/source comparison. |

## Implementation Approach

The existing Markdown skill remains the single selection and host-write authority. The router and setup guidance point to it for exact source selection. Keep the verified archive path and exact Cloud Git source path as the existing host's folder inputs. Release lookup uses the Console executable's `--version` or the equivalent exact product version from the identified installed package. Snapshot provenance comes from the run's supplied/recorded Cloud source revision or an explicit known source ref tied to that build, resolved once to an immutable commit. A version string, a moving ref without build evidence, and the Framework repository's current POM are insufficient snapshot provenance. The existing Console binary does not need a commit-reporting feature for the resolver to request the missing source evidence.

Verify snapshot lock provenance by reading `commit` and `files["pom.xml"]` at that Cloud object, retrieving the root POM at the exact official Framework object, validating the POM hash and reading its direct project version. Existing Cloud build tooling may perform the equivalent verification when an applicable local checkout is already available. Keep the Console product marker independent of the lock-derived Framework compatibility version. Check a known target against its exact Framework compatibility value under the existing contract. Report unavailable compatibility evidence faithfully. Hosted release metadata is how users select a compatible package from a Framework-only starting point. It does not supply an automatically selected Cloud version. [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here) · [Cloud materializer](../../../platform/internal/buildtool/frameworkinputs.go) · [Exact target compatibility](../future/roadmap.md#console-deployment-profiles)

## Phase 1 — Move the installer and router to Cloud provenance

### Changes

- [x] In Framework `agent-skills/loomspan-install/SKILL.md`, add independent Console version/provenance to component selection, add `https://github.com/loomspan/loomspan-cloud` as its official source, and change the source table to `platform/agent-skills/loomspan-console/` with `console / selected Console product version`. Document the package folder `skills/loomspan-console/`, the exact Cloud `vX` release rule verified with `platform/VERSION`, the immutable snapshot rule with pin evidence, the Framework-only prompt, and the complete-set refusal conditions. Preserve the existing prompt for unresolved Java/Sidecar/SDK, exact owner markers, unsupported host refusal and authorized host installation flow. Remove the old Framework Console source assumption while preserving the separate legacy-name collision behavior for already installed `loomspan`.
- [x] In Framework `agent-skills/loomspan/SKILL.md`, identify the runtime specialist by the installed Console version, route a missing specialist to the skill in the Console download or `loomspan-install` on request, and keep the focused routing/read-only tools boundary.
- [x] In Framework `agent-skills/loomspan-docs/SKILL.md` and `agent-skills/loomspan-docs/references/java-api/compatibility-and-boundaries.md`, point runtime users to matching Cloud guidance and distinguish exact Framework compatibility from the independently versioned Console product. Preserve the established dual `development` compatibility exception in that reference.

### Automated verification

- [x] From Framework, `python -m unittest discover -s scripts/tests -p test_skill_install_contract.py -v` after the Phase 2 fixtures are in place. Validate all three Framework skills with the existing frozen `skills-ref-validation` project, using the commands in the testing plan.

### Optional developer checks

- None for this phase.

## Phase 2 — Exercise independent sources and preserve Framework setup

### Changes

- [x] Under Framework `scripts/tests/fixtures/skill-install`, update `README.md`, `scenarios.json`, `expected.json`, and `sources/`. Replace the active `framework/v4.5.0/loomspan-console` fixture with `cloud/v5.1.0/platform/agent-skills/loomspan-console/` and its separate `platform/VERSION`. Add an immutable Cloud `5.2.0-SNAPSHOT` fixture with a lock pointing to the exact Framework `4.5.0` object POM fixture. The embedded Java `java-literal` project can select Framework `4.5.0` independently of the Console snapshot. Model one resolution of a build-associated alias, changes to the alias after resolution, and disagreement or absence of exact source facts as scenario overrides. Use explicit Console product/provenance inputs in existing replay cases that are intended to reach later checks, with the original Framework, Sidecar and SDK evidence and expected behaviors preserved. Include a Framework-only case, unequal valid release, missing resource, wrong Cloud version/skill marker, verified snapshot, missing commit evidence, and wrong Framework pin evidence.
- [x] In Framework `scripts/tests/test_skill_install_contract.py`, remove the coordinated fixture mapping and verify the independent Cloud release/snapshot marker and version values, canonical path, six required regular files in the synthetic skill, one immutable source key, snapshot lock commit/POM hash, and focused source/scenario integrity assertions. Preserve tests of Sidecar and SDK independence, missing router, stale Framework snapshot and wrong Framework marker. Keep the root contract tests executable without sibling repositories or hosted services.
- [x] In Framework `docs/console-setup.md`, replace coordinated Framework download/build references with official Cloud release and build guidance. Identify the tested Framework version, packaged skill, and separate exact Cloud source. Keep the servlet route, opt-in, live API key and local MCP credential separation, Spring Security rules, and separate checks for browser target and assistant tool discovery. Update Framework `docs/setup.md`, `docs/README.md`, `docs/maintainers/README.md`, and `docs/maintainers/releases.md` to point consumers to that setup path and maintainers to Cloud ownership, skipping any unnecessary copy of the resolver contract. Clarify which snapshot rules still belong to Framework. Check `README.md` and change only stale version/ownership statements if its current pointer or exact matching explanation would mislead after cutover.

### Automated verification

- [x] From Framework, `python scripts/loomspan_version.py check`, `python -m unittest discover scripts/tests -v`, and `git diff --check`. Confirm the active skill/install docs have no lookup through the old subtree and compare changed docs' relative links and Java setup anchors from the working tree.
- [x] Run the clean-project blind replay and compare its ordered host actions with the rubric. Independently validate the real Cloud beta.11 ZIP checksum and exact skill bytes against a temporary selected Cloud revision while reading the distinct exact locked Framework object. Verify genuine current snapshot bytes and lock provenance separately. [Testing plan](PR-2.5.13-resolve-console-skill-testing.md)

### Optional developer checks

- A real host can confirm project-local skill readback if desired. Public source lookup and released-binary verification belong to PR 2.5.19.

## Test Strategy

Use a focused failing fixture-integrity test first, then root Python and frozen skill checks. Compare the actual candidate Markdown against the repository's blind replay procedure and use the actual native archive and a separate Git fixture for byte/provenance acceptance. Keep simulation, executable checks, and deferred public verification explicitly labeled in the results. [Testing plan](PR-2.5.13-resolve-console-skill-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned implementation evidence | Planned verification evidence |
| --- | --- | --- |
| Separate local sources with unequal product versions, matching packaged and separately installed skill, missing or wrong source refusal | Installer selects Cloud tag by installed product version and validates the full folder before host writes. Framework source still governs Framework guidance. | Actual beta.11 ZIP and lock-selected Framework beta.10 snapshot, byte comparison through a clean-project simulated host, and replay of incomplete/incorrect Cloud sources with zero writes. |
| Immutable snapshot resolution and active examples/fixtures without old path or inferred Cloud tag | Immutable commit verification of version, lock/POM evidence and skill contents, separate docs and active fixtures. | Actual snapshot Git object and package comparison, synthetic moved-ref and pin-mismatch replay, and active-source and link checks on Framework docs. |

## Risks and Rollback/Recovery

If prior verification files are unavailable, recreate only the exact local beta.11 package in a disposable Cloud tree using the tested PR 2.5.6 procedure rather than overwriting earlier evidence. If the host cannot resolve exact source, satisfy complete-set preflight, or report installed markers, use the existing safe refusal or unverifiable reporting path. After verification and review, remove task-created source copies, extractions, synthetic Git stores, and transient replay files unless used for an active handoff. Preserve the original retained PR 2.5.6/2.5.9 archives, active PR 2.5.11 work, unrelated caches and the durable verification record. [Unequal version rehearsal](PR-2.5.6-version-cloud-independently-testing.md#implementation-verification) · [Native handoff](PR-2.5.9-package-native-console-testing.md#native-artifact-handoff)

## References

- [Ticket](../tickets/PR-2.5.13-resolve-console-skill.md) · [Research](../research/PR-2.5.13-resolve-console-skill.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md)
- [Framework installer](../../../../loomspan-framework/agent-skills/loomspan-install/SKILL.md) · [Replay procedure](../../../../loomspan-framework/scripts/tests/fixtures/skill-install/README.md) · [Cloud skill validator](../../../platform/internal/agentskills/validate.go)
