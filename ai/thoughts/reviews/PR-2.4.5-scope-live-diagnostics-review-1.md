# PR 2.4.5 Code Review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline ticket from clean comparison base `6591d46`. Inspected the tracked diff and the untracked source, tests, research and plans. The change covers authenticated engine observation, exact root execution attribution, namespace-local diagnostics through REST and HTTP MCP, Cloud browser routes, and the shared standalone diagnostic code. The review used the pinned Framework active-list and activity contracts and the Phase 4 verification handoff. [Ticket](../tickets/PR-2.4.5-scope-live-diagnostics.md) · [Research](../research/PR-2.4.5-scope-live-diagnostics.md) · [Implementation plan](../plans/PR-2.4.5-scope-live-diagnostics.md) · [Testing plan](../plans/PR-2.4.5-scope-live-diagnostics-testing.md)

## Findings

No actionable findings remain after the fixes below.

## Findings Resolved in This Context

### [P2] Preserve activity received during a recent-history read

- Location [ActivityProvider.tsx](../../../platform/web/src/activity/ActivityProvider.tsx#L313) and [reducer.ts](../../../platform/web/src/activity/reducer.ts#L125).
- A slow recent-history read could arrive after the relay delivered a newer event or completed an upstream gap. The response replaced the timeline and continuity outright. The relay had already advanced its resume cursor, so that event or the resumed notice could stay missing.
- Use the scoped checkpoint to keep frames received after the snapshot and merge concurrent gap updates within the same window. The deterministic provider test holds the history response while the relay delivers both transition notices and an event after the checkpoint.

### [P2] Retry the scoped recovery read before reopening the relay

- Location [ActivityProvider.tsx](../../../platform/web/src/activity/ActivityProvider.tsx#L158).
- After overflow, a transient failure fetching recent history fell through to the normal transport retry. If the old relay cursor still fit the replay queue, the browser reopened without obtaining a recovery checkpoint or refreshing the diagnostic views.
- Keep the Cloud recovery pending through retryable recent-read failures. On success, refresh the views and reopen using the returned checkpoint. The provider test exercises one failed request followed by an empty scoped result with a new checkpoint.

### [P2] Keep later active execution pages visible during routine event refreshes

- Location [ObservabilityProvider.tsx](../../../platform/web/src/observability/ObservabilityProvider.tsx#L212).
- A routine relay event during or after **Load more** scheduled a first-page replacement. On an active namespace this could erase the newly appended rows as soon as the page rendered.
- Preserve the user's later list pages during routine activity refreshes. Explicit refresh, upstream resumption and overflow recovery still replace the snapshot. Detail updates continue independently. The scoped provider test verifies a pending page, its published state, and a forced recovery refresh.

### [P2] Exercise denied requests through the three HTTP MCP tools

- Location [live_diagnostics_integration_test.go](../../../platform/internal/cloudbackend/live_diagnostics_integration_test.go#L310).
- The signed fixture previously verified Caller and revoked Manager failures for the REST reads and relay, but HTTP MCP callers used permitted diagnostics or privileged cross-app cursor tests. An accidental weakening of diagnostic tool admission could escape those assertions.
- The same signed fixture calls each diagnostic tool as a Caller and again with an existing Manager session after revocation. The list request also verifies that access denial takes precedence over a malformed continuation.

## Acceptance Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Current Manager access and root namespace filtering for list, detail, history and replay | Shared authorized diagnostic reads and exact authenticated session/trace provenance. Scoped snapshots and continuations exclude the engine watermark. | Signed PostgreSQL REST and HTTP MCP isolation, interleaved engine provenance and reconnect fixture, Chromium application navigation and stale-detail isolation. | Implemented |
| Live role checks with reload, independent failure, namespace recreation and absence | Each relay schedules against the latest runtime and checks current namespace access independently of delivery. | PostgreSQL fixture changes interval and creation identity, revokes a Manager and removes the original namespace. Controlled checks hold access verification while both relays continue receiving events. | Implemented |
| One blocked tab overflows, recovers from a scoped checkpoint and leaves its peer current | Bounded window and relay, tab-specific admission, scoped browser retry and refresh. | Blocked-writer relay fixture, scoped continuation and byte-limit checks, deterministic provider retries, and two Chromium tabs. | Implemented |
| Upstream gap remains visible and reconnect skips the outage | Fresh authenticated engine watermark, bounded app-window gap facts, and browser timeline reconciliation. | Authenticated engine reconnect fixture, browser gap notices, and late recent-response regression. | Implemented |
| Standalone remains available and preserves target-scoped replay | Shared framing and view components retain paired transport, target identity, and standalone replay. | Shared Go tests, frontend suite, and selected embedded standalone Chromium workflows. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific rules. Authenticated execution records preserve their canonical contents. The reviewed changes retain the shared authorization boundary and carry diagnostics through all three Full Cloud interfaces. [Design lens](../design-lens.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Platform instructions](../../../platform/AGENTS.md)

## Open Questions and Assumptions

- None.

## Verification Results

- PASS — `go run ./internal/buildtool framework-inputs verify` — Verified 233 pinned files with the ignored Framework build directory temporarily held and restored.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'` — All named cases ran against disposable fixtures, including the signed REST and HTTP MCP checks.
- FAIL — `go test -race ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` with PostgreSQL enabled — The existing invocation placement fixture counted three TLS connection attempts while the engine received the single expected Invoke request. Its activity endpoint emits only the handshake, so the new dispatcher had no activity that would trigger a provenance request. The other three packages passed.
- PASS — `go test -race -count=3 -v ./internal/cloudbackend -run 'TestInvokePlacementIntegration|Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'` with PostgreSQL enabled — The placement fixture and all scoped diagnostic checks passed three runs.
- FAIL — `go test -race ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` with default local fixtures — The existing invocation-history byte-budget test hit its SQLite write deadline during the profile build and Chromium checks. It calls the history store directly. The other three packages passed.
- PASS — `go test -race ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` with default local fixtures — The serial rerun passed all four packages, including the SQLite history test.
- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web test -- src/activity/ActivityProvider.test.tsx src/observability/ObservabilityProvider.test.tsx` — 35 tests.
- FAIL — `go run ./internal/buildtool build` — The pinned-input verifier found the ignored Framework build directory before the build was rerun with that directory held.
- PASS — `go run ./internal/buildtool build` — Standalone binary rebuilt with the final frontend and its Go module test gate passed. All 675 frontend tests passed.
- PASS — `go run ./internal/buildtool build-cloud` — Full Cloud binary rebuilt and its Go module test gate and 675 frontend tests passed. The ignored Framework build directory was restored after both builds.
- PASS — `npm --prefix web run test:e2e -- cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts` — All nine embedded Chromium cases passed.
- PASS — `git diff --check 6591d46`.

## Residual Risks and Optional Developer Checks

- Installed-stack deletion, recreation and real invocation verification remain mandatory under PR 2.4.15. Cycle 1 exercised the application lifecycle changes using disposable PostgreSQL and authenticated local engine and browser fixtures. [Phase close ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Disposition

- `fixes-applied`. A fresh independent review must assess the complete ticket diff.
