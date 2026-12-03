# Index retained runs from engine files — Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.4.6-index-retained-runs.md`
- Research `ai/thoughts/research/PR-2.4.6-index-retained-runs.md`
- Baseline `faf3f45` on cumulative `main`. Preserve the pre-existing untracked `platform/web/debug.log` without reading it.
- Give the Full Cloud Console proxy an in-memory history of finalized engine runs that can be retrieved by initiating application and caller-visible root session ID without a connection to the producer.

## Current State

`cloudconfig.EngineTraceRoot` and `application-k3s.properties` already identify the same mounted root. `PublicationZipAdapter` reserves the host-owned settings. Framework at `982497f6868dc3a2b5e12346116fca16b028afc0` creates a separate UUID for both session and trace, writes a top-level `TRACE_STARTED` and ultimately appends `TRACE_COMPLETED`. Its `DefaultExecutionTraceHandle` renames completed artifacts into the entry namespace, including some time-limited grace artifacts. `DefaultExecutionObservationHandle.publishSuccessfulTerminal` publishes a finalized catalog entry before signaling successful terminal activity, then `close` removes active registry state. Terminal SSE has the IDs and availability details. It carries no authoritative entry namespace. `diagnosticDispatcher` currently obtains that namespace from the authenticated active detail and may miss a completion after the active record is gone. `observability.Service.GetTrace` can read the authenticated single-trace finalized detail. `Backend.Serve` already owns startup and observer workers. [Research](../research/PR-2.4.6-index-retained-runs.md)

## Desired End State

The first scan begins with Go serving and exposes eligible hits as they are read. Lookup returns a copied summary for a hit, loading for a miss during initial traversal, and absence for a miss once initial discovery completes. No lookup enters the filesystem or consults the producing engine. Catalog-independent scans repair missed completions and remove stale paths. An authenticated completion can accelerate one exact-file read. Application settings changes affect later publications and leave historical eligibility grounded in each file’s terminal metadata. The summary carries the initiating namespace, both root identifiers, entry skill, start time, elapsed time, outcome and confined private file reference. [Retained lookup contract](../future/go-backend-roadmap.md#look-up-retained-traces)

## Scope

### In scope

- A bounded start/terminal projection and a confined engine trace index under the Full Cloud proxy, with process lifetime, incremental scans, completion hints and in-memory per-namespace list/lookup.
- A real pinned-engine invocation and replacement fixture, worker/filesystem tests, and provenance regressions.

### Out of scope

- Application-facing REST/MCP/browser routes, Manager access, selected-file error mapping and range transfers land together in PR 2.4.7.
- Scheduled file trimming and direct application cleanup land in PRs 2.4.9 and 2.4.13 respectively. Integrated and installed assurance belongs to PR 2.4.15.

## Active Project Guardrails

None recorded in [design-lens.md](../design-lens.md). Apply `AGENTS.md` and `platform/AGENTS.md`. Use the common authorized operation for all interfaces when PR 2.4.7 exposes history. Preserve diagnostic bytes, make any necessary internal type changes in place and retain the exact release lock. The orchestrator owns the exact-title local commit. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Impact and Risk Analysis

- Completed filenames and an `AVAILABLE` SSE hint can describe grace artifacts. An `ONERROR` run’s explicit `errored` flag can differ from what a caller infers from the outcome. Eligibility must come from the terminal record even when current settings or catalog metadata differ. File mtime, child namespace, and recorded `tracePath` cannot supply authoritative summary fields or location.
- Opening or replacing filesystem objects can race the scanner. Recheck directory and file identities across opens, distinguish a transient I/O failure from a confirmed absence or malformed boundary, and leave trace bytes alone. A scan can update one item at a time while requests continue to see a coherent snapshot per lookup.
- Full analysis or a forward read through a large file would tie reconciliation to payload size. Use bounded boundary reads and deliver detailed analysis through PR 2.4.7. Avoid pinning the observer mutex, serving loop, or runtime reload to disk I/O.

## Implementation Approach

Use one read-only worker per serving lifetime. A serial worker provides a single write order for discoveries, terminal hints and pruning. Keep filesystem handles short-lived and protect in-memory reads with a mutex never held during I/O. Start immediately, then schedule an internal 30-second delay after each pass with a cancellable wait and an injected timing seam. This is history discovery. The scheduled cleanup job retains its separate five-minute cadence. A bounded nonblocking hint queue (128 entries) processes during the wait and during discovery at scan checkpoints, at most one hint per checkpoint so sustained SSE traffic cannot starve scanning. The worker checks context between directory batches, files and bounded reads. A dropped hint, unverified hint or missing finalized name recovers on the next successful scan. [Cleanup contract](../future/go-backend-roadmap.md#trace-cleanup-job)

### Files and scan states

1. Stream `ReadDir(n)` in bounded batches at the root and one level below. Use `cloudidentity.ValidApplicationNamespace` on namespace directories. Parse the exact completed suffix and two lowercase, hyphenated UUIDs from the basename, using the same validation to construct a hint filename. Ignore active/foreign names, symlinks, and nonregular files. Follow the `packStore.openNamespace` and `readStoredPack` confinement precedent using `os.Root`, `Lstat`, opened object identity and revalidation before committing a result. Path components derive from validated namespace and identities. Store the relative locator and observed namespace-directory/file identity privately. Reopen the mounted root per pass or targeted check so remounts and replacements are observable.
2. Sample only the first physical line and last LF-terminated physical line from one descriptor via bounded reads or `ReaderAt`. Reuse the canonical parser’s 1 MiB physical-record bound and exact decimal-epoch parser in `traceanalysis`. Use at most a first-record window and a tail window with space for neighboring delimiter evidence. Require the final LF produced by the writer and the actual final record. A malformed tail or trailing extra record cannot be bypassed by finding an earlier completion. Use a narrow JSON envelope projection, with canonical record types, both matching root IDs, exact entry namespace, nonblank root skill, valid timestamps, named terminal `outcome` (`SUCCEEDED`, `FAILED`, `ABORTED`), explicit boolean `errored`, and exact `ALWAYS`, `ONERROR`, or `NEVER`. Calculate elapsed from the endpoint timestamps with nanosecond precision and reject inverted or unrepresentable duration. The mounted layout supplies the path. Mid-file frames and payloads are loaded only for selected analysis later. Compare descriptor metadata and path identity before and after sampling to avoid admitting a replacement or moving writer as the prior file.
3. Eligible entries are `ALWAYS` and `ONERROR` with `errored: true`. Skip the other policies without a malformed diagnostic. Log invalid candidate boundaries with structured `namespace`, `filename` and a stable reason, then continue. Avoid logging raw records. Log unexpected I/O failures separately. Initial root open/enumeration failure is incomplete and retries while retaining previously indexed hits. After a root enumeration reaches EOF, mark initial traversal complete after all enumerated namespaces have been attempted. Log and retry individually failed namespaces without holding every other application in loading. A later partial pass never restarts initial loading. A confirmed absent namespace/file or invalid observed candidate removes affected entries. Uncertain root, namespace or file access preserves previously known entries in that scope. Reconcile current folder identity when it changes during the sweep and preserve uncertain entries until a later successful observation.
4. Keep an index keyed by namespace and root session ID with candidate trace identity. The canonical producer writes exactly one trace per root session. Treat two different eligible files claiming the same root session in one namespace as ambiguous and serve neither during the conflict. Track by exact file candidate so later reconciliation of one file restores the remaining unique candidate without deleting it by session ID alone. Maintain pass-local seen evidence, or equivalent pass marks, including any successful targeted insert during the sweep. Prune only unseen candidates from a fully enumerated and still-current namespace or a namespace confirmed absent by a completed root enumeration and a current path check. Never remove a candidate merely because the walker took its directory position before a hint added it. Do not publish a result observed from a superseded pathname. Return a detached per-namespace snapshot with a loading bit and lookup hit/loading/absent status. Expose only a relative opaque locator for later confined opens. Use deterministic list order based on most recent start then root session ID as an internal default.

### Completion integration and later owners

- Capture hints at the validated `TRACE_COMPLETED` disposition in `diagnosticDispatcher.run`. Use exact cached or authenticated active `(sessionId, traceId)` provenance when present. If scope is unresolved, use the same engine's authenticated, size- and deadline-bounded `/traces/{traceId}` detail to prove both IDs and canonical `EntryNamespace`. Use the remaining dispatcher deadline after an active lookup miss. If the lookup exhausts that budget, periodic discovery repairs the missed hint. Catalog provenance locates the file. File evidence determines index eligibility and active evidence continues to govern live relay visibility. Use only the single-trace endpoint for the fallback and no hint for `EXECUTION_OBSERVATION_ENDED`. Recheck selected target, watch epoch and context after upstream work. Enqueue without I/O, blocking, or a per-event goroutine. The hint consumer opens only the indicated namespace and exact completed filename.
- Generalize `observability.Service.GetTrace` in place to accept the existing observation-scope interface and use `ObservationAddress`, `ObservationScopeID`, `Upstream` and `RequireCurrent`. Both `target.Scope` and `diagnosticEngineRead` implement it already. Update the catalog interfaces/fakes in `traceinventory` and `traceresolution` together with the method. Preserve Console-only output and error behavior. The Cloud dispatcher must explicitly match the returned session ID even though the service already checks the requested trace ID.
- PR 2.4.7 consumes one shared namespace-scoped snapshot/lookup after checking current Manager permission. It owns REST, MCP and browser parity, confined selected-file opening, original-byte ranges, and distinguishing absent paths from existing unreadable bytes/analysis. Use the stored directory/file identities so an old locator never opens replacement evidence. An indexed file corrupted in place remains a listed hit until a scan rejects its changed boundaries or an authorized operation reports unreadable analysis. Location stays internal and the manual-upload evidence source stays distinct. The affected checks are loading/hit/miss in all three interfaces, stale-open messages, unreadable inspection and raw-byte parity.
- PR 2.4.9 uses the same terminal eligibility classifier when selecting trim candidates and owns creation-bound removal/measurement. Ordinary prune converges on removed files. PR 2.4.13 removes the old namespace tree after drain or confirmed engine exit, then must synchronously invalidate that namespace’s history before deleting the application row and releasing the slug. Serialize invalidation and acknowledge it through the scan owner, or bind commits to a namespace invalidation generation, so a paused old read cannot repopulate its entries. Ensure an old authorized locator or queued event cannot open old or replacement bytes using a stale summary. The files contain no Cloud creation UUID. PR 2.4.13 owns the running deletion/recreation test with an identical relative filename plus late history work. In this ticket verify that an in-flight disk observation of a replaced namespace cannot publish its old file and the next scan discovers the replacement. [Deletion sequence](../future/go-backend-roadmap.md#application-permissions) · [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md)

## Phase 1 — Boundary projection and discovery

### Changes

- [x] `platform/internal/traceanalysis/retained_summary.go` — add the bounded start/terminal projection and reusable terminal-policy classification alongside `parser.go`. Return diagnosed malformed-boundary results separately from I/O errors and known ineligibility.
- [x] `platform/internal/cloudbackend/retained_runs.go` — implement the confined scan, worker, summary snapshot/lookup and single-file refresh. Use isolated progress and timing seams in tests. No application DB query in the worker.
- [x] `platform/internal/traceanalysis/retained_summary_test.go` and `platform/internal/cloudbackend/retained_runs_test.go` — prove bounded reads, candidate admission, incremental loading and repair, exact refresh confinement and interrupted/replaced directory handling.

### Automated verification

- [x] From `platform`, `go test -count=1 -v ./internal/traceanalysis ./internal/cloudbackend -run 'Test(RetainedSummary|RetainedRuns)'` passes with the listed worker and projection cases executed.

### Optional developer checks

None.

## Phase 2 — Serving lifecycle, completion and producer verification

### Changes

- [x] `platform/internal/cloudbackend/backend.go`, `startup.go`, `server.go` — give the Console proxy a serving-lifetime index and wire it as a joined `Backend.Serve` worker before the engine observer starts. Add the disposable `StartupDependencies.EngineTraceRoot` override and default to `cloudconfig.EngineTraceRoot`. Prepare the index once per serving lifetime, independently of runtime config reload, readiness and engine connection.
- [x] `platform/internal/cloudbackend/engine_observation.go` and `live_diagnostics_provenance.go` — pass the nonblocking index hint sink into the observer/dispatcher and implement terminal-only provenance as above. Preserve watch/cursor and permission behavior.
- [x] `platform/internal/observability/service.go`, `platform/internal/traceinventory/service.go`, `platform/internal/traceresolution/service.go` and their corresponding fakes — update the existing trace-detail contract in place with the shared observation scope.
- [x] `platform/internal/cloudbackend/engine_observation_test.go` and `retained_runs_integration_test.go` — exercise authorized terminal provenance, normal `Serve` lifecycle and real local concurrent invokes with views off. Adapt `staging_java_integration_test.go`'s `launchStageJava` helper and its existing callers as needed for an explicit trace root and a stop/wait handle shared by the replacement test.

### Automated verification

- [x] From `platform`, `go test -count=1 -v ./internal/cloudbackend -run 'Test(CloudActivityObserver|PostgresRetainedRunsRealJavaIntegration)'` exercises fake-engine provenance and the pinned local Java fixture with disposable Postgres. Required fixture tests execute without skips.
- [x] Run strict pinned inputs, full safe Go/build verification and scoped race commands from the [Testing Plan](PR-2.4.6-index-retained-runs-testing.md).

### Optional developer checks

None for this ticket. PR 2.4.15 owns integrated authorized lookup and installed retained lookup after engine replacement, atomic rename and cross-node locks on the designated RWX deployment. Local producer/worker evidence supplies the component prerequisite. [Phase completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)

## Test Strategy

Use controlled files to hit retention, malformed data, timing, scope and restart edges. Test the real observer with authenticated fake-engine responses and instrument the filesystem candidate reader to count exactly what a hint touches. Run signed concurrent Go REST invokes against the pinned local Java engine and check the internal scoped results across process replacement. Run read-only filesystem, lifecycle and network races with the Windows development compiler. [Testing Plan](PR-2.4.6-index-retained-runs-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Two namespaces, completed/active/grace/malformed files, logged and preserved malformed file, setting change | `ReadRetainedSummary`, recorded terminal classification, scoped filesystem traversal | `TestRetainedSummaryBoundaries`, `TestRetainedRunsDiscovery`, `TestPostgresRetainedRunsRealJavaIntegration` |
| Initial hit/loading/absence, event-only discovery, late rename, missed event and removal | Disk-independent lookup, incremental scan and pass reconciliation, verified targeted hint fan-in | `TestRetainedRunsInitialScan`, `TestRetainedRunsReconcile`, `TestCloudActivityObserverRetainedCompletion` |
| Concurrent same-skill roots and shared disk after proxy/engine replacement | Scoped root-session key, per-serving-lifetime index, no producer dependency for reads | `TestPostgresRetainedRunsRealJavaIntegration` |

## Risks and Rollback/Recovery

The scanner owns only volatile memory. If Go or the engine exits, the next serving instance rebuilds from durable files. A failed mount or transient access error is retried without blocking listener readiness. File corruption remains available for operator investigation. Rolling back this reader discards its index state, with no migration or filesystem write to undo. Installed storage guarantees are checked by the designated Phase 4 verification owner.

## Implementation Notes

- Exact completion hints check the physical filename and entry directory spelling on Windows. The Windows filesystem can resolve alternate spellings that discovery rejects during directory enumeration.
- A replacement file is moved into place during the read in the filesystem test. Windows denied moving a directory with an open child even on the host, so that branch substitutes a second physical directory's identity at the namespace recheck, then swaps the directories once the scanner releases its handles. The lock and atomic rename checks on the installed volume remain with PR 2.4.15.

## References

- [Ticket](../tickets/PR-2.4.6-index-retained-runs.md) · [Research](../research/PR-2.4.6-index-retained-runs.md) · [Testing plan](PR-2.4.6-index-retained-runs-testing.md)
- [Retained lookup](../future/go-backend-roadmap.md#look-up-retained-traces) · [Java writer](../future/java-execution-engine-roadmap.md#application-diagnostics-and-retained-traces) · [Shared storage](../future/roadmap.md#durable-execution-traces)
- [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md) · [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md)
- [PR 2.4.7](../tickets/PR-2.4.7-inspect-retained-runs.md) · [PR 2.4.9](../tickets/PR-2.4.9-run-retention-passes.md) · [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md) · [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
