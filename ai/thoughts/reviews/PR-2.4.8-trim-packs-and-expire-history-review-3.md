# PR 2.4.8 Code Review — Cycle 3

## Scope and Repository State

Reviewed the full ticket change against `4275afd`, including unstaged changes to startup, pack storage, publication protection, staging locks and history storage, plus the new retention owner, filesystem and integration tests, research, and both plans. The index was empty. Prior review artifacts and the unrelated `platform/web/debug.log` were left unread and untouched. This was Step 5 of the Full 5-Step Pipeline.

## Findings

No actionable findings.

The pack scan uses confined namespace handles and canonical regular ZIP entries. The trimmer rechecks the creation, the protection set and the file identity at removal. Stage and publication admission share the application row lock, so a successful Publish or Restart admission establishes its durable hold before trim can remove its ZIP. The lock is held through removal and SQLite commit even if the caller cancels. Directory scans and engine exchanges run outside the lock. The final scan and protection query provide a post-trim observation for the soft quota. [Pack history contract](../future/go-backend-roadmap.md#pack-history)

History expiry uses both tables' creation and event-time indexes in a single SQLite transaction. The final `NOWAIT` eligibility check uses a reserved Postgres connection. It can roll back both deletes promptly if that application row is busy. Read-time expiry and existing best-effort append deadlines continue to apply. The change adds no user-facing endpoint, payload logging, or disclosure path. [Application history](../future/go-backend-roadmap.md#application-invocation-log) · [Trace cleanup job](../future/go-backend-roadmap.md#trace-cleanup-job)

## Findings Resolved in This Context

None. This cycle added only the review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Count physical eligible bytes once, trim oldest eligible first, honor all holds, return measured bytes and time at positive and zero quotas | [Pack inventory](../../../platform/internal/cloudbackend/pack_store.go#L120), [selection and measurement](../../../platform/internal/cloudbackend/application_retention.go#L149), [shared protection set](../../../platform/internal/cloudbackend/publication_store.go#L290) | `TestPackRetentionInventory`, `TestPostgresPackRetentionAccounting`, `TestPostgresPackRetentionProtectionChanges` prove canonical accounting, repeated digests, equal-age ordering, original upload age, released holds, remaining bytes and time, unrelated-file isolation, and retained downloads/history. The accounting test exercises real pending Publish and Restart and isolates the Restart hold from the current publication pointer. | Implemented |
| Publish-first preserves the ZIP and trim-first requires re-upload with no accepted request. Engine exchange does not hold the row lock | [Publication admission](../../../platform/internal/cloudbackend/publication_store.go#L188), [row-locked trim](../../../platform/internal/cloudbackend/application_retention.go#L168) | `TestPostgresPackRetentionPublishRace` exercises the production trim loop and reviewed Publish. Trim completes during the held exchange after receipt acceptance. The reverse ordering observes HTTP conflict, no new receipt, and no engine exchange. | Implemented |
| Expire both tables at the cutoff, preserve unexpired concurrent appends, and protect a replacement creation's rows and pack files | [SQLite expiry](../../../platform/internal/cloudbackend/application_history.go#L293), [expiry coordination](../../../platform/internal/cloudbackend/application_retention.go#L92), [creation guard](../../../platform/internal/cloudbackend/application_retention.go#L45) | `TestApplicationHistoryPhysicalExpiry`, `TestApplicationHistoryExpiryRollback`, `TestPostgresRetentionCreationIsolation`, and `TestPostgresRetentionExpiryDoesNotBlockHistoryOnBusyApplication` verify raw rows, inclusive cutoff, rollback after a failed second delete, concurrent writes, late Deleting, busy-row rollback and retry, and reuse with identical pack paths and a fresh UUID. | Implemented |
| Wire both owners in ready Go state and keep external capabilities shared | [Startup wiring](../../../platform/internal/cloudbackend/startup.go#L163), [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) | The accounting and Publish tests use the runtime trimmer. The related package exercises shared history and pack reads. The [phase scope](../phases/go-backend-phase-4-diagnostics-and-deletion.md) places the scheduled pass on the internal interface. | Implemented |

## Active Project Guardrails

- The design lens records no active guardrails. Repository prompt and data fidelity rules remain satisfied by creation-scoped expiry and unchanged content on surviving records. This change introduces no compatibility shims or version increment.
- The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) continues to govern user-facing reads across REST, browser and MCP. The [cleanup job contract](../future/go-backend-roadmap.md#trace-cleanup-job) assigns scheduled storage work to the internal interface.

## Open Questions and Assumptions

None.

## Verification Results

Go commands ran from `platform/` with Go 1.26.5. The PostgreSQL runs used the prepared disposable loopback fixture. The race run used CGO with the MSYS2 GCC specified in the platform instructions.

- FAIL — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention|ApplicationHistory.*Expir|PostgresRetention)'` under the Windows sandbox. The sandbox prevented access to the configured loopback fixture and skipped the symlink subtest for lack of privilege. The scoped host retry covered both.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention|ApplicationHistory.*Expir|PostgresRetention)'` under scoped host execution. All eight tests and the symlink subtest passed with PostgreSQL, SQLite and temporary pack files.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend` under scoped host execution (93.431 seconds). All required local coverage ran, including the related staging, publication, retained download, invocation and operation history tests. Hosted issuer, full outbound deadline and packaged Java engine checks retained their normal opt-in skips.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention|ApplicationHistory.*Expir|PostgresRetention)'` under scoped host execution. All eight tests and the symlink subtest passed under the race detector.
- PASS — `gofmt -l internal/cloudbackend/application_history.go internal/cloudbackend/application_history_test.go internal/cloudbackend/application_retention.go internal/cloudbackend/application_retention_integration_test.go internal/cloudbackend/pack_store.go internal/cloudbackend/pack_store_test.go internal/cloudbackend/publication_store.go internal/cloudbackend/staging.go internal/cloudbackend/startup.go` produced no paths.
- PASS — `git diff --check 4275afd`.
- NOT RUN in this cycle — `go test -p 1 -count=1 ./...`, `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool verify`. Step 4 recorded these passes in the [testing plan](../plans/PR-2.4.8-trim-packs-and-expire-history-testing.md#verification-notes). The independent backend checks cover all changed Go code and acceptance criteria. Cross-module and build-toolchain verification therefore relies on the Step 4 run.

## Residual Risks and Optional Developer Checks

None for this ticket. [PR 2.4.9](../tickets/PR-2.4.9-run-retention-passes.md) owns the installed internal job and pass reporting, [PR 2.4.10](../tickets/PR-2.4.10-show-application-quotas.md) owns authorized quota reads, [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md) owns actual owner-deletion overlap evidence, and [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md) owns installed cross-node filesystem evidence.

## Disposition

- `clean`
