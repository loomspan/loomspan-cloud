# Reviewed publication and explicit revalidation implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.6-publish-reviewed-packs.md)
- [Research](../research/PR-2.2.6-publish-reviewed-packs.md)
- Clean implementation baseline `ce116d3d02de5eabc69b4688adcb42f6f397509c`. The research artifact is the only pre-existing workspace addition for this ticket.

A Manager can recheck any retained staged revision against current configuration, then confirm publication of that reviewed revision even when another revision is currently staged.

## Current State

`platform/internal/cloudbackend/staging.go` locks the application during digest comparison and selection, reads the old report for identical uploads, and shares automatic validation in `stagingOperations.claim`. The database already records `checked_at` beside `completed_report`. The attempt's save discards the timestamp and duplicate Stage returns the report alone. The backend has a names-only validation helper and has no explicit route.

`platform/internal/cloudbackend/publication_store.go` rejects every stale selection before checking an already-published selection. The store checks the regular retained file under the same application lock and commits a receipt before dispatch. `publication.go` already loads the exact accepted bytes, captures required values, uses separate 30s Validate and Publish calls, and rechecks placement after Validate and the dispatch marker. The retention simulation checks only pending and unconfirmed receipts. Pod watch and target selection already gate dispatch during watch interruption and terminating-pod overlap.

## Desired End State

`POST /validate` checks a named retained staged revision and returns just that attempt's feedback. Completed feedback includes the database-backed time and becomes the last saved advice for the revision. Unavailability leaves the last report and timestamp intact. Duplicate Stage keeps its revision, actor and time, and can reuse saved advice or share an active check. Changed current bytes create a new staged revision even where a prior physical ZIP is reusable.

`POST /publish` returns the warning and checks its confirmation against the latest current stage under lock. After confirmation, an already-published revision returns the existing 200 selection result. A retained new selected revision receives a durable receipt and fresh captured-value validation. The newer stage stays available. For removal decisions, current staged, current published origin, and outstanding operation references protect the digest together. [Reviewed Publish and Validate wire contract](../future/phase-2-rest-api.md#publication-and-packs) · [Pack retention](../future/go-backend-roadmap.md#pack-history)

## Scope

### In scope

- Full Cloud Manager routes, shared Go operations, saved feedback projection and confirmation through the existing admission path.
- One transaction-scoped digest protection query and fixture removal under the application lock.
- Signed REST, native Postgres and authenticated engine coverage of revision selection, failure persistence and placement.

### Later tickets

- PR 2.2.7 projects saved report and time in retained history and adds download. PR 2.2.8 owns Restart, including generation-aware confirmation. PR 2.2.9 excludes durably closed unconfirmed receipts from protection. Phase 4 owns production trimming. Phase 3 owns Cloud browser and MCP integrations. PR 2.2.12 exercises reviewed publication through deployed ingress.

## Active Project Guardrails

The design lens records no active guardrails. Repository guidance requires exact authored bytes and diagnostics, current authorization, and an in-place change to internal contracts.

## Impact and Risk Analysis

- The current stage may advance between warning and confirmation, and new settings may advance during an engine call. Validate and Publish must be scoped to the named revision. Verify the confirmation and retain the ZIP reference before leaving the transaction.
- Duplicate Stage and explicit validation can overlap. Explicit attempts need their own fresh check. Stage only starts an automatic check where it has no saved result and no active attempt. A failed attempt may never erase a valid or invalid completed result.
- Multiple revision IDs can point to the same physical file. Protection and deletion use namespace plus digest under the same row lock. SQL references and exact byte verification already cover admission and execution.
- Selection and authorization failures precede allocations, writes and engine calls. Report all authored missing paths only when Java feedback completes. Preserve known engine diagnostics verbatim, without exposing saved values on names-only paths.

## Implementation Approach

Reuse the existing store, per-revision validation coordinator, PostgreSQL rows, engine client and publication queue. Add a fresh explicit attempt that bypasses the saved report. Carry the commit time from PostgreSQL instead of measuring separately in Go. Use the existing phased wire contract to make warning confirmation part of the Publish selection, with the selection and the retained-file check inside the short lock. Evolve the shared signatures directly.

## Phase 1 — Expose a fresh validation attempt

### Changes

- [x] Register `POST /api/cloud/v1/applications/{applicationId}/validate` in `platform/internal/cloudbackend/backend.go` and the readiness dispatch in `server.go`. Add the handler in `staging_rest.go` or a neighboring validation route file. Use `authorizeManager`, reject Deleting before decoding one bounded `application/json` object with a nonblank `stagedRevisionId`, and return `stageResult`. Use existing auth outcomes and 400 for malformed input. Use 404 for a missing revision in that namespace or a missing ZIP, and 503 for database or retained-storage errors that cannot establish a selection. Completed or unavailable validation of an admitted revision returns 200.
- [x] Add a shared explicit validation operation to `stagingOperations` in `staging.go`. Give the PostgreSQL staging store a named selection scoped to the authorized application and revision. Reuse `lockOwnedApplication` to recheck ownership and Deleting and capture the saved settings at selection. Read and hash-verify the original ZIP with `packStore.read` outside that transaction. Use `publicationpack.Inspect` for bounded Cloud checks and ordered discovery, and map verified absence to the 404 outcome. Integrity or inspection failure of retained data yields a diagnostic failure without saving a replacement report or calling Java. Avoid staging writes, publication receipts and new durable protection. A short row lock is sufficient for the app/metadata decision. A removal before the read returns 404, and after a verified read the attempt has complete bytes.
- [x] Refactor the coordinator in `staging.go` to share the same fresh-worker body for explicit and automatic validation. Update the active entries per revision to account for overlapping attempts, for example by using an ordered slice of active attempts per key. An explicit call starts its own fresh attempt even if a saved report or an attempt exists. An identical Stage first returns a saved report if present. Without one it joins an already active attempt, otherwise it starts the single automatic attempt, retaining the automatic worker's cache reread for the SQL/claim race. Each worker removes only its own entry and keeps existing process-lifetime, caller-wait and shutdown bookkeeping. No queue behind other explicit attempts. PostgreSQL serializes successful report writes on the revision row and the last committed complete write wins. [Staging and validation](../future/go-backend-roadmap.md#staging-revisions-and-validation)
- [x] In `staging.go` and `validation.go`, carry `checked_at` on all completed advice. Extend the cache reread to select the saved timestamp and change the report write to `UPDATE ... RETURNING checked_at`. Use that value as `validation.completedAt`; keep it absent on unavailable advice along with report and missing paths. Keep stored report JSON and timestamps in their existing columns and leave `CompletedValidation` as the diagnostics payload. PR 2.2.7 will reuse the completed projection for packs. Return attempt-level unavailable advice on engine, name-read or report-save failure and preserve prior durable advice. Keep the Stage unavailable instruction. For explicit validation, identify the retained ZIP and allow the caller to retry. [Phase 2 Validate wire and history](../future/phase-2-rest-api.md#publication-and-packs)
- [x] Use `validateConfiguredNames` and `validatePack` after loading the retained ZIP. Send the authored bytes and effective settings even with missing names. Use only configured names for explicit and Stage work, preserve every occurrence when a completed result is available, and withhold partial responses. Use existing 32 MiB encoded discovery, 16 MiB report, 30s Validate and archive limits. Update `staging_fixture_test.go` and all store or result consumers for the changed signatures.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestValidateRoute|TestPostgresExplicitValidationIntegration|TestPostgresStagingIntegration|TestStagePlacement)$' -count=1` with a disposable PostgreSQL fixture proves readiness, signed auth, historical revision checks, names-only requests, deferral, timestamp and Stage regressions.

### Optional developer checks

None.

## Phase 2 — Confirm a reviewed selection and protect bytes by digest

### Changes

- [x] Define a named Publish selection input with the selected revision and optional warned-about revision in `publication_rest.go` or `publication_store.go`. Validate a supplied confirmation as a nonblank string. Keep existing media type, JSON boundary and size policy. Propagate the typed selection through `publicationOperations.publish` and `submit` in `publication.go`, `publicationStore.accept`, and the PostgreSQL store admission. Adapt tests and direct callers in place, including current-only fixtures. Preserve the independent Restart store transaction and keep selection confirmation exclusive to Publish.
- [x] In `selectPublicationPack` under `lockOwnedApplication`, return `no_staged_revision` first. Without confirmation, allow only the current staged selection. With confirmation, require the supplied warned-about ID to equal the current stage. Return the existing 409 `stale_selection` with selected and latest current IDs before allocation on mismatch, including outdated confirmations. After the warning is resolved, return 200 `already_published` if the selected revision is durably current even if a value was removed or Java is offline. Otherwise lookup the selected digest by namespace and revision. Map an absent selected row and missing ZIP after a matching confirmation to the existing 409 re-upload instruction, with no receipt. Keep true SQL and storage errors as 503. The confirmed historical selection can create a receipt but never changes the newer staging pointer. [Reviewed Publish example](../future/phase-2-rest-api.md#reviewed-publish-example)
- [x] Keep the existing metadata check inside admission, commit before full read, and maintain separate Validate and Publish exchanges and identity checks in `publication.go`. Confirm new Publish on 204 using the existing durable outcome transaction and independent routing refresh. Preserve 422 invalid/missing-variable, 503 validation/placement unavailable, exact engine rejection and lost-reply dispositions. Do not use advisory reports in this dispatch path. Enforce the existing hold, queue and receipt semantics.
- [x] Implement `packDigestProtected` in `pack_store.go` or the adjacent publication store with a transaction parameter and an explicit caller-held application row lock contract. Check namespace and digest against a current staged revision join, the origin Publish selected by `current_publication_request_id`, and any pending or unconfirmed operation receipt. Keep terminal failed and old succeeded receipts available for history without retaining their ZIP unless another reference protects it. Query failures fail closed by returning an error to the caller. Change the simulated removal in `publication_integration_test.go` to invoke this predicate under the existing lock. Use a superseded revision in the removal-first case. PR 2.2.9 will modify this single predicate for durable exit evidence while preserving the public unconfirmed receipt. [Protection and removal order](../future/go-backend-roadmap.md#pack-history) · [Recovery ticket](../tickets/PR-2.2.9-recover-intended-publications.md#requirements)

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestPublicationRequestIntegration|TestReviewedPublicationIntegration|TestPublishPlacement|TestPublishCapturedInputsIntegration|TestEngineDispatchPausesDuringWatchLoss|TestEngineDispatchEligibility|TestPodWatch.*)$' -count=1` with disposable PostgreSQL proves review-confirmation order, all protection sources, native placement and capture behavior.
- [x] `go -C platform test ./... -count=1` with disposable PostgreSQL and the locked Java wrapper, and `git diff --check`, pass.

### Optional developer checks

None. The signed ingress repeat belongs to the integrated PR 2.2.12 fixture.

## Test Strategy

Begin with the missing-route red test, then prove authorization and body handling cheaply. Use signed REST and independent native PostgreSQL schemas for historical revisions, report writes and real row locks. Use loopback mTLS peers to observe exact engine bytes, settings, outcomes and qualification gates. Reuse pinned real Java and opt-in deadline regressions for broader assurance.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Fresh and unavailable rechecks, settings edits, duplicate/superseded uploads | Shared fresh attempt, names-only lookup, exact persisted completion metadata | Signed explicit-validation integration, staging integration, real Java Stage |
| A/B/C warnings, stale confirmation, correct selected ZIP, removed history | Under-lock typed selection and retained-file check before allocation | Signed reviewed-Publish integration, exact byte capture and unchanged current staged ID |
| Both removal orders and shared digest protections | Three-source predicate under same application lock | Native SQL/temporary pack removal, pending, unconfirmed, staged and published cases |
| Warning before already published even with missing former input | Under-lock selection before durable current comparison | Signed Publish repeat, receipt and Java call counters unchanged |
| No dispatch under terminating overlap or broken watch, first Publish on Ready=False | Existing engine target gate and rechecks, new route uses those gates | Signed `TestPublishPlacement`, Pod watch and observer fixtures, Ready=False first-acceptance case |

## Risks and Rollback/Recovery

No schema change is required because the saved report and timestamp already exist. A missing retained ZIP prevents selection before publication acceptance. Save failures, interrupted validation and captured settings races leave prior advice intact. Accepted publication protection and uncertainty remain receipt-based. Roll back the implementation commit for this prerelease checkpoint if needed. Later recovery will extend the outstanding predicate without rewriting the success or failure history.

## References

- [Phase 2 boundary](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Stage, reviewed Publish and pack history](../future/go-backend-roadmap.md#upload-and-staged-validation)
- [Engine requests and exchange deadlines](../future/execution-engine-api.md#validate-and-publish-responses)
- [PR 2.2.3 names-only handoff](../implementation/PR-2.2.3-apply-application-variables.md#handoff)
- [PR 2.2.7 retained history](../tickets/PR-2.2.7-download-retained-packs.md) · [PR 2.2.8 Restart](../tickets/PR-2.2.8-restart-published-applications.md) · [PR 2.2.12 integrated closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)
