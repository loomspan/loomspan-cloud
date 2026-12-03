# Saved Trace MCP Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.4.3-transfer-traces-through-mcp.md`
- Research `ai/thoughts/research/PR-2.4.3-transfer-traces-through-mcp.md`
- Baseline `74aba26`, with PRs 2.4.1 and 2.4.2 committed. The research document was the only checkout change when planning began.
- Outcome. An authenticated companion can confirm imports, discover, inspect, download and delete saved traces through either Console profile. Raw download works with an incompatible reader and reads bounded ranges of the selected original.

## Current State

`cloudbackend.Backend.newFullCloudMCP` and `mcpadapter.NewServer` build distinct production HTTP servers. Cloud carries the runtime and verified signed caller in `cloudMCPAdmission`. Standalone carries the established loopback credential generation and has target and transient trace discovery through `ServerOptions.TraceInventory`, `TraceResolver` and `TraceAnalysis`. In `console.Run`, `localSavedUploads` is already built for the browser API.

`cloudbackend.RuntimeState` and `Backend.SaveUpload` expose the shared Cloud operations. `console.localSavedUploads` uses the target to admit preview and save. It embeds `savedupload.Store` for offline operations and exposes `SelectAnalysis`. `savedupload.Store.OpenRaw` opens the currently selected file and returns its size and current copy's confirmation time from the open file. The raw MCP handler instead goes through `traceresolution` and then `traceanalysis.Service.ReadRawArtifactRange`, which requires an analysis lease. Cloud saved analysis already exposes its authorized resolver and query service to the browser through `serveSavedUploadAnalysis` in `saved_uploads_rest.go`.

## Desired End State

| Capability | REST and browser delivery | MCP delivery |
| --- | --- | --- |
| Preview and confirmed save, including overwrite | Cloud application `/uploads` POST and local paired `/uploads/{namespace}` POST with mode and original NDJSON. PR 2.4.4 wires the existing Console screens. | `import_trace` with one base64 original per call, preview and save modes, explicit confirmed destination and recorded facts. Cancel leaves the reported duplicate untouched. |
| List and inspect | Collection/item reads and saved analysis routes. PR 2.4.4 delivers in-screen navigation. | `LOOMSPAN_list_traces` and `LOOMSPAN_get_trace` with explicit saved source and destination. Existing detailed tools inspect the same selection. |
| Download and delete an upload | Item `/raw` streams the original. Item DELETE removes the saved copy. | `LOOMSPAN_read_trace_artifact` takes a bounded selection each call. `delete_saved_upload` removes that individual saved copy. |

Cloud uses Manager or Owner access on the exact application namespace. Standalone uses its own local MCP bearer and can discover and act on persisted uploads offline, including after restart. Import still needs the connected target in Standalone. Lists report `sizeBytes` and `confirmedAt` for the latest copy. Sources and recorded namespace remain distinct from the selected destination. The raw route and MCP reader work with original bytes even when inspection reports recorded and expected versions. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Saved uploads](../future/roadmap.md#opening-a-trace-file) · [Permissions and transport](../future/go-backend-roadmap.md#uploaded-trace-permissions)

## Scope

### In scope

- Register and test both actual MCP servers using their existing authentication. Reuse shared preview, save admission, quota, storage, inspection and deletion operations.
- Extend source-qualified trace selections and share the persistent raw reader with the retained-run handoff. Preserve existing local discovery, exact ranges and analysis.
- Update current discovery snapshots, MCP documentation and the canonical companion guide where they describe the affected tools.

### Out of scope

- PR 2.4.4 owns Console screen changes and the local all-namespaces bulk action. PR 2.4.5 owns live diagnostics. PR 2.4.6 owns retained indexing, and PR 2.4.7 owns selecting a retained run by root session ID, retained analysis and the saved/retained collision fixture. [Phase delivery and interface contract](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) · [Retained lookup](../future/go-backend-roadmap.md#look-up-retained-traces)
- Single-request MCP import and streaming REST/browser download are the V1 transport decisions. Installation and live-companion evidence follow the phase handoff. [Trace transfers](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Verification ownership](../future/go-backend-roadmap.md#verification-across-phases)

## Active Project Guardrails

The design lens records none. `platform/AGENTS.md` requires fidelity of original content and coordinated changes to product contracts. The ticket authorizes breaking development changes, with no compatibility shim or compatibility-version increment. Show the real diagnostic and preserve recorded bytes through every supported representation.

## Impact and Risk Analysis

- Cloud authentication is checked at the HTTP boundary and current authorization is checked by the shared operation. Request selectors and continuations are inputs. A valid continuation from another scope must never disclose file data or snapshot state. Follow the existing Cloud application error path for denied admission.
- The wire-body limit includes JSON and base64. HTTP 413 can occur before `tools/call` identifies `import_trace`. Discovery must give the alternative, and a tool-specific size failure must explain REST/browser and the ordinary raw limits. Preserve 32 MiB Cloud and 1 MiB local exactly. Do not read or buffer an over-limit body for the purpose of identifying the tool.
- An atomic overwrite can occur between two HTTP requests. A continuation must fail as stale when its opened file copy changes, including different bytes of the same length with the same timestamp. A single admitted call can finish using its opened file snapshot. Do not add save coordination or make quota strict; the existing last-rename and concurrent quota rules govern.
- Local `tools/list` is already 26,622 bytes against a committed 26 KiB ceiling. Fit the new shape by tightening tool descriptions and using the existing compact advertised-schema approach while preserving full runtime validation and important decision fields. Keep the independent 32 KiB navigation, 48 KiB default-range and 16 MiB caller-selected range budgets. [MCP budgets](../../../platform/docs/mcp-contract-verification.md)

## Implementation Approach

### Wire and scope decisions

- Use `applicationId` for Full Cloud and `namespace` for standalone, each naming the selected destination on scoped saved calls. `sources: ["SAVED_UPLOAD"]` selects the saved listing. The explicit `source: "SAVED_UPLOAD"`, destination and opaque `uploadId` identify the saved file on detail, analysis, raw and delete. Supply that selection again with a continuation. Standalone calls without the saved selection keep the existing target/transient `traceId` flow and ambiguity checks. Reject partial or mixed persistent selections and unsupported target-inventory filters on saved lists. PR 2.4.7 extends the source discriminator for retained history.
- A saved-list call without `namespace` in Standalone pages the persistent collection names in `namespaces`. A scoped call pages only that collection. Page by stable lexical namespace or recorded trace ID, admit complete rows under the current result budget and bind cursors to the listing kind, scope and request parameters. Saved entries carry `evidenceSources: ["SAVED_UPLOAD"]`, destination, `uploadId`, `sizeBytes` and `confirmedAt`. Success from save also reports the `uploadId`. Use the existing Phase 3 RFC 3339 convention. The stored original and successful inspection preserve the exact recorded trace ID. A bounded upload identifier prevents a processor-valid long or heavily escaped recorded ID from blocking the collection or exceeding a raw request selector's limit. Generate it from the existing hashed filename and validate it before opening a file within the authorized destination. [Upload identifiers](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Wire conventions](../future/phase-3-api.md#reading-the-tables)
- Use `import_trace` with `mode` (`preview` or `save`) and `traceBase64` plus the profile destination field. Use the standard padded base64 validation pattern from `cloudbackend.decodeMCPPack` while passing decoded byte length to the shared trace operation. Preview uses that destination as the current selection and returns the recorded facts, proposed destination and permitted destinations. Save adds `traceId` and a present `recordedNamespace` (allow the processor's recorded empty value where shared rules accept it). Save uses the explicitly selected destination and optional `overwrite`. Present the duplicate prompt with Go's code and message. A client declines by making no overwrite call, or resubmits the original with `overwrite: true`. The confirmation model comes from the shared workflow and needs no upload session or token. [Import confirmation and overwrite](../future/roadmap.md#opening-a-trace-file)
- Keep existing local trace envelopes and text fallbacks. Use the same trace result fields, validated range contract and text/structured parity for scoped Cloud trace reads. Project save outcomes with the shared response facts and error fields. In Cloud use the existing `CloudToolError` mechanism for structured operation errors, including Go's diagnostic code/message/details and the REST quota fields `currentUsageBytes`, `effectiveLimitBytes`, `excessBytes`. Preserve the dedicated unavailable quota outcome. In both profiles return the existing version diagnostic details, never a filesystem path or uploader identity.

### Raw and detailed selection

Resolve through an authorized operation supplied by the owning profile. The raw seam takes the authorized source-qualified namespace/trace ID and returns an opened seekable original with length and an opaque snapshot fingerprint. It lives outside the analysis lease path. Expose a narrow instance of this seam from the saved store and pass it through the profile adapter. Generalize the raw seek/read/encode primitive in `traceanalysis/range.go` so both the analyzed target/transient path and the persistent range path use it. Keep the existing artifact/content continuations for their own operations.

Bind persistent continuations to operation, profile, source, namespace, selection ID, normalized `maxBytes`, opened-file identity and byte position using the existing bounded opaque cursor conventions in `traceanalysis/cursor.go`. Derive the snapshot fingerprint from identity and metadata measured on the actual open file, using device/inode on Linux and macOS and volume/file index from the opened handle on Windows, together with size and modification time. Keep the OS identity private in the fingerprint. An ordinary stat-only time/size comparison can miss an atomic replacement. A full-file hash on every call would defeat bounded reads. Keep scoped raw continuations stateless and close the file on every path. Reject stale/missing files and incompatible selectors after checking current access. Reuse exact UTF-8/base64 selection and half-open byte offsets, including zero, EOF and final range behavior. Return the `uploadId`, destination, source and observation time without deriving semantic facts from damaged content.

Saved list cursors resume after the last complete lexical entry. They use a bounded fingerprint of the entry ID. If the entry is removed before the next request, return `STALE_CURSOR` so discovery can restart. A short read before the size reported by the open original returns a storage error without a continuation.

For analyzed operations use `evidence.ForSavedUpload` and the existing saved analysis resolver and query service. Split trace handler logic only as needed to reuse query mapping, page admission, output validation and fallback while the local wrapper keeps credential-generation/target-publication rules and the Cloud wrapper checks current signed-user scope. Route summary, plans, frames, records and selected content in Cloud through `authorizeSavedUploadAnalysis`. Share the saved file selection/open operation that underlies REST `InspectSavedUpload`, then produce the existing compact trace summary from the selected analysis handle. Carry the current saved copy's metadata on successful summary using the same file snapshot as its handle, so replacement cannot mix metadata with a different summary. Check that a failed inspection gives the same processor diagnostic as REST, with raw still available. The data source remains the persistent upload, with a parsed handle used only for inspection. PR 2.4.7 can supply another authorized source opener and analysis selector without reimplementing transfer.

## Phase 1: Scoped operations and source-qualified inspection

### Changes

- [x] `platform/internal/mcpadapter/trace_contracts.go`, `traces.go`, `output_schemas.go` and `server.go` — add the scoped input and result fields, preserve target/transient behavior when local callers use current selection forms, and use the existing page admission and semantic query serializers on the saved paths. Reuse an operation supplied by the profile for saved lists, analysis, preview, save and removal. Register `import_trace` and `delete_saved_upload` with explicit mutation and destructive hints. Mark list, inspection and range tools as read-only.
- [x] `platform/internal/console/service.go` and `saved_uploads.go` — pass the existing `localSavedUploads` into actual MCP construction. Use target-admitted import and persistently scoped list, raw, analysis and individual removal. Keep the local credential and generation checks, including offline calls.
- [x] `platform/internal/cloudbackend/mcp.go` and new `mcp_saved_uploads.go` — add the tool registration to `Backend.newFullCloudMCP` using verified `cloudMCPAdmission`. Use `RuntimeState.PreviewSavedUpload`, `Backend.SaveUpload`, `RuntimeState.ListSavedUploads`, `RuntimeState.DeleteSavedUpload` and `RuntimeState.authorizeSavedUploadAnalysis`. Decode base64 inside the authorized Cloud operation input callback as applicable. Use `mcpadapter/cloud.go` for SDK registration changes, leaving SDK imports within the MCP adapter package. Add the import description's fixed per-profile limit and REST/browser alternative, and project import-specific size, duplicate, quota and processor errors without copying business rules into adapters.
- [x] `platform/internal/mcpadapter/mcptest/client.go` and the two production-profile integration tests named in the testing plan — observe actual tool metadata, mutation outcomes and offline reads through local MCP clients.

### Automated verification

- [x] Verify registration, mutations, lists and inspection with the first portions of `TestCloudMCPSavedUploadWorkflow` and `TestConsoleMCPSavedUploadWorkflow`. The full workflow and access tests exercise ranges after Phase 2 wires transfer. Run `go test ./internal/cloudbackend ./internal/console -run 'Test(CloudMCPSavedUploadQuota|CloudMCPSavedUploadTransportLimit|ConsoleMCPSavedUploadTransportLimit)' -count=1 -v` with the disposable PostgreSQL fixture to prove transfer admission and mutations independently of the download tool.

### Optional developer checks

None for this ticket.

## Phase 2: Persistent raw ranges and MCP contract verification

### Changes

- [x] `platform/internal/savedupload/reads.go`, `platform/internal/cloudbackend/saved_uploads.go` and local saved-upload wiring — expose the open-snapshot identity to the raw range operation after current scope is checked, retaining the streaming `OpenRaw` REST/browser entry point. Use existing root-confinement and regular-file handling. Keep path and file identity details internal.
- [x] `platform/internal/traceanalysis/range.go`, `query_ranges.go` and `cursor.go` — extract the bounded original-byte operation, preserve legacy analyzed range behavior, then use the same seek/read/encode code for source-qualified persistent files. Check mismatches and reject stale copy tokens without parsing.
- [x] `platform/internal/mcpadapter/traces.go`, `trace_contracts.go` and `output_schemas.go` — route the scoped raw tool into the shared persistent path, including the raw output schema with optional unavailable session ID. Preserve ordinary and explicit range budgets, result and fallback semantics, and existing `LOOMSPAN_read_trace_content` behavior. Keep discovery within its existing ceiling and retain exact snapshot verification in `server_test.go` and `testdata/tools-list-response.json`. Review the inventory assertions in `executor_diagnostics_test.go` and `platform/internal/agenteval/server_test.go`. Update `TestMCPDefinedContractsContainNoRejectedProperties` in `contracts_test.go` only where persistent trace evidence expressly publishes `source`, keeping the existing checks on other properties and results.
- [x] `platform/README.md`, `platform/docs/mcp-contract-verification.md`, `platform/mcp-conformance/README.md` and `platform/agent-skills/loomspan-console/` — document the scoped import/save, offline discovery and detail, raw continuation, size alternative and current standalone discovery inventory. Align the current canonical skill assertions in `platform/internal/agentskills/validate_test.go`. Historical eval results remain audit artifacts.

### Automated verification

- [x] From `platform`, run both related safe-suite commands in the testing plan with disposable PostgreSQL and the pinned inputs. The unskipped ticket-scoped tests, existing MCP budgets and existing saved-upload/security regressions must pass.
- [x] From `platform`, `go run ./internal/buildtool mcp-conformance` with the repository toolchain. The official local protocol scenarios must pass on the updated discovery surface. The testing plan specifies Windows setup and phase-close ownership for broad checks.

### Optional developer checks

None for this ticket. The phase close tracks installation storage behavior and the separately owned live companion walkthrough.

## Test Strategy

Use official local MCP clients at both production entry points, with signed Cloud users, isolated storage and a disposable PostgreSQL database. Cross-check the observed results against shared REST and paired local paths. Use smaller direct tests for byte/continuation boundaries and preserve regression evidence from the existing semantic, budget and storage suites. Official MCP conformance checks the transport and discovery independently of the trace workflows.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Discover and manage saved uploads in both profiles. Match REST diagnostics and handle oversized valid uploads through raw REST or browser. | Actual server registrations, explicit hints, one-shot import and scoped collection/item operations using shared admission and quota. Discovery gives the transport alternative. | `TestCloudMCPSavedUploadWorkflow`, `TestConsoleMCPSavedUploadWorkflow`, `TestCloudMCPSavedUploadQuota`, `TestCloudMCPSavedUploadTransportLimit`, `TestConsoleMCPSavedUploadTransportLimit`, discovery snapshot and official conformance. |
| Reassemble exact bytes across ranges with an incompatible reader. Refuse revoked and another application's use of prior selection/continuation. | Authorized `OpenRaw`-backed path, common range primitive, source/copy-bound continuation, structured inspection failure. | Workflow and access tests at actual MCP endpoints and the range service test. |
| Offline local listing, inspection, ranges and individual removal after restart. Retained collision in PR 2.4.7. | Persistently scoped local adapter, no target dependency after save, shared range seam. | `TestConsoleMCPSavedUploadWorkflow` using a restarted Console with persistent work directory and the original target offline. PR 2.4.7 adds retained lookup and collision coverage. |

## Risks and Rollback/Recovery

For a stale continuation, restart at byte zero after selecting the current copy. During implementation, invalid or oversize calls must leave original bytes and metadata intact. The plan needs no storage migration, installer changes or intermediate broken build. If the ticket exposes a genuine dependent break, record the exact affected check and downstream ticket before handoff per the approved pipeline notes. Any rollback follows the normal local commit workflow and keeps stored files available through the shared REST operations.

## References

- [Ticket](../tickets/PR-2.4.3-transfer-traces-through-mcp.md) · [Research](../research/PR-2.4.3-transfer-traces-through-mcp.md) · [Testing plan](PR-2.4.3-transfer-traces-through-mcp-testing.md)
- [Cloud MCP](../../../platform/internal/cloudbackend/mcp.go) · [Standalone MCP](../../../platform/internal/mcpadapter/server.go) · [Raw range service](../../../platform/internal/traceanalysis/range.go) · [Saved reads](../../../platform/internal/savedupload/reads.go)
- [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Browser workflow](../tickets/PR-2.4.4-manage-uploads-in-console.md) · [Retained runs](../tickets/PR-2.4.7-inspect-retained-runs.md) · [Phase close](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
