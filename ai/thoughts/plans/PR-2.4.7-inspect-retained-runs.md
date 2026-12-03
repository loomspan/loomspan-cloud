# Retained run inspection implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.4.7-inspect-retained-runs.md`
- Research `ai/thoughts/research/PR-2.4.7-inspect-retained-runs.md`
- Baseline `e358c57`. The untracked `platform/web/debug.log` is unrelated developer work. Preserve it unread.
- A Manager can use the caller's root session ID to find one retained run in its initiating application, inspect it through shared trace analysis, and download the exact original even after the engine is replaced.

## Current State

`retainedRuns.lookup` and `snapshot` in `platform/internal/cloudbackend/retained_runs.go` publish incremental, authorized-operation-independent inventory and retain private location and file identities. The worker validates boundary records only. `Backend.Serve` starts it independently of runtime readiness and the engine. `ApplicationOperations.RequireApplication` checks the current signed caller's role. Saved uploads already use the Console processor, query service, REST attachment writer, original-byte MCP range reader, and shared Explorer. Their persistent selector is a destination and opaque `uploadId`. Cloud browser navigation has Trace Storage and live diagnostics, and historical Run History is missing.

## Desired End State

| State after current Manager admission | REST | MCP and browser |
| --- | --- | --- |
| Collection | `GET /api/cloud/v1/applications/{applicationId}/runs` returns `{runs, loading}` with indexed item summaries even during rebuild | The retained trace list and Run History report loading and allow users to open indexed hits |
| Exact hit | `GET /runs/{sessionId}` opens the run and returns its indexed facts plus the shared analysis summary | An exact MCP list lookup returns the retained trace ID. Browser links or pasted root session IDs open the exact run |
| Initial miss | `503` and `RUN_HISTORY_LOADING` with “Run history is still loading. Try again shortly.” | Structured tool failure and the same UI message with a retry |
| Definitive miss | `404` and `NOT_FOUND` with “No retained trace found for this session.” | Same structured outcome and UI message |
| Listed identity disappeared or was replaced | `404` and `TRACE_NO_LONGER_AVAILABLE` with “This trace is no longer available.” | Same outcome on open or download. The stale summary remains until reconciled |
| Original exists and cannot be read or parsed | `trace_unreadable` with “This trace could not be read.” Use `422` for inspection/read failure of the selected existing trace | Same code in the MCP tool envelope and message in the browser. Parser errors leave raw bytes downloadable |

The last three route suffixes are under the same application base. `GET /runs/{sessionId}/raw` returns a no-store NDJSON attachment. The analysis route is `POST /runs/{sessionId}/analysis/{operation}`, with the existing operations and response shapes. Authorization precedes index access, file I/O, analysis selectors, and continuation decoding. Usual application errors take precedence. Only already admitted work and deletion may proceed during `Deleting`. [Run history contract](../future/go-backend-roadmap.md#look-up-retained-traces) · [Authorization and lifecycle](../future/go-backend-roadmap.md#application-permissions) · [Phase 3 wire conventions](../future/phase-3-api.md#reading-the-tables)

## Scope

### In scope

- Signed application list/lookup/inspection, shared trace analysis, raw stream and bounded original-byte ranges across the ticket's three interfaces.
- Run History list, session ID entry and deep links, current-access gating, retryable history states, exact download, and reuse of the diagnostic views.
- Source-qualified ownership and selector/cursor validation, including same trace ID across retained and saved evidence.

### Out of scope

- Retention execution and pack/history cleanup belong to PR 2.4.8 and PR 2.4.9. Deletion, invalidation before namespace release, and recreation belong to PR 2.4.13. Phase-close evidence belongs to PR 2.4.15.
- Public invocation responses, Java writers, console compatibility version, deployment shape, and external walkthroughs are outside this ticket. No compatibility shims. Use the exact-title local ticket commit through the orchestrator. No sync.

## Active Project Guardrails

None in the design lens. `platform/AGENTS.md` requires content fidelity and atomic changes to in-repo contracts. Use current role and scope enforcement and preserve original bytes. Keep saved and transient evidence in their existing stores and workflows. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Durable traces](../future/roadmap.md#durable-execution-traces)

## Impact and Risk Analysis

- An index hit proves where the observed file was. It does not authorize the current request or establish that the indexed identity remains present. Treat missing/replaced identities differently from read failure on the same regular file. Reject substitutions, symlinks, case aliases and nonregular entries.
- Opening an already parsed artifact or accepting a token as authority can leak bytes after revocation or scope changes. Resolve a fresh authorized selection before using cache, cursors, or content references. Include the current application creation in retained cursor/snapshot identity and keep source and selectors in each token binding.
- A source error after response headers cannot become structured JSON in that response. The shared attachment writer remains the response path. Prepare the retained HTTP body before committing headers to cover source failures even after a successfully read prefix. The mounted workspace's real capacity and request cancellation bound local work. The separate MCP path reads only the requested range.
- Invalidating an application namespace before releasing its slug is necessary for downstream deletion even when stale private index entries cannot directly open replacement file identities. Carry the predecessor's synchronous invalidation and race check into PR 2.4.13. [PR 2.4.6 handoff](PR-2.4.6-index-retained-runs.md) · [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md)

## Implementation Approach

Use a shared Cloud retained operations boundary on the serving backend. After current Manager authorization, list looks at `snapshot`, REST/browser exact detail and raw use root `sessionId`, and retained MCP detail/range use the `traceId` provided by a retained list lookup in the same application. MCP lists use exactly one source, `RETAINED_RUN` or `SAVED_UPLOAD`. A retained list optionally accepts the existing `sessionId`; an exact lookup calls `lookup`, surfaces loading or missing as errors, and returns its indexed summary and retained trace ID on a hit. Collection paging uses the existing bounded MCP page size/admission and anchor continuation. Bind source, app creation, namespace and applicable filter/page shape. Keep collection order from `snapshot`. Retained exact lookup yields at most one item and has no continuation. Full Cloud detail/analysis/raw require `applicationId` and exactly one explicit source/selector pair. `RETAINED_RUN` uses `traceId`. `SAVED_UPLOAD` uses `uploadId`. Console-only retains its target/import and saved workflows. [Saved and retained MCP contract](../future/go-backend-roadmap.md#uploaded-trace-permissions)

For MCP trace selection use a namespace-local in-memory reverse lookup over currently unique session entries. Maintain a direct key in the index only if needed to avoid a full history scan per request. A duplicate `traceId` claiming multiple eligible root sessions in the same namespace is ambiguous. Do not choose one arbitrarily, access disk to search, or fall back to a saved upload. Apply the existing loading/absent behavior where no uniquely selectable entry exists. The REST/browser root selector continues to use the exact indexed session. Persist no new records or schema.

### HTTP original bytes

Directly streaming from the engine file would permit a late source I/O failure to leave a 200 and a partial response. A read-through probe followed by a second source pass has the same race. Use a bounded-buffer copy of the authorized original into one disposable spool per request, then stream exactly that copy with the shared attachment writer. Put each spool inside `workspace.Workspace.Transient` in the existing pod-local analysis runtime. The installed mount is the protected disk-backed 5 GiB `emptyDir` at `/var/run/loomspan/saved-analysis`. The protected workspace reclaims abandoned transient files on startup. Use private uniquely created files and allow independent downloads to proceed concurrently within the existing workspace capacity. Requests own only their own spools and clean them as soon as the request ends. Do not add a per-file size or parsing limit, or a global serialization rule for raw transfer. [Workspace lifecycle](../../../platform/internal/workspace/workspace.go) · [Backend mount](../../../platform/deploy/k3s/manifests/backend.yaml)

Read the complete stat-sized original in bounded chunks and confirm the same open snapshot and indexed pathname remain current before sending headers. A non-EOF source read error or early EOF is a source error, including a failure after a successful prefix. Handle spool create/write/sync/rewind failures, including local disk exhaustion, as ordinary temporary workspace unavailability (`503`/`LOCAL_STORAGE_UNAVAILABLE`). Discard the private spool on early error, cancellation, and success. An error serving the verified spool or writing to the client after 200 aborts the incomplete transfer. It cannot produce an alternate HTTP status. Identity substitution before preparing the response remains a stale-entry error. The pending response never changes the original or counts against retained or upload storage. Preserve shared attachment headers, exact `Content-Length`, and existing conditional/HTTP Range rejection. [Original-byte downloads](../future/go-backend-roadmap.md#uploaded-trace-permissions)

## Phase 1: Authorized selection and original transfer

### Changes

- [x] Add `platform/internal/cloudbackend/retained_run_operations.go` and `retained_runs_rest.go`. Define the authorized list, item/resolve and open operations. Use `ApplicationOperations.RequireApplication(..., ManagerPermission)` and standard deletion/application errors. Validate exact canonical UUID forms after authorized routing without filesystem fallback. Emit `applicationId`, `sessionId`, `traceId`, `source`, `entrySkill`, `startedAt`, `elapsedMillis`, and `outcome` from a projection that omits `retainedLocation`. Check a known other app's access before looking up anything, even with a supplied foreign session or continuation.
- [x] In `platform/internal/cloudbackend/retained_runs.go`, open the configured root and named namespace with existing confinement. Compare the exact directory and indexed file identities using `os.SameFile` and regular mode, then confirm the configured root, namespace and pathname still match the opened handle. Use `openRetainedFile` to preserve Unix no-follow/nonblocking and Windows exact spelling checks. A missing or substituted namespace/file, symlink, nonregular path, or noncanonical alias is unavailable. Permission and source I/O errors on a present entry are unreadable. Accept size/mtime changes already present on the same indexed file and use its fresh `FileInfo`. A same-identity mutation during a read gets a source error or stale snapshot according to the transfer phase. Never serve replacement bytes with an old observation.
- [x] In `backend.go` and `server.go`, register the three route patterns and confirm normal pre-ready behavior. Use a single structured retained REST renderer for domain outcomes and the existing application renderer for access. Keep stable error codes/messages in `platform/internal/consolecore/errors.go` or the authoritative code declarations beside existing domain errors.
- [x] In `platform/internal/browserapi/saved_uploads.go`, generalize attachment request validation and streaming names to describe originals and update consumers in place. Add the retained-only preparation and cleanup around the attachment writer. Keep raw file ownership and cancellation explicit. Reuse the existing deployment mount and the workspace's private file protections. Add a narrow source reader seam for deterministic actual read errors and cover temporary disk write failures separately.

### Automated verification

- [x] The focused Cloud and browser API tests proved incremental exact hits, authorized errors, replacement protection, pre-header source failure, cancellation cleanup and exact NDJSON transfer with the disposable PostgreSQL fixture.

### Optional developer checks

None for this phase.

## Phase 2: Shared analysis and MCP selectors

### Changes

- [x] Extend `platform/internal/evidence/owner.go` with a `RETAINED_RUN` source and source-qualified persistent reference/owner. Keep the current saved destination and opaque upload selection independent. Move the platform file identity operation from `savedupload/snapshot_*.go` to a shared location beside original snapshots in `platform/internal/traceanalysis`, preserving supported platforms and existing identity behavior. Bind retained raw range tokens to profile, source, namespace, current creation, exact indexed root/trace pair, size and open-original fingerprint. Reuse `ReadPersistentRawRange` sizing, encoding and continuation rules. Check the opened retained snapshot once more before publishing a newly read range. Map retained original seek/read/short-read failures to `trace_unreadable` and preserve cancellation and cursor errors. A changed original cannot continue a previous download.
- [x] Generalize `artifact.ResolveSaved`, `installSaved`, persistent cache metadata and `resolveOwnerLocked` in `platform/internal/artifact` to operate on an authorized original with an expected identity. Update calls atomically. On a retained cache miss, validate the actual start and completion identity (namespace, root session and trace) with existing retained boundary logic on the opened handle and run the existing full processor. Cache keys include source, current app creation for retained, exact selection IDs, and opened file identity/size/mtime. A retained resolution must reopen the original before using any warm cache. For an explicit retained open (REST item and MCP get), check the complete original for read errors even on a warm bundle. Compare a bounded-buffer digest of the current original against the digest of the byte stream that installed the bundle. Reuse the same handle for matching bytes, and build a fresh bundle when bytes differ. Use the full processor read to collect the digest on cold open and avoid holding the cache mutex across source I/O. Follow-up detailed queries can use the bundle for the current authorized, reopened snapshot without hashing the whole original on each page. A detected change or failed explicit revalidation must invalidate the affected warm retained snapshot so subsequent queries cannot use it. Parse/format/identity failures and original read errors return `trace_unreadable`. Keep independent service/capacity/cancellation errors in their existing categories. Derived caches are disposable and scoped. Update artifact inventory exclusions, owner keys, cursor validation and compact content reference encoding in `traceanalysis/{cursor,content_ref,query_ranges}.go` and affected callers. Handle and cursor checks must reject crossing application, run, source, or original version.
- [x] In `retained_runs_rest.go`, route item opening and all detailed requests through the same authorized resolver. Generalize `browserapi.ServeSavedAnalysis` in `platform/internal/browserapi/trace_analysis.go` to an explicit persistent source and scoped resolver. For retained, verify the request trace ID, when present in the shared client body, matches the session route's selected trace. Register the analysis pattern in `backend.go` and `server.go`. Export or reuse the existing summary projection so `GET` opens/parses before success and analysis endpoints return shared shapes.
- [x] In `platform/internal/cloudbackend/mcp_saved_uploads.go`, pass retained list, resolve and raw operations alongside existing saved operations from the current `cloudMCPAdmission`. Change `platform/internal/mcpadapter/{saved_uploads,persistent_traces,traces,trace_contracts}.go`, and affected output schema/text files. Dispatch the explicit source before resolving. Strict schemas and semantic validation require the selected fields and reject mixed selectors, sources, or unsupported profile-specific fields. Preserve tool names and MCP page/range limits. Include `RETAINED_RUN`, app scope, trace ID, and root session ID as applicable in list, summary, analysis and range evidence. Return the retained error code unchanged in structured MCP failures. Update relevant in-repo tool contract tests and affected descriptions only.

### Automated verification

- [x] The related Go suites verified ownership, source separation, raw continuation bounds and Console compatibility. Signed retained and saved-upload integrations verified source collision, authorized detailed reads and revocation.

### Optional developer checks

None for this phase.

## Phase 3: Application Run History and full local evidence

### Changes

- [x] Add `platform/web/src/cloud/CloudRunHistoryRoute.tsx` and `retainedRunsApi.ts`. Mount list and session detail routes in `app/modules.tsx` and add `Run History` to `cloud/CloudApplicationWorkspace.tsx` for Manager/Owner. Browser paths are `/applications/{applicationId}/runs` and `/applications/{applicationId}/runs/{sessionId}`. Use the scoped application ID, `applicationApi.ts` authorized request flow, and `useApplicationResource` revision/abort semantics. Show incremental summaries with session links, a labeled root session ID lookup, loading notice even with hits, and retry that reissues failed scoped requests. Render distinct missing, unavailable, unreadable and access outcomes from the server. Clear prior facts and pending work when identity/application/access changes.
- [x] In `api/contracts.ts`, `api/traceAnalysis.ts` and `observability/TraceExplorer.tsx`, add retained evidence to the shared persistent Explorer using source, scope and exact selection identity. Update shared analysis client methods that currently fall back to `TARGET` so all panels and continuations carry the selected source. Protect standalone-only request types from accidental expansion. Keep the download action usable when opening returns `trace_unreadable` and when a stale listed run's download can return its own unavailable message. Use the shared authenticated `downloadTrace` streaming/picker and Blob fallback with abort, existing problem decoding, and no-store requests. Use an accessible status or alert and avoid old Explorer results during in-flight navigation or permission loss.
- [x] Add the signed API and real Chromium scenarios in the testing plan. Extend `StartupDependencies` and `Backend.Serve` with private deterministic `afterCandidate` and tick wiring sufficient to hold the startup/reconciliation worker. Keep the normal worker and serving paths in the fixture.

### Automated verification

- [x] The standard Cloud and Console builds passed. The signed pinned-Java/PostgreSQL and Chromium tests verified scoped hits, denied and failed paths, shared analysis and original bytes. The selected Cloud and local browser regressions passed.

### Optional developer checks

- Installed lookup after engine pod replacement on the designated shared encrypted volume remains pending under PR 2.4.15. No deployment environment is available for this ticket. [Phase 4 verification ownership](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Test Strategy

Use focused Go storage, processor, transfer and schema tests for classification, file identity, exact original selection and token misuse. Use signed REST and HTTP MCP with disposable PostgreSQL and the real pinned Java fixture for retained IDs, current access, selection, transitions and replacement. Run Chromium against the same disposable Cloud serving path with signed fixture users and the built app. Retain existing saved-upload and Console-only regression suites. Run the full safe Go and build gates, strict Framework verification and focused race checks as detailed in the companion [testing plan](PR-2.4.7-inspect-retained-runs-testing.md).

Cloud persistent analysis and saved-upload validation both use the backend's exact expected Console compatibility version. Installed builds still use the release version. The pinned Java fixture already sets that expected version when it starts Cloud, so the fixture also validates the producer's original compatibility marker without rewriting its bytes. [Prompt and data fidelity](../../../platform/AGENTS.md#prompt-and-data-fidelity)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Signed app scope, exact session ID with execution views off before and after engine replacement, inspection/analysis/download, Caller/wrong-app/revoked access | Authorized operations, both signed adapters, scoped browser navigation, source-bound selectors | Pinned Java fixture with distinct concurrent caller IDs routed through public REST and HTTP MCP and signed Chromium. Use current DB memberships and original hashes |
| Incremental hit, loading miss, post-scan miss, stale open/download and reconcile | Lookup and snapshot, confined request-time open, stable error projection and UI recovery | Per-candidate/reconcile gate, signed calls and Chromium retry, file removal with known prior hit then controlled prune |
| Parse failure exact unreadable with successful original raw, actual read failure errors, same trace ID across sources | Analysis resolver, prepared attachment, shared range-level I/O errors and source binding | Inject read failure after good prefix, separately corrupt bytes in place, test all interfaces and reassemble both originals with attempted cross-source continuation |

## Risks and Rollback/Recovery

All new persisted work is disposable analysis/transfer state. Restore the preceding code and rebuild the existing catalog from disk if this ticket is reverted. Source files and stored upload identity remain authoritative. Startup workspace cleanup recovers abandoned transfer files after restarting the container. Shared workspace exhaustion returns a retryable service error before attachment commitment and leaves the original available to later requests and bounded MCP reads. PR 2.4.9 proves that real scheduled removal reduces configured data safely. PR 2.4.13 proves invalidation and old-creation isolation, and PR 2.4.15 verifies the integrated sequence. No build break is planned at this handoff.

## References

- [Ticket](../tickets/PR-2.4.7-inspect-retained-runs.md) · [Research](../research/PR-2.4.7-inspect-retained-runs.md) · [Testing plan](PR-2.4.7-inspect-retained-runs-testing.md)
- [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [V1 diagnosis](../future/v1-prototype-brief.md#inspect-the-application-and-its-runs) · [Console navigation](../future/roadmap.md#console-navigation-and-modules) · [Engine writing contract](../future/java-execution-engine-roadmap.md#application-diagnostics-and-retained-traces)
- [Retained worker](../../../platform/internal/cloudbackend/retained_runs.go) · [Saved analysis adapter](../../../platform/internal/browserapi/trace_analysis.go) · [Existing persistent ranges](../../../platform/internal/traceanalysis/persistent_range.go) · [Existing shared Explorer](../../../platform/web/src/observability/TraceExplorer.tsx)
