# Saved uploads in Console Testing Plan

## Change Summary

Verify that both profiles use their existing authorized upload operations through the common Trace Storage and Trace Explorer screens. Verify the standalone distinction between temporary Open and persistent Import, the persistent collection across target and Console restarts, and partial local removal. Use the same checked-in Framework trace corpus in both profiles. [Implementation plan](PR-2.4.4-manage-uploads-in-console.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Destination and authorization | Recorded namespace or previous tab selection used as destination. Caller or revoked role reaches data through a direct URL. | Browser path, selectors, signed-token scopes in Go, and independent tabs. |
| Confirmation and bytes | Preview writes, cancellation changes originals, overwrite bypasses confirmation, or raw download changes bytes. | Request counts, a valid replacement of different size with the same trace ID, exact before/after file comparison, and upload response checks. |
| Shared diagnostics | Target/client coupling, stale cursor, or evidence from a same-ID upload in another scope. | Explorer tests for source, qualified key, request family, and late responses. Playwright opens an actual saved local trace. |
| Offline operation | Transient Open becomes persistent, a target dependency blocks offline reads, or storage is lost at restart. | Actual paired Console process, preserved disposable profile on restart, separate loopback targets, and persistent/transient comparisons. |
| Partial removal | Bulk affects transient/source files, hides a failed upload, or skips later files. | Live standalone browser success and failure/retry, deterministic Go storage and response coverage, and source-file assertions. |
| Browser recovery | App-level 503 shows “Disconnected”, lost reply replays a write, or prior scope updates current view. | Browser loss after committed Save and isolated transport tests. |
| Compatibility and transfer | Mismatch hides original actions, ordinary quota errors appear as duplicates, or a large raw response takes a typed/text buffering path. | Stored mismatch readback, explicit Cloud error fields, streaming test sink, and native attachment byte comparisons. |

## Existing Coverage and Environment Constraints

- `platform/web/e2e/portable-trace-import.spec.ts` and `platform/web/src/observability/TraceStorage.test.tsx` cover the existing transient action, drag/drop, validation, and storage behavior. Update UI selectors where the new Open terminology differentiates it from saved import. Keep existing assertions about wrong versions and temporary scope.
- `platform/web/e2e/cloud-applications.spec.ts` seeds a local Cloud browser session and exercises the mounted Cloud workspace with intercepted same-origin Go API contracts. Use the same pattern for Cloud browser upload coverage and keep independent real signed-token and HTTP MCP verification in `platform/internal/cloudbackend`. This ticket supplies the browser work. PR 2.4.15 integrates a signed-token real Cloud backend, browser, and local MCP across the phase stack.
- `TestConsoleSavedUploadsOfflineAndAcrossTargets`, `TestSavedUploadDeleteAllContinues`, and `TestLocalSavedUploadRoutes` already prove actual Go persistence, the real store loop's second-of-three fault through its removal callback, and partial response shapes respectively. Continue to run them. Extend the deterministic store fixture if needed so a real, listable valid trace is the failed item and all three attempts, identities, and surviving/retried partial counts are checked.
- From `platform`, use Go 1.26.5, Node 24.18.0, npm 12.0.2, and the locked Chromium from `@playwright/test`. Expose the locally provisioned exact binaries on PATH and point `PLAYWRIGHT_BROWSERS_PATH` at the installed browser cache when needed. `framework-inputs verify` requires only locked inputs in its scanned tree. If a pre-existing ignored `.framework-inputs/target` is present, preserve it intact by temporarily holding that exact path outside the scanned tree and restoring it after verification. Do not regenerate or edit locked trace files. Read credentials from the disposable fixture's password file, and keep them out of output.
- For Cloud actual REST and MCP tests, use `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGDB` (a dedicated `loomspan_test_*` database), `LOOMSPAN_TEST_PGUSER`, and `LOOMSPAN_TEST_PGPASSWORD_FILE` (absolute fixture path). The repository helper hard-codes loopback and creates/drops per-test databases. Confirm required cases actually execute by running the focused Go command with `-v`. On Windows, a sandbox that blocks loopback, profile DACL setup, or `os.Root.Rename` needs a narrowly scoped rerun of the affected disposable fixture command in the working environment. A verified rerun supersedes that sandbox failure.

## Failing Test First

- Name. Opens a local file, then saves it only after destination confirmation.
- Type. Playwright with the standalone Go executable.
- Location. `platform/web/e2e/local-saved-uploads.spec.ts`.
- Arrange/Act/Assert. Pair while offline. Open the common NDJSON trace and observe the shared explorer. Connect a controlled target with two allowed namespaces. Select Trace Storage and assert its empty saved collection. Pick the same file in Import, observe the recorded and different selected destination before Save, and assert no saved item until confirming. Verify the saved row under the selected destination.
- Expected pre-fix failure. The paired browser has no saved collection, namespace chooser, or persistent Import confirmation. Run the focused case against the baseline embedded bundle and record the first missing behavior.
- Observed on the baseline embedded bundle. `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts` opened the temporary trace in Trace Explorer and failed at the missing **Saved uploads** heading after returning to Trace Storage. The first sandboxed attempt stopped before pairing at Windows profile creation. The scoped disposable-profile rerun reached the expected assertion.

## Tests to Add or Update

### 1. `route saved evidence through an explicit destination and source`

- Type. Vitest contract and focused React regression.
- Location. `platform/web/src/api/savedUploads.test.ts`, `platform/web/src/observability/TraceExplorer.test.tsx`, `platform/web/src/observability/TraceFailureDiagnostic.test.tsx`.
- Proves. Local paired and Cloud bearer routes use exact HTTP methods, encoded scope, media types, CSRF rules, and Save selectors. Preview sends one raw file and only `mode=preview`. Save sends the same bytes with confirmed facts and destination. A 204 succeeds without JSON, and partial bulk 503 keeps counts. Explorer nested requests, including failure diagnostics and paged/raw record and content calls, bind to the selected saved item. Render outside a target provider and verify no target catalog fetch or target link. A recorded namespace different from the request namespace is valid. Reject a wrong evidence source or unexpected target scope. Hold an old scoped detail or continuation, change to another same-ID destination, and resolve the old promise after the new read. Verify old facts/links cannot paint. Keep existing target scope/rotation and imported evidence regression coverage. Send the canonical upload ID in the saved item path and leave the recorded trace ID out of saved analysis bodies. Reject noncanonical item IDs before transport.
- Inputs and boundary. Mock same-origin fetch or the bound client with existing analysis fixtures. Assert local JSON and Cloud top-level structured errors, including duplicate, version mismatch, quota fields, quota unavailability, and gateway versus structured 503. Include empty/null collections and an empty allowed list.

### 2. `transfer original bytes with current bearer authorization`

- Type. Vitest.
- Location. `platform/web/src/cloud/downloadTrace.test.ts`.
- Proves. A browser-provided writable file sink receives streamed chunks in order without a whole-body or text conversion. Test picker cancellation before network, streamed body failure, abort during scope change, writer error, and structured denial. A file dialog cancellation causes neither GET nor replay. Standard Blob download uses the exact response body and cleans up its object URL. One active download uses the existing authenticated read and exposes no bearer in the URL. Cover a generated large stream with a bounded counting sink and assert the streaming path never calls `blob`, `arrayBuffer`, or `text` on success. Keep actual byte counts small in the normal browser fixtures.
- Inputs and boundary. Mock writable sink or the anchor handoff. Playwright compares a standard Chromium browser download, with the native file picker path disabled in that specific test so it can assert the completed file event.

### 3. `confirm and inspect saved uploads offline and across targets`

- Type. Chromium through the real paired Console and loopback Framework-like fixtures.
- Location. `platform/web/e2e/local-saved-uploads.spec.ts`, `platform/web/e2e/fixtures/consoleProcess.ts`, and `platform/web/e2e/portable-trace-import.spec.ts`.
- Inputs and boundary. Extend `consoleProcess` to stop and await the first child and start another using the same temporary profile and workspace with the ordinary flags. The second startup supplies its own origin and pairing URL, and test teardown waits for every child before removing its temp directories. Reuse the target endpoint response shape from `target-context.spec.ts` and the authenticated namespace rows from `savedUploadTarget` in the Go integration test. Give targets different instance IDs and credentials. Use files in the Playwright temp directory derived from `single-attempt-success.ndjson`. Use a valid CRLF variant for a different size and identical trace ID, matching the existing store test technique.
- Proves. Open with no target and verify the shared explorer; directly read the saved namespace list while paired and observe no saved copy. Connect A, observe an empty permitted collection, preview the file, and show recorded and selected destination. Use a different allowed namespace. Confirm Save and check requests and row byte count. On duplicate Cancel, inspect old size and exact downloaded bytes and assert no overwrite request. Repeat and explicitly Overwrite, checking the new size and bytes. Start a sibling tab and verify its destination selection is independent. Load a direct local detail unpaired and verify the pairing barrier. Confirm standalone menu/route omission of Cloud management.
- Restart while target A is unavailable and pair using the restarted process. Navigate through the persisted destination, open the same saved evidence in Trace Explorer, select a detailed view such as Records, and download unchanged bytes. Connect B exposing the same confirmed namespace and verify the same row and duplicate prompt. Cancel; stop B, then delete offline and verify the saved row disappears while the source file still matches. Validate that a Go-connected but target-offline browser can still inspect and remove, and presents the ordinary target diagnostic if a pending import loses its target.

### 4. `cancel, partially delete, and retry all saved uploads across namespaces`

- Type. Chromium with real paired Console for disposal, plus deterministic store and HTTP checks.
- Location. `platform/web/e2e/local-saved-uploads.spec.ts`, `platform/internal/savedupload/store_test.go`, and `platform/internal/browserapi/saved_uploads_test.go`.
- Proves. Save two real uploads across two local namespaces. Open separate transient evidence and disconnect the target. Verify the exact confirmation text. Cancel sends zero requests and both saved rows remain. Confirm once, check one request, two deleted/zero failed, both collections empty, and transient cache and external sources intact. In a separate three-upload fixture across two namespaces, force the second removal to fail, see two deleted and one failed, verify the second is visible with its original bytes, release the failure, run the same explicit confirmation, see one deleted and zero failed, and verify all three sources and the transient entry survive. Assert no request runs on disconnect or retry without a fresh click.
- Fault isolation. Exercise the real end-to-end failure on Windows using a test-only child process to hold an open handle permitting reads and denying delete on the second committed `.ndjson` file in the store's sorted namespace and filename order. Choose the file from the disposable profile only, wait for explicit lock-ready, and release the handle in test cleanup before deleting the temporary root. Assert the first and third paths were removed and check the surviving row via the browser. On platforms where this file-share mechanism does not exist, retain the actual healthy browser flow and cover the partial browser sequence with an intercepted response and survivor read fixture, paired with the deterministic real Go second-removal test. Never inject a fault into production routes or relax store protection.
- Edge cases. In focused browser/transport coverage, include a structured scan failure with partial counts and ensure the view displays both counts and the visible survivor. Test an empty follow-up and verify the endpoint remains scoped to persisted copies.

### 5. `open the same saved evidence in Cloud Trace Storage and enforce direct access`

- Type. Chromium Cloud browser and signed-token Go REST/HTTP MCP.
- Location. `platform/web/e2e/cloud-saved-uploads.spec.ts`, `platform/internal/cloudbackend/saved_uploads_integration_test.go`, and `platform/internal/cloudbackend/mcp_saved_uploads_integration_test.go`.
- Proves. Reuse the seeded Cloud session fixture style. Give one browser identity Manager and Owner scope in two distinct applications and Caller or no access in two others. Choose Trace Storage from the workspace navigation, begin from one application, review the recorded namespace, and confirm another permitted destination. Capture the request body/query and track list entries and original bytes per application. Exercise Cancel and Overwrite of the differently sized copy and compare both exact size and downloaded bytes. Open the same trace used locally and select the same shared diagnostics view and shared back navigation. In a fresh second tab change the current app and verify the first stays scoped to its destination. Direct Caller and inaccessible URLs show normal denial, disclose no uploaded data, and expose no upload commands. Exercise access revocation during an active view and independent individual removal. Real Go integration independently checks actual role scope, same operation routes, raw bytes, and HTTP MCP parity.
- Error cases. Test a malformed or incompatible incoming file and show the processor diagnostic. A quota 409 reports usage/limit/excess and never opens overwrite confirmation. A structured quota-unavailable HTTP 503 reports its application message and leaves the workspace reachable. Exercise a rejected replacement and verify the stored size/bytes remain unchanged. Use portable corpus-derived fixtures and no external issuer.

### 6. `render a stored compatibility mismatch while preserving original actions`

- Type. Chromium by profile with Go store/HTTP corroboration.
- Location. `platform/web/e2e/local-saved-uploads.spec.ts`, `platform/web/e2e/cloud-saved-uploads.spec.ts`, `platform/internal/savedupload/store_test.go`, and `platform/internal/cloudbackend/saved_uploads_integration_test.go`.
- Proves. Standalone fixture seeds incompatible persisted bytes under the valid saved item's existing filename in the disposable profile after stopping the first process. Change only the stored header's version to simulate older accepted bytes and restart at the current exact reader version. Confirm destination listing, show both recorded and expected versions on Open, compare raw download to those stored bytes exactly, and delete the persisted copy. Keep the actual earlier-reader then new-reader Go fixture for the real upgrade boundary. Cloud browser fixtures surface the same structured detail error and keep raw/delete available. Compare the resulting Cloud attachment. Cloud signed Go tests exercise the version mismatch independently. Integrated acceptance across both deployment profiles and their REST, MCP, and browser surfaces remains tracked by PR 2.4.15's phase evidence.

### 7. `refresh the current view and never replay a write after browser disconnect`

- Type. Chromium in both profiles, with focused reachability tests.
- Location. `platform/web/e2e/local-saved-uploads.spec.ts`, `platform/web/e2e/cloud-saved-uploads.spec.ts`, and `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- Proves. Let an explicit Save reach real Go locally (forward through Playwright, consume its reply) or commit in the Cloud contract fixture, then lose its browser response and public profile probes. Show “Disconnected.” Re-enable probes at the same origin, reload the selected destination's reads, show the saved row, and count exactly one attempted Save. Verify the sibling tab keeps its selected view. On a saved detail, recover the current path and diagnostic query selection, with refreshed inspection and analysis reads. Confirm a structured target/application 503 never counts as browser loss, and an expired/restarted local session restores normal pairing without replay.

### 8. Route accepted saved identifiers without using recorded IDs as path segments

- Type. Real paired Chromium, signed Cloud PostgreSQL REST and HTTP MCP, and Chromium with authenticated Cloud fixtures.
- Location. `platform/web/e2e/local-saved-uploads.spec.ts`, `platform/web/e2e/cloud-saved-uploads.spec.ts`, and `platform/internal/cloudbackend/mcp_saved_uploads_identity_integration_test.go`.
- Proves. Open, analyze, download, and remove dot-only recorded IDs using the returned upload ID and verify original bytes. Confirm REST, MCP and browser use the same destination-qualified copy. Save and analyze an 8,193-byte recorded ID whose percent encoding exceeds the standalone HTTP request-target budget. Exercise signed Cloud REST confirmation with the preview's bounded upload ID and read the saved bytes through MCP. Keep the distinct `saved%2Ftrace` and `saved/trace` originals independently addressable across reload and deletion. Check that a legacy recorded-ID item route receives the invalid-selector diagnostic. [Developer decision](../tickets/PR-2.4.4-manage-uploads-in-console.md#developer-decision)

## Safe Verification Commands

Run from `platform` with the locked tools and fixture settings above.

- Focused browser code. `npm --prefix web run typecheck` and `npm --prefix web run test -- savedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider`.
- Focused Go boundary. `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'`. Confirm the named signed-token PostgreSQL REST/MCP and real Console cases appear as passed, and any focused fixture rerun runs against the same test names.
- Focused browser flows after `go run ./internal/buildtool build`. `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts cloud-saved-uploads.spec.ts portable-trace-import.spec.ts`. The real Windows fault test and the portable counterpart should report their actual applicable evidence.
- Full safe suite. `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool build`, `go run ./internal/buildtool build-cloud`, and `npm --prefix web run test:e2e`. Both builds run the shared frontend and Go verification, including `go test ./...`. Use the disposable PostgreSQL fixture for the build/test run or report the separate focused signed fixture evidence. Build sequentially because the targets share generated assets. The standard Chromium project excludes the configured Framework smoke, which belongs to the broader installed/phase-close evidence.

## Optional Developer Checks

None for ticket completion. PR 2.4.15 records integrated phase and installation evidence, including anything requiring an operator environment or the external live AI companion test suite.

## Implementation Evidence

- The focused Go boundary command ran the real paired Console tests and the signed PostgreSQL REST and HTTP MCP suites. `TestConsoleSavedUploadsOfflineAndAcrossTargets`, `TestPostgresSavedUploadRoutesIntegration`, `TestCloudMCPSavedUploadWorkflow`, `TestCloudMCPSavedUploadAccess`, and `TestCloudMCPSavedUploadQuota` passed. The deterministic Go removal test verified all three attempted paths and listed the valid survivor before retry.
- The focused Chromium run passed 10 tests. Windows exercised an actual held handle on the second committed file, removed the first and third files, downloaded the survivor's original bytes, and removed the survivor on explicit retry. The Cloud Chromium fixtures and signed Go tests provide separate browser and backend evidence. PR 2.4.15 owns the integrated installed profile checks.
- The final full Chromium suite passed all 49 tests. The temporary Open workflow's existing Playwright tests now select the exact file-input label, and the test fixtures retain their original Unicode content.
- Standalone typecheck and the 163 focused frontend tests passed. `go run ./internal/buildtool framework-inputs verify` passed for all 233 pinned files. The standard `build` and `build-cloud` commands both passed the 665-test frontend suite with coverage and the complete Go suite. Verification used the disposable loopback fixtures and restored the pre-existing ignored Framework target after both builds.

## Exit Criteria

- [x] The first local saved-collection browser test fails at the missing capability before implementation.
- [x] Focused tests and the broad safe build/browser suites pass. The signed REST/MCP fixture cases run with disposable PostgreSQL and provide actual pass evidence.
- [x] Both browser profiles cover different recorded/destination namespaces, overwrite cancellation and confirmation, exact bytes and sizes, shared detail navigation, and authoritative access.
- [x] The real paired browser covers portable Open, offline restart, target sharing, offline inspection, download and deletion, and partial bulk outcomes with source/transient preservation.
- [x] Recovery verifies read refresh and exactly one initiated mutation, and stored mismatch verifies both versions and independent raw/delete actions.
- [x] Use only temporary profiles, loopback targets and database fixtures, and preserve unrelated checkout files. Record any remaining phase-close/environment evidence with its downstream owner without claiming it was verified.
- [x] Both profiles use the scoped upload ID for dot-only item actions, and signed REST/MCP checks compare the same raw originals.
