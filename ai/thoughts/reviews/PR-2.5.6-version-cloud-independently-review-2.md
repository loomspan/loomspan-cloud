# PR 2.5.6 Code Review — Cycle 2

## Scope and Repository State

Reviewed the current working tree against Cloud baseline `4b5cb18`. The index was empty. Scope covered the untracked `platform/VERSION`, build and release tooling, both Go profiles, trace readers, browser version and target fixtures, skill packaging, K3s driver, and documentation. The Framework lock and evaluation inputs were unchanged. Verification used a disposable snapshot and the exact Framework object from the local checkout.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. Only this review artifact was added.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Cloud owns both product versions and the archive and skill metadata | `platform/VERSION`, `internal/buildtool/main.go`, `internal/buildtool/runner.go`, `internal/buildtool/package.go`, and `internal/agentskills/validate.go` carry the exact Cloud value. The CLI, MCP initialization, standalone browser bootstrap and asset manifest consume the product version. | Both independently built Windows binaries and the embedded asset manifest reported `1.0.0-beta.11`. Matching ZIP smoke passed with the canonical beta.11 skill. Browser and linked MCP tests passed. | Implemented |
| Exact Framework compatibility and one verified pin | The verified POM value is linked separately and consumed by standalone target creation, Full Cloud's proxy, and trace analysis. The archive smoke asserts the linked compatibility version. | Reusing beta.11 on both ZIPs isolated the Framework marker. Smoke accepted `1.0.0-beta.10-SNAPSHOT` and rejected `1.0.0-beta.9`. Chromium and the Full Cloud composition test accepted the Framework target marker and rejected the Cloud marker. The actual nested starter bytes and embedded metadata matched the Framework lock and receipt. | Implemented |
| Reject a mismatched Cloud tag or a changed locked input | `cloud-version --expected-tag` asserts the Cloud version. The package path verifies complete Framework input membership and bytes before running the build. | Exact beta.11 tag assertion passed. A beta.10 tag and passing the Framework marker as the Cloud package version failed. Mutating the POM or one file from either corpus blocked both the version query and package. Exact-byte restoration recovered all 233 inputs. | Implemented |
| Update assertions and document version ownership and handoff | Manual workflow keeps read-only permissions, checks tag refs and has separate version outputs. Package jobs and aggregation use the Cloud output. The build and release notes document independent ownership and snapshot identification. | Repository contract tests passed. The replacement migration link resolves to the tracked `Handoff and deferred work` heading. The Phase 1 driver passed Python AST parsing and repository contract tests for both linker values. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The Full Cloud interface contract continues to use the shared, authorized proxy and trace reader for application diagnostics. Standalone target checks still use the authenticated application client. The change does not add a new application access path or alter credential handling. [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- Product releases can vary while the compatibility check compares the complete Framework marker. The exact lock bytes were identical in the shared checkout and the rehearsal. [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)

## Open Questions and Assumptions

None. The Windows archive pair used independently rebuilt executables and canonical release and skill files. Implementation separately exercised the canonical archive writer with the pinned build toolchain. The review reused the verified beta.11 browser assets and existing pinned Chromium distribution and verified the final executables through real startup and browser requests.

## Verification Results

- PASS — `go -C platform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework`, `go -C platform run ./internal/buildtool framework-inputs verify`, and `go -C platform run ./internal/buildtool framework-inputs version` — local commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, 233 files, Framework `1.0.0-beta.10-SNAPSHOT`.
- PASS — `go -C platform run ./internal/buildtool cloud-version --expected-tag v1.0.0-beta.11`. Expected nonzero results for `go -C platform run ./internal/buildtool cloud-version --expected-tag v1.0.0-beta.10` and `go -C platform run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT`.
- PASS — `go -C platform build -o build/review-buildtool.exe ./internal/buildtool` and the resulting `review-buildtool.exe framework-inputs version` and `review-buildtool.exe package --expected-version 1.0.0-beta.11` — both commands named the modified path and refused each changed file. Exercised `pom.xml`, `loomspan-console-fixtures/application-artifact/download-response.json`, and `loomspan-variable-fixtures/collision/expected.json` independently. `review-buildtool.exe framework-inputs verify` passed after restoration.
- PASS — `go -C platform build -trimpath -ldflags $links -o build/loomspan-console.exe ./cmd/loomspan-console` and the corresponding `go -C platform build -trimpath -ldflags $links -o build/loomspan-cloud.exe ./cmd/loomspan-cloud`. Set `$links` to `-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.11 -X=github.com/loomspan/loomspan-cloud/platform/internal/release.frameworkCompatibilityVersion=1.0.0-beta.10-SNAPSHOT`. Both `--version` invocations reported beta.11. Rebuilt Console with only its Framework link changed to beta.9 for the negative archive.
- PASS — `go -C platform run ./internal/buildtool smoke --expected-version 1.0.0-beta.11 --archive ../review-archives/matching/loomspan-console-1.0.0-beta.11-windows-x86_64.zip` verified version, skill, checksum, and startup. Substituting `../review-archives/mismatch/loomspan-console-1.0.0-beta.11-windows-x86_64.zip` failed the linked compatibility assertion as expected. Both archives shared the beta.11 product value.
- PASS — `npm --prefix platform/web run test:e2e -- target-context.spec.ts shell.spec.ts` — all six Chromium cases against the independently built Console passed. The sidebar showed beta.11 and the target check reported exact expected and observed values on mismatch.
- PASS with isolated retry — `go -C platform test ./internal/buildtool ./internal/release ./internal/agentskills ./internal/applicationclient ./internal/traceanalysis ./internal/browserapi ./internal/mcpadapter ./internal/webassets ./cmd/loomspan-console ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/console -count=1 -timeout=15m`. All packages except `internal/cloudbackend` passed on the corrected snapshot. Its unchanged `TestRetainedRunOpenOriginal/namespace_swap` encountered a Windows temporary-directory rename access error. `go -C platform test ./internal/cloudbackend -run '^TestRetainedRunOpenOriginal$' -count=3` and `go -C platform test ./internal/cloudbackend -count=1` then passed. The first snapshot attempt briefly used an unmodified quoted skill marker. Corrected the temporary copy and reran the affected checks.
- PASS — `go -C platform test -ldflags $links ./internal/console ./internal/cloudbackend ./internal/browserapi ./internal/mcpadapter ./internal/traceanalysis ./internal/applicationclient -run '^(TestLiveConsolePairsBootstrapsAndReleasesLocks|TestConsoleSavedUploadsOfflineAndAcrossTargets|TestFullCloudProxyRequiresFrameworkCompatibility|TestCloudMCPAuthentication|TestPairingBootstrapAndProtectedPairingLink|TestStatelessStreamableHTTPInitializesListsAndCallsRuntime|TestProcessorValidTraceWritesBundle|TestClientConsumesCommittedInstanceFixtureOnlyAfterExactCompatibility)$' -count=1 -v` — all eight selected tests passed with unequal linked values.
- PASS — Python `zipfile`, `hashlib` and `json` inspection verified the actual wrapper receipt, wrapper digest, matching nested starter digest and embedded `META-INF/loomspan-release.properties`. Framework lock SHA-256 was `5f6d41341f261292a55017ef0e536ea04690a308546e57da22aadf9e907034f7`.
- PASS — `python -c 'import ast, pathlib; ast.parse(pathlib.Path("platform/deploy/k3s/phase1-acceptance/verify.py").read_text(encoding="utf-8"))'`, `git diff --check` and `git diff --cached --check`.

## Residual Risks and Optional Developer Checks

- Native Linux and macOS archive startup and signing are owned by PR 2.5.9. PR 2.5.11 covers the actual K3s rollout and deployed diagnostics, and PR 2.5.17 owns final release-candidate receipts. The Full Cloud saved-upload PostgreSQL integration requires a disposable loopback database, which was unavailable for this review. No deployment, Git synchronization, tag, or publication ran.

## Disposition

`clean`. Both acceptance criteria have executable evidence. This review found no actionable issues and made no implementation changes.
