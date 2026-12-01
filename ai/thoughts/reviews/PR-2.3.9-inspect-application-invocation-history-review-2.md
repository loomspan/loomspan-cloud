# PR 2.3.9 Code Review — Cycle 2

## Scope and Repository State

Reviewed the integrated `main` checkout against `b49be2f` in Full 5-Step Pipeline mode. Scope included tracked and untracked invocation source, application operations, REST and MCP adapters, startup, routing and history tests, and the ticket, research, and plans. PR 2.3.10 and PR 2.3.11 artifacts and isolated worktrees were outside this review.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| One routing decision before any engine execution | `platform/internal/cloudbackend/invocation.go:109` appends after target selection and before the engine call. The existing dispatch result stays independent of history. | `TestPostgresInvocationHistoryIntegration` observes the persisted entry inside the TLS engine callback, counts one entry for success, engine failure, and response loss, and checks the no-target case with zero dispatches. | Implemented |
| Exact arrival, verified attribution, and submitted values | `platform/internal/cloudbackend/http_policy.go:59` captures request arrival before routing and deadlines. `invocation_rest.go:14` and `mcp.go:52` supply the trusted entry point before auth and body work. `invocation.go:150` stores normalized signed email or integration ID and asserted subject, raw ordinary arguments, and upload descriptors. Disabled and denied calls return before append. | `TestPostgresInvocationHistoryIntegration` delays both entry points, verifies signed browser-like REST and HTTP MCP, checks an issued key and asserted subject, and inspects raw MCP history for integer fidelity. It covers zero disabled logging and exclusion of key, file content, companion name, and engine-response metadata. | Implemented |
| Namespace-local append across processes, malformed records, and append failure | `platform/internal/cloudbackend/invocation_log.go:118` locks the regular namespace file before the tail check and full write. Both native lock implementations retry contention for one second. Snapshot reads use read-only confined file descriptors. | `TestInvocationLogStore`, `TestInvocationLogLockCrossProcess`, and `TestPostgresInvocationHistoryIntegration` exercise concurrent writers, independent namespaces, malformed and torn lines, no read-side mutation, lock release, and continued dispatch after a logged append failure. | Implemented |
| Exact retention and stable newest-first continuation | `platform/internal/cloudbackend/invocation_log.go:278` uses a frozen file prefix and an arrival-plus-offset cursor. It recomputes the rolling cutoff and uses an encoded-byte page budget with at most 50 entries. A large single record is returned whole, and continuation is anchored to the last emitted entry. | `TestInvocationLogPaging`, `TestInvocationLogPagingLargeEntries`, and `TestPostgresInvocationHistoryPagingIntegration` cover ties, out-of-order appends, refresh, cross-interface continuations, whole-record byte budgeting, exact expiry, and operations history independence. | Implemented |
| Current Manager permission and common response | `platform/internal/cloudbackend/application_operations.go:175` checks Manager access before reading the cursor or filesystem. `invocation_history_rest.go:10` and `mcp_invocation_history_tool.go:16` use that operation. | `TestInvocationHistoryRoutes`, `TestPostgresInvocationHistoryPagingIntegration`, and `TestCloudMCPApplicationToolSchemasIntegration` cover startup, cursor validation, signed permission changes on continuation, current-role checks, wire schema, and identical pages. | Implemented |

## Active Project Guardrails

- The owner component preserves ordinary submitted JSON and does not classify or rewrite it based on content. Upload payload and credential metadata are outside the typed history record. The shared operation enforces current Manager access.
- REST and MCP call one authorized operation. The browser administration milestone and Phase 4 physical cleanup follow the [interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [invocation history contract](../future/go-backend-roadmap.md#application-invocation-log).
- No additional guardrails are recorded in `design-lens.md`.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test -p=1 ./internal/cloudbackend -run 'TestInvocation(Log|HistoryRoutes)|TestPostgresInvocationHistory(Integration|PagingIntegration)|TestInvoke|TestApplicationOperationsLog|TestCloudMCPApplicationToolSchemasIntegration' -count=1 -v` with disposable PostgreSQL. Both PostgreSQL history tests executed.
- PASS — `go -C platform test -race -p=1 ./internal/cloudbackend -run 'TestInvocationLog|TestPostgresInvocationHistory(Integration|PagingIntegration)' -count=1 -v` with disposable PostgreSQL, Windows MinGW, and cgo.
- PASS — `git diff --check b49be2f`.
- NOT RUN — Native Linux recompilation and duplicate complete release build. The testing plan records the Linux native process proof, and PR 2.3.11 owns final release builds. The opt-in extended deadline and packaged Java tests skipped during this local selection. The signed TLS engine fixture executed the changed routing and dispatch paths.

## Residual Risks and Optional Developer Checks

- The configured two-node shared-volume lock check remains optional. Native Windows cross-process verification passed here. The testing plan records corresponding Linux process evidence.

## Disposition

- `clean`
