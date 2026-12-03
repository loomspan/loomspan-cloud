# PR 2.4.4 Code Review — Cycle 7

## Scope and Repository State

Reviewed the working-tree implementation against clean baseline `7a4e196`, including untracked browser routes, workflow, clients, fixtures, and tests. Inspected the ticket and approved selector decision, research, implementation and testing plans, both repository instructions, the design lens, and the Phase 4 and roadmap contracts. The review traced paired and Cloud browser operations through Go REST, HTTP MCP, confinement, compatibility validation, and the shared persistent store. There were no staged implementation edits. No prior review artifacts were used.

## Findings

No actionable findings remain.

## Findings Resolved in This Context

### [P2] Preserve Trace Storage when a pending target connection finishes

- Location — `platform/web/src/target/TargetProvider.tsx:43` and `:59`.
- Scenario — Start Connect on the target screen, select Trace Storage using the sidebar while the request is pending, and let Go return the new target scope.
- Impact — The provider uses the route policy captured at the start of Connect and redirects the tab to `/`. The user loses the selected saved-upload view when the target scope changes.
- Evidence — The new real Console browser test in `platform/web/e2e/local-saved-uploads.spec.ts:414` held the explicit Connect request, observed the Saved uploads heading, released the request, observed the connected instance, and received `/` where it expected `/trace-storage?namespace=default` against the pre-fix binary.
- Fix — Check the latest committed route policy when applying the new scope or handling `TARGET_CHANGED`. This keeps the current saved-upload route and its query while preserving the normal Overview redirect on target-dependent screens. The existing provider tests check the normal redirect and target-change error handling.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Both profiles preview and save to a permitted destination independent of the recorded namespace, confirm or cancel duplicates, compare exact sizes and bytes, and use the same explorer. Direct links and profile navigation enforce access. | `SavedUploadRoutes.tsx`, `SavedUploads.tsx`, and `SavedUploadDetail.tsx` bind the same screens to separate profile transports. The Cloud Go operations recheck Manager access in the destination, and standalone routes sit behind pairing. | The real paired local and authenticated Cloud Chromium workflows assert preview, Save, Cancel, Overwrite, bytes and size, shared Records navigation, and access. `TestPostgresSavedUploadRoutesIntegration` and `TestCloudMCPSavedUploadAccess` cover real signed authorization. | Implemented |
| Open offline without saving, explicitly import once connected, restart offline, inspect and download, then use an independent target with the same destination and delete offline. | `TraceStorage.tsx` keeps the transient cache and opener. `SavedUploadRoutes.tsx` combines connected namespaces and persisted destinations. Paired reads and removal use the saved store independently of target access. | `local-saved-uploads.spec.ts` restarts the actual executable using the same profile and exercises both target identities. `TestConsoleSavedUploadsOfflineAndAcrossTargets` and `TestConsoleMCPSavedUploadWorkflow` corroborate persistence and raw bytes. | Implemented |
| Bulk cancel, confirm, continue after the second failure, retain survivor, retry and preserve sources. An incompatible stored upload exposes both versions and allows raw download and deletion. | `SavedUploads.tsx` displays explicit confirmation and result counts. `savedupload/reads.go` continues per upload, and `SavedUploadDetail.tsx` shows raw and delete on a compatibility diagnostic. | Chromium exercised an actual Windows held file handle and successful explicit retry in the disposable profile. Both browser profiles cover incompatible copies. Go checks deterministic removal order, scan-error counts and the reader compatibility change. | Implemented |
| Use the approved destination-scoped upload ID throughout REST, MCP and browser. Preserve recorded IDs and original bytes. | `savedupload/workflow.go` binds the preview and confirmation to existing filename-derived identity. REST and browser item paths and analysis use the upload ID. MCP uses the same store selection and keeps its recorded-ID confirmation input. | Browser and signed Go tests exercise `.` and `..`, long recorded IDs, and original-byte transfer. Local browser checks independently addressable literal percent and slash IDs. Tests confirm old item selectors are rejected. | Implemented |
| Keep per-tab selection, reload reads on reconnect and avoid mutation replay. Preserve diagnostics and authorized storage actions. | `browserReachability.ts`, `App.tsx`, `CloudApplicationWorkspace.tsx` and the saved view adapters separate gateway/network from structured application errors. `TargetProvider.tsx` checks the current route at completion. | Browser tests cover independent tabs, loss after a committed Save, no second Save attempt, current detail recovery, structured Cloud quota 503, denied access after refresh, and pending target connection during navigation. Focused frontend tests cover stale detail, transport shape and streaming download. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- The platform fidelity rule is preserved. Saved originals flow through the existing validator and raw byte paths. Scope and role checks govern access, and no prompt or trace data transformation was introduced.
- The development-stage selector change replaces the old item contract in place and keeps the existing saved filename format. No compatibility shim or compatibility-version increment was added.
- The Full Cloud interface and upload permissions contracts govern common destination-scoped operations. The roadmap's trace-file contract assigns cross-namespace bulk removal to the paired local installation.

## Open Questions and Assumptions

None.

## Verification Results

- FAIL on the pre-fix binary — `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts -g 'pending target connection completes'` — the connect request succeeded and redirected the selected Trace Storage view to `/`.
- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web run test -- savedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider` — 146 tests on the reviewed baseline.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — real paired Console, signed PostgreSQL REST and HTTP MCP, including the opaque ID, role, quota and workflow cases.
- PASS — `go run ./internal/buildtool framework-inputs verify` — all 233 pinned files.
- PASS — `go run ./internal/buildtool build` — rebuilt the standalone executable, with 670 frontend tests and the standard Go suite passing.
- PASS — `go run ./internal/buildtool build-cloud` — rebuilt the Full Cloud executable, with 670 frontend tests and the standard Go suite passing. Restored the ignored Framework target directory after both builds.
- PASS — `npm --prefix web run test:e2e` — all 57 Chromium tests passed after the fix, including the pending target connection regression and the real Windows held-file failure and retry.
- PASS — `git diff 7a4e196 --check`.

## Residual Risks and Optional Developer Checks

Cloud Chromium tests use authenticated contract fixtures. Real Cloud HTTP REST and MCP are independently exercised against disposable PostgreSQL. The installed combined environment and external live companion scenarios belong to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). No optional developer check gates this ticket.

## Disposition

`fixes-applied`. Start a fresh Step 5 review context for the updated implementation.
