# PR 2.5.14 — Remove the duplicate Console and its Framework publisher

## Outcome

Framework can ship its starter without building or publishing a second copy of Console.

## Requirements

The original Cloud import used Framework commit 4046cbcf. The phase inventory accounted for 541 same-relative-path files and the three remaining browser shell tests in Cloud's routes.test.tsx. Treat platform/ as the maintained application. Before deleting the old tree, check the diff from that import for any newer intent requiring disposition. No client/deployment compatibility path is required.

Retire .github/workflows/console-ci.yml and console-release.yml in Framework after the replacement checks land. The legacy publisher runs on v* tags, so its removal precedes any beta.10 tag. Keep Framework's Maven publisher, Java runtime endpoints and both canonical corpora. Remove obsolete ignore rules, build paths and active release instructions.

Delete the complete tracked duplicate directory, obsolete ignore rules and current in-repo consumers. No compatibility shim or release-history fallback.

## Acceptance criteria

- [ ] Show the precise ownership boundary in the cleaned checkout: the old module and its tag triggers are gone; Maven release checks, both root corpora and the three root skills still function.
- [ ] From Cloud exercise the moved standalone tests, build both profiles and consume the cleaned Framework candidate's verified inputs. Account for any independently changed subtree paths before deletion; record remaining active downstream references for PR 2.5.15.

## Context

Remove `.github/workflows/console-ci.yml` and `.github/workflows/console-release.yml` in Framework while retaining `.github/workflows/publish.yml`. Preserve `loomspan-console-fixtures/`, `loomspan-variable-fixtures/`, `agent-skills/{loomspan,loomspan-docs,loomspan-install}` and their checks. Verify any still-broken downstream paths are owned by PR 2.5.15.

Depends on [PR 2.5.9](PR-2.5.9-package-native-console.md), [PR 2.5.10](PR-2.5.10-publish-immutable-beta.md), [PR 2.5.12](PR-2.5.12-preserve-framework-checks.md), [PR 2.5.13](PR-2.5.13-resolve-console-skill.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Deleting product sources and tag workflows can silently strand producer or release coverage.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
