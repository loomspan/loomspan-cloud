# Publication identities and durable dispatch evidence implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.1-record-publication-operations.md)
- [Research](../research/PR-2.2.1-record-publication-operations.md)
- Each accepted operation has a durable receipt. The current publication resolves to its originating Publish, and Go records original engine identity before it can send engine Publish.

## Current State

`platform/internal/cloudbackend/migrations/00004_publication_requests.sql` permits Publish receipts and makes publication versions unique across all requests within a namespace. `publication_store.go` holds the application row while admitting an operation and reading and hashing its ZIP. `publication.go` makes a fresh Validate call, rechecks placement, and calls the engine. The result write is the first time the database learns the pod and JVM. `record` serializes terminal outcomes with admission and already prevents older successful acceptances from advancing current.

## Desired End State

- A new Publish receives a request ID and a distinct version. Restart admission receives a request ID and pins the current originating Publish's version, revision and digest. Two Restarts may pin the same version.
- Current points to the originating successful Publish by namespace and request ID. The publication version remains the value in receipts and current-publication reads. Restart confirmation preserves the originating actor and first confirmation.
- A pending receipt with no dispatch evidence can be distinguished from one that may have reached Java. A positive engine exchange requires persisted pod UID and JVM, with observed generation or explicit absence available for Restart.
- Lookup by ID, latest accepted operation and last confirmation are separate store queries. Success on an older receipt updates its outcome and confirmation time, including after a newer receipt fails.

## Scope

### In scope

The PostgreSQL migration, admission and outcome transactions, shared store support for Restart, pack metadata check, Publish client rename, and production pre-dispatch write belong here. The signed-owner Publish and by-ID handlers remain the public exercise paths.

### Later tickets

[PR 2.2.6](../tickets/PR-2.2.6-publish-reviewed-packs.md) owns reviewed-revision selection and full digest protection coverage. [PR 2.2.7](../tickets/PR-2.2.7-download-retained-packs.md) owns the retained-pack routes. [PR 2.2.8](../tickets/PR-2.2.8-restart-published-applications.md) owns the Restart route, capture of its pre-dispatch observation and confirmation. [PR 2.2.9](../tickets/PR-2.2.9-recover-intended-publications.md) owns startup reconciliation. [PR 2.2.10](../tickets/PR-2.2.10-inspect-publication-lifecycle.md) exposes latest operation and last confirmation through status. [PR 2.2.11](../tickets/PR-2.2.11-read-application-operations-log.md) adds the best-effort administrative file log.

## Active Project Guardrails

None recorded in the design lens. Keep the module's diagnostic fidelity. Engine rejection messages continue to preserve the original bytes.

## Impact and Risk Analysis

Version and request ID were interchangeable in some fixtures. Use distinct IDs so a join on the old pointer cannot pass accidentally. Serialize admission and terminal confirmation on the same namespace row. The dispatch marker is immutable once committed, and outcome writes preserve it even for a terminal send failure. Check placement for the same identity after the marker commits to avoid introducing a stale-target interval during the SQL write. The receipt exists before validation or placement, including when the engine is already offline.

The Phase 1 code could send engine Publish before associating the receipt with a JVM. A pending Phase 1 row without evidence therefore cannot prove that engine Publish was unsent. Under the developer's authorization for destructive pre-release changes with no active deployments, migration 5 removes only those ambiguous legacy pending rows. It preserves their staged revisions and ZIPs, all terminal or unconfirmed receipts, evidence-bearing pending receipts, and successful current pointers. After this one-time migration, the normal dispatch marker has uniform semantics. [Interruption and confirmation rules](../future/go-backend-roadmap.md#unconfirmed-publications)

## Implementation Approach

Retain one receipt table and the existing transaction boundaries. Restrict the version uniqueness index to originating Publish rows. Declare Restart dispatch evidence in the same table so the next ticket can use the observed generation or a distinct absence state. Admission of Restart reads the originating Publish under the same application row lock and shares the retained-file check and receipt insertion with Publish. The current pointer can be set from either operation, with the confirmation update resolving the originating row using namespace, version, revision and digest.

## Phase 1 — Migrate publication identity and share acceptance

### Changes

- [x] Add `platform/internal/cloudbackend/migrations/00005_publication_operation_identity.sql` under the existing Goose transaction. Add nullable `current_publication_request_id` and backfill it by joining the existing version pointer to the successful originating Publish in the same namespace. Then add its `(namespace, request_id)` foreign key. Drop the old pointer and version-wide unique constraint. Add the Publish-only unique `(namespace, target_version)` index and allow `publish` and `restart` operations. Remove evidence-less legacy pending receipts as described above.
- [x] In the same migration, add nullable `pre_restart_generation_id` and an explicit namespace-absence flag. Constrain generation IDs to nonempty values when present, evidence to a complete pod/JVM pair, and Restart evidence to exactly one of a generation or observed absence once marked for dispatch. Pending Restart with no dispatch marker has neither. Publish has no Restart-specific evidence. Preserve the existing confirmation, failure and revision/digest constraints.
- [x] In `platform/internal/cloudbackend/applications.go`, scan the new column into `Application.CurrentPublicationRequestID`. In `platform/internal/cloudbackend/publication_store.go`, make `currentConfirmedPublication` join by request ID and require a successful Publish. Return the same public version, revision and digest. Update direct SQL fixtures and assertions to distinguish the IDs. In `platform/internal/cloudbackend/database_integration_test.go`, update the migration inventory.
- [x] In `platform/internal/cloudbackend/pack_store.go`, add a metadata-only retained-file check using the existing confined namespace handles and `Lstat` of the digest's canonical filename. Require a regular file and preserve the missing-file sentinel. Continue `readStoredPack`'s full bounded read, file-identity check and digest verification for execution after the admission transaction. Correct the read comment to reflect that the accepted reference covers the dispatch read.
- [x] In `publication_store.go`, factor the existing authorized application lock, receipt insertion and uncertain-commit resolution so Publish and store-level Restart can share them. Keep Publish's current Phase 1 selection order. Restart selects the current originating Publish and returns the documented `not_yet_published` selection error before allocating an ID if there is none. Check the selected digest's retained regular file before allocation, persist the revision and digest in the receipt, and use the existing current settings capture. Keep the namespace admission gate around acceptance and enqueue in `publication.go`. [Restart prerequisite](../future/go-backend-roadmap.md#restarting-an-application) · [Reviewed publication retention](../future/go-backend-roadmap.md#pack-history)

### Automated verification

- [x] With the disposable PostgreSQL fixture configured, `go test ./internal/cloudbackend -run 'Test(PostgresMigrationIntegration|PublicationRequestIntegration|PostgresOwnerApplicationsIntegration|PostgresStagingIntegration|InvokePlacementIntegration)$' -count=1` passes, including migration 4 to 5 with distinct IDs and exact ZIP preservation.

## Phase 2 — Record dispatch evidence and query outcomes

### Changes

- [x] Rename the client method and types from `Install` to `Publish` in `platform/internal/applicationclient/publication.go` and update callers, tests and Go-generated engine-Publish diagnostics. Keep `POST /internal/v1/publish`, the existing deadline and classifications, and exact Java diagnostic handling. In the queue, keep `publicationOperations.publish` as the shared operation and use a distinct private name such as `dispatchPublish` for its engine exchange.
- [x] Add a bounded store method such as `recordDispatch` in `publication_store.go`. Update the accepted pending row by namespace and request ID, setting a new original pod and JVM only when no marker exists. Accept optional Restart generation evidence as part of the same write. Confirm exactly one row was updated. In `publication.go`, call this after fresh validation and placement, before the engine client call. If storage acknowledgment fails, do not contact Java. Report failure through the existing receipt path if the process remains alive. If placement changes while writing the marker, fail as unsent and preserve the marker. A process interruption after the write can leave a pending row with evidence even if Java received no bytes.
- [x] In `postgresPublicationStore.record`, leave dispatch columns alone. Update success and advance the application's pointer in one transaction under the existing row lock. Require saved original identity for success or unconfirmed progress. For advancement, compare the highest acceptance order across both operations, including queued and failed rows. Set current to the originating successful Publish for the target and keep its first confirmation immutable. Retain byte-exact handling of terminal Java errors and the independent row-level unconfirmed update.
- [x] Add `latestReceipt` by descending `acceptance_order` and `lastConfirmation` by descending `confirmed_at` with acceptance order as deterministic tie-break. Keep namespace scoping and share receipt scanning with the by-ID reader, preserving its user-visible statuses. Provide operation and timestamp in the store-level last-confirmation result.
- [x] Extend PostgreSQL and local TLS fixtures in `publication_integration_test.go` for stable Restart identities, dispatch ordering, concurrent retention checks and independent persistence of latest receipt, last confirmation and current. Update `publication_test.go`'s test store interface and `publication_deadline_test.go`'s current-pointer query. Add objective verification and any downstream handoff to `ai/thoughts/implementation/PR-2.2.1-record-publication-operations.md`.

### Automated verification

- [x] With the disposable fixture configured, `go test ./internal/applicationclient ./internal/cloudbackend -count=1` passes. Run `go test ./...` from `platform/` for the broad safe Go suite.
- [x] `git diff --check` at the repository root passes.

### Optional developer checks

The multi-process boundary test uses a disposable local PostgreSQL fixture and requires no live infrastructure. PR 2.2.9 and the phase closeout own deployed reconciliation after process interruption.

## Test Strategy

Use real Goose and PostgreSQL for upgraded pointers, partial uniqueness, row locking, terminal ordering and process interruption. Reuse signed-owner REST and loopback HTTPS engine fixtures to verify the write is present on receipt of the engine request and to prove no engine call on marker failure. Use distinct request/version values in all seed paths that influence current-publication assertions. [Testing plan](PR-2.2.1-record-publication-operations-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Publish through admission, failure, confirmation and lookup, with a newer queued request fencing older success | `accept`, `record`, `readReceipt`, `latestReceipt`, `lastConfirmation` | Signed-owner REST subtest and terminal ordering with pending B |
| Two Restart receipts, original provenance and Phase 1 upgrade | Migration 5, store-level Restart acceptance, originating request join | Restore migrated P from its exact bytes and read two distinct same-version Restart receipts with later confirmation |
| Interruption around marker and retention race | `recordDispatch`, dispatch ordering, locked metadata check and persisted receipt digest | Reopened SQL store after interrupted Go worker on each side, fake engine verifies pre-send evidence, and both simulated removal orderings |
| A confirms after B fails while P stays current | Confirmation transaction, latest acceptance and last-confirmation reads | Close and reopen the store and assert current P, latest failed B and separately confirmed A |

## Risks and Rollback/Recovery

Goose rolls back a failed migration transaction. The changed pointer and receipt schema travel with the new executable, so startup must migrate before serving it. Current is reconstructed from the migrating successful Publish in the same namespace. Publication attempts that may have been sent remain uncertain until observed according to the recovery ticket. Do not retry engine Publish based on a failed marker acknowledgment or an ambiguous engine reply.

## References

- [Phase 2 lifecycle handoff](../phases/go-backend-phase-2-publication-lifecycle.md#handoff)
- [Publication and packs REST contract](../future/phase-2-rest-api.md#publication-and-packs)
- [Engine request and response contract](../future/execution-engine-api.md#internal-api-requests)
