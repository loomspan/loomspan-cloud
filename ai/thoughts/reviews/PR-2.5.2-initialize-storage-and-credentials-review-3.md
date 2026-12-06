# PR 2.5.2 code review — Cycle 3

## Scope and Repository State

Reviewed the local working tree against clean starting commit `7a50cfa` on `main`. The index was empty. The ticket change covers Go Initialize and its kubectl adapter, the storage and credential checkpoints, the shared bootstrap Job, the terminal prompt and its Console caller, the local fixtures and the checkout runbook. The ticket, current plans, Phase 5 and installation contracts define the acceptance boundary. All executable checks use local fixtures or local builds. No live Kubernetes cluster was used.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Verify both volume identities, distinct mounts, seeded YAML, history tables and credential relationships | Initialize validates inputs and current cluster prerequisites, establishes an engine egress boundary, checks Longhorn classes and bindings, pairs only the traces subpath to the engine and completes both Job operations before publishing an immutable checkpoint. It keeps the passphrase, variable key and shared Console key distinct and submits the maintained Certificate specs. [Initialize](../../../platform/deploy/k3s/initialize.go#L29) · [Bindings and projection](../../../platform/deploy/k3s/bootstrap_storage.go#L48) · [Credentials](../../../platform/deploy/k3s/bootstrap_credentials.go#L23) | `TestGoInstallerInitializeStorage` asserts the fixture identities, order, mount and credential relationships, YAML equality and absence of a URL or workload deployment. `TestGoInstallerInitializeRejectsChangedHistoryJob` rejects incompatible returned Job command and mount shapes. `TestApplicationHistoryStoreAvailabilityAndRecovery` exercises both tables using actual SQLite. | Implemented |
| Interrupted setup reuses compatible state and reports an inconsistency before dependent writes | The ordered checkpoint pins UIDs with resource-versioned updates. Pending creates are adopted only when their identity and ownership agree. An immutable record prevents regeneration after finalization, and seed cleanup targets the original UID. Console repair proves the survivor matches the original marker. [Progress record](../../../platform/deploy/k3s/bootstrap_state.go#L93) · [Seed cleanup](../../../platform/deploy/k3s/initialize.go#L168) · [Console continuity](../../../platform/deploy/k3s/bootstrap_credentials.go#L133) | `TestGoInstallerInitializeStorageRetry`, `TestGoInstallerInitializeCredentialRetry`, `TestGoInstallerInitializeStateFault` and `TestGoInstallerInitializeJobFailsDuringWait` exercise lost responses and waits, conflicting versions, missing and replaced resources, terminal Job failure, and unchanged compatible identities. | Implemented |
| Current prerequisites on each invocation and a hidden, interruptible prompt | The current Kubernetes context is explicit. Preflight rechecks prerequisites and operator inputs before prompting or writing. The Linux terminal restores its settings and clears partial input after cancellation. [Preflight](../../../platform/deploy/k3s/initialize.go#L283) · [Terminal](../../../platform/internal/credentialprompt/interrupt_linux.go#L13) | `TestGoInstallerInitializePreflight` exercises stale or skipped Check and invalid inputs. `TestVolumePassphraseInterrupt` ran in a WSL2 pseudoterminal with Ctrl+C and SIGTERM. | Implemented |

## Active Project Guardrails

The design lens records no active guardrails. Credential comparisons stay in process and report state or relationships. The installer manages the cluster lifecycle and leaves deployment of the browser, REST and MCP application interfaces to PR 2.5.3. [Design lens](../design-lens.md) · [Platform guidance](../../../platform/AGENTS.md) · [Phase 5 installer scope](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud) · [Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Open Questions and Assumptions

None requiring a developer decision. The existing contract puts physical encrypted attachment and cross-node storage evidence in the disposable-cluster rehearsal.

## Verification Results

- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1` passed the installer and Console fixtures, including the existing PowerShell suite. The K3s package took 246.810 seconds.
- PASS — `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run '^(TestStartupAndReloadValidation|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1` exercised cloud config parsing and actual SQLite history.
- PASS — `go -C platform run ./cmd/loomspan-installer initialize --help`, `git diff --check` and `git diff --cached --check`.
- PASS — Linux `amd64` and `arm64` in separate shells with `GOOS=linux`, `GOARCH` set to the target and `CGO_ENABLED=0`. Ran `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) 'loomspan-installer-review252c-amd64') ./cmd/loomspan-installer` and the equivalent command with output suffix `arm64`.
- PASS — Cross-compiled the credential prompt test with `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0` using `go -C platform test -c -o (Join-Path $wslReviewPath 'loomspan-credentialprompt-review252c') ./internal/credentialprompt`. Here `$wslReviewPath` is the chat's local writable visualization directory. Ran the binary in WSL2 with `wsl.exe -d Ubuntu --exec /mnt/c/Users/mgiacomi/.codex/visualizations/2026/12/06/01a24a14-51ad-7501-b70b-7bc1596bf7c2/loomspan-credentialprompt-review252c '-test.run=^TestVolumePassphraseInterrupt$' '-test.count=5' '-test.v'`. Both signal cases ran and passed on each repetition.
- NOT RUN — `go -C platform test ./...` and `go -C platform run ./internal/buildtool verify`. Implementation recorded the existing Windows DACL failures and the pinned Node.js version mismatch. The related suite covers the changed installer and Console entry points.

## Residual Risks and Optional Developer Checks

- PR 2.5.3 owns workload readiness, Certificate issuance and the Console URL. PR 2.5.11 owns live Linux/WSL2 installation, actual physical encrypted attachment, mount contents and the two-node lock and rename checks. Linux cross-builds and the local WSL2 terminal regression establish buildability and prompt behavior. [Deployment ticket](../tickets/PR-2.5.3-initialize-ready-deployments.md) · [Rehearsal ticket](../tickets/PR-2.5.11-verify-installer-cutover.md)
- PRs 2.5.6 and 2.5.17 own the deferred combined-platform verification. PR 2.5.19 owns public-path verification. [Local blockers](../plans/PR-2.5.2-initialize-storage-and-credentials-testing.md#implementation-verification)

## Disposition

`clean`. Both acceptance criteria have executable evidence, the related tests and builds passed, and this context made no implementation changes.
