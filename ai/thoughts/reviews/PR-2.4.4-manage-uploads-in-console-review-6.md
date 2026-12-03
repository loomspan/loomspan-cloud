# PR 2.4.4 Code Review — Cycle 6

## Scope and Repository State

- Reviewed the Full 5-Step Pipeline change against `7a4e196`, with an empty index and ticket-scoped tracked and untracked implementation files. The scope includes the linked PR 2.4.2 selector update, Go storage and profile adapters, browser transports and views, test fixtures, and README. Prior review artifacts were excluded from the review inputs.
- Traced saved uploads through the paired and signed-in browser routes, REST, HTTP MCP, store snapshots, the shared explorer, and original-file transfer. Compared the access, overwrite, quota, offline access, and navigation behavior with the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces), [trace file contract](../future/roadmap.md#opening-a-trace-file), [Console navigation contract](../future/roadmap.md#console-navigation-and-modules), and [upload permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions).

## Findings

No actionable findings remain after the correction below.

## Findings Resolved in This Context

### [P1] Keep reconnecting until the paired session can be revalidated

- Location `platform/web/src/app/App.tsx:42` and `platform/web/src/security/BrowserSessionProvider.tsx:94`.
- Scenario. After a browser disconnect, the public profile responds but the first paired bootstrap response is lost. The previous implementation invoked the ordinary pairing loader. The transport error discarded the browser's memory credentials, rendered **Pair this browser**, and removed the only reconnect probe.
- Impact. An existing paired tab could remain on the pairing screen after the connection recovered. The user could no longer inspect a save that had already committed without manually restoring the page.
- Evidence. The focused Chromium regression against the pre-fix binary timed out waiting for the saved row. Its captured page showed **Pair this browser**. The final case drops the bootstrap reply after Go accepts it, asserts a subsequent bootstrap attempt, checks the saved row and exactly one Save, and separately checks the authoritative `SESSION_REQUIRED` path.
- Fix. Keep the probe mounted in the paired shell and keep **Disconnected** until the abortable bootstrap returns. A failed recovery attempt preserves the current paired state so the probe can retry. A definitive session rejection restores the pairing screen. The route remounts with fresh session and target data after recovery, preserving its URL and rereading current state.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Preview the recorded namespace, confirm a different permitted destination, cancel or confirm overwrite, and inspect the same evidence with exact size and bytes in both profiles. Enforce current access and profile navigation. | `SavedUploadRoutes.tsx`, `SavedUploads.tsx`, `SavedUploadDetail.tsx`, `savedUploads.ts`, Cloud role checks, and paired tab/CSRF checks. | Local and Cloud saved-upload Chromium specs, signed `TestPostgresSavedUploadRoutesIntegration`, and `TestCloudMCPSavedUploadAccess`. | Implemented |
| Open temporary evidence without a target. Verify an empty connected collection, persist by explicit confirmation, reopen offline after restart, share the destination across targets, and delete offline. | `TraceStorage.tsx`, the local route wrapper, `console/saved_uploads.go`, and the persistent `savedupload` store. | Real paired Chromium and `TestConsoleSavedUploadsOfflineAndAcrossTargets`, using independent targets and a reused temporary profile. | Implemented |
| Cancel or confirm offline bulk deletion across namespaces. Leave the failed middle item visible, retry it, and preserve source files and temporary evidence. | `LocalBulkRemoval`, the paired bulk handler, and the store's committed-file scan. | Real Windows held-file Chromium failure and retry, `TestSavedUploadDeleteAllContinues`, and `TestLocalSavedUploadRoutes`. | Implemented |
| Show parser, quota, and compatibility feedback. Keep raw transfer and deletion available for stored version mismatches. | `UploadError`, saved detail and collection actions, `downloadTrace.ts`, and parser-independent scoped raw and delete handlers. | Browser and transport tests, `TestSavedUploadVersionMismatch`, and signed REST/MCP workflow and quota fixtures. | Implemented |
| Use the approved destination-scoped `uploadId` for detail, analysis, raw and deletion, while preserving the full recorded `traceId` for confirmation and diagnostics. | Shared filename-stem selector, paired and Cloud REST route families, MCP adapter, and nested explorer-bound requests. | Actual signed `TestCloudMCPSavedUploadOpaqueIDs` for both dot segments and large IDs, browser opaque routes and literal escape collisions, and nested analysis scope tests. | Implemented |
| Keep tab-local selection, reread current view and diagnostics on reconnect, and require a new request for any repeated write. | Paired shell, shared reachability probe, Cloud workspace and query-scoped explorer. | Browser lost-reply and detail reload cases in both profiles. The paired regression covers bootstrap response loss and re-pairing after expiry. | Implemented |

## Active Project Guardrails

- The design lens records no additional project-specific guardrails. The platform's data-fidelity rule is reflected in exact byte comparisons, source-scoped diagnostics, and use of the normal authentication and authorization paths.
- The pre-release contract applies consistently to REST item selectors and callers. The approved change reuses the same stored stem and existing MCP selection without a legacy reader, stored-format change, or compatibility-version increment. The local-only bulk path follows the [trace file contract](../future/roadmap.md#opening-a-trace-file).

## Open Questions and Assumptions

- None. The browser recovery correction follows the existing navigation contract. Go still decides session access and destination permissions.

## Verification Results

- FAIL before the correction — `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts -g 'reconciles a saved upload'` — the first revalidation transport failure stranded the tab at pairing.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test -- savedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider` — 146 focused frontend tests before the browser correction. Both release builds repeat the frontend verification.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — actual paired, filesystem, and signed PostgreSQL REST/MCP cases ran. The disposable-fixture rerun superseded the sandbox's DACL, confined rename, and loopback failures. The browser correction did not change Go behavior.
- PASS — `go run ./internal/buildtool framework-inputs verify` — 233 pinned inputs.
- PASS — `go run ./internal/buildtool build` — rebuilt standalone with all 670 frontend tests, typecheck, and the Go suite.
- PASS — `go run ./internal/buildtool build-cloud` — rebuilt Cloud with all 670 frontend tests, typecheck, and the Go suite. Restored the pre-existing ignored Framework target after both builds.
- PASS after the correction — `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts -g 'reconciles a saved upload'` — the existing paired session survives the discarded bootstrap response and the reread finds the saved row. A later structured 401 restores the same tab's pairing screen.
- PASS — `npm --prefix web run test:e2e` — all 56 Chromium cases passed against the rebuilt bundle, including the real held-handle Windows deletion fault and reconnect retry. The disposable-profile rerun superseded the earlier sandbox launch failures.

## Residual Risks and Optional Developer Checks

- Installed-volume and live companion interoperability remain part of [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). Chromium uses the real paired executable for standalone persistence and a signed-in contract fixture for the Cloud browser workflow. The separately run signed fixture provided real Cloud REST and MCP evidence. No optional developer checks apply to this ticket.

## Disposition

- `fixes-applied`. Launch a fresh Step 5 context before committing.
