# PR 2.5.4 code review — cycle 2

## Scope and Repository State

Reviewed the unstaged and untracked ticket changes against clean baseline `ab0077d` on `main`. The index was empty. The review covered CLI dispatch and installed inputs, the bootstrap record checks, shared runtime planning and apply, coordinated drain and restart, the rollout waiter, the fake kubectl harness and assertions, and the operator instructions. The ticket, research, plans, Phase 5, and the storage and timeout-policy contracts define the expected behavior. Verification used local fixtures and builds.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| A healthy no-op preserves workload and storage identities, accepts closed stdin, and waits for new revisions during an update. | `cli.go:131` dispatches Reconcile without a prompt. `reconcile.go:44` checks the completed immutable record with historical inputs before selecting the runtime images. `reconcile.go:100` only drains when a changed policy or interrupted workload makes a drain necessary. `rollout.go:43` requires both requested revisions in the same observation pass. | `TestGoInstallerReconcileNoOp` compares installed resources and reads on the first pass, then invokes the executable without stdin. `TestGoInstallerReconcileRequestedRevisions` holds each requested image update at an old Ready revision and withholds the URL until both are Ready. | Implemented |
| A timeout-policy edit reaches all deployed paths, storage drift fails before workload changes, and a stalled rollout can retry with the same data and keys. | `deploy.go:219` renders maintained routes and workloads from the verified mounted policy. `reconcile.go:139` observes engine then Go reaching zero with no selected Pods left. `reconcile.go:211`, `reconcile.go:239` and `reconcile.go:261` guard stopped revisions, startup and obsolete Service deletion by identity. | `TestGoInstallerReconcileMissionTimeout` covers the MCP floor, all four routes, ordering, and rejected admission. `TestGoInstallerReconcileRejectsIncompatibleState` withholds runtime writes and premature key repair. `TestGoInstallerReconcileRetry` checks the stalled deployment diagnostic and stable desired, storage and credential identities over retries. | Implemented |
| Preserve the browser, REST and MCP hostname, restricted engine boundary and separate storage mounts. | `deploy.go:219` uses the existing manifests and exact routing and policy checks. `reconcile.go:44` verifies established storage and trust inputs before mounting or applying workloads. | Route and durable resource comparisons in Reconcile fixtures, the existing deployment graph fixtures, and backend policy, readiness and SQLite tests. | Implemented |

## Active Project Guardrails

- `ai/thoughts/design-lens.md` records no active guardrails. The development-stage direction applies to the bootstrap contract. Reconcile requires the completed Go record and preserves a compatible installation.
- Runtime reconciliation keeps the existing application interface on one public hostname. The temporary inspector reads only the mounted settings subpath. The key checks and fixture comparisons preserve values and report identity or equality outcomes.

## Open Questions and Assumptions

- The supported procedure keeps the durable configuration stable during a single operator run. Fixture evidence covers the guarded requests and returned resource identities. Actual storage and Kubernetes controller behavior require the planned disposable-cluster test.

## Verification Results

- PASS — `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcile' -count=1 -timeout=15m` — 163.858s.
- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1 -timeout=15m` — K3s completed in 527.732s with the existing PowerShell installer fixtures.
- PASS — `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1`.
- PASS — `go -C platform run ./cmd/loomspan-installer reconcile --help`.
- PASS — `$env:GOOS = 'linux'; $env:CGO_ENABLED = '0'; foreach ($env:GOARCH in @('amd64', 'arm64')) { go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-pr254-cycle2-$env:GOARCH") ./cmd/loomspan-installer; if ($LASTEXITCODE) { exit $LASTEXITCODE } }`.
- PASS — `git diff --check`, `git diff --cached --check`, and `gofmt -l platform/deploy/k3s/bootstrap_objects.go platform/deploy/k3s/bootstrap_state.go platform/deploy/k3s/cli.go platform/deploy/k3s/deploy.go platform/deploy/k3s/deployment_fixture_test.go platform/deploy/k3s/initialize.go platform/deploy/k3s/installer_test.go platform/deploy/k3s/reconcile.go platform/deploy/k3s/reconcile_test.go`.
- NOT RUN — `go -C platform test ./...` — The implementation run passed K3s and reproduced the Windows sandbox DACL failures in unrelated standalone Console tests. PRs 2.5.6 and 2.5.17 own combined-platform verification.
- NOT RUN — `go -C platform run ./internal/buildtool verify` — `node --version` returned `v24.22.1`. Buildtool requires 24.18.0. PRs 2.5.6 and 2.5.17 own combined-platform verification with the required tools.

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns the disposable Linux and WSL2 lifecycle rehearsal. Compare real Deployment revisions and Pod UIDs through no-op and update, verify the observed drain and ingress behavior, and check retained configuration, packs, traces and SQLite history. [Installer cutover](../tickets/PR-2.5.11-verify-installer-cutover.md)
- PR 2.5.5 owns subsequent Reconcile verification against a completed replacement-cluster recovery record. [Recover](../tickets/PR-2.5.5-recover-cluster.md)

## Disposition

`clean`. Both acceptance criteria have executable fixture evidence. This context found no actionable issues and made no implementation changes.
