# PR 2.4.6 Retained Run Index Code Review — Cycle 1

## Scope and Repository State

Independent review of the complete ticket change against `faf3f45`, including unstaged and untracked code, tests, and pipeline artifacts. The reviewed paths include serving startup and shutdown, the read-only filesystem worker and projection, authenticated completion provenance, the shared trace-detail interface, and the real Java fixture. The Git index was empty. The pre-existing untracked `platform/web/debug.log` was left untouched and unread. No commit or sync was made.

[Ticket](../tickets/PR-2.4.6-index-retained-runs.md) · [Research](../research/PR-2.4.6-index-retained-runs.md) · [Implementation plan](../plans/PR-2.4.6-index-retained-runs.md) · [Testing plan](../plans/PR-2.4.6-index-retained-runs-testing.md)

## Findings

No actionable findings remain after fixes and re-review.

## Findings Resolved in This Context

### [P2] Prune paths renamed to a noncanonical spelling

- Location — `platform/internal/cloudbackend/retained_runs.go:371`.
- A case-only rename of a previously retained filename or its namespace leaves the canonical name absent from enumeration. Windows `Lstat` can still resolve that name to the renamed object, so the old hit persisted across complete periodic scans.
- `TestRetainedRunsReconcileNoncanonicalRename` reproduced both stale hits. Reconciliation now applies the existing physical spelling check when an unseen path still resolves to the expected object type. A path that cannot be verified due to an I/O error retains its prior summary.

### [P2] Wait for complete root enumeration to prune a namespace

- Location — `platform/internal/cloudbackend/retained_runs.go:321`.
- A directory can disappear after its entry is read in a partial root batch. The namespace-open path used to discard its index immediately, even when that batch ended with an enumeration error. This bypassed the plan's complete-root prerequisite for whole-namespace pruning.
- Defer namespace-wide removal to the completed root pass and verify the path then. `TestRetainedRunsDiscoveryPrunesNamespaceAfterCompleteRootPass` injects the partial batch and checks that only a subsequent complete pass drops the old hit.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Admit only eligible completed files from the initiating namespace. Log malformed evidence and preserve bytes. Use original policy across settings changes. | `ReadRetainedSummary`, `ClassifyTraceRetention`, candidate path and identity checks in `retained_runs.go` | `TestRetainedSummaryBoundaries`, `TestRetainedRunsDiscovery`, policy and file hashes in `TestPostgresRetainedRunsRealJavaIntegration` | Implemented |
| Initial hits are immediately available. A miss moves from loading to absence, with no filesystem lookup. Completion checks one file. Late or missed finalization and removals converge. | `lookup`, `snapshot`, serial discovery and refresh worker, authenticated terminal dispatch | `TestRetainedRunsInitialScan`, reconciliation and replacement tests, `TestCloudActivityObserverRetainedCompletion` and queue/epoch regressions | Implemented |
| Concurrent same-skill runs keep separate root IDs across producer and proxy replacement. | `Backend.Serve`, namespace/session/trace index, disk-only summary reads | `TestPostgresRetainedRunsRealJavaIntegration` matches two signed invoke responses to real overlapping Java traces, checks original file hashes and rebuilds before the replacement producer connects | Implemented |
| Confinement and failure handling preserve prior valid evidence during ambiguous access or interrupted walks. | Confined opens, path and descriptor identity checks, complete-root and complete-namespace reconciliation | Partial-pass, noncanonical rename, replacement, and concurrent hint regressions | Implemented |
| Keep future REST, MCP and browser operations backed by the same index and authorization contract. | Private index and locator, no new adapter or public routes | Internal serving and producer fixtures. PR 2.4.7 owns signed cross-interface lookup, authorization, and stale/unreadable outcomes. | Implemented for this ticket |

## Active Project Guardrails

- The design lens records no additional guardrails. Root `AGENTS.md` applies the Go roadmap and shared Full Cloud interface contract. PR 2.4.7 owns the common Manager-authorized operation for all three interfaces. [Retained history](../future/go-backend-roadmap.md#look-up-retained-traces) · [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces)
- `platform/AGENTS.md` requires data fidelity and in-place internal contract changes. The worker reads original retained bytes, stores a private locator, and logs shape failures without copying trace records into the diagnostic. The trace-detail scope signature and its implementations moved together. The reviewed diff leaves the Framework pin and compatibility declarations intact.

## Open Questions and Assumptions

None. The roadmap and named downstream tickets determine the interface, authorization, cleanup, and installed verification handoffs.

## Verification Results

Commands ran from `platform` except `git diff --check`.

- FAIL before fix — `go test -count=1 -v ./internal/cloudbackend -run '^TestRetainedRunsReconcileNoncanonicalRename$'` — both Windows case-only rename cases returned stale hits.
- PASS after fixes — `go test -count=1 -v ./internal/traceanalysis ./internal/cloudbackend -run 'Test(RetainedSummary|RetainedRuns|CloudActivityObserver|CloudLiveDiagnosticsProvenanceQueueBound)'` — includes both rename cases, interrupted-root pruning, and authenticated completion. The Windows sandbox denied creating a symlink and the fixture exercised the nonregular-directory case.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresRetainedRunsRealJavaIntegration|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration)$'` — all three tests ran using the checksum-verified packaged wrapper, refreshed Milestone classes and disposable loopback PostgreSQL on the Windows host.
- PASS — `go test -race -p 1 -count=1 -v ./internal/traceanalysis ./internal/cloudbackend -run 'Test(RetainedSummary|RetainedRuns|CloudActivityObserver|CloudLiveDiagnosticsProvenanceQueueBound|PostgresRetainedRunsRealJavaIntegration)'` — retained, observer, and configured Java cases ran under the race detector.
- PASS — `go test -race -p 1 -count=1 ./internal/observability ./internal/traceinventory ./internal/traceresolution` — all three shared service suites passed.
- PASS — `go run ./internal/buildtool framework-inputs verify` — verified 233 locked inputs.
- PASS — `go test ./...` — full module passed on the host with disposable PostgreSQL configured. The Java cases ran separately in the focused and race suites.
- PASS — `go run ./internal/buildtool verify` — full build gate passed, including 677 frontend tests. The exact ignored Framework output directory was restored after the strict and broad checks.
- PASS — `go build ./internal/cloudbackend` with `GOOS=linux`, `GOARCH=amd64`, and `CGO_ENABLED=0` — compiled the Linux candidate opener.
- PASS — `git diff --check`.

## Residual Risks and Optional Developer Checks

Installed shared-volume behavior belongs to PR 2.4.15, including cross-node locks, same-directory atomic rename, and retained lookup after engine pod replacement. PR 2.4.9 owns scheduled trimming and PR 2.4.13 owns removal and creation isolation at slug reuse. No optional developer checks were added for this ticket. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Installed verification](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Disposition

- `fixes-applied`. A fresh independent context must review the reconciler fixes.
