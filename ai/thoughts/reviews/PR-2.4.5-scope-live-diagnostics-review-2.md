# PR 2.4.5 Code Review — Cycle 2

## Scope and Repository State

Reviewed the working tree against cumulative baseline `6591d46`, including the unstaged tracked diff and the untracked diagnostic implementation and fixtures. The review traced the signed Cloud REST and MCP surfaces, the shared observer and Console live window, the browser relay and both profile adapters, and their tests. The ticket, research and both plans identify the integration requirements. The prior review artifact was excluded from the review.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Apply the recent page limit to events from the selected session

- Location. `platform/internal/live/service.go:776`.
- Scenario. An application has one retained event for session A2 and more recent events for A1 than the requested limit. A Manager reads A2 without a cursor.
- Impact. REST and MCP could omit A2's retained event. The result could be empty while the session coverage still reported the event's retained position.
- Evidence. The signed `TestPostgresCloudLiveDiagnosticsIsolation/scoped_recent_replay_and_mcp` fixture reproduced the empty REST result with nonempty A2 retention facts. Both HTTP surfaces share the same recent-window read.
- Fix. Apply the all-session tail offset only to unfiltered reads. The existing backwards scan selects the newest matching events for a session and searches the full retained window when fewer events match. The signed regression checks that REST and MCP return the same event cursor. The first-page continuation assertion now runs inside its dependent list subtest so filtered test runs can exercise recent activity directly.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| A/B live and active isolation through REST, MCP and browser, including refresh, detail and paging | Root session and trace matching in `live_diagnostics_provenance.go`; authorized read paths and private scoped snapshots in `live_diagnostics.go`; tool and route adapters in `cloud_diagnostics.go` and `CloudLiveDiagnosticsRoute.tsx` | Signed isolation fixture checks mixed engine pages, access on each read, invalid continuation scopes, foreign and missing detail, replay, and whole-item MCP limits. Observer fixture checks unverified, stale, mismatched and duplicate activity. Browser fixture checks paging, refresh, direct links, role gating and switching while a detail request is held. | Implemented |
| Reload the permission interval while streaming and close only a viewer who loses access or cannot be verified | `startup.go` publishes reload changes and `live_diagnostics_rest.go` runs an independent per-viewer check | Signed permissions fixture checks current PostgreSQL membership, recreation and absence. Scheduling and blocked-permission fixtures check new deadlines, fail-closed behavior and ongoing delivery. | Implemented |
| Bound one viewer's backlog and resync independently | `live/service.go` reuses bounded delivery and `ActivityProvider.tsx` reads scoped recent activity and reopens at the returned checkpoint | The blocked writer fixture proves the healthy relay continues and checks the reopened viewer's checkpoint. The two-tab browser fixture proves independent recovery. | Implemented |
| Show unavailable and resumed notices and keep the gap visible without outage replay | `engine_observation.go` obtains a fresh engine watermark on reconnect. `live/window.go` and `ActivityNarrative.tsx` carry and render scoped gap positions. | The observer fixture checks the fresh upstream cursor and stale work cancellation. Chromium checks both notices, persistent gap rendering and continued delivery. | Implemented |
| Preserve standalone diagnostics | The paired target and Console transport still supply the shared views. Standalone continues to own its transient engine replay. | The paired Chromium cases cover active views, same-instance replay, target reset and terminal handling. The changed shared packages have direct Go regressions. | Implemented |

## Active Project Guardrails

- Design lens. None recorded.
- Full Cloud interface contract. REST, browser and MCP enforce the same namespace and current Manager permission for the supported operation. The browser receives the SSE delivery path while MCP follows authorized continuations. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Console proxy](../future/go-backend-roadmap.md#console-proxy)
- Platform instructions. The scoped reader preserves recorded in-scope content and changes selection and pagination. The correction uses the shared Console path and adds no new compatibility behavior or Framework input edits. [Platform agent notes](../../../platform/AGENTS.md)

## Open Questions and Assumptions

- None.

## Verification Results

- FAIL, then PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'` — the initial sandbox run could not reach the fixture. Both signed PostgreSQL suites and the observer, permission, overflow and window cases passed with host loopback access on the corrected source.
- FAIL as expected before the correction — `go test -count=1 -v ./internal/cloudbackend -run '^TestPostgresCloudLiveDiagnosticsIsolation$'` — the added assertion showed an empty REST result for a retained session.
- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web test -- src/activity/ActivityProvider.test.tsx src/observability/ObservabilityProvider.test.tsx` — 35 tests.
- PASS — `go build -trimpath -ldflags $versionFlag -o build/loomspan-console.exe ./cmd/loomspan-console` and `go build -trimpath -ldflags $versionFlag -o build/loomspan-cloud.exe ./cmd/loomspan-cloud` — relinked both profiles against the existing frontend bundle using the standard root-POM version flag.
- FAIL, then PASS — `npm --prefix web run test:e2e -- cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts` — Console profile setup failed in the sandbox. All nine cases passed with host profile and loopback access against the relinked binary.
- PASS — `go test -count=1 -p 1 -race -v ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter -run 'Test((Postgres)?Cloud(Live|ActivityObserver)|EngineObservation|RecentActivity|SlowSubscriber|.*ExecutionActivity|.*ActivityStream)'` — scoped race check on the corrected source with the signed PostgreSQL tests confirmed to execute.
- FAIL — `go test -count=1 -p 1 -race ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` — the existing SQLite `TestApplicationHistoryStoreInvocationByteBudget` hit its write deadline. `go test -count=1 -race ./internal/cloudbackend -run '^TestApplicationHistoryStoreInvocationByteBudget$'` reproduced the timeout in isolation. The unchanged test writes directly to the invocation history store, independently of diagnostic operations. The scoped race check above exercised the ticket's affected paths.
- PASS — `go test -count=1 ./internal/cloudbackend -run '^TestApplicationHistoryStoreInvocationByteBudget$'` — the existing SQLite case passed without race instrumentation.
- PASS — `git diff --check`.
- NOT RUN — `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` — this cycle relinked both executables, verified changed frontend behavior directly, and reran the signed and concurrency fixtures. The standard build tool's full cross-project gates were outside this cycle's targeted verification.

## Residual Risks and Optional Developer Checks

- The installed-sequence invocation walkthrough, real owner deletion, and recreation across an installed Cloud deployment remain assigned to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). This cycle ran disposable fixtures.

## Disposition

- `fixes-applied`
