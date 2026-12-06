# PR 2.5.4 installation reconciliation code review — Cycle 1

## Scope and Repository State

Reviewed the working tree against clean baseline `ab0077d` on `main`. The index was empty. Ticket scope includes the new Reconcile command, the shared bootstrap and runtime paths, fixture changes, and operator documentation. The ticket, plans, Phase 5, and existing storage and timeout contracts governed the review. Verification used local processes and fixtures.

## Findings

### [P3] Distinguish variable-key recovery for Go installations

- Location `platform/deploy/k3s/README.md:326`.
- Scenario An operator loses the variable-key Secret in a completed Go installation and follows the runbook to recreate it under the same name with the original bytes before running Reconcile.
- Impact Go Reconcile still rejects the replacement. The runbook presents a recovery procedure that can leave the operator with a stopped backend and no explanation for the failed retry.
- Evidence Go Reconcile calls `verifyInstallation`, which invokes `bootstrapRun.finish`. `ensureVariableKey` uses `bootstrapRun.ensure` to compare the live Secret UID with the immutable checkpoint. A recreated Secret always receives a new Kubernetes UID. The PowerShell command verifies the value format without requiring that UID. [Reconcile verification](../../../platform/deploy/k3s/reconcile.go#L44) · [Recorded resource validation](../../../platform/deploy/k3s/bootstrap_state.go#L184) · [Go key check](../../../platform/deploy/k3s/bootstrap_credentials.go#L90) · [PowerShell key check](../../../platform/deploy/k3s/install.ps1#L359)
- Fix Identify the existing procedure as PowerShell-specific. For Go installations, direct operators to preserve the original key and matching data for explicit recovery, which establishes new identities in PR 2.5.5. [Recovery contract](../future/go-backend-roadmap.md#encryption-at-rest) · [Recovery ticket](../tickets/PR-2.5.5-recover-cluster.md)

## Findings Resolved in This Context

The runbook now states the Go UID check and separates the older in-place PowerShell procedure. The implementation plan records the `inspectBootstrapResidue` handoff so PR 2.5.5 can verify subsequent Reconcile against a completed recovery record. Code and test behavior were unchanged. Re-review found no further actionable findings.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Verify a healthy no-op, closed stdin, and preserved installation and workload identities | `run` dispatches without a prompt. `verifyInstallation` checks the immutable record and both storage bindings before runtime work. The unchanged templates avoid a drain and the waiter returns on the first confirmed pass. | `TestGoInstallerReconcileNoOp` compares the installed objects and mounted policy, checks for no scale or provisioning write, and exercises the CLI with closed stdin. | Implemented |
| Wait through older Ready Pods, and retry the same desired revision on timeout | `runtimePlan.deploy` captures both admitted deployment revisions. `waitForDeployments` requires matching UID, generation, spec and observed Ready counts before the CLI prints the URL. The command leaves desired objects applied on timeout. | `TestGoInstallerReconcileRequestedRevisions` holds each older Ready workload separately. `TestGoInstallerReconcileRetry` verifies the timeout diagnostic, stable desired objects, and unchanged durable state on retry. | Implemented |
| Coordinate mounted timeout changes across engine, backend, browser, REST and MCP | `inspectInvokeBudgets` checks the mounted policy and arithmetic. `planRuntime` dry-runs routing. `drainForPolicy` stops engine then backend and confirms their selected Pods are gone before routing changes. Both stopped templates are staged before guarded scale-up. | `TestGoInstallerReconcileMissionTimeout` checks the engine and backend drain order, matching budgets, paths and Services, obsolete Service ownership, and guarded restart. The backend tests verify budget interpretation. | Implemented |
| Refuse incompatible storage before dependent writes and preserve credentials on retry | `verifyInstallation` requires the complete record and validates namespace, volume and credential identities. `bootstrapRun.finish` defers marker-bound Console copy repair until validation completes. | `TestGoInstallerReconcileRejectsIncompatibleState` injects storage and credential faults and verifies no live apply or provisioning changes. The retry fixture compares retained objects and original key material by equality. | Implemented |

## Active Project Guardrails

The design lens records no additional guardrails. Operator Reconcile preserves the Full Cloud routing contract and the isolated engine boundary. Fixture diagnostics establish credential equality without including credential values. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Durable storage](../future/roadmap.md#durable-execution-traces) · [Timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy)

## Open Questions and Assumptions

The operator follows the documented boundary of one reconciliation at a time and keeps mounted settings stable while it runs. Fixtures model intended Kubernetes apply and scale semantics. They do not establish actual Pod or storage-controller behavior.

## Verification Results

- PASS — `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcile' -count=1 -timeout=15m` — 153.413 seconds. Covers argument handling, no-op, old Ready holds, incompatible state, all three timeout transitions, and interrupted retry.
- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1 -timeout=15m` — the full related Go and PowerShell installer fixture suite passed, with K3s in 494.991 seconds.
- PASS — `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1` — backend budget parsing, readiness, and real SQLite history.
- PASS — `go -C platform run ./cmd/loomspan-installer reconcile --help` — CLI flags and exit status.
- PASS — `$env:GOOS='linux'; $env:CGO_ENABLED='0'; foreach ($arch in @('amd64','arm64')) { $env:GOARCH=$arch; go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-pr254-review1-$arch") ./cmd/loomspan-installer; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE } }` — both installer architectures built.
- PASS — `git diff --check`, `git diff --cached --check`, and `$paths = @(git diff --name-only -- '*.go') + @(git ls-files --others --exclude-standard -- '*.go'); gofmt -l $paths` — no whitespace or formatting differences.
- NOT RUN — `go -C platform test ./...` — Step 4 ran the full suite. It passed K3s and reproduced the Windows ACL issue in unchanged standalone Console packages.
- NOT RUN — `go -C platform run ./internal/buildtool verify` — `node --version` returned `v24.22.1`, while the verifier requires 24.18.0.

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns disposable-cluster checks for actual UID and revision preservation, real scale and server-side apply behavior, changed ingress budgets, and the preserved mounted files. PR 2.5.8 owns testing the unpacked installer. PRs 2.5.6 and 2.5.17 own broader platform verification on hosts with the pinned toolchain and Windows ACL support. [Linux and WSL2 rehearsal](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Unpacked installer](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Testing plan](../plans/PR-2.5.4-reconcile-requested-revisions-testing.md)

## Disposition

`fixes-applied`. A fresh reviewer must verify the resulting implementation and runbook before commit.
