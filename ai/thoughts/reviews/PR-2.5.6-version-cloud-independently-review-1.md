# PR 2.5.6 Code Review — Cycle 1

## Scope and Repository State

Reviewed the working tree against clean local base `4b5cb1896c6faa8aee4ff7428f71e9ebf5f9cb5c`, including the untracked `platform/VERSION` and the ticket's research and plans. The reviewed change covers the version sources, linker metadata, standalone and Full Cloud compatibility, asset and MCP metadata, native packaging and smoke, the existing K3s build caller, and the manual release workflow. The Git index was empty. Verification used local fixtures and temporary snapshots. No release or cluster operations ran.

## Findings

### [P2] Assert the extracted executable's Framework compatibility during archive smoke

- Location: `platform/internal/buildtool/main.go:75` and `platform/internal/buildtool/smoke.go:117`.
- A Cloud release can have the same product version as a previous local build that used a different Framework pin. The smoke command verified the checkout lock, then discarded the resolved Framework version. The extracted executable needed only the correct Cloud version and a syntactically resolved compatibility value to start.
- I linked a Console binary with Cloud `1.0.0-beta.11` and Framework `1.0.0-beta.9`, inserted it into the beta.11 archive, and generated its checksum. The normal smoke command returned exit 0 against a checkout pinned to `1.0.0-beta.10-SNAPSHOT`. An operator could therefore accept an archive that rejects the stated Framework target.
- Pass the verified Framework version to the extracted Console as an assertion in its existing version command. Preserve the ordinary product-only output and keep the assertion out of serving configuration.

## Findings Resolved in This Context

Smoke now passes the verified Framework value through `--version --expected-framework-compatibility-version`. The Console compares the linked value exactly before writing the product version. A targeted CLI test exercises a match, a mismatch, a blank assertion, and use without version mode. After rebuilding two native executables and packaging them in otherwise identical archives with matching sidecars, the beta.10-SNAPSHOT sample passed smoke and the beta.9 sample failed with the incompatibility diagnostic. Both binaries still returned beta.11 on ordinary `--version`. Re-review found no remaining actionable issues.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Cloud reports and packages its own version independently | `platform/VERSION`, `buildExecutable`, the asset version manifest, standalone bootstrap, both MCP constructors, package and skill validators | Both Windows executable product outputs, exact native archive and skill smoke, unequal-link metadata tests, and six Chromium tests using the matching archive executable | Implemented |
| The pinned starter and exact compatibility check follow Framework | `verifiedFrameworkVersion`, the standalone target factory, `cloudbackend.New`, the default trace processor, and the direct K3s linker split | Verified all 233 Framework inputs and compared the wrapper digest, nested starter digest, and starter compatibility property with the receipt. Linked client, proxy, trace, browser, and MCP tests passed. The wrong Framework binary failed archive smoke. | Implemented |
| Reject an inconsistent Cloud tag and tampered Framework inputs | `cloudVersionQuery`, `requireCloudTag`, and the complete Framework lock verifier | Matching and inconsistent beta.11 and beta.10 CLI tag assertions and the build tool's negative lock and version tests | Implemented |
| Update the manual workflow, version instructions and migration handoff link | Separate validation outputs in `.github/workflows/console-release.yml` and updated instructions in `platform/README.md` and `platform/release/README.md` | Workflow, docs and K3s command declarations passed in the build-tool suite. Python parsed the K3s verification driver. | Implemented |

## Active Project Guardrails

- The [design lens](../design-lens.md) records no active project-specific rules.
- Version reporting uses existing surfaces. The change keeps the shared compatibility checks and existing browser, REST and MCP authorization paths, including authorized download and deletion of incompatible saved uploads. The standalone product uses its existing loopback and pairing controls. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Console deployment profiles](../future/roadmap.md#console-deployment-profiles)
- The changes preserve the console's application-content and credential handling. The new smoke assertion takes a release metadata value and does not start the service.

## Open Questions and Assumptions

- The package smoke assertion establishes that the binary uses the Framework compatibility marker supplied by the verified lock. The final release candidate's exact Cloud commit, Framework commit and artifact-byte provenance remain the checks assigned to PR 2.5.17.

## Verification Results

The final rehearsal used `$reviewRoot` equal to `C:/Users/mgiacomi/AppData/Local/Temp/pr256-review-final-136fabd8980d43aca3b1721051ca7525`, with `$module="$reviewRoot/cloud/platform"`. The isolated source had Cloud beta.11 and the unchanged Framework lock.

- PASS — `go -C $module run ./internal/buildtool framework-inputs verify` reported all 233 files and commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The original lock's SHA-256 was `5f6d41341f261292a55017ef0e536ea04690a308546e57da22aadf9e907034f7`.
- PASS — `go -C $module run ./internal/buildtool cloud-version --expected-tag v1.0.0-beta.11` printed `1.0.0-beta.11`. The same command with `v1.0.0-beta.10` correctly exited nonzero.
- PASS — `go -C $module build -trimpath -ldflags $link -o $exe ./cmd/loomspan-console` with the two linker flags `-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.11` and `-X=github.com/loomspan/loomspan-cloud/platform/internal/release.frameworkCompatibilityVersion=FRAMEWORK`, once with `FRAMEWORK=1.0.0-beta.10-SNAPSHOT` and once with `FRAMEWORK=1.0.0-beta.9`. Both `--version` commands and the previously built linked Full Cloud executable reported beta.11.
- PASS — `go -C $module run ./internal/buildtool smoke --expected-version 1.0.0-beta.11 --archive $archive`. Before the fix the recomputed-checksum beta.9 archive incorrectly passed. With the final code the matching archive passed and the beta.9 archive failed during verification of the linked Framework compatibility. The matching archive SHA-256 was `03e1c69188d98aa9a64ca00e2755fc70b50cb81a4f29a368ec5c556b0fdd5755`.
- PASS — `go -C $module test ./cmd/loomspan-cloud ./cmd/loomspan-console ./internal/agentskills ./internal/buildtool ./internal/release ./internal/applicationclient ./internal/traceanalysis ./internal/browserapi ./internal/cloudbackend ./internal/console ./internal/mcpadapter ./internal/webassets -count=1 -timeout=5m`.
- PASS — `go -C platform test -ldflags $link ./cmd/loomspan-console ./internal/console ./internal/cloudbackend ./internal/browserapi ./internal/mcpadapter ./internal/traceanalysis ./internal/applicationclient -run '^(TestVersionFlag.*|TestLiveConsolePairsBootstrapsAndReleasesLocks|TestConsoleSavedUploadsOfflineAndAcrossTargets|TestConsoleMCPSavedUploadWorkflow|TestFullCloudProxyRequiresFrameworkCompatibility|TestFullCloudWiresSharedProxyWithoutStandaloneRoutes|TestCloudMCPAuthentication|TestCloudMCPSavedUploadWorkflow|TestPairingBootstrapAndProtectedPairingLink|TestStatelessStreamableHTTPInitializesListsAndCallsRuntime|TestProcessorValidTraceWritesBundle|TestClientConsumesCommittedInstanceFixtureOnlyAfterExactCompatibility)$' -count=1 -v`, with Cloud beta.11 and Framework beta.10-SNAPSHOT. The PostgreSQL-dependent case explicitly skipped.
- PASS — `npm --prefix "$module/web" run test:e2e -- target-context.spec.ts shell.spec.ts`. All six Chromium tests passed with Node.js 24.18.0 and npm 12.0.2. The browser process used the matching archive's executable, SHA-256 `c110043d1873bee480f82bdbc370c20f0b9f9a92d6360cdfe9815d7fe91abe4f`. It displayed Cloud beta.11, connected to Framework beta.10-SNAPSHOT, and rejected Cloud beta.11 as a Framework marker.
- PASS — Python `zipfile` and SHA-256 readback of the local `execution-engine/target/pinned-framework.json` and its corresponding wrapper independently confirmed the exact Framework commit, the wrapper and starter digests, and the embedded `consoleCompatibilityVersion=1.0.0-beta.10-SNAPSHOT`.
- PASS — `python -c 'import ast,pathlib; ast.parse(pathlib.Path("platform/deploy/k3s/phase1-acceptance/verify.py").read_text(encoding="utf-8"))'`, `gofmt -l` on the edited Go files, `git diff --check`, and `git diff --cached --check`.
- NOT RUN — Full repository Go and canonical native package rebuild from scratch in this review. Step 4 ran both canonical profiles and their entire Go and frontend suites. This review rebuilt the changed binary and independently exercised the actual archive smoke path, browser and all related Go packages.

## Residual Risks and Optional Developer Checks

- PR 2.5.9 owns native packaging on the remaining hosts. PR 2.5.11 owns live K3s verification and the disposable PostgreSQL fixture scenarios. PR 2.5.17 owns final candidate provenance and PR 2.5.19 owns public distribution.

## Disposition

`fixes-applied`. Both acceptance criteria have executable evidence. A fresh independent review is required because this context changed implementation, tests and documentation.
