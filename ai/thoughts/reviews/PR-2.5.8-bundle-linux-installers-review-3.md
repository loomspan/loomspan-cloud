# PR 2.5.8 Code Review — Cycle 3

## Scope and Repository State

Reviewed the working tree against clean starting commit `3cc8882efb9d278d9922e711d77b579261613d52`. The index was empty. Scope covered the installer dispatcher, build and archive path, shared OCI and Linux linker changes, related Go fixtures, shipped runbooks, release guide, and line-ending attributes. The two retained OCI images and two installer bundles are ignored local outputs. The ticket, plans, Phase 5, and installation contract govern the checks.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Independent test evidence | Result |
| --- | --- | --- | --- |
| One versioned executable per admin-host architecture, identical workload defaults, and one checksum per bundle | `buildInstallerBundles` verifies the Framework lock and OCI inputs, links the same reference pair into both targets, checks each ELF and Go build settings, and finalizes both verified archive and sidecar pairs. The installer prints its linked Cloud version before evaluating any context. | WSL2 validated both SHA-256 sidecars, Linux amd64/v1 and arm64/v8.0 ELF and Go build settings, executable mode, and identical common files. The embedded release reference record matched both retained index digests. The amd64 executable reported Cloud `1.0.0-beta.10-SNAPSHOT` and printed help in WSL2. The arm64 executable did the same in network-disabled emulation. | Implemented |
| Follow the unpacked documentation and use the same packaged entry point with defaults or both overrides | The package includes both runbooks, the detailed guide, example YAML and auth SQL. The Supabase runbook assigns auth SQL and hosted configuration to the operator. The backend runs its application migrations at startup. Linked defaults use the existing image-selection path, with independent override flags. | The extracted-link test exercises the actual packaged document layout and verifies the sample and SQL links and ownership text. Byte comparison covered all 21 manifests and six other canonical file inputs, with mode 0644. The actual unpacked amd64 executable passed both image-selection cases from an empty directory with fixture kubectl. | Implemented |
| Refuse invalid provenance and partial or replacement outputs | The input validator checks both archive checksums and the actual OCI descriptor chain through the same handles. Staging ends with one directory rename after both outputs pass verification. | Focused tests refused a child digest, stale versions or provenance, altered descriptors, corrupt archive content, unexpected manifest inputs, incorrect ELF target, wrong sidecars, and an existing output directory. A fresh production rebuild matched all four retained files. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- The operator uses a named Kubernetes context. Browser, REST and MCP remain on the same public HTTPS hostname, with the engine listener internal. The bundle includes sample inputs and checks its manifest allowlist. Operator-supplied Secrets and configuration remain external to the bundle. [Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Bundle construction](../../../platform/internal/buildtool/installer_bundles.go) · [K3s guide](../../../docs/runbook-k3s.md)

## Open Questions and Assumptions

- None for this ticket. The test uses the locally retained snapshot indexes. Public availability and authorization are outside this package check.

## Verification Results

- PASS — `go -C platform test ./internal/buildtool ./internal/release ./cmd/loomspan-installer ./deploy/k3s -run '^(TestInstallerBundle.*|TestBackendLinuxBuildTargets|TestGoInstallerArguments|TestGoInstallerInitializeImageSelection|TestWorkloadImageArchiveIndexAndBlobValidation|TestArchiveSidecarMismatchFailsClosed)$' -count=1 -timeout=15m`.
- PASS — `go -C $module test ./internal/buildtool ./internal/release -count=1 -timeout=10m` in a fresh snapshot populated with the exact verified Framework inputs.
- PASS — In a new source snapshot assembled from `git archive 3cc8882` and the ticket changes, `go -C $module run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` materialized all 233 files at `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The production `go -C $module run ./internal/buildtool installer-bundles --workload-receipt $receipt --output $output --expected-version 1.0.0-beta.10-SNAPSHOT` rebuilt both bundles. `Get-FileHash` matched both archives and sidecars with the retained `platform/dist/installer-bundles/pr-2.5.8-review-1/` pair.
- PASS — WSL2 ran `sha256sum -c -- "$name.sha256"`, `tar -xzf "$in/$name" -C "$root"`, `file "$payload/loomspan-installer"`, `go version -m "$payload/loomspan-installer"`, and `diff -r -x loomspan-installer "$amd" "$arm"`. A separate content comparison checked 27 shipped file inputs against canonical LF source bytes and verified their permissions on the native WSL2 filesystem. An initial comparison on the mounted Windows drive could not establish Unix modes, and direct working-tree comparison exposed mixed endings in the Windows copy of the already tracked ingress manifest. Native extraction and canonical LF comparison resolved both observations. Both canonical default references matched the retained workload receipt.
- PASS — From an empty WSL2 directory, the extracted amd64 executable returned the exact Cloud version and help. With `LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR="$amd" LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT="$receipt"`, `go -C "$repo/platform" test ./deploy/k3s -run '^TestGoInstallerPackagedImageSelection$' -v -count=1 -timeout=5m` passed both bundled defaults and dual loopback overrides. The fixture used fresh objects and no live operator context.
- PASS — `go test ./deploy/k3s -run '^TestGoInstaller' -count=1 -timeout=5m` in WSL2 exercised the Go installer lifecycle fixtures in 77 seconds.
- PASS — `docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64 --mount "type=bind,src=$bundle,dst=/installer.tar.gz,readonly" -w /tmp --entrypoint /bin/sh $armChild` extracted the retained arm64 tarball inside the emulator and ran its version and help. The cached arm64 backend child was `sha256:670999e7e68654d65c8dd8815698ad78598d2e96b35edd80f10aa1e3a68babc4` from the loopback receipt.
- PASS — `git -c core.safecrlf=false diff --check` and `git -c core.safecrlf=false diff --cached --check`.
- NOT RUN — The Windows PowerShell fixtures were not repeated in this cycle. Step 4 recorded the related Windows run. This cycle independently exercised the affected Go packaging and installer paths, production bundles, and packaged command behavior.

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns the WSL2 first install, real K3s lifecycle, and final operator cutover instructions. PR 2.5.17 rebuilds the final source-bound packages, PR 2.5.18 owns native Arm hardware, and PR 2.5.19 owns anonymous public registry verification.

## Disposition

`clean`. Both acceptance criteria have independent executable verification. This cycle made no implementation changes.
