# PR 2.5.2 storage and credential bootstrap review, cycle 1

## Scope and Repository State

Reviewed the tracked and untracked PR 2.5.2 changes against `7a50cfa` on `main`. The index was empty. Scope includes the Go installer CLI, kubectl boundary, durable progress record, storage and credential procedures, embedded manifest change, Console terminal integration, fixtures, and operator runbook. The supplied ticket, research, both plans, Phase 5, and the installation and application interface contracts define the expected behavior. No live cluster or external services were contacted.

## Findings

### [P2] Reject duplicate configuration sections before provisioning storage

`platform/deploy/k3s/initialize.go:247`. An initial YAML file with two `startup` keys parsed into a `yaml.Node` and passed the mapping shape check. The CLI proceeded with cluster writes and reported bootstrap complete. The backend rejects a duplicate root field, and the bootstrap record prevents a retry with changed seed bytes. Require unique string keys in the root mapping before any kubectl call or passphrase prompt. Leave validation of setting values to the backend. [Backend mapping validation](../../../platform/internal/cloudconfig/decode.go#L79-L103)

### [P2] Identify a terminal initializer failure during the first invocation

`platform/deploy/k3s/bootstrap_storage.go:183`. A Job that fails while `kubectl wait --for=condition=Complete` is running never satisfies that wait. The CLI returned the kubectl timeout before rereading the Job, although an already-failed Job on a later invocation correctly identified the need to inspect durable storage. After a wait ends, inspect the recorded Job identity and status while the invocation remains active. Report the terminal failure as a recovery condition and retain the wait error for a still-pending Job.

## Findings Resolved in This Context

- The duplicate-section fixture reproduced an exit of zero before the fix. It now requires a named input diagnostic, no kubectl calls, and no prompt.
- The terminal Job fixture reproduced the generic wait timeout. It now requires the recovery diagnostic on the first attempt and retry, verifies the failed Job remains, and checks that bootstrap stops before provisioning the shared claim.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Verify both volume identities, distinct mounts, seeded YAML, both history tables, and credential relationships | `bootstrap_storage.go:48` pins each Bound filesystem with its Longhorn identity. `initialize.go:71` requires distinct storage and finishes the trace-only projection, seed, and credentials. `bootstrap_credentials.go` preserves the distinct passphrase, variable key, and namespace-local Console key copies. | `TestGoInstallerInitializeStorage` checks identities, manifest volume relationships, exact seed bytes in the fixture, the credential relationships, and the absence of a deployment or URL. `TestApplicationHistoryStoreAvailabilityAndRecovery` uses real SQLite for both tables. | Implemented |
| Retry after interruption without replacing durable state or rekeying | `bootstrap_state.go:118` writes using resource-version checks and freezes final state. `bootstrap_state.go:234` checks for retained or out-of-order residue. `bootstrap_storage.go:183` checks the original initializer and identifies terminal failure. | `TestGoInstallerInitializeStorageRetry`, `TestGoInstallerInitializeCredentialRetry`, `TestGoInstallerInitializeStateFault`, and `TestGoInstallerInitializeJobFailsDuringWait` exercise lost responses, interrupted waits, drift, original key reuse and recovery boundaries. | Implemented |
| Recheck prerequisites at Initialize and stop before workload deployment | `initialize.go:283` repeats inspection and admission checks. The CLI returns bootstrap completion only. | `TestGoInstallerInitializePreflight` checks stale inspection and invalid inputs. `TestGoInstallerInitializeStorage` checks that no workload deployment or URL is produced. | Implemented |

## Active Project Guardrails

The design lens records none. The installer concerns operator workflow and cluster resources. The browser, REST, and MCP workload delivery belongs to PR 2.5.3. The inherited Console prompt preserves its display and returned bytes. Credential fixture assertions compare format and relationships without recording credential bytes in the review. No legacy state reader or migration was added. [Platform instructions](../../../platform/AGENTS.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Open Questions and Assumptions

The selected context represents one operator-managed installation. Local fixtures model kubectl writes, waits and identities. The Kubernetes admission, mount and cross-node behaviors require the separate disposable cluster rehearsal.

## Verification Results

- FAIL before the fix, PASS after it — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializePreflight$/^duplicate_configuration_section$' -count=1`.
- FAIL before the fix, PASS after it — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeJobFailsDuringWait$' -count=1`.
- PASS before the fixes — `go -C platform test ./deploy/k3s -run '^TestGoInstaller(Arguments|Initialize)' -count=1`.
- PASS after the fixes — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`, including the existing PowerShell fixtures.
- PASS — `go -C platform test ./internal/cloudbackend -run '^TestApplicationHistoryStoreAvailabilityAndRecovery$' -count=1`.
- PASS — `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run '^(TestStartupAndReloadValidation|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1`.
- PASS — `go -C platform run ./cmd/loomspan-installer initialize --help`, `git diff --check`, and `git diff --cached --check`.
- PASS — `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-review252-1-$reviewArch") ./cmd/loomspan-installer` for `GOOS=linux`, `CGO_ENABLED=0`, and `GOARCH` set to `amd64` and `arm64` in turn.
- NOT RUN — `go -C platform test ./...` and `go -C platform run ./internal/buildtool verify`. Step 4 recorded the unrelated Windows ACL failures and the pinned Node.js version mismatch. [Testing plan](../plans/PR-2.5.2-initialize-storage-and-credentials-testing.md#implementation-verification)

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns Linux and WSL2 operation on disposable K3s, physical encrypted mounts and mounted seed, actual admission and authorization, and the cross-node NFS lock and rename rehearsal. [Installer cutover](../tickets/PR-2.5.11-verify-installer-cutover.md)
- PRs 2.5.6 and 2.5.17 own deferred combined-platform verification. PR 2.5.3 owns deployment readiness and PR 2.5.19 owns public release verification. [Versioning](../tickets/PR-2.5.6-version-cloud-independently.md) · [Candidate](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md) · [Initialize readiness](../tickets/PR-2.5.3-initialize-ready-deployments.md) · [Public beta](../tickets/PR-2.5.19-verify-public-beta.md)

## Disposition

`fixes-applied`. A fresh context must review the updated bootstrap before commit.
