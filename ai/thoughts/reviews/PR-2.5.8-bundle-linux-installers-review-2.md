# PR 2.5.8 Code Review — Cycle 2

## Scope and Repository State

Compared the current Cloud tree with clean local baseline `3cc8882efb9d278d9922e711d77b579261613d52`. The index was empty. Reviewed packaging dispatch, offline OCI verification, Linux linking, installer version and fixture paths, both runbooks, release guidance, and the untracked packaging code and tests. Independently used the actual retained installer bundles and workload receipt identified by the testing plan. The check did not contact a live cluster or publish anything. [Ticket](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Artifact handoff](../plans/PR-2.5.8-bundle-linux-installers-testing.md#artifact-handoff)

## Findings

### [P3] Distinguish the Console skill payload from the installer bundles

- **Location** — `platform/release/README.md:22` before this fix, now `platform/release/README.md:15` and `:33`.
- **Scenario** — A release reader follows the newly added paragraph about the Linux installer archive and checksum pairs, then encounters the instruction saying that each archive also contains the Console skill.
- **Impact** — The guide makes the skill appear to be part of the installer payload. The installer and standalone Console are separate downloads, and the installer archive has no skill directory.
- **Evidence** — `platform/internal/buildtool/package.go:116` includes this guide in the Console archive. `platform/internal/buildtool/installer_bundles.go:228` uses a different payload list. Comparing the complete extracted installer file sets against the payload and tracked inputs confirmed the same contents in both archives.
- **Fix** — Name the Console archives in the skill instruction and move the source-checkout assembly procedure into a dedicated Full Cloud section.

## Findings Resolved in This Context

The release guide now keeps the installed Console instructions with the Console skill and identifies the separate Full Cloud assembly steps as source-checkout work. The installer archive input list and the retained installer bytes remain the same. No additional actionable findings remained after re-review.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Distinct Linux administration-host architectures, matching Cloud version, identical workload references and individual checksums | The build validates the exact Cloud version and Framework inputs, checks both OCI layouts offline, adds the same verified index pair to both link commands, and stages both archive/sidecar pairs. The CLI dispatches version before accessing kubectl. [Bundler](../../../platform/internal/buildtool/installer_bundles.go#L55) · [Receipt verifier](../../../platform/internal/buildtool/installer_bundles.go#L128) · [Version command](../../../platform/deploy/k3s/cli.go#L56) | Both retained sidecars passed. Their distinct ELF machines and Go target settings matched Linux amd64/v1 and arm64/v8.0. Both executables reported the Cloud version using WSL2 and offline Docker emulation. Byte comparisons matched all common files and the exact OCI receipt digests. A fresh package run reproduced both archives and sidecars. | Implemented |
| Use the unpacked runbooks and CLI, resolve SQL and YAML, and select the intended images | The bundle payload enumerates the approved manifest and operator files. The K3s guide uses the packaged CLI, and the Supabase guide assigns the hosted project and auth SQL to the operator and application migrations to the backend. Both override flags use the same runtime selector. [Payload](../../../platform/internal/buildtool/installer_bundles.go#L228) · [K3s setup](../../../docs/runbook-k3s.md#2-prepare-the-namespaces-and-inputs) · [Supabase setup](../../../docs/runbook-supabase.md#3-configure-companion-oauth-and-consent) · [Image selector](../../../platform/deploy/k3s/initialize.go#L302) | Extracted documentation link tests passed. The exact unpacked amd64 executable passed fresh WSL2 fixture applies using public index defaults and both local overrides, each from an empty working directory with only fixture kubectl available. | Implemented |

## Active Project Guardrails

- The design lens records no project-specific guards. The package retains the existing Kubernetes operator interface and the browser, REST and MCP hostname and authorization contracts. [Design lens](../design-lens.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- The package takes an explicit list of product files, including placeholder configuration and the auth script. The operator provisions password, certificate, optional CA and cluster issuer inputs independently. The verification used only fixture state and the retained local artifacts.

## Open Questions and Assumptions

- The original Windows checkout has a mixed-line-ending copy of `ingress.yaml`. A direct byte comparison exposed the difference. The retained archive matched the canonical Git blob exactly, and a fresh clean Git snapshot reproduced the retained archives and sidecars. The packaging instructions use this clean-source path. The working file was left untouched.

## Verification Results

- PASS — `go -C platform test ./internal/buildtool ./cmd/loomspan-installer ./deploy/k3s -run '^(TestInstallerBundle.*|TestBackendLinuxBuildTargets|TestGoInstallerArguments|TestGoInstallerInitializeImageSelection|TestWorkloadImageArchiveIndexAndBlobValidation|TestArchiveSidecarMismatchFailsClosed)$' -count=1 -timeout=15m`.
- PASS — `go -C $module run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` and `go -C $module test ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=5m`. Here `$module` was the isolated review snapshot's platform directory. The exact pin materialized all 233 files.
- PASS — `go -C $module run ./internal/buildtool installer-bundles --workload-receipt C:/opendev/code/loomspan-cloud/platform/dist/workload-images/pr-2.5.7/workload-images.json --output $out --expected-version 1.0.0-beta.10-SNAPSHOT`. The new output directory was inside the clean snapshot. Both archive and sidecar pairs matched the retained copies byte for byte.
- PASS — `sha256sum -c "$archive.sha256"`, `tar -xzf "$bundles/$archive" -C "$scratch"`, `file "$binary"`, `go version -m "$binary"`, and `diff -r -x loomspan-installer "$amd" "$arm"` under Ubuntu WSL2. The independent payload check compared the exact allowed paths, modes, source bytes, and the references derived from the workload receipt. The amd64 package reported `1.0.0-beta.10-SNAPSHOT` and help from an empty directory.
- PASS — `go -C platform test -c -o C:/opendev/code/loomspan-cloud/platform/dist/installer-bundles/pr-2.5.8-review-2-fixture ./deploy/k3s` with `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0`. In WSL2, `"$scratch/k3s.test" -test.run '^TestGoInstallerPackagedImageSelection$' -test.count=1 -test.v -test.timeout=5m` passed both default and dual-override cases using the retained archive and receipt through the documented opt-in variables. The broader `"$scratch/k3s.test" -test.run '^TestGoInstaller' -test.count=1 -test.timeout=12m` passed independent Go installer fixtures.
- PASS — `docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64 --mount "type=bind,src=$dir,dst=/bundle,readonly" -w /tmp --entrypoint /bundle/loomspan-installer $image --version` and the same command with `--help`. The emulated container used the retained local backend child at `sha256:670999e7e68654d65c8dd8815698ad78598d2e96b35edd80f10aa1e3a68babc4`.
- PASS — `go -C platform run ./internal/buildtool installer-bundles --help` and Git diff checks.
- PASS — `go -C platform test ./internal/buildtool -run '^(TestInstallerBundleRunbookLinks|TestInstallerBundleArchives|TestReleasePackagesAreDeterministicAndContainRuntimeDebuggingSkill)$' -count=1 -timeout=5m` after the release guide edit.
- NOT RUN — `go -C platform test ./deploy/k3s -count=1 -timeout=20m` with Windows PowerShell fixtures. The implementation recorded that run. This review exercised the broader Go installer fixture suite in WSL2, the focused suite on Windows, and the exact unpacked executables.

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns real WSL2 and Linux lifecycle rehearsal using actual K3s, including two-node locking. PR 2.5.18 owns native Arm and PR 2.5.19 owns anonymously pulling the public defaults. The archive and runtime checks above used only local fixtures and Docker emulation.
- The retained installer handoff in the testing plan still supplies the current verified archive and checksum pairs. The release guide fixed here is a standalone Console payload and is outside the installer archives.

## Disposition

`fixes-applied`. Both acceptance criteria have independent executable evidence. A fresh review is required because this context changed one release documentation file.
