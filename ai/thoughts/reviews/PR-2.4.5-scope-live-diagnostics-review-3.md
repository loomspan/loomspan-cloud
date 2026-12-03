# PR 2.4.5 Code Review — Cycle 3

## Scope and Repository State

Reviewed the staged, unstaged, and new ticket files against `6591d46`, including the signed Cloud admission, engine observation and provenance, application windows and relay, REST and MCP projections, browser integration and standalone reuse. Used the ticket, research, both plans, Phase 4 and the linked contracts. Other review artifacts and generated browser logs were outside the review scope.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Bound replay work while opening a shared Cloud relay

- Location `platform/internal/live/service.go:923` and `platform/internal/cloudbackend/live_diagnostics_rest.go:174`.
- Scenario. Open a diagnostics relay for an application with a full retained window and an empty or early checkpoint. The previous loop repeatedly encoded each candidate suffix while trimming the replay to 256 frames and 1 MiB. The ordinary publish path also encoded the same accepted item for every subscriber.
- Impact. Relay admission holds the shared Cloud diagnostics lock across replay registration. Work proportional to many overlapping suffixes delays publishing to other viewers and namespaces, runs before the response write deadline and can compound across reconnects. Repeated encoding for live fan-out further increases lock hold as the viewer count grows.
- Evidence. A 2,048-item window of small frames could enter the encoding loop more than two million times before reaching the frame limit. Each item already has its encoded size available in the retained cursor map. The full-window regression checks that admission allocates only a bounded number of times, signals overflow and accepts a reopen at the current checkpoint.
- Fix. Select the eligible suffix backwards within one frame/byte budget and use the retained encoded lengths for replay and live fan-out. The existing atomic registration, queue accounting and overflow behavior continue through the same shared service.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Isolate active list, detail, events, checkpoints, replay and continuations for a Manager's namespace across REST, browser and MCP | `live_diagnostics.go`, `live_diagnostics_provenance.go`, `mcp_live_diagnostics.go`, `CloudLiveDiagnosticsRoute.tsx` | Signed `TestPostgresCloudLiveDiagnosticsIsolation` verifies interleaved app data, protected cursor handling, byte-capped MCP pages, ordinary admission and missing/foreign detail equivalence. `TestCloudActivityObserverProvenanceAndReconnect` covers authenticated exact-pair attribution, unknown events and observation replacement. Cloud Chromium covers app navigation, list paging and detail. | Implemented |
| Current permission on reads, continuations, opens and reopens. Reload and repeat checks per relay while delivery continues | `live_diagnostics_rest.go`, `startup.go`, `mcp_live_diagnostics.go` | Signed `TestPostgresCloudLiveDiagnosticsPermissions` exercises live config reload, removal, same-namespace recreation with a new creation ID and absence. `TestCloudLiveRelayReloadAndOverflow` verifies gated and failed checks with peer delivery. | Implemented |
| Recover from one slow viewer using a recent scoped checkpoint and refreshed views | `live/service.go`, `live/window.go`, `live_diagnostics_rest.go`, `ActivityProvider.tsx` | Shared full-window regression, deterministic blocked writer with healthy peer, scoped replay and two-tab Chromium with one automatic recovery. | Implemented |
| Persist both outage notices and skip engine outage replay | `engine_observation.go`, `live/window.go`, `activity/reducer.ts`, `ActivityNarrative.tsx` | Observer records the next upstream cursor. Browser test asserts both notices and their retained timeline gap after later activity. | Implemented |
| Preserve standalone enabled diagnostic modules, paired access and replay | Shared activity/observability layers, standalone target adapter and views | Shared Go, browser API and MCP suites plus paired Chromium activity and live executions. | Implemented |

## Active Project Guardrails

- Shared application operation and admission rules apply across the three interfaces. MCP reads recent activity in pages under the explicit V1 Console proxy behavior. Unverified or out-of-scope events are excluded upstream of application state, while accepted observation content is preserved. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Console proxy](../future/go-backend-roadmap.md#console-proxy) · [Platform agent notes](../../../platform/AGENTS.md)
- Current Manager checks govern namespace continuity after recreation and ordinary requests retain admission through completion. [Application permissions](../future/go-backend-roadmap.md#application-permissions)
- The design lens records no active guardrails. [Design lens](../design-lens.md)

## Open Questions and Assumptions

- None.

## Verification Results

- PASS — `go test -count=1 ./internal/live -run TestSubscribe` — includes the full retained Window regression.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'` — both runs executed the signed PostgreSQL cases and controlled Cloud fixtures.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver)'` — rerun after the fix with the signed PostgreSQL cases confirmed.
- PASS — `go test -race -count=1 ./internal/live ./internal/browserapi ./internal/mcpadapter` — rerun after the fix.
- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web test` — 675 tests. The fix was confined to Go.
- FAIL — `go test ./...` — unrelated installer fixtures ran out of disk space, the package-version test encountered the pre-existing ignored Framework `target` directory, and the Cloud HTTP deadline test observed cancellation during concurrent load. The affected Go packages other than `cloudbackend` passed in this run, and the signed diagnostics suite subsequently passed in `cloudbackend`.
- PASS — `go test -count=1 ./internal/cloudbackend -run '^TestStreamFlushAndUnboundedWriteDeadline$'` — isolated rerun passed.
- PASS — `go run ./internal/buildtool framework-inputs verify` and `go test ./internal/buildtool` — verified 233 pinned files and reran the build-tool package while holding the existing ignored directory outside the scan. Restored the directory afterwards.
- PASS — `go build -trimpath -ldflags '-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/loomspan-console.exe ./cmd/loomspan-console`.
- FAIL — `go build -trimpath -ldflags '-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/loomspan-cloud.exe ./cmd/loomspan-cloud` — Windows memory allocation limit. The restricted `-p 2` retry also hit temporary disk exhaustion.
- PASS — `go build -p 2 -trimpath -ldflags '-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/loomspan-cloud.exe ./cmd/loomspan-cloud` — relinked with the existing host build cache and reduced parallelism. Both relinked binaries report the pinned version when run with `--version`.
- FAIL — `npm --prefix web run test:e2e -- cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts` — the initial pre-fix run passed all nine cases. The first post-fix run passed eight and hit an aborted page navigation in the standalone transient reconnect case before it reached the feature.
- PASS — `npm --prefix web run test:e2e -- --workers=1 cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts` — all nine passed against the rebuilt Console.
- PASS — `git diff --check 6591d46`.
- NOT RUN — `go test -race ./internal/cloudbackend ./internal/live ./internal/browserapi ./internal/mcpadapter` — the signed diagnostics race selection covers the changed Cloud paths and the complete shared packages ran under race mode. Unrelated Cloud tests lacked whole-package race verification in this cycle.
- NOT RUN — `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` — the Go-only fix used the verified embedded frontend with exact-version native relinks. Frontend typechecking, all frontend tests, pinned-input verification, and real Chromium were run independently. The whole canonical build sequence still requires enough disk for its installer fixtures.

## Residual Risks and Optional Developer Checks

- Real owner deletion and recreation during live streaming is assigned to the phase-close ticket. The signed test in this change uses actual disposable database row transitions and scoped HTTP relays. [Phase close](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
- The unrelated installer cases need more free disk for a fresh full-module pass. Their failure occurred in commands and temporary files outside the diagnostics paths. The signed diagnostics, shared Go code, both linked profiles, and Chromium supplied the ticket's verification in this cycle.

## Disposition

- `fixes-applied`. Run a fresh independent Step 5 review of the cumulative change.
