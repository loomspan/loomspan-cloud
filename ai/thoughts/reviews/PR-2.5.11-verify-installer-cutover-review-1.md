# PR 2.5.11 Code Review — Cycle 1

## Scope and Repository State

Reviewed the installer retirement and the approved Cloud engine startup fix against `5a3ec00`. The initial index was empty. The unstaged scope included the engine configuration and image smoke, K3s manifest and fixtures, phase and operator documentation, and installer deletion. The implementation plan, testing plan and research were the only initially untracked paths. The Framework checkout was clean. The final retained workload receipt and both post-retirement bundles were inspected directly.

## Findings

### [P2] Keep backend deployment boundary assertions in the Go lifecycle fixture

- Location — `platform/deploy/k3s/installer_test.go`, deleted `assertBackendManifest`, and `platform/deploy/k3s/deployment_test.go:78`.
- Scenario — Retiring the PowerShell execution tests also removed their only assertions for the backend's bounded, disk-backed analysis workspace and left several runtime mount and credential boundaries unchecked by the Go deployment graph fixture.
- Impact — The remaining package suite could pass with a workspace outside the writable mount on a read-only root filesystem or an increased ephemeral storage budget. The same retirement removed exact coverage for read-only configuration and credential mounts.
- Evidence — In a disposable Linux source copy, changed the backend manifest's `5Gi` workspace limit to `50Gi` and moved its configured workspace to `/tmp/workspace`. The existing `TestGoInstallerInitializeDeploymentGraph` passed against that altered manifest before the fix. It failed with `derived analysis must use the bounded disk-backed workspace` after the assertions were carried forward. The unmodified manifest passed the new assertions.
- Fix — Moved the installer-independent assertions into the existing Go deployment graph test. The fixture exercises the real manifest as applied by Go and checks the rollout strategy, service account, origin, retention listener, workspace, exact mount scopes and the scoped Secret projections.

## Findings Resolved in This Context

The Go deployment fixture now preserves the relevant checks without invoking PowerShell. The production tree and the retained artifact bytes were unaffected by this fixture-only change. A second full review of the diff did not identify another actionable issue.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code and artifact evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Verify the five Linux installer outcomes, including drift refusal, timeout and same-request retry, and recovery before application service returns | The existing Go CLI still drives lifecycle and revision checks. Both final executables and embedded manifests match the corrected live-tested artifacts. | Durable evidence records seven audit reads and zero writes for Check, preserved identities for repeated Prepare and no-op Reconcile, zero persistent writes after drift, the 45-second blocked revision and its successful retry, and Recover with Ready workloads while the browser and authenticated REST still reported a temporarily unavailable application. The recovered application subsequently served the original publication. An independent read of the replacement fixture matched the recorded Ready workload UIDs, restored storage and both exact indexes. | Implemented |
| Complete a separate first install from WSL2 | The final amd64 executable matches the executable used from the native Linux filesystem with native `kubectl` and a clean installer context. | The evidence records new namespace, Deployment, Pod and encrypted storage identities, authenticated engine connection and real node-selected OCI manifests. The PTY helper reported an error after the first success line. The identical closed-stdin retry returned 0 and confirmed the unchanged generation-1 installation. Independent WSL2 archive extraction and packaged default and override cases passed. | Implemented |
| Verify encrypted cross-node lock and rename behavior | The bundled [trace probe](../../../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking) requires two different assigned nodes, scoped trace mounts and exact contention exit status. | The live record identifies the encrypted share, both probe UIDs and nodes, rename visibility, contention exit 91, release exit 0 and refused direct NFS access. Reviewed the fixture logic and exact source bytes in both final bundles. | Implemented |
| Follow the bundled Go runbooks after retirement | Both archives contain the final [K3s runbook](../../../docs/runbook-k3s.md), Supabase input guide, SQL, configuration and corrected manifests. The old installer is deleted. | Independent checks verified sidecars, both ELF targets, extracted source parity and identical pinned public defaults. The bundled link fixture and active reference scan passed. The final amd64 bundle ran read-only Check against the recovered environment during implementation. | Implemented |
| Keep Framework binding strict and rebuild the Cloud engine | The wrapper owns `loomspan-cloud.engine` and the active K3s manifest supplies that prefix. The independently inspected replacement engine index contains amd64 and arm64 manifests whose layers contain the exact verified wrapper JAR. The backend receipt and bytes are unchanged. | The reviewed smoke passes the manifest's actual argument to the corrected engine under the container UID, verifies the termination marker against an authenticated mTLS instance snapshot, exercises a rejected wrong key, and observes readiness withdrawal after shutdown. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific entries. The repo's explicit breaking-change policy is reflected in one Cloud-owned prefix with its active callers updated and no alias. Framework was not changed.
- The engine remains internal. Reviewed rollout and live evidence retain the browser, REST and MCP on the same public host. Recovery readiness remains separate from authenticated application serving status. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Engine startup and readiness](../future/java-execution-engine-roadmap.md#startup-and-readiness)
- Read-only review accessed Kubernetes resource and credential identities and HTTP status codes. Review results contain no Secret payloads, fixture credentials or kubeconfigs.

## Open Questions and Assumptions

- None affecting completion. Native Arm runtime and public distribution remain the later ticket gates. Local arm64 artifact inspection establishes the platform mapping and payload.

## Verification Results

- PASS — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeDeploymentGraph$' -count=1 -timeout=3m` on Windows. The amended fixture passed against the checked-in backend manifest.
- PASS — Workspace mutation experiment in a disposable Ubuntu WSL2 copy. `go test ./deploy/k3s -run '^TestGoInstallerInitializeDeploymentGraph$' -count=1 -timeout=3m` initially passed against the mutation and then failed at the new workspace assertion. The copy was removed after each execution.
- PASS — `go -C platform test ./deploy/k3s ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=20m` on pinned Ubuntu WSL2. The verification covers all current Go installer fixtures, artifact and link checks, and exact local Framework acquisition.
- PASS — `LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR="$amd64" LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT="$receipt" go -C platform test ./deploy/k3s -run '^TestGoInstallerPackagedImageSelection$' -count=1 -v -timeout=5m` using an actual final amd64 bundle extracted in native Ubuntu WSL2. Both bundled defaults and the two local overrides passed with fixture kubectl. Checksums passed for both tarballs and the amd64 binary ran version and help outside the extracted tree. Review extraction was removed.
- PASS — Independent Python `tarfile`, ELF and SHA-256 read through `python -`. The retained archive sidecars matched `093f7fe98c39d3f6c7717ae5155b82ff9a9648a9b9689da876b258eefecffc11` and `de26e7201fe07bb7b469f4fa06f54801d5b7ac1ca4776f610d8769ba34363492`. The final executable, workload reference file and all installer manifests matched each corrected pre-retirement archive. The runbooks, SQL, YAML and manifests matched the final source. Both OCI archive hashes, raw OCI index hashes, platform manifest and config hashes matched the receipt. The wrapper JAR read from each engine image layer matched the pinned build record.
- PASS — `./execution-engine/verify-image.ps1 -Image $receipt.engine.reference -FrameworkVersion $receipt.frameworkVersion` with the exact cached corrected amd64 digest in Docker’s local `desktop-linux` context. The smoke container used `--network none`, passed the mounted termination marker check and was removed.
- PASS — `docker --context desktop-linux exec loomspan-pr2511-qemu-8aa3f6 sh /guest/run-guest.sh live-recovery-metadata.sh`. Narrow read-only corroboration on the retained private replacement fixture matched both recorded workload UIDs and Ready revisions, both installed indexes and restored claim identities. Authenticated engine connection was observable. HTTPS Console and MCP metadata returned 200. Public `/readyz` returned 404.
- PASS — `git -c core.safecrlf=false diff --check`, `git diff --cached --check`, and `rg -n -F 'install.ps1' .github docs platform ai/thoughts/phases` with the expected no-match exit 1. The active Java and Go callers reference the new prefix.
- NOT RUN — A second mutating install, backup or Recover against the live fixture. The documented first executions and the read-only comparison establish the required live outcomes while preserving the fixture for the next reviewer.

## Residual Risks and Optional Developer Checks

- Exact artifacts remain available for the next review and the final candidate handoff. The separate native Arm and published distribution checks belong to PRs 2.5.18 and 2.5.19.

## Disposition

- `fixes-applied`. Independent verification passed. A fresh review is required because this cycle changed the Go installer fixture.
