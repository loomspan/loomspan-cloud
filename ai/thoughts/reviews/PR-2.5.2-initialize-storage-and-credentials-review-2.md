# PR 2.5.2 storage and credential bootstrap code review — Cycle 2

## Scope and Repository State

Reviewed the changes in the working tree against `7a50cfa` on `main`. The comparison includes the untracked bootstrap implementation, local test fixtures, operator instructions, and research and planning artifacts. The index was empty. The command manages an installation on a selected Kubernetes context. Phase 5 keeps the application browser, REST, and MCP interfaces on the deployed backend and assigns workload readiness to PR 2.5.3. [Installer scope](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud) · [Deployment handoff](../tickets/PR-2.5.3-initialize-ready-deployments.md)

## Findings

### [P1] Reject admission changes to the bootstrap command or volume mount

- **Location** `platform/deploy/k3s/bootstrap_storage.go:239`.
- **Scenario and impact** A Kubernetes admission mutator adds `command: [/bin/true]` to the history Job or sets `subPath` on its history mount. Each affects a field absent from the submitted manifest. The existing subset comparison accepted it, so Job completion could lead to bootstrap success without the history file on the correct mount.
- **Evidence** `TestGoInstallerInitializeRejectsChangedHistoryJob` injected both changes into the stored Job and its create response. Each test received the bootstrap-success message before the fix.
- **Fix** Check the container command and arguments and the volume mount subpath, subpath expression, and read-only semantics. Decline the changed Job before recording its identity or waiting for it. The operator still receives the named recovery diagnostic.

### [P2] Cancel the hidden input when the operator interrupts it

- **Location** `platform/cmd/loomspan-installer/main.go:12`, `platform/deploy/k3s/cli.go:32`, and `platform/internal/credentialprompt/interrupt_linux.go:12`.
- **Scenario and impact** The installer catches signals in its cancellation context, while the blocking password reader waits for terminal input. Ctrl+C at a new installation's passphrase prompt left the command waiting for another line.
- **Evidence** A Linux pseudoterminal regression on WSL2 sent the terminal's Ctrl+C character after the prompt disabled echo. The existing implementation reached the four-second test deadline and the test process had to be killed.
- **Fix** Pass the context through the Linux prompt's bounded readiness loop. Preserve canonical editing, restore the terminal and file flags on return, and discard unsubmitted input on cancellation. The standalone Console keeps its existing terminal reader.

## Findings Resolved in This Context

Both Kubernetes response fixture regressions pass and withhold subsequent shared-storage provisioning. The Linux terminal interrupt regression passes for Ctrl+C and SIGTERM and verifies restoration and input cleanup. A re-review found no remaining actionable defects in the current ticket scope.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Verify both encrypted volume identities, isolated mounts, seeded YAML, both histories, and installation credentials | `bootstrap_storage.go` validates distinct retained Longhorn bindings, seed and history Jobs, the NFS share, and trace path. `bootstrap_credentials.go` separates the passphrase, variable key, and Console key, then checks Certificate request properties. | `TestGoInstallerInitializeStorage`, `TestGoInstallerInitializeRejectsChangedHistoryJob`, and `TestApplicationHistoryStoreAvailabilityAndRecovery` cover fixture identities and mounted relationships, response changes, and both tables in real SQLite. | Implemented |
| Preserve valid identities and report incompatible state after interruption | `bootstrap_state.go` verifies ordered checkpoints and the record UID and uses resource versions when updating state. `initialize.go` removes only its recorded seed after finalizing. Bootstrap refuses changed recorded bindings and invalid key pairs. | `TestGoInstallerInitializeStorageRetry`, `TestGoInstallerInitializeCredentialRetry`, `TestGoInstallerInitializeStateFault`, and `TestGoInstallerInitializeJobFailsDuringWait` exercise interruption, retained state, verification faults, and the named recovery path. | Implemented |
| Recheck prerequisites on every invocation and hand validated state to PR 2.5.3 | `initializePreflight` checks cluster resources, namespace and policy state, input Secrets, and Certificate dry runs. `initializedStorage` returns verified binding and share values. | `TestGoInstallerInitializePreflight` includes stale and skipped Check paths and verifies no committed writes on failure. `TestGoInstallerInitializeStorage` checks the bootstrap-only output and resources. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The installer keeps credential fields out of invocation arguments and fixture event details. The scope keeps application interfaces unchanged and relies on the documented storage and encryption contracts. [Durable traces](../future/roadmap.md#durable-execution-traces) · [Encryption](../future/go-backend-roadmap.md#encryption-at-rest)

## Open Questions and Assumptions

- The selected context, trusted cluster policy, and existing pre-v1 fresh-install contract match the supported operator workflow. The current ticket has sufficient local evidence for bootstrap behavior. Physical attachment, controller and admission behavior in the target stack, and cross-node semantics remain part of the live rehearsal.

## Verification Results

- FAIL as expected before the fix — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeRejectsChangedHistoryJob$' -count=1` returned bootstrap success for both altered Job responses.
- PASS after the fix — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeRejectsChangedHistoryJob$' -count=1`.
- PASS — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitialize(Storage|RejectsChangedHistoryJob)$' -count=1` rechecked the valid storage and altered Job paths after the final mount cardinality check.
- FAIL as expected before the fix — compiled the Linux prompt tests and ran `wsl.exe --% -d Ubuntu -- /mnt/c/opendev/code/loomspan-cloud/platform/build/loomspan-prompt-review.test -test.run=TestVolumePassphraseInterrupt`. The blocking child reached its time limit.
- PASS after the fix — `go -C platform test -c -o build/loomspan-prompt-review.test ./internal/credentialprompt` with `GOOS=linux`, `GOARCH=amd64`, `CGO_ENABLED=0`, followed by `wsl.exe --% -d Ubuntu -- /mnt/c/opendev/code/loomspan-cloud/platform/build/loomspan-prompt-review.test -test.run=TestVolumePassphraseInterrupt -test.count=5`.
- PASS — `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run '^(TestStartupAndReloadValidation|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1`.
- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`, including the maintained PowerShell contract fixtures.
- PASS — `go -C platform run ./cmd/loomspan-installer initialize --help`.
- PASS — `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) 'loomspan-installer-252-review2-linux-amd64') ./cmd/loomspan-installer` with `GOOS=linux`, `GOARCH=amd64`, `CGO_ENABLED=0`. The equivalent arm64 command with `GOARCH=arm64` and output `loomspan-installer-252-review2-linux-arm64` also passed.
- PASS — `git diff --check` and `git diff --cached --check`.
- NOT RUN in this context — `go -C platform test ./...` and `go -C platform run ./internal/buildtool verify`. Implementation verification recorded sandbox Windows ACL failures and unavailable pinned Node.js 24.18.0. [Testing plan](../plans/PR-2.5.2-initialize-storage-and-credentials-testing.md#implementation-verification)

## Residual Risks and Optional Developer Checks

- PR 2.5.11 still owns the disposable K3s rehearsal, physical encrypted mounts, Linux and WSL2 lifecycle, and cross-node file behavior. The WSL2 result here covers the hidden terminal prompt and cancellation. PRs 2.5.6 and 2.5.17 own the deferred combined-platform verification. [Installer rehearsal](../tickets/PR-2.5.11-verify-installer-cutover.md)

## Disposition

`fixes-applied`. A fresh independent review is required before commit.
