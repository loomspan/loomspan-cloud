# PR 2.5.12 Code Review — Cycle 1

## Scope and Repository State

Full-pipeline independent review of the Framework working tree against `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The scope included the untracked root workflow, validator project and tests, the modified legacy workflows and declarations, and the version and release changes. The Framework POM, runtime source, both producer corpora and Maven publishing workflow match the base. Cloud's pending PR 2.5.9 and PR 2.5.11 changes are outside this review. The review used a separate Git snapshot under `platform/dist/p2512-r1-r2666ivb` built from the baseline plus the current Framework files. It omits the legacy Console tree and both legacy workflows and has no remotes.

## Findings

No actionable findings.

The root Java job provisions the same pinned JSLT dependency before Maven executes the producer comparisons. The root skill job runs the moved validator with the same manifest and dependency lock bytes and invokes the root Python suite. The migrated authoring checks preserve debugging and Java boundary assertions and check the containment and existence of links. Both legacy workflows use the root validator for their remaining Console-only check. The version command excludes the retiring Console subtree from writes, while the existing fixture body-path check and byte-length refresh protect the Framework fixture metadata. The Maven workflow still gates upload on successful preflight and a tag push.

## Findings Resolved in This Context

None. The review made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Verification | Result |
| --- | --- | --- | --- |
| Framework owns Java producer comparison and root skill and authoring verification | `framework-ci.yml` jobs `java` and `skills`, `skills-ref-validation/`, and `scripts/tests/test_framework_authoring_contract.py`. The implementation plan maps the retained legacy jobs and assertions to Framework or Cloud. | Java producer classes, root unittest suite, frozen root validators and surviving legacy Go declarations. | Implemented |
| A version change without Console preserves fixture metadata and Maven preflight | `scripts/loomspan_version.py` scopes `VERSIONED_SKILLS` and tracked writes to Framework and preserves `refresh_fixture_metadata`. The existing Maven `verify` and tag conditions remain in `.github/workflows/publish.yml`. | Isolated snapshot-to-beta.10 change, independent body length check, actual inline tag predicates, and unsigned packaging. | Implemented |

## Active Project Guardrails

The Cloud design lens records none. Framework's prompt and data fidelity and closed Java API rules continue to apply. The changes affect verification and release tooling. The diff contains no changes to Java API, runtime or producer fixture files.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `python scripts/loomspan_version.py check` and `python -m unittest discover scripts/tests -v` on the working tree and at both versions of the no-Console snapshot. Each run executed all 19 tests.
- PASS — `python scripts/loomspan_version.py set 1.0.0-beta.10` in the clean isolated Git snapshot. It changed 94 files. A Python read of `download-response.json` and its referenced fixture measured 2,551 body bytes, equal to the recorded `Content-Length`.
- PASS — `uv run --offline --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan`, and the same command for `loomspan-docs` and `loomspan-install`, before and after the snapshot version change. From the legacy module, `uv run --offline --frozen --project ../skills-ref-validation skills-ref validate ./agent-skills/loomspan-console` also passed.
- PASS — `go test ./internal/buildtool -run '^(TestOfficialAgentSkillValidatorIsPinnedAndRequired|TestConsoleDocumentationReferencesCanonicalSkillContract|TestConsoleWorkflowsArePinnedAndLeastPrivilege)$' -count=1` from the legacy module.
- PASS — `go -C platform run ./dist/p2512-workflow-syntax.go ../../loomspan-framework/.github/workflows/framework-ci.yml ../../loomspan-framework/.github/workflows/publish.yml ../../loomspan-framework/.github/workflows/console-ci.yml ../../loomspan-framework/.github/workflows/console-release.yml`. All four workflow files parsed. `git show 35dadbf:loomspan-console/skills-ref-validation/<file>` produced bytes identical to the corresponding relocated `pyproject.toml` and `uv.lock`.
- PASS — Executed the inline Python from Maven's tag-check step with `GITHUB_REF=refs/tags/v1.0.0-beta.10`, `refs/tags/v0.0.0`, `refs/heads/main`, and `refs/tags/v1.0.0-beta.10-SNAPSHOT` with the corresponding release or snapshot POM. The matching release succeeded, the other three returned exit code 1.
- PASS — `./mvnw.cmd -o --batch-mode --no-transfer-progress '-Dmaven.repo.local=C:/opendev/code/loomspan-cloud/platform/dist/p2512-m2' '-Dtest=ConsoleTraceFixtureCorpusTest,ConsoleRestFixtureCorpusTest,ConsoleSseFixtureCorpusTest,ConsoleArtifactFixtureCorpusTest,VariableMarkerFixtureTest,LoomspanPublicSurfaceArchitectureTest' '-Dsurefire.failIfNoSpecifiedTests=true' test` in the isolated beta.10 snapshot. Surefire executed 33 producer and eight public API architecture tests with zero failures, errors, or skips. The default-sandbox attempt was interrupted after Mockito's JVM attach pipe returned access denied. The approved offline rerun completed without source changes.
- PASS — `./mvnw.cmd -o --batch-mode --no-transfer-progress '-Dmaven.repo.local=C:/opendev/code/loomspan-cloud/platform/dist/p2512-m2' -Prelease '-DskipTests' '-Dgpg.skip=true' verify`. The earlier PowerShell invocation split the unquoted dotted property. Quoting it produced the three unsigned JARs. An independent ZIP read verified the binary's `ai.loomspan:loomspan-spring-boot-starter:1.0.0-beta.10` Maven coordinate and `SkillTemplate.class`, the corresponding Java source, and the Javadoc index.
- PASS — `git -C ../loomspan-framework diff --check` and `git -C ../loomspan-framework diff --cached --check`.
- NOT RUN — Full Maven `clean verify` during review. Step 4 executed it in the no-Console beta.10 state. The independent rerun covered all producer suites, the public architecture suite and actual release packaging.

## Residual Risks and Optional Developer Checks

Actual removal of the legacy Console tree and hosted publication remain owned by later tickets. The independent checkout exercised verification with the old tree absent. No optional checks are needed for this ticket.

## Disposition

`clean`. Independent executable evidence covers both acceptance criteria. No files were changed in Framework during review.
