# Inspect live sessions and events within one application

## Outcome

A Manager can follow live executions in a shared engine without seeing another application's activity or disrupting another viewer.

## Requirements

- Reuse the existing Console live service, browser activity view and recent-event buffer. Under `/api/cloud/v1/applications/{applicationId}`, expose `GET /diagnostics/executions`, `GET /diagnostics/executions/{sessionId}`, `GET /diagnostics/activity` and the browser’s scoped `POST /diagnostics/activity/stream` relay using Console’s existing SSE framing. Scope `LOOMSPAN_list_executions`, `LOOMSPAN_get_execution` and `LOOMSPAN_get_execution_activity` and browser session/detail reads to the selected namespace. Filter before returning events, paging, continuations, snapshots or refreshing diagnostics. The existing [activity envelope](../../../platform/internal/live/dto.go) carries session and trace identifiers. Establish the initiating namespace from trusted execution evidence before delivery. An event whose namespace cannot be established stays out of application streams, including replay and recent reads. Keep engine-wide details in platform logs.
- Authorize each ordinary read, continuation, initial subscription and reopen for current Manager access. Delivery continues during periodic permission checks. Reuse the reloadable positive interval (default 60 seconds) for existing and new streams. If permission ends, the namespace is absent, or verification fails, close only that subscription. A stream follows its namespace across recreation between checks when current access still passes.
- Keep bounded slow-viewer behavior. On subscriber queue overflow signal `subscriber_overflow` and close that tab’s relay. Automatically fetch scoped recent activity, refresh its diagnostic views and resume from the returned cursor. MCP pages recent activity. When the upstream engine stream drops, show “Live events temporarily unavailable.” and then “Live events resumed.” Leave a visible gap and resume at the current point without replaying the upstream outage. Retained history can supply investigation detail.

## Acceptance criteria

- [x] Observe concurrent activity in A and B through REST, browser and MCP. A Manager sees only permitted A sessions/events on list and detail, including after refreshing or paging. A foreign session ID or an event without a verified namespace cannot expose another app’s data. Caller-only users and revoked Managers cannot retrieve diagnostic data.
- [x] Change the interval while streaming. Revoke one viewer, simulate an unavailable access check, and verify unaffected viewers continue. With fixtures (and real deletion in phase verification), recreation between checks retains the authorized owner stream, closes a former Manager’s, and absence at check closes the owner’s.
- [x] Overflow one tab while a peer stays current. That tab resynchronizes using the bounded authorized history and cursor. Separately interrupt the upstream stream and verify the two notices, visible gap, and absence of replay. Standalone’s enabled diagnostic modules still work.

## Context

[Console proxy](../future/go-backend-roadmap.md#console-proxy) · [Subscription rules](../future/go-backend-roadmap.md#application-permissions) · [Engine observation](PR-2.1.3-engine-observation.md) · [Reloadable configuration](PR-2.1.2-backend-readiness.md).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Shared upstream events, per-viewer authorization and connection lifetimes cross security and concurrency boundaries.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.
