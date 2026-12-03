# Application-scoped live diagnostics testing plan

## Change Summary

Verify the shared-engine diagnostic boundary from authenticated execution evidence through REST, HTTP MCP and the browser. Exercise per-viewer authorization and recovery over time. Run existing standalone diagnostics and profile coverage. [Ticket](../tickets/PR-2.4.5-scope-live-diagnostics.md) · [Research](../research/PR-2.4.5-scope-live-diagnostics.md) · [Implementation plan](PR-2.4.5-scope-live-diagnostics.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Provenance | Executing namespace, stale evidence or reused IDs cause wrong ownership | Interleaved roots, mismatched identifiers and replaced observation in an authenticated engine fixture |
| Reads, replay and refresh | A foreign row or cursor changes visible facts, or list and replay skip authorized items | Scoped lists/detail/recent, metadata and cursor assertions through signed REST and HTTP MCP, with app-bound browser reads |
| Viewer lifetime | Reload, revocation, recreation or SQL failure races delivery or affects another viewer | Current-role fixtures, a controllable clock and held role checks driving actual relays |
| Backpressure and outages | A slow viewer affects healthy peers, or an outage replays invisible time | Blocked relay writer, bounded scoped resync, engine reconnect and persistent notices in a real browser |
| Profile | The Cloud integration changes paired standalone access, navigation, or normal replay | Existing Go and Playwright profile regressions |

## Existing Coverage and Environment Constraints

- `platform/internal/cloudbackend/engine_observation_test.go` provides peer/disconnect, replacement and authenticated Console fixtures. `platform/internal/observability/dto_test.go` and the pinned Framework active execution/SSE fixtures establish the wire data. `platform/internal/live/coordinator_test.go` and `service_test.go` cover replay, byte and item limits, stale cursor behavior, lifecycle delivery and isolation of a slow subscriber.
- `platform/internal/browserapi/activity_test.go` and `platform/internal/console/activity_integration_test.go` cover real paired relay admission, framing, and local activity. `platform/internal/mcpadapter/activity_test.go` and `executions_test.go` cover output schema, preserved execution content, and byte budgets.
- Reuse the local Go signed-token and HTTP MCP patterns in `platform/internal/cloudbackend/saved_uploads_integration_test.go`, `mcp_saved_uploads_integration_test.go` and `mcp_saved_uploads_identity_integration_test.go`. The disposable Postgres helper in `database_integration_test.go` uses loopback and isolates per-test databases. Use the prepared `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGDB`, `LOOMSPAN_TEST_PGUSER` and `LOOMSPAN_TEST_PGPASSWORD_FILE`. Confirm required cases actually execute with the focused verbose invocation. Never print the password file or fixture bearer material.
- `platform/web/src/activity/ActivityProvider.test.tsx` has fake timer, recovery, reconnect and scope-change conventions. `platform/web/e2e/cloud-saved-uploads.spec.ts` has a same-origin Cloud browser session fixture. `activity-stream.spec.ts` and `live-executions.spec.ts` exercise paired browser behavior with a free loopback port. Playwright's `fixtures/consoleProcess.ts` serves the rebuilt embedded assets through a disposable profile. Use the pinned Node 24.18.0/npm 12.0.2 and Chromium, with `PLAYWRIGHT_BROWSERS_PATH` directed at the locally prepared cache if needed.
- Run verification from `platform` with Go 1.26.5. For race mode, prepend `C:\msys64\mingw64\bin` to PATH and set `CGO_ENABLED=1`. For the pinned-input verification, if the repository-root ignored `.framework-inputs/target` already exists, preserve that exact path by temporarily holding it outside the scanned tree and restoring it after the check. Do not regenerate or edit the pinned files. If sandboxing alone blocks loopback, DACL creation, `os.Root.Rename` or Chromium, narrowly rerun the affected disposable fixture command with the prepared host tooling. Record the scoped rerun's actual outcome.

## Failing Test First

- Name. `TestPostgresCloudLiveDiagnosticsIsolation` with the `rest_scoped_first_page` subtest.
- Type. Integration using the actual Full Cloud HTTP handler and Manager access lookup.
- Location. `platform/internal/cloudbackend/live_diagnostics_integration_test.go`.
- Arrange/Act/Assert. Establish signed Manager access to A and supply authenticated engine active pages containing alternating A and B roots. Request the initial A page at `GET /api/cloud/v1/applications/{applicationId}/diagnostics/executions?pageSize=1`. Expect 200 with the first A root, scoped continuation when the next matching A root exists, and no B row, B metadata or engine watermark.
- Expected pre-fix failure. The actual Cloud handler has no diagnostic route and returns 404. Use only existing fixture/HTTP entry points in this initial assertion so it compiles and reaches the missing behavior before introducing implementation symbols.

## Tests to Add or Update

### 1. `TestCloudActivityObserverProvenanceAndReconnect`

- Type. Go integration of the existing observation worker with a controlled engine; add focused window assertions where needed.
- Location. `platform/internal/cloudbackend/engine_observation_test.go` and `platform/internal/live/coordinator_test.go`.
- Proves. The observed peer uses one authenticated stream, validates the instance and exact pair before delivery, and joins by the initiating namespace. An A-root event executing in B goes to A. B events, unknown sessions, detail failures, a wrong trace for a known session, wrong instance headers or payloads, duplicate frames and stale-worker activity cannot enter A recent/history/live state or affect A cursor, coverage or refresh. A known terminal event remains assignable after disappearance from the active registry. Keep the canonical contents intact for accepted events.
- Inputs/fixture. Two verified roots and a foreign/missing/spoofed pair use the existing Framework-shaped observation payloads over local authenticated HTTP. Gate requests and SSE frames to control the registration, terminal and replacement races. Include an exact identity reused on a new observation and a result from a canceled attempt. Drive enough B-only activity to exercise recent and fan-out boundaries while A observes no B-derived state change.
- Doubles and edge cases. Vary a bounded provenance lookup across response, timeout and cancellation. Assert ordered accepted events, bounded terminal signaling, no acceptance with stale work or a full unresolved queue, and isolation of current subscribers. Terminate upstream, record the next engine request's fresh `afterCursor`, and confirm no frames for the skipped interval. Assert unavailable and resumed state without exposing the pod/JVM/global watermark. Exercise a same-JVM reconnect and one replacement in the existing observer fixtures.

### 2. `TestPostgresCloudLiveDiagnosticsIsolation`

- Type. Real Cloud REST and HTTP MCP integration with signed identities and disposable Postgres.
- Location. `platform/internal/cloudbackend/live_diagnostics_integration_test.go`; place HTTP MCP cases with the same shared fixture there or in `mcp_live_diagnostics_integration_test.go`.
- Proves. The new routes and named MCP tools return only A results to a Manager of A across list/detail/recent, stream initial snapshot and replay. Interleaved engine page boundaries cannot shorten a matching page or invent `hasMore`. An A refresh starts a fresh scoped scan. Public continuation, snapshots and recent coverage carry only app-local facts. Get for a foreign and missing session maps to the same outcome. Wrong-app, Caller and revoked identities are denied for list/detail/activity, continuation and initial/reopened relay. Owner access also works.
- Inputs/fixture. Require several engine list pages including pages with B-only rows, at least two pages of A results, and one app with an empty window. Use a small requested page size. Seed a recent checkpoint and append multiple interleaved events so follow-on pages contain backlog. Use current Tool List/Call over actual HTTP MCP and check result schemas. Use a concentrated payload for byte-capped activity pages and verify the combined pages return every permitted item once.
- Doubles and edge cases. Send cross-app, wrong-operation, malformed and expired tokens, and change the session selector for a scoped MCP continuation. Assert refresh after a stale active snapshot; simulate an engine scan failure after a mixed page without exposing partial engine state. Check that a read already admitted completes under ordinary rules while a new request checks again. Check an empty A window has a usable resume checkpoint, foreign events alone do not move it, and the first later A event is delivered when the relay opens after it. Make authorization precede a continuation's validity/disclosure. Leave raw identifiers, global activity cursor and engine-only errors out of all responses.

### 3. `TestPostgresCloudLiveDiagnosticsPermissions` and `TestCloudLiveRelayReloadAndOverflow`

- Type. Loopback integration of the real Cloud SSE handler plus deterministic Go scheduling/fan-out tests for hard-to-time transitions.
- Location. `platform/internal/cloudbackend/live_diagnostics_integration_test.go`, `live_diagnostics_test.go`, and `platform/internal/live/coordinator_test.go`.
- Proves. Hold a scheduled current-role check open and verify that same subscriber and a peer still receive authorized events. Return failure for the first and verify only that stream closes. Prove the same isolation for Manager downgrade or revocation. Reload shorter and longer intervals while open, admit a new stream and verify both follow the new schedule with no reconnect on successful checks. Publish an invalid reload and confirm the prior valid schedule survives. Verify checks do not overlap per viewer and cancel on tab/request teardown. Match closure by viewer and prove the peer's original relay receives another event.
- Inputs/fixture. Use deterministic clock/timer advancement and gated per-caller access for timing/failure. Exercise real reload notification through the documented startup/YAML fixture. In disposable Postgres, remove and recreate the same namespace using current owner and no former Manager grant between checks. Change the creation UUID. At the next check the Owner's original relay receives a new scoped event, the former Manager closes, and a fresh former Manager reopen fails. Separately delete the fixture row through the test harness before the next check and assert the Owner closes. Use a different namespace/viewer as control.
- Doubles and edge cases. Block only one checked-in relay test writer and send enough verified activity to overflow by frame or byte limit while the other drains. Expect `console.replay_gap` with `subscriber_overflow`, then terminal closure and no disconnect from the source for the peer. Reopen that tab with the checkpoint from its now-authorized recent fetch and assert only newly accepted A activity arrives, with no gap between checkpoint and registration. Use bounded deadlines and synchronization barriers so assertion success does not depend on TCP buffering or machine speed. Assert cleanup after source/socket close, timeout, and queued write cancellation.

### 4. Cloud browser routing, recovery and timeline

- Type. Vitest for asynchronous state races and Playwright for the real embedded frontend, with same-origin Cloud profile/bearer fixtures.
- Location. `platform/web/src/activity/ActivityProvider.test.tsx` and `platform/web/e2e/cloud-live-diagnostics.spec.ts`.
- Proves. The Manager sees only the selected app, can page and refresh, and opens scoped detail. A direct foreign detail shows the normal missing result. Caller and revoked routes show access denied without diagnostic data, while the navigation is appropriate to the selected role. Switch from A to B while an A detail, page or resync is in flight. Resolve the old request last and confirm it cannot replace B's visible state or reopen A. Check Cloud fetch URLs, bearer transport and tab identity; confirm standalone diagnostic APIs are untouched in the Cloud fixture.
- Inputs/fixture. Use two real pages with different tab IDs and a controlled same-origin SSE feed for incremental frames. Use the existing Cloud session and generated static bundle setup. If the route fixture needs a streaming body, use a disposable loopback Response writer with a passthrough for the embedded assets. Assert what is painted and what requests are sent. Go fixtures prove database admission and engine attribution.
- Doubles and edge cases. Signal `subscriber_overflow` for tab one and assert only tab one automatically makes its scoped recent GET, refreshes active list/detail and reopens with the exact returned checkpoint. Verify tab two remains connected and unchanged apart from its expected activity. After both are healthy, simulate an upstream loss and recovery without closing their relays. Assert both literal notices and a visible gap after later events, and no outage items. Cover an empty recent recovery, subscription access errors and app change during recovery without indefinite retries or stale display.

### 5. Standalone diagnostics regression

- Type. Existing Go and Playwright regression suites.
- Location. `platform/internal/live`, `platform/internal/browserapi`, `platform/internal/mcpadapter`, `platform/internal/console/activity_integration_test.go`, `platform/web/e2e/activity-stream.spec.ts` and `live-executions.spec.ts`.
- Proves. Existing target/list/detail/paired browser behavior, modules and local API/MCP contracts survive the shared boundary changes. Keep transient same-instance upstream replay and target-switch reset behavior. Reuse the existing paired tool, target and activity fixtures.

## Safe Verification Commands

- Focused red, from `platform`. `go test -count=1 -v ./internal/cloudbackend -run 'TestPostgresCloudLiveDiagnosticsIsolation/rest_scoped_first_page'`.
- Focused Go after implementation. `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'`.
- Related Go. `go test ./internal/live ./internal/applicationclient ./internal/observability ./internal/browserapi ./internal/mcpadapter ./internal/console`. With the compiler setup above run `go test -race ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter`.
- Focused frontend while iterating. `npm --prefix web run typecheck` and `npm --prefix web test -- src/activity/ActivityProvider.test.tsx`.
- Full safe gates. `go run ./internal/buildtool framework-inputs verify`, `go test ./...`, `go run ./internal/buildtool build`, and `go run ./internal/buildtool build-cloud`. Both build modes include repository `verify` phases. Use the scoped Playwright command after the standalone executable is rebuilt: `npm --prefix web run test:e2e -- cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts`.

## Optional Developer Checks

None. Actual application deletion/recreation and the end-to-end invocation handoff are mandatory downstream [PR 2.4.15 evidence](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). This ticket needs the local storage/authorization state-transition fixture and a fresh scoped diagnostics result after recreation.

## Execution evidence

- On baseline `6591d46`, the planned signed Manager REST subtest reached the Cloud handler and failed with HTTP 404 for the missing route. The disposable PostgreSQL test required the host loopback permissions documented above.
- The signed REST and HTTP MCP fixture exercises valid and denied reads, an admitted read that completes across revocation, equivalent foreign and missing results, continuation scope and integrity, an empty scoped checkpoint, scoped replay, and whole-item MCP byte caps. The permissions fixture uses the real Cloud configuration poll and disposable PostgreSQL rows for recreation, revocation, and absence.
- Controlled engine, permission and writer tests cover exact root-session provenance, stale lookup cancellation, duplicate suppression, current-watermark reconnect, in-flight permission checks, independent subscriber overflow and atomic recovery. The Chromium fixture uses two actual browser tabs with a controlled streaming response and embeds the built Console assets. The standalone Chromium cases run the paired Console against their existing local engine fixtures.
- The Windows sandbox initially blocked disposable loopback and profile filesystem checks. Host fixture runs passed the related suites. A race run concurrent with build work timed out in the existing SQLite invocation-history byte-budget test. The isolated test and the four-package race rerun both passed. The scoped race suite also executed the signed PostgreSQL diagnostics cases.
- The pinned-input check verified all 233 files. Both build modes completed the Go and frontend gates, including 672 frontend tests. The rebuilt embedded frontend passed all nine selected Chromium cases. The ignored Framework build directory was restored after verification.

## Exit Criteria

- [x] The initial REST case fails on the baseline because the route is missing.
- [x] Provenance, current access, cross-scope/expired cursor, periodic check/reload/recreation, overflow, gap and both profile checks pass on the implemented change.
- [x] Signed REST and HTTP MCP run against the local PostgreSQL fixture, and the required tests are confirmed to have run.
- [x] Embedded frontend Playwright, scoped race checks and the full Go and build gates pass.
- [x] Local automated checks use disposable fixture state. Report any environmental fallback and residual unverified effects separately from completed checks.
- [x] The required installed-sequence evidence is assigned to PR 2.4.15 and the current tests cover all ticket acceptance criteria possible on this cumulative checkout.
