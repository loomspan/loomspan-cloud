# Framework-owned verification and versioning implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.5.12-preserve-framework-checks.md`
- Research `ai/thoughts/research/PR-2.5.12-preserve-framework-checks.md`
- Production checkout `C:/opendev/code/loomspan-framework`, clean at `35dadbf879b303bb38d6d7e196b5f9660b56bb3f` when planning started.
- Framework maintainers can run producer fixture comparisons, authoring checks, skill validation, coordinated Framework versioning, and Maven release preflight with the old Console directory absent.

## Current State

The root [`console-ci.yml`](../../../../loomspan-framework/.github/workflows/console-ci.yml) runs pinned JSLT and root `./mvnw test` in its mixed Java and Console verification job. Both legacy Console workflows use a Python validator project under `loomspan-console/` to validate four skills. Framework authoring and skill-routing assertions are in `TestReleaseAndAuthoringDocumentationReferenceCanonicalSkillContract` and `TestLoomspanDocsSkillIsSelfContained` inside the legacy Go module. Maven Central's preflight is already a root workflow. Its version check currently requires the legacy Console skill and the version-write command rewrites old Console paths and hashes. [Legacy assertions](../../../../loomspan-framework/loomspan-console/internal/buildtool/projectdeclarations_test.go) · [Version script](../../../../loomspan-framework/scripts/loomspan_version.py) · [Maven publisher](../../../../loomspan-framework/.github/workflows/publish.yml)

The Java tests own trace, REST, SSE, and artifact metadata comparisons against `loomspan-console-fixtures/` and variable behavior checks against `loomspan-variable-fixtures/`. The distinct `loomspan-console-fixtures/` directory remains owned by Framework. Cloud verifies and consumes both corpora and the POM from one pinned Git commit. [Phase 5 ownership](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities) · [Verified Cloud inputs](../../../platform/README.md#materialize-framework-inputs)

## Desired End State

Read-only Framework CI runs the existing Java suite with the pinned JSLT setup and verifies the three root skills and repository Python tests. Root Python tests enforce the moved authoring, link, skill-routing, and verification rules. The frozen validator project resides at the Framework root. The version tool checks the POM and those three root skills, updates version-bearing Framework files and the artifact body length during `set`, and leaves all legacy Console files alone. The existing Maven workflow still checks versions and the release tag and runs unsigned preflight. A full local rehearsal exercises these paths at the current snapshot and after a version change in a disposable checkout without the old Console tree.

## Scope

### In scope

- Framework-owned CI, exact pinned skill validator, Python versioning and authoring tests, and Framework maintainer preflight guidance.
- Small changes to the surviving legacy Console CI, package validation, and Go assertions to transfer root checks and use the single root validator lock while the old jobs exist.
- Production edits in the sibling Framework checkout and process artifacts in Cloud. Recognize pending Cloud PRs 2.5.9 and 2.5.11 as unrelated work. Do not stage or modify those paths under this ticket.

### Out of scope

- Production deletion of the `loomspan-console/` directory or its workflows, owned by PR 2.5.14. Changing Java runtime contracts, Cloud's input lock, Cloud skill metadata, or evaluation hashes is outside this ticket.
- The actual Framework release version change belongs to PR 2.5.16. Hosted workflow dispatch, remote pushes, real release tags, Maven signing and publication remain outside this local sequence.

## Active Project Guardrails

The Cloud design lens records none. Framework's `AGENTS.md` preserves prompt and data fidelity, the closed supported Java API, and the named architecture test as its authority. This ticket moves CI and version ownership without editing Java runtime APIs. Phase 5 assigns the Java producers and root skills to Framework and Cloud's runtime skill and evaluations to Cloud. [Design lens](../design-lens.md) · [Framework guidance](../../../../loomspan-framework/AGENTS.md) · [Phase 5 ownership](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)

## Impact and Risk Analysis

| Risk | Control |
| --- | --- |
| New verification still reaches the subtree that PR 2.5.14 removes | Move the validator project, run root commands from the Framework root, and execute actual tests in a disposable Git snapshot with `loomspan-console/` and its two workflows removed. |
| A version bump rewrites legacy Console files or leaves the Framework fixture response length stale | Exclude the complete old module from tracked-version discovery, remove legacy hash refresh and test a version-length change against actual body bytes. Keep the existing check of path containment. |
| Root guidance or fixture coverage disappears when legacy tests retire | Transplant the root-specific assertions one for one into root Python checks. Capture producer Surefire counts and the untouched corpus after normal comparison runs. |
| Unsynced local work updates remote release state or crosses ticket boundaries | Keep version changes in an isolated rehearsal, use `verify` and the existing tag comparison logic with synthetic refs, and scope sibling edits to the exact source paths. Publish is a later authorized operation. |

## Implementation Approach

Run ordinary Java verification in a new Framework CI, leaving the existing separate Maven release workflow as the publication authority. Move the validator project itself so there is one pinned lock in Framework, and redirect the legacy Console's own skill-validation invocations to the new path until deletion. Reuse Framework's Python unittest discovery to run the moved checks, including in Maven preflight where a separate validator dependency is unnecessary for the Python regressions. Preserve version replacement over Framework-owned tracked text because fixture data, generated expectations, test assertions, and quickstarts depend on the same literal. Exclude the retiring product directory as a whole.

| Legacy source | Destination or existing ownership |
| --- | --- |
| `console-ci.yml` `verify` JSLT setup and producer/adapter Maven tests | Root `.github/workflows/framework-ci.yml` Java job runs the same pinned helper and full root Maven tests. `publish.yml` retains its root `clean verify` and unsigned release preflight. |
| Both legacy workflows’ root skill, version and Python invocations | Framework CI validates `agent-skills/loomspan`, `agent-skills/loomspan-docs`, and `agent-skills/loomspan-install` with the moved frozen lock, checks `scripts/loomspan_version.py`, and discovers `scripts/tests`. The legacy skill steps retain only their Console skill validation. |
| `TestOfficialAgentSkillValidatorIsPinnedAndRequired` | New root workflow/validator assertions verify the official Git revision in the manifest and lock, root skill invocation paths, version check and test discovery. The legacy test may continue asserting its one Console skill against the shared lock. |
| `TestReleaseAndAuthoringDocumentationReferenceCanonicalSkillContract` root authoring portion and `TestLoomspanDocsSkillIsSelfContained` | New root authoring tests own debugging vocabulary, supported Java index and invocation guidance, routing, obsolete source path absence, and containment/existence of links. Legacy Go tests retain Console README, packaged skill and MCP contract assertions while that module exists. |
| `TestConsoleWorkflowsArePinnedAndLeastPrivilege` | Root workflow tests check new job action pinning, read-only PR permissions and no `pull_request_target`; guard the existing Maven verify/upload split and tag checks. The legacy test still checks the two Console workflows against their surviving skill path and Console-specific conditions. |
| Legacy Go/Node verify, browser E2E and failure artifacts, Go affected race, native MCP and release tests, conformance, Console archives/checksums/publish | Maintained Cloud counterparts own these checks and distribution. PR 2.5.14 removes the duplicate legacy jobs and publisher. Framework Java/JSLT and both fixture corpora stay root-owned. [Cloud CI](../../../.github/workflows/console-ci.yml) · [Cloud native packaging](../../../.github/workflows/console-release.yml) |

The no-Console rehearsal also exposed a live-path dependency in Framework's
`scripts/tests/test_skill_install_contract.py`. Its current-source assertions now
check the three Framework skills. The historical simulated-source assertions
continue to check the legacy Console fixture as part of the historical install
scenario. Remove or replace that simulation only with the corresponding installer
contract change. [PR 2.5.13](../tickets/PR-2.5.13-resolve-console-skill.md)

## Phase 1 — Move the validator, Java suite, and authoring checks

### Changes

- [x] Framework `skills-ref-validation/pyproject.toml` and `skills-ref-validation/uv.lock` — Move both existing files from `loomspan-console/skills-ref-validation/` without changing their pinned dependency graph. Preserve `skills-ref` revision `69ef37e9424c0a7ea9dd2293b559e43ec8176379` and the uv lock's checked-out commit. Ensure the local virtual environment under the new project path is ignored, using a scoped rule in root `.gitignore` unless uv's existing local ignore already handles it.
- [x] Framework `.github/workflows/framework-ci.yml` — Add `pull_request` and `push` to `main` with `contents: read`. Adopt existing reviewed checkout, setup-java, and setup-python action SHAs, Java 21, Python 3.13, and uv 0.11.7. Use root Java and skill jobs with bounded timeouts. The Java path runs `./ai/scripts/install-jslt.ps1` through pwsh and `./mvnw --batch-mode --no-transfer-progress test`. The skill path uses `uv run --frozen --project skills-ref-validation` to validate each of the three root skills and runs the root version and Python suite commands.
- [x] Framework `.github/workflows/console-ci.yml` and `.github/workflows/console-release.yml` — From the legacy module working directory, use `--project ../skills-ref-validation` for that module's sole skill validation. Remove redundant Framework skill, version and unittest invocations from those legacy jobs. Remove the root JSLT and Maven test steps from old `verify`; keep its Java setup while the Console link step still uses the root POM through Maven. Preserve the existing Console triggers, release gate, Go/Node tests and archive behavior during this ticket.
- [x] Framework `scripts/tests/test_framework_authoring_contract.py` — Port the exact root predicates of the legacy Go tests. Check `agent-skills/loomspan-docs/references/skill-authoring/README.md` for the trace topic and packaged skill link, and `traces-and-debugging.md` for all seven retained tokens and the seven retired terms. Under `loomspan-docs`, keep the absence of `ai/skill-authoring`, the three Java API routing tokens, all public type and boundary markers in the Java index, the four invocation lifecycle phrases, and the Markdown relative-link walk. Ignore external URLs and fragment-only links, resolve local relative links including Windows path handling, reject paths escaping the skill, and report the offending file and target. Avoid requiring Console paths or the frozen validator to import these stdlib tests.
- [x] Framework `scripts/tests/test_framework_verification_contract.py` — Assert the owner workflow explicitly validates all three root skills with the reviewed uv dependency and root paths, executes root version/Python checks, and invokes pinned JSLT before the Java test command. Verify full SHA pinning, safe PR trigger, `contents: read`, and retained separate Maven tag comparison/verify/upload behavior using stdlib only, since Maven verify already runs unittest discovery without uv. Use the actual workflow source paths. The existing tools still validate any workflow syntax where available.
- [x] Framework `loomspan-console/internal/buildtool/projectdeclarations_test.go` — Update the remaining validator assertions to use `paths.repository` for the root lock and the changed legacy invocation. Retain its Console documentation and workflow guards. Remove the relocated authoring and self-contained-skill predicates and any imports now unused. Keep the legacy module runnable at its current snapshot as far as this transfer permits.

### Automated verification

- [x] `python -m unittest discover -s scripts/tests -p 'test_framework_*_contract.py' -v` from Framework root. Run the three actual `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/<skill>` commands listed in the testing plan. Run the focused legacy Go declaration checks from the legacy directory while it still exists.
- [x] `./mvnw --batch-mode --no-transfer-progress -Dtest=ConsoleTraceFixtureCorpusTest,ConsoleRestFixtureCorpusTest,ConsoleSseFixtureCorpusTest,ConsoleArtifactFixtureCorpusTest,VariableMarkerFixtureTest -Dsurefire.failIfNoSpecifiedTests=true test` with the pinned JSLT installed. Record the real executed test totals per class and run the full Java suite.

### Optional developer checks

None. Hosted CI execution belongs to the later synchronization or release window.

## Phase 2 — Scope version writes to Framework and preserve release preflight

### Changes

- [x] Framework `scripts/loomspan_version.py` — Set `VERSIONED_SKILLS` to the three root skill definitions only. In `tracked_text_files_containing`, exclude `loomspan-console/**` from `git grep` rather than only its archived evaluation results. Remove the evaluation manifest search, SHA rewrite, and unused `hashlib` import in `refresh_fixture_metadata`. Retain `Content-Length` from the prospective Framework fixture body after replacement, body-path containment, required input checks, clean-worktree guard, exact replacement, and existing `create_tag` behavior.
- [x] Framework `scripts/tests/test_loomspan_version.py` — Build the ordinary synthetic fixture with explicitly named Framework skills and no Console directories. Replace evaluation-refresh expectations with a regression proving Framework's artifact `Content-Length` tracks intermediate version lengths without any evaluation manifest. Add a distinct case with a tracked legacy Console skill, text and evaluation files holding the old value and confirm they all stay byte-identical. Keep existing coordination, dirty-tree refusal and local synthetic tag tests. Rehearse metadata from old to release and then next snapshot.
- [x] Framework `docs/maintainers/releases.md` — Explain Framework-only version coordination, the root CI and pinned validator commands, and release preflight with the existing Maven verification commands. Identify Cloud ownership for Console version, package and evaluation metadata. Keep the explicit publication gate and note that PR 2.5.14 must first retire the legacy Console tag workflow. Avoid instructing maintainers to use that publisher as part of the new Framework release procedure.
- [x] Framework `.github/workflows/publish.yml` — Preserve its existing root verify and strictly tag-gated upload. Its Python `check` becomes standalone through the script change, so no publisher source change should be necessary. Use the actual tag guard for the rehearsal instead of inventing a second check.

### Automated verification

- [x] `python scripts/loomspan_version.py check` and `python -m unittest discover scripts/tests -v` pass from Framework root with and without the legacy directory in scope. Fail-fast regressions demonstrate the prior root check and version search dependency.
- [x] In a disposable clean Git snapshot with no legacy Console tree or legacy workflows, run `python scripts/loomspan_version.py set 1.0.0-beta.10` and `python scripts/loomspan_version.py check`, asserting `Loomspan version is consistent: 1.0.0-beta.10`. Assert the POM and three skills, independently recompute the actual artifact body byte length, and rerun all five producer comparisons. Use the actual Maven tag-guard code with a synthetic matching ref, wrong version ref and a snapshot. No release tag in the source checkout is needed.
- [x] Run `./mvnw --batch-mode --no-transfer-progress clean verify` and `./mvnw --batch-mode --no-transfer-progress -Prelease -DskipTests -Dgpg.skip=true verify` in the no-Console snapshot. Confirm binary, sources, and Javadoc archives and the embedded Maven coordinate. Use only local artifact and fixture evidence. Record direct command results and tool versions for PR 2.5.14.

### Optional developer checks

None. PR 2.5.16 owns the actual release-source change, and PR 2.5.19 owns hosted publish results.

## Test Strategy

Start with the deterministic missing-directory version check and tracked legacy-file write exclusion. Use the new Framework Python tests to prove root-only dependencies, workflow wiring and authoring coverage. Execute the pinned validator, focused Java producer classes, full Maven verification and the unsigned release preflight. Test both the current snapshot and real version change from the exact Framework Git contents. Record the framework version before and after rehearsal, artifact body byte count, executed class/test totals, and the Maven preflight result in the testing plan. Keep the real Framework checkout's version at its existing snapshot.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Framework verification executes Java trace, REST, SSE, and variable checks and root skill/authoring checks | Root Framework CI, pinned validator project, root authoring and workflow tests, exact legacy ownership table | Actual Java Surefire results for all five producers including artifact fixture metadata, full Java suite, actual validation of all three skills, root Python suite, relevant surviving legacy declaration tests |
| Local version rehearsal keeps body/metadata consistent with no Console module or evaluation manifest and Maven preflight stays usable | Framework-only `VERSIONED_SKILLS`, complete old tree exclusion, existing artifact length refresh, Maven publisher verify/upload separation | Disposable no-Console Git snapshot, release version change, actual fixture byte count and producer comparisons, matching/mismatching/snapshot tag guard tests, and binary, sources, and Javadoc creation through unsigned preflight |

## Risks and Rollback/Recovery

Use local Git objects to build any disposable snapshots. Apply changes to the sibling checkout with the smallest scoped file set and the available auto-reviewed permission if the writable root excludes it. Check Framework status immediately before applying or committing so concurrent personal changes stay intact. If a verification tool needs its pinned dependency, prefer the local caches and existing exact-source receipts, then use the reviewed setup for pinned build dependencies. Record an actual unavailable command, failure and receiving ticket rather than declaring it passed. Do not change an existing local launcher, host environment, POM release version, or unrelated Cloud work to make the test pass. Recovery from code issues is a normal ticket-scoped edit before commit. PR 2.5.14 uses the new root commands before removing the old module and both tagged workflows.

## References

- [Ticket](../tickets/PR-2.5.12-preserve-framework-checks.md) · [Research](../research/PR-2.5.12-preserve-framework-checks.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)
- [Framework version script](../../../../loomspan-framework/scripts/loomspan_version.py) · [Maven release workflow](../../../../loomspan-framework/.github/workflows/publish.yml) · [Pinned JSLT](../../../../loomspan-framework/docs/building-jslt.md)
- [PR 2.5.14](../tickets/PR-2.5.14-retire-framework-console.md) · [PR 2.5.16](../tickets/PR-2.5.16-prepare-framework-beta.md)
