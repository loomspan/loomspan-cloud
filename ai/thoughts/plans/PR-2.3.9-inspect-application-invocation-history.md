# Application invocation history implementation plan

## Overview

- Ticket: `ai/thoughts/tickets/PR-2.3.9-inspect-application-invocation-history.md`
- Research: `ai/thoughts/research/PR-2.3.9-inspect-application-invocation-history.md`
- Outcome: a Manager can page through routing decisions for the last 30 days using REST or MCP. Each accepted invocation that reaches routing attempts one record before any engine execution.

## Current State

At committed baseline `0775c06`, `platform/internal/cloudbackend/invocation.go` authorizes a signed Caller, checks application lifecycle, lazily reads a JSON input object, checks for a confirmed publication and asks `Backend.InvokeTarget` to choose an engine. Neither the REST adapter nor the dispatcher records arrival time or attempts a history append. A missing publication fails before target selection. The PR 2.3.3 working tree already shows stateless Full Cloud HTTP MCP in `mcp.go`, with an authenticated request context that reaches each selected tool. It does not yet expose Invoke.

`RuntimeState` initializes `operationsLog` at the shared `cloudconfig.ApplicationLogRoot`. That component stores a separate file and protects its writers with a process-local mutex. Its file opening and complete-line reading illustrate safe regular-file checks and handling of malformed lines. Its lock and lifecycle belong to operations history.

Before Step 4, recheck the committed PR 2.3.4 integration admission and PR 2.3.8 Invoke implementation. The plan relies on those tickets to provide the verified integration ID, validated end-user subject, ordinary input JSON and validated per-file destination, filename, content type and bytes to the shared Go path. Neither names from provisional plans nor the current JSON-only input are a substitute for checking the actual committed entry points. If a prior change moves a prerequisite check, preserve the contracted routing boundary and adapt its call site.

## Desired End State

Cloud stores one `<namespace>.invocations.jsonl` file on the existing application log mount. A record describes when the caller arrived, authenticated attribution, skill, ordinary submitted values, upload descriptors and Go's routing decision. A selected target gives `Engine selected`, even if the attempt subsequently fails, is proved unsent or loses contact. No eligible engine gives `Rejected before dispatch`. Authentication, authorization, disabled and other Cloud checks before routing do not create an invocation entry. In particular, disabled requests emit no per-request Go log.

Each Manager history call returns `{entries, nextCursor}`, with `[]` for an empty history and JSON null on the last page. Newest arrival comes first. The current 30-day filter applies on every page, including continuations. New appends do not change the set of entries in an existing traversal. A refresh sees recent appends. A read leaves the file bytes intact.

## Scope

### In scope

- Trusted entry-point and arrival metadata in signed-user REST and MCP Invoke and the target REST integration-key path.
- Synchronous routing append, native per-file writer lock, complete-line parsing, rolling 30-day expiry and stable cursor paging.
- Signed Manager REST `GET /invocation-history` and Full Cloud MCP `list_invocations(applicationId, cursor?)` through one shared operation.
- Local filesystem, process, HTTP MCP, signed-token, PostgreSQL and lightweight engine evidence.

### Out of scope

- Physical expiry and deletion, which Phase 4 performs through the component that owns the file. Invocation response handling and the root session ID remain governed by PR 2.3.8 and the engine contract.
- Browser administration delivery, assigned to the UI workstream, and a distinct UI Invoke entry point, assigned to the V2 playground. The administrative view will use the same Manager operation. Browser calls to the public REST endpoint are REST. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3](../phases/go-backend-phase-3-access-and-companions.md)

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply `platform/AGENTS.md` and the roadmap's fidelity contract. Preserve submitted ordinary values. Omit upload bytes, key credentials and companion identity from this specific record by construction, using trusted typed inputs. An ordinary argument value remains an ordinary argument regardless of its name or appearance. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Impact and Risk Analysis

- Multiple handles and processes must coordinate creation and append. Hold the lock on the actual namespace file across the tail check and write. A process mutex cannot protect pod replacement.
- Arrival order can differ from physical append order. Timestamps may be equal and an in-flight call can append after the first page with an older arrival. A time-only cursor loses position and a moving file boundary changes traversal membership.
- Authorization applies before every read, including when a previous cursor is supplied. A cursor represents only a file position and does not confer access. Verify integration credential scope at the existing REST boundary.
- Each append is on the synchronous path. Only lock contention receives a one-second retry budget. Encoding and selecting the target happen outside the lock. No engine work occurs under the lock.
- Ordinary submitted arguments can approach the Invoke input limit, and the rolling file is larger than one page. Select bounded records by position while scanning. Bound the total encoded record bytes per page and preserve each selected record in full.
- Native locks can be exercised with multiple local processes. Applying the existing two-node Longhorn storage checks requires an explicitly configured non-production deployment. [Volume contract](../future/roadmap.md#durable-execution-traces)

## Implementation Approach

Use a separate `invocationLog` on `RuntimeState`. Reuse the existing log root and namespace validator. Model storage entries and public entries with the existing camel-case convention: `at` (UTC request arrival), `skill`, `arguments` (JSON object), `files` (always an array), `routingDecision`, `interface`, and either `email` or `integrationId` plus `endUserId`. Emit `interface: "REST"` for integration-key calls as well because REST is their trusted entry point. For each file use `path`, `filename`, `contentType`, and `byteCount`. `path` preserves the exact validated JSON Pointer as the parameter identity, including nested array indexes and escaped keys. [Phase 3 API](../future/phase-3-api.md#documentation-invoke-and-invocation-history) · [Invocation log](../future/go-backend-roadmap.md#application-invocation-log)

Route once in the shared Invoke flow. The application lifecycle, validated request, and confirmed-publication prerequisites precede selection. Append after `InvokeTarget` has supplied the routing decision and before dispatching to a selected target. Leave the existing engine response path intact. Storage failures warn with namespace and error and do not replace Invoke's result or its routing rejection.

Use a bounded file-prefix snapshot across pages. The first read samples the open file size. The cursor carries that bound and the last returned `(arrival, line offset)`. Read the same bounded prefix, compare arrival descending and, on ties, offset descending. New bytes cannot enter the traversal even if they carry older or identical arrival times. Logical expiry is evaluated against the current clock before selecting each page. The append-only Phase 3 format makes file positions stable. Phase 4 must coordinate any rewrite with the existing lock and explicitly account for positional cursors before implementing compaction.

## Phase 1 — Namespace-local append and bounded history reads

### Changes

- [x] `platform/internal/cloudbackend/startup.go` — initialize `RuntimeState.invocationLog` alongside `operationsLog` using the same configured root and operator logger. Provide an injectable history clock for controlled time in fixtures, initialized to `time.Now` in production. Reuse the existing startup fixture root. Add no mount, migration or configuration field.
- [x] `platform/internal/cloudbackend/invocation_log.go` — add `invocationLog`, entry and page DTOs, routing decision constants, and namespace filename handling. Use `os.Root` and `cloudidentity.ValidApplicationNamespace`. Verify regular-file identity on open. Handle concurrent exclusive creation by reopening and validating the file on `ErrExist`. After acquiring the writer lock, recheck the opened path identity and get the latest size from the file handle. Isolate any shared regular-file helper from the operations component's locking and lifecycle.
- [x] `platform/internal/cloudbackend/invocation_log_lock_unix.go` and `invocation_log_lock_windows.go` — add scoped nonblocking acquisition and release for the opened file. Mirror the repository's native `unix.Flock` and Windows `LockFileEx` patterns. On Windows reserve an equivalent byte-range lock beyond possible payload bytes so a read can inspect complete records during a writer lock. Retry only platform lock-contention errors, immediately attempting once and then retrying on a short interval until one second from the first attempt. Use elapsed monotonic time for the retry budget, independent of the injected history clock. No write on timeout or any lock acquisition failure.
- [x] `invocation_log.go` — marshal a complete JSON record before acquiring the lock. Under the lock check the final byte, prepend a newline when required and append the record plus its terminating newline. Check for short writes and release/close on every path. Capture failures with the namespace and the error via the configured logger. Do not emit entry data to the operator log or retry the whole write. Namespace files progress independently.
- [x] `invocation_log.go` — implement a single page operation using a bounded read of the file prefix. Use complete-line reads without the scanner's default token ceiling. Parse records independently, skip structurally invalid entries and ignore an unterminated tail. Calculate `cutoff = now.Add(-30 * 24 * time.Hour)` once for the read and exclude `at <= cutoff`. Missing files return an empty terminal page. Use at most 51 retained position/arrival candidates during the scan; read or decode only the selected records for the returned page using the same opened handle. This keeps request payloads for expired and unselected entries out of the retained working set.
- [x] `invocation_log.go` — return at most 50 entries and stop adding entries before their combined encoded size exceeds the Invoke body limit of 20 MiB. Allow the first record in full when JSON encoding expands it past that budget. Implement a versioned, size-bounded base64url cursor carrying namespace, prefix size, last emitted arrival, and last emitted line offset. Reject malformed encoding, invalid field values, namespace disagreement and positions past the current file as invalid request. Use the actual comparison tuple as the exclusive lower-page boundary even when the previous page's last row has now expired. Return a cursor when an additional eligible candidate remains after either page limit. Refresh by omitting the cursor.
- [x] `platform/internal/cloudbackend/invocation_log_test.go` — add complete-line, append, process-lock, retention and pagination tests using temporary files. Include ordering under delayed append, an append with an equal timestamp across a boundary, and expiry on a continuation.

### Automated verification

- [x] `go test ./internal/cloudbackend -run '^TestInvocationLog(Store|Paging|LockCrossProcess)$' -count=1 -v` from `platform/` passes and the acquiring subprocess sees the same lock as the parent.

### Optional developer checks

- The installed-storage procedure already covers exclusive locks across nodes. Run it only in an explicitly configured disposable cluster according to the [existing installer runbook](../../../platform/deploy/k3s/README.md).

## Phase 2 — Record the actual Invoke entry point and routing decision

### Changes

- [x] `platform/internal/cloudbackend/invocation_rest.go` and the Full Cloud MCP HTTP adapter in `mcp.go` — capture arrival immediately on handling the REST Invoke or the MCP HTTP request, before authentication and body decoding. Propagate the MCP request arrival through its trusted request context to the Invoke tool. Use the server-observed entry point. Keep clock injection available at the HTTP boundary for deterministic fixtures and initialize it before requests are accepted. Direct shared-operation test calls provide metadata explicitly.
- [x] `platform/internal/cloudbackend/invocation.go` — pass a typed invocation attribution object from the admitted credential branch into shared routing. Signed users contribute the verified, already-normalized email and the transport marker. The REST integration path contributes the verified integration ID and validated asserted end-user subject through the existing PR 2.3.4 admission type. Keep credential material, user-provided interface fields, companion name, engine caller roles and result outside history.
- [x] `invocation.go` and the actual PR 2.3.8 shared input types — assemble log parameters from validated ordinary incoming JSON and PR 2.3.8's decoded upload metadata. Use the submitted JSON before Java inserts resource values. Derive byte count from decoded bytes, including zero-length files, and never put file bodies or base64 in the record.
- [x] `invocation.go` — arrange one append after the routing decision, before any engine request. Both the selected target and no eligible target paths use this append once. Invalid, unauthorized, deleting, disabled and unpublished calls return before selection and do not append. Preserve any existing bounded SQL probe and shared response mapper. The disabled result is an ordinary early branch in both adapters with no per-request operator log, even if the file is unwritable.
- [x] `platform/internal/cloudbackend/invocation_history_integration_test.go` — use actual REST and Full Cloud MCP handlers, signed identities, an issued integration key and local Postgres/engine fixtures. Check record presence from the engine callback and distinguish selected, rejected and excluded events. Delay request admission or body consumption for the controlled-arrival case.

### Automated verification

- [x] `go test ./internal/cloudbackend -run 'TestPostgresInvocationHistoryIntegration|TestInvoke' -count=1 -v` with disposable PostgreSQL passes, including all REST/MCP/engine cases.

### Optional developer checks

- None.

## Phase 3 — Expose one Manager-authorized history page operation

### Changes

- [x] `platform/internal/cloudbackend/application_operations.go` — add `RuntimeState.ApplicationInvocationHistory` beside `ApplicationOperationsLog`. Apply `RequireApplication` with Manager permission before cursor validation and reading. Anchor the operation to the admitted namespace. Convert cursor errors to `invalidApplicationInput` and storage read errors to the existing retryable operation error conventions, with a scoped operator warning. Each page admitted anew; no role or namespace trust from a previous page.
- [x] `platform/internal/cloudbackend/invocation_history_rest.go`, `backend.go`, and `server.go` — add and register authenticated GET at `/api/cloud/v1/applications/{applicationId}/invocation-history`, including the startup allowlist as in operations history. Accept omitted cursor or one supplied opaque value. An explicitly empty or repeated cursor is a bad request after access admission. Preserve ordinary REST permission and authentication responses.
- [x] Full Cloud tool registry introduced by PR 2.3.3 and extended by PR 2.3.5, currently `platform/internal/cloudbackend/mcp.go` — register `list_invocations` with required string `applicationId` and optional string `cursor`. Call the same Manager operation and return its typed page using established Cloud tool errors for access, input and storage failures. Standalone Console does not gain the tool.
- [x] `platform/internal/cloudbackend/invocation_history_rest_test.go` and `invocation_history_integration_test.go` — verify status and result shape, transport parity, cursor access and revocation, and signed user-only reads. Ensure operations history remains separate and independent of the invocation retention window.

### Automated verification

- [x] `go test ./internal/cloudbackend -run 'TestInvocationHistoryRoutes|TestPostgresInvocationHistory(Integration|PagingIntegration)|TestApplicationOperationsLog' -count=1 -v` with disposable PostgreSQL passes.
- [x] `go -C platform test -p=1 ./... -count=1` passed with disposable PostgreSQL. `git diff --check` is clean.

### Optional developer checks

- None.

## Test Strategy

Use small real-file tests for locks and history traversal, signed HTTP adapter tests for early errors, and disposable PostgreSQL plus local engine and HTTP MCP fixtures for cross-interface behavior. Confirm the new code is exercised on native Windows and the applicable Linux CI path. No live companion, external issuer or cloud deployment is needed for this ticket. [Testing plan](PR-2.3.9-inspect-application-invocation-history-testing.md)

## Step 4 implementation notes

- The production HTTP policy already timestamps REST Invoke and MCP requests before decoding. Both entry points propagate that trusted arrival to shared Invoke. The disposable startup clock controls capture and retention in fixture tests without changing the production deadline clock.
- Namespace files use the suffix `.invocations.jsonl` under the existing application log root. Writers use an exclusive nonblocking lock on the file, check its identity and obtain its size under the lock, then append at that offset. The Windows byte range begins at offset `1<<62` so unlocked reads of complete records can continue.
- The raw signed MCP HTTP test verifies that an ordinary value of `9007199254740993` stays exact in the public history output. The shared Manager operation checks access before interpreting the cursor.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Selected records before successful, failed or lost dispatch and rejected record with no target | Single append after `InvokeTarget`; no engine-response append | `TestPostgresInvocationHistoryIntegration` observes file and exact counts inside the engine fixture |
| REST, MCP and integration attribution, ordinary values, upload metadata, exclusions | Trusted entry context and admitted identity plus validated input in shared Invoke | `TestPostgresInvocationHistoryIntegration` checks emitted fields and disabled, malformed and unauthorized behavior |
| Parallel writers, malformed lines, unterminated tail, one-second failure, no logging-induced invocation failure | File lock, tail separator, read-only scan and warnings | `TestInvocationLogStore`, `TestInvocationLogLockCrossProcess`, `TestPostgresInvocationHistoryIntegration` |
| Exact expiry, paging amid appends, role rechecks | Current cutoff, bounded prefix cursor, per-call Manager authorization | `TestInvocationLogPaging`, `TestPostgresInvocationHistoryPagingIntegration`, `TestInvocationHistoryRoutes` |
| Fixture companion name omitted, same-time original traversal and refresh | Server-derived source and cursor position tuple | Actual HTTP MCP client with a controlled initialization name, plus identical timestamps across a page boundary |

## Risks and Rollback/Recovery

History is best effort after the routing boundary. A partial write may leave an unterminated tail; a later writer separates it and the reader skips malformed records. The one-second wait caps contention time. Scope warnings to storage failures and leave selection and response unchanged. This adds no Postgres migration or deploy mount. Reverting the code stops new appends. Keep existing history bytes for inspection or a forward restore. Phase 4 must preserve locked writer coordination in expiry and deletion and account for cursors before rewriting the file. [Cleanup contract](../future/go-backend-roadmap.md#trace-cleanup-job) · [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md)

## References

- [Ticket](../tickets/PR-2.3.9-inspect-application-invocation-history.md) · [Research](../research/PR-2.3.9-inspect-application-invocation-history.md)
- [Invocation log and filesystem protocol](../future/go-backend-roadmap.md#application-invocation-log) · [Shared volume](../future/roadmap.md#durable-execution-traces) · [Phase 3 API](../future/phase-3-api.md#documentation-invoke-and-invocation-history)
- [Integration prerequisites](../tickets/PR-2.3.4-invoke-with-rotatable-integration-keys.md) · [Invoke prerequisites](../tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md) · [Closeout](../tickets/PR-2.3.11-verify-phase-three-access-and-companions.md)
