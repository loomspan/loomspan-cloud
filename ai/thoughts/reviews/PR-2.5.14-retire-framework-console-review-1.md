# PR 2.5.14 Code Review — Cycle 1

## Scope and Repository State

Reviewed Cloud against `13aec0eee93b4f7f0578df2fdb82fc34da0f225d` and the sibling Framework checkout against `4b0b775dc82e3ece8e89492b174d7aa394d332a9`. Both indexes were empty. Framework had 542 deletions and six modified files. Cloud had the Phase 5 scope correction and this ticket's research and plans. There were no unrelated pending changes. The Framework source directory is absent, and pre-existing local artifacts remain in `C:/opendev/code/loomspan-framework-console-local-artifacts-pr2514`.

The exact pending Framework delta matches the full name-status list and normalized modified-file blobs of verification commit `c08c985265442d3d36ab507a9ae7d59ea49935b9`, tree `0acb81f4340fc06605e00e803ff3365ca4caccda`. Both candidate Framework workflows, the POM, Java source, both producer corpora, the validator and all three skills are byte-identical to the baseline. Cloud's production lock and version have zero diff.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context made no changes to the retirement, tests, plans, or candidate inputs.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Evidence | Result |
| --- | --- | --- |
| Retire the duplicate module, tag publisher, legacy CI, and remaining repository consumers | Verified the physically absent Framework module and both workflow files; the candidate workflow tree contains only `framework-ci.yml` and `publish.yml`. Traced the version scanner with its retired path exception removed and verified the surviving skill and setup references select Cloud or a packaged runtime skill. | Implemented |
| Keep root Framework verification, Maven release preflight, and the canonical producers | Ran the actual root Python series and all frozen validators. Ran 33 producer and eight supported API architecture cases and repeated the unsigned Maven preflight. Exercised the unchanged workflow's actual tag predicate with matching, mismatched, snapshot and branch refs. | Implemented |
| Confirm Cloud ownership after the complete import audit and verify both profiles against the cleaned source | Case-sensitive inventory found 541 of 542 same-relative paths. Compared the original `App.test.tsx` assertions to the three moved cases and ran all five current routes. The only later Framework module commit was `4d6d2e5`, which moved two validator files and narrowed its legacy Go workflow test. Rehashed all 233 pinned bytes directly from the candidate's Git objects, independently verified both canonical Linux binaries produced in Step 4, and ran the Windows handoff with its exact compatibility assertion. | Implemented |
| Record the remaining active downstream references | Local Git scans corroborated Sidecar's setup paths, the Sidecar test-suite skill lock, the Extensions support-triage build and executable commands, the Venue walkthrough, and the website link. The scoped Cloud test-suite and travel-demo scans found no old product path. PR 2.5.15 owns these updates. | Implemented |

## Active Project Guardrails

No active design-lens entries. The retirement changes neither maintained Cloud browser, REST, and MCP authorization nor Framework's public Java API and diagnostic fidelity. The checks preserve exact Framework compatibility for both Cloud profiles. No fallback, remote source sync, publication, or live execution was added or used. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Console profiles](../future/roadmap.md#console-deployment-profiles)

## Open Questions and Assumptions

The orchestrator owns the production commit and the post-commit tree comparison. The staging lock identifies a disposable commit and transfers with its self-contained local Git bundle. The real Cloud pin remains at the existing snapshot until PR 2.5.17.

## Verification Results

- PASS — `python -B scripts/loomspan_version.py check` and `python -B -m unittest discover scripts/tests -v` in the real Framework checkout. All 20 tests passed, including the new physical retirement assertion, and the version reported `1.0.0-beta.10-SNAPSHOT`.
- PASS — `uv run --offline --frozen --project skills-ref-validation skills-ref validate agent-skills/<skill>` in the exact cleaned snapshot with uv 0.11.7 and the retained isolated environment/cache. Passed for `loomspan`, `loomspan-docs`, and `loomspan-install`.
- PASS — `./mvnw.cmd --offline --batch-mode --no-transfer-progress -Dmaven.repo.local=C:/opendev/code/loomspan-cloud/platform/dist/p2512-m2 -Dtest=ConsoleTraceFixtureCorpusTest,ConsoleRestFixtureCorpusTest,ConsoleSseFixtureCorpusTest,ConsoleArtifactFixtureCorpusTest,VariableMarkerFixtureTest,LoomspanPublicSurfaceArchitectureTest -Dsurefire.failIfNoSpecifiedTests=true test` in the cleaned snapshot, with the dotted PowerShell properties supplied as exact arguments. All 41 cases passed, including 18 trace, two REST, one SSE, one artifact, 11 variable and eight API architecture cases.
- PASS — `./mvnw.cmd --offline --batch-mode --no-transfer-progress -Dmaven.repo.local=C:/opendev/code/loomspan-cloud/platform/dist/p2512-m2 -Prelease -DskipTests -Dgpg.skip=true verify` in the cleaned beta.10 release rehearsal. Independently re-opened all three JARs, checked CRCs and expected members, and read the beta.10 starter coordinate. Reattaching the Javadoc in the incremental rehearsal emitted a new scratch JAR digest `e1b53173c6527aab88c28913ec25eeee3c573476d4c68758866211fe47e31962`. Both other JAR digests matched Step 4. The final starter and artifact identities are later ticket outputs.
- PASS — `python -B -` executed the exact inline Python tag guard extracted from Framework `publish.yml` with synthetic `GITHUB_REF` values. The matching beta.10 release ref returned 0. The snapshot ref, wrong beta.11 tag and branch ref returned 1. No Git tag was created.
- PASS — `python -B -` compared `git diff HEAD --name-status` with the candidate delta, verified all six normalized modified-file blobs and 542 absent paths, and checked each `git show HEAD:<path>` blob against the verified lock. `git bundle list-heads platform/dist/p2514-handoff/framework.bundle` produced the exact candidate, and SHA-256 checks matched the bundle, lock and Windows executable handoff records.
- PASS — `go run ./internal/buildtool framework-inputs verify`, `framework-inputs commit` and `framework-inputs version` in the native pinned Ubuntu WSL build workspace. The materialized lock verified 233 files at `c08c985265442d3d36ab507a9ae7d59ea49935b9`. `./build/loomspan-console --version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT`, `./build/loomspan-cloud --version`, and `./build/loomspan-cloud --verify-assets` passed. Both Linux binary hashes matched Step 4. `VITEST_MAX_WORKERS=2 npm --prefix web test -- src/app/routes.test.tsx` passed all five cases.
- PASS — `go -C platform version -m dist/p2514-handoff/loomspan-console.exe` and native `platform/dist/p2514-handoff/loomspan-console.exe --version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT`. The actual executable identifies the maintained Console command, Windows amd64 with baseline v1, and the expected compatibility link.
- PASS — `git diff HEAD --check` and `git diff --cached --check` in both checkouts. `git diff --exit-code HEAD -- platform/framework-inputs.lock platform/VERSION` passed in Cloud, and the scoped Framework maintained-source comparison had zero diff.
- NOT RUN — A second full Maven suite and both complete canonical Cloud builds in this context. Implementation passed these on the exact tree. This review independently repeated the retirement-specific source, producer, preflight, lock, route and binary checks and verified the preserved outputs.

## Residual Risks and Optional Developer Checks

No optional checks for this ticket. PR 2.5.15 uses the Windows and lock handoff. After the actual Framework tree comparison, remove unused verification scratch and preserve the relocated pre-existing data. Native macOS, the genuine six-archive rehearsal and public release remain with the later candidate and publication gates.

## Disposition

`clean`. Both acceptance criteria have executable evidence and no implementation artifact changed in this context.
