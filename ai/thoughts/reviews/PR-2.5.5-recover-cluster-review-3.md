# PR 2.5.5 Code Review — Cycle 3

## Scope and Repository State

Reviewed the working tree on `main` against `7225fb8`, the completed Reconcile ticket. The index was empty. Scope included tracked diffs and untracked Recover implementation, manifest, shell regression, fixtures, and research and plan artifacts. Traced operator input through static binding, credential restoration, temporary Pod cleanup, and requested-revision rollout. Also traced the existing backend key gate and the Reconcile path for a completed recovery. Verification used local source, temporary artifacts, and the fake kubectl.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context wrote only this review.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Recover compatible shared data and history. Require explicit opt-in for newly initialized history and reject bad source volumes, unusable restored history, or a wrong key. | Recover validates detached Longhorn source identities, tracks the selected history mode, and pins the static PVs to the original volumes before continuing. The shared Job verifies the mounted config and protected key copy. The short-lived database check authenticates the existing key record in a read-only transaction before workload apply. [Recovery flow](../../../platform/deploy/k3s/recover.go#L81) · [History and shared Jobs](../../../platform/deploy/k3s/initialize.go#L76) · [Credential verification](../../../platform/deploy/k3s/recovery_credentials.go#L59) · [Read-only transaction](../../../platform/internal/cloudbackend/variables.go#L131) | Recover fixtures verify binding identities, refusal of invalid inputs, both history operations, and failed database check ordering. Real SQLite verifies retained rows and both empty tables. Retained-pack REST and saved-upload restart component tests passed. The loopback PostgreSQL tests skipped, and the physical restore belongs to PR 2.5.11. [Recover fixtures](../../../platform/deploy/k3s/recover_test.go#L44) · [SQLite](../../../platform/internal/cloudbackend/application_history_test.go#L352) | Implemented with executable local evidence |
| Withhold success during a stalled requested revision. Report cluster recovery and the URL, then direct the operator to application serving status when both revisions are Ready. | Recover calls the same desired-revision waiter as Initialize. CLI output follows that gate and instructs the operator to check each application's Serving status. The plan and implementation use equivalent wording for that instruction. [Recovery handoff](../../../platform/deploy/k3s/recover.go#L138) · [Readiness gate](../../../platform/deploy/k3s/rollout.go#L43) · [Completion output](../../../platform/deploy/k3s/cli.go#L154) | Hold and release fixtures exercise each deployment and reject stale Ready state. The timeout fixture checks that success lines are absent and Reconcile can finish afterward. Observing a real application restore pending remains part of PR 2.5.11. [Readiness and retry fixtures](../../../platform/deploy/k3s/recover_test.go#L465) | Implemented with executable local evidence |
| Resume compatible partial recovery and preserve restored identities during later updates. | Bootstrap state records the source, mode, binding provenance, and exact retained identities. Reconcile verifies the completed recovery record and reuses the same checks. A temporary Pod from an uncertain create can be identified by its attempt marker, and cleanup is guarded by UID. [Recovery checkpoints](../../../platform/deploy/k3s/bootstrap_state.go#L54) · [Reconcile verification](../../../platform/deploy/k3s/reconcile.go#L44) · [Temporary Pod lifecycle](../../../platform/deploy/k3s/recovery_credentials.go#L70) | Lost-response, changed-identity, cleanup, and completed-recovery Reconcile regressions passed. The embedded shell regression passed in WSL2 and rejects a symlink before applying ownership changes. [Binding retry](../../../platform/deploy/k3s/recover_test.go#L200) · [Credential fixtures](../../../platform/deploy/k3s/recover_test.go#L293) · [Linux shell regression](../../../platform/deploy/k3s/recover_linux_test.go#L11) | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. Recover runs in the selected operator context and keeps the original key in its protected copy and immutable Secret. The CLI uses Kubernetes readiness for cluster completion. Per-application serving remains available through the existing authorized browser, REST, and MCP status interfaces. [Design lens](../design-lens.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Per-namespace restoration](../future/go-backend-roadmap.md#observe-live-engines)

## Open Questions and Assumptions

- No developer decision is required. The cluster operator supplies a matched PostgreSQL backup, restored Longhorn volumes, and the original volume passphrase. Kubernetes fixture success establishes the command's decisions and sequencing. Real storage and application state require the disposable-cluster rehearsal. [Storage contract](../future/roadmap.md#durable-execution-traces) · [Recovery runbook](../../../platform/deploy/k3s/README.md#recover-from-a-cloud-checkout)

## Verification Results

- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./cmd/loomspan-cloud ./internal/credentialprompt ./internal/cloudconfig -count=1 -timeout=20m`. The final tree passed the Go and PowerShell installer fixtures. K3s finished in 679.543 seconds.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationHistoryStoreAvailabilityAndRecovery|TestSavedUploadAnalysisWorkspaceRecoversAfterRestart|TestRetainedPackRoutes|TestRetainedPackStorageDiagnostic|TestRestoredVariableKeyVerificationIntegration|TestApplicationVariableKeyIntegration|TestPublicationRecoveryRestore|TestRetainedPackHistoryIntegration|TestPostgresSavedUploadRoutesIntegration)$' -count=1 -v`. SQLite retained and empty history, saved-upload restart, and both retained-pack component checks ran and passed. The PostgreSQL-dependent cases explicitly skipped because the disposable loopback fixture settings were absent. The run used filesystem permissions needed for the Windows saved-upload ACL test.
- PASS — `go -C platform run ./cmd/loomspan-installer recover --help`.
- PASS — `go -C platform build -o $archOut ./cmd/loomspan-installer ./cmd/loomspan-cloud` with an existing temporary output directory for each of `GOOS=linux`, `GOARCH=amd64` and `arm64`, and `CGO_ENABLED=0`. An earlier invocation without the architecture directories failed because Go requires a directory when compiling multiple packages.
- PASS — `go -C platform test -c -o $binary ./deploy/k3s` with `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`, followed by `wsl.exe --distribution Ubuntu --cd 'C:\opendev\code\loomspan-cloud\platform\deploy\k3s' --exec $linuxPath '-test.run' 'TestGoInstallerRecover' '-test.timeout' '15m'`. All Recover fixtures and the embedded-shell test passed. The binary was built in a Windows temporary directory accessible to WSL2 after the sandbox-private path could not be executed there.
- PASS — `git diff --check`, `git diff --cached --check`, and `gofmt -l $paths` over tracked changes and untracked Go sources.
- NOT RUN — `go -C platform test ./... -timeout=20m` and `go -C platform run ./internal/buildtool verify`. The affected suites passed independently in this review. The implementation testing record captures the combined-platform environment and isolated retry results. PR 2.5.6 and PR 2.5.17 own combined-platform verification. [Implementation verification](../plans/PR-2.5.5-recover-cluster-testing.md#implementation-verification)

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns actual mounts and restored pack, trace, and history observations on replacement K3s. It also owns capturing a real application restore still pending after both requested workloads are Ready and the installer reports recovery. [Installer lifecycle rehearsal](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Phase 5 completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md#completion-evidence)

## Disposition

`clean`. The current tree has sufficient local evidence for both acceptance criteria. The independent review found no actionable issues and made no implementation changes.
