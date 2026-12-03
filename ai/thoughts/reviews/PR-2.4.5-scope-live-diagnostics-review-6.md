# PR 2.4.5 Code Review — Cycle 6

## Scope and Repository State

- Reviewed the working tree against clean cumulative baseline `6591d46` in pipeline mode under the Full 5-Step Pipeline. The review included tracked changes and untracked ticket implementation, fixtures, plans, and research. No changes were staged. The unrelated `platform/web/debug.log` was left alone. Prior review artifacts were excluded from this cycle’s inputs.
- Traced the authenticated engine observation and exact session/trace join into application windows, signed REST and MCP entry points, shared subscriber accounting, and the application-bound browser routes. Reviewed permission deadlines and reload publication, cursor and page boundaries, abort and teardown, resource bounds, and preservation of standalone replay and content contracts.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Read and follow only the selected application through REST, MCP, and the browser, including list refresh, paging, detail, and authorization. | `live_diagnostics.go`, `live_diagnostics_provenance.go`, `live_diagnostics_rest.go`, `mcp_live_diagnostics.go`, and `CloudLiveDiagnosticsRoute.tsx` validate current observation and exact root identity, gate reads at current Manager access, filter by initiating namespace before projection, and keep app-local snapshots, cursors and coverage. Both detail adapters give the same result for a missing or foreign session. | Signed `TestPostgresCloudLiveDiagnosticsIsolation` exercises actual REST and HTTP MCP routes, continuation scope, byte limits, revocation and Caller denials. `TestCloudActivityObserverProvenanceAndReconnect` exercises authenticated source attribution and stale-work cancellation. Chromium exercises Cloud navigation, list paging, refresh, detail, denied roles, and an app switch with an in-flight request. | Implemented |
| Apply interval reloads to live viewers, keep delivery flowing through permission checks, isolate failure, and handle recreation and absence. | `startup.go` publishes the effective interval with a change notification. The relay checks current access in its own cancellable task against the namespace and verified email. The stream and shared engine observation have independent lifetimes. | `TestCloudLiveDiagnosticsReloadSchedule` and `TestCloudLiveRelayReloadAndOverflow` check reload timing, non-overlap, blocked and failed checks, and peer delivery. Signed `TestPostgresCloudLiveDiagnosticsPermissions` changes the creation identity in Postgres and verifies continued owner delivery, former Manager closure, and owner closure when the app is absent. | Implemented |
| Recover one overflowing tab, keep a visible upstream gap without replay of the outage, and preserve standalone diagnostics. | `live/window.go` and the shared live service use bounded history and queues, an atomic scoped checkpoint, and gap notices. `engine_observation.go` reconnects from the fresh engine watermark. The browser independently refreshes and resumes the affected tab, preserves gaps, and keeps the standalone paired profile. | Blocked-writer and engine-observer tests check independent overflow, replay handoff and fresh upstream watermarks. Cloud two-tab Chromium exercises recovery, both notices, persistent gap, and retry after transient permission verification failure. The selected standalone Chromium cases exercise paired live activity, replay, target changes and artifact acquisition. | Implemented |

## Active Project Guardrails

- The design lens records no additional guardrails. The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [application permission rules](../future/go-backend-roadmap.md#application-permissions) are reflected in the shared access checks and namespace handling. [Platform instructions](../../../platform/AGENTS.md) preserve in-scope execution content and the pinned compatibility contract. The patch does not modify the Framework inputs, compatibility version, or storage schema.

## Open Questions and Assumptions

None. Reused the existing executables built and linked against the current production source for this review’s browser verification.

## Verification Results

- PASS — `git diff --check 6591d46` — No whitespace errors in the tracked diff.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'` — Both signed PostgreSQL cases and the controlled observer, relay, permission-schedule and bounds cases ran.
- PASS — `npm --prefix web run typecheck` — Pinned Node and npm.
- PASS — `npm --prefix web test -- src/activity/ActivityProvider.test.tsx src/observability/ObservabilityProvider.test.tsx` — 37 tests passed.
- PASS — `npm --prefix web run test:e2e -- cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts` — Nine Chromium tests passed using the embedded frontend.
- FAIL — `go test -race -count=1 ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` — The existing SQLite invocation-history byte-budget test reached its context deadline during concurrent execution. The other three packages passed.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationHistoryStoreInvocationByteBudget|PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'` — The SQLite test passed on isolation and the signed diagnostics fixtures ran under the race detector.
- FAIL — `go test -p 1 -race -count=1 ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` — SQLite, live, browser API, and MCP passed. The existing signed staging concurrency test failed its current staged revision assertion. That test waits for two duplicate uploads to reach the application row lock, then starts another upload after releasing the lock without a barrier for the duplicate transactions to finish. The staging code and fixture are unchanged in this ticket.
- PASS — `go test -race -count=20 ./internal/cloudbackend -run '^TestPostgresStagingIntegration$'` — All 20 isolated repetitions passed on the clean baseline `6591d46` and all 20 passed on the reviewed change. Neither isolated run reproduced the staged-selection failure from the aggregate run.
- PASS — `go test -p 1 -race -count=1 ./internal/cloudbackend` — The full Cloud package passed on rerun, including the signed diagnostics, staging and SQLite history tests. Together with the earlier passes for live, browser API and MCP, this covers all four race packages.
- NOT RUN in this context — `go run ./internal/buildtool framework-inputs verify`, `go test ./...`, `go run ./internal/buildtool build`, and `go run ./internal/buildtool build-cloud` — The [testing plan](../plans/PR-2.4.5-scope-live-diagnostics-testing.md#execution-evidence) records the full gates. This cycle reused the exact-source executables and independently reran the acceptance and race suites above. Broad build and unrelated-package regressions were outside this rerun.

The signed Go and Chromium commands used host permissions for disposable Windows loopback, browser, and profile filesystem operations. Go tests ran from `platform` with Go 1.26.5, and browser checks ran with Node 24.18.0 and npm 12.0.2. All integration data came from local fixtures.

## Residual Risks and Optional Developer Checks

- The end-to-end installed-stack invocation and real deletion/recreation walkthrough is assigned to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). This ticket’s signed fixture verifies application recreation and deletion effects on subscription access with disposable Postgres rows.
- No optional developer checks.

## Disposition

- `clean`
