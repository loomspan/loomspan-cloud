# PR 2.4.4 Code Review — Cycle 1

## Scope and Repository State

Reviewed the cumulative checkout against the clean PR 2.4.3 baseline `7a4e196` under the Full 5-Step Pipeline. The diff and untracked files include the browser routes, scoped upload and analysis transports, shared diagnostics, reconnect behavior, browser and Go tests, platform README, and the ticket artifacts. Reviewed the ticket, research, both plans, project instructions, and the governing Phase 4 and downstream deletion requirements. Followed both browser profiles through their existing Go authorization, persistent storage, and shared analysis boundaries. The Full Cloud REST and MCP adapters already reach the shared authorized operations.

## Findings

No actionable findings after the approved selector correction.

## Findings Resolved in This Context

### [P1] Use a URL-safe selector for every accepted saved upload

- Location `platform/web/src/api/savedUploads.ts:39`, `platform/internal/cloudbackend/saved_uploads_rest.go:16`, `platform/internal/savedupload/store.go:54`.
- Scenario and impact. Both profiles accept and list otherwise valid traces recorded with `.` or `..`. Browser URL parsing removes those segments, even when percent-encoded. The originally proposed Cloud item DELETE for `..` normalized to the future application DELETE route from PR 2.4.14.
- Evidence and fix. Reproduced the exposed controls on a live saved dot-ID fixture and verified URL normalization. Following developer approval, Cloud REST, paired Console HTTP, and both browser profiles use the same destination-scoped `uploadId` as MCP. The existing filename stem supplies the value. The recorded trace ID remains exact in confirmation, metadata and successful diagnostic reads. The temporary browser guard was replaced by validation of the authorized item selector. The real paired browser and signed Cloud integration fixtures exercise Open, analysis, download and removal for both dot forms, and the Cloud browser verifies the opaque route and original bytes. [Developer decision](../tickets/PR-2.4.4-manage-uploads-in-console.md#developer-decision) · [Trace-file contract](../future/roadmap.md#opening-a-trace-file) · [Scoped upload identity](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md#requirements)

### [P1] Open the precise saved upload for literal percent escapes

- Location `platform/web/src/observability/SavedUploadRoutes.tsx` and `platform/web/src/observability/SavedUploads.tsx`.
- Scenario and impact. Opening the row for `saved%2Ftrace` loaded the different saved copy `saved/trace`. Detail download returned the other file, and detail removal would have selected it.
- Evidence and fix. The paired browser reproduced different original bytes before the fix. React Router replaces the literal uppercase escape in its params after decoding. Both profile wrappers now address the selected upload by its opaque ID. The paired regression covers Open, exact bytes, reload and removal while preserving the other copy.

### [P2] Keep the authorized Cloud collection visible when an alternate destination rejects Save

- Location `platform/web/src/observability/SavedUploadRoutes.tsx:127`, `platform/web/src/observability/SavedUploads.tsx:131`.
- Scenario and impact. A Manager can select an alternate destination during preview and lose permission there before Save. A denial for that destination previously cleared the originally selected collection and its still-authorized controls.
- Evidence and fix. The Cloud browser reproduced loss of the current row, then reran with the request destination passed to the shared error handler. A rejected alternate destination now shows its own diagnostic and preserves the current list, available operations, and original bytes. A missing individual copy also retains its own diagnostic in the collection.

### [P2] Keep the recorded identifier out of bounded saved-analysis request bodies

- Location `platform/web/src/api/savedUploads.ts:49`, `platform/internal/browserapi/trace_analysis.go:16`.
- Scenario and impact. The processor accepts an 8,193-byte recorded ID and the saved list returns it. Repeating it in every saved-analysis JSON request exceeds the 8 KiB analysis body limit before query resolution and leaves Trace Explorer unavailable.
- Evidence and fix. The real paired test could open the saved detail and failed before the Records tab appeared. The item path already supplies the authorized identifier, and Go accepts its omission from saved-analysis request bodies. Both scoped browser adapters now omit the redundant body field, keep the source and other selectors, and still validate returned trace IDs where present.

### [P2] Wait for the refreshed bulk-removal list and select the actual survivor

- Location `platform/web/e2e/local-saved-uploads.spec.ts:237`.
- Scenario and impact. The partial count publishes before the list query completes. The independent full Chromium run hit a strict locator error when both the survivor and an old row still displayed Download original, making the critical partial-deletion scenario intermittent.
- Evidence and fix. The test now waits for removed rows to disappear and scopes the exact original download to the surviving row. The first regression rerun exercised the real Windows-held file handle and passed this test.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Both profiles can select a destination, confirm replacement, compare bytes, and open the same shared diagnostics with authorized navigation. | Profile modules, saved routes, saved API and shared explorer. | Both browser suites, actual paired Console, signed Go REST and MCP, literal percent and long-ID tests. | Implemented, including dot-only recorded IDs. |
| Offline Open and saved import are separate; persistent bytes survive offline restart and repeat target selection. | Local storage route, separate transient workflow, stored namespace and file APIs. | Paired browser, two targets, restart, exact original bytes and offline delete; real Go Console. | Implemented. |
| Offline bulk removal confirms once, continues, reports counts, and permits retry while preserving sources and transient evidence. Incompatible copies retain original actions. | Local bulk action; saved detail keeps raw and remove independent of analysis. | Windows blocked middle file, deterministic Go store failure, mismatch and byte comparisons. | Implemented. |
| Recovery refreshes the current view without replay; tab selection is independent; ordinary authorization, parser, and quota failures retain their scope. | Shared browser reachability, scoped upload transports, revision keyed reads, and per-action confirmation. | Lost reply cases in both profiles, alternate application rejection, direct route enforcement, structured failures and signed Go cases. | Implemented. |
| Same underlying capabilities across browser, REST and MCP, with standalone bulk scoped to the local installation. | Existing Go services and MCP adapters serve ordinary operations; browser uses the same authenticated Go workflow. | Signed-token PostgreSQL REST and HTTP MCP, paired Console and Chromium. | Implemented. The local-only bulk scope is governed by the trace-file contract. |

## Active Project Guardrails

- No active guardrails are recorded in the design lens.
- Prompt and data fidelity is preserved. Sources, size, exact bytes and recorded namespace are retained while authorization stays in Go. The review fixes leave persisted bytes and compatibility version intact.
- The approved single wire contract replaces the earlier REST item selector. Existing files use the same filename stem, so old saved originals remain addressable without migration.

## Open Questions and Assumptions

- The developer approved using `uploadId` for all saved-item routes in both profiles. No open product decisions remain.
- Cloud browser tests use intercepted, authenticated fixture routes. The Go tests use actual signed tokens and disposable PostgreSQL. PR 2.4.15 owns installed-profile, end-to-end composition.

## Verification Results

### Before the selector decision

- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test -- savedUploads downloadTrace TraceExplorer TraceFailureDiagnostic TraceStorage CloudApplicationWorkspace BrowserSessionProvider TargetProvider` — independent initial run, 149 focused tests.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — real Console, signed PostgreSQL REST and HTTP MCP, and deterministic storage failure. Named signed-token suites ran.
- FAIL — `npm --prefix web run test:e2e` — initial independent run, 48 passed and the middle-deletion survivor locator matched two rows before refresh.
- FAIL — `npm --prefix web run test:e2e -- -g 'literal percent escape|rejected alternate destination|failed middle deletion'` — expected pre-fix reproduction of two browser defects. The corrected middle-deletion test passed.
- FAIL — `npm --prefix web run test:e2e -- -g 'larger than the analysis request limit|normalized dot-segment path'` — expected pre-fix reproduction. The large ID failed to load the explorer tabs and the dot-ID fixture exposed unsafe controls.
- PASS — `go run ./internal/buildtool framework-inputs verify` — all 233 pinned inputs.
- PASS — `go run ./internal/buildtool build` — normal Console build passed on the first set of review fixes. The initial invocation reported a pre-existing ignored Framework build folder. The rerun temporarily held that exact folder outside the scanned tree and restored it.
- PASS — `go run ./internal/buildtool build-cloud` — TypeScript, 667 frontend tests, embedded frontend assets, complete Go suite, and Cloud executable with the temporary guard.
- PASS — `go build -trimpath -ldflags "-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT" -o build/loomspan-console.exe ./cmd/loomspan-console` — rebuilt the Console executable with the temporary guard.
- PASS — `npm --prefix web run test:e2e` — 53 Chromium tests passed before the selector decision. The actual Windows second-of-three removal failure, scoped denial, distinct recorded IDs, long ID, and temporary dot-ID guard all passed.

### With the approved selector

- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test -- savedUploads SavedUploads TraceExplorer CloudApplicationWorkspace` — 107 focused frontend tests.
- PASS — `go test -count=1 -v ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|LocalSavedUpload'` — actual paired Console and signed PostgreSQL REST and HTTP MCP passed. REST and MCP selected the same exact dot-only and long-ID originals.
- PASS — `go run ./internal/buildtool framework-inputs verify` — all 233 pinned inputs.
- PASS — `go run ./internal/buildtool build` — both the full Go suite and 668 frontend tests passed and the Console executable was built.
- PASS — `go run ./internal/buildtool build-cloud` — the final shared frontend passed typecheck and all 669 tests. The complete Go suite passed and the Cloud executable was built.
- FAIL — `npm --prefix web run test:e2e` — 53 passed on the first run after the selector change. The Cloud fixture compared an outstanding detail request with its fallback ordinary ID after the dot-ID item had been removed. The fixture now returns the expected 404 in that case and separately asserts the sole DELETE path.
- PASS — `go build -trimpath -ldflags "-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT" -o build/loomspan-console.exe ./cmd/loomspan-console` — rebuilt the Console from the latest shared embedded assets before the final browser run.
- PASS — `npm --prefix web run test:e2e` — 54 passed with the rebuilt Console and authenticated Cloud route fixture. Both profiles handled dot-only item actions, and the Cloud request check confirmed that DELETE reached only the saved-upload path. The real Windows middle-delete test also passed.
- PASS — `git diff 7a4e196 --check` — no whitespace errors. Both executables contain the final shared frontend asset, and the pre-existing ignored Framework output was restored.

## Residual Risks and Optional Developer Checks

- Installation and live companion checks are phase-close evidence under PR 2.4.15.

## Disposition

- `fixes-applied`
