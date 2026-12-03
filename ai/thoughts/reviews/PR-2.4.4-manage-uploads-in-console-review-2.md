# PR 2.4.4 Code Review — Cycle 2

## Scope and Repository State

Independent Full 5-Step Pipeline review against the clean `7a4e196` pre-ticket baseline. The index was empty. Scope included the tracked Go, TypeScript, tests, and documentation changes and the untracked adapters, routes, tests, research, and plans for PR 2.4.4. The PR 2.4.2 cross-reference records the approved selector replacement. The review traced both browser profiles, Go REST and MCP admission and storage, raw streaming, analysis continuations, and both browser recovery paths. Earlier review documents were not used. No files were staged or committed in this context.

## Findings

No actionable findings remain after re-review.

## Findings Resolved in This Context

### [P2] Preserve the initial saved namespace through a browser disconnect

- Location: `platform/web/src/observability/SavedUploadRoutes.tsx:53`.
- Scenario: Open standalone Trace Storage at its default namespace, lose the browser's connection to Go, and replace the Console target from a sibling tab. The replacement exposes a different namespace.
- Impact: The recovered browser silently changes its visible collection from the original tab's `default` selection to the new target's `warehouse` selection. The [deployment profiles](../future/roadmap.md#console-deployment-profiles) and [navigation](../future/roadmap.md#console-navigation-and-modules) contracts require tab-local selection and read refresh of the current view.
- Evidence: The new two-target Chromium case at `platform/web/e2e/local-saved-uploads.spec.ts:412` reached the recovered picker and received `warehouse` where it expected `default`. Explicit selections were already preserved by the URL.
- Fix: Replace the route's query when the initial namespace is resolved. Wait for the current compatible target's namespace result before automatically using the saved-directory fallback. Saved destinations are still selectable while that lookup runs. The regression also checks that import is available from the new target and that the sibling tab keeps its own selection.

The Cloud dot-segment browser case now inspects Records, downloads, and checks the precise new DELETE path for each of `.` and `..`. The signed-token REST/MCP test and real paired Console test independently cover both identifiers.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Both profiles confirm a different destination, cancel and confirm duplicates, list exact sizes, download original bytes, and open shared diagnostics. | `SavedUploads.tsx`, both profile routes, `SavedUploadDetail.tsx`, `TraceExplorer.tsx`, `savedUploads.ts`. | The two browser flows share the same Framework corpus and compare originals and replacements byte for byte. Signed REST/MCP tests verify the actual scoped operations. | Implemented |
| Direct links enforce access. Console-only exposes enabled modules, while Cloud Manager and Owner operations stay scoped to each application. | `app/modules.tsx`, `app/App.tsx`, `CloudApplicationWorkspace.tsx`, `saved_uploads_rest.go`, `mcp_saved_uploads.go`. | Paired and unpaired browser tests, Cloud direct Caller/inaccessible and revoked role cases, signed PostgreSQL REST and HTTP MCP admission checks. | Implemented |
| Transient Open works without a target. Saved copies remain inspectable and removable after offline restart and across targets that expose the same namespace. | `TraceStorage.tsx`, `LocalTraceStorage`, `localSavedUploads`, and store reads independent of target authorization. | Actual paired Console, same-profile restart, two authenticated targets, signed scope and byte checks where applicable. | Implemented |
| Offline bulk cancellation, second-of-three removal failure, count reporting, visible survivor and retry. Source and transient copies survive. | `LocalBulkRemoval`, paired bulk client, `deleteAllSavedUploads`, and shared store traversal. | Real Windows held-file browser case, Go second-removal test, and structured scan-error transport checks. | Implemented |
| Incompatible saved copies show recorded and expected versions, with raw and delete available. | `SavedUploadDetail`, `UploadError`, and independent raw/delete handlers. | Both browser profiles, Go version change fixture, signed Cloud REST and MCP. | Implemented |
| Browser disconnect shows Disconnected, refreshes current selection, and never replays writes. | `browserReachability.ts`, scoped remounts/reloads, `useUploadActions`, and the local namespace query. | Deliberate lost replies in both profiles, deep-link recovery with existing diagnostic query, and two local browsers choosing different destinations across a target replacement. | Implemented |
| Authorized upload identity and quota diagnostics. | Shared stored stem in `Entry` and the Go routes, opaque selector in the browser, Cloud save-time admission. | Signed `TestCloudMCPSavedUploadOpaqueIDs`, browser dot, escaped-ID and long-ID cases, raw-byte comparisons, and Cloud quota tests. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. Repository instructions on prompt and data fidelity, exact compatibility checks, and atomic breaking contract changes apply.
- The stored file and diagnostic payloads retain their recorded bytes and facts. The download and overwrite tests compare raw bytes. No sensitivity classification or content masking was introduced.
- Browser, REST, and MCP share the authorized Full Cloud operations. Browser and REST item selection use the approved MCP `uploadId` without legacy selectors. Local bulk scope follows the [local deletion contract](../future/roadmap.md#opening-a-trace-file).
- The existing last-successful-rename and save-time quota rules follow the [manual import contract](../future/roadmap.md#opening-a-trace-file) and [quota contract](../future/go-backend-roadmap.md#manual-trace-upload-quota).

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web run test -- savedUploads SavedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider` — 146 tests on the unchanged initial reviewed repository.
- PASS — `npm --prefix web run test` — 669 tests on the initial reviewed repository.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — all four packages passed, with the real paired tests and signed PostgreSQL REST/MCP fixtures executed.
- PASS — `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts cloud-saved-uploads.spec.ts portable-trace-import.spec.ts` — 15 tests on the initial reviewed repository.
- PASS — `npm --prefix web run test:e2e` — 54 tests on the initial reviewed repository.
- FAIL — `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts -g 'keeps the initial saved namespace'` — the first reproduction needed the target replacement controls in the fixture. With those controls the pre-fix run switched to `warehouse` and failed the `default` expectation.
- FAIL — `go test -count=1 ./...` — the first direct run saw a pre-existing ignored Framework input directory and a timing failure counting TLS handshakes in the unrelated invocation integration fixture.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run '^TestInvokePlacementIntegration$'` — the isolated invocation fixture completed with the expected handshake and request counts.
- PASS — `go run ./internal/buildtool framework-inputs verify` — 233 pinned files verified while the ignored Framework target was temporarily held outside the scanned inputs.
- PASS — `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` — each rebuilt its executable with 669 coverage tests, typecheck, and the standard Go suite. The ignored Framework target was restored afterward.
- PASS — `npm --prefix web run test:e2e -- local-saved-uploads.spec.ts cloud-saved-uploads.spec.ts portable-trace-import.spec.ts` — 16 tests after the fixes, including the namespace recovery regression, both Cloud dot identifiers, and real Windows partial deletion.
- PASS — `npm --prefix web run test:e2e` — all 55 core Chromium tests on the rebuilt Console bundle.
- PASS — `git diff --check 7a4e196`.

## Residual Risks and Optional Developer Checks

No optional developer checks for this ticket. Phase-close verification of the installed profiles and live companion remains with [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). Cloud browser tests use an authenticated local fixture and are corroborated separately by signed-token Cloud REST and HTTP MCP tests against disposable PostgreSQL.

## Disposition

`fixes-applied`. A fresh independent context must review the fixes.
