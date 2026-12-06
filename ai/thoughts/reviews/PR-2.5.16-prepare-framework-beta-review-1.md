# PR 2.5.16 Framework beta.10 release source review

## Scope and Repository State

Reviewed the sibling Framework checkout at `83824c22a4e3ced276299ff2421ba8f8594c6b2d`. Its index was clean and status showed 94 unstaged tracked changes, with no untracked paths. The Cloud review covered the PR 2.5.16 ticket and excluded the separately pending PR 2.5.15 notes. An independent extraction from the verified scratch Git index used tree `d3bd3b3e423b98df26292240d140a591175629a0`. The live Framework patch and scratch-staged patch matched byte for byte.

## Findings

No actionable findings.

The Framework diff changes release identity in the root POM, three root skills, examples, test assertions, and existing producer fixtures. All 94 files match an independent replacement of the precise snapshot version in their baseline Git blobs, with the derived artifact response length as the only additional change. There are no changes to runtime Java sources, release workflows, signing, tag permissions, or hosted controls. The initial beta pairing and independent version ownership follow the [Phase 5 release order](../phases/go-backend-phase-5-console-cutover-and-distribution.md#release-order). The current Cloud lock intentionally still selects the previous immutable Framework input until PR 2.5.17.

## Findings Resolved in This Context

None. This review made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion | Independent verification | Result |
| --- | --- | --- |
| Producer byte comparisons, Framework skill markers, Maven coordinate, tag preflight and retired Console publisher | The independently extracted candidate passes 33 producer comparisons and three frozen skill validators. Both root workflows match their baseline Git bytes. The removed Console tree, legacy CI, and legacy publisher are absent. The Maven workflow's actual tag predicate accepts only the tested matching release ref. | Implemented |
| Hand off exact local source, POM, and both corpora to the Cloud candidate | The working patch matches tree `d3bd3b3e423b98df26292240d140a591175629a0`. Independently verified the POM and both per-path corpus digest maps. The orchestrator will compare the real staged tree before committing and then record the exact local commit. Hosted pin retrieval and Maven publication remain with PR 2.5.19. | Verified tree, commit handoff pending |

The input inventory remains 233 paths. Exactly 81 digests change against the current Cloud lock. The root POM SHA-256 is `a9be8129ae44133129d350cb5e40e977511461bc36168f5ccec011c44e50bda7`. Hashes over the compact sorted path-to-digest maps are `0b4e46f3c28fea39a913b996fc00431be6507bcbc1f5be74490352036aef1b64` for the 207 Console fixture files and `9e4da4d734f70eaa2afaa4957913f2236b3cdf008b3b7266ec12fdadbea524d7` for the 25 variable fixture files. The trace attachment fixture body measures 2,551 bytes, matching the response metadata.

## Active Project Guardrails

The Cloud design lens records no active guardrails. Framework's public Java surface stayed unchanged. Eight executable API architecture checks passed. The candidate preserves fixture content apart from exact version and byte-length metadata changes. Existing browser, REST and MCP access boundaries remain in their owning contracts. No release tag was created in either production checkout. No remote, signing or publication operations ran.

## Open Questions and Assumptions

None. The exact Framework commit SHA depends on the local commit and will be recorded by the orchestrator.

## Verification Results

- PASS — `python -B scripts/loomspan_version.py check` and `python -B -m unittest discover scripts/tests -v` from the independent Git archive. All 20 tests passed, including the legacy publisher absence check.
- PASS — `uv run --offline --frozen --project skills-ref-validation skills-ref validate agent-skills/<skill>` with uv 0.11.7 for `loomspan`, `loomspan-docs` and `loomspan-install`.
- PASS — `./mvnw.cmd --offline --batch-mode --no-transfer-progress "-Dmaven.repo.local=$maven" '-Dtest=ConsoleTraceFixtureCorpusTest,ConsoleRestFixtureCorpusTest,ConsoleSseFixtureCorpusTest,ConsoleArtifactFixtureCorpusTest,VariableMarkerFixtureTest,LoomspanPublicSurfaceArchitectureTest,LoomspanReleaseVersionTest' test`. All 42 cases passed, including 33 fixture comparisons, eight API architecture checks, and the runtime release version check.
- PASS — `./mvnw.cmd --offline --batch-mode --no-transfer-progress "-Dmaven.repo.local=$maven" -Prelease '-DskipTests' '-Dgpg.skip=true' verify` in the independent archive. Checked ZIP integrity, required entries, the embedded beta.10 Maven coordinate, and absence of signature sidecars. Independent SHA-256 values for binary, sources, and Javadoc were `43088ff66a36f11f4cfeacf4f6b96489b6676b1ab5e3c83394cabaf763d00a9c`, `55ef84511a82a46dde04c1939c4c358bfc97f8d2120cbf4ea0d2b1201aad2768`, and `2cc91050fcde6bb251734eebac2a0af79fd6248446aa73b53f4a5f5f35484d86`.
- PASS — Independently extracted and executed the actual `publish.yml` Python predicate with synthetic `GITHUB_REF` values. Matching release ref exited 0. Wrong release and branch refs exited 1. The planned release ref is absent from the live Framework checkout.
- PASS — Direct baseline blob and scratch Git archive comparisons, POM and corpus rehash, actual Framework binary patch equality, and Framework and ticket `git diff --check`.
- PASS — Independently parsed all 260 Step 4 Surefire reports for the full run. They contain 2,594 tests, zero failures, zero errors, and two opt-in skips. Independently rehashed and checked the three recorded Step 4 preflight JARs, including embedded `ai.loomspan:loomspan-spring-boot-starter:1.0.0-beta.10`, source class and Javadoc index.
- NOT RUN — A second independent full Maven `clean verify`. The already recorded full suite ran from the same exact tree, all producer and API architecture cases ran independently, and both retained and independently generated release archives establish packaging evidence.

Removed the independent review scratch directory. The implementation's verification checkout and reports remain available for the local commit-tree comparison.

## Residual Risks and Optional Developer Checks

The verified tree must match the real Framework commit after local staging. The hosted Cloud workflow must later fetch that exact commit and Maven Central must publish the verified coordinate during PR 2.5.19. These checks require the authorized release window. No optional developer check is needed for the local version change.

## Disposition

`clean`. The bounded version change fits the Fast-Track profile. No actionable issue or implementation change occurred in this context. Commit the reviewed Framework tree locally, then record its SHA for PR 2.5.17.
