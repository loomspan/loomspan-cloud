# PR 2.4.4 Code Review — Cycle 3

## Scope and Repository State

Full 5-Step Pipeline. Reviewed the working tree and index against `7a4e196`, including the untracked implementation, tests, research, and plans. The index was empty. The review compared the browser flows and saved-upload REST/MCP operations with the ticket, the Phase 4 evidence, the Full Cloud interface contract, and the trace-file and upload permissions contracts. It also traced the user authorization, transfer lifetimes, duplicate checks, and persistence paths beyond the changed files.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Keep confirmed Save within the HTTP request-target limit

- Location. `platform/web/src/api/savedUploads.ts:16`, `platform/internal/browserapi/saved_uploads.go:40`.
- Scenario. The paired Console previews a valid trace with an 8,192-character recorded ID consisting of `<`. The former Save query percent-encoded that field to 24,576 bytes before counting the path, other fields, and headers. The local HTTP server limits header parsing to 16 KiB plus its read buffer.
- Impact. Preview succeeds, but Confirm fails with HTTP 431 before the saved-upload handler can accept the upload. Trace validation and raw file size both permit the original. The signed Go fixture accepts the same recorded identifier through MCP.
- Evidence. A one-test real paired Chromium run initially failed at the Save status assertion with `431`. The production server sets `MaxHeaderBytes` in `platform/internal/webhost/host.go`. The focused Go fixture exercises large escaped and ASCII recorded IDs and cross-interface access.
- Fix. The HTTP preview supplies the existing lowercase SHA-256 `uploadId`. Both HTTP profiles echo it with the confirmed destination, recorded namespace, and original stream. The shared store compares the ID it derives from the submitted trace with the confirmed ID and separately compares the exact recorded namespace. The processor validates namespaces as portable components with a 64-byte limit. The existing MCP `traceId` input goes through the same digest derivation in its adapter. Duplicate and quota checks, optional overwrite, and publication still use the ordinary validated original and destination. The confirmation stays stateless. [Trace-file workflow](../future/roadmap.md#opening-a-trace-file) · [Upload identifier and interface contract](../future/go-backend-roadmap.md#uploaded-trace-permissions)

### [P3] Wait for the imported explorer's initial timeline request

- Location. `platform/web/src/observability/TraceExplorer.test.tsx:476`.
- Scenario. The explorer prints the completed summary before React has run the effect that requests detailed timeline frames. The regression test immediately asserted two frame requests when the summary became visible.
- Impact. Release frontend verification could fail even though imported evidence was correctly independent of the current target.
- Evidence. The serial Cloud coverage run detected only the initial frames request at the pre-rotation assertion. The initial summary commit and the subsequent timeline request are separate effect steps.
- Fix. Supply imported frames for both projections and wait for the rendered timeline frame before rotating the target. Continue asserting the exact request counts and preserved rendered evidence.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Both profiles can save to a destination different from the recorded namespace, cancel or confirm replacing the file, list its exact size, download exact bytes, and open shared diagnostics. Direct links enforce access and standalone omits Cloud management. | Profile modules, `SavedUploadRoutes`, shared collection/import and detail, scoped explorer, Go per-request role and session checks. | Both saved-upload Chromium specs, paired Console integration, and signed PostgreSQL REST/MCP workflow and access tests. | Implemented |
| Temporary Open works with no target. Persistent Import requires a connected permitted target. Saved evidence survives an offline restart, is shared by targets exposing the same destination, and can be removed offline. | Separate transient and saved API routes, local destination picker, persistent Go root, and ID-qualified inspection, raw and removal. | Real paired Chromium open/save/restart/second-target flow and real paired Go persistence tests. | Implemented |
| Offline bulk confirmation and cancellation, middle deletion failure, surviving row, explicit retry, preservation of original files and transient cache, and version-mismatch access to the original. | Local `LocalBulkRemoval`, store `DeleteAll`, and detail actions independent of analysis on mismatch. | Actual Windows held-file failure in Chromium, exact byte checks and retry, deterministic store failure/scan tests, and both mismatch browser paths. | Implemented |
| Tab-local selection and browser-to-Go recovery that rereads the selected screen without a write replay. | URL-scoped selection, transport probe and recovery remount/revision, cancellation and upload action lifetime. | Both profiles' lost-response Chromium scenarios, separate tabs, local target replacement during disconnect, saved diagnostic query recovery, and structured-versus-gateway failure tests. | Implemented |
| Signed roles and application quota apply consistently across interfaces. | Shared `RuntimeState` admission and reads, same-origin Cloud bearer requests, provider-specific structured error adapters. | Signed REST/MCP role, quota, rejected replacement, and transport tests; browser revocation, quota and confirmation outcomes. | Implemented |
| REST, browser, and MCP address the same destination-scoped `uploadId`, including for dot-only, percent-escaped and long recorded IDs. | Scoped store resolution for reads, analysis, streaming, and deletion. HTTP Save now binds to the canonical preview ID independent of recorded ID URL size. | Both browser profiles exercise dot-only IDs. The local browser also covers percent-escape collisions and overlong confirmation. Signed Cloud REST and MCP tests compare selectors and exact originals. | Implemented |

## Active Project Guardrails

- The design lens has no active guardrails. The root project instructions require explicit profile boundaries across REST, browser, and MCP. This change uses the shared authorized operations and keeps all-namespace bulk deletion within the standalone installation under the [trace-file contract](../future/roadmap.md#opening-a-trace-file).
- `platform/AGENTS.md` requires prompt and data fidelity and permits breaking development wire changes in place. The confirmation digest bounds an HTTP selector while the original bytes and exact recorded metadata stay intact. The saved filename and directory format already use the same identifier. No data migration or compatibility-version change was needed.

## Open Questions and Assumptions

None requiring a product decision. The HTTP selector change implements the agreed save behavior and preserves the existing streamed NDJSON and stateless confirmation. The implementation and testing plans and the platform README record the wire change.

## Verification Results

- FAIL, expected before the fix — `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts -g 'recorded ID larger'` — the real paired Console returned 431 on Save after a successful preview.
- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web run test -- savedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider` — 146 tests.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — the actual paired Console, signed PostgreSQL REST, and HTTP MCP cases ran and passed. The Cloud suite saved an escaped ID via signed REST using its preview's ID and read the identical bytes through MCP.
- PASS — `go run ./internal/buildtool framework-inputs verify` — 233 pinned inputs. The initial Console build was blocked by a pre-existing ignored Framework target under the scanned directory. It was temporarily moved out of the scan for verification and restored.
- PASS — `go run ./internal/buildtool build` — Console release, all 669 verified frontend tests with coverage, and the complete Go suite.
- PASS — `npm --prefix web run test:e2e` — 55 tests against the rebuilt Console, including the escaped 8,193-byte ID regression and the real Windows middle-deletion fault.
- PASS — `go run ./internal/buildtool build-cloud` — Cloud release, all 669 frontend tests with coverage, and the complete Go suite on the final serial run. Earlier attempts hit a Caller application-picker timeout while running Chromium in parallel and the imported timeline test race reported above.
- PASS — `npm --prefix web run test -- TraceExplorer -t 'imported evidence does not reset'` — the stabilized imported-evidence test passed independently.
- PASS — `git diff --check 7a4e196`.

## Residual Risks and Optional Developer Checks

Cloud browser behavior is exercised against local authenticated HTTP fixtures. Signed-token PostgreSQL and HTTP MCP tests separately verify the actual Go operations. Installed-volume, integrated phase environment, and live companion evidence remain under [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Disposition

`fixes-applied`. A fresh independent review is required before committing.
