# PR 2.4.3 — Code Review Cycle 2

## Scope and Repository State

Reviewed the full ticket diff against `74aba26` in Full 5-Step Pipeline mode. The index was empty. The working tree contained the ticket's Go changes, discovery snapshot, companion documentation, verification files, and untracked implementation and planning files. This review used the ticket, research, both plans, governing contracts, and current source and tests.

Traced the authenticated Full Cloud and loopback Console handlers through destination authorization, upload confirmation, quota, storage, analysis selection, and range continuations. Checked copy replacement and cancellation, raw and parsed lifetimes, signed membership changes, local restart, and the discovery and response budgets. The review used the current source before making changes.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Select saved uploads using a bounded upload identifier

- Location: `platform/internal/mcpadapter/traces.go:126` and `platform/internal/mcpadapter/persistent_traces.go:31`.
- Scenario: An original with a valid 8,193-character ASCII recorded trace ID saved and listed through signed Cloud MCP, then failed raw tool input validation. An original with an 8,192-character recorded ID made of `<` saved successfully and could be read directly. JSON escaping made its list row exceed the response budget, causing the entire MCP collection list to fail. REST still listed both the affected and ordinary uploads in each case.
- Impact: A processor-valid file can be saved by a companion but fail either the same companion's bounded download or discovery. The listing failure also hides unrelated saved uploads in the same application.
- Evidence: The shared processor accepts these nonblank identifiers under the existing file and line limits. A temporary regression probe against real signed HTTP MCP independently reproduced both failures. The permanent `TestCloudMCPSavedUploadLongTraceIDs` covers those cases alongside an ordinary upload, including preview, confirmation, listing, inspection and exact reconstruction.
- Fix: Save and listing return a bounded opaque `uploadId` for saved MCP selection. Detail, semantic queries, raw ranges and deletion use it with explicit source and destination. Successful inspection and import confirmation retain the original recorded ID. The key derives from the existing hashed file name and is validated before use. Analysis reads the recorded identity from the opened snapshot. Raw reads open the same authorized storage directly and need only the bounded selector. Standalone target and transient calls still use `traceId`. The roadmap explicitly specifies an upload identifier and per-row file size, so the wire choice preserves the governing behavior without introducing a new import condition or a storage migration. [Uploaded trace permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Manual import validation](../future/roadmap.md#opening-a-trace-file)

The raw tool description now states that saved downloads work independently of analysis. Saved analysis retry diagnostics refer to `uploadId`.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Discover all named operations in both profiles. Import, cancel, confirm overwrite, list current metadata, inspect and remove using shared rules. | `cloudbackend/mcp_saved_uploads.go`, `console/service.go`, `mcpadapter/saved_uploads.go` and shared Go admission/storage. Both mutations publish discovery hints. | Signed Cloud workflow and quota, Console workflow and real application/discovery contracts. REST/browser parity covers duplicate preservation, invalid replacement, skipped quota, and over-quota details. | Implemented |
| Preserve per-profile encoded request limits and offer raw REST/browser. | Existing HTTP MCP limits and shared `import_trace` discovery text and raw-limit diagnostic. | Both production MCP transport-limit tests reject before persistence. They accept the same valid original through raw REST or paired Console API with exact bytes. Console also covers a streaming request. | Implemented |
| Reconstruct exact original bytes independently of compatibility and refuse a cursor in another scope or after permission changes. | Authorized open in `cloudbackend/saved_uploads.go`, parser-independent hashed-file selection in `savedupload/reads.go`, source/scope/size/snapshot-bound continuation in `traceanalysis/persistent_range.go`. | Signed access test, both workflow tests, raw range and real replacement tests, and response-budget tests. | Implemented |
| List, inspect, range-read, and individually remove saved evidence with the target offline after Console restart. | The local MCP bearer and persistent storage adapter work independently of target admission for reads and individual deletion. | `TestConsoleMCPSavedUploadWorkflow` restarts against populated storage and exercises both current and incompatible files while the target remains offline. | Implemented |
| Preserve result budgets and continue to select every saved original accepted by the existing processor. | Saved listings and scoped raw transfers carry bounded upload IDs. Semantic detail preserves the complete recorded trace ID. | Long-ID regression, exact standalone discovery snapshot and full HTTP response budget/fallback checks. | Implemented with a wire adjustment |
| Retained source and browser presentation handoffs. | Shared persistent raw reader accepts an authorized snapshot, profile, source, destination, and selection ID. Browser APIs already call the shared saved workflow. | This ticket exercises its saved source, both raw streaming paths, and scope isolation. PR 2.4.7 owns same-ID retained/saved coverage. PR 2.4.4 owns browser screens. | Implemented in scope |

## Active Project Guardrails

- The design lens records no active guardrails. `platform/AGENTS.md` requires original data fidelity. Bounded `uploadId` is selection metadata and original bytes and recorded IDs stay exact. Authentication and current destination authorization govern access.
- The Full Cloud capability contract is implemented through shared Go admission and the actual REST, browser API and MCP entry points. The named phase handoffs retain browser screen and retained-run work. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces)
- The development-stage change updates MCP input and result contracts, discovery, tests, and companion documentation together. It uses the existing persisted filename format directly.

## Open Questions and Assumptions

- None. The product contract leaves the precise upload identifier to the wire design. Existing recorded-ID confirmation, duplicate checks and successful detail remain consistent with the shared workflow.

## Verification Results

- FAIL — `go test ./internal/cloudbackend ./internal/console -run 'Test(CloudMCPSavedUpload|ConsoleMCPSavedUpload)' -count=1 -v` in the restricted shell. The PostgreSQL password file was not readable using the shell's redirected temporary directory and Console profile setup failed the Windows DACL check. Narrow rerun with the authorized disposable fixture and Windows filesystem and loopback access passed all six original tests.
- FAIL — `go test ./internal/cloudbackend -run '^TestSavedMCPReviewLongTraceIDs$' -count=1 -v` before the fix. The 8,193-character identifier failed raw input. Escaping the other identifier exceeded the listing budget with a normal upload also present. The temporary probe became the permanent regression below.
- PASS — `go test ./internal/cloudbackend ./internal/console -run 'Test(CloudMCP(SavedUpload|ApplicationToolSchemas)|ConsoleMCPSavedUpload)' -count=1 -v`. Ticket workflow, local restart, access, quota, transport and application tool schema fixtures completed.
- PASS — `go test ./internal/cloudbackend -run 'Test(CloudMCP(SavedUpload|Authentication|Metadata|ApplicationToolSchemas|PackTransfer)|PostgresSavedUploadRoutes|SavedUpload(RouteAdmission|StorageFailureLogsCause|QuotaReloadAndReplacement|ConcurrentQuotaAdmission))' -count=1 -v`. The signed and PostgreSQL suites ran with the disposable loopback fixture. No ticket workflow was skipped.
- PASS — `go test ./internal/mcpadapter ./internal/traceanalysis ./internal/savedupload ./internal/browserapi ./internal/console ./internal/agenteval ./internal/agentskills -count=1`. Scope, original-byte range, atomic replacement, tool contract, canonical skill and neighboring regression checks passed. Restricted-shell selection had previously reproduced the known Windows protected-profile and `os.Root.Rename` failures. The passing run used narrow Windows filesystem and loopback access.
- PASS — `go test ./internal/cloudbackend -run '^TestCloudMCPSavedUploadLongTraceIDs$' -count=1 -v`. Both processor-valid confirmation and selection regressions pass with the final preview and save assertions.
- PASS — `go test ./internal/mcpadapter -run '^TestCompatible2025ProtocolInitializesListsAndCallsRealRuntimeTool$' -count=1` with `LOOMSPAN_UPDATE_SNAPSHOTS=1`. The exact discovery result measures 26,601 bytes against the 26 KiB ceiling.
- PASS — `go run ./internal/buildtool mcp-conformance`. Final official initialize, discovery, caching and DNS-rebinding checks passed. The verifier skips the resource-read caching scenario because the server exposes no readable resources.
- PASS — `git diff --check`.

## Residual Risks and Optional Developer Checks

No ticket-specific manual checks remain. The integrated build, full repository tests and browser verification belong to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). The [phase handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) retains installed-volume and live companion observations.

## Disposition

- `fixes-applied`
