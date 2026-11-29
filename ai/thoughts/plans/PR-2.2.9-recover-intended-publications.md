# Publication recovery implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.9-recover-intended-publications.md)
- [Research at aa91c66](../research/PR-2.2.9-recover-intended-publications.md)
- Reconcile each original receipt before restoring the namespace's durable current publication. Preserve live Manager admission, existing queue deadlines, and independent recovery across namespaces.

## Current State

`startupLoop.run` in `platform/internal/cloudbackend/startup.go` opens PostgreSQL and publishes an empty in-process publication queue. `publicationOperations` records original Pod UID and JVM ID before dispatch, and Restart records generation or absence. `postgresPublicationStore.record` advances current only for the newest acceptance. The observer authenticates a snapshot for each session but has no recovery consumer. The Kubernetes watch discards the specific Pod object on deletion and does not decode container termination. The deployed Phase 1 harness expects the replacement JVM to stay unserving.

## Desired End State

- A new Go process identifies prior pending and unconfirmed receipts and completes initial reconciliation for each namespace before new work is eligible. An unmarked prior pending receipt fails with stored status 503 and `Interrupted before dispatch`. A marked one can confirm from its original JVM or remain outstanding. Its former in-memory timer is gone.
- Authenticated snapshots confirm matching Publish and Restart receipts using the existing operation-specific predicate. A fresh different JVM on the same Pod, or Kubernetes reporting termination of the recorded original engine container, durably closes the old receipt to further confirmation. The original ID still reads HTTP 200 and `unconfirmed` with the specified exit message.
- On startup and genuine Console reconnect, reconcile receipts first and compare current intent with a fresh eligible observation. Preserve an already matching generation. Otherwise attempt direct Publish with the original version and ZIP and current destination settings. Confirm the restore from the target's snapshot after either a 204 or a possibly lost reply. A restore has no Manager receipt and updates neither the current pointer nor publication history.
- The placement controller holds the latest failure for the application and intended version. The next pass can clear it from fresh matching evidence, replace it on a new failure, or retire it when durable intent changes. Restoration skips Deleting and leaves unrelated engine namespaces loaded. New invocations continue to follow established admission and eligible placement rules.

## Scope

### In scope

- Old-process receipt reconciliation, receipt closure and pack/Delete protection semantics, Console lifecycle and Kubernetes evidence, automatic restore and a shared restore diagnostic.
- Native and disposable deployed verification at the relevant dispatch, interruption and replacement boundaries. Update the existing Phase 1 replacement expectation to demonstrate the current behavior and retain the independent trace-preservation witness.

### Out of scope

- PR 2.2.10 owns the Manager status projection, PR 2.2.11 owns administrative log appends, and PR 2.2.12 owns the integrated lifecycle run. Phase 4 owns actual deletion and production trimming. No production API or Java wire changes are needed.

## Active Project Guardrails

None recorded in the design lens. Preserve the repository's application authorization and diagnostic fidelity rules. Resolve only the referenced application's variable values and keep these values out of recovery diagnostics. Preserve a definitive Java rejection diagnostic as delivered.

## Impact and Risk Analysis

- Distinguish a process cutoff from absence of a dispatch marker. Running startup cleanup without a cutoff could fail a newly accepted request before its first exchange. Closing evidence and terminal confirmation must race on one durable row and retain whichever valid transition won.
- A Pod deletion timestamp, missed watch event or replacement Pod cannot prove the specific original JVM exited. Container identity must be tied to the authenticated session when the dispatch marker is written. A matching version on another JVM cannot confirm the original receipt.
- Slow snapshot refresh, I/O and Publish must occur outside SQL row locks. Restoration needs a per-namespace ordering boundary so an accepted Manager request cannot race a previously read intent into a conflicting restore. An unresolved predecessor from the previous process contributes no hold after startup.
- Status and invocation keep their existing semantics while recovery runs. Disconnection and namespace absence can keep an application temporarily unavailable, and the other namespaces can recover even if one candidate fails.

## Implementation Approach

Use the existing receipt and queue owner for namespace arbitration and the placement controller for recovery lifecycle and diagnostics. Capture the durable startup cutoff before exposing new admission. Initial reconciliation is an idempotent namespace work unit shared by the background startup scan and a newly queued operation. Retain ordinary readiness when the engine is offline. Publish a stream-session lifecycle signal separately from fresh snapshot observation and Pod termination evidence. Associate a pass with its authenticated session and gate restore on current watch eligibility. The same-process watcher can record late matches and exits without opening a new restore pass.

## Phase 1 — Preserve original dispatch and classify old receipts

### Changes

- [x] `platform/internal/cloudbackend/migrations/00008_publication_recovery.sql` — add optional original engine container ID and nullable durable original JVM exit timestamp. Closure requires a dispatch identity and unconfirmed status. Existing dispatched rows with no recorded container ID can still be reconciled by authenticated same-Pod snapshots. Preserve confirmed receipts and current pointers during migration.
- [x] `pod_watch.go` and `engine_observation.go` — decode the named Java container's current container ID, current termination and last termination IDs. Propagate exact termination evidence from list and watch updates, including DELETED payloads before map removal. Treat missing and terminating-only records as uncertain. Bind the original container identifier to the authenticated session and only record it where consistently attributable to its Pod and JVM. Recreate or retire a session on a known container replacement. A fresh probe revealing a different instance while still attributable to the original Pod will lead to a new authenticated session and exact same-Pod evidence.
- [x] `publication.go` and `publication_store.go` — include the original container ID in the same pre-send dispatch marker as Pod UID/JVM/generation. Reuse `matchesPublicationObservation` for both live and recovered confirmation. Add a bounded, namespace-scoped query to enumerate outstanding receipts with saved dispatch evidence. Use the existing `record` success transaction and prevent success or progress from reopening a closure. Close an outstanding marked receipt under the application lock on verified evidence, including an originally pending row. Project the exact exit message from closure, preserving `unconfirmed` and the ID. Use the same pending-or-open-unconfirmed predicate in ZIP protection and the Delete-hold query boundary.
- [x] `startup.go` and new `publication_recovery.go` — read the acceptance-order high-water mark before publishing RuntimeState. On first namespace reconciliation, classify only earlier acceptances. Close unmarked pending rows through the existing durable failed-outcome boundary, including queued work. Move marked pending rows without definitive evidence to open unconfirmed. Request fresh authenticated evidence from any connected original identity before finishing reconciliation. Preserve open holds when evidence is unavailable. Complete the startup unit even with an unavailable engine, so future dispatch follows ordinary eligibility. If database work fails, retry the required reconciliation before dispatch and leave receipts recoverable.
- [x] Retain bounded process ownership of recovery and confirmation workers through `server.go` shutdown so PostgreSQL and observation dependencies remain available until workers exit. Stop normal receipt polling when durable closure becomes known. Preserve the current process's 30s/60s/90s deadlines and avoid starting a timer for an old receipt.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run 'Test(PodWatch|EngineObservation|PublicationRecoveryStore|PublicationRecoveryProcess)' -count=1` — verify exact evidence, safe uncertainty, distinct old/new accepts, original-ID failed response and durable closure, including process kill around the marker.

## Phase 2 — Reconcile and restore through one ordered namespace path

### Changes

- [x] `publication_recovery.go`, `backend.go`, `engine_observation.go` and `startup.go` — coordinate startup and each authenticated Console reconnect. Subscribe to distinct session identity and eligible watch changes. Handle snapshots/exits for old-process and live unconfirmed receipts independently of launching a restore pass. Keep pending live exchanges under their existing worker until it knows the HTTP outcome. Retain proven exit evidence for classification if the live exchange becomes unconfirmed, without overriding a definitive 204, rejection or unsent outcome. Coalesce notifications without losing a new session or confirmed container exit. Complete the per-namespace first-reconciliation gate before awaiting live queue work so an accepted operation can wait using its existing caller queue deadline. A watch resync can make a connected session eligible again without spending another attempt for the same session.
- [x] `publication.go` and `publication_recovery.go` — use the namespace queue's admission boundary for the final restore decision, preserving Manager admission during disk and settings preparation. Observe and wait for already accepted live operations under their existing queue rules before reevaluating intent. Capture the namespace's durable current pointer and acceptance watermark, then recheck both with Deleting state after reconciliation and preparation and immediately before claiming exclusive dispatch. If either changed, discard prepared bytes and settings and read current intent again. Serialize an in-flight restore with subsequent Manager dispatch using the shared namespace queue, releasing the admission gate before network I/O. Keep database locks and the global queue mutex out of scans, ZIP reads, snapshot probes and engine exchanges. This linearizes restore claiming against Manager acceptance while allowing B to be accepted during an earlier read of A.
- [x] `publication_recovery.go` and `publication.go` — resolve the originating Publish using `currentConfirmedPublication`. Reuse the verified pack reader, application settings policy and distinct referenced-value lookup to prepare direct Publish. Fetch a fresh target snapshot before deciding whether a restore is necessary, validate Pod/JVM/session eligibility again immediately before sending, and send exactly once per namespace and pass. No engine Validate or receipt creation. Refresh the same authenticated target after a 204 or ambiguous reply. Confirm by expected namespace/version, with no requirement on an earlier generation for automatic restore. A definitive refusal keeps its Java diagnostic. Failed or unavailable confirmation reports `Restore could not be confirmed` and lets the pass continue.
- [x] `backend.go` and `publication_recovery.go` — store only a namespace/version diagnostic. Guard late result updates against changed intent and clear from a fresh matching snapshot, including after Manager Restart, or when superseded. Expose the matching diagnostic to the next ticket through a shared placement-controller method. Keep the same-process confirmation path free of corrective Publish. Do not change routing to require version equality.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery|PublicationDispatch|Restart|InvokePlacement)' -count=1` — cover live admission races, same-process hold rules, one-attempt restore, independent namespace settings and failure, and the inherited queue regressions.
- [x] Run the focused recovery/restart concurrency suite with `-race` and the disposable PostgreSQL fixture.

## Phase 3 — Demonstrate runtime interruption and JVM replacement

### Changes

- [x] Native files `publication_recovery_integration_test.go` and `publication_dispatch_integration_test.go` — exercise two Go lifetimes with signed REST, PostgreSQL, authenticated observation and preserved mounted ZIPs. Extend the controlled process-child pattern so real process death, the committed request row, and the HTTP/JVM exchange are independently visible. Keep exact dispatch order and null/known confirmation as durable assertions.
- [x] `platform/deploy/k3s/phase1-acceptance/verify.py`, `verify.ps1` and `README.md` — add reusable scoped recovery checks in the disposable fixture. The regular walkthrough must await engine restore via authenticated placement and prove exact invocation on the restored version while retaining its earlier trace checks. Keep reply-loss and crash controls in disposable test infrastructure and Java fixture classes. Gate internal Publish handling before application or after generation swap, and hold/drop the reply without a synthetic 204. Use database/fixture barriers and original durable row reads to stop Go exactly around the marker. Record request IDs, acceptance order, durable current, and actual Java-served version separately. Verify the authoritative termination witness before asserting that a historical request closed.
- [x] Write implementation handoff with exact commands, fixture inputs and results for PR 2.2.12, plus the diagnostic and terminal outcome boundaries for PR 2.2.10 and PR 2.2.11. Update the migration inventory test in `database_integration_test.go` and any seeded dispatch SQL if affected.

### Automated verification

- [x] Run the focused native process and recovery suites and the full configured `go -C platform test ./... -count=1` using disposable PostgreSQL and pinned Java.
- [x] Run the scoped recovery mode of `deploy/k3s/phase1-acceptance/verify.ps1` and the regular walkthrough where changed. Verify the fixture's cleanup and record actual deployed boundaries distinctly from local Go process tests.

## Test Strategy

Use deterministic authenticated observation and clock tests for candidate evidence and ordering. Use real PostgreSQL and fresh Go lifetimes for durable transition, signed REST, and failure isolation. Use the pinned real Java engine for generation and runtime settings cutover. Exercise process interruption, missing Java replies and authoritative replacement evidence in the isolated K3s fixture so closeout can reuse their actual boundary evidence. The testing plan defines flags and expected assertions.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Restart during hold or outbound exchange | Startup cutoff and namespace startup gate discard prior process times while preserving receipt and protection | Native process restart and deployed restart while A is awaiting confirmation. Send B before former hold expires |
| Restore succeeds or remains unknown after lost reply | One direct Publish and same-target refresh, diagnostic scoped to intended version | Java/TLS fixture drops the reply after apply, then shows or withholds the matching snapshot. Another namespace restores and reconnect clears without resending |
| Crash on both sides of marker, while queued and after Java applies | Conditional receipt transitions and durable original ID | Actual child/pod death and signed by-ID reads. Queued work has exact failed message and held digest state is checked in SQL |
| Reconnect preserves matching generation and new Manager acceptance forces recheck | Per-session passes and final queue/intent claim | Saved edit plus reconnect shows zero Publish. Pause after A read, accept B and exercise later success and failure before reevaluation |
| Confirmed original exit versus uncertain replacement | Exact original container or same-Pod distinct authenticated JVM, durable closure | Matched termination report and same-Pod JVM case, negative delete/disconnect/other Pod, then Go restart and original receipt/hold assertions |
| Independent restore, repair and Deleting skip | Per-namespace settings resolution and failure handling | Two real Java destinations with differing values, trace and timeout. One failure and one successful invocation, repair via signed Restart, zero exchange for Deleting |
| Older late success plus newer failure keeps durable P | Existing acceptance-order transaction, distinct receipt observation path | Verify old and latest receipts, no corrective exchange on late match, then replacement restore and signed invocation of P |

## Risks and Rollback/Recovery

The migration adds evidence and keeps old records. Requests lacking container identity remain conservatively open unless same-Pod authenticated evidence proves JVM exit. A Go crash at any point in a restore produces no Manager receipt. The next runtime reobserves durable intent before issuing another attempt. Retained bytes remain protected by the same three references until each relevant protection ends.

## References

- [Phase 2 recovery requirements and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Observe live engines](../future/go-backend-roadmap.md#observe-live-engines)
- [Interrupted and late-confirmed requests](../future/go-backend-roadmap.md#unconfirmed-publications)
- [Original JVM exit](../future/go-backend-roadmap.md#original-jvm-exits-before-confirmation)
- [Engine identity](../future/execution-engine-api.md#pod-and-jvm-identity)
- [Receipt wire contract](../future/phase-2-rest-api.md#publication-and-packs)
- [Restart verification](../implementation/PR-2.2.8-restart-published-applications.md)
- [Deployed Phase 2 closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)
