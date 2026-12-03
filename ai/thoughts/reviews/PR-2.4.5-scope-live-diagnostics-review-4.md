# PR 2.4.5 Code Review — Cycle 4

## Scope and Repository State

Reviewed the complete ticket change against clean baseline `6591d46`, including the tracked working-tree diff, the untracked implementation and fixtures, and the ticket, research and test and implementation plans. The index had no changes. The review followed the REST and HTTP MCP admission paths, the browser routes and stream handling, the authenticated engine observer, and the shared standalone live buffer and views. Earlier review artifacts were excluded. The untracked `platform/web/debug.log` has unconfirmed provenance and was excluded and preserved. Work remained local and unstaged.

## Findings

No remaining actionable findings.

## Findings Resolved in This Context

### [P2] Report failed subscription verification as temporary unavailability

- Location: `platform/internal/cloudbackend/live_diagnostics_rest.go:224` and `platform/web/src/activity/ActivityProvider.tsx:214`.
- Scenario: The current-role lookup fails while an authorized Manager has a relay open, for example when the database briefly cannot complete the query. The pre-fix watcher reduced lookup failure and confirmed denial to the same Boolean, and the terminal frame said access ended in either case.
- Impact: The browser showed an access-denied message and stopped automatically reconnecting after a transient failure. The platform did not record why the affected relay closed.
- Evidence: The held-role-check fixture lets the same viewer and its peer receive frames during the check, then returns a database error for only that viewer. The newly added browser regression initially failed because the activity provider did not recognize the temporary failure terminal fact. The Cloud API availability contract requires a temporary-unavailability outcome and logging for required read failures. The subscription contract requires the affected relay to close. [Cloud API availability](../future/go-backend-roadmap.md#go-backend-components) · [Application permissions](../future/go-backend-roadmap.md#application-permissions)
- Fix: Preserve the check error through relay teardown, log a database reason for verification failure and emit an application-safe temporary-unavailability fact. The browser uses its existing backoff and its last delivered app cursor to reopen with fresh authorization. Confirmed denials keep the access-lost result. The Go regression checks the affected relay's terminal fact and closure, the platform log and continued peer delivery. The Chromium fixture checks that the affected tab reopens and its peer retains its original relay.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| REST, browser and MCP show A's execution and activity facts without exposing B or unverified events, including after refresh and paging | `live_diagnostics.go` filters by root entry namespace before storing scoped paging and activity state. `live_diagnostics_provenance.go` validates exact session and trace under a current observation. The browser and MCP use app-scoped endpoints and operations. | `TestPostgresCloudLiveDiagnosticsIsolation`, `TestCloudActivityObserverProvenanceAndReconnect`, `TestCloudLiveDiagnosticsExpiredActiveContinuation`, the Cloud navigation Chromium fixture and the application tool schema fixture. | Implemented |
| Live interval reload, revocation, unavailable checks and namespace recreation affect the correct viewer | `startup.go` publishes the interval and notification together. `live_diagnostics_rest.go` rechecks each viewer outside the write loop and classifies failures without disclosing backend errors. | `TestCloudLiveDiagnosticsReloadSchedule`, `TestPostgresCloudLiveDiagnosticsPermissions` and `TestCloudLiveRelayReloadAndOverflow`. Browser verification exercises a temporary check failure and fresh admission. | Implemented |
| One slow tab resynchronizes while its peer continues. Upstream loss and resume leave a gap and skip outage replay | `live.Service` applies ring and subscriber bounds. `live.Window` anchors gap facts to its scoped position. The observer takes a fresh watermark when reopening upstream. The browser uses scoped recent recovery and preserves the gaps. | `TestCloudLiveRelayReloadAndOverflow`, `TestCloudActivityObserverProvenanceAndReconnect`, the Cloud two-tab Chromium case and activity-provider regression tests. | Implemented |
| Standalone retains its local routes, module views and transient target replay | `browserapi`, `target.Scope` and the browser adapters retain paired transport, target authority and shared contracts. | Go live, browser API, MCP and Console tests, and Chromium `activity-stream.spec.ts` and `live-executions.spec.ts`. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- Shared Cloud application authorization covers REST, browser and MCP. The browser relay uses the existing SSE framing alongside ordinary scoped REST and MCP reads. Diagnostic payload content is preserved under the platform fidelity instructions and access is scoped before publication. Pinned Framework inputs and the release compatibility version are used as checked in. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Platform instructions](../../../platform/AGENTS.md)

## Open Questions and Assumptions

None.

## Verification Results

- FAIL (expected regression before fix) — `npm --prefix web test -- src/activity/ActivityProvider.test.tsx -t 'reopens after the server temporarily cannot verify access'` — no reconnect was initiated for the temporary failure fact.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web test -- src/activity/ActivityProvider.test.tsx src/observability/ObservabilityProvider.test.tsx` — 36 focused frontend tests on the fixed tree.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver|CloudMCPApplicationToolSchemasIntegration)'` — both signed PostgreSQL fixtures and the affected diagnostics and schema cases executed and passed on the fixed tree.
- FAIL (environmental, before repeat) — `go test ./...` — the pre-existing ignored `.framework-inputs/target` directory was included in the Framework input scan by the package smoke test. The repeat used a temporary sibling hold and restored the exact directory.
- PASS — `go run ./internal/buildtool framework-inputs verify` — 233 pinned files verified with the ignored directory temporarily held outside the scanned tree.
- FAIL — `go run ./internal/buildtool build` — the full frontend and asset gates passed, including 676 frontend tests. The Go phase passed every package except `internal/cloudbackend`, where `TestInvokePlacementIntegration` observed one extra TLS handshake in its ambiguity fixture. The Framework input smoke test passed in this run.
- FAIL — `go test -count=3 -v ./internal/cloudbackend -run '^TestInvokePlacementIntegration$'` — two passed, one reproduced the extra TLS handshake. Its third run had the expected invocation response and request count.
- PASS — `go test -count=10 -v ./internal/cloudbackend -run '^TestInvokePlacementIntegration$'` in a disposable source archive of `6591d46` — the failure did not recur in these repetitions. The orchestrator reported the same handshake-count failure during PR 2.4.4 verification before live diagnostics landed. The fixture increments its counter for every TLS connection to the engine listener in `invocation_integration_test.go:136`. After reconnection, the existing publication recovery worker's `restore` also probes the same authenticated engine via `publication_recovery.go:144` and `engine_observation.go:248`. The counter can therefore include a recovery connection unrelated to the invocation being asserted. The recorded failures preserved the expected invocation response and count.
- PASS — `go test -p=1 ./...` — the serial repeat passed the full Go module suite, including invocation placement, the signed Cloud package and the Windows installer tests. The Framework input directory was restored after the command.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test(PostgresCloudLiveDiagnostics|CloudLiveDiagnostics|CloudLiveRelay|CloudActivityObserver|CloudMCPApplicationToolSchemasIntegration)'` and `go test -race ./internal/live ./internal/browserapi ./internal/mcpadapter` — the signed diagnostics, shared live buffer, browser API and MCP package checks passed.
- PASS — `go build -trimpath -ldflags '-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/loomspan-console.exe ./cmd/loomspan-console` and `go build -trimpath -ldflags '-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/loomspan-cloud.exe ./cmd/loomspan-cloud` — both profiles linked from the current verified embedded asset manifest.
- PASS — `npm --prefix web run test:e2e -- cloud-live-diagnostics.spec.ts activity-stream.spec.ts live-executions.spec.ts` — all nine cases passed against the relinked executable.
- NOT RUN — `go run ./internal/buildtool build-cloud` — reused the common frontend and asset phases of `build` and ran the same versioned Full Cloud link directly. The broad test outcome is tracked above.

Commands ran from `platform` with pinned frontend tooling, disposable loopback PostgreSQL, and scoped host access for local sockets, Chromium, Windows filesystem checks and the race compiler. The fixture remains up.

## Residual Risks and Optional Developer Checks

- Real deletion and recreation on the installed stack and the invocation-to-retained-run walkthrough belong to PR 2.4.15. The current review covers the corresponding local PostgreSQL state transitions. [Phase 4 closeout ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
- No optional developer checks for this ticket.

## Disposition

- `fixes-applied`. This context changed the relay behavior, regression fixtures and implementation plan. The final internal review found no additional actionable findings. A fresh Step 5 context must review the fixes.
