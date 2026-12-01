# Publication Attempts Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.3.12-simplify-publication-attempts.md`
- Research `ai/thoughts/research/PR-2.3.12-simplify-publication-attempts.md`
- The developer selected the Full 5-Step Pipeline after Step 0. The seven pre-existing contract and phase edits establish the governing behavior. Preserve those edits.

## Current State

`RuntimeState.Publish` and `Restart` enforce Manager permission and lifecycle for REST and MCP. `postgresPublicationStore.admit` locks the application row and stores the accepted ZIP, target version and receipt. `publicationOperations.submitAndAwait` then queues the receipt and runs it under the backend context. `publicationOperations.hold` keeps ambiguous attempts open and `publicationRecovery` may revise them from later observations. `startupLoop.waitForPublicationCutoff` reads a high-water mark, and recovery classifies old rows after runtime readiness. The browser displays the latest receipt from the status read.

## Desired End State

An Active application's sole Manager attempt occupies its slot until its outcome commits. A concurrent authorized Publish or Restart returns `publication_in_progress` and the incumbent's ID without further work. Accepted requests finish synchronously with a durable success, known failure or terminal `outcome_unknown`. Caller cancellation leaves admitted work owned by Go. Existing reviewed selections, staging, validation, prerequisites, variable handling and successful Restart evidence continue to apply. Startup finalizes interrupted receipts before serving new attempts. Automatic restore serializes its engine write with the Manager slot and uses the durable current publication.

## Scope

### In scope

- Shared admission, lifecycle, process-owned execution and receipt persistence for both operations.
- Live and startup outcomes, pack protection, restore coordination, operation logs, REST/MCP results and reads, existing browser status, and current fixture expectations.

### Out of scope

- Browser Publish and Restart controls, scheduled for the administration UI milestone under the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [Phase 3 delivery](../phases/go-backend-phase-3-access-and-companions.md).
- Owner Delete, empty-pack drain orchestration and production pack trimming, owned by [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md). Exercise the existing locked lifecycle and protection seams and preserve engine exit evidence used by the drain contract.

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. `platform/AGENTS.md` permits the pre-release receipt contract change and requires a single contract across Go and TypeScript. Preserve original rejection diagnostics and established permission boundaries.

## Impact and Risk Analysis

- Admission must establish Manager access and lifecycle before exposing IDs. Key all reservations by namespace. The durable busy lookup must occur under the same application row lock used for admission and before candidate selection, retention checks and version allocation. An authorized busy call can take a read-only fast path after authorization and before transport input decoding, with the authoritative locked predicate still required to close races. Keep bounded SQL contexts and hold no database transaction through Java work or HTTP body I/O.
- A failed or ambiguous DB Commit is distinct from a lost Java reply. Keep the existing admission-commit check and retry durable outcome persistence under the backend context with the exact same outcome, including a stable confirmation timestamp. A committed terminal result must be idempotent and immutable. A transient DB outage must not release a row that is still pending or cause a second Java write.
- The deployment currently has one Go replica. The Postgres row serializes acceptance and preserves crash evidence. The namespace-local restore claim coordinates active writes in that Go process. Engine work delayed beyond a lost reply can still overlap a later attempt, as specified by the [ordering limitation](../future/go-backend-roadmap.md#publication-attempts).

## Implementation Approach

Use the durable pending receipt as the authoritative Manager slot and attempt-specific management and ZIP hold. Adopt a single process-owned synchronous execution path after acceptance. Retain a namespace-local signal only for an already claimed automatic restore. A Manager may hold the single admitted slot while waiting for that existing restore to finish. A restore has no Manager receipt to expose and neither consumes a Manager receipt nor admits a Manager successor. If a Manager holds the slot when restore tries to claim, the restore defers. Maintain the same short application-row-lock ordering for restore claim and admission and recheck selected intent and engine session before sending. This reuses the existing restore priority when it has already started and avoids introducing a new Manager-visible restore conflict code.

## Phase 1: Establish a Durable Manager Slot and Terminal Outcomes

### Changes

- [x] `platform/internal/cloudbackend/publication_store.go` — after `lockApplication` in `admit`, read the pending request ID in that namespace. Return `publicationSelection` with `Code`, `RequestID` and `Message` when busy. The shared `RuntimeState.Publish` and `Restart` in `application_operations.go` keep authorization and lifecycle ahead of any busy result. Continue selection and acceptance unchanged when idle. Keep acceptance order for latest reads and keep `resolveAdmission` for ambiguous commits.
- [x] `platform/internal/cloudbackend/migrations/00012_publication_attempts.sql` — replace legacy receipt constraints through a forward Goose migration. Convert existing `unconfirmed` rows to terminal `outcome_unknown` with a durable diagnostic describing possible application, preserving their IDs, target versions, current pointers and successful receipts. Permit diagnostics for failed and unknown, failure HTTP codes for failed, and confirmation evidence only for success. Derive unknown POST 502 from status. Remove exit-specific receipt state once callers are updated. Do not collapse multiple pending rows inherited from the prior queue before startup can classify each by its dispatch marker. Keep earlier migrations and the persisted marker needed to distinguish unsent from possible dispatch.
- [x] `platform/internal/cloudbackend/publication_store.go` — use only pending rows for the shared outstanding predicate and `packDigestProtected`. Transition only pending receipts in `record`. Commit Publish success with advancing the current original-Publish pointer in the same transaction. A successful Restart retains the origin pointer and records its own confirmation. Replace newer-row suppression with the single-slot invariant. Record unknown as an `outcome` event. GET/latest/status should read the durable diagnostic and preserve the existing last-confirmation query semantics.
- [x] `platform/internal/cloudbackend/publication.go` — replace queue admission, eligible/confirmation channels, successor waits, and detached confirmation workers with the synchronous attempt pipeline. Use caller context before acceptance and backend context from acceptance through terminal recording. Keep shutdown tracking until admitted work stops and let startup classify any pending receipt interrupted by backend shutdown. Dispatch uses the existing ZIP, variable, validation, placement and marker sequence. Preserve known rejections and provably unsent failures and emit terminal unknown immediately on `PublishAmbiguous`. Keep Publish's independent placement refresh free of receipt writes.
- [x] `platform/internal/cloudbackend/publication.go` — for acknowledged Restart, make fresh observations only under a hard confirmation context bounded to 30 seconds from acknowledgment. Preserve same-JVM, namespace, version and changed-generation or previously-absent predicates. Bound each observation by the same deadline and reject evidence arriving after it. Successful evidence sets confirmation time. Missing evidence records an explanatory terminal unknown. Keep Restart's pre-dispatch snapshot and first-publication prerequisite.

### Automated verification

- [x] From `platform`, `go test ./internal/cloudbackend ./internal/applicationclient -run 'Publication|Restart|Reviewed' -count=1` using the disposable Postgres fixture, with updated tests demonstrating immediate busy, no successor work, stable terminal results and unchanged known outcomes.

## Phase 2: Close Interrupted Receipts and Serialize Restore

### Changes

- [x] `platform/internal/cloudbackend/startup.go`, `publication_recovery_store.go` — replace the startup cutoff read and `ensureStartup` with bounded, retryable startup classification before `current.Store`. Classify each pending row by dispatch marker, including legacy multiple pending rows and any rows in a seeded Deleting application. Record `Interrupted before dispatch` and failure 503 for unmarked work, or terminal unknown with a possible-application diagnostic for marked work. Record outcome events for committed changes. Update startup dependency fixtures and migration inventory tests.
- [x] `platform/internal/cloudbackend/publication_recovery.go`, `publication_recovery_store.go` — limit recovery to current-publication restore. Remove historical receipt scans, comparisons, exit-driven receipt updates and retries of Manager engine work. Keep Active namespaces with a durable current origin or a live pending attempt in the restore plan. A pending first Publish can durably succeed after the replacement engine connects, so defer the restore decision until that receipt closes. Recheck lifecycle, durable current identity, acceptance ordering and pending state under the app lock when claiming a write. If restore has already claimed a write, release its namespace signal on every path and let the admitted Manager continue with fresh placement checks. Retain restore's existing per-session attempt bound, settings, variable reads and observation-driven restore diagnostics.
- [x] `platform/internal/cloudbackend/engine_observation.go` — preserve authenticated instance/container termination safeguards independently of historical receipt confirmation. Preserve seeded Deleting exclusions and lock semantics for later Delete admission.

### Automated verification

- [x] From `platform` with the disposable fixture, `go test ./internal/cloudbackend -run 'PostgresMigration|PublicationDispatch|PublicationRecovery|ApplicationOperationsLog' -count=1` proves both startup cut points, readonly observations, fresh restore of durable current, restore/Manager mutual exclusion and operation-log outcomes.

## Phase 3: Align REST, MCP, Browser and Acceptance Fixtures

### Changes

- [x] `platform/internal/cloudbackend/publication_rest.go`, `mcp_pack_tools.go`, `mcp_application_tools.go`, `application_status.go` — use the shared `publicationSelection` for REST 409 and structured MCP busy error data. Return the unknown receipt and diagnostic through REST 502 and the analogous structured MCP operation error. Reads return unknown as ordinary receipt data, and permission and status provenance remain shared. Update integration tests in `mcp_pack_tools_integration_test.go`, `application_status_integration_test.go` and `publication_rest_test.go`.
- [x] `platform/web/src/cloud/applicationApi.ts`, `platform/web/src/cloud/ApplicationManagementPage.tsx` — model the current receipt states and show a readable `Outcome unknown` in the existing Latest operation section with ID, target version and diagnostic. Exercise it in `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` and align the existing `platform/web/e2e/cloud-applications.spec.ts` fixture as appropriate.
- [x] `platform/deploy/k3s/phase1-acceptance/verify.py` — update superseded recovery cases to assert immediate busy and terminal unknown, preservation through later observations and restoration from durable current. Preserve disposal and isolated fixture boundaries. Update affected Go fixtures that currently require queueing or late successful history, including the pinned real Java recovery fixture. Preserve complementary lifecycle and pack-history regressions.

### Automated verification

- [x] From `platform`, `go test ./...` with the local Postgres fixture and relevant verified pinned Java artifact. From `platform/web`, `npm.cmd run typecheck` and `npm.cmd test` verify wire-shape consumption and the latest outcome. Use the detailed testing plan for focused and race commands and safe acceptance-script verification.

### Optional developer checks

- [ ] Run the isolated Kubernetes recovery acceptance scenario only when an explicitly authorized disposable configured cluster is available. The ticket cases are also covered by local Go, pinned Java and browser fixtures.

## Test Strategy

Use controllable engine and persistence barriers to separate acceptance, dispatch, reply loss, observation and durable completion. Use actual loopback Postgres for receipt lifecycle and actual engine-call counts through fixture HTTP boundaries. Use a shortened synthetic confirmation budget or test context for deterministic acknowledged-Restart deadline proof and keep the production 30-second constant. Use the pinned Java artifact to cross-check the adapter protocol. Update obsolete tests and remove fixtures used only for the previous queue semantics.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| One authorized slot, prompt conflict, no second work, independent namespace and disconnect ownership | Shared permission and atomic pending lookup, process-owned caller path | Cross-interface and process-context cases hold a first attempt until parent gates release, inspect DB/engine and test denial |
| Reviewed flow, known failure, atomic Publish, same-version Restart | Existing input and dispatch logic, pending-to-terminal transaction, bounded matcher | Reviewed, staging, variable, transaction, rejection and generation regressions |
| Lost reply and missed Restart proof end unknown, reads distinguish them, fresh work proceeds | Terminal store transition, no historical observers, REST/MCP DTOs and browser label | Ambiguous versus unsent or rejected, deadline with stale snapshot, read parity, stable older receipt and UI render |
| Crash closure, durable A restore, no ZIP/Delete hold | Startup update by marker, restore current origin, pending-only protection and admission guard | Real child process interruption, replacement JVM with A/B divergence, protected and eligible file cases and seeded Deleting denial |

## Risks and Rollback/Recovery

This migration intentionally removes legacy receipt semantics. Use a forward correction if needed and preserve Postgres and retained pack data. The old binary cannot interpret the upgraded receipt contract. During database failure keep startup unready or an accepted write pending until persistence can complete. An interrupted pending receipt is classified at next startup without resending it. Restore can correct durable intent after engine replacement even when the previous engine installed an ambiguous candidate.

## References

- [Ticket](../tickets/PR-2.3.12-simplify-publication-attempts.md) and [research](../research/PR-2.3.12-simplify-publication-attempts.md)
- [Receipt rules](../future/go-backend-roadmap.md#publication-attempts), [Restart evidence](../future/go-backend-roadmap.md#restarting-an-application), [restore](../future/go-backend-roadmap.md#observe-live-engines), [pack retention](../future/go-backend-roadmap.md#pack-history) and [Delete lifecycle](../future/go-backend-roadmap.md#application-permissions)
- [Phase 1 REST](../future/phase-1-rest-api.md#publish-and-request-lookup), [Phase 2 REST](../future/phase-2-rest-api.md), [Phase 3 MCP](../future/phase-3-api.md#packs-publication-and-settings) and [engine integration contract](../future/execution-engine-api.md#integration-contracts)
