# PR 2.3.15 Search Application History Code Review — Cycle 2

## Scope and Repository State

Reviewed the current checkout against the pre-ticket `main` commit `953980346536dd67a7e2164a46b58b2b9cf45e78`. Scope included tracked changes and new files for the ticket, its plans, the Go runtime and PostgreSQL migration, the browser route, and installer manifests, scripts, and fixtures. The ticket was the sole untracked input at triage. No staged changes were present. Prior review artifacts were excluded from the review inputs.

I followed the history writes from routing, committed mutations, and durable publication receipts through SQLite, then traced read-time authorization, paging, and expiry to REST, MCP, and the browser. I checked the installation, reboot, and restore boundaries against both runtime open modes and fake Kubernetes tests. I reviewed the Phase 4 contracts against the changes required today.

## Findings

### [P2] Queue concurrent local SQLite writers within the shared deadline

- Location: `platform/internal/cloudbackend/application_history.go:293`.
- Scenario: An invocation burst and overlapping management requests admit multiple history writes against the same SQLite file. Several pooled connections compete for SQLite's single writer lock and retry after the same 20 ms delay even when all contention comes from the local process.
- Impact: A successful underlying invocation or mutation can lose a history entry under avoidable lock contention. Multiple waiting writers can also hold database connections that searches would use.
- Evidence: The first disposable PostgreSQL-backed package run under concurrent verification load hit `context deadline exceeded` in the 40-writer history test. The same focused test passed five isolated repetitions before the fix, consistent with the load-sensitive threshold. The database pool can run eight connections and the prior write path lets every local connection enter the execution/retry loop independently.
- Fix: Give each open history store one context-aware write permit. Local writers wait for it under the existing deadline. SQLite still coordinates with an external writer, and searches can use the pool while local writers wait. A regression assertion holds the local permit and verifies that an operation write honors its deadline while queued.

## Findings Resolved in This Context

The SQLite store now serializes local writes ahead of connection acquisition. The same context bounds local admission, connection acquisition, and retrying an external SQLite lock. The initial review and re-review identified no other actionable findings.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Manager searches both histories across the browser, REST, and MCP. Combined filters, ties, intervening inserts, and changed scope preserve paging rules. | `authorizedHistoryPage` checks current access on every call. Both route/tool pairs share structured filters, a signed filter and application scope, and event time plus insertion ID keyset order. The SQL candidate read bounds each caller identity query and merges their results. | `TestApplicationHistoryTransportParity`, `TestApplicationHistoryStoreSnapshotPaging`, `TestApplicationHistoryStoreCallerSearchIndexes`, REST authorization tests, and the workspace history tests. | Implemented |
| Auto-refresh polls the visible first page only. Transient failure preserves results. Permission loss clears them. | `ApplicationHistoryPage.tsx` keys reads by application, tab, filters, and cursor, cancels old requests, pauses its interval off page one or while hidden, and clears history on access denial. The workspace handles discovery downgrade independently. | Workspace tests cover both tabs and the five-second boundary, navigating to older pages and back, hidden browser state, failures, and an out-of-order response during an application switch. | Implemented |
| Recording preserves routing, actor and action fields, receipt linkage, and underlying outcomes when history is unavailable. | Routing appends once before dispatch. Management appends after effective writes with the admitted creation ID. Publication acceptance and outcome use the durable receipt request ID. Storage or contention failures are logged and do not decide durable outcomes. | `TestApplicationHistoryStoreConcurrentWrites`, `TestApplicationHistoryStoreOperationGroupDeadline`, and signed invocation, operations, membership, integration, publication, and recovery tests in the Go backend. | Implemented |
| Both histories enforce 30-day expiry during paging, and Phase 4 covers physical cleanup and deletion. | Each page reevaluates `event_time > cutoff`. The Phase 4 milestone specifies deletion by creation ID in both tables, handling concurrent writes and stale cleanup work. | `TestApplicationHistoryStoreSnapshotPaging` keeps the candidate immediately before expiry and drops it at expiry on continuation. Contract review covered future cleanup and deletion. | Implemented |
| Encrypted backend-only volume is persistent. Recovery restores both tables together or explicitly starts empty. | The installer tracks per-volume identities, initializes only when explicitly provisioning, and validates the restored database before deployment. Runtime has an existing-file-only open. The PostgreSQL UUID changes when a namespace is reused. | Installer initialize, reconcile, restored, and empty cases, `TestApplicationHistoryStoreAvailabilityAndRecovery`, and `TestPostgresApplicationHistoryCreationIsolation`. | Implemented |
| Contracts describe the cutover and old storage and response dependencies are gone. | Roadmap, REST/MCP, browser, Phase 4, and installer recovery documents match the new behavior. Runtime and fixture paths use SQLite and the operations endpoints return a page. | Legacy path search, fixture compilation, and code/contract inspection. | Implemented |

## Active Project Guardrails

- The design lens records no active entries. Both APIs and the browser use the same authorized Go operation. Entry data preserves invocation arguments and file metadata while retaining the existing exclusion of file contents and variable values.

## Open Questions and Assumptions

- None require a developer decision. Phase 4 owns the scheduled cleanup and application deletion implementation.

## Verification Results

- PASS — `go test -count=1 ./internal/cloudbackend` on disposable loopback PostgreSQL 17 after the fix. The full run included real application recreation and both transport paths. The TLS connection-attempt assertion passed in this run.
- PASS — `go test -count=5 ./internal/cloudbackend -run '^TestApplicationHistoryStoreConcurrentWrites$'` and `go test -count=1 ./internal/cloudbackend -run 'History|OperationsLog'` after the fix.
- PASS — `go test -count=1 ./deploy/k3s`.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test`. All 645 tests passed.
- PASS — `go test -count=1 ./internal/mcpadapter ./internal/cloudconfig ./cmd/loomspan-cloud` with Windows ACL fixture access.
- PASS — Linux/amd64 `go build -o <temporary-file> ./cmd/loomspan-cloud` with `CGO_ENABLED=0` after the review fix.
- PASS — `python -c "compile(open('deploy/k3s/phase1-acceptance/verify.py', encoding='utf-8').read(), 'verify.py', 'exec')"` and `git diff --check`.
- PASS — `rg -n 'application-logs|invocations\.jsonl|operations\.jsonl' internal deploy web/src` returned no legacy references.
- FAIL — First `go test -count=1 ./internal/cloudbackend` on disposable loopback PostgreSQL with other heavy suites running hit the history concurrency issue described above and observed two TLS connection attempts instead of one in `TestInvokePlacementIntegration`.
- FAIL — `go test ./...` in the Windows sandbox reproduced unrelated file-DACL fixture errors.
- FAIL — `go run ./internal/buildtool verify` stopped on the existing ignored `.framework-inputs/target`. The installed Node 24.22.1 also differs from the verifier's pinned Node 24.18.0.

## Residual Risks and Optional Developer Checks

- Confirm Longhorn reattachment across nodes and backup restoration in an explicitly authorized disposable K3s environment. Local tests exercised existing SQLite files across reopen, real data restored from a quiesced copy, and installer storage decisions with fake Kubernetes resources.

## Disposition

- `fixes-applied`. The code and regression test changed in this context and require independent review.
