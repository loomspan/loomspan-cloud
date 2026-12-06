# PR 2.5.9 Native Console Distributions Testing Plan

## Change Summary

Verify the four native Console downloads with the same consumer checks, including the mounted macOS DMG. Preserve the tested package bytes and recompute the combined checksums in the manual workflow. [Ticket](../tickets/PR-2.5.9-package-native-console.md) · [Implementation plan](PR-2.5.9-package-native-console.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| DMG attachment and cleanup | Wrong volume, incorrect DMG contents, or lingering mount/process | Native read-only attach at a private path, structural and exact skill checks, induced validation failure, cleanup evidence, and actual packaged startup |
| Package integrity and runtime versions | Correct archive name with altered bytes, wrong skill, or a binary linked to a different Framework source | Exact sidecar validation, native executable Cloud version and linked Framework assertion, six-file byte comparison |
| Manual verification | Matching sidecar names hide missing, replaced, or duplicated downloads in aggregation | Exact matrix upload paths and full-file hashing in an aggregation fixture, with preserved read-only workflow and exact Framework provenance |
| Host availability and handoff | Linux emulation or a cross-build is mistaken for native macOS acceptance | Path-specific status and observed checksums, actual Darwin arm64 smoke for both formats, and explicit host dependency when it cannot run |

## Existing Coverage and Environment Constraints

`smoke_test.go` exercises ZIP and tarball path containment, exact skill inventory, invalid checksum, and linked product version. `macos_package_test.go` already creates a real app and DMG on Darwin arm64 using ad-hoc signing. The existing workflow test validates YAML, pins, native targets, and read-only permissions. The design lens has no active additional guardrails. [Existing tests](../../../platform/internal/buildtool/smoke_test.go) · [Native test](../../../platform/internal/buildtool/macos_package_test.go) · [Workflow assertions](../../../platform/internal/buildtool/projectdeclarations_test.go) · [Design lens](../design-lens.md)

The canonical path needs Go 1.26.5, Node 24.18.0 and npm 12.0.2. Windows pinned Node/npm is available from the temporary directory recorded in [PR 2.5.6 research](../research/PR-2.5.6-version-cloud-independently.md#dependencies-and-operational-constraints). The verified native Linux tools are at `/tmp/loomspan-pinned-linux.2Qx7ekc61l/bin` in Ubuntu WSL2. Extract Linux Cloud snapshots into the native WSL filesystem so profile, workspace and file mode tests can use Linux permissions. Run the Windows package build and smoke with authorized temporary-directory ACL access. Build in clean snapshots so an ignored `.framework-inputs/target` from an unrelated generation cannot interfere. Allow trusted pinned package dependencies where the environment supports them. Use the exact local Framework Git objects for source acquisition.

No authorized macOS arm64 host is known at planning time. `hdiutil`, `codesign` and the native icon builders must execute on macOS for actual package evidence. The manual workflow remains a checked-in verification path after it becomes accessible to its runners. This ticket's current local checks use local source and require neither a hosted workflow run nor Apple credential access. [Research constraints](../research/PR-2.5.9-package-native-console.md#dependencies-and-operational-constraints)

## Failing Test First

- Name `TestConsoleWorkflowsRequireCompleteNativeVerification`.
- Type Repository configuration regression.
- Location `platform/internal/buildtool/projectdeclarations_test.go`.
- Arrange/Act/Assert. Read the manual workflow and assert the Darwin DMG step invokes canonical `smoke` with the versioned `.dmg` path. Assert the native payload and sidecar paths reach aggregate verification, and aggregate is wired to hash the archive bytes before retaining `SHA256SUMS`.
- Expected pre-fix failure. Current DMG verification invokes `hdiutil verify` alone and aggregation only downloads and checks sidecar text. Run `go -C platform test ./internal/buildtool -run '^TestConsoleWorkflowsRequireCompleteNativeVerification$' -count=1` before changing the workflow.

## Tests to Add or Update

### 1. `TestMountedMacOSPackageValidation`

- Type Portable local-filesystem regression.
- Location `platform/internal/buildtool/macos_package_test.go` or `smoke_test.go`, beside the actual validator.
- Proves the image payload validator accepts the exact expected skill and package layout, and refuses altered or missing references, an extra skill entry, external symlinks, and missing or nonexecutable app payloads before reaching version or process startup.
- Inputs. Temporary volume-shaped directory using a copied canonical skill and generated test files. Reuse the required app entries and `Applications` shortcut from the macOS packager. Use a borrowed external temp directory for symlink targets. Windows fixtures can skip individual mode/link cases with an explicit reason if permissions prevent creating them. The POSIX test should exercise those cases.
- Preserve existing strict archive tests for archive traversal and unexpected entries. Cover unsupported DMG host and exact filename/checksum refusal without needing `hdiutil`, testing the platform/name decision through the smallest helper or command entry point already in use.

### 2. `TestMacOSNativeApplicationAndDiskImage`

- Type Darwin arm64 native integration.
- Location `platform/internal/buildtool/macos_package_test.go`.
- Proves that the existing native fixture's read-only DMG attaches at the chosen private location, contains the correct app and full skill, and detaches after successful and failed payload validation. Ensure the deliberate `Applications` shortcut is never traversed by the verification path. Check invalid checksum fails before attach where the helper allows direct testing.
- Keep the existing ad-hoc integrity check. Verify the fixture with native tools, and reserve release executable startup for the actual package commands in the native run.

### 3. `TestConsoleWorkflowsRequireCompleteNativeVerification` and existing workflow assertions

- Type Repository declaration and safe aggregation check.
- Location `platform/internal/buildtool/projectdeclarations_test.go` and the workflow's existing shell aggregation boundary.
- Proves the manual workflow has exactly the supported native target list, smoke handles both macOS formats, and uploads specify the exact package names and their matching sidecars. Ensure the aggregate job verifies the inventory and bytes, and the summary separates the Cloud source revision from the tested Framework version and commit while labeling both macOS artifacts unnotarized.
- Run the exact checked-in aggregate shell body against temporary runner-shaped input with four small files and real matching sidecars. Extract the `run` scalar using the workflow YAML parser or run the shared shell script directly if the implementation factors out the existing body. An exact set should pass. Delete one archive, duplicate a filename in a second artifact directory, change an archive while retaining its sidecar, and point a sidecar to a different name in independent attempts. Require nonzero exit before a successful combined manifest result. No GitHub calls are needed for this fixture.

### 4. Real native release package verification

- Type Canonical package and consumer smoke on three hosts.
- Location `platform/internal/buildtool`, exact checkout candidate and retained `platform/dist/native-console/pr-2.5.9/` files.
- Proves the documented command produces all four distributions from the current source and Framework lock. `smoke` verifies the exact returned executable version, linked Framework compatibility, skill inventory and bytes, and startup at the local pairing page. For DMG, the checks use its mounted executable and skill directly. An independent sum confirms the exact verified bytes.
- Compare the canonical skill files against the verified artifact. Capture the source revision and working-tree implementation files, Cloud version, verified Framework pin, host OS/CPU, absolute artifact locations, computed SHA-256 values, and command exit outcomes. Indicate ad-hoc app signing and the absence of a stapled notarization ticket for the macOS outputs based on observed native results.

## Safe Verification Commands

- Focused portable run `go -C platform test ./internal/buildtool -run '^(TestMountedMacOSPackageValidation|TestConsoleWorkflowsRequireCompleteNativeVerification|TestArchiveSidecarMismatchFailsClosed|TestStrictSmokeRequiresExactRuntimeDebuggingSkill|TestSmokeRequiresExactExecutableVersion|TestConsoleWorkflowsArePinnedAndLeastPrivilege|TestReleaseDocumentationReferencesCanonicalSkillContract|TestMacOS.*)$' -count=1`.
- Related run in a snapshot with verified Framework inputs `go -C platform test ./internal/buildtool ./internal/agentskills ./internal/release ./cmd/loomspan-console -count=1 -timeout=20m`. Capture native tests that skip by platform. Use `git diff --check` and `git diff --cached --check` in the source working tree.
- Optional diagnostic cross-compilation on the existing host uses `GOOS=darwin GOARCH=arm64 go test -c -o $TEMP_BINARY ./internal/buildtool` from `platform` with target variables scoped to the command or shell. Record it as a compile result. Native fixture and startup rows remain separate.
- Canonical native run in each isolated candidate snapshot. Overlay only this ticket's changed inputs from the Cloud working tree if implementation precedes the final local commit. Verify each file delivered to any authorized Mac against that exact snapshot. Ensure `dist/` starts fresh in each host snapshot. Run the following using each host's own native executable toolchain from `platform`.

  ```sh
  go run ./internal/buildtool framework-inputs materialize --source "$FRAMEWORK_LOCAL_GIT"
  go run ./internal/buildtool framework-inputs verify
  VERSION=$(go run ./internal/buildtool cloud-version)
  go run ./internal/buildtool framework-inputs version
  go run ./internal/buildtool framework-inputs commit
  go run ./internal/buildtool package --expected-version "$VERSION"
  ```

  Use `$VERSION` and `$ARCHIVE` PowerShell variables with equivalent commands on Windows. On Darwin arm64, run in a temporary process environment with `LOOMSPAN_MACOS_SIGNING_IDENTITY`, `LOOMSPAN_MACOS_NOTARY_KEY_PATH`, `LOOMSPAN_MACOS_NOTARY_KEY_ID`, and `LOOMSPAN_MACOS_NOTARY_ISSUER_ID` unset. Leave a 20-minute per-package Go test budget where the Windows K3s suite warrants it. The canonical runner covers Go and browser unit/asset checks.

  | Required host | Native artifact passed as `--archive` to `go run ./internal/buildtool smoke --expected-version "$VERSION"` | Independent checksum |
  | --- | --- | --- |
  | Windows x86-64 | `dist/loomspan-console-$VERSION-windows-x86_64.zip` | `Get-FileHash -Algorithm SHA256 -LiteralPath $ARCHIVE`, compared with the exact sidecar entry |
  | Linux x86-64, WSL2 | `dist/loomspan-console-$VERSION-linux-x86_64.tar.gz` | `sha256sum -c` against its sidecar from `dist/` |
  | Darwin arm64 | `dist/loomspan-console-$VERSION-macos-arm64.tar.gz` | `shasum -a 256 -c` against its sidecar from `dist/` |
  | Darwin arm64 | `dist/loomspan-console-$VERSION-macos-arm64.dmg` | `shasum -a 256 -c` against its sidecar from `dist/`, with native `hdiutil verify` in the smoke path |

- On Darwin, run `go test ./internal/buildtool -run '^TestMacOSNativeApplicationAndDiskImage$' -count=1 -v` in addition to both production archive smoke commands. During native smoke or a scoped read-only inspection, capture the existing app signature details and verify the ad-hoc beta status and absence of a stapled ticket. Record hashes from the observed builds. Preserve DMG bytes rather than comparing rebuilt container hashes for reproducibility.
- If the Mac host is unavailable, mark the native fixture, both actual macOS package outputs, both SHA-256 entries, complete skill comparison on both formats, both startups, and observed signing state as unverified with the missing Darwin arm64 host as cause. Route remaining acceptance back to PR 2.5.9, with the precise evidence gap carried to PR 2.5.10 and PR 2.5.17. Preserve the Windows and Linux evidence. The hosted publication and any hosted execution beyond local scope remain with PR 2.5.19.

## Optional Developer Checks

- Optional Finder interaction after the required Darwin checks. Open the mounted image, confirm the app and `Applications` shortcut are visible, and try an ordinary app launch in a disposable test user context. No signing credentials or submission is needed for this observation.

## Exit Criteria

- [x] The workflow regression fails for checksum-only and DMG-integrity-only behavior before implementation and passes afterward.
- [ ] Relevant Go tests pass, including mounted payload refusals and native Mac attachment lifecycle on Darwin arm64.
- [ ] Windows ZIP, Linux tarball, macOS tarball and macOS DMG each have an independently validated checksum, exact canonical skill byte comparison, exact linked product/Framework assertion, and a successful normal packaged startup on the required host.
- [ ] The manual aggregate check rejects missing or changed archives and produces exact `SHA256SUMS` from the verified native downloads. The handoff names all four assets, Cloud revision and version, tested Framework pin, and both macOS files’ actual unnotarized status.
- [x] Verification preserves existing artifacts and limits any runtime listeners to isolated loopback. Report optional observations as such and carry any required missing evidence with its actual status.

## Implementation verification

- Cloud candidate base `c239c25aa11995703d06693a2728af711e7b5629` plus the seven PR 2.5.9 workflow, documentation, buildtool, and test file changes. Cloud product version `1.0.0-beta.10-SNAPSHOT`. Both snapshots materialized and verified all 233 Framework input files from the local Git commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, Framework POM version `1.0.0-beta.10-SNAPSHOT`. Canonical package commands used Go 1.26.5, Node 24.18.0, and npm 12.0.2.
- `go -C platform test ./internal/buildtool -run '^TestConsoleWorkflowsRequireCompleteNativeVerification$' -count=1` reproduced the missing native archive verification before implementation. The focused post-change Windows tests passed. In Ubuntu WSL2 the workflow test executed the actual aggregate Bash body. It produced the exact combined checksum for four matching fixture archive files and refused missing, duplicated, changed, and misnamed inputs. The POSIX mounted-package fixtures passed for the canonical skill and refused changed, missing, extra, mislinked, or nonexecutable entries.
- `go -C platform test ./internal/buildtool ./internal/agentskills ./internal/release ./cmd/loomspan-console -count=1 -timeout=20m` passed in both native snapshots with verified Framework inputs and final test files. `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go -C platform test -c -o TEMP_BINARY ./internal/buildtool` compiled and `go version -m TEMP_BINARY` reported the requested target. It did not run the native fixture.
- On native Windows x86-64, `go -C platform run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT` passed all 691 frontend tests and the full Go suite, including the Windows ACL and PowerShell K3s fixture paths. Canonical `smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive dist/loomspan-console-1.0.0-beta.10-SNAPSHOT-windows-x86_64.zip` passed strict checksum, skill, version, and loopback startup checks. Independent ZIP reading matched all six canonical skill bytes and verified the PE x86-64 executable and the sidecar via `Get-FileHash -Algorithm SHA256`.
- On native Linux x86-64 in Ubuntu WSL2, `go -C platform run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT` passed all 691 frontend tests and the full Go suite on rerun. The initial run failed an unrelated frontend timing assertion in `src/observability/TraceRecords.raw.test.tsx` while the raw record still displayed its loading state. The test and production behavior were unchanged on rerun. Canonical `smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive dist/loomspan-console-1.0.0-beta.10-SNAPSHOT-linux-x86_64.tar.gz` verified strict extraction, the sidecar, Cloud and Framework versions, exact skill contents, and process startup on loopback. Independent tar reading matched all six archived skill files byte for byte, found an executable x86-64 ELF, and confirmed the sidecar via `sha256sum -c`.

## Native artifact handoff

Retained candidate files and matching individual sidecars are under `platform/dist/native-console/pr-2.5.9/`. Smoke passed again on both retained archives on their respective hosts. The developer approved a local implementation commit after independent review and deferred the native Darwin arm64 evidence to a post-phase action.

| Archive | SHA-256 | Evidence |
| --- | --- | --- |
| `loomspan-console-1.0.0-beta.10-SNAPSHOT-windows-x86_64.zip` | `c20dc78feb793adb6a69d884f5424bce00bc79018ebfb8876fe465278b530a4e` | Canonical Windows startup, exact skill, executable SHA-256 `db29447260fba18e9617e61e4d1e742b8595c9869d4fca2b766f4070db4e5352` |
| `loomspan-console-1.0.0-beta.10-SNAPSHOT-linux-x86_64.tar.gz` | `ef3c04ce78eb199409290da02fa53d47d60be3de0199a3bf01ab5b676a946f0e` | Canonical WSL2 startup, exact skill, executable SHA-256 `6da8fdee9da696e64c8c6982a6014e6e09ee2c4db51e8d343086b0b055d682be` |
| `loomspan-console-1.0.0-beta.10-SNAPSHOT-macos-arm64.tar.gz` | Unobserved | Requires a native build, checksum, skill comparison, startup, and signing observation |
| `loomspan-console-1.0.0-beta.10-SNAPSHOT-macos-arm64.dmg` | Unobserved | Requires a native build, checksum, mounted skill comparison, startup, and signing observation |

No authorized Darwin arm64 host was available. After sync, manually dispatch **Console Native Package Verification** on the candidate branch. Its macOS arm64 job runs the native fixture through the package suite, builds both formats, and verifies and smokes both archives. Confirm the exact skill, Cloud and Framework versions, and ad-hoc signing and unnotarized status. Retain both native artifacts and the SHA-256 evidence for PR 2.5.10 and PR 2.5.17. This verification workflow can run before a release is published. PR 2.5.19 owns hosted publication. No hosted workflow, publication, tag, or sync was performed during local implementation.
