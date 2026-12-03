# PR 2.4.3 Transfer Traces Through MCP Code Review — Cycle 4

## Scope and Repository State

Reviewed the ticket-scoped changes against clean baseline `74aba26` in the Full 5-Step Pipeline. `HEAD` was at the baseline and the index was empty. The scope included the tracked implementation, documentation, and discovery snapshot, and the untracked Cloud, MCP adapter, storage, range, and workflow test files. Used the ticket, research, implementation plan, and testing plan as requirements and verification inputs. Reviewed the phase contract and the PR 2.4.4, PR 2.4.7, and PR 2.4.15 handoffs independently of earlier reviews.

Traced the actual signed Cloud `/mcp` endpoint and local authenticated Console endpoint through the shared destination admission, save-time quota, persistent storage, inspection and file-range paths. Checked the local target and transient trace paths and the existing REST/browser entry points. Examined the snapshot lifetime, cursor scope, request and response boundaries, processor diagnostics, and tests for denied access and failed writes.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Discover and manage saved uploads through actual MCP endpoints with current-copy size and confirmation time, duplicate cancellation and overwrite, individual removal, and shared processor and quota outcomes | `platform/internal/cloudbackend/mcp_saved_uploads.go:16` binds shared authorized operations to signed requests. `platform/internal/console/service.go:285` supplies the same local upload service used by the browser. `platform/internal/mcpadapter/saved_uploads.go:139` advertises mutations and bounds the import contract. `platform/internal/mcpadapter/persistent_traces.go:31` pages one source and destination with a bounded `uploadId`. | `TestCloudMCPSavedUploadWorkflow`, `TestCloudMCPSavedUploadQuota`, `TestCloudMCPSavedUploadLongTraceIDs`, `TestConsoleMCPSavedUploadWorkflow`, signed REST regressions, and the discovery snapshot. | Implemented |
| Reject valid originals whose encoded request exceeds the applicable 32 MiB or 1 MiB cap, preserve storage, and expose the raw REST/browser alternative | `platform/internal/cloudbackend/mcp.go` and `platform/internal/mcpadapter/server.go` retain the existing caps. `platform/internal/mcpadapter/saved_uploads.go` advertises the alternative before any import call and adds it to the reached trace-import size error. | `TestCloudMCPSavedUploadTransportLimit` and `TestConsoleMCPSavedUploadTransportLimit` check rejection, unchanged storage, and raw success with the same bytes. The local test also covers an oversized stream with no Content-Length. | Implemented |
| Reassemble exact bytes from byte zero through the final range, including on an incompatible saved copy | `platform/internal/mcpadapter/persistent_traces.go:131` opens the scoped original directly. `platform/internal/savedupload/reads.go:140` binds the open file identity. `platform/internal/traceanalysis/persistent_range.go:29` validates the copy-bound cursor and reuses the seek/read/encode path in `range.go`. | Both workflow tests reconstruct compatible and incompatible originals. `TestPersistentRawTraceRange` covers byte boundaries, UTF-8 splits, normalized range size, EOF and error paths. `TestPersistentRawTraceRangeRejectsSameSizeReplacement` checks an actual replacement with matching size and timestamp. | Implemented |
| Recheck live Cloud application access on each selection and continuation | Cloud `List`, analysis, removal and raw opening all use the named application’s Manager permission. Raw continuations also bind to profile, source, destination, `uploadId`, normalized range size, and the actual copy. | `TestCloudMCPSavedUploadAccess` checks two application collections with the same ID, a permitted wrong-scope cursor, another application's Manager, an insufficient Caller, and a user downgraded while reusing the same signed session. | Implemented |
| List, inspect, download and delete offline after a local restart while preserving existing local trace tools | The local service in `platform/internal/console/saved_uploads.go` connects only preview and save to the target. `platform/internal/mcpadapter/traces.go` reuses the existing resolver for target and transient evidence and the shared analysis service for detailed saved evidence. | `TestConsoleMCPSavedUploadWorkflow`, `TestConsoleSavedUploadsOfflineAndAcrossTargets`, and existing MCP trace semantic, security, and budget tests. | Implemented |
| Preserve protocol and serialization limits and supply the shared transfer path for retained runs | Local discovery advertises sixteen tools and measures 26,601 bytes against the existing 26 KiB ceiling. The range response preserves structured and text outputs and the existing maximum. The reusable bounded snapshot reader is in `platform/internal/traceanalysis/persistent_range.go`. | Discovery, response-budget and exact serialization tests, the targeted race check, and pinned official MCP conformance. Retained lookup and the two-source collision fixture belong to PR 2.4.7. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrail. `platform/AGENTS.md` requires original trace fidelity. The store keeps original bytes, the raw reader returns exact slices through text or base64, and access is enforced at the profile boundary. The change adds no content redaction or uploader attribution.
- The development contract permits coordinated wire changes. The implementation updates the current discovery snapshot, runtime DTOs, client tests, and companion documentation without a compatibility shim, version increment, or on-disk migration.
- Shared application behavior follows the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces), including the existing browser backend and streaming REST paths. Current access and the profiles' distinct import and download transports follow [companion sign-in](../future/go-backend-roadmap.md#companion-sign-in) and [uploaded trace permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions). The existing [save-time quota and allowed concurrent overshoot](../future/go-backend-roadmap.md#manual-trace-upload-quota) stay in the shared operation.

## Open Questions and Assumptions

None.

## Verification Results

Go commands ran from `platform`.

- PASS — `go test ./internal/cloudbackend -run 'Test(CloudMCP(SavedUpload|Authentication|Metadata|ApplicationToolSchemas|PackTransfer)|PostgresSavedUploadRoutes|SavedUpload(RouteAdmission|StorageFailureLogsCause|QuotaReloadAndReplacement|ConcurrentQuotaAdmission))' -count=1 -v` — signed Cloud endpoint using the disposable loopback PostgreSQL fixture. All five ticket-scoped Cloud workflow tests ran and passed. Authentication and REST regressions also passed.
- FAIL, then PASS — `go test ./internal/traceanalysis ./internal/mcpadapter ./internal/savedupload ./internal/browserapi ./internal/console ./internal/agenteval ./internal/agentskills -count=1` — initial sandbox run failed Windows DACL fixture setup. The isolated rerun passed all seven packages, including both local MCP HTTP workflows.
- PASS — `go test -race ./internal/mcpadapter ./internal/traceanalysis ./internal/savedupload -run 'Test(PersistentRawTraceRange|Compatible2025Protocol|MCPRangeSerializationRemainsResponsive)' -count=1` — MSYS2 cgo with the same isolated Windows fixture permissions.
- FAIL, then PASS — `go run ./internal/buildtool mcp-conformance` — initial sandbox profile setup failed its Windows DACL check. The isolated rerun passed initialization, both tool-list variants, caching and localhost authority checks. Conformance skipped the inapplicable resource-read assertion for a server without resource instances.
- FAIL, then PASS — `go run ./internal/buildtool framework-inputs verify` and `go test ./internal/buildtool -count=1` — the first temporary move left the ignored target directory inside the strict input tree, where it was still visible to verification. The rerun held it outside that tree, within the workspace. All 233 pinned inputs and the build-tool package passed. The original target directory was restored.
- PASS — `git diff --check`.
- NOT RUN — `go test ./...`, `go run ./internal/buildtool verify`, and the integrated browser/profile exercise belong to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Residual Risks and Optional Developer Checks

No optional developer checks for PR 2.4.3. Verification ran on Windows with isolated local fixtures. The browser screen workflow, retained-run collision fixture, and integrated phase coverage remain with [PR 2.4.4](../tickets/PR-2.4.4-manage-uploads-in-console.md), [PR 2.4.7](../tickets/PR-2.4.7-inspect-retained-runs.md), and [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md), respectively.

## Disposition

`clean`. All ticket criteria have executable evidence. This review added only this artifact.
