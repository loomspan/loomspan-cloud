# PR 2.5.14 Framework Console retirement testing plan

## Change Summary

Verify actual retirement of Framework's duplicate Console module and tag publisher while the Java starter, root producers, Framework skills and versioning remain operational. Verify Cloud builds standalone and Full Cloud against the exact cleaned Framework tree by way of its normal lock and materializer. Track the prior import and downstream consumer dispositions as acceptance evidence. [Implementation plan](PR-2.5.14-retire-framework-console.md) · [Ticket](../tickets/PR-2.5.14-retire-framework-console.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Ownership and deletion | A divergent file or moved behavior is discarded | Case-sensitive relative-path sets at both baselines, `4046cbcf..4b0b775` scoped history and name-status delta, proof of moved root tests and three archived shell cases |
| CI and releases | An old tag workflow survives or Framework release checks stop working | Actual file absence, reviewed owner workflow comparison, root tests, exact tag-guard shell extraction, Maven archive verification without publishing |
| Version and producer inputs | A retired path still gates versioning, or canonical corpus bytes change | Root Python no-Console version and `Content-Length` coverage, five Java producer suites, no source changes in both root corpora, full candidate lock equality |
| Local checkout and provenance | Cleanup destroys pre-existing files or Cloud builds from the prior pin | Verified relocation and fresh Git roots, one exact cleaned Framework object for lock, materialization and both builds, real Cloud lock unchanged |
| Downstream instructions | Active users still follow an old Framework build path | Exact path scan recorded for PR 2.5.15 across all seven named repos, with current references and valid preserved boundaries distinguished |

## Existing Coverage and Environment Constraints

Framework `scripts/tests/test_framework_verification_contract.py` covers root CI, the frozen `skills-ref` revision and the independent unsigned Maven workflow. `scripts/tests/test_loomspan_version.py` already exercises version changes in a disposable Git checkout with no Console tree and verifies the derived fixture byte length. `scripts/tests/test_skill_install_contract.py` covers independent Framework and Cloud skill sources. The actual root Java producer classes are `ConsoleTraceFixtureCorpusTest`, `ConsoleRestFixtureCorpusTest`, `ConsoleSseFixtureCorpusTest`, `ConsoleArtifactFixtureCorpusTest`, and `VariableMarkerFixtureTest`. Cloud `platform/web/src/app/routes.test.tsx` owns the migrated tests and profile boundaries. [Prior Framework verification](PR-2.5.12-preserve-framework-checks-testing.md#implementation-verification) · [Prior Cloud source evidence](../research/PR-2.5.14-retire-framework-console.md#existing-tests-and-fixtures)

Use Go 1.26.5, Node 24.18.0 and npm 12.0.2 for both Cloud builds. A previous run verified Windows Node/npm at `C:/Users/mgiacomi/AppData/Local/Temp/loomspan-node-24.18.0-4450c081c39e42c9b7c40de7fb386794/pinned-bin`, and WSL2 Linux tools at `/tmp/loomspan-pinned-linux.2Qx7ekc61l/bin`. Confirm availability and exact versions rather than changing the host installation. Windows standalone workspace/ACL tests have required approved full local filesystem access. Native Linux WSL runs need an isolated Linux-owned checkout or equivalent permissions. Reuse the exact cached Java 21, Maven Wrapper 3.9.11, JSLT and uv 0.11.7 tooling where available. The prior prepared Maven and uv caches under Cloud `platform/dist/p2512-*` are existing shared ticket assets. Preserve them for later work. Authorized toolchain dependency retrieval may be needed if exact caches miss. Project source comes only from the local Git objects. No actual tag, deployment, native macOS build or hosted publication is required here. [Cloud toolchains](../../../platform/README.md#exact-build-prerequisites) · [Windows runtime path evidence](PR-2.5.9-package-native-console-testing.md#existing-coverage-and-environment-constraints) · [WSL tooling evidence](PR-2.5.11-verify-installer-cutover-testing.md#safe-verification-commands)

## Failing Test First

- Name `test_duplicate_console_and_workflows_are_retired`.
- Type Framework source and workflow ownership regression.
- Location `loomspan-framework/scripts/tests/test_framework_verification_contract.py`, existing `FrameworkVerificationContractTest`.
- Arrange/Act/Assert — Add the test before the deletion. Inspect the Framework root and assert physical absence of `loomspan-console/`, `.github/workflows/console-ci.yml` and `.github/workflows/console-release.yml`. Use subtests to show each violation. Existing methods continue to assert the retained workflow and validator contracts.
- Expected pre-fix failure — Each of the three legacy paths exists in the pre-change checkout. Record the actual failure and verify the same test succeeds in the cleaned source.

## Tests to Add or Update

### 1. `test_duplicate_console_and_workflows_are_retired`

- Type source layout and workflow regression.
- Location Framework `scripts/tests/test_framework_verification_contract.py`.
- Proves explicit retirement while the existing test methods prove Framework CI and Maven workflow dependencies.
- Inputs actual Framework tree, workflow files, root validator project and lock. Confirm `git ls-tree -r --name-only` on the exact rehearsal commit returns zero legacy files. Separately verify compare-to-baseline workflow hashes and the surviving `publish.yml` Maven tag/dispatch separation.
- Isolation and edges — Use a local Git tree and inspect paths. Keep unrelated archives and old source history. Test the runtime repo checkout after preserving any remaining ignored files outside it.

### 2. Framework version, producer and skill checks

- Type existing root Python unit, skill lint and Java/Maven integration.
- Location Framework `scripts/tests/test_loomspan_version.py`, `scripts/tests/test_skill_install_contract.py`, root `src/test/`, and `.github/workflows/publish.yml`.
- Proves version checking, root skill identity, version updates and exact artifact-body `Content-Length`, together with retained Java trace, REST, SSE, download and variable comparisons.
- Inputs cleaned exact Framework source, three root skills, both unchanged root corpora, signed-off JSLT dependency, and root Maven profile. Check named Surefire files for actual cases and results, report any existing opt-in skips, and inspect binary/sources/Javadoc JAR contents and embedded Maven coordinates.
- Isolation and edges — Do snapshot `clean verify` without regeneration properties, then use a scratch-only release-version rehearsal for positive and negative synthetic `GITHUB_REF` values and unsigned `verify`. Use the actual Python block from `publish.yml` run in the candidate cwd. Snapshot, mismatched tag and branch ref fail. Matching release tag passes. No actual Git tag, Central credentials or upload job.

### 3. Cloud profiles consume the cleaned Framework object

- Type existing exact Git materializer, Go, browser and compiled profile checks.
- Location Cloud `platform/internal/buildtool/frameworkinputs.go`, `platform/framework-inputs.lock`, `platform/web/src/app/routes.test.tsx`, `platform/cmd/{loomspan-console,loomspan-cloud}`.
- Proves both canonical builders use the cleaned Framework commit, preserve independent Cloud version and Framework compatibility, and include verified assets. Run the actual standalone route file and record Console shell/product version, obsolete foundation deep route, and safe textual not-found coverage. Both builders run the rest of the appropriate module frontend and backend checks and embed the verified assets.
- Inputs exact local disposable Framework commit plus tree ID from PR 2.5.14, the currently checked-in 233-file lock for parity comparison, and a clean separate Cloud source directory from `13aec0e` plus any scoped documentation edit. Resolve the three Framework input paths by exact object and compare the new lock's `files` map to the existing lock while asserting the selected `commit` matches the new cleaned object. Run `framework-inputs commit`, `version`, and `verify` in the actual build directory and record observed values. Use exact candidate files and binary hashes for reproducibility.
- Isolation and edges — No real pin update. Preserve existing `.framework-inputs`, build outputs and original cache directories. Existing materializer tests cover tampering and absent objects, so runnable evidence uses the real cleaned object and reuses the canonical suite to exercise those cases. Both binaries may be checked directly without starting a deployed backend or external target.

### 4. Cross-repository audit and cleanup

- Type explicit checked-out Git path and source comparison, release handoff.
- Location Cloud Phase 5 responsibility paragraph, Framework old-tree tracked paths and maintained root code, `PR-2.5.14-retire-framework-console-testing.md` implementation evidence.
- Proves the exact imported inventory is reconciled, two validator files landed at the root and the old Go test's Framework-owned cases are covered in `test_framework_verification_contract.py` and `test_framework_authoring_contract.py`. The old directory has no remaining active build/runtime/workflow/maintenance consumer in Framework. Expected alternatives using Cloud's maintained path, packaged Console skills, and Framework's distinct canonical corpora remain valid.
- Inputs local Git objects only. Use the exact old and maintained tree paths and scoped history checks below. For downstream paths inspect `loomspan-sidecar/docs/console-setup.md`, `loomspan-sidecar-test-suite/skills-lock.json`, `loomspan-extensions/extensions/decisions/examples/support-triage/README.md`, `loomspan-venue-demo/docs/demo-walkthrough.md`, and `loomspan-website/public/index.html`. Confirm Sidecar's set-up and upgrade context, and report preserved valid Java fixture/runtime references in `loomspan-travel-demo` and `loomspan-cloud-test-suite`. Hand these paths and current source commit IDs to PR 2.5.15 without editing those repos.
- Isolation and edges — Before removing ignore rules record ignored and nonignored old subtree items. Perform the approved tracked deletion, then verify origin and destination and relocate only remaining old-tree user data in native PowerShell, following the implementation plan. Confirm the preserved destination and old root absence. Keep the build directory with the exact materialized inputs and linked binaries through independent review. After the real Framework commit, prove its tree equals the rehearsed tree. Retain only the relevant proof and reusable executable, and remove ticket-created no-longer-needed scratch directories by exact verified path. The relocation target and pre-existing caches remain preserved.

## Safe Verification Commands

### Import and current ownership

From the real Cloud checkout before deletion, run these local read-only checks and compare the relative-path lists case-sensitively after stripping `loomspan-console/` and `platform/` respectively. Capture exact full source identities to permit independent reconstruction.

```powershell
git rev-parse HEAD
git -C ../loomspan-framework rev-parse HEAD
git -C ../loomspan-framework ls-tree -r --name-only 4046cbcf -- loomspan-console
git ls-tree -r --name-only 13aec0e -- platform
git -C ../loomspan-framework log --oneline 4046cbcf..4b0b775 -- loomspan-console
git -C ../loomspan-framework diff --name-status 4046cbcf 4b0b775 -- loomspan-console
git -C ../loomspan-framework status --short --ignored=matching -- loomspan-console
git -C ../loomspan-framework ls-files --others --exclude-standard -- loomspan-console
```

After removal, inspect `git diff HEAD --name-status` in each real repo and compare against the authoring plan. Use `git ls-tree -r --name-only HEAD -- loomspan-console .github/workflows/console-ci.yml .github/workflows/console-release.yml` in the cleaned scratch commit and after the real local commit. Expect no results. Compare `git diff --exit-code 4b0b775 HEAD -- .github/workflows/framework-ci.yml .github/workflows/publish.yml pom.xml src loomspan-console-fixtures loomspan-variable-fixtures skills-ref-validation agent-skills` in the cleaned commit, plus a `git grep -n -I -e 'github.com/loomspan/loomspan-framework/loomspan-console' -e 'loomspan-console/build/' -e ':(exclude)loomspan-console/**' -e 'Retire the legacy Console tag publisher' HEAD -- . ':(exclude)ai/thoughts/**'` active-path check. Verify historical evidence, deliberate absence-test literals, Cloud-owned paths and corpora separately if a broad scan finds them. Record downstream actual matching paths at each local `HEAD`.

### Framework verification

From Framework or from the exact disposable cleaned clone as appropriate for the red and green checks:

```powershell
python -m unittest discover -s scripts/tests -p test_framework_verification_contract.py -k test_duplicate_console_and_workflows_are_retired -v
python scripts/loomspan_version.py check
python -m unittest discover scripts/tests -v
uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan
uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-docs
uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-install
```

In the exact cleaned snapshot, `./mvnw.cmd --batch-mode --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" clean verify` runs the full Java suite. Verify Surefire contains the five expected suites with nonzero counts, plus the API architecture test. If full output cannot clearly isolate the producers, use `./mvnw.cmd --batch-mode --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" '-Dtest=ConsoleTraceFixtureCorpusTest,ConsoleRestFixtureCorpusTest,ConsoleSseFixtureCorpusTest,ConsoleArtifactFixtureCorpusTest,VariableMarkerFixtureTest' '-Dsurefire.failIfNoSpecifiedTests=true' test`. Start with the prior exact local `p2512-m2` cache. Use `-o` only after verifying reset-safe availability for the selected goals. If JSLT is missing, use the existing `ai/scripts/install-jslt.ps1` with `-BuildDirectory` and `-MavenRepository` in authorized scope. Use `./mvnw` and equivalent quoting on POSIX.

In the scratch Framework repository only, check a synthetic snapshot tag against the live inline workflow guard and confirm refusal. Then run `python scripts/loomspan_version.py set 1.0.0-beta.10` from its clean worktree, `python scripts/loomspan_version.py check`, and `./mvnw.cmd --batch-mode --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -Prelease -DskipTests -Dgpg.skip=true verify`. The three Maven archives must exist and their binary `pom.properties` must name `ai.loomspan:loomspan-spring-boot-starter:1.0.0-beta.10`. Exercise the same guard with matching release, unequal release and branch synthetic refs. Record exact exit codes. The Cloud rehearsal pin references the cleaned snapshot commit before this disposable version change. No change to the actual Framework version or staging a real release tag.

### Cloud build verification

Run these commands from the isolated Cloud `platform/` after resolving `$cleanFrameworkRepository`, `$cleanFrameworkCommit` and the exact toolchain paths. Store only the candidate lock in this scratch checkout. Preflight `go version`, `node --version`, and `npm --version` with the pinned paths. Ensure exit checks and UTF-8 lock output, and compare lock JSON to the preserved original before proceeding.

```powershell
go run ./internal/buildtool framework-inputs lock --source $cleanFrameworkRepository --commit $cleanFrameworkCommit
go run ./internal/buildtool framework-inputs materialize --source $cleanFrameworkRepository
go run ./internal/buildtool framework-inputs verify
go run ./internal/buildtool framework-inputs commit
go run ./internal/buildtool framework-inputs version
go run ./internal/buildtool build --expected-version 1.0.0-beta.10-SNAPSHOT
npm --prefix web test -- src/app/routes.test.tsx
go run ./internal/buildtool build-cloud --expected-version 1.0.0-beta.10-SNAPSHOT
./build/loomspan-console.exe --version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT
./build/loomspan-cloud.exe --version
./build/loomspan-cloud.exe --verify-assets
Get-FileHash -Algorithm SHA256 -LiteralPath ./build/loomspan-console.exe,./build/loomspan-cloud.exe
```

On POSIX use the native binary names without `.exe` and `sha256sum`. Keep the same Cloud scratch and exact Framework pin for both builds. Independently confirm the user checkout still has byte-identical `platform/framework-inputs.lock`, product `platform/VERSION`, and clean status except named ticket artifacts. `git diff --check` and `git diff --cached --check` run in both real checkouts for any possible staging layout. No real deployment or hosted operation is needed.

## Optional Developer Checks

None for PR 2.5.14. Received downstream setup changes, real Framework release tagging, native macOS verification, the genuine six-archive rehearsal and hosted publication are later gates with their own requirements.

## Exit Criteria

- [x] Record the intended red and subsequent green. Both old workflows and the complete tracked duplicate are absent in the verified Framework source.
- [x] Framework root CI and Maven workflow remain byte-identical to the reviewed baseline. Root skills, Python/version checks, full Java verification, all five producer comparisons, unsigned release preflight and actual inline tag guard have observed results.
- [x] The exact cleaned Framework source and verified Cloud lock are recorded. All locked input file paths and digests match the preserved POM and corpora. Both Cloud canonical builds and the three moved standalone cases pass.
- [x] Record binary hashes, source snapshots, linked version results, and the intended Console executable or equivalent provable build inputs for PR 2.5.15. The real Cloud pin and both release versions remain unchanged.
- [x] Account for the entire import and every later change in the retired module. Verify current in-repo paths and list outstanding downstream paths/receiving ticket.
- [x] Preserve pre-existing local artifacts via scoped relocation and keep the exact relevant handoff. No sync, tags in real repos, hosted operations or publication occurred.
- [ ] Remove unused task-created verification data once review and commit finish.

## Implementation verification

### Framework ownership and local files

- The case-sensitive import comparison found 542 Framework paths at `4046cbcf` and 541 corresponding Cloud paths at `13aec0e`. The only unmatched file was `web/src/app/App.test.tsx`. Framework `4b0b775` had 540 tracked duplicate paths. `git log 4046cbcf..4b0b775 -- loomspan-console` returned only `4d6d2e5`. Its two validator files moved to the Framework root and its Go declaration test was narrowed after root Framework coverage landed. None of those changes requires a transfer from the retired tree.
- The new `test_duplicate_console_and_workflows_are_retired` failed with all three intended paths present, then passed after their removal. The verified, no-remote rehearsal commit is `c08c985265442d3d36ab507a9ae7d59ea49935b9` with tree `0acb81f4340fc06605e00e803ff3365ca4caccda`. No tracked files remain for the duplicate or its workflows in that tree. The two Framework workflows, root POM and Java source, both root corpora, root validator and three root skills have zero tree diff against `4b0b775`. The real, uncommitted Framework checkout has the same 548-path delta and matching normalized Git blob IDs for every changed file.
- The old Framework directory's remaining local files moved intact by a verified same-volume directory rename to `C:/opendev/code/loomspan-framework-console-local-artifacts-pr2514`. All tracked duplicate paths were absent before the move. The old root is absent afterward, and the preserved destination contains the same immediate entries, including existing build outputs, local tools, dependencies and test data. Preserve this destination outside ticket cleanup. Neither checkout gained unrelated untracked source files.
- `python scripts/loomspan_version.py check`, all 20 cases from `python -m unittest discover scripts/tests -v`, and the three offline frozen skill validations passed in the cleaned snapshot with uv 0.11.7. Existing role, authentication and exact Framework compatibility guidance remains in place, and the active legacy-reference scan in cleaned Framework found no retired source consumers. The Cloud phase record now distinguishes the original import inventory from PR 2.5.12's later Framework-only changes. The real Cloud lock and both product version sources are unchanged.

### Framework Java verification

- The first offline full run executed 2,594 tests and hit one timing failure in the unchanged `NamespaceSettingsTest.parentDeadlineContinuesAndEachChildUsesItsCapturedMissionTimeout`. The observed nested child deadline message arrived where the test expected the parent deadline message. The focused Maven rerun with `-Dtest=NamespaceSettingsTest -Dsurefire.failIfNoSpecifiedTests=true test` passed both tests.
- The complete rerun of `./mvnw.cmd --offline --batch-mode --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" clean verify` on the exact snapshot exited 0 with 2,594 tests, no failures or errors, and two existing `Pr18RecordedHandoffDiagnosticTest` skips gated on `pr18.diagnostic`. No Maven retry flags or source changes were applied between the full runs.
- The passing full-suite Surefire results show 18 trace producer comparisons, two REST, one SSE, one artifact and 11 variable-marker comparisons. All eight `LoomspanPublicSurfaceArchitectureTest` cases passed.

### Unsigned Framework release preflight

- The actual Python tag predicate from `.github/workflows/publish.yml` returned 1 for the scratch snapshot tag. The scratch-only `python scripts/loomspan_version.py set 1.0.0-beta.10` changed 94 tracked files and `check` passed. The same predicate returned 0 for `refs/tags/v1.0.0-beta.10` and 1 for `refs/tags/v1.0.0-beta.11` and `refs/heads/main`. No actual tags or publish jobs ran. The independent byte count for the artifact fixture and `Content-Length` both measured 2,551 bytes.
- Java 21.0.2 and Maven Wrapper 3.9.11 passed `./mvnw.cmd --offline --batch-mode --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -Prelease -DskipTests -Dgpg.skip=true verify` with `platform/dist/p2512-m2`. Verified all three archives with `ZipFile.testzip()`, the binary coordinate `ai.loomspan:loomspan-spring-boot-starter:1.0.0-beta.10`, and the expected class, Java source and Javadoc index.

| Verified release archive | SHA-256 |
| --- | --- |
| Binary starter JAR | `86fc7d8b01fd3d624318210a4f57961fc5de55bc906bfd78083d6e96555b7269` |
| Sources JAR | `a6e24b7def0d6d55a7f0eaf56cd59b6ab8d3b9271f2febdaba5936313e759629` |
| Javadoc JAR | `ef803025a625d1fe1fa43924b5009a12b7948a1f284376e408dd55cc193ad976` |

### Downstream handoff

PR 2.5.15 owns the remaining active references. The tracked checks ran against the local heads below and made no downstream edits.

| Local repository and commit | Observed path and disposition |
| --- | --- |
| Sidecar `e1d7395` | `docs/console-setup.md` lines 37 and 48 still point to the old release guide and skill. Preserve the related Java target and upgrade guidance while switching the source. |
| Sidecar test suite `a1e6db3` | `skills-lock.json` line 10 still selects the old Framework Console skill. Regenerate only Console-owned lock and managed copy entries from Cloud. |
| Extensions `a6de396` | `extensions/decisions/examples/support-triage/README.md` lines 134 and 145 still name the old sibling module and Windows executable. |
| Venue demo `e854b23` | `docs/demo-walkthrough.md` line 119 points to the old Framework Console README at `d202b204ea41a9cfee0364221888df157b469bc3`. |
| Website `41597f7` | The Console link in `public/index.html` line 294 points to the duplicate on Framework `main`. |
| Travel demo `f394c7f` | No active old module link found in the scoped scan. The named Framework corpus under `loomspan-console-fixtures` remains valid. |
| Cloud test suite `6f4f192` | No active old module link found in the scoped scan. The K3s engine transport credential guidance remains valid. |

### Cloud canonical builds and executable handoff

- Read Cloud Git baseline `13aec0eee93b4f7f0578df2fdb82fc34da0f225d` and applied only this ticket's phase-document update in the separate Ubuntu WSL2 verification checkout. The scratch source was backed by the actual Cloud Git object for tests that archive `HEAD`. Its only other tracked change was the temporary lock. Ran `framework-inputs lock --source <isolated-Framework-repo> --commit c08c985265442d3d36ab507a9ae7d59ea49935b9`, `materialize --source <isolated-Framework-repo>`, `verify`, `commit`, and `version`. All 233 file paths and SHA-256 entries matched the checked-in lock, while the commit field identified the exact cleaned Framework object and reported `1.0.0-beta.10-SNAPSHOT`. The checked-in Cloud lock SHA-256 remained `5f6d41341f261292a55017ef0e536ea04690a308546e57da22aadf9e907034f7`.
- On pinned Go 1.26.5, Node 24.18.0, and npm 12.0.2, `go run ./internal/buildtool build --expected-version 1.0.0-beta.10-SNAPSHOT` and `go run ./internal/buildtool build-cloud --expected-version 1.0.0-beta.10-SNAPSHOT` both exited 0 with offline npm, `GOFLAGS=-p=2`, and `VITEST_MAX_WORKERS=4`. Each executed its full Go test and frontend coverage steps. Each frontend run passed all 691 tests across 55 files. `npm --prefix web test -- src/app/routes.test.tsx` separately passed all five cases, including the shell and product version, removed foundation route, and safe textual not-found behavior carried from the old tree.
- The first full Cloud attempt preceded attaching the scratch Git metadata, which caused `TestHostedFrameworkFetchUsesExactUnpublishedObject` to fail, and reported a loopback listener bind error in `TestReadyFailureAndCancellation`. Both tests passed focused reruns. A subsequent concurrent run hit the existing `CloudApplicationWorkspace.test.tsx` asynchronous timeout. The complete rerun passed both canonical commands after ensuring local Git metadata and limiting Go and frontend workers. No application source changes were made to bypass those tests.
- The Linux standalone executable passed `--version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT`. The Linux Full Cloud executable reported the same product version and `--verify-assets` reported both the exact product and Framework compatibility versions. A Windows amd64 v1 Console executable was linked from the same WSL source and verified assets using `GOOS=windows GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0 go build -trimpath -ldflags <the same product and Framework version links> -o <handoff-exe> ./cmd/loomspan-console`. `go version -m` identified the canonical standalone command and target, and running the Windows executable natively with the exact compatibility assertion passed. It is the PR 2.5.15 support-triage executable.

| Executable or handoff | SHA-256 |
| --- | --- |
| Canonical Linux standalone Console | `51b55a75b95088385a997a1c2104670267edf2270f4db52ddd63b18c1223e580` |
| Canonical Linux Full Cloud | `3d82def397b6d0ba01288894468ccde9f32e4c064f26cf81d25fd210298e3cf4` |
| Windows standalone `loomspan-console.exe` | `00e0437dca45adb8edb6ec801a306c1f009929f434a874b261d3490e93fe1c5d` |
| Verified temporary lock `framework-inputs.verified.lock` | `cfe9ce991e5b1812fd09f4f8b5edc2732616df63ff6be0e329ae28ba29dbafad` |
| Local exact Framework object transfer `framework.bundle` | `1d61f9dcae0fd1179a44d8477467d0d6a1a17c6cdcd3b640317c1ac673ec0162` |

The three named handoff files are at `platform/dist/p2514-handoff/`. They are separate from the expendable Windows scratch `platform/dist/p2514/` and Linux scratch `/tmp/loomspan-pr2514-build.9cCvQ4x5`, which remain until the independent review and actual local Framework commit comparison finish. No source sync, real release tags, hosted jobs, or publication ran.

### Local closeout

Framework commit `83824c22a4e3ced276299ff2421ba8f8594c6b2d` has the exact verified tree `0acb81f4340fc06605e00e803ff3365ca4caccda`. The Windows and WSL2 scratch trees were removed after that comparison. The three handoff files and the relocated pre-existing local Framework artifacts are retained for their separate uses. [Independent review](../reviews/PR-2.5.14-retire-framework-console-review-1.md)
