# PR 2.5.14 Framework Console retirement implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.5.14-retire-framework-console.md`.
- Research `ai/thoughts/research/PR-2.5.14-retire-framework-console.md`.
- Framework publishes its Java starter and runs its own producer, version and skill checks. Cloud owns the standalone Console, Full Cloud, and native release workflow. Verify both Cloud profiles against the exact cleaned Framework tree before retiring this ticket.

## Current State

The tracked baselines are Cloud `13aec0eee93b4f7f0578df2fdb82fc34da0f225d` and Framework `4b0b775dc82e3ece8e89492b174d7aa394d332a9`. The original Framework tree at `4046cbcf` contributed 542 tracked relative paths. Cloud's `platform/` accounts for 541 same-relative paths and the three standalone cases from `web/src/app/App.test.tsx` in `platform/web/src/app/routes.test.tsx`. The only Framework commit that changed the old module after import was `4d6d2e5`. It relocated `skills-ref-validation/{pyproject.toml,uv.lock}` to the root and narrowed `internal/buildtool/projectdeclarations_test.go` after the Framework predicates moved to root Python tests. That leaves 540 tracked files in the old module, with no new runtime or package behavior to carry forward. Refresh this comparison before removing files. [Research](../research/PR-2.5.14-retire-framework-console.md#current-behavior-and-data-flow)

Framework `.github/workflows/framework-ci.yml` supplies root producer and skill verification, while `.github/workflows/publish.yml` supplies the Maven preflight and starter publish. The old Console CI still reads the duplicate module and its publisher still accepts `v*` tag events. Active version and test code retains explicit references to the old tree. Framework has local ignored outputs beneath `loomspan-console/`, which will remain on disk after the tracked deletion unless relocated. [Framework CI](../../../../loomspan-framework/.github/workflows/framework-ci.yml) · [Maven workflow](../../../../loomspan-framework/.github/workflows/publish.yml) · [Version scanner](../../../../loomspan-framework/scripts/loomspan_version.py)

## Desired End State

The Framework checkout has no `loomspan-console/` module or dedicated Console workflows and is clean after the local commit, with both root fixture corpora, Java target, three Framework skills, and Maven release commands usable. Cloud builds the maintained standalone and Full Cloud profiles against a verified, local-only Git object for that cleaned tree. Evidence identifies the candidate tree, POM and corpus identities, prior duplicate-tree dispositions, and the downstream paths for PR 2.5.15. [Phase 5 ownership](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)

## Scope

### In scope

- Delete the tracked Framework duplicate and its two Console workflows. Remove the duplicate-specific ignore rules, version-scanner exception and stale current Framework references.
- Preserve the existing Framework-owned verification and prove it in the cleaned checkout. Run Cloud's moved standalone route tests and canonical builds with a disposable candidate lock.
- Record the downstream paths for PR 2.5.15 and cleanup of ticket-created scratch data. Preserve existing ignored Framework outputs through reversible relocation if the tracked deletion leaves them under the retired path.

### Out of scope

- Behavioral changes to the Java target, supported Java signatures, Cloud browser/REST/MCP operations, compatibility check, package ownership, and fixture bytes.
- Downstream implementation in PR 2.5.15, the Framework release version in PR 2.5.16, and the Cloud version and real Framework pin in PR 2.5.17.
- Native macOS packaging and genuine six-archive publisher rehearsal are deferred gates for the final candidate. Sync, tags in the real repos, hosted workflows, and publication belong to the later release window. [PR 2.5.9 deferral](../tickets/PR-2.5.9-package-native-console.md#post-phase-verification) · [PR 2.5.10 deferral](../tickets/PR-2.5.10-publish-immutable-beta.md#developer-approved-rehearsal-deferral)

## Active Project Guardrails

The Cloud design lens has no active entries. Follow both repository `AGENTS.md` files for data fidelity, access boundaries, public Java ownership, and direct cutover. This source change preserves the existing Console profile and the browser, REST, and MCP interface contract, including exact verified Framework compatibility. The developer authorized local ticket commits after review, no sync, and cleanup of unused task-owned artifacts. Pre-existing ignored files remain user data. [Framework guidance](../../../../loomspan-framework/AGENTS.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Console profile contract](../future/roadmap.md#console-deployment-profiles)

## Impact and Risk Analysis

| Risk | Control |
| --- | --- |
| Deletion discards post-import Framework work or a moved browser case | Reconcile the complete import path inventory and subsequent commit delta. Keep the relocated root validator and owning tests. Run all five current route tests and name the three migrated cases. |
| A Framework tag still runs the old app publisher, or Maven producer/release checks are stranded | Check removed workflow paths and retained root workflow bytes. Run root skill and Python checks, Java tests and unsigned Maven preflight from the cleaned source. |
| Ignored files become untracked after ignore changes and block the release version command | Inventory old-tree ignored and untracked files before edits. Remove tracked paths only, then preserve remaining files under a separately named same-volume directory outside Framework. |
| Cloud accidentally verifies the old pin or the production lock points to a disposable object | Lock, materialize and verify the exact cleaned commit in scratch. Compare all lock entries with the original, preserve candidate commit and tree IDs in the verification record, and leave real `platform/framework-inputs.lock` byte-identical. |
| Known downstream references become temporarily stale | List the exact current paths and related verification in the downstream handoff. PR 2.5.15 changes those repositories before release. |

## Implementation Approach

Delete the duplicate from Framework directly after comparing it against the maintained Cloud tree and confirming the moved Framework checks. Use the root Framework Python workflow contract to record absence of the old module and both workflows, and keep the existing `check`/`set` test that already runs without Console. Verify cross-repository ownership through the existing exact-commit Cloud materializer. Keep the evidence in the testing plan. The checked-in lock advances in PR 2.5.17 after the exact release-source commit from PR 2.5.16 is available.

## Phase 1 — Retire the Framework module and workflows

### Changes

- [x] Reproduce the relative path and post-import delta in the verification plan before deletion. Account for Framework `4d6d2e5` and the three cases in Cloud `platform/web/src/app/routes.test.tsx`. In Cloud's Phase 5 repository-responsibilities paragraph, narrow the historical claim about later Framework edits to the observed PR 2.5.12 tooling and test changes if the paragraph still says none occurred. Keep the inventory and original import identity.
- [x] Framework `scripts/tests/test_framework_verification_contract.py` — Add an executable retirement assertion to `FrameworkVerificationContractTest` for the duplicate root and both legacy workflow files. Run this single assertion first on the original tree. Reuse the existing root CI, frozen validator lock and Maven preflight checks in the same test file. When asserting old-path absence, inspect the actual checkout rather than relying solely on workflow text.
- [x] Framework `loomspan-console/`, `.github/workflows/console-ci.yml`, `.github/workflows/console-release.yml` — Remove the complete tracked duplicate and both legacy CI/publisher files. Use the scoped Git path list and review staged and unstaged diffs. The verified tracked deletion is permitted. Avoid `git clean`, force flags and recursive deletion of the old root. Preserve `.github/workflows/framework-ci.yml`, `.github/workflows/publish.yml`, `pom.xml`, `src/`, `skills-ref-validation/`, `agent-skills/{loomspan,loomspan-docs,loomspan-install}/` and both root corpora.
- [x] Framework `.gitignore` — Drop the old module's `target` exceptions and Console build output block. Keep root Maven, log, editor, Python, and any other exclusion that still applies outside the duplicate. Inventory scoped ignored and untracked files before this edit. When the tracked deletion leaves old local files, verify the checkout root, the old directory's resolved path, a new destination under an existing same-volume parent outside any checkout, and absence of a reparse point at the old root or destination parent. Then use one native PowerShell `Move-Item -LiteralPath` call for the exact residue to a uniquely named sibling such as `C:\opendev\code\loomspan-framework-console-local-artifacts-<id>`. Confirm the old path is absent, the archive remains accessible, no remaining tracked files entered the relocation, and disclose the destination in the evidence. Preserve any unexpected developer-owned files. Request the scoped sandbox authorization if necessary. If relocation cannot run safely, continue independent verification in a clean local copy and report the precise real-checkout blocker.
- [x] Framework `scripts/loomspan_version.py` — Remove the retired module path exclusion from `tracked_text_files_containing`, retaining the tracked-text query, clean-worktree check, root skill consistency, and fixture byte-derived metadata behavior. Remove `test_version_change_preserves_legacy_console_tree` from `scripts/tests/test_loomspan_version.py`; keep `test_check_and_set_without_console_tree`, exact fixture length and tag checks. Framework `scripts/tests/test_skill_install_contract.py` — Remove the narrow assertion about a router inside the duplicate. Keep Framework source markers and the simulated Cloud/snapshot install cases. The retirement test owns actual old-tree absence.
- [x] Framework `docs/maintainers/releases.md` — Replace the now-obsolete future instruction to retire the legacy tag publisher with the established Framework Maven-only workflow and the existing Cloud release link. Preserve user-facing setup, Java target authentication, and the approved public release order. Search all active Framework paths for surviving old build, publisher, and install references. Keep historical evidence and valid `loomspan-console-fixtures`, `skills/loomspan-console` and Cloud-owned path references.

### Automated verification

- [x] `python -m unittest discover -s scripts/tests -p test_framework_verification_contract.py -k test_duplicate_console_and_workflows_are_retired -v` — Red with old paths present, green after the cutover. Read a `git diff HEAD` covering both staged and unstaged changes, and verify a scoped `git ls-files` finds no active duplicate path after staging the eventual commit or in the cleaned verification commit.
- [x] `python scripts/loomspan_version.py check`, `python -m unittest discover scripts/tests -v`, and `uv run --frozen --project skills-ref-validation skills-ref validate` for each of the three root skill paths — all pass in the cleaned Framework source. Both root workflow files retain their reviewed content.

### Optional developer checks

None for this phase.

## Phase 2 — Verify the cleaned Framework starter and Cloud builds

### Changes

- [x] Create a no-remote disposable local Git repository at the exact Framework baseline from the existing Framework Git objects. Apply the reviewed-scope source diff, including deletions and the edited root test, verify no unrelated source edits, and commit only there. Preserve line endings and modes via a local clone and binary Git patch or equivalent Git object procedure. Record the full commit and tree IDs, prove former module/workflows are absent in the tree, and confirm unchanged POM and both root corpora. This verification object is temporary. The real ticket commit remains with the orchestrator after independent review.
- [x] From the cleaned Framework source run full Java verification, confirm the five named producer suites actually ran, and run the unsigned Maven release packaging and real workflow tag predicate with scratch-only inputs. Use the existing exact JSLT cache or build the declared pinned JSLT dependency. Record Java and Maven versions, producer counts, root corpus checks, Maven coordinate and binary/sources/Javadoc evidence.
- [x] Export or clone the exact current Cloud Git source plus any ticket-only Cloud documentation change into a new isolated directory. In its `platform/` generate a temporary `framework-inputs.lock` using `framework-inputs lock --source <local-cleaned-source> --commit <full-verification-commit>`. Compare the `files` map to the real checked-in lock, then run `framework-inputs materialize`, `verify`, `commit` and `version`. Verify the regular POM and both corpora came from the cleaned source and match the stated pin. If these 233 file mappings differ, stop to identify a genuine source or verification mismatch before proceeding. No committed digest refresh is expected in this ticket.
- [x] In the same isolated Cloud input run `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` with the repository toolchain. Run the exact Vitest route file explicitly, verify the binaries' Cloud version, verify the standalone linked Framework compatibility and Full Cloud embedded assets, and record executable hashes and platform. Prefer native Windows builds so PR 2.5.15 has a matching Windows executable for the support-triage profile. If using an alternative supported host, record it and retain an exact artifact suited to the downstream check where available.
- [x] Persist the exact source IDs, verified reported versions, POM/corpus lock evidence, test results and binary hashes in the testing plan. Retain the small temporary lock/verification receipt and any verified build product genuinely reused by PR 2.5.15, especially the matching standalone executable, in a named ignored directory. Keep a reproduction record for the rest. Record the active Sidecar, Sidecar test suite, Extensions, Venue demo and website paths from research, along with the verified Cloud test suite and travel demo outcomes.
- [ ] After review, compare the real Framework commit tree with the rehearsed tree and remove unused disposable checkouts, build output and temporary data while preserving unrelated caches and handoff bytes.

### Automated verification

- [x] Framework Maven `clean verify`, five executed producer suites, unsigned `-Prelease -DskipTests -Dgpg.skip=true verify`, and matching/mismatched/snapshot tag-predicate checks — pass as specified in the testing plan.
- [x] Cloud `framework-inputs lock`, `materialize`, `verify`, `commit` and `version`, explicit route tests and both canonical builds — pass against the same exact cleaned Framework object. The real Cloud lock and versions match the starting commits.
- [x] Scoped cross-repository reference search and `git diff --check` — no active in-repo legacy consumer remains, both Framework corpora and three skills remain present, and downstream exceptions are attributed to PR 2.5.15.

### Optional developer checks

None. Hosted publication and Mac candidate verification are later release gates.

## Test Strategy

Use a single red retirement assertion, the existing root Framework producer/version/skill tests, exact Cloud materializer verification, and canonical local builds. Use the existing unit/integration boundaries for Cloud browser, REST and MCP checks without creating a release, deployment, or application behavior change. [Testing plan](PR-2.5.14-retire-framework-console-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Legacy tree and tag publisher gone, Framework checks retained | Scoped tree and workflow deletion, Framework root workflow contract and release/version cleanup | Red/green retirement assertion, clean candidate paths, root Python and skill suite, executed byte-comparison producers, full Java and Maven preflight, tag guard observations |
| Both Cloud profiles build from cleaned inputs; prior intent and downstream links accounted for | Temporary exact candidate lock, unchanged committed pin, audit of the original import and current consumers | Every input digest verified, three moved cases and full canonical builds pass, profile binary/version/asset checks and digests recorded, downstream handoff in the testing plan |

## Risks and Rollback/Recovery

The local baseline objects and reviewed source diff preserve the tracked old implementation while the relocated directory preserves pre-existing ignored builds. Keep the relocated directory outside automated cleanup. Local build or verification failures must be diagnosed at the affected layer, with exact outcomes recorded. A disposable Framework commit can be regenerated from the same base and reviewed edits. Verify its tree identity before substituting it in another run. Use fresh scratch artifacts for retries; the real Cloud pin remains attached to its existing source until PR 2.5.17.

## References

- [Ticket](../tickets/PR-2.5.14-retire-framework-console.md) · [Research](../research/PR-2.5.14-retire-framework-console.md) · [PR 2.5.12 verification](PR-2.5.12-preserve-framework-checks-testing.md#implementation-verification)
- [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Downstream consumer handoff](../tickets/PR-2.5.15-redirect-downstream-consumers.md) · [Release source](../tickets/PR-2.5.16-prepare-framework-beta.md) · [Final candidate](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md)
