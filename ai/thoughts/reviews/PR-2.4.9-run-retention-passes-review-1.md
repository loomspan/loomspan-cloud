# PR 2.4.9 Code Review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline work against `b6c1d7c`. The index was empty. Scope included the unstaged ticket, Go changes and installer modifications, plus the untracked plans, research, Go sources and tests, and the workload and certificate manifests. The pre-existing `platform/web/debug.log` was outside ticket scope and left unopened. No files were staged or committed.

Traced installed Job admission through the command, shared inode lock, mTLS listener and runtime/config snapshot. Followed trace parsing and pinned directory operations, Go pack protection and history transactions, and creation-scoped usage acceptance. Reviewed installer paths for Initialize, Reconcile and Recover, public routing and existing retained-run readers. Compared the independently reconstructed behavior with the ticket, roadmap, phase and implementation/testing plans.

## Findings

No actionable findings remain after the local fix.

## Findings Resolved in This Context

### [P2] Hold the previous Job through the deadline when its pod starts late

- Location — `platform/cmd/loomspan-cloud/main.go:104`, `runScheduledRetention`.
- Scenario — A Job from the previous tick is still active at the next scheduled tick while its Pod waits to start. Its Pod starts two seconds after the new tick and finishes an admitted pass a second later. Kubernetes can still create the missed Job once the previous Job completes. [Kubernetes CronJob concurrency policy](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/#concurrency-policy)
- Impact — Two cleanup passes can run within seconds of one another, contrary to the missed-tick behavior in the [cleanup contract](../future/go-backend-roadmap.md#trace-cleanup-job). The filesystem lock prevents simultaneous work but is already released when Kubernetes starts the second Job.
- Evidence — `TestRetentionCommand/pod_starts_after_tick` failed against the original condition with no delay where 12 seconds remained in the existing grace window. The original condition compared the tick with the Pod process start, while Kubernetes tracks the Job from creation.
- Fix — Base the bounded hold on the admitted pass's finish time. Keep the Job active through the creation deadline when it finishes in that window, regardless of when the Pod started. Contenders and late finishes keep their immediate exit. The regression passes with the fix.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Admit at most one active pass. Skip unready or incomplete snapshots. Apply one captured configuration through reload, skip invalid and Deleting applications, resume after correction and continue healthy applications. | `retention.yaml`, `runScheduledRetention`, `openRetentionLock`, `loadRetentionSnapshot`, `RetentionSettings`, and live creation checks | `TestInstallerRetention`, `TestRetentionCommand`, `TestRetentionPassOverlap`, `TestRetentionAPI`, `TestRetentionClientSnapshotValidation`, `TestRetentionConfigSnapshot`, `TestPostgresRetentionSnapshotFailure` and `TestPostgresRetentionPass` | Implemented |
| Install the isolated authenticated peer and the writable trace mount. | Dedicated ClusterIP, mTLS server and worker certificates, retention-only credential projection, and public listener and ingress exclusions. Installer applies the workload after storage validation and the backend. | `TestInstallerRetention`, `TestInstallerContract`, `TestInstallerHistoryRecovery`, and actual loopback TLS in `TestRetentionAPI` and the Postgres fixture | Implemented |
| Trim oldest durable traces first including at zero quota. Preserve active and grace files, protected packs and persistent uploads. Physically expire both histories. | `retentionTraces.trim` shares retained evidence parsing. Go owns archive protection, row-locked pack removals and SQLite expiry. Worker mounts neither upload nor pack storage. | `TestRetentionTraces`, `TestPostgresRetentionPass`, `TestPostgresPackRetentionAccounting`, `TestPostgresPackRetentionPublishRace`, `TestPostgresPackRetentionProtectionChanges`, and both history expiry tests | Implemented |
| Report independent byte counts and times for successful applications. Audit real removals, retain the prior report after failure, continue other applications and rescan disk on retry. | `retentionPass.trim`, `retentionUsageStore.record`, pack removal outcomes and deferred trace audit. Pack and trace measurements retain independent clocks. | `TestPostgresRetentionPass`, `TestPostgresRetentionUsage`, `TestPostgresRetentionPassPartialFailure`, and `TestPackRetentionInventory` | Implemented |
| An old pass cannot remove replacement files or attach stale usage. | Open and compare the original namespace handle before live admission and use only handle-relative operations afterward. The pack and history owners and report receiver check the original creation while holding the row lock for destructive work or acceptance. | `TestPostgresRetentionPassReuse`, `TestRetentionTracesPinnedDirectory` and `TestPostgresRetentionCreationIsolation`. PR 2.4.13 owns the owner-entry-point proof. | Implemented |
| Use the internal peer boundary and retain the Manager quota handoff. | No user-facing surface changes. The usage getter requires the namespace and creation ID. | Public path and application-token rejection in `TestRetentionAPI`, creation isolation, runtime reload and restart in `TestPostgresRetentionUsage`. | Implemented |

## Active Project Guardrails

- The design lens records none. The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) places the job behind the internal peer boundary. PR 2.4.10 owns the Manager-visible read through REST, MCP and browser.
- Root and platform AGENTS apply. The worker reads recorded eligibility and trims whole files. It leaves kept trace content and uploaded content intact. New transport and internal signatures follow the development-stage rules without a compatibility shim or version increment.

## Open Questions and Assumptions

- None. The scheduling fix uses the existing ten-second start deadline and 15-second threshold. It adds no new persisted state or timing contract.

## Verification Results

- FAIL as expected before the fix — `go test -p 1 -count=1 ./cmd/loomspan-cloud -run '^TestRetentionCommand$'` — the late Pod case reported a zero hold.
- PASS — `go test -p 1 -count=1 -v ./cmd/loomspan-cloud -run '^TestRetentionCommand$'` — all six scheduling cases passed after the fix.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudconfig ./internal/cloudbackend ./internal/traceanalysis ./deploy/k3s -run 'Test(Retention|PostgresRetention|PostgresPackRetention|PackRetentionInventory|ApplicationHistory.*Expir|Retained|Installer)'` — disposable loopback Postgres, SQLite, TLS, Windows file/lock fixtures and local fake kubectl ran. Both reuse races, partial-failure cases and installation recovery passed. Used Windows host execution for the loopback and filesystem fixture permissions.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(Retention|PostgresRetention|PostgresPackRetention)'` — native race detector with disposable loopback Postgres and Windows filesystem fixtures on the host.
- PASS — `go build -p 1 ./cmd/loomspan-cloud ./internal/cloudbackend` with `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0`.
- PASS — `git diff --check b6c1d7c` and `gofmt -l` for all changed and new Go paths. Git warned about existing configured line-ending conversion and reported no whitespace errors. No Go formatting differences.
- NOT RUN — `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool verify`, `go test -p 1 -count=1 ./...` — Step 4 ran the full gates. This context used focused executable acceptance, installer, race and command regression evidence. The review fix is confined to Go command scheduling, with no Framework inputs or frontend changes.

## Residual Risks and Optional Developer Checks

- PR 2.4.13 verifies the race through actual owner deletion and preserves the trace-directory-before-row-release invariant described in the [deletion contract](../future/go-backend-roadmap.md#application-permissions).
- PR 2.4.15 owns the operator-designated K3s checks for observed scheduling, logs, mounts, cross-node lock and rename, and retained lookup after engine replacement. Local lock and fake installer tests supply component evidence. The deployed scheduler and shared-volume behavior remain to be observed.

## Disposition

- `fixes-applied`. Re-reviewed the complete ticket scope after the scheduling change. A fresh context must review the revised work.
