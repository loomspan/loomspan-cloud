# Application operations history implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.11-read-application-operations-log.md)
- [Research](../research/PR-2.2.11-read-application-operations-log.md)
- Baseline `3b2e090b1791618990e12a1cff330dce15349127`
- Managers can read all recorded application operations in file append order. Each event derives from a committed change or receipt transition.

## Current State

- `platform/deploy/k3s/manifests/storage-bootstrap.yaml` provisions `application-logs` and `manifests/backend.yaml` mounts it at `/var/lib/loomspan/application-logs`. Full Cloud runs one replica with Recreate. The disposable ingress fixture already creates the subpath.
- `platform/internal/cloudbackend/staging.go` commits an insert only for a new staged revision. Only that branch knows whether the result is new. `stage` can return invalid or unavailable advice after admission.
- `platform/internal/cloudbackend/publication_store.go` writes the actor and database acceptance timestamp and returns an intent after commit or verification of the original ID. `record` can return a terminal receipt without changing its row. Live dispatch and recovery both call it. `publication_recovery_store.go` separately classifies startup interruptions.
- `platform/internal/cloudbackend/application_settings.go` returns an effective-change flag after a requests setting commits. `variables.go` serializes edits with the same owned-application lock. It currently discards whether a PUT overwrote an existing row or a DELETE removed one.
- `platform/internal/cloudbackend/publication_rest.go` owns the Manager gate. `backend.go` registers ready routes and `server.go` identifies application routes that receive a JSON startup error.

## Desired End State

Each application has a JSON Lines file whose complete entries can be read by a current Manager through `GET /operations-log`. Successful reads return one `entries` array in append order, including an empty array before any event. The file remains available after its packs are removed.

An event carries only the fields in the [Phase 2 wire contract](../future/phase-2-rest-api.md#settings-status-and-history). A push identifies the new revision. A Publish or Restart acceptance and each known terminal outcome identify the original request and target. A variable event contains the authored name and action. Receipt outcomes, enabled state, variables, and pack staging remain authoritative in PostgreSQL. Failed file appends use the [best-effort handling](../future/go-backend-roadmap.md#application-operations-log).

## Scope

### In scope

- Confined storage, append and read on the existing shared mount, one Manager REST route, and startup fixture wiring.
- Events for committed Stage, Publish, Restart, requests switches and variables. This includes confirmation recorded by recovery and failure of a request interrupted before dispatch.
- Signed REST, native PostgreSQL, filesystem failure, and restart evidence. Hand the reproducible audit witness to PR 2.2.12.

### Outside this ticket

- Application invocation logs, membership, promotion, quota trimming and deletion. These have their own governing workflows.
- A SQL outbox or startup backfill. The roadmap specifies best-effort history and independent authoritative receipts.

## Active Project Guardrails

The [design lens](../design-lens.md) has no active entries. Follow `AGENTS.md` and `platform/AGENTS.md`, including preserving caller data and using explicit access boundaries. Limit the operations event shape to the fields named in the REST contract.

## Impact and Risk Analysis

- Appending before transaction commit can advertise a reverted action. Appending merely because a request returned a terminal receipt can duplicate an old outcome. Use the successful commit and actual transition as the emission boundary. A crash between commit and append can omit an event under the best-effort contract.
- The recovery classifier changes pending rows in bulk. Capture the affected facts from the same SQL statement and close the result rows before committing. Pending, unconfirmed, and unknown outcomes after proven JVM exit have no terminal log event.
- Constrain paths to a validated application namespace and the mounted root. Treat absent history as empty only when the root opens successfully and the individual file is absent. An unavailable mount, nonregular file, or I/O error must surface through the existing JSON storage-error convention.
- Concurrent writes to the same application must produce whole lines. A process interruption can leave a torn tail. Preserve those bytes and retain readable records before and after it. The existing one-replica Recreate deployment lets this ticket serialize same-process appends with a small per-namespace lock. The invocation log has its own separate cross-node lock contract.
- The endpoint deliberately returns all entries. Limit a read to the file length observed when opened so concurrent appends cannot continuously extend the read. Keep the public envelope free of database, path, and write errors.

## Implementation Approach

Use one operations-log object per Full Cloud runtime. Inject it in the concrete SQL mutation paths so HTTP cancellation and retries do not control whether a committed action is recorded. The ready runtime and its reload copies share that object. The REST read reuses Manager authorization. Requests enable/disable can append where the HTTP caller consumes the committed change flag because that route is the only production caller of the helper.

Keep existing store and REST return contracts. A small typed event contains actor, UTC time, action, and only the optional fields for that action. The file layer accepts already-formed entries, never request bodies, ZIP content, values, ciphertext, SQL diagnostics, or Java diagnostics.

## Phase 1 — Confined store and signed Manager read

### Changes

- [x] Add `platform/internal/cloudbackend/operations_log.go` and a fixed log basename derived from `cloudidentity.ValidApplicationNamespace`, such as `<namespace>.operations.jsonl`. Open the trusted mount via `os.OpenRoot`. Use the regular-file and identity checks in `readStoredPack` as the reference. Handle a new file with exclusive creation and mode `0600`. Treat symlinks and other nonregular entries as storage errors.
- [x] Serialize appends per namespace inside that runtime. Encode one complete JSON record and terminating newline. Inspect the existing final byte under the same append lock. For an unterminated tail insert a newline before the new record without rewriting old bytes. Treat a short write, open, or close failure as an append failure. Warn with namespace, action, and file error. Keep the authorized mutation result independent.
- [x] Read complete newline-terminated records within the sampled file length. Follow the adjacent [invocation-log read convention](../future/go-backend-roadmap.md#application-invocation-log) for malformed complete records and incomplete tails. Skip malformed records and ignore the unterminated tail. Preserve valid records in order. Return a non-nil empty slice on absent history, without creating a file. Surface genuine read errors.
- [x] In `platform/internal/cloudconfig/config.go` place the deployed path beside `PackRoot`. In `platform/internal/cloudbackend/startup.go` add one log pointer to runtime and one `StartupDependencies` path override for disposable fixtures. Use the existing mounted path by default. Keep readiness independent of log availability. Scope every native `serveFixture` launch to a temporary logs directory by default, and supply one explicit shared test path when reopening a backend.
- [x] Add `platform/internal/cloudbackend/operations_log_rest.go` with a Manager-authorized read, JSON `entries` envelope via `writeJSON`, and normal JSON 503 on storage failure. Register GET in `backend.go` and add it to the JSON startup route list in `server.go`. Follow the existing reads for Deleting applications and use normal namespace anti-enumeration outcomes.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogRoutes|TestApplicationOperationsLogStore)$' -count=1 -v` checks route access and exact file behavior.

## Phase 2 — Emit entries for committed changes

### Changes

- [x] In `platform/internal/cloudbackend/staging.go`, add the log dependency to `postgresStagingStore` and track the new-revision branch in `accept`. After commit append `push` with the committed revision ID, actor, and database staging time. Keep the append before returning to validation. Identical-current and explicit validation paths generate no push.
- [x] In `platform/internal/cloudbackend/publication_store.go`, wire the shared log into `postgresPublicationStore`. In `admit`, obtain `accepted_at` from the INSERT, then append `accepted` with the original actor, time, operation, request ID and target after a commit or confirmed resolution of the original ID. The existing queue admission gate keeps this append ahead of dispatch. Warnings and already-published replies exit before event creation.
- [x] In `postgresPublicationStore.record`, use conditional UPDATE `RETURNING actor` or an equivalent transition check under the current transaction. Reuse the changed-row indicator to maintain the success pointer logic. Append an outcome only if this transaction changed that row to `succeeded` or `failed` and committed. For success, use the persisted confirmation time read in that transaction. For failure, capture the outcome time without adding a new schema field. Use the row's original actor for both live and recovery outcomes. Keep progress, no-op retries and durable exit closure outside terminal emission.
- [x] In `platform/internal/cloudbackend/publication_recovery_store.go`, turn `classifyInterrupted` into UPDATE with `RETURNING` for changed request facts. Collect failed receipt IDs, actors, operations, and target versions before commit. Append after successful commit in acceptance order for a batch. Ignore rows reclassified as unconfirmed. Recovery restore does not create a receipt event. Preserve classification behavior for active namespaces and the existing cutoff.
- [x] In `platform/internal/cloudbackend/application_settings_rest.go`, consume `setRequestsEnabled`'s effective-change result. Append `requests_enabled` or `requests_disabled` only for the committed change and retain 204 for both successful paths.
- [x] In `platform/internal/cloudbackend/variables.go`, determine existing-name presence in the PUT transaction after acquiring the owned application lock. Use that to choose `variable_set` or `variable_replace`. Determine removal using the DELETE result and append `variable_remove` only when a row was removed. Preserve 204 for an absent name, and record replacing an existing row even for identical plaintext as this operation follows the overwrite path. Use the submitted authored name and actor, with no old-value read or disclosure. Append only after commit.
- [x] In `startup.go`, pass the shared operations-log object to the Stage, publication, and variable stores. Convert affected positional test literals to named fields so test stores opt into a test log explicitly. Retain the existing constructor and behavior for other tests that use these stores directly.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRecoveryProcess)$' -count=1 -v` with the approved disposable PostgreSQL fixture. Verify the full event matrix, scoped filesystem failure, and both kinds of recovery outcomes.
- [x] `go -C platform test ./... -count=1` with the existing disposable PostgreSQL and pinned Java fixture. Run focused `-race` on the concurrent read, append, Stage and settings witnesses and check tracked and new-file whitespace.

### Optional developer checks

None required for this ticket. PR 2.2.12 owns the deployed audit witness and integrated walkthrough.

## Test Strategy

Use a signed no-Postgres route test for the startup envelope and missing route red. Use one filesystem test for whole-line, fallback and confinement behavior. Use the existing TLS and PostgreSQL fixture entry points to exercise real store transitions, and add log assertions to the existing late-confirmation and process-interruption witnesses. Reuse the file across two backends by handing both the same explicit temporary log path.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| One push for a newly committed revision under identical concurrent Stage, with invalid or unavailable advice and no extras for retry or rejection | Stage insert flag and append only after commit | Signed Stage requests, exact push IDs and append order, raw lines on disk |
| Pending and unconfirmed acceptance only, late success, unknown exit, and queued interruption | Publication commit/transition checks and returned classifier rows | Existing late TLS confirmation and native process interruption fixtures, matching IDs and terminal or absent outcome |
| Manager scope and paired outcomes, effective requests changes, and names-only variable actions | Scoped GET, shared log dependency and exact typed event projection | Signed native history for two owners, publication and Restart events, duplicate toggle and variable cases |
| Best-effort append failure and surviving history after pack removal | Bounded event shape, contextual warning and completely separate log mount path | Forced path failure with original successful and failed receipt responses, no receipt drift, scoped operator warning, removal and reread |

## Risks and Rollback/Recovery

PostgreSQL remains authoritative if an appending process stops or a mount fails. An operator can restore write access without changing receipt interpretation. A later successful append separates any incomplete tail. Failed read or append provides a diagnostic while preserving existing log bytes. No database schema or mount migration is needed.

## References

- [Operations log](../future/go-backend-roadmap.md#application-operations-log)
- [REST action and field definitions](../future/phase-2-rest-api.md#settings-status-and-history)
- [Phase 2](../phases/go-backend-phase-2-publication-lifecycle.md)
- [PR 2.2.9 recovery handoff](../implementation/PR-2.2.9-recover-intended-publications.md)
- [PR 2.2.10 settings handoff](../implementation/PR-2.2.10-inspect-publication-lifecycle.md#handoff)
- [Phase 2 closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)
