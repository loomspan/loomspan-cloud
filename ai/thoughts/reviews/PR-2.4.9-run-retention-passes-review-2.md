# PR 2.4.9 Code Review — Cycle 2

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against `b6c1d7c`, including tracked modifications and untracked implementation, tests and manifests. Read the ticket, research, implementation and testing plans, the Phase 4 handoffs, and the linked retention, interface and storage contracts. Reviewed independently of earlier review artifacts. The pre-existing untracked `platform/web/debug.log` was left unopened and untouched.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle wrote only this review.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Skip unavailable or incomplete snapshots and overlapping starts. Freeze defaults, overrides, skips and selections for the pass. Invalid, corrected and Deleting applications remain isolated. | `retention_api.go` uses one runtime pointer, an Active-creation query and complete projection validation. `retention_client.go` validates required fields before returning the snapshot. `retention_pass.go` admits an exclusive lock and uses that snapshot while rechecking lifecycle with Go. | `TestRetentionConfigSnapshot`, `TestRetentionAPI`, `TestRetentionClientSnapshotValidation`, `TestRetentionPassOverlap`, `TestPostgresRetentionSnapshotFailure` and `TestPostgresRetentionPass` exercise the boundaries, including real reload and another application continuing. | Implemented |
| Install the UTC five-minute workload with private authenticated Go calls and a writable trace-only data mount. Skip a tick that arrives during an active pass. | `retention.yaml`, `retention-certificates.yaml`, `backend.yaml`, `ingress.yaml` and `install.ps1` wire the job, distinct identities and ports, and the exact data mount. The command exit window keeps the active Job visible through Kubernetes' missed-start deadline in the graceful case. The filesystem lock also protects against concurrent duplicate delivery. [Kubernetes concurrency and scheduling](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/#concurrency-policy) | `TestInstallerRetention` and `TestRetentionCommand` verify the rendered schedule, mount, listener isolation, Secret identities, apply order and tick window. `TestRetentionAPI` rejects missing and wrong identities and checks the public handler. The PostgreSQL integration uses the real private TLS listener. | Implemented with deployed observations assigned to PR 2.4.15 |
| Trim oldest completed traces and support zero quota. Preserve active and abandoned writes, completion-grace traces, protected packs and persistent uploads. Physically expire both histories. | `retention_traces.go` reuses the scanner's bounded terminal evidence and compares completion time with a stable name tie-breaker. `retention_pass.go` sends one Go pack trim, then asks Go to expire both SQLite histories. `application_retention.go` keeps pack protection and creation locks and the history commit guard. | `TestRetentionTraces`, `TestPostgresRetentionPass`, `TestPostgresPackRetentionAccounting`, `TestPostgresPackRetentionProtectionChanges`, `TestPostgresPackRetentionPublishRace`, `TestApplicationHistoryPhysicalExpiry` and `TestApplicationHistoryExpiryRollback` assert files, usage and actual SQLite rows. | Implemented |
| Report separate successful engine and pack measurements with their original times. Audit actual partial removals, preserve prior accepted usage, continue other applications and rescan next pass. | `retention_pass.go` orders engine, pack, history and report. Engine and pack owners count successful unlinks and can audit before later failure. `retention_usage.go` accepts the pair atomically for the guarded creation and preserves newer pairs. `README.md` identifies counts, byte trends and disk-space inspection. | `TestPostgresRetentionPass`, `TestPostgresRetentionUsage` and all six cases of `TestPostgresRetentionPassPartialFailure` verify measurements, error order, retry, prior usage and the lost acknowledgment case. | Implemented |
| Preserve replacement files and usage on namespace reuse. | `retention_traces.go` opens and matches the old directory before the live creation check, then checks the selected file and removes through the pinned handle. Go locks the original row for pack removal, expiry commit and report admission. The downstream deletion sequence keeps the slug reserved through removal of the old directory. [Deletion contract](../future/go-backend-roadmap.md#application-permissions) | `TestPostgresRetentionPassReuse` checks old selection and delayed report delivery against an actual replacement creation. `TestRetentionTracesPinnedDirectory` replaces the namespace after the check and exercises selected-file disappearance and replacement. | Implemented with real owner deletion assigned to PR 2.4.13 |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The platform's trace fidelity rule is preserved. Cleanup interprets existing completion evidence, removes eligible files and leaves remaining contents intact.
- The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) explicitly makes scheduled cleanup an internal Go peer. PR 2.4.10 retains ownership of the Manager quotas read across REST, MCP and the browser.
- Internal contracts changed in place under the pre-release rule. Coverage includes the shared retained scanner and existing storage owners. No compatibility shim or compatibility-version increment was introduced.

## Open Questions and Assumptions

- The lifecycle guarantee depends on deletion removing the old trace directory before releasing the slug. That ordering is already specified by the roadmap and PR 2.4.13.

## Verification Results

Commands use the pinned Go 1.26.5 toolchain from `platform/`. PostgreSQL runs used the existing disposable loopback fixture. The password stayed in its existing fixture file.

- FAIL — `go test -p 1 -count=1 -v ./internal/cloudconfig ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s -run 'Test(Retention|PostgresRetention|PostgresPackRetention|PackRetentionInventory|ApplicationHistory.*Expir|InstallerRetention)'` in the Windows sandbox — fixture credential path and native directory rename were unavailable and a symlink case skipped. A scoped host rerun exercised those checks.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudconfig ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s -run 'Test(Retention|PostgresRetention|PostgresPackRetention|PackRetentionInventory|ApplicationHistory.*Expir|InstallerRetention)'` on the host — authenticated worker calls with real PostgreSQL and SQLite, pack protection, both lifecycle race windows, native symlink and rename checks, command behavior and installer fixture executed.
- FAIL — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(Retention|PostgresRetention|PostgresPackRetention)'` in the Windows sandbox — the same fixture path and filesystem restrictions prevented required cases. The host rerun passed.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(Retention|PostgresRetention|PostgresPackRetention)'` on the host — the PostgreSQL fixture and all six partial-failure cases executed, with the native race checks and no detected data races.
- PASS — `go test -p 1 -count=1 -v ./deploy/k3s -run '^TestInstaller(HistoryRecovery|RejectsStorageDrift)$'` — verified recovery and rejection of drift.
- PASS — `go test -p 1 -count=1 ./internal/cloudbackend ./internal/traceanalysis -run 'Test(Retained|ReadRetained|ClassifyTraceRetention)'` in the sandbox without a database fixture — package smoke check, supplemented by the verbose native-host check and the PostgreSQL retention gate.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend ./internal/traceanalysis -run 'Test(RetainedRuns|RetainedRun|RetainedSummary|RetainedPersistentRange)'` on the host — existing index discovery, rename, original lookup and boundary parser behavior passed.
- PASS — `go build -p 1 ./cmd/loomspan-cloud ./internal/cloudbackend` with `GOOS=linux`, `GOARCH=amd64`, `CGO_ENABLED=0`.
- PASS — `git diff --check b6c1d7c` and pinned `gofmt -l` across all changed Go source, including untracked implementation and tests.
- NOT RUN — `go test -p 1 -count=1 ./...`, `go run ./internal/buildtool framework-inputs verify` and `go run ./internal/buildtool verify` were not repeated in this cycle. The Stage 4 gates are recorded in the testing plan. Independent review checks target every acceptance criterion and both PostgreSQL/SQLite and process/filesystem boundaries.

## Residual Risks and Optional Developer Checks

- PR 2.4.15 owns observed scheduling, mounted storage isolation, cross-node lock contention and release, same-directory rename and retained lookup after engine replacement on an operator-designated installation. Local kernel-lock and installer fixtures establish local execution and wiring. Kubernetes scheduling can miss or duplicate Jobs, and a hard process or node loss bypasses graceful exit timing. [Kubernetes Job creation](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/#job-creation)
- PR 2.4.13 owns the real owner-deletion overlap proof, including final directory removal before slug release. The local tests emulate that ordering and verify the stale file selections and measurements at their shared boundaries.

## Disposition

- `clean`
