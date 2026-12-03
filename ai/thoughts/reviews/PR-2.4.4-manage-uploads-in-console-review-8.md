# PR 2.4.4 Code Review — Cycle 8

## Scope and Repository State

Reviewed the cumulative working tree against clean baseline `7a4e196` in the Full 5-Step Pipeline. The index was empty. Review included the modified and untracked Go and browser implementation, fixtures, tests, documentation, and ticket handoffs. The ticket, research, implementation plan, testing plan, and governing Phase 4 and future contracts provided the intended behavior. Prior review artifacts were excluded.

Traced preview and confirmation from the browser through each profile adapter to validated storage and atomic publication. Checked destination-level access and current roles, individual and bulk deletion, retained originals on failed validation and reader incompatibility, exact length and bytes, lost replies, and scope isolation in the shared explorer. Checked response and request selectors, the lifetime of reads and actions, and path confinement. The browser uses the same authorized operations as Cloud REST and MCP. Cross-namespace bulk removal belongs to Console-only under the [trace-file contract](../future/roadmap.md#opening-a-trace-file), and remaining files are visible in their destination-specific collections with the bulk result and retry action retained in Trace Storage.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This review made no implementation or verification fixture edits.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Both profiles propose and confirm independent recorded and destination namespaces, cancel or confirm an overwrite, show exact size, download exact bytes, and open through shared diagnostics. | `SavedUploadRoutes.tsx`, `SavedUploads.tsx`, `SavedUploadDetail.tsx`, `TraceExplorer.tsx`, paired and Cloud `savedUploads.ts` adapters, and `savedupload/workflow.go` | Both saved-upload Playwright specs compare original and replacement bytes and use the common trace fixture. Go tests cover rejected replacements and independent raw reads. | Implemented |
| Enforce paired standalone and Manager-or-Owner Cloud access on direct links. Keep application and namespace selection tab-local, and expose only each profile's modules. | `app/modules.tsx`, `CloudApplicationWorkspace.tsx`, `SavedUploadRoutes.tsx`, `browserapi/saved_uploads.go`, Cloud `saved_uploads.go` and `mcp_saved_uploads.go` | Browser tests cover pairing, independent tabs, withheld Cloud commands, direct Caller and inaccessible routes, and role loss. Signed PostgreSQL REST and HTTP MCP exercise actual access. | Implemented |
| Open without a target as transient evidence, then save only to a permitted current target destination. Restart offline, inspect and download, see the same namespace with a second target, confirm duplicate handling, and delete individually offline. | `TraceStorage.tsx`, `SavedUploadRoutes.tsx`, `console/saved_uploads.go`, and `savedupload/reads.go` | `local-saved-uploads.spec.ts` drives real paired Console processes and two loopback targets. `TestConsoleSavedUploadsOfflineAndAcrossTargets` verifies persistence and scope. | Implemented |
| Confirm bulk removal across local namespaces, report a failed middle removal, keep its row and originals, retry explicitly, and preserve the transient cache. | `SavedUploads.tsx` `LocalBulkRemoval`, `browserapi/saved_uploads.go` `deleteAllSavedUploads`, and `savedupload/reads.go` `deleteAll` | Windows Chromium exercises a real file handle denying deletion of the second file. `TestSavedUploadDeleteAllContinues` verifies the loop and survivor, and the frontend tests verify partial scan-error counts. | Implemented |
| Report recorded and expected versions and preserve raw download and delete for incompatible stored uploads. Show ordinary validation and quota diagnostics. | `SavedUploadDetail.tsx`, `SavedUploads.tsx` `UploadError`, and `cloudbackend/saved_uploads_rest.go` | Local and Cloud Chromium mismatch scenarios, signed REST/MCP checks, rejected overwrite tests, and quota-unavailable and quota-exceeded UI cases. | Implemented |
| Recover the selected route and diagnostic query after browser disconnect with refreshed reads and no write replay. Distinguish application or target diagnostics from browser loss. | `app/browserReachability.ts`, `app/App.tsx`, `security/BrowserSessionProvider.tsx`, `CloudApplicationWorkspace.tsx`, and `SavedUploads.tsx` `useUploadActions` | Local and Cloud Chromium lose a committed save reply and count one save request. Browser tests cover saved selection across a simultaneous target change and detail recovery, and frontend transport tests check structured errors. | Implemented |
| Use scoped opaque `uploadId` consistently. Keep exact recorded `traceId` for metadata and duplicate semantics, and manage dot segments, percent escapes, and long IDs safely. | `api/savedUploads.ts`, `savedupload/reads.go`, `savedupload/workflow.go`, local and Cloud REST routes, and MCP adapters | Chromium dot-only and escaped-ID scenarios, standalone long-ID save and analysis, and `TestCloudMCPSavedUploadOpaqueIDs` against signed REST and HTTP MCP. | Implemented |

## Active Project Guardrails

- The design lens records no additional active guardrails. File confirmation, persistence, analysis, and download preserve the recorded data and original bytes. Pairing and application permissions govern access. No content transformation was added.
- The approved development-stage selector change updates REST and browser contracts in place and reuses the existing MCP and stored identifiers without a compatibility alias, storage migration, or compatibility-version increment. The supersession is recorded in [PR 2.4.2](../tickets/PR-2.4.2-scope-saved-upload-operations.md) and [PR 2.4.4](../tickets/PR-2.4.4-manage-uploads-in-console.md).

## Open Questions and Assumptions

- No product decision remains. The existing standard profile executables were built from the production source under review and were reused for this cycle's Chromium run.

## Verification Results

- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web run test -- savedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider` — 146 tests.
- FAIL — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` in the default sandbox — Windows filesystem confinement blocked profile DACL and atomic rename fixtures, and the loopback PostgreSQL fixture was unreachable.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` in the working fixture environment — real paired Console, saved store, signed PostgreSQL REST and HTTP MCP cases ran, including all four opaque ID subtests.
- PASS — `npm --prefix web run test:e2e` — 57 Chromium tests, including the real Windows middle-file deletion failure and retry.
- FAIL — `go run ./internal/buildtool framework-inputs verify` with the pre-existing ignored Framework output in the input tree — the input manifest correctly rejected the extra `target` directory.
- PASS — `go run ./internal/buildtool framework-inputs verify` with the ignored output temporarily held outside the input tree — 233 pinned files.
- PASS — `go run ./internal/buildtool verify` — build and fixture verification, 670 frontend tests with coverage, asset generation and manifest verification, and the complete Go suite. The pre-existing ignored Framework output was restored after verification.
- PASS — `git diff --check 7a4e196` — tracked change check. Untracked production, test, research, and plan files also passed `git diff --no-index --check -- /dev/null <path>`.

## Residual Risks and Optional Developer Checks

- Browser Cloud coverage uses authenticated HTTP fixtures and independently verifies signed REST and MCP against PostgreSQL. The combined installed-volume and live companion walkthrough remains with [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). No developer check is required for this ticket.

## Disposition

- `clean`
