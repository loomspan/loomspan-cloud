# Application status and request admission implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.10-inspect-publication-lifecycle.md)
- [Research](../research/PR-2.2.10-inspect-publication-lifecycle.md)
- Baseline `48d68c37d9f2353f06415f19ad59e8356296d030`. The research artifact is the only existing working-tree addition.
- A Manager can recover an accepted ID from latest or status, inspect serving independently from publication chronology, and persistently enable or disable new invocations.

## Current State

`backend.go` registers by-ID, settings and invocation routes. `publication_rest.go` already authorizes Manager operations through `authorizeManager` and reads a known by-ID receipt from PostgreSQL. `postgresPublicationStore.latestReceipt` and `lastConfirmation` already implement separate orderings and share the durable receipt scanner. `server.go` decides which registered methods can return their JSON errors while startup is pending.

`Application.RequestsEnabled` is loaded from a non-null PostgreSQL field that defaults to `true`. `admitInvocation` checks it once before body upload and dispatch. Production has no setting writer. `Backend.invoke` verifies an originating successful Publish and then calls `InvokeTarget`, which uses actual pod, session, readiness and namespace eligibility without comparing versions. `freshNamespacePublication` obtains fresh authenticated settings for an observed row using the publication target, which can be Ready=False. The placement controller keeps restore diagnostics in memory by namespace and durable publication version.

## Desired End State

- `GET /latest-operation` returns the latest accepted receipt or explicit null. `GET /status` combines the same latest receipt, independent last confirmation and saved settings with serving eligibility and nullable active settings and restore failure. `GET /requests/{requestId}` continues to read the exact authorized durable ID while Java is offline.
- `PUT /settings/requests` requires a boolean `requestsEnabled`. The row-locked write returns 204 on both a changed and a matching value. Disabled admission uses the existing signed Invoke response with 503, no `Retry-After`, and no engine dispatch. Already-admitted work and Manager operations can continue.
- A fresh authenticated row can provide active settings even when its pod cannot accept Invoke. Within the defined status vocabulary, a published Deleting application is temporarily unavailable because Invoke cannot forward it. Disabled admission and absence of durable current take their documented precedence. [REST status vocabulary](../future/phase-2-rest-api.md#settings-status-and-history) · [Serving and routing](../future/go-backend-roadmap.md#application-status) · [Invoke routing](../future/roadmap.md#starting-point-for-placement-and-routing)

## Scope

### In scope

- Manager REST routes, consistent durable status projection, explicit startup JSON, version-scoped restore diagnostic presentation and request-setting persistence.
- Signed REST, native PostgreSQL concurrency and restart coverage, authenticated fixture observation, and focused assertions using the pinned Java wrapper.

### Out of scope

- Operations-log appends and log retrieval, which PR 2.2.11 owns. Its append boundary receives the effective-change result from the setting operation.
- Deployed integrated acceptance, which PR 2.2.12 owns. Phase 3 owns memberships and companion, MCP and browser management entry points.

## Active Project Guardrails

No active design-lens entries. Follow the repository instructions for current Manager authorization and preserve receipt and restore diagnostic text through the authorized response. [Design lens](../design-lens.md)

## Impact and Risk Analysis

- Latest acceptance, last confirmation, durable origin and serving version can identify different events. All durable facts in one status response should come from one PostgreSQL snapshot. Separate HTTP reads can see subsequent commits.
- Java unavailability is a permitted result for the active settings fields. SQL errors reading required facts use the shared JSON 503 rule. A receipt query with no matching row has its documented null or 404 response.
- A write racing Delete must recheck under the application lock. Concurrent equal writes must report one effective change for the later audit append. Invocation admission already has a snapshot boundary before the body, so no second switch lookup is needed.
- A diagnostic can outlive a restore until the recovery loop consumes a new observation. An immediate Manager status read after a successful Restart must hide a diagnostic confirmed obsolete by its fresh observation. A stale diagnostic for another version must remain invisible when the durable version changes.

## Implementation Approach

Keep authorization at the existing shared boundary. Put the status projection in backend operations with thin REST handlers. Read saved application and publication facts together in a bounded read-only repeatable-read transaction, following `retainedPackOperations.listMetadata`, and end it before touching Java. Load latest and last-confirmation via query-capable versions of the existing SQL helpers so `*sql.DB` and `*sql.Tx` share the statements and scanner. Leave the latest-only and by-ID handlers on direct durable reads.

Use the existing `InvokeTarget` gate for serving eligibility, independent of whether a fresh optional settings probe is successful. Reuse `freshNamespacePublication` for active fields, which authenticates the same pod and JVM. Confirm the same observer session still owns the target after the probe, including a reconnect with the same identity. Project restore diagnostics only for the exact durable version. Keep diagnostic ownership and eventual cleanup in the placement controller. When the fresh status row confirms the exact durable version, clear a matching diagnostic at the observation boundary so it cannot reappear on immediate disconnect. Use a conditional controller operation tied to the same current observer session and version, or reuse an equivalent existing placement mechanism. Discarding superseded diagnostics remains the recovery loop's responsibility.

## Phase 1 — Durable Manager reads and startup routing

### Changes

- [x] In `platform/internal/cloudbackend/backend.go` register `GET /status` and `GET /latest-operation` under the existing application path. In `server.go` add those exact patterns and the new requests PUT pattern to the unready JSON dispatch path. Keep unknown routes and `/readyz` on their existing startup paths.
- [x] In `platform/internal/cloudbackend/publication_store.go` extract query-capable latest and last-confirmation functions from the current method bodies. Keep current store callers working through these functions and preserve `ORDER BY acceptance_order DESC`, and `ORDER BY confirmed_at DESC, acceptance_order DESC`, respectively. Keep the existing by-ID scanner and visibility behavior.
- [x] Add `platform/internal/cloudbackend/application_status.go` and `application_status_rest.go`. Define the status and latest envelopes with explicit nullable fields and the Phase 2 names. Use `authorizeManager` for every read. For status, obtain the authorized namespace's fresh application row, current originating Publish, latest receipt and last confirmation in one read-only repeatable-read SQL transaction, using `reportSQLTimeout`. Share the owner lookup query with `postgresApplicationStore.findOwned` if re-reading by authorized owner identity. Treat no application as 404 through the common error mapping. Treat no origin, no latest and no confirmation as their normal empty states. Map other required reads to JSON 503 and log with `databaseReason`. Do not keep the transaction open through a probe.
- [x] Implement `GET /latest-operation` using the existing receipt format and a direct SQL query scoped to the authorized namespace. A successful receipt or null returns 200. Keep this and by-ID polling free of Java probes and dispatch. The status envelope has `applicationId`, `requestsEnabled`, `servingStatus`, `latestOperation`, `lastConfirmation`, `restoreFailure`, `missionTimeout` and `tracePersistencePolicy`. Keep origin version internal to this projection, since the route does not add a published or observed version field.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestApplicationLifecycleRoutes|TestApplicationLifecycleHistoryIntegration|TestPublicationRequestIntegration)$' -count=1` with disposable PostgreSQL. Prove startup JSON, current authorization, stable latest and by-ID formats, independently ordered last confirmation and read-failure handling.

## Phase 2 — Serving, active settings and restore status

### Changes

- [x] In `application_status.go` project serving in order. Disabled gives `requests_disabled`. Enabled without a confirmed origin gives `not_yet_published`. A confirmed origin with Deleting state or ineligible `Backend.InvokeTarget` gives `temporarily_unavailable`. The remaining eligible state gives `serving`. A pending receipt and a different observed version do not alter this predicate. Keep any settings probe outside the SQL transaction and bounded independently by the production authenticated client and request context.
- [x] In `platform/internal/cloudbackend/engine_observation.go` reuse `freshNamespacePublication` for settings, rechecking the eligible session after the probe. Use `applicationMissionTimeoutStatus` in `application_settings.go` for saved and active durations. Use the same matching row for active trace policy, and explicit null for both active values when no fresh row is available. Report saved `TracePersistence` separately. An eligible but transiently failing probe can leave the live router's existing eligibility intact while fresh active values are null.
- [x] In `platform/internal/cloudbackend/publication_recovery.go` keep request projection using the existing version-filtered diagnostic lookup. Clear matching state when a fresh authenticated current-session observation confirms that version, including an immediate read after a successful Manager Restart. Coordinate the clear with the placement controller lock and preserve unrelated or newer diagnostic state. Keep diagnostic message text as recorded. No SQL write or corrective Publish is part of status.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestApplicationLifecycleStatusIntegration|TestPublicationRecoveryRealJava|TestEngineObservationReconnectAndRefresh|TestMissionTimeoutSelectionPreservesCappedOverride)$' -count=1` with disposable PostgreSQL and the verified pinned Java wrapper. Compare saved and fresh active settings, covering disconnected status, eligibility and transient observation differences, restore failure and clearing.

## Phase 3 — Persist and verify the requests switch

### Changes

- [x] Add `setRequestsEnabled(ctx, db, namespace, actor, enabled) (changed bool, err error)` beside the trace and timeout settings writers in `platform/internal/cloudbackend/application_settings.go`. Use the existing short transaction, timeout and `lockOwnedApplication`. Compare the locked `RequestsEnabled`, update only `requests_enabled` when different, and report `changed` only after commit. This gives PR 2.2.11 the effective-change boundary without affecting a successful response. Keep the schema and Phase 1 invocation admission path.
- [x] Add the Manager handler and `requestsSettingsPath` in `platform/internal/cloudbackend/application_settings_rest.go`, and register it in `backend.go`. Authorize and reject Deleting before parsing. Reuse the settings content type, one-object decoder and size limit. Distinguish an explicit `false` from missing, null or other types. Map the locked lookup errors to the normal 404, 409 and 503 envelopes and return empty 204 for either boolean write outcome.
- [x] Use the existing `admitInvocation` and result mapping in `invocation.go` and `invocation_rest.go`. Verify disabled traffic cannot reach the engine, a previously admitted invocation finishes, and disabling leaves staging, Publish, Restart, and inspection available. Exercise a fresh Go serving lifetime on the same native database and pack root. On re-enable, check normal placement and first-publication gates instead of reusing a bypass.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestApplicationRequestsSettingsREST|TestApplicationRequestsAdmissionIntegration|TestInvokePlacementIntegration|TestRestartRealJavaIntegration)$' -count=1` with disposable PostgreSQL and pinned Java.
- [x] Run the focused race suite, full configured Go suite, tracked and new-file whitespace checks and Go formatting checks in the testing plan.

### Optional developer checks

None for this ticket. The disposable deployed closeout is normal follow-on work under PR 2.2.12.

## Test Strategy

Use real signed HTTP fixtures for every new route. A channel-controlled authenticated TLS peer can prove receipt and invocation ordering deterministically with PostgreSQL. Extend the existing pinned Java recovery test to inspect real active timeout and trace policy and the restore failure response before and after repair. Preserve existing Java cutover and recovery tests. No new live service or production fixture is needed.

## Acceptance-Criteria Traceability

| Ticket criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Recover lost ID. Older confirmation changes its own receipt and last confirmation while newer stays latest. Preserve scope and provenance. | `authorizeManager`, durable latest and independent last confirmation queries, status projection and original by-ID reader. | `TestApplicationLifecycleHistoryIntegration` uses a canceled signed client after accepted dispatch, controlled engine observations, two distinct receipt IDs, authorized and foreign reads, and pack history. |
| Disabled admission allows an admitted call and management, persists across Publish, Restart and Go restart, and re-enables ordinary eligibility. | Row-locked `setRequestsEnabled`, signed PUT, unchanged `admitInvocation`, serving projection. | `TestApplicationRequestsSettingsREST` verifies wire and access. `TestApplicationRequestsAdmissionIntegration` gates an admitted call, counts dispatches, uses real publication exchanges, restarts Go and checks persisted state and placement. |
| Offline older by-ID reads and identical missing/foreign 404s trigger zero Java calls. | Existing namespace-scoped receipt lookup, reused status chronology scanner and direct latest lookup. | `TestApplicationLifecycleHistoryIntegration` disconnects placement and verifies receipt outcomes, exact 404 parity and engine traffic counts. |
| Saved and active settings, precedence and version-scoped restoration message. | `freshNamespacePublication`, `InvokeTarget`, `applicationMissionTimeoutStatus` and placement diagnostics. | `TestApplicationLifecycleStatusIntegration` covers the complete projection and failures. `TestPublicationRecoveryRealJava` reads authenticated status before and after Manager repair. |

## Risks and Rollback/Recovery

The request switch is already durable and enforced by the router. Returning to the previous binary removes its write surface while a previously disabled application stays disabled. Enable through an authorized Manager PUT before such a rollback if the application should accept new requests. No publication or engine recovery migrations are introduced here. Restore diagnostics remain in memory and are rebuilt by the existing recovery pass after restart.

## References

- [Phase 2 REST settings and status](../future/phase-2-rest-api.md#settings-status-and-history)
- [Application status and independent chronology](../future/go-backend-roadmap.md#application-status)
- [Current permissions](../future/go-backend-roadmap.md#application-permissions)
- [Restore diagnostics](../future/go-backend-roadmap.md#observe-live-engines)
- [Phase 2 boundary](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Operations log](../tickets/PR-2.2.11-read-application-operations-log.md) · [Deployed closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)
