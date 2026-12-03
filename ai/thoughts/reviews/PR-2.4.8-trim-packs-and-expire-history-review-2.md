# PR 2.4.8 Code Review — Cycle 2

## Scope and Repository State

Reviewed the complete ticket delta from `4275afd`, including unstaged and ticket-related untracked production code, fixtures, tests, research and plans. The staged diff was empty. Preserved the unrelated `platform/web/debug.log` unopened. Reviewed the pack path from Stage through reviewed Publish and Restart admission, serving and recovery, and the history path from invocation arrival and operation timestamps through SQLite appends, reads and expiry. Evaluated the implementation against the ticket, the Phase 4 completion criteria, and the product contracts on [pack history](../future/go-backend-roadmap.md#pack-history), [cleanup](../future/go-backend-roadmap.md#trace-cleanup-job), [application history](../future/go-backend-roadmap.md#application-invocation-log) and [durable storage](../future/roadmap.md#durable-execution-traces).

## Findings

No actionable findings after fixes and re-review.

## Findings Resolved in This Context

### [P2] Release the shared history writer when the application row is busy

- Location `platform/internal/cloudbackend/application_retention.go:110` and `platform/internal/cloudbackend/application_history.go:318`.
- Scenario. Expiry passes the initial creation guard. Stage or another application operation then holds that row while expiry deletes old rows in SQLite. The final PostgreSQL guard waits while expiry owns the shared SQLite writer. A full PostgreSQL connection pool causes the same wait at checkout.
- Impact. The guard can wait five seconds. An in-flight invocation or operation append, including an append for another application, can exhaust its one-second write budget while waiting on this expiry and lose a current history entry.
- Evidence. A disposable PostgreSQL test held the selected application's real row lock after the initial eligibility check. Before the fix, expiry failed to release the writer within the ordinary append budget. The corrected test uses two occupied PostgreSQL connections and observes the actual row contention error while the holder remains active. Another application can append to both tables, the selected application's old and new records survive the rollback, and the next expiry succeeds after releasing the row.
- Fix. Reserve the PostgreSQL connection before waiting on SQLite and request the same row lock with `NOWAIT` at the commit guard. Propagate contention as a cleanup failure, roll back both deletes, and leave retry to the next stateless pass. Preserve the creation check and keep the row locked through successful SQLite commit.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Count eligible ZIPs by unique digest and bytes, trim oldest first within positive and zero limits, and measure remaining bytes and time | `pack_store.go:120` confines enumeration and orders canonical regular ZIPs by persisted modification time. `application_retention.go:168` rechecks the protected set between removals and `:200` makes a fresh post-trim observation. | `TestPackRetentionInventory`, `TestPostgresPackRetentionAccounting`, and `TestPostgresPackRetentionProtectionChanges` cover shared files, current and pending references, changing protections, oldest-first ordering, empty and invalid inputs, and measurement. | Implemented |
| Publish acceptance and trim protect the same ZIP in both orderings without waiting on engine calls under the row lock | `publication_store.go:188` checks the file and establishes the pending receipt before commit. `publication_store.go:290` includes the current staged and published pointers and pending operation digests. `application_retention.go:168` locks and rechecks before removal. | `TestPostgresPackRetentionPublishRace` uses actual reviewed Publish and controlled engine validation. `TestPostgresPackRetentionAccounting` separately isolates pending Restart, checks retained downloads and verifies the operation log and durable pointers and receipts. | Implemented |
| Physically expire both SQLite tables at the inclusive cutoff while preserving recent and concurrent appends | `application_history.go:293` runs both indexed deletes in one transaction. `application_retention.go:92` passes a single cutoff from the read-retention clock and rechecks the original application at commit. Ordinary read-time filtering remains in `readHistoryPage`. | `TestApplicationHistoryPhysicalExpiry`, `TestApplicationHistoryExpiryRollback`, `TestPostgresRetentionExpiryDoesNotBlockHistoryOnBusyApplication` and the existing read expiry tests. | Implemented |
| A stale selection cannot trim a replacement's ZIP or expire replacement rows | `application_retention.go:45` verifies lifecycle and exact creation UUID on the locked row. The pack remover confirms the observed file identity under the guard and SQLite keys both tables by creation UUID. | `TestPostgresRetentionCreationIsolation` checks Deleting, gone, namespace reuse at an identical ZIP path, late ineligibility, both sets of history rows and stale measurement rejection. | Implemented |
| Keep scheduled cleanup internal and carry its results through the existing authorized application reads | Ready runtime installs the shared component in `startup.go:167`. Existing pack reads consult retained ZIPs and history reads apply the same per-creation filters through REST, browser and MCP. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) | Backend browser profile and transport parity checks, signed pack download fixture, and full backend suite. | Implemented at the storage-owner boundary |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. Go retains responsibility for filesystem and SQLite access. Content and current permission boundaries are preserved. Existing internal and persisted formats continue to serve the authorized reads without any compatibility layer.

## Open Questions and Assumptions

- None. Post-trim inventory and the protection sample can observe changes across the two reads under the planned soft quota. A later pass rescans the storage. The test fixtures implement namespace reuse directly, with the owner-deletion workflow assigned to PR 2.4.13.

## Verification Results

- FAIL — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresRetentionExpiryDoesNotBlockHistoryOnBusyApplication$'` — pre-fix regression reproduced against disposable PostgreSQL.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention|ApplicationHistory.*Expir|PostgresRetention)'` — all eight top-level focused tests executed after the fix, including real PostgreSQL, SQLite, and the symlink fixture.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention|ApplicationHistory.*Expir|PostgresRetention)'` — all eight focused tests executed under the race detector, with the repository's Windows C toolchain.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend` — full backend package with native PostgreSQL and local signed REST and MCP fixtures. Tests requiring a hosted issuer, the full outbound deadline, or the real Java fixture remained opt-in.
- PASS — `git diff --check`.
- The first focused attempt inside the Windows sandbox could not connect to the loopback PostgreSQL fixture and could not create the symlink. The scoped host runs above exercised both without skipping them. Go version `go1.26.5 windows/amd64`.

## Residual Risks and Optional Developer Checks

- The scheduled pass and quota reporting remain in PR 2.4.9 and PR 2.4.10. Owner deletion with real slug reuse is in PR 2.4.13. Installed encrypted-volume filesystem behavior and the integrated lifecycle walkthrough are in PR 2.4.15.
- Full module, strict Framework input and canonical frontend/build verification were exercised during Step 4. This cycle independently verified the scoped backend. No optional developer checks for this ticket.

## Disposition

- `fixes-applied`. Launch an independent Step 5 context for the updated implementation.
