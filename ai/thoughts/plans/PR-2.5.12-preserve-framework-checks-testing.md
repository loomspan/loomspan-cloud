# Framework-owned verification and versioning testing plan

## Change Summary

Verify the Framework replacement for Java producer checks, root skill validation, authoring assertions and coordinated Framework versioning. Exercise the same paths in a disposable Git rehearsal without the legacy Console tree and after a real local Framework version change. Keep publication and changes to the real Framework version outside the rehearsal. [Implementation plan](PR-2.5.12-preserve-framework-checks.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Java verification | CI compiles Framework but omits a producer test or uses unpinned JSLT | Run the five named test classes, verify positive test totals and ordinary comparison mode, then run the root full Maven suite. Record the pin and JSLT dependency receipt or helper output. |
| Skill validation and authoring | Removal strands the official pin, the debugging/Java authoring predicates, or skill links | Execute the actual frozen validator on the three root skills. Run the moved predicate tests by standard Python discovery, including with the old Console files absent. |
| Coordinated version | Checks still depend on old Console paths, `set` mutates a retired product, or `Content-Length` disagrees with the new body | Run red tests against the previous implementation, assert legacy bytes are preserved, and verify metadata against real producer fixture bytes after the disposable version change. |
| Maven publication boundary | Release preflight skips the actual root corpus or new version logic changes tag acceptance | Run both verification commands from the current publisher and exercise its actual tag guard with synthetic refs. Keep `deploy`, external workflows and publishing credentials out of local verification. |
| Sibling Git checkout | A dry run modifies source POM, syncs a remote, or includes unrelated Cloud files | Use an isolated snapshot of local Git objects and apply only ticket-scoped edits to Framework before verification. Run scope checks at both checkouts. |

## Existing Coverage and Environment Constraints

- `scripts/tests/test_loomspan_version.py` already initializes disposable Git repositories, sets local test identity, and checks clean-tree refusal, tag gates, exact tracked replacement and fixture metadata. Its current fixture derives skill membership from `VERSIONED_SKILLS`. Use explicit expected paths for the new regression so production cannot change the fixture's desired ownership by changing its constants.
- `scripts/tests/test_install_distribution.py` and `scripts/tests/test_skill_install_contract.py` exercise the root distribution. Keep their simulated tree fixtures, including historical Console paths. Their root-only run must stay valid.
- `loomspan-console/internal/buildtool/projectdeclarations_test.go` currently contains the exact authoring, self-contained skill, pinned validator and mixed workflow predicates. Focused legacy tests prove the transfer leaves the retained Console checks valid in its present checkout. The no-Console rehearsal excludes that test directory and proves the root predicates independently.
- Framework uses Java 21 and Maven Wrapper 3.9.11. The pinned JSLT installer builds `cf30e6d9be247d489dac6bf53bf930322c8fd663` and can use an isolated Maven repository. Python 3.13 and uv 0.11.7 support the existing frozen skill validator. Earlier exact-pin engine verification used the same JSLT source but does not count as this ticket's producer proof. [Research tool inventory](../research/PR-2.5.12-preserve-framework-checks.md#dependencies-and-operational-constraints) · [JSLT build](../../../../loomspan-framework/docs/building-jslt.md)
- Framework `scripts/loomspan_version.py set` requires a clean working tree. The rehearsal directory must have an isolated Git index and a baseline commit that includes the planned production changes, no legacy Console files, and no remotes. Framework `.gitattributes` governs fixture LF behavior. Do not run actual `set` or `tag` in the shared Framework checkout.

## Failing Test First

- **Name** `VersionCommandTest.test_check_and_set_without_console_tree`
- **Type** Python integration with an isolated Git fixture.
- **Location** Framework `scripts/tests/test_loomspan_version.py`.
- **Arrange/Act/Assert** Write a literal Framework POM version and the three explicitly named root skill fixtures. Commit only that state and a Framework artifact body and metadata. Run `check_consistency`, `set_version` to a different-length release version, and `check_consistency` again. Verify the resulting body and `Content-Length` and confirm the fixture has no Console tree.
- **Expected pre-fix failure** `check_consistency` attempts to read `loomspan-console/agent-skills/loomspan-console/SKILL.md`, reports the missing file, and never reaches the version transition. For the separate tracked-tree regression, the previous version command includes the old Console subtree in its replacement pass.

## Tests to Add or Update

### 1. Framework version ownership and fixture metadata

- **Type** Python integration over temporary Git repositories.
- **Location** Framework `scripts/tests/test_loomspan_version.py`, reusing `write_fixture`, `run_git`, and `VersionCommandTest`.
- **Proves** `check` and `set` work without the legacy Console directory. The current snapshot to release and release to next snapshot transitions update the POM, exact three skills, Framework tracked text and canonical artifact header. Both body changes preserve the named fixture location. `set` preserves all bytes of a separately tracked legacy skill, representative Console versioned text, evaluation manifests/cases, and archived evidence.
- **Inputs and edge cases** Use old/new versions with different lengths; compare numeric header with `len(body.read_bytes())` rather than text character count. Read back the legacy files as bytes and exclude them from changed-path results. Ensure intentional scope leaves the separate `loomspan-console-fixtures/` corpus writable. Keep an applicable-skill mismatch case, dirty-tree refusal and existing isolated tag tests. The existing body-path escape refusal stays in force.

### 2. Framework authoring assertions

- **Type** Root Python repository contract tests.
- **Location** Framework `scripts/tests/test_framework_authoring_contract.py`.
- **Proves** The root skill-authoring README still directs the reader to trace debugging and the packaged Agent Skill. The debugging guide retains fourteen-tool and trace-query guidance, tool discovery, default page size, omitted fields and defense-in-depth wording, and rejects the retired vocabulary from the legacy test. The `loomspan-docs` skill routes to the Java companion guide and compatibility boundaries. The Java index retains all enumerated supported Java types, architecture test, and no-SPI boundary, and the invocation guide retains single-use, captured identity, shared budget, and idempotent release.
- **Inputs and edge cases** Port the existing token lists from the two named legacy Go tests, then walk every Markdown file under `agent-skills/loomspan-docs`. Resolve relative links after removing fragments and require that their canonical path stays inside the skill and exists. Ignore fragment-only, HTTP(S) and mailto links per existing behavior. Assert `ai/skill-authoring` is absent. A miss identifies the document and affected token or link. Use only the standard library.

### 3. Workflow and frozen skill validation

- **Type** Root Python repository contract plus actual CLI execution.
- **Location** Framework `scripts/tests/test_framework_verification_contract.py`, root `skills-ref-validation/`, `.github/workflows/framework-ci.yml`, and the retained `publish.yml` and legacy `loomspan-console/internal/buildtool/projectdeclarations_test.go` checks.
- **Proves** The validator manifest and lock select the reviewed official Git revision and the workflows use it through `--frozen`. Root CI runs with safe PR and read-only permissions and full action SHAs. It reaches root version/Python checks, all three skill folders, and Java/JSLT in the correct order. Maven preflight can work out of the root and continues to gate upload on a matching tag-push path. The legacy tests use Console-only validators from the moved location while the subtree exists.
- **Inputs and edge cases** Inspect actual workflow source, then run the frozen validator separately for each root skill. Run the original Console Go declarations still affected by the transfer. The root unittest run must work without importing third-party parser modules and must work from the Maven job's root Python setup.

### 4. Existing Java producer comparisons and exact release preflight

- **Type** Maven integration and release procedure rehearsal.
- **Location** `ConsoleTraceFixtureCorpusTest`, `ConsoleRestFixtureCorpusTest`, `ConsoleSseFixtureCorpusTest`, `ConsoleArtifactFixtureCorpusTest`, and `VariableMarkerFixtureTest` in Framework `src/test/java`, plus the root Maven workflow and POM. Run the original test classes and binary build with no fixture regeneration property.
- **Proves** The real Java producers and their verification still run with only Framework-owned inputs. Surefire lists all five executed classes with positive totals and no failures or skipped suites. Trace, REST, SSE and artifact comparisons use checked-in producer bytes. Variable fixture tests compare the established variable behavior. Full Maven verification also covers the existing `LoomspanPublicSurfaceArchitectureTest` and other Java suites.
- **Inputs and boundaries** Use a temporary Framework checkout assembled from local Git objects plus scoped edits, with the legacy module and both legacy workflows absent. Compare actual canonical body byte count and header after temporary `set 1.0.0-beta.10`; root `check` and both Maven preflight phases should then succeed. Inspect resulting binary, sources and Javadoc JARs and verify `META-INF/maven/ai.loomspan/loomspan-spring-boot-starter/pom.properties` from the binary JAR. Run the existing inline tag guard from `publish.yml` or its shared source if moved: synthetic matching `GITHUB_REF=refs/tags/v1.0.0-beta.10` succeeds, wrong version or branch-style ref fails, and the matching snapshot ref still fails. Keep any synthetic local tag in the existing unittest's temporary repository.

## Safe Verification Commands

From Framework root, begin with the red case after adding the test and before the version-tool change:

```powershell
python -m unittest discover -s scripts/tests -p 'test_loomspan_version.py' -k test_check_and_set_without_console_tree -v
```

After implementation, exercise the new root surface and full related checks:

```powershell
python scripts/loomspan_version.py check
python -m unittest discover scripts/tests -v
uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan
uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-docs
uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-install
git diff --check
```

From Framework `loomspan-console/` while it is retained, run `go test ./internal/buildtool -run '^(TestOfficialAgentSkillValidatorIsPinnedAndRequired|TestReleaseAndAuthoringDocumentationReferenceCanonicalSkillContract|TestConsoleWorkflowsArePinnedAndLeastPrivilege)$' -count=1`, adapting the second named test if it is renamed explicitly after its authoring predicates move. Root verification is independent of the legacy Go executable. The Windows and WSL2 Go installations from prior tickets can supply the repository-pinned version if necessary.

For Maven on Windows, use Java 21 and the checked-in wrapper. If the exact JSLT artifact is unavailable in the selected Maven repository, use `pwsh -NoProfile -File ./ai/scripts/install-jslt.ps1 -MavenRepository $mavenRepo` with a dedicated absolute temporary repository and an available pinned dependency source. If using that repository, supply the same `"-Dmaven.repo.local=$mavenRepo"` to each Maven command. Do not adopt an unverified older JAR or alter the production dependency pin.

```powershell
./mvnw.cmd --batch-mode --no-transfer-progress '-Dtest=ConsoleTraceFixtureCorpusTest,ConsoleRestFixtureCorpusTest,ConsoleSseFixtureCorpusTest,ConsoleArtifactFixtureCorpusTest,VariableMarkerFixtureTest' '-Dsurefire.failIfNoSpecifiedTests=true' test
./mvnw.cmd --batch-mode --no-transfer-progress test
```

For the no-Console rehearsal, use a fresh absolute temporary path verified within the intended scratch directory. Export the local Framework Git baseline via `git archive --output=<absolute-temp-tar> <baseline>`, overlay the known changes and record the exact dirty file set. Initialize an isolated Git index with local-only identity and no remotes. After verifying the temporary Git root, build a baseline that omits `loomspan-console/` and its old workflow files, either by excluding them from the export or by removing their tracked files in the isolated index and tree and committing that isolated baseline. Verify the absence of both legacy workflow files, the duplicate directory, and any legacy evaluation manifest, plus the presence of both root fixture corpora and a clean status. Run the Framework Python and frozen validator commands above, along with the producer test selection. Repeat after running the version change exclusively inside that disposable repository:

```powershell
python scripts/loomspan_version.py check
python scripts/loomspan_version.py set 1.0.0-beta.10
python scripts/loomspan_version.py check
python -m unittest discover scripts/tests -v
./mvnw.cmd --batch-mode --no-transfer-progress '-Dtest=ConsoleTraceFixtureCorpusTest,ConsoleRestFixtureCorpusTest,ConsoleSseFixtureCorpusTest,ConsoleArtifactFixtureCorpusTest,VariableMarkerFixtureTest' '-Dsurefire.failIfNoSpecifiedTests=true' test
./mvnw.cmd --batch-mode --no-transfer-progress clean verify
./mvnw.cmd --batch-mode --no-transfer-progress -Prelease -DskipTests -Dgpg.skip=true verify
```

Use `./mvnw` with corresponding argument quoting on POSIX. Run the three frozen root skill commands after the bump as well. Verify the five Surefire report files and the full suite digest or totals for the rehearsal, the three resulting Maven archive names, the binary Maven coordinate, and an independent exact measurement of the canonical body referenced by `loomspan-console-fixtures/application-artifact/download-response.json`. In the snapshot and release-version states, execute only the Python block extracted from the existing `publish.yml` tag-check step with synthetic `GITHUB_REF` values. Record the actual exit code for each. The unsigned `verify` commands use no publishing tokens and perform no package upload. Do not dispatch hosted CI or reproduce the upload job.

## Optional Developer Checks

None for this ticket. Hosted verification after sync and Maven publication are later release activities. The tests in this plan are locally executable using the pinned dependencies and the exact Framework checkout.

## Implementation Verification

- The implementation started from Framework `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The worktree edits are limited to the three Framework workflow files, root `.gitignore`, maintainer release instructions, root Python version and contract tests, the moved frozen validator project, and the retained legacy Go declaration test. Framework's real POM remains `1.0.0-beta.10-SNAPSHOT`. Neither production corpus changed. The Cloud changes from PRs 2.5.9 and 2.5.11 were preserved.
- Expected red — `python -m unittest discover -s scripts/tests -p 'test_loomspan_version.py' -k test_check_and_set_without_console_tree -v` raised `VersionCommandError` reading the absent `loomspan-console/agent-skills/loomspan-console/SKILL.md` before the version command fix. The full root tests also exposed a current-source assertion in `test_skill_install_contract.py`. Its historical replay inputs remain intact, including nested legacy Console fixture paths.
- `python scripts/loomspan_version.py check` and `python -m unittest discover scripts/tests -v` passed at **19 Python tests** with the real legacy Console module absent. The targeted surviving Go command passed with the old checkout present. The new Framework CI and all three existing participating workflow files parsed with the repository-pinned Go YAML decoder.
- `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/<skill>` passed for `loomspan`, `loomspan-docs`, and `loomspan-install`. The official validator was fetched at locked revision `69ef37e9424c0a7ea9dd2293b559e43ec8176379` as a build dependency. The no-Console rehearsal reused the exact lock in offline mode. Python 3.13.13, uv 0.11.7 and Go 1.26.5 were used.
- `pwsh -NoProfile -File ai/scripts/install-jslt.ps1 -BuildDirectory <isolated-source> -MavenRepository <isolated-cache>` passed the pinned JSLT Gradle tests and local installation. The helper retrieved JSLT `cf30e6d9be247d489dac6bf53bf930322c8fd663` as a build dependency. The Maven Wrapper used 3.9.11 and Java 21.0.2. The Maven commands in the safe verification section used `-Dmaven.repo.local=<isolated-cache>` pointing to the same cache.
- The targeted producer command passed at the snapshot version both with and without the legacy Console tree in **33 tests**. Surefire reported 18 trace, 2 REST, 1 SSE, 1 artifact, and 11 variable tests, with zero failures, errors, or skips. No fixture regeneration property was supplied.
- The disposable no-Console Git tree was clean and had no remotes before `python scripts/loomspan_version.py set 1.0.0-beta.10`. The command changed 94 local tracked files. The version check validated the release POM and three real Framework skill markers. The artifact body was measured separately from the version script. It changed from 2,560 to 2,551 bytes, matching both recorded `Content-Length` values. The actual inline Maven release tag guard returned 0 for `refs/tags/v1.0.0-beta.10` and 1 for the snapshot tag, an unequal release tag, and `refs/heads/main`. All 19 root Python tests and all three frozen root skill checks passed again at the release version.
- The legacy Console workflow's `../mvnw.cmd --batch-mode --no-transfer-progress -q -f ../pom.xml help:evaluate -Dexpression=project.version -DforceStdout` returned `1.0.0-beta.10-SNAPSHOT` with a separate empty-start Maven repository containing no JSLT installation. This verifies that moving the old JSLT setup does not strand the surviving version lookup.
- The full snapshot `./mvnw.cmd --batch-mode --no-transfer-progress test` passed with 2,594 tests reported, zero failures or errors, and two existing opt-in diagnostics skipped by the absent `pr18.diagnostic` property. The eight public API architecture cases passed. The focused beta.10 run without the legacy tree passed the same 33 producer cases again.
- In the no-Console beta.10 rehearsal, `./mvnw.cmd --batch-mode --no-transfer-progress clean verify` passed with 2,594 tests reported, zero failures or errors, and the same two opt-in diagnostic skips. `./mvnw.cmd --batch-mode --no-transfer-progress -Prelease -DskipTests -Dgpg.skip=true verify` passed. An independent ZIP read checked all three JARs, including the binary's embedded `ai.loomspan:loomspan-spring-boot-starter:1.0.0-beta.10` Maven coordinate, Java sources, and Javadoc index.
- The local preflight evidence is in ignored `platform/dist/p2512-release2/target` and `platform/dist/p2512-*.log`. The binary, source, and Javadoc JAR hashes are respectively `f4d231d8f458cfbfb43085077d625e79ed83c807df0bdba252133c64f217cc3d`, `2f590c1828b40e9009355ed6a70d40f2531a3793119608dfb6c4b30d98137b4b`, and `1bbd5f17c7634e915f5a3852120a601512f1ca8bf5fca60f0312d125112d9760`. PR 2.5.14 can rerun the root checks after actual deletion. PR 2.5.16 owns the real release-source version change. No Framework or Cloud sync, release tag, hosted workflow dispatch, or publication occurred.

## Exit Criteria

- [x] The no-Console version check fails against the prior implementation for the expected missing skill and passes after the change.
- [x] Root workflow, pinned validation, moved authoring checks and existing skill-install tests pass. The artifact handoff maps each previously mixed Console check to its continuing owner.
- [x] The five producer classes execute with nonzero results in ordinary comparison mode. The full Java suite and both unsigned Maven preflight commands produce the expected evidence after the version rehearsal.
- [x] POM and three root skill values agree in the no-Console release rehearsal. Exact fixture body bytes agree with `Content-Length`. Legacy Console and evaluation bytes are preserved in the untouched-scope fixture with the old module present.
- [x] Synthetic matching and rejected refs exercise the actual Maven tag preflight. No real release tag, workflow dispatch or Maven publication occurs.
- [x] Framework production remains at its prior snapshot version, scoped edits and baseline are attributed correctly, and the evidence names concrete commands and outputs for PR 2.5.14. Any unrun or failed check has its actual cause and named receiving ticket.
