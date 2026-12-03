# PR 2.4.4 Code Review — Cycle 5

## Scope and Repository State

Reviewed the complete ticket-scoped working tree against clean baseline `7a4e196`, including tracked changes, removed files and untracked frontend modules, fixtures and plans. The index was empty. The review traced paired Console-only and signed Full Cloud browser routes through REST and HTTP MCP, the shared saved-upload store, and the trace-analysis client. It checked persistence, authorization, response scope, reconnect behavior, processor diagnostics, quota, exact original transfers, and storage failure handling. Earlier review artifacts were excluded from the independent assessment.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Keep the selected evidence source in a completed tool-step lookup

- Location `platform/web/src/observability/TraceRecords.tsx:673`.
- Scenario. Open a saved upload with a `STEP_COMPLETED` record whose recorded action is `CALL_TOOL`. In Records, choose **Step result**. The raw record request carries the selected evidence source, then the related tool-result query omits it. `api/traceAnalysis.ts` defaults the omitted field to `TARGET`. The REST handler in `internal/browserapi/trace_analysis.go` requires the saved analysis source when the field is present.
- Impact. The completed step shows an error and the link to its authoritative result is unavailable in both saved-upload profiles. The same omission also sent a target-source related lookup from a transient imported trace.
- Evidence. The new `TraceRecords.results.test.tsx` regression runs the real analysis client with a transport that rejects a foreign source, as Go does. Before the fix the detail displayed “Select the saved upload identified by the request path” and lacked the **View full tool result** button. After the fix the button opens the expected tool result.
- Fix. Pass the selected source to the paginated lookup, as the nearby final-response and evidence-related lookups already do. Preserve the existing query filter and verified response handling.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Import to a different destination, cancel or confirm overwrite, compare listed bytes and raw originals, inspect through shared navigation | Shared `SavedUploadImport`, `SavedUploadCollection`, `SavedUploadDetail` and `TraceExplorer`; `savedupload.ConfirmSave` revalidates the original and confirmed destination | Both saved-upload Chromium specs compare original and replacement lengths and bytes, navigate the common detail, and count mutations. Signed REST/MCP checks corroborate scope, diagnostic admission and exact bytes. The new completed tool-step regression verifies nested analysis. | Implemented |
| Enforce scope on direct links, preserve per-tab selection and omit Cloud management from standalone | Paired workspace, Cloud application workspace, Manager admission in `cloudbackend/saved_uploads.go`, upload route wrappers keyed by destination | Both browser fixture sets exercise tab and direct-route behavior. `TestPostgresSavedUploadRoutesIntegration` and `TestCloudMCPSavedUploadAccess` run current-scope checks with signed users. | Implemented |
| Open locally without target, see an empty connected destination, confirm import, restart offline, inspect/download, reconnect to the same namespace and delete offline | Local Trace Storage separates transient Open from saved Import. Persistent reads and removes do not depend on the Framework target. | Real paired Windows Playwright and `TestConsoleSavedUploadsOfflineAndAcrossTargets` exercise both targets and the restarted process. | Implemented |
| Cancel offline bulk removal, fail the middle deletion, show progress and the survivor, explicitly retry and preserve external originals/transient evidence | `LocalBulkRemoval` preserves both counts and refreshes collections; `savedupload.deleteAll` traverses committed originals in the persistent store | Windows browser holds the second of three saved originals open, verifies two deletions and one survivor, releases the handle and explicitly retries. Go verifies continuing after failure, scan-error counts and actual storage scope. | Implemented |
| Keep incompatible copy visible and preserve independent raw/delete operations | Shared detail displays both versions; store identity listing and raw transfer do not depend on full inspection | Browser tests in both profiles and Go local/Cloud storage and HTTP suites verify the diagnostics and raw byte equality. | Implemented |
| Use destination-scoped `uploadId` in REST, MCP and browser, including dot-only, long and percent-containing recorded IDs | Canonical lowercase upload identifier validation, filename-stem lookup and saved-analysis contract omit the recorded ID from route and request body | Signed Cloud REST/MCP exercised both dot IDs, 8,193 ASCII bytes and 8,192 escapable bytes. Local Playwright exercised dot, long and percent-containing IDs. Cloud Playwright recorded all item-action paths in its dot-segment case. | Implemented |
| Recover the current view after browser loss and never replay writes; surface processor and quota feedback | Shared browser probe and profile-specific view reload, upload and transfer abort lifetimes, current-authority reads, structured quota handling | Both Playwright profiles reconcile a committed Save after losing its reply. Cloud cases cover view selection, denial, and application-level quota failures. Local verifies retaining the selected saved namespace across reconnect and target change. | Implemented |

## Active Project Guardrails

- `ai/thoughts/design-lens.md` records no active entries.
- `platform/AGENTS.md` requires recorded-data fidelity and in-place contract changes during development. The implementation keeps original bytes and recorded metadata, and switches item identity across the shared store and interfaces without a shim or compatibility-version change.
- The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [upload permissions contract](../future/go-backend-roadmap.md#uploaded-trace-permissions) apply to all ordinary upload actions. Browser uses REST and MCP uses the same underlying authorized operations. The [trace-file contract](../future/roadmap.md#opening-a-trace-file) explicitly scopes cross-namespace bulk deletion to persistent local copies.

## Open Questions and Assumptions

None. The developer's scoped upload-ID decision governs all item routes. Accepted last-successful-rename and concurrent quota behavior are preserved.

## Verification Results

- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — Four packages passed. Actual disposable PostgreSQL signed REST and HTTP MCP cases ran, including Manager admission, role loss, upload identity, quota and original-byte transfer.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test -- savedUploads SavedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider TargetProvider` — 153 focused frontend tests passed before the fix.
- PASS — `npm --prefix web run test` — All 669 frontend tests passed before adding the regression.
- FAIL (expected reproduction) — `npm --prefix web run test -- TraceRecords.results` — The new saved tool-step case displayed the server-equivalent wrong-source diagnostic and failed to find the full result action before the fix.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test -- TraceRecords.results TraceExplorer TraceFailureDiagnostic SavedUploads savedUploads` — 117 tests passed after the fix.
- FAIL (environment) — `go test ./...` taken with the existing ignored Framework `target` directory present — The buildtool version-mismatch case rejected the unexpected tree entry. The standard release verification below isolates that directory temporarily and restores it after checking.
- PASS — `go run ./internal/buildtool framework-inputs verify` — Verified all 233 pinned files with the ignored Framework output outside its scanned tree.
- PASS — `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` — Both standard builds completed after the fix, each passing the full Go suite and all 670 frontend tests. The ignored Framework output was restored after verification.
- PASS — `npm --prefix web run test:e2e` — All 56 Chromium cases passed both before the fix and against the rebuilt executable, including the real Windows middle-deletion failure and retry.
- PASS — `git diff --check 7a4e196`.

## Residual Risks and Optional Developer Checks

The Cloud Playwright fixtures isolate the browser API boundary and the signed Go fixture independently verifies the real Cloud authorization and storage stack. Integrated installed-profile, shared-volume and companion evidence remains with [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). No optional developer check for this ticket.

## Disposition

`fixes-applied`. A fresh independent context must review the corrected change.
