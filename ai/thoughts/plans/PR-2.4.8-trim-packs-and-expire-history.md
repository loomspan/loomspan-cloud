# Pack trimming and physical application history expiry implementation plan

## Overview

- Ticket [PR 2.4.8](../tickets/PR-2.4.8-trim-packs-and-expire-history.md)
- Research [Pack trimming and physical application history expiry](../research/PR-2.4.8-trim-packs-and-expire-history.md)
- Outcome. Go takes one eligible retention selection and applies two creation-scoped storage operations. It protects live pack references and measures eligible bytes after trimming. It expires both SQLite histories at the same inclusive cutoff.

## Current State

- `platform/internal/cloudbackend/startup.go` already constructs the shared `packStore` and opens `applicationHistory` on the dedicated volume. State contains the Postgres database and is replaced on successful config reload.
- `pack_store.go` writes canonical SHA-256 ZIP filenames in a confined namespace directory and preserves the original file time when it reuses a digest. `staging.go` uses `lockAdmittedApplication` to coordinate Stage with `postgresPublicationStore.admit` in `publication_store.go`. Publish and Restart commit their receipt before calling the engine. `packDigestProtected` supplies the three Phase 2 protection sources.
- `application_history.go` records Unix-nanosecond event times in two SQLite tables indexed by creation ID and time. `readHistoryPage` already hides rows at or before the rolling cutoff. `Application.historyID` is assigned in Postgres per creation, and a replacement can reuse a namespace and digest path with a new creation ID.

## Desired End State

- An internal caller passes the snapshot namespace and original creation ID for both operations, plus the effective pack limit for trimming. A successful trim returns eligible bytes and the UTC observation time. A selection where the application is gone, replaced or Deleting returns a skip, distinct from success and storage failure. A skipped or failed operation yields no usable measurement.
- Trim counts every canonical regular pack ZIP once, including superseded staged packs and complete files left by failed Stage transactions. A current staged, current published or pending Publish/Restart digest is protected and excluded from usage. Clean oldest first by on-disk upload time, with digest filename as the tie-breaker. Preserve operational history and durable publication receipts during pack trimming.
- Physical expiry only affects rows for the selected creation whose invocation arrival or operation event time is at or before one cutoff. The operation commits both deletes together. Current read-time expiry remains independently enforced. Existing authorized pack and history reads continue to supply REST, MCP and browser through the shared Go operations. [Pack history](../future/go-backend-roadmap.md#pack-history) · [Application invocation log](../future/go-backend-roadmap.md#application-invocation-log)

## Scope

### In scope

- Ready Go runtime wiring, confined pack inventory and removal, short application-row transactions, one creation-scoped SQLite expiry transaction, and executable local tests.

### Out of scope

- PR 2.4.9 owns authenticated internal transport, job schedule, pass snapshot capture (including invalid overrides and effective limits), trace cleanup, per-app reporting and failure handling. PR 2.4.10 owns creation-keyed quota observations and Manager-authorized REST, browser and MCP quota reads. PR 2.4.11 owns owner-delete admission. PR 2.4.13 owns drained deletion, slug release, and stale reports and selections across actual deletion and reuse. PR 2.4.15 owns integrated and installation verification. This ticket keeps the normal Go and build verification gates green. [Cleanup job](../future/go-backend-roadmap.md#trace-cleanup-job) · [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)
- The shared Go storage owners are internal because the cleanup job is an internal process. Existing authorized read paths surface the effects across REST, MCP and the browser. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Active Project Guardrails

None recorded in [the design lens](../design-lens.md). Repository instructions require preserving content and using existing access boundaries. The approved development contract uses breaking changes in place where required. No migration or compatibility-version increment is needed.

## Impact and Risk Analysis

- A file candidate can become protected after selection. Stage may reuse its digest, Publish may accept it and receipt completion may change protection. Both deleting an eligible candidate and admitting a protection reference use the same application-row lock. A fresh initial and final inventory can run outside the lock. Each removal rechecks the original creation, current references, and file identity under the lock.
- A namespace can be reused while a retention selection is paused. Only the original creation authorizes removal. Missing candidates can be tolerated, but replacement ZIPs at the same pathname, including a same-creation re-upload, require fresh selection. Canonical names, confined handles and regular-file checks keep unrelated entries and links outside accounting and removals.
- SQLite rows use the creation ID as their key, so there is no cross-creation SQLite deletion even across reuse. Eligibility is checked before scheduling SQLite work and again before committing it. Release of the namespace during writer contention leads to a skip and rollback. The database remains unavailable on open failure, and callers can distinguish failure from a valid empty result.

## Implementation Approach

Wire one internal `applicationRetention` into `RuntimeState` from the ready database, pack store and history store in `startup.go`. Introduce a small internal `retentionCreation` carrying namespace and nonempty history ID. Validate it at both entry points and validate the limit (zero is valid, negative is invalid). Use `trimPacks(ctx, creation, limit)` returning a `packRetentionMeasurement` with `EligibleBytes` and `MeasuredAt`, and `expireHistory(ctx, creation)` returning an error. Use a shared `errRetentionIneligible` sentinel for gone, replaced and Deleting selections. Translate only those lifecycle outcomes, so connection, filesystem, SQLite and context failures reach the caller. The PR 2.4.9 consumer can stop a skipped application's work without publishing its measurement and log operational failures independently. Eligibility granted by the caller's configuration snapshot is fixed for this call. The operation checks live creation and state and never reloads an effective limit.

Separate ZIP enumeration and selection from candidate removal. Inventory records a canonical filename, digest, original upload timestamp, size and file identity. A single reference query yields the protected digest set for the same namespace. Build the set from the Phase 2 query in `publication_store.go` so the bulk accounting and per-digest protection use the same SQL sources and `outstandingPublication` predicate. A sorted inventory lets the trimmer consider each original candidate once, including any that have become eligible since enumeration. Recalculate the inventory's eligible bytes in each short removal turn using the live reference set so a newly protected digest elsewhere in the scan does not prompt needless removal. Keep an inventory size total and a digest lookup for subtraction so the critical section does not have to walk the directory or the inventory.

After the sweep, make a fresh filesystem observation and take a fresh, creation-checked protection sample. Compute the reported bytes from this pair of observations. The timestamp refers to that post-trim observation, which can change immediately as a new ZIP or reference appears. If concurrent writes leave the app above quota beyond the visited candidate set, return the actual measured eligible bytes. The next pass rescans and retries. Keeping all scans and sorting outside the row lock preserves short lock duration. This is retained pack usage for a soft quota. [Pack history](../future/go-backend-roadmap.md#pack-history)

Use an explicit SQLite transaction for expiry with one cutoff from `applicationHistory.now().Add(-historyRetention)` per eligible call. Reuse the in-process writer queue and busy handling, keeping each retry a whole transaction. Reserve the Postgres connection before entering the SQLite writer queue. Complete the SQLite deletes before requesting the final Postgres eligibility lock with `NOWAIT`. If the row is busy or the lock cannot confirm eligibility, roll back both deletes. Row contention is a retriable cleanup failure so the next scheduled pass can retry. Otherwise keep the application row locked through SQLite commit, releasing it promptly after the outcome. Existing application history writers release their Postgres application transactions before appending. This ordering keeps the application row free while expiry waits for SQLite and avoids holding the shared SQLite writer while waiting on the Postgres pool or an application row. Preserve that ordering when PR 2.4.13 adds drained application cleanup.

The implementation bounds Postgres acquisition and lookups with the existing SQL timeout. After acquiring the transaction, it releases the lock explicitly so caller cancellation cannot release it during a filesystem removal or SQLite commit. SQLite expiry bounds writer-queue waits and busy retries with the existing writer budget. The delete transaction itself uses the caller's context so a large deletion can finish. Ordinary appends keep their existing write deadline.

## Phase 1 — Internal entry point and pack owner

### Changes

- [x] `platform/internal/cloudbackend/startup.go` and `application_retention.go` — Wire `applicationRetention`. Implement the input checks, skip sentinel and original-creation guard using `lockAdmittedApplication` with mandatory identity. Use bounded read-committed transactions for short row locks. Check eligibility early and before returning a successful final measurement, including empty directories and under-quota calls.
- [x] `platform/internal/cloudbackend/pack_store.go` — Add a confined namespace inventory and single-candidate remove. Use a directory listing only to enumerate names. Read metadata with confined `Lstat`, require canonical lowercase digest + `.zip` and a regular file. Ignore unrelated or temporary entries and tolerate vanished paths. A missing namespace directory counts as empty while the app is eligible. Stat, read or remove errors other than absence must surface. Use the file modification time already preserved by Stage. Check context between entries and candidates. Keep ZIP content hashing on the existing read and upload paths.
- [x] `platform/internal/cloudbackend/publication_store.go` — Factor the three reference sources as a shared digest selection. Keep `packDigestProtected` as a wrapper only if a current caller still uses it. The trimmer uses the same keyed lookup as a set per transaction and checks the candidate's membership under the lock. The admission existence and pending receipt sequence remains in `postgresPublicationStore.admit`.
- [x] `platform/internal/cloudbackend/application_retention.go` — Split collection and the production candidate loop so concurrency tests can hold a real selected inventory before entering removal. For each candidate that may be removed, lock and validate the original row and get current references under that lock. For an eligible candidate, reopen with confined handles and compare regular-file identity, size and timestamp against the observation, then remove under the lock. Skip a now protected, missing or changed pathname. Update the working inventory when missing or reselected next pass due to an identity change. Check whether the remaining eligible inventory is within the limit before unlinking. Release the transaction before proceeding to the next candidate. Rescan, read current protections under a short guarded transaction, and return the measurement.
- [x] `platform/internal/cloudbackend/pack_store_test.go` and `application_retention_integration_test.go` — Verify inventory, accounting, positive and zero quotas, original age, all reference sources, history and receipt survival, and both reviewed Publish orderings using the production trimmer.

### Automated verification

- [x] `go test -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention)'` — canonical file accounting, reference and lifecycle checks, and real Publish ordering. Configure the disposable loopback database.

### Optional developer checks

- None for the component. PR 2.4.15 owns verification of mounted-volume semantics.

## Phase 2 — History owner and original-creation proof

### Changes

- [x] `platform/internal/cloudbackend/application_history.go` — Add `expireBefore` on the SQLite store to delete from `invocations` and `operations` using `application_id = ? AND event_time <= ?` with the same identity and cutoff. Factor the writer queue and bounded busy retry out of `record` only as needed for reuse. Keep ordinary append behavior and error logging. A transaction applies both deletes, rolls back on error and invokes an internal eligibility guard around commit so stale selections stay unchanged. Handle nil or unavailable history as `errHistoryStorage`.
- [x] `platform/internal/cloudbackend/application_retention.go` — Implement `expireHistory` with the initial and final guards and the single cutoff. Skip early for an already ineligible creation and roll back on a late skip. Keep the SQLite operation independent of pack quota and reduce no history read scope.
- [x] `platform/internal/cloudbackend/application_history_test.go` and `application_retention_integration_test.go` — Inspect both SQLite tables directly for inclusive deletion, recent and concurrent writes, rollback after the second statement fails, and fixture-based namespace reuse. Prove stale physical pack and SQLite selections cannot affect the replacement even when they target identical pack pathnames and expired rows.

### Automated verification

- [x] `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationHistory.*Expir|PostgresRetentionCreationIsolation)'` — inclusive cutoff and atomic deletion of both tables, preserving recent writes and both lifecycles where required.
- [x] `go test -p 1 -count=1 ./...` and `go run ./internal/buildtool verify` — safe module regression and canonical verification with exact pinned inputs and toolchains. The companion testing plan includes the PostgreSQL and Windows fixture preparation and race gate.

### Optional developer checks

- None. The installed lifecycle walkthrough remains with PR 2.4.13 and PR 2.4.15.

## Test Strategy

Reuse the initialized modernc SQLite and disposable Postgres fixtures. Assert raw files and SQLite rows in addition to observable retained-pack results and request receipts. Pause an actual reviewed Publish at the controlled engine boundary to prove the trimmer can run while validation or dispatch is outstanding. Use deterministic barriers around the production inventory and apply stages. Recreate a fixture row with the same namespace and a new identity to prove the storage-owner behavior before the real owner deletion ticket.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Unique bytes, oldest eligible, three protection sources, positive and zero quotas, measured time | Canonical metadata inventory, shared protection query, short candidate removal, post-trim measurement | `TestPackRetentionInventory`, `TestPostgresPackRetentionAccounting` |
| Publish-first holds ZIP or removal-first yields re-upload without receipt, no engine call under row lock | `postgresPublicationStore.admit` and production `trimPackInventory` use the same application lock | `TestPostgresPackRetentionPublishRace`, real receipt and gated exchange |
| Inclusive atomic expiry, concurrent unexpired writes, replacement history and pack safety | `applicationHistory.expireBefore`, `applicationRetention.expireHistory` and original-creation checks around trim and expiry | `TestApplicationHistoryPhysicalExpiry`, `TestApplicationHistoryExpiryRollback`, `TestPostgresRetentionCreationIsolation` |

## Risks and Rollback/Recovery

The trimmer may delete an earlier eligible file before encountering a later storage error. Return that error without a success measurement. The next pass is stateless and inventories remaining files. On SQLite error or late ineligibility roll back both tables and let the next scheduled pass retry. The component adds no schema changes. Reverting code stops subsequent trims/expiry but does not restore deleted retained data. Normal pack re-upload or existing operator backup/restore supplies recovery where applicable. [Storage and recovery](../future/roadmap.md#durable-execution-traces) · [Cleanup job failure handling](../future/go-backend-roadmap.md#trace-cleanup-job)

## References

- [Companion testing plan](PR-2.4.8-trim-packs-and-expire-history-testing.md)
- [Pack history contract](../future/go-backend-roadmap.md#pack-history) · [Cleanup job contract](../future/go-backend-roadmap.md#trace-cleanup-job) · [History contract](../future/go-backend-roadmap.md#application-invocation-log) · [Phase 3 API](../future/phase-3-api.md)
- [Reviewed Publish](../tickets/PR-2.2.6-publish-reviewed-packs.md) · [Retained packs](../tickets/PR-2.2.7-download-retained-packs.md) · [SQLite histories](../tickets/PR-2.3.15-search-application-history.md)
- [Pack filesystem](../../../platform/internal/cloudbackend/pack_store.go) · [Publish storage](../../../platform/internal/cloudbackend/publication_store.go) · [History storage](../../../platform/internal/cloudbackend/application_history.go)
