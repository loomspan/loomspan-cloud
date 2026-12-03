# PR 2.4.3 Code Review — Cycle 3

## Scope and Repository State

Independent Step 5 review under the Full 5-Step Pipeline. Compared the current source, tests, documentation and untracked implementation files against the clean baseline `74aba26`. Reviewed the ticket, research, implementation and testing plans, repository instructions, and the governing Phase 4 and interface contracts. The index was empty, and the review left it empty.

## Findings

No actionable findings remain.

## Findings Resolved in This Context

### [P3] Use the saved-upload selector in companion instructions

- Location — `platform/agent-skills/loomspan-console/references/mcp-tool-guide.md:173`.
- Scenario — A companion follows the general trace inspection and recovery instructions for a saved copy. The guide previously described `traceId` as the selector and said saved inspection also needed the destination and source. For downloads that start explicitly at zero, the general continuation instruction also directed the companion to carry `start` into the continuation call.
- Impact — A valid saved selection and a valid continuation could each produce a rejected request when composed from the guide.
- Evidence — `platform/internal/mcpadapter/traces.go:580` rejects mixed saved and recorded-ID selectors. The range schema in `platform/internal/mcpadapter/traces.go:218` accepts at most one of `start` and `continuation`. The persistent reader enforces the same exclusivity in `platform/internal/traceanalysis/persistent_range.go:29`.
- Fix — The guide now gives the appropriate selector for each evidence source, uses that selector in recovery instructions, and says to omit `start` when continuing a range. No runtime changes were needed. The agent skill test passed after the correction.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Both real MCP servers discover and perform the saved-upload workflow. Discovery identifies import and removal as mutations and explains the encoded transport ceiling. | Cloud and standalone registrations share the MCP adapter. Preview, confirmation, duplicate handling, import validation, quota, storage and delete use the existing profile operations. | Both profile workflow tests use actual HTTP clients and verify discovery, duplicate cancellation/overwrite, metadata, detailed queries and removal. Cloud quota tests cover unavailable configuration, over-limit saves and replacements. Both transport tests reject a valid encoded oversize request without persistence and save the same original through the raw REST or paired browser path. | Implemented |
| Bounded range reads reconstruct the original through the final range, including an incompatible upload. | `OpenRawRange` opens the authorized regular file without analysis. The common bounded reader binds the cursor to the profile, source, destination, selection, normalized size and opened copy. | Production profile workflows reconstruct multiple ranges before deletion, including with an incompatible reader. Range tests verify UTF-8 boundary encoding, explicit zero, normalized bounds, exact EOF, short read, cancellation and same-size/same-time replacement. | Implemented |
| A different application or revoked Manager cannot reuse the previous selection or continuation. | `openSavedUploadRange` checks Manager permission before opening the file. Signed Cloud admission and saved-analysis authorization run per call. | `TestCloudMCPSavedUploadAccess` covers signed role changes, wrong applications, same-ID copies in different scopes and denied reuse. The signed MCP authentication suite checks the audience and identity checks. | Implemented |
| Standalone discovery, reads, ranges and deletion survive a restart with the target offline. | Standalone passes the persisted upload store into the MCP adapter. Only preview and save depend on target admission. | The real `TestConsoleMCPSavedUploadWorkflow` restarts with the same storage, uses the standalone MCP credential and exercises ordinary and incompatible saved copies. | Implemented |
| Existing trace discovery, evidence fidelity, serialization and budgets continue. | Existing target/transient resolution remains available, and range serialization preserves bytes as text or base64. The upload ID remains bounded while inspection exposes the recorded ID. | The discovery snapshot, full HTTP budget and fidelity tests, long and escaped recorded-ID tests, full related adapter suite and pinned official MCP conformance passed. Saved inventory measured 27,110 bytes and default saved range measured 14,760 bytes. | Implemented |
| Shared transfer supports the retained-run handoff, and browser screen delivery follows the phase plan. | Shared persistent range primitive and existing stream routes preserve the phase's interface paths. | PR 2.4.4 owns screen wiring. PR 2.4.7 owns retained lookup and the saved/retained collision fixture. PR 2.4.15 owns integrated phase verification. | Implemented for PR 2.4.3 |

## Active Project Guardrails

- The design lens records no project-specific guardrails. The platform fidelity requirement is enforced by storing, opening and transferring original bytes. Mutations and current role checks remain in the shared authorized workflow.
- The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces), [upload permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions), and [Phase 4 evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) govern the shared operations, MCP transport limits and phased screen rollout. The change introduces no compatibility shim or version increment.

## Open Questions and Assumptions

None.

## Verification Results

Go commands ran from `platform`. Signed tests used the established disposable PostgreSQL fixture. The initial restricted runs exposed loopback, profile DACL and confined rename restrictions. The same commands passed with scoped permissions for those fixtures.

- FAIL then PASS — `go test ./internal/cloudbackend ./internal/console -run 'Test(CloudMCPSavedUpload|ConsoleMCPSavedUpload)' -count=1 -v` — the restricted environment blocked the database and Windows profile setup. The rerun passed all seven named workflow tests without a fixture skip.
- PASS — `go test ./internal/cloudbackend -run 'Test(CloudMCP(SavedUpload|Authentication|Metadata|ApplicationToolSchemas|PackTransfer)|PostgresSavedUploadRoutes|SavedUpload(RouteAdmission|StorageFailureLogsCause|QuotaReloadAndReplacement|ConcurrentQuotaAdmission))' -count=1 -v` — related signed regressions passed.
- FAIL then PASS — `go test ./internal/traceanalysis ./internal/mcpadapter ./internal/savedupload -run 'Test(PersistentRawTraceRange|Compatible2025Protocol|FullHTTPDefaultTraceResponses|MCPRange|RawRange)' -count=1 -v` — the restricted run failed the confined Windows rename. All three packages passed on rerun.
- PASS — `go test ./internal/mcpadapter ./internal/traceanalysis ./internal/savedupload ./internal/browserapi ./internal/console ./internal/agenteval ./internal/agentskills -count=1`.
- PASS — `go test -race ./internal/mcpadapter ./internal/traceanalysis ./internal/savedupload -run 'Test(PersistentRawTraceRange|Compatible2025Protocol|MCPRangeSerializationRemainsResponsive)' -count=1` — Windows with MSYS2 gcc and cgo enabled.
- PASS — `go run ./internal/buildtool framework-inputs verify` — all 233 pinned inputs. The ignored `.framework-inputs/target` directory was isolated temporarily within the checkout and restored.
- PASS — `go test ./internal/buildtool -count=1` — split from the related suite to use the same temporary input layout as pinned verification.
- FAIL then PASS — `go run ./internal/buildtool mcp-conformance` — the initial profile DACL check failed in the restricted environment. All selected official scenarios passed on rerun.
- PASS — `go test ./internal/agentskills -count=1` — rerun after correcting the companion guide.
- PASS — `git diff --check 74aba26`.
- NOT RUN — `go test ./...` and `go run ./internal/buildtool verify` — integrated phase checks remain with PR 2.4.15.

## Residual Risks and Optional Developer Checks

No optional checks for PR 2.4.3. Phase-close verification still covers browser screens, retained-run collision, and integrated behavior. Installation-volume and live companion evidence remain with their existing owners.

## Disposition

`fixes-applied`. A fresh Step 5 context should review the current change after the companion guide correction.
