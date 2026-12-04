# Owner deletion admission implementation plan

## Overview

- Ticket — [PR 2.4.11](../tickets/PR-2.4.11-admit-owner-deletion.md)
- Research — [Owner deletion admission research](../research/PR-2.4.11-admit-owner-deletion.md)
- Outcome — One shared Owner operation enters durable `Deleting` when the application is idle for management changes. An admitted write wins immediately against Delete. Once Delete commits, new writes and skill calls stop at admission, and ordinary restore cannot dispatch.

## Current State

- `applications.go` resolves current verified-user access and reads lifecycle. The existing row and unique owner/slug constraint already reserve the name. The existing Create operation reports a `Deleting` conflict on the reserved slug. Drafts have an ordinary Active row without a publication pointer.
- `application_operations.go` checks a lifecycle snapshot before operation input. Storage locks cover individual transactions, so a request can be reading its ZIP, preparing destination promotion, or waiting for detached validation while there is no lock to check. `staging.go` owns the validation worker through its final report write and can outlive a canceled request.
- `publication_store.go` owns the pending slot from durable acceptance until the terminal receipt commit. `publication_recovery.go` filters to Active, then makes a final locked selection and installs an in-process reservation for the outgoing authenticated restore. Restore has no Manager receipt.
- `invocation.go` already uses a post-access lifecycle check before reading invocation input or dispatching. `saved_uploads.go` checks application access and state before normal save checks, with quota admission and rename in the shared store. Full Cloud single-upload removal currently has no lifecycle check.
- The supported backend installation is one Go replica with `Recreate`, and production ingress/restore share its runtime. The checkout starts from `4459b4e`; preserve the unrelated untracked `platform/web/debug.log` without reading it. [Backend deployment](../../../platform/deploy/k3s/manifests/backend.yaml)

## Desired End State

The shared Delete operation takes a verified signed user and namespace. Missing and inaccessible return the same 404 class, a recognized nonowner returns 403, and failed access verification returns retryable 503. Apply those results before exposing lifecycle or work occupancy. An authorized owner who reaches an already deleting application gets the existing `Deleting` conflict. An admitted management write causes a retry-later 409 class without stopping that write or exposing its identity. On success the operation returns the same creation as `Deleting` only after Postgres confirms the transition.

Stage, Validate, destination Promote, publication, settings, variable, access, integration-key management, and single saved-upload removal all enter through the same lifecycle coordination. Stage and Publish surface the existing REST/MCP lifecycle errors before operation-specific input, work or warnings. Other writes receive the same lifecycle refusal after authorization. Invoke and save/overwrite keep their existing initial access and lifecycle snapshots and remain outside management occupancy. Invocations already admitted may complete; later REST and MCP Invoke get `Deleting` even if the old authenticated engine session still observes the namespace. Ordinary restore must win the same boundary before exchanging with the engine. Terminal publication receipts release Delete occupancy, including failure and unknown outcome.

The stored lifecycle applies to the browser through its existing REST-backed operations. PR 2.4.14 delivers the explicit Delete operation and the positive status representation through all three interfaces. The governing V1 contract places Invoke in REST and MCP and browser invocation in V2. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Scope

### In scope

- Owner authorization, process coordination, durable lifecycle transition, pending receipt exclusion, and shared lifecycle ordering.
- Management writers, ordinary restore admission, and signed invocation/manual-save regression proof. A namespace is the public identifier. Use the private history UUID to guard the internal transition/continuation for the authorized creation.
- A durable restart check including reuse refusal. Apply the same policy to published applications and drafts.

### Out of scope

- Empty-pack publication, drain/termination evidence consumption for cleanup, cleanup order, history drain and deletion, and final row removal. The producer and observation proof belongs to PR 2.4.12, and execution and cleanup to PR 2.4.13.
- Public Delete and positive owner Deleting status, including browser confirmation, belong to PR 2.4.14. Installation checks and cross-ticket evidence belong to PR 2.4.15.

## Active Project Guardrails

The design lens has no active entries. Apply the root and platform instructions, including shared interface semantics, explicit fidelity and access boundaries, and in-place pre-release changes without compatibility shims. The existing state and schema are sufficient.

## Impact and Risk Analysis

- A write can be admitted before a SQL transaction exists or after it ends. The coordinator must represent operation lifetime without holding row locks around clients, filesystem input, or Java. Detached work owns its own lifetime.
- A durable Manager receipt is the authoritative hold after acceptance. Holding the synchronous handler until response after the terminal commit would extend the contract, including when best-effort history is delayed. Conversely, releasing before acceptance is durably known opens a gap.
- Restore's final claim is distinct from discovery/selection. A stale selection must lose to Delete, and an exchange with a live claim must keep the namespace busy until it can no longer publish skills.
- Future cleanup and retention depend on distinguishing creations even though an owner uses only the namespace. Preserve the current retention checks and lock discipline. No user-provided generation, timestamp, or confirmation token is needed.

## Implementation Approach

Keep one process registry on the shared `ApplicationOperations`, created once for the runtime, and share it with ordinary recovery. Key by namespace. The registry uses a short per-namespace gate to order only admission decisions and track concurrent writes, not to serialize writes against each other. Its map lock only obtains/releases a keyed entry; no database, file, network, or deferred input work uses the map lock. Account for waiters and active holds when removing idle entries so two gates cannot coexist for the same namespace. The production arrangement relies on the supported one-replica, nonoverlapping Go lifetime. Plain PostgreSQL row locks alone cannot observe pretransaction input or detached validation, and a long transaction spanning those lifetimes would tie up a session and delay Delete.

For a user management write, first authorize with `RequireApplication` and reject an already deleting snapshot. Before granting a hold, use the per-namespace gate to read the current lifecycle/creation again with a bounded Postgres read. This closes the race with Delete between authorization and registration. Keep the permission decision at request admission, consistent with the roadmap's current-access rule, and recheck the original creation internally. Release the hold after the last relevant side effect. Never hold the per-key gate through the body, engine exchange, or ordinary write transaction. Return domain access/database failures through established mappers.

For Delete, authorize Owner first. An established writer hold is enough to return the busy domain error without waiting for another admission to finish its database read. With no observed hold, enter the same per-namespace gate and recheck occupancy before transitioning. Perform a cheap pending-receipt read before attempting the transition row lock, so a durable pending attempt responds immediately even if its outcome transaction is concurrently acquiring or holding the row. In a bounded transaction lock the original row, require Active and the original history UUID/owner, and recheck the existing pending receipt predicate before updating only `lifecycle_state`. Reuse the `NOWAIT` row lock so internal row contention cannot queue Delete. A row lock conflict with no known management hold is a retryable storage result. Commit before releasing the transition gate or returning success. On an ambiguous commit, resolve from the original row using a bounded context independent of the request. Acknowledge only if the same creation is observed as Deleting. Wrap an unresolved transition as retryable failure. Keep the existing Deleting conflict distinct from the new busy retry-later result.

A durable receipt, rather than the request lifetime, owns publication occupancy once accepted. Make explicit the handoff after the acceptance result (including existing commit ambiguity resolution) and release the pre-receipt hold before entering the exchange/outcome wait. A failure before acceptance releases the local hold, and any actually committed pending receipt remains visible to Delete. The existing terminal update suffices to release the receipt hold at commit. Preserve operation log appends by creation and leave their integration with cleanup to PR 2.4.13.

The final restore claim waits for PostgreSQL's application row lock before entering the namespace gate. This keeps its existing recheck of a concurrently confirmed publication and lets Delete inspect admitted work while restore is waiting. Delete uses `NOWAIT` for its own row lock, so opposing lock acquisition orders cannot wait on each other. Restore enters the gate before recording an outgoing exchange or reporting a matching or failed preparation.

## Phase 1 — Shared admission and durable transition

### Changes

- [x] `platform/internal/cloudbackend/application_deletion.go` — Add the namespace gate and reference-counted concurrent writer holds, plus `RuntimeState.DeleteApplication` as the shared operation. Return the committed internal `Application` snapshot including its private history UUID for the background handoff. Introduce distinct busy and retryable storage errors suitable for the established REST/MCP conflict conventions in PR 2.4.14. Busy error text directs the owner to retry later without publication identifiers. Do not attach deletion startup work.
- [x] `platform/internal/cloudbackend/applications.go`, `application_operations.go`, `startup.go` in the same package — Share the coordinator through `ApplicationOperations`. Keep an authorization/lifecycle snapshot helper for manual SaveUpload. Make ordinary `admitWrite` return the authorized snapshot and a release handle. Reuse `findApplication` and `lockApplicationRow` for rechecks, with the bounded contexts and error handling above. Reuse `outstandingPublication` for a pending existence check without selecting caller-visible receipt data.
- [x] `platform/internal/cloudbackend/application_deletion_integration_test.go` — Prove real owner-only admission with a signed caller and PostgreSQL, commit before return, simultaneous owner requests, busy/retry behavior, draft handling, and independent namespace progress.

### Automated verification

- [x] From `platform`, with the disposable database configured, run `go test -count=1 ./internal/cloudbackend -run '^TestApplicationDeletionAdmission'`. Tests must observe the row through a separate database connection and run all cases.

### Optional developer checks

None.

## Phase 2 — Management writer, validation and restore lifetimes

### Changes

- [x] `platform/internal/cloudbackend/application_operations.go`, `staging.go` — Stage/Promote/Validate hold from before their deferred input until their synchronous effects complete. Give each newly launched validation worker its own counted continuation before handing work to backend context. Release when report persistence or worker failure finishes. A caller cancellation releases only its own hold. Reused active attempts already hold occupancy and cached results start no worker. Preserve concurrent validations and existing coalescing. Promotion holds only the destination during reauthorization, source lookup, read and rewrite; source pack access remains an authorized read.
- [x] `platform/internal/cloudbackend/application_operations.go`, `publication.go`, `publication_store.go` — Hold Publish/Restart before their pending precheck and deferred input, release/handoff after acceptance as described above, and retain the current steady-state engine, receipt, retry and history behavior. On Deleting, stop before selection and receipt allocation. Restart still requires the current confirmed ZIP/version. [Restart prerequisite](../future/go-backend-roadmap.md#restarting-an-application)
- [x] `platform/internal/cloudbackend/application_settings.go`, `execution_views.go`, `application_memberships.go`, `application_skill_roles.go`, `application_integrations.go`, and variable/settings operations in `application_operations.go` — Wrap each mutation before its input callback. Keep the hold through the transaction and synchronous effective-change history. Pass the admitted application instead of only the namespace to the trace-policy, mission-timeout, and execution-view writers so they use `lockAdmittedApplication` like the other writers.
- [x] `platform/internal/cloudbackend/saved_uploads.go` — Give `DeleteSavedUpload` the ordinary Manager write hold across scoped file removal. Its REST/MCP and browser-backed access continue through the same operation. Save and overwrite take only their existing initial authorization and lifecycle snapshot, with their existing quota callback and rename. Leave the save-time commit path without a hold or final creation gate. [Uploaded-trace permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Save-time rules](../future/roadmap.md#opening-a-trace-file)
- [x] `platform/internal/cloudbackend/publication_recovery.go`, `publication_recovery_store.go`, `startup.go` — Use the same coordinator at the final ordinary restore claim. Check original creation/Active, current publication order, pending Manager slot and connected JVM session as today. Count the claimed outgoing exchange until it and its restore bookkeeping finish. Keep the Manager-receipt wait on the existing restore completion channel. Only evaluate matching/failed-preparation read diagnostics while the final Active recheck succeeds. Stale plans can prepare read-only data, but cannot install a reservation or exchange after Delete. Classify interrupted ordinary Manager receipts only for Active rows before readiness. Update the synthetic migration case in `publication_integration_test.go` to classify an Active receipt, since admission prevents actual pending-plus-Deleting state.

### Automated verification

- [x] From `platform`, with PostgreSQL configured, run `go test -count=1 ./internal/cloudbackend -run 'Test(ApplicationDeletion|.*Publication|.*Stage|.*Promotion|.*SavedUpload|.*Settings|.*Membership|.*IntegrationKey)'`. Verify no selected required SQL cases skip, and both conflict orderings complete with barriers still held.

### Optional developer checks

None.

## Phase 3 — Serving exceptions, durability and handoffs

### Changes

- [x] `platform/internal/cloudbackend/invocation.go`, `invocation_rest.go`, `mcp_invocation_tools.go` — Verify the existing Caller/integration authorization and Deleting-before-body boundary across both Invoke interfaces. No management hold during skill execution or trace IO. Valid integration-key usage timestamps belong to existing credential accounting, distinct from Owner issue/revoke. Documentation is an authorized catalog read and does not dispatch a skill; its existing separate contract still applies. [Application API keys](../future/go-backend-roadmap.md#application-api-keys) · [Invocation documentation](../future/go-backend-roadmap.md#invocation-documentation)
- [x] `platform/internal/cloudbackend/invocation_java_integration_test.go`, `staging_java_integration_test.go` and test-only `platform/internal/cloudbackend/testdata/deletion/FinalTraceWriteGate.java` — Attach to the disposable pinned JVM using a JDK debugger gate as specified in the testing plan. Verify a real final record write is pending at the time of acknowledgement, old skills remain observed, and subsequent signed REST/MCP never reach Java.
- [x] `platform/internal/cloudbackend/saved_uploads_integration_test.go`, `application_deletion_integration_test.go` — Gate confirmed save and overwrite after quota/duplicate checks but before the shared rename, prove Delete returns while each is held, and verify Deleting persists across a fresh backend start. Directly verify existing files and the reserved owner/slug row; verify Create conflict through signed REST and HTTP MCP.
- [x] Carry the committed application identity and namespace gate design to PR 2.4.13 for response-independent cleanup and creation-scoped retention/history synchronization. The admissions test need not publish an empty generation. Carry the shared Delete domain and durable lifecycle read through PR 2.4.14 to all public paths. PR 2.4.12 independently verifies the actual Framework drain producer with its before-registration/multiple-generation/other-namespace witnesses, then PR 2.4.13 applies that evidence to cleanup. [Drain producer handoff](../tickets/PR-2.4.12-verify-namespace-drain.md) · [Cleanup handoff](../tickets/PR-2.4.13-finish-application-deletion.md) · [Public delivery](../tickets/PR-2.4.14-delete-applications-through-cloud.md)

### Automated verification

- [x] From `platform`, run the configured `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|InvokeRealJavaIntegration|PublicationRecovery|PostgresSavedUpload)'` with PostgreSQL and the verified Java artifact, then `go test ./...` and `go run ./internal/buildtool verify`. Run scoped race verification as detailed in the testing plan.

### Optional developer checks

Installed encrypted-volume and live companion verification remain with [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Test Strategy

Use real Postgres and the signed local HTTP fixtures for access and lifecycle behavior, a channel-gated local engine for controlled publication/restore interleavings, and the exact packaged pinned Java engine for the final trace writer witness. Use the shared save path and real storage for the final rename race. Prove immediate results by waiting for Delete to finish before releasing the competing operation, with deadlines only as failure bounds. Reuse distinct namespaces/subtests and compare persisted versions, rows, filesystem bytes, and engine counts to establish absence of effects.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Upload-first returns busy immediately, reverse blocks writes, Publish, new skill calls and restore, terminal receipts release | Namespace admission/transition, worker continuation and receipt handoff, restore final claim and Active recheck | Backpressured REST ZIP, detached validation, write-before-input table, stale/active restore, receipt assertions for pending and all terminal outcomes, signed REST/MCP Invoke |
| Final trace write pending, durable acceptance, dual refusal with old skills loaded, denied/unverifiable access | Shared Owner entry and existing Invoke boundary | Signed access matrix and failed access lookup, real pinned writer suspended on the completion record during committed acceptance, engine and history dispatch counts |
| Save or overwrite after checks allows Delete, restarted Go reserves slug | Save-time snapshot and durable row transition | Confirmed new and overwrite operations paused after quota, separate read of commit, fresh backend and repeated Create via REST/MCP |

## Implementation evidence and handoff

- The PostgreSQL fixtures verify an admitted ZIP finishes after the owner receives the busy conflict. They also exercise current Owner access, stale authorization, detached validation, terminal receipt handoff, and recovery on a fresh authenticated engine session.
- `TestApplicationDeletionFinalTraceWriteRealJava` reached the pinned Framework's `TRACE_COMPLETED` writer entry. It observed a committed `Deleting` row and signed REST and MCP refusals while the old generation remained available. The admitted invocation returned and its trace finalized after release. PR 2.4.12 still owns the independent drain producer proof across generations, and PR 2.4.13 owns the cleanup exercise using that evidence.
- The save and overwrite tests verify the permitted rename after the Delete commit. A fresh Go runtime preserves both creation identities and their files, restores only the Active application, and reports each reserved slug through signed REST and MCP Create.
- A successful `RuntimeState.DeleteApplication` returns the committed application and its private history UUID. PR 2.4.13 uses that creation identity for cleanup, and PR 2.4.14 uses the same operation for public delivery. Installed-volume and live-companion verification remain with PR 2.4.15.

## Risks and Rollback/Recovery

Deletion remains a durable one-way transition. If Go exits before commit, nothing was accepted. If it exits after commit, the row stays Deleting with the slug reserved. An unresolved commit cannot be reported as acceptance. V1 intentionally leaves interrupted cleanup for operator intervention; it adds no timestamp, repair or attention state. The development checkout permits breaking internal changes but this ticket needs no data migration, compatibility shim or compatibility-version increment. Do not reset lifecycle or remove unrelated files as part of test cleanup.

## References

- [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence), [Phase 3 wire conventions](../future/phase-3-api.md), [Ordinary recovery ordering](../future/go-backend-roadmap.md#observe-live-engines), [Publication attempts](../future/go-backend-roadmap.md#publication-attempts), [Retained storage and deletion coordination](../future/go-backend-roadmap.md#trace-cleanup-job)
