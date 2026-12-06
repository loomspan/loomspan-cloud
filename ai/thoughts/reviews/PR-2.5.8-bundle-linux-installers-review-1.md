# PR 2.5.8 Linux installer bundle review — Cycle 1

## Scope and Repository State

Reviewed the index, tracked changes, and untracked ticket work against clean baseline `3cc8882`. Scope included the installer CLI, image receipt and OCI verification callers, Linux linker, archive format and checksums, release and operator docs, fixtures, and actual retained artifacts. The ticket and Phase 5 require distinct administrator-host executables, identical multi-platform workload references and inspectable payloads, and an operator path from the unpacked tree. [Ticket](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)

## Findings

### [P2] Keep the packaged settings and recovery instructions within the unpacked tree

- Location `platform/deploy/k3s/README.md:273` and `platform/deploy/k3s/README.md:395`.
- Scenario. The bundled K3s runbook sends the operator to the detailed mounted-settings procedure. When the operator changes a durable timeout, that procedure sent them to a source-only `go run ./cmd/loomspan-installer reconcile` invocation. The same detail guide pointed a lost variable-key recovery solely to the source checkout Recover procedure.
- Impact. A bundle-only operator following these instructions reached Go commands with no module or source tree on disk. The links resolved, so the original link test did not catch the unusable documented next step.
- Evidence. `tar.exe -xOf` against the original retained amd64 archive showed the mounted-settings link in `docs/runbook-k3s.md` and the two source-only handoffs in the linked reference. `tar.exe -tf` showed no `go.mod` or `cmd/` path in the archive.
- Fix. Show packaged Reconcile in the timeout procedure and link lost-key recovery to the packaged Recover procedure. Keep source commands linked for checkout builds and assert both handoffs from the extracted test guide.

## Findings Resolved in This Context

The P2 finding is resolved. The re-reviewed detail guide supplies a packaged command after a mounted timeout change and directs lost-key recovery to the packaged command and explicit history choices. Both relative links resolve in the archive. Rebuilt both archives from the same verified OCI inputs. Both rebuilt CLI executables match the original executable bytes exactly. No additional actionable issue was found.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Distinct admin-host binaries report the same Cloud version. Shared payload and default references agree. Each archive has a checksum. | `installer_bundles.go` verifies receipt and OCI closure, links both defaults, explicitly targets Linux amd64/v1 and arm64/v8.0, and stages both verified pairs. `cli.go` exposes product version without kubectl or configuration. | Both rebuilt sidecars passed `sha256sum -c`. ELF and Go settings matched both targets, shared entries compared equal, and both reference values matched the exact PR 2.5.7 indexes. Version and help passed in WSL2 and offline arm64 emulation. | Implemented |
| Instructions work from the unpacked tree. Operator owns hosted Auth SQL and inputs. Backend owns application migrations. Same packaged CLI accepts defaults and dual overrides. | `docs/runbook-k3s.md`, `docs/runbook-supabase.md`, and the packaged reference direct operators to the sample YAML and SQL, explain ownership, and use packaged commands. `deployment_test.go` can run the actual extracted binary with fresh fixture deployment objects. | `TestInstallerBundleRunbookLinks` followed offline links and asserted the packaged procedure. WSL2 verified source and packaged payload parity and ran both selection fixture cases from an empty directory. | Implemented |
| Retain the verified OCI inputs and hand off the new verified bundle pair. | `verifyInstallerReceipt` checks Cloud and Framework metadata, index role and platform mappings, archive digests and closure offline. The build refuses a preexisting output and completes the pair before renaming the staged directory. | Invalid receipt/archive variants and earlier output preservation passed. The real build passed with both local OCI archives. The testing-plan handoff gives exact rebuilt archive names and SHA-256 values. | Implemented |

## Active Project Guardrails

- The design lens records no additional active guardrails. The operator lifecycle remains separate from the application interfaces. The packaged guides preserve browser, REST, and MCP through the same public HTTPS hostname and the internal engine boundary. [Design lens](../design-lens.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- The archive reads a specific sample, SQL, docs and shipped manifest inventory. The opt-in packaged process uses fake kubectl and a sentinel kubeconfig. No cluster or public publication was used in this review.

## Open Questions and Assumptions

- None. The retained loopback references support the fixture and local image execution. K3s-node registry reachability is separate PR 2.5.11 evidence.

## Verification Results

- PASS — `go -C platform test ./internal/buildtool ./cmd/loomspan-installer ./deploy/k3s -run '^(TestInstallerBundle.*|TestBackendLinuxBuildTargets|TestGoInstallerArguments|TestGoInstallerInitializeImageSelection|TestWorkloadImageArchiveIndexAndBlobValidation|TestArchiveSidecarMismatchFailsClosed)$' -count=1 -timeout=15m`.
- PASS — `go -C platform test ./internal/buildtool -run '^TestInstallerBundleRunbookLinks$' -count=1 -timeout=5m` after the guide corrections.
- PASS — From a clean local snapshot overlaid with ticket changes, `go -C platform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` materialized 233 files from `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. `go -C platform run ./internal/buildtool installer-bundles --workload-receipt C:/opendev/code/loomspan-cloud/platform/dist/workload-images/pr-2.5.7/workload-images.json --output C:/opendev/code/loomspan-cloud/platform/dist/installer-bundles/pr-2.5.8-review-1 --expected-version 1.0.0-beta.10-SNAPSHOT` rebuilt both archives.
- PASS — `go -C platform test ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=10m` from a fresh snapshot with the same pinned source inputs.
- PASS — WSL2 `sha256sum -c`, `tar -xzf`, `file`, `go version -m`, `diff -r -x loomspan-installer`, and `cmp` checked sidecars, unpacked payload parity and byte agreement with local source and Git blobs. One raw Windows working-tree copy of `ingress.yaml` had existing mixed line endings. The archived byte comparison against the tracked Git blob passed, with no source manifest change. The archived references matched the two index digests in the retained receipt. The exact latest executable bytes matched the first build for both targets.
- PASS — With `GOOS=linux`, `GOARCH=amd64`, and `CGO_ENABLED=0`, `go -C platform test -c -o C:/opendev/code/loomspan-cloud/platform/dist/installer-bundles/pr-2.5.8-review-1-fixture ./deploy/k3s`. From an empty WSL2 working directory, the extracted `loomspan-installer --version` and `--help` passed. The Linux fixture ran with `-test.run '^TestGoInstallerPackagedImageSelection$' -test.count=1 -test.v -test.timeout=5m` and `LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR` and `LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT` set to the actual rebuilt extraction and retained receipt. Both `bundled_defaults` and `both_local_overrides` passed.
- PASS — With the verified local arm64 backend child digest `sha256:670999e7e68654d65c8dd8815698ad78598d2e96b35edd80f10aa1e3a68babc4` as the execution environment, `docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64 --mount type=bind,src=EXTRACTED_ARM64_DIRECTORY,dst=/bundle,readonly -w /tmp --entrypoint /bundle/loomspan-installer LOCAL_ARM64_IMAGE --version` and `--help` passed.
- PASS — `git diff --check` and `git diff --cached --check`.

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns a real disposable K3s first installation from WSL2, the Linux lifecycle, and cross-node storage probes. PR 2.5.18 owns native Arm hardware verification. PR 2.5.19 owns actual public GHCR pulls. [Cutover](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Native Arm](../tickets/PR-2.5.18-verify-native-arm-beta.md) · [Public verification](../tickets/PR-2.5.19-verify-public-beta.md)

## Disposition

`fixes-applied`. A fresh review must verify the runbook, test and artifact handoff changes before commit.
