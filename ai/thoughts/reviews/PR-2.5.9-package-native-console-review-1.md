# PR 2.5.9 Native Console Distributions Review — Cycle 1

## Scope and Repository State

Reviewed the PR 2.5.9 implementation against `c239c25` and the developer-approved post-phase verification in the [ticket](../tickets/PR-2.5.9-package-native-console.md#post-phase-verification). The workspace is on `45cab2f`, which contains the unrelated PR 2.5.12 review artifacts. Scope included the workflow, package smoke, native tests, release documentation, ticket, research, and both plans. The unrelated uncommitted PR 2.5.11 K3s guides, installer bundle test, research, and plans were excluded and preserved. No implementation files were changed during review.

## Findings

No actionable findings.

The DMG branch requires the exact local target artifact name and validates its checksum before invoking `hdiutil`. The attachment uses a private read-only mount. Required app and documentation paths reject linked parents or nonregular payloads. The skill validator rejects links and extra entries before the byte-for-byte comparison. Both package paths use the same exact Cloud and Framework version assertions and start the packaged executable with isolated writable state. The process exits before detach and detach errors contribute to the result. [Archive smoke](../../../platform/internal/buildtool/smoke.go) · [DMG package and mount](../../../platform/internal/buildtool/macos_package.go) · [Canonical skill validation](../../../platform/internal/agentskills/validate.go)

The manual workflow declares read-only contents access. Its matrix smokes all four downloads before retaining the exact files and sidecars. Aggregation requires the eight expected files in the exact target paths and rehashes their bytes before writing `SHA256SUMS`. Cloud revision and Framework pin remain separate. The macOS summary label records the beta packaging policy. Native inspection still supplies evidence of the actual signing and notarization state. [Manual workflow](../../../.github/workflows/console-release.yml) · [Phase release policy](../phases/go-backend-phase-5-console-cutover-and-distribution.md#repository-responsibilities)

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Complete canonical skill, per-artifact checksum, native executable startup | Strict ZIP and tarball extraction and shared package smoke. DMG gets read-only mount validation before the same executable checks. | Windows ZIP and Linux tarball verified for exact bytes, executable architecture, and all six canonical skill files. Canonical Windows smoke reran successfully. Linux startup passed in Step 4. | Implemented for local scope. macOS startup remains post-phase. |
| Both macOS formats verified and labeled unnotarized | Hosted matrix runs canonical smoke on the tarball and DMG. Release guidance and aggregate summary carry both labels. | Darwin arm64 buildtool tests cross-compiled. The actual workflow Bash routes both asset names and suppresses upload output on DMG smoke failure. Actual Mac archives, checksums, skill bytes, startup, and observed signing status are deferred. | Developer-approved deferral. |
| Exact downloaded bytes drive checksum handoff | Target-qualified uploads, exact expected file paths, byte-derived individual and combined hashes | Actual aggregation Bash accepted Windows and Linux retained archives with two non-native Mac fixture files and rejected five damaged or mislocated inputs. | Implemented. |
| Manual verification without publishing | `workflow_dispatch`, `contents: read`, pinned actions, workflow artifact upload | Workflow assertions and static review passed. | Implemented. |

## Active Project Guardrails

The design lens adds no active guardrails. The changes preserve the existing standalone loopback startup and version-compatibility model across browser, REST, and MCP. The PR does not change application interfaces or authentication. Release verification compares canonical bytes and uses no developer secrets or live targets. [Design lens](../design-lens.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Console deployment profiles](../future/roadmap.md#console-deployment-profiles)

## Open Questions and Assumptions

Native macOS verification will run on an authorized arm64 host or through the manual GitHub workflow after the candidate Cloud ref and its exact Framework pin are reachable. The workflow materializer fetches the pinned Framework commit and uses the configured read credential if required. A GitHub Release or release tag is unnecessary for the candidate-branch verification run. [Framework materialization](../../../.github/scripts/materialize-framework-inputs.sh) · [Manual workflow](../../../.github/workflows/console-release.yml)

## Verification Results

- PASS — `go -C platform test ./internal/buildtool ./internal/agentskills ./internal/release ./cmd/loomspan-console -run 'Test(MountedMacOSPackage|MacOS|ConsoleWorkflows|ReleasePackage|StrictSmoke|ArchiveSidecar|SmokeRequires)' -count=1 -timeout=5m` on Windows. Native-only and POSIX mode fixtures did not run on Windows.
- PASS — `go -C "$src/platform" test ./internal/buildtool ./internal/agentskills ./internal/release ./cmd/loomspan-console -count=1 -timeout=10m` in the exact-pin Windows snapshot matching all seven scoped implementation files.
- PASS — `go -C "$src/platform" run ./internal/buildtool smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive $zip` on the retained Windows ZIP. Canonical checksum, extracted skill, exact linked versions, and disposable loopback startup succeeded.
- PASS — `python -` with standard-library `zipfile`, `tarfile`, `struct`, and `hashlib`. The retained Windows and Linux archives matched their exact SHA-256 sidecars and all six canonical skill files. The executable headers identified amd64 PE and amd64 ELF respectively, with mode `0755` for the Linux archive entry.
- PASS — `python -` with `C:\Program Files\Git\bin\bash.exe --noprofile --norc -c` executing the checked-in smoke and aggregate `run` bodies. The smoke routing invoked all required names and produced no upload output after injected DMG failure. Aggregate verification computed the exact combined hash manifest and rejected missing, duplicate, changed, misnamed, and wrong-target paths. The first Git Bash attempt under the default sandbox reported a Windows runtime-object access error and passed under approved access.
- PASS — `go -C platform test -c -o $output ./internal/buildtool` with `GOOS=darwin`, `GOARCH=arm64`, and `CGO_ENABLED=0`. `go version -m $output` confirmed the target.
- PASS — `git diff --check`.
- FAIL — `wsl.exe --distribution Ubuntu --exec /bin/true` timed out in a bounded host probe. It did not run any Linux checks.
- NOT RUN — Fresh Linux startup in this review because WSL2 was unresponsive. Step 4 verified startup from the same retained Linux tarball now checked independently by SHA-256.
- NOT RUN — `TestMacOSNativeApplicationAndDiskImage` and actual macOS tarball and DMG builds, native smoke, and signing inspection. The developer deferred this evidence to post-phase verification.

## Residual Risks and Optional Developer Checks

- Retain both actual macOS artifacts and check their observed checksums, exact skill and version, native startup, and signing and notarization status before using those files in the publisher rehearsal or final candidate. Finder interaction remains optional. [Post-phase verification](../tickets/PR-2.5.9-package-native-console.md#post-phase-verification)

## Disposition

- `clean` for the developer-approved local scope. No implementation changes. Native macOS evidence remains open for post-phase follow-up.
