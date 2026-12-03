# PR 2.4.4 Code Review — Cycle 4

## Scope and Repository State

Reviewed the full ticket diff against clean baseline `7a4e196`, including unstaged and untracked production and test files. Read the ticket and its approved selector decision, research, implementation and testing plans, repository instructions, Phase 4 completion evidence, and the governing contracts. Review and verification covered browser behavior in both profiles, the shared store, paired REST and MCP, and signed Full Cloud REST and MCP. The index was empty when reviewed.

## Findings

No actionable findings remain after the changes below.

## Findings Resolved in This Context

### [P2] Apply late Cloud access denials to the current view

- Location `platform/web/src/observability/SavedUploadRoutes.tsx:114`
- Scenario. Start a Cloud raw download, trigger a successful focus refresh in the same tab, then lose application permission before the download responds.
- Impact. The action displayed the 403 message but left the prior trace row and import and removal controls visible until later discovery. The server still enforced current application permissions.
- Evidence. The Playwright case in `cloud-saved-uploads.spec.ts` holds the download, verifies the fresh discovery and list while the user is still Manager, revokes access, then releases the download. The pre-fix bundle shows the denial and still renders the row.
- Fix. Associate the denial with the latest committed workspace refresh inside the scoped view, while retaining scope isolation and letting a later refresh recheck authorization. The regression asserts that both the row and the import action disappear.

### [P3] Await the loaded final-response action in the record regression test

- Location `platform/web/src/observability/TraceRecords.results.test.tsx:124`
- Scenario and evidence. The first standard build reached the mounted result region during the async read and observed `Loading details…` when the test expected the final-response description.
- Impact. Load timing could cause the shared records regression test to fail despite correct final evidence.
- Fix. Await the model-response action before asserting the explanatory text. Both existing assertions remain.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Both profiles confirm a different destination, cancel and confirm duplicates, preserve exact sizes and raw bytes, and open shared diagnostics. Direct access and module selection follow the profile. | `SavedUploadRoutes.tsx`, `SavedUploads.tsx`, `SavedUploadDetail.tsx`, `TraceExplorer.tsx`, `modules.tsx`, and both profile authorization entry points. | Both saved-upload Chromium suites, including independent tabs, unpaired local direct links, Cloud Caller and inaccessible routes, access withdrawal, and the new late-denial regression. Signed `TestPostgresSavedUploadRoutesIntegration`, `TestCloudMCPSavedUploadWorkflow`, and `TestCloudMCPSavedUploadAccess` corroborate authorization and original bytes. | Implemented |
| Open offline temporarily, connect to an empty collection, save only on confirmation, then list, inspect and download after restart, reconnect a different target with the same destination, and remove offline. | Separate transient Open and confirmed Import entry points in `TraceStorage.tsx` and `SavedUploadRoutes.tsx`, backed by the persistent store and the local target authorization boundary in `console/saved_uploads.go`. | Real paired Chromium starts, restarts and re-pairs one standalone profile and switches between two loopback targets. `TestConsoleSavedUploadsOfflineAndAcrossTargets` corroborates the server and persistent store. | Implemented |
| Cancel bulk deletion offline, continue after the second of three removals fails, show counts and retry the survivor. Source files and transient evidence survive. Stored mismatches remain downloadable and removable with both versions shown. | Shared `LocalBulkRemoval`, standalone namespace discovery, `savedupload.Store`, and the saved detail's independent raw and removal controls. | Real Windows Chromium held a read/write-shared handle on the second committed file, verified the two removals and original survivor, then explicitly retried it. `TestSavedUploadDeleteAllContinues`, `TestLocalSavedUploadRoutes`, and both profile mismatch journeys corroborate the outcomes. | Implemented |
| Recorded IDs remain exact while item selectors are bounded and destination-qualified. | Store list and save entries, the opaque `uploadId` routes in both REST surfaces, and the same selected ID in browser analysis and MCP without placing the recorded ID in a URL. | Chromium covers both dot segments in both profiles, literal percent escape identity after reload, and a long local recorded ID. Signed `TestCloudMCPSavedUploadOpaqueIDs` exercises both dot segments and the long IDs through real REST and MCP with exact byte comparisons. | Implemented |
| Browser recovery refreshes the selected read view without replay. Validation, mismatch and quota feedback remain scoped. | `browserReachability.ts`, paired session revalidation, workspace recovery, and separate structured and transport errors in the shared browser clients. | Both profiles lose a save reply and public probes, recover the same selection, and record one Save. Paired recovery exercises the ordinary re-pair barrier, and Cloud quota and alternate-destination rejection run against browser fixtures and signed Go boundary tests. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The platform's data-fidelity rule holds through exact original-byte comparisons and unchanged trace metadata in the fixtures.
- The development-stage contract applies the approved selector replacement directly, with the existing filename stem and no stored-format or compatibility-version change. The old selector appears only in historical requirements with its supersession noted and in rejection coverage.
- Full Cloud browser, REST and MCP use the same destination and Manager boundary. Standalone bulk deletion follows the local-only contract. The accepted overwrite and concurrent admission rules remain in the shared Go implementation. [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Trace-file contract](../future/roadmap.md#opening-a-trace-file) · [Upload permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions)

## Open Questions and Assumptions

- None. The late-denial fix follows the existing current-permission behavior and keeps the prior refresh and alternate-destination rules.

## Verification Results

- PASS — `go run ./internal/buildtool framework-inputs verify` — verified all 233 pinned files. The checkout's ignored Framework build output was temporarily moved and restored.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — named paired Console, saved-upload store and signed PostgreSQL REST and HTTP MCP tests executed successfully.
- PASS — `go test ./...` — complete Go suite with the disposable fixture settings.
- FAIL before fix — `npm --prefix web run test:e2e -- cloud-saved-uploads.spec.ts -g 'download is denied after a focus refresh'` — reproduced the stale row on the pre-fix bundle.
- FAIL on first rebuild — `go run ./internal/buildtool build` — reproduced the async final-response test timing issue and corrected the test assertion.
- PASS after fixes — `go run ./internal/buildtool build` — typechecking, 669 frontend tests with coverage, complete Go verification, and standalone executable.
- PASS after fixes — `go run ./internal/buildtool build-cloud` — typechecking, 669 frontend tests with coverage, complete Go verification, and Full Cloud executable.
- PASS after fixes — `npm --prefix web run test:e2e -- cloud-saved-uploads.spec.ts -g 'download is denied after a focus refresh'` — the late 403 immediately withdrew the trace row and import action.
- PASS after fixes — `npm --prefix web run test:e2e` — all 56 Chromium tests passed, including the actual middle-deletion failure, both profile recovery workflows, and the new permission regression.
- PASS — `git diff --check 7a4e196` — checked the tracked ticket diff.

## Residual Risks and Optional Developer Checks

- The Cloud Chromium fixture exercises the real embedded browser bundle and mocked Cloud HTTP responses. Actual backend parity was independently tested with signed REST and HTTP MCP against disposable PostgreSQL. Integrated installed-profile and companion evidence belongs to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).
- No optional developer checks for this ticket.

## Disposition

- `fixes-applied`. Re-reviewed the full ticket after the two fixes. The authorized changes and verification need a fresh independent cycle.
