# PR 2.4.3 Code Review — Cycle 1

## Scope and Repository State

Full 5-Step Pipeline, Step 5. Compared the index, working tree and untracked implementation with the clean cumulative baseline `74aba26` (PR 2.4.2). The initial index was empty. Reviewed the ticket, research and plans alongside both HTTP entry points, scoped operation and credential checks, persistent storage, range and analysis handlers, fixtures and published MCP guidance.

## Findings

### [P2] Preserve nullable source filters for standalone listing

- Location: [`platform/internal/mcpadapter/traces.go:133`](../../../platform/internal/mcpadapter/traces.go#L133)
- Scenario: An authenticated standalone client calls `LOOMSPAN_list_traces` with `sources: null` to request the ordinary unfiltered target and transient inventory.
- Impact: The SDK rejected the call before dispatch, breaking a previously accepted local discovery input.
- Evidence: The baseline derived a nullable slice schema, and `traceinventory.validateQuery` treats a nil source slice as having no filters. The new schema forced `sources` to be an array in both profiles. The real HTTP regression check first failed with an SDK type-validation error for `sources`.
- Fix: Preserve the derived nullable slice schema in standalone. Apply the explicit required array rule only in Cloud, where the list must select a source and destination. The HTTP test now verifies a successful paged inventory with a null source filter.

## Findings Resolved in This Context

- Restored standalone input acceptance and added the HTTP regression to `TestFullHTTPDefaultTraceResponsesMeetCommittedBudgetsAndFallbacksMatch`. Shortened the raw-tool description and regenerated the discovery snapshot. The sixteen-tool response measures 26,604 bytes against the 26 KiB limit.
- No additional actionable findings remained after the fix and re-review.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Discover, import, confirm overwrite, list size and upload time, inspect and delete in both profiles | `cloudbackend.newFullCloudMCP` and `console.Run` register the profile adapters. `mcpadapter.addSavedUploadTools` marks both mutations. The existing saved-upload operations control validation, duplicate handling, metadata and deletion. | `TestCloudMCPSavedUploadWorkflow`, `TestConsoleMCPSavedUploadWorkflow`, `TestCompatible2025ProtocolInitializesListsAndCallsRealRuntimeTool` and official conformance. | Implemented |
| Match REST validation and quota outcomes and honor encoded upload limits | `mcpadapter.importTrace` decodes one request after Cloud operation admission. Both profiles retain their HTTP request caps and advertise raw REST or browser transfer. The Cloud MCP adapter shares the REST quota fields and save rules. | `TestCloudMCPSavedUploadQuota`, both profile transport tests, invalid-import parity checks in both workflow tests and the related Cloud quota suites. | Implemented |
| Reconstruct exact originals independently of parsing and check current access for each continuation | `mcpadapter.handlePersistentRawRange` opens an authorized snapshot directly. `traceanalysis.ReadPersistentRawRange` binds the continuation to profile, source, destination, trace ID, range size and open copy. REST and browser still stream the original from the shared store. | Both workflow tests reconstruct compatible and incompatible files. `TestCloudMCPSavedUploadAccess` exercises revocation and wrong-scope use, and `TestPersistentRawTraceRange` plus `TestPersistentRawTraceRangeRejectsSameSizeReplacement` exercise encoding, bounds, cleanup and stale copies. | Implemented |
| Keep existing standalone discovery and allow offline listing, inspection, ranges and individual removal after restart | `mcpadapter.addTraceTools` keeps the unscoped target and transient path. The saved storage read and delete operations use local MCP credentials without a target. Scoped imports continue to require the connected target. | `TestConsoleMCPSavedUploadWorkflow`, existing local semantic fixtures and the serialized HTTP regression. | Implemented |
| Maintain the Full Cloud interface contract and named delivery sequence | Existing shared REST and browser APIs serve the same uploaded evidence. The scoped range seam is available for retained runs. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) | [PR 2.4.4](../tickets/PR-2.4.4-manage-uploads-in-console.md) owns the browser screens. [PR 2.4.7](../tickets/PR-2.4.7-inspect-retained-runs.md) owns retained selection and the saved/retained collision. [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md) owns integrated verification. | Implemented for this ticket |

## Active Project Guardrails

- The design lens records no active project-specific entries. `platform/AGENTS.md` requires original-content fidelity and coordinated contract updates. The reviewed transfer preserves bytes, uses the existing access boundaries and introduces no shims or compatibility-version increment. Tests cover original bytes and scope denial at the actual HTTP endpoints.

## Open Questions and Assumptions

- None affecting this ticket's intended workflow.

## Verification Results

Commands ran from `platform` unless otherwise noted. Signed Cloud runs used configured disposable loopback PostgreSQL with all selected saved-upload tests exercised.

- FAIL — `go test ./internal/mcpadapter -run '^TestFullHTTPDefaultTraceResponsesMeetCommittedBudgetsAndFallbacksMatch$' -count=1` — reproduced the null-source rejection before the fix. The regression passed in the related Go suite after the fix.
- PASS — `go test ./internal/traceanalysis ./internal/mcpadapter -run 'Test(PersistentRawTraceRange|Compatible2025Protocol|FullHTTPDefaultTraceResponses|MCPRange)' -count=1` — passed before the review fix. The related Go suite reran these checks after the fix.
- PASS — `$env:LOOMSPAN_UPDATE_SNAPSHOTS='1'; go test ./internal/mcpadapter -run '^TestCompatible2025ProtocolInitializesListsAndCallsRealRuntimeTool$' -count=1` — regenerated the fixture after measuring the corrected response. The related Go suite verified it with snapshot updates disabled.
- PASS — `go run ./internal/buildtool framework-inputs verify` — verified 233 pinned files. The first isolation attempt left the temporary folder under the pinned tree, which strict verification rejected. Retried with the ignored `.framework-inputs/target` folder held at a unique path outside the pinned tree and inside the workspace. Confirmed the original folder was restored after the checks.
- PASS — `go test ./internal/mcpadapter ./internal/traceanalysis ./internal/savedupload ./internal/browserapi ./internal/console ./internal/agenteval ./internal/agentskills ./internal/buildtool -count=1` — includes the two standalone saved-upload workflows, legacy MCP fixtures, local wire budgets and the corrected discovery snapshot.
- PASS — `go test ./internal/cloudbackend -run 'Test(CloudMCP(SavedUpload|Authentication|Metadata|ApplicationToolSchemas|PackTransfer)|PostgresSavedUploadRoutes|SavedUpload(RouteAdmission|StorageFailureLogsCause|QuotaReloadAndReplacement|ConcurrentQuotaAdmission))' -count=1 -v` — all four saved-upload MCP tests and all selected supporting tests passed.
- PASS — `go test -race ./internal/mcpadapter ./internal/traceanalysis ./internal/savedupload -run 'Test(PersistentRawTraceRange|Compatible2025Protocol|MCPRangeSerializationRemainsResponsive)' -count=1` — MSYS2 GCC with `CGO_ENABLED=1`.
- PASS — `go run ./internal/buildtool mcp-conformance` — all five pinned scenarios passed. The harness omits resource-read caching coverage when there is no resource to read.
- PASS — `git diff --check 74aba26` — no whitespace errors in the tracked diff.
- NOT RUN — `go test ./...` and `go run ./internal/buildtool verify` — whole-stack, browser and integrated evidence remain assigned to PR 2.4.15. Both real MCP entry points and the affected Go packages passed their ticket-scoped gates.

## Residual Risks and Optional Developer Checks

- No optional developer check for this ticket. Installed shared-volume behavior, the retained collision and the live companion walkthrough have the owners recorded in the Phase 4 handoff.

## Disposition

- `fixes-applied`. Launch a fresh Step 5 review context against the corrected working tree.
