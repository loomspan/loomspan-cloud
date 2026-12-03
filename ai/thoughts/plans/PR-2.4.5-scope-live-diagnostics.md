# Application-scoped live diagnostics implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.4.5-scope-live-diagnostics.md`.
- Research `ai/thoughts/research/PR-2.4.5-scope-live-diagnostics.md`.
- Full Cloud Managers and Owners can read active sessions and recent events and follow live activity in the selected application across REST, browser and MCP. The browser recovers independently from viewer overflow and keeps upstream gaps visible.

## Current State

- `platform/internal/cloudbackend/engine_observation.go` authenticates one worker per current engine peer and tests the stream handshake in `consumeEngineActivity`. It discards the activity frames. `ActivityStream.Next` validates transport framing, instance and cursor identity. Framework active list and detail carry validated `EntryNamespace`, `SessionID` and `TraceID`. Runtime event details can describe an executing namespace in a root's admitted graph.
- `platform/internal/live/service.go` owns Console's bounded history, recent reads, coverage, atomic subscription and replay, and subscriber overflow. Its standalone worker scopes those facts to one selected target. `platform/internal/browserapi/activity.go` emits the existing SSE frame kinds. The standalone worker resumes from its previous upstream cursor after a transient outage.
- `ApplicationOperations.RequireApplication` reads current roles by namespace and verified email. `startupLoop.run` publishes immutable reloadable configuration snapshots. `authenticateREST` and `newFullCloudMCP` provide the existing Cloud bearer admission for their respective audiences.
- `ActivityProvider`, `ActiveExecutions`, `ActiveExecutionDetailView` and `LiveActivity` depend on standalone target/security providers. `CloudApplicationWorkspace` already binds app selection and signed-in identity and remounts its outlet on role or scope change.

## Desired End State

- Each diagnostic read, continuation, relay admission and reopen checks current Manager access. Active list, detail, event history, replay, coverage and refresh signals represent the selected namespace. A foreign detail ID has the same result as an absent one. Events without verified root provenance contribute no application activity or activity-derived metadata.
- The relay stays open through a successful periodic check and through upstream outages. A revoked, absent or unverifiable viewer closes independently. A current Owner who recreates the namespace between checks keeps the same relay and can see new executions. Open and new relays use the effective reloadable interval.
- Queue overflow closes only the affected tab with `subscriber_overflow`. The browser recovers through scoped recent activity and authoritative refresh and resumes from the response checkpoint. Upstream loss and recovery produce the two specified notices and a persistent visible gap, with the proxy reopening from a fresh engine watermark.
- Standalone retains its target, credentials, enabled modules, local evidence behavior and ordinary same-instance upstream replay.

## Scope

### In scope

- Shared diagnostic reads and relay behind the signed Cloud app surface, the existing three MCP diagnostic tools, and the corresponding app-scoped browser routes.
- Reuse Console's activity buffer, subscriber accounting, SSE format, and execution/active activity views. Extend the shared boundaries those paths need.
- Windows-safe loopback fixtures and automated browser checks in the existing test stack.

### Out of scope

- Retained-store indexing and retained run inspection are owned by [PR 2.4.6](../tickets/PR-2.4.6-index-retained-runs.md) and [PR 2.4.7](../tickets/PR-2.4.7-inspect-retained-runs.md).
- [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md) and [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md) deliver real deletion. [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md) owns the integrated real deletion/recreation and invocation walkthrough. This ticket exercises the same database state transitions in a disposable fixture.

## Active Project Guardrails

None recorded in the design lens. Apply the shared Cloud interface contract and the platform instructions for content fidelity and development contracts. Keep the pinned Framework inputs and existing release compatibility version. [Design lens](../design-lens.md) · [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Platform AGENTS](../../../platform/AGENTS.md)

## Impact and Risk Analysis

The engine list and event transport both carry engine-wide position information. Filtering at HTTP serialization would still expose shared page boundaries, watermark changes, replay pressure or refreshes. A frame may mention a called namespace as part of the requesting app's execution. Ownership comes from the authenticated root execution snapshot. Preserve in-scope execution content, including captured dependencies and active branches. Keep engine-wide observations and failure detail in platform logs.

A verified root may finish before a detail lookup or before its terminal event arrives. Keep verified identity long enough for terminal delivery, and drop unverified activity if time or queue limits are exceeded. Instance or observation replacement cancels in-flight joins. A malformed or untrusted upstream response must never reveal another session or become a cache entry.

Permission checks, writes to a blocked browser, and provenance lookups can all stall independently. Give each its own bounded cancellation path. Shared observer and buffer locks guard state transitions and publication. Release them before SQL, network I/O or SSE writes. Avoid unbounded state for old pairs, namespaces, cursors and subscribers.

## Implementation Approach

Cloud's existing observer owns the sole stream to the engine. Reuse the validated active read decoder through a small observation-scoped read interface in `observability`, usable both through standalone's `target.Scope` and through Cloud's authenticated, captured `EngineTarget`. Use the same matching instance checks for both paths. The Cloud worker establishes event provenance from active detail for an exact session and trace on the current attempt, with a bounded cache of verified pairs. Framework changes and a new producer protocol are unnecessary given the ticket's explicit handling of unverified events.

Apply namespace selection before constructing observable state. Cloud uses a Console history window per namespace and cursors from that window alone. Expose an application-local observation/window identity and activity cursor positions so existing UI contracts can consume the facts without seeing the shared engine's progress. Namespace state and subscriber lifetime outlive an upstream attempt. An upstream reconnect updates its connection and gap facts without resetting viewers or reopening from a prior engine watermark.

The shared Cloud operations are the authorization and selection boundary. Use authorized app scope to translate scoped resume positions and return shared results across interfaces. An initial active list scan follows private engine pages at the captured engine's high-water mark and keeps matching rows only. Use an expiring, bounded local snapshot and opaque continuation over its matching rows. This avoids exposing engine continuations, skipping authorized rows inside a mixed page or losing position when an earlier execution completes. A fresh request without a continuation gets a fresh observation. Bind a snapshot continuation to namespace, current app creation, operation and captured observation, with independent current access at every request. Bound total scan time, cursor progress, snapshot item/byte use and stored snapshots. When a bound prevents a valid complete page, return a retryable app-scoped error. Treat malformed, expired and wrong-scope continuation state uniformly and allow a fresh list to recover.

Schedule periodic permission checks from the last admitted check time under the latest interval. An update shortens or lengthens the pending wait. If the new deadline has passed, start one check promptly. Use reload publication notification plus current snapshot reads, armed without a missed-update race. Coalesce repeated updates, keep at most one check in flight per viewer, and use the latest validated interval when rescheduling. Retain the last good interval on invalid reload. The role check follows the verified viewer email and namespace and reads current database state. Admission and reopen authenticate as ordinary Cloud requests. [Configuration](../future/go-backend-roadmap.md#go-backend-configuration) · [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Console proxy](../future/go-backend-roadmap.md#console-proxy)

## Phase 1: Read engine executions and publish verified activity

### Changes

- [x] `platform/internal/observability/service.go` and `dto.go` extract the authenticated list/detail decoding path from `ListActiveExecutions` and `GetActiveExecution`, preserving standalone entry points, body limits, validation and current-target checks. `platform/internal/cloudbackend/live_diagnostics.go` uses the current observation as Cloud read authority, checking instance response identity, exact session, observation validity and request cancellation. Use the current authenticated Console observation for reads, including an unpublished app with no active executions when the engine is available. Map engine acquisition/read failure to a retryable app-scoped 503. Check namespace after validation before projecting any returned detail payload. Missing and foreign detail both map to the same session-not-found result.
- [x] `platform/internal/cloudbackend/engine_observation.go` passes validated activity frames from `consumeEngineActivity` to a bounded, cancellable attempt-owned dispatcher in `platform/internal/cloudbackend/live_diagnostics.go`. Confirm the current observation before accepting resolved evidence and publishing results. Use `live.Activity.Validate` before provenance work and honor upstream cursor/instance rules, including ordered publication, duplicate suppression and invalid progression. Use a bounded queue/time budget and reuse positive evidence keyed by attempt, session and trace. A first or later event can establish provenance via authenticated detail. A terminal event can use already verified evidence when detail no longer exists. A missing, unverified, conflicting or mismatched result produces no scoped event, cursor change or refresh. Release cache state and pending work when an attempt ends. A bounded cache miss can attempt a fresh lookup.
- [x] `platform/internal/live/service.go` and `dto.go` factor the existing ring/recent/coverage/replay/subscriber core so the Cloud observer can feed namespace windows without starting a worker per namespace. Keep 2,048-item/8 MiB recent and 256-frame/1 MiB subscriber bounds. Allocate windows lazily with bounded idle retention, preserving actively subscribed windows. Use only already accepted events for local history positions. Scope the window identity and cursors to the namespace, reject foreign positions without distinguishing them from other invalid cursors, and keep raw engine identity and watermarks private. Keep scoped coverage, replay and acquisition of the initial subscription snapshot atomic.
- [x] `platform/internal/cloudbackend/engine_observation.go` opens each new attempt from its fresh engine watermark, reports loss and resumed delivery from the current attempt, and keeps stale teardown from changing a replacement attempt's connection state. Preserve recent accepted activity and attach bounded gap facts to Cloud connection/continuity state. Anchor gaps to scoped positions so an in-flight event or local replay cannot reorder the timeline. Store enough gap state to restore it after local overflow recovery. Neither view events from within the upstream outage nor synthesize activity rows for a gap.

### Automated verification

- [x] From `platform`, run `go test ./internal/cloudbackend ./internal/live ./internal/observability ./internal/applicationclient`. The added observer/buffer fixture shows exact pair-to-entry-namespace attribution, private cursor isolation, and current-watermark reconnect alongside the existing target-scoped regressions.

### Optional developer checks

- None.

## Phase 2: Authorize Cloud reads and individual SSE lifetimes

### Changes

- [x] `platform/internal/cloudbackend/live_diagnostics.go` owns scoped active page, detail, recent and subscription operations. Use `RequireApplication(..., ManagerPermission)` before reading diagnostics or resolving a continuation. Collect only matching list rows for the scoped page and snapshot, suppress the engine activity watermark, and derive `hasMore` and the local continuation from the matching rows. Refresh requests start a fresh scan. For recent activity, keep Console's bounded latest read and follow-on paging semantics. A `sessionId` filter only selects events from the app window. Return a separate scoped `resumeCursor` for the atomic current checkpoint, including an empty app window. Return `nextCursor`/coverage from scoped pagination. A replaced or expired window produces scoped stale/replay-gap recovery, while a cursor from a different namespace yields the same response as any invalid cursor.
- [x] `platform/internal/cloudbackend/live_diagnostics_rest.go`, `backend.go` and `server.go` register `GET .../diagnostics/executions`, `GET .../diagnostics/executions/{sessionId}`, `GET .../diagnostics/activity` and `POST .../diagnostics/activity/stream` under `/api/cloud/v1/applications/{applicationId}`. Use existing bearer admission, bounded query/body parsing and Cloud JSON/error conventions. Use `pageSize`/`cursor` for list and `limit`/`cursor`/`sessionId` for recent. Stream takes `afterCursor` and the existing browser tab header. Use Cloud same-origin bearer transport and one Cloud relay per verified principal/tab/application. Keep per-tab guard and teardown race-safe across abort and reopen. Register the readiness behavior with ordinary Cloud paths. Apply no-store to successful reads and streams. Current role outcomes are 403 for a Caller, 404 for inaccessible application or absent/foreign detail, and 503 when access cannot be verified.
- [x] In `platform/internal/cloudbackend/live_diagnostics_rest.go` use the shared SSE writer factored from `platform/internal/browserapi/activity.go`. Keep `console.connection`, `console.continuity`, `loomspan.activity` and `console.replay_gap` framing. Use `subscriber_overflow` before closing that relay. Apply a bounded Cloud write/flush path, release queued-byte accounting on delivery, and stop writes and release admission after cancellation. If a transport cannot accept the terminal frame, its bounded disconnect still permits normal browser reconnect/replay checks. Periodic access failure cancels the related relay and may send only an application-safe terminal fact when writable. Close request lifetime and any pending role check on either side's disconnect.
- [x] In `platform/internal/cloudbackend/startup.go` pair publication of the effective interval with reload notification. In `live_diagnostics.go` re-read the effective interval and current role from backend state for an admitted subscription without blocking its write loop. Preserve any in-flight check across an interval change, and stop just that relay on failed verification. Use namespaced authorization across recreation and release timers/goroutines on closure.
- [x] `platform/internal/cloudbackend/mcp.go` and `mcp_live_diagnostics.go` register `LOOMSPAN_list_executions`, `LOOMSPAN_get_execution` and `LOOMSPAN_get_execution_activity` with explicit `applicationId` (also `sessionId` where needed). Reuse the projections, read-only schemas, text fallback and byte-admission rules in `platform/internal/mcpadapter/executions.go`, `activity.go` and `continuation.go`. Scope tokens by operation, application and session selector where applicable. Stop at whole items and checkpoint after the last returned item when a response byte cap shortens a recent page. On a successful empty page use its scoped checkpoint where applicable. Make Cloud errors match ordinary REST outcomes and keep standalone tool contracts intact.

### Automated verification

- [x] From `platform` with the disposable Postgres fixture configured, run `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'`. Required cases reach actual Cloud HTTP handlers for signed REST and HTTP MCP requests and verify authorization, paging, per-viewer delivery, reload, overflow and recreation.
- [x] Run `go test ./internal/browserapi ./internal/mcpadapter` from `platform` for shared framing, limits and standalone contracts.

### Optional developer checks

- None for this ticket.

## Phase 3: Integrate the browser diagnostic views

### Changes

- [x] `platform/web/src/app/modules.tsx` and `cloud/CloudApplicationWorkspace.tsx` add application-scoped Active Executions and detail children with a Manager/Owner navigation link. A route boundary in `cloud/CloudLiveDiagnosticsRoute.tsx` uses current application state and shows the normal access or retry result on direct links. Existing discovery UI helps with early access gating, with each diagnostic fetch and relay obeying server authorization.
- [x] `platform/web/src/cloud/liveDiagnosticsApi.ts`, `api/activityStream.ts`, `activity/ActivityProvider.tsx` and `observability/ObservabilityProvider.tsx` supply Cloud bearer transport through the existing authenticated same-origin request, scope stream/read state to the selected app, and preserve standalone paired transport. Reuse the decoders and existing recovery controller with injected scoped reads/stream/refresh. Abort or ignore old pages/detail/stream results on application, role or identity change. On access loss, discard visible diagnostics and stop retrying access failures. On overflow, read authorized recent activity, refresh list/detail, and reopen from the returned checkpoint. A stale resume recovers through the same scoped read. Ordinary transport failures retain bounded retry. Never send a Cloud browser to the standalone target APIs for diagnostics.
- [x] `platform/web/src/observability/ActiveExecutions.tsx`, `ActiveExecutionDetail.tsx`, `activity/LiveActivity.tsx`, and `activity/reducer.ts` share views across the two profiles, with app-bound links, loads and coalesced refreshes in Cloud. Render “Live events temporarily unavailable.” and “Live events resumed.” with the missing interval visible in the timeline after later events and recovery. Keep standalone local statuses, target navigation and module behavior. In this ticket the diagnostics refresh targets active views. Retained-run investigation enters the workspace with PR 2.4.7.

### Automated verification

- [x] From `platform`, run `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool build`, `go run ./internal/buildtool build-cloud` and `npm --prefix web run test:e2e -- cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts`. Both builds run the standard verification phases, including frontend typechecking and tests. The standalone build refreshes the executable used by Playwright. Evidence includes app-scoped browser list, detail, paging, access and recovery plus existing standalone regressions.
- [x] Run `go test ./...` and `go test -race ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` from `platform` under the environment documented in the testing plan.

### Optional developer checks

- None. Integrated deletion/recreation on the complete stack is a [phase-close requirement](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Test Strategy

Start with the missing scoped REST route using the real authorizer and two-app engine fixture. Use the same identifiers in REST, HTTP MCP and browser evidence. Prove provenance and invariants close to the engine observer, queue and paging code, then prove shared authorization through real Go handlers. Use a real browser with a controlled SSE fixture for UI-specific routing, abort/reconnect, two-tab recovery and gap rendering. Keep a paired standalone browser run with the existing local engine fixture. See the [testing plan](PR-2.4.5-scope-live-diagnostics-testing.md).

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| A/B isolation through REST, browser and MCP, including refresh, paging, foreign and unverified IDs and limited roles | Authenticated root provenance, scoped observation reads and windows, authorized operations, app-bound UI views | Real signed HTTP REST/MCP with an interleaved engine fixture and cross-scope tokens, browser app switches/refresh/deep links, observer negative fixtures |
| Live reload, revocation, failed verification, unaffected peers and same-namespace recreation | Reload notification and independent timed access rechecks against the current namespace row | Deterministic schedules and gated role checks, disposable Postgres recreation and absence across current streams, real deletion at PR 2.4.15 |
| One slow tab recovers, upstream gap remains and no outage replay, standalone still works | Reused bounded queue and recovery, private fresh engine watermarks, persistent browser gap state, paired adapters | Real relay tests with isolated blocked viewer, engine reconnect fixture, Playwright recovery and notices, existing paired browser cases |

## Implementation decisions

- Cloud exposes an application window’s own activity identity and decimal positions. The first checkpoint exists before any events arrive. REST activity reads return the current checkpoint separately from page continuation. MCP signs its continuations and binds them to the authorized application creation, tool and session selector. Active list continuations additionally depend on the current engine observation and expire after one minute.
- Application windows share the Console ring and subscriber limits. Idle windows expire after 15 minutes when they have no subscribers. Capacity pressure leaves existing windows available. The Cloud proxy caps concurrent relays and active-page continuations and applies a bounded write deadline to each SSE frame.
- A relay keeps its application namespace and bounded live window across a current authorized owner’s recreation. Active list and MCP continuation scope checks independently use the current creation identity. Actual owner deletion and the complete-stack walkthrough remain assigned to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). [Subscription rules](../future/go-backend-roadmap.md#application-permissions)
- An unavailable scheduled permission check closes that viewer’s relay and logs the failure. The browser shows temporary unavailability and retries through fresh relay admission. A confirmed access denial ends automatic retry. [Cloud API availability](../future/go-backend-roadmap.md#go-backend-components) · [Subscription rules](../future/go-backend-roadmap.md#application-permissions)

## Risks and Rollback/Recovery

- Restore recovery with fresh scoped reads when continuity or a page token expires. Protect the shared worker from one slow viewer and ensure abort retires pending writes, lookups and access checks.
- Recent state, provenance and page snapshots are in-memory. Rollback changes only the application and frontend code in this development checkout. The lock, database schema and saved artifacts need no migration. Verify the cumulative build and tests within this ticket.

## References

- [Ticket](../tickets/PR-2.4.5-scope-live-diagnostics.md) · [Research](../research/PR-2.4.5-scope-live-diagnostics.md) · [Phase 4 evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)
- [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Console proxy](../future/go-backend-roadmap.md#console-proxy) · [API conventions](../future/phase-3-api.md) · [Deployment profiles](../future/roadmap.md#console-deployment-profiles)
