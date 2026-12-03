# PR 2.4.6 Code Review — Cycle 2

## Scope and Repository State

Compared the cumulative checkout with `faf3f45`. Reviewed the tracked Go and ticket diff, the new scanner, platform-specific file openers and boundary projection, and their worker, observer, and real-engine tests. Read the ticket, research, implementation plan, testing plan, and governing contracts. There were no staged changes. Preserved the unrelated `platform/web/debug.log` without reading it.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle only added the review record.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executed test evidence | Result |
| --- | --- | --- | --- |
| Index only eligible completed files across namespaces, preserve and diagnose malformed evidence, and honor the original run policy | The retained worker scopes canonical names under the engine mount. `ReadRetainedSummary` verifies the root identities, samples bounded first and terminal records, and uses terminal policy and the explicit error flag. Diagnostics omit the raw records. | `TestRetainedSummaryBoundaries`, `TestRetainedRunsDiscovery`, `TestPostgresRetainedRunsRealJavaIntegration` | Implemented |
| Serve indexed hits during startup, report loading on an initial miss, and report absence after traversal. Converge on affected-only hints, late finalization, missing hints, and disappearance. | `retainedRuns.lookup` uses only memory. The serving worker discovers incrementally, verifies one exact candidate per completion hint, and reconciles proven removals in a periodic pass. The dispatcher requires active or authenticated finalized provenance and rechecks the selected engine and watch epoch. | `TestRetainedRunsInitialScan`, `TestRetainedRunsDiscoveryPartialPass`, `TestRetainedRunsDiscoveryPrunesNamespaceAfterCompleteRootPass`, `TestRetainedRunsReconcile` and its concurrency, replacement, canonical-path, and saturation cases, `TestCloudActivityObserverRetainedCompletion` | Implemented |
| Distinguish concurrent calls to one skill and rebuild the same history after Go and Java replacement | The serving lifetime owns the index. Each summary is scoped by entry namespace and root session ID, with separate trace identity and an internal file locator. Index readiness is independent of initial discovery and the observer connection. | `TestPostgresRetainedRunsRealJavaIntegration` used distinct IDs from signed REST responses with views off, verified overlapping trace times and original bytes, changed the saved policy to `NEVER`, and matched both prior summaries on a fresh proxy before connecting it to the replacement engine. It also exercised shutdown during a paused scan. | Implemented |
| Maintain the shared observation contract and preserve live relay ownership | `Service.GetTrace` uses `ExecutionObservation` in place, with all catalog interface implementations updated. Finalized detail can locate one trace for indexing while active provenance continues governing live publishing. | Observer provenance, reconnect and queue tests, shared-service race checks, and the related Go package regression suite | Implemented |

## Active Project Guardrails

- The [design lens](../design-lens.md) records no active project-specific guardrails. [Platform instructions](../../../platform/AGENTS.md) apply. The scanner performs read-only discovery, leaves diagnostic bytes in place, and holds neither its index mutex nor the observer mutex during filesystem I/O. The shared observation contract changed in place, and the pinned Framework release is unchanged.
- The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [retained lookup rules](../future/go-backend-roadmap.md#look-up-retained-traces) govern the common authorized operation. [PR 2.4.7](../tickets/PR-2.4.7-inspect-retained-runs.md) owns authorized REST, MCP, and browser delivery, including stale-file and unreadable errors.

## Open Questions and Assumptions

None. The Java 21 fixture used the exact Framework commit and the version from the locked POM. The wrapper SHA-256 matched its pinned metadata.

## Verification Results

Go commands ran from `platform`. The signed Java tests used the prepared disposable PostgreSQL fixture and the verified staged wrapper. Race checks used the local MinGW compiler with cgo enabled.

- PASS — `go test -count=1 -v ./internal/traceanalysis -run '^TestRetainedSummary'`
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(RetainedRuns|CloudActivityObserver|CloudLiveDiagnosticsProvenanceQueueBound)'` — the sandbox exercised the nonregular-file fallback when symlink creation was denied.
- FAIL — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresRetainedRunsRealJavaIntegration|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration)$'` — the sandbox could not reach the prepared loopback PostgreSQL listener.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresRetainedRunsRealJavaIntegration|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration)$'` — all three cases executed on the host.
- PASS — `go test -race -p 1 -count=1 -v ./internal/traceanalysis ./internal/cloudbackend -run 'Test(RetainedSummary|RetainedRuns|CloudActivityObserver|CloudLiveDiagnosticsProvenanceQueueBound|PostgresRetainedRunsRealJavaIntegration)'` — executed the signed producer case and symlink coverage on the host.
- PASS — `go test -race -p 1 -count=1 ./internal/observability ./internal/traceinventory ./internal/traceresolution`
- PASS — `go test -count=1 ./internal/applicationclient ./internal/observability ./internal/traceinventory ./internal/traceresolution ./internal/browserapi ./internal/mcpadapter ./internal/console`
- PASS — `go build ./internal/cloudbackend` with `GOOS=linux` and `CGO_ENABLED=0` — compiled the Unix file opener and serving code for the deployment OS.
- PASS — `git diff --check faf3f45`
- NOT RUN — `go run ./internal/buildtool framework-inputs verify`, `go test ./...`, and `go run ./internal/buildtool verify` — broad gates are recorded by Step 4. This cycle reran the acceptance fixtures and related regressions with no implementation edits.

## Residual Risks and Optional Developer Checks

PR 2.4.7 owns cross-interface authorization, loading, stale selection, unreadable details and raw download. PR 2.4.9 owns quota trimming using the same terminal evidence. PR 2.4.13 owns synchronous invalidation and isolation during slug reuse. PR 2.4.15 owns phase-close integration and the installed shared-volume checks for cross-node locking, same-directory atomic rename, and retained history after engine pod replacement. The local producer fixture exercises replacement on its shared temporary root. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)

## Disposition

`clean`
