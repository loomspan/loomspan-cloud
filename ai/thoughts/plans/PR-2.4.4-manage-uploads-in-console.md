# Saved uploads in Console Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.4.4-manage-uploads-in-console.md`
- Research `ai/thoughts/research/PR-2.4.4-manage-uploads-in-console.md`
- Outcome. Use the existing Console navigation to confirm, find, inspect, download, and remove saved trace uploads in both profiles. The standalone Trace Storage screen also manages saved copies while the target is offline.
- Baseline is `7a4e196`. The research handoff is the only pre-existing untracked artifact observed at planning start. The Full 5-Step Pipeline and local per-ticket commit without sync were approved.

## Current State

- `platform/web/src/app/modules.tsx` installs Console-only Trace Storage and trace detail routes, and the signed-in Cloud application workspace. `TraceStorage` currently owns transient opening, cache accounting, and transient removal. Cloud has no saved-upload screen. `CloudApplicationWorkspace` keeps application selection in the route and uses role discovery to decide which links to show.
- The paired upload endpoints in `platform/internal/browserapi/saved_uploads.go` and bearer-scoped endpoints in `platform/internal/cloudbackend/saved_uploads_rest.go` already dispatch to the saved-upload store. The MCP adapters already expose the same ordinary collection and detail operations. `localSavedUploads.destinations` freshly validates a connected target for preview and save. Reads and removal use the persistent store directly. `InstanceStatus.namespaces` supplies currently exposed namespaces, including empty ones that saved-namespace discovery omits.
- `TraceExplorer` hard-codes the standalone target hook and analysis functions. `TraceFailureDiagnostic` also calls the standalone client directly. Saved analysis responses carry `SAVED_UPLOAD` with no target scope. The destination is in the request path. The entry namespace remains trace metadata and may differ.
- The Cloud workspace already probes browser-to-Go reachability and refreshes discovery/current reads. Local pairing has a heartbeat and its separate target stream recovers independently. The upload collection API uses a top-level Cloud error or local error envelope, and local bulk deletion can return counts on an HTTP 503 scan failure.

## Desired End State

- Full Cloud Managers and Owners can open Trace Storage and saved trace detail from the selected application. Caller, removed access, and unknown or inaccessible direct links use the normal Cloud access policy. Both profiles use the same upload workflow and Trace Explorer views. Each tab has its own route selection.
- In standalone, Open trace file works without a target using temporary evidence. Import is a separate action that uses an actively authorized target namespace. Trace Storage lists saved destinations from disk, also offers empty namespaces from the connected target, and preserves offline detail and removal across a restart.
- Each proposed save shows the file's recorded namespace and the selected permitted destination. Only user confirmation sends Save. An observed duplicate requires an explicit Overwrite. The collection displays exact byte counts. The detail preserves raw download and removal on version mismatch and displays both versions.
- The paired standalone shell and signed-in Cloud workspace show “Disconnected” when they lose Go, refresh the current view on return, and require fresh user input for any mutation. Offline Framework availability is independent of Go reachability.
- Standalone bulk removal uses one confirmation over persistent copies across all namespace directories. Partial results show counts and leave failures visible. The user can initiate the same action again after resolution. Source files and transient cache entries survive.

## Scope

### In scope

- Profile modules, scoped browser adapters, the approved saved-item selector change, shared Trace Storage and saved analysis, transport-loss recovery, and acceptance evidence for both browser profiles.
- Update `platform/README.md` where its current Save and Open trace-files instructions describe only the transient behavior. Record local/Cloud workflows and stored-copy scope.

### Out of scope

- PR 2.4.5 owns Cloud live diagnostics and stream recovery. PR 2.4.7 owns retained-run lookup and source collision workflows with Run History, including reuse of the scoped explorer and raw download helper. PR 2.4.10 owns the quota screen. PRs 2.4.11 and 2.4.13 own owner deletion admission and cleanup. PR 2.4.15 owns integrated phase-close verification and installation handoff.
- The governing trace-file contract scopes bulk removal to this Console-only installation. The Cloud browser, REST, and MCP continue to use the application-scoped upload operations. No persisted format change or compatibility version change is needed.

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply the platform's accepted prompt and data fidelity rule and development-stage contract rules from `platform/AGENTS.md`.

## Impact and Risk Analysis

- Keep authorization at the ordinary Go entry points. Discovery, browser route selection, and a confirmed preview can go stale. Every request names the authorized destination and the Go operations recheck access and admission. Reuse the existing Cloud bearer only as an Authorization header and local pairing only through existing same-origin, tab, and CSRF mechanisms.
- Distinguish file bytes, recorded namespace, destination, trace source, and analysis context. A reused trace ID, late response, cursor, or browser action must stay scoped to the selected destination and source. Never use recorded content to derive application access or target links.
- Preserve the existing single save-time duplicate check and last successful rename. Quota is a save-time check. Concurrent overshoot and previously admitted manual saves racing with owner deletion follow the accepted contracts. UI coordination is per action in one tab.
- Cloud raw responses permit original uploads up to `artifact.HardImportLimit` (4 GiB). Use streaming where a browser-provided file sink is available. Keep browser fallbacks byte-preserving and report interrupted or failed downloads. Never use content text, base64, or a token in a URL to download.
- A target outage, session expiration, authorization denial, and a deliberately structured HTTP 503 are distinct from browser-to-Go loss. A lost reply may have followed an admitted write. Read authoritative state again and require a new user request for retry.

## Implementation Approach

Make the profile route wrappers own selection, authorization adapters, and capabilities. Reuse the saved storage view and trace detail content with injected operations. Keep the transient cache controls and file opener as a standalone Trace Storage section. Both profile wrappers mount the shared explorer with an evidence-bound analysis client. This preserves the existing renderers and gives PR 2.4.7 an explicit entry point for retained evidence.

Use `/trace-storage` with a tab-local `namespace` query parameter, and `/trace-storage/:namespace/:uploadId` for standalone saved detail. Use `/applications/:applicationId/trace-storage` and `/applications/:applicationId/trace-storage/:uploadId` in Cloud. The Cloud upload link belongs beside existing application diagnostics/history navigation with the label **Trace Storage**. A detail page links back to the same destination collection. Use the authorized destination and the returned opaque upload ID as individual path segments. Keep the recorded trace ID in import confirmation, duplicate checks, and trace metadata. Preserve explicit namespace selection, including an emptied collection within the current tab, so users can see the result of deleting its last item. On a fresh local visit without selection, choose `default` if it is currently exposed, otherwise the first currently exposed namespace in lexical order, otherwise the first saved destination in lexical order. An offline-only selection remains readable when connected to a target that does not expose it. Choosing a connected destination makes that namespace current for import. Render an empty state when neither discovery produces a destination.

Trace Storage keeps its URL and query selection when standalone target discovery changes scope. The scope change remounts target-dependent controls, clears any pending import and refreshes the saved view at the same destination.

## Phase 1 — Bind saved uploads and shared diagnostics to profile requests

### Changes

- [x] Both saved-item route families use the same destination-scoped `uploadId` as MCP for inspection, analysis, raw download, and individual removal. List entries and successful save and inspection responses include `uploadId`. Resolve the existing stored filename stem using the shared store. The recorded `traceId` remains the original confirmation and evidence field. These routes replace the PR 2.4.2 selectors. [Developer decision](../tickets/PR-2.4.4-manage-uploads-in-console.md#developer-decision)
- [x] `platform/web/src/api/savedUploads.ts` and `platform/web/src/api/contracts.ts` — Define the saved list entry, preview facts, confirmation, inspection result, and bulk result from the Go DTOs. Add `SAVED_UPLOAD` to evidence responses. Normalize nullable empty arrays. For local transport, reuse the paired request/security and error conventions in `api/client.ts`. Support successful 204 and a bulk 503 carrying counts as well as an error. For Cloud, use `applicationPath`, `applicationResponse`, and `applicationJSON` from `cloud/applicationApi.ts` through the signed-in workspace. Decode structured diagnostic keys and Cloud's top-level quota fields without depending on messages or status alone.
- [x] `platform/web/src/api/savedUploads.ts` — Build preview and Save as raw NDJSON `File` requests. Preview uses the current namespace. Save uses the confirmed destination in the path and sends the preview's fixed-length `uploadId` and recorded namespace in its query. Go derives the same ID from the exact trace ID in the submitted bytes and checks both confirmed fields. This keeps recorded trace IDs within the processor's supported range independently of the HTTP request-target limit. MCP keeps its existing `traceId` confirmation input and derives the same ID server-side. Only explicit duplicate confirmation sends `overwrite=true`. Preserve the required local tab and CSRF headers for preview, Save, individual deletion, and bulk deletion. Cloud list, inspection, and original download use GET, Cloud individual removal uses DELETE, and analysis uses the scoped POST operations. Local follows its established POST routes and authenticated same-origin raw GET.
- [x] `platform/web/src/api/client.ts`, `platform/web/src/observability/TraceExplorer.tsx`, `TraceFailureDiagnostic.tsx`, `TraceDetail.tsx`, and `ImportedTrace.tsx` in the observability directory — Extract an evidence-bound typed analysis client reusing the current request fields and validations. Construct it with the standalone traces transport or a scoped saved upload transport. The saved endpoints use the upload ID in the path and omit the redundant recorded trace ID from analysis bodies. Route summary, frames, records, plans, usage, failures and failure diagnostic, search, and content/raw record ranges through that same bound client. Have existing target entry points supply target scope/generation, its verification callback, and its catalog link loader. Standalone transient imports and saved copies use non-target clients. Keep prepared target validation and cursor/error behavior for existing callers.
- [x] In the shared explorer, key request and render lifetime by source, authorized destination or target scope/generation, trace ID, and a recovery revision when needed. Verify applicable source and target scope on every response, including failure details, ranges, and continuations. Verify returned trace ID where present and prevent stale responses from a previous scope or revision from painting. Give saved uploads no target-specific skill links. Leave recorded trace metadata intact. Abort read work on scope changes where supported and use stale-response guards in all cases.
- [x] `platform/web/src/cloud/downloadTrace.ts` — Provide one bearer-authenticated raw transfer helper for saved detail/collection and downstream retained detail. Use the native file-save picker directly on the user's click when a writable file sink is available, then fetch with `applicationResponse` and pipe the body to its writable stream. User cancellation makes no new download request. When a native file sink is unavailable, use `response.blob()` and a same-document object URL with a filename, then clean up that URL after handoff. Avoid an added frontend byte limit and prevent overlapping transfers for a given view. Detect transport, body, and file-write failures, cancel unfinished writes, and send network failures through workspace reachability. The standalone adapter keeps its paired same-origin native attachment. Keep raw download independent of inspect/analysis.

### Automated verification

- [x] From `platform`, `npm --prefix web run typecheck` and `npm --prefix web run test -- TraceExplorer TraceFailureDiagnostic TraceDetail savedUploads downloadTrace`. Verify identical request payload semantics for the existing explorer paths, plus destination binding and download transport coverage.

### Optional developer checks

- None.

## Phase 2 — Deliver the scoped Trace Storage workflow and reconnect behavior

### Changes

- [x] `platform/web/src/app/modules.tsx` and `platform/web/src/cloud/CloudApplicationWorkspace.tsx` — Register Trace Storage list and detail in the corresponding profile module and gate its Cloud link on a discovered Manager/Owner. Each Cloud list or direct detail loads the authoritative scoped resource with the same credentials as other application pages. After access loss, withhold previously rendered details and mutation controls. Standalone uses the paired shell and omits the Cloud module.
- [x] `platform/web/src/observability/TraceStorage.tsx` and new `SavedUploads.tsx`, `SavedUploadDetail.tsx` in that directory — Mount a shared collection/import workflow and detail (with source, back link, shared explorer, and independent original controls). Reuse existing compatible status/confirmation patterns and cache styles. Preserve standalone file picker/drop bulk transient opening. Read saved destinations when paired regardless of target state. Use scope-checked `useObservability` instance data for connected choices, and treat the server preview as authoritative. Destination options come from `permittedDestinations`. If there is no longer a proposed permitted destination, require a permitted explicit selection or show the server's unavailability. After a successful save to another destination, navigate only that tab to the confirmed destination's Trace Storage and refresh from Go.
- [x] Keep the exact file and preview facts bound to one action and clear them on cancel, success, scope/session change, or transport loss. During confirmation render both names, permit another destination, and make Save unavailable while a request is in flight. After `ARTIFACT_ALREADY_EXISTS`, show “Overwrite the existing uploaded trace?” with **Overwrite** and **Cancel**. Do not treat quota errors, invalid input or target changes as duplicates. Refresh authoritative reads after a successful write. A later valid user action starts with a fresh preview.
- [x] Show exact `sizeBytes`, individual Open, Download original, and Delete controls and ordinary validation, quota, and incompatibility diagnostics. Cloud quota feedback uses effective limit, current usage, and excess bytes from the response. Incompatible stored detail shows both versions and retains the original actions. On a successful individual removal, refresh the collection and return a detail visitor to it. Stale or inaccessible scope clears prior evidence and shows ordinary request feedback.
- [x] In standalone, render **Delete all locally saved uploads** outside the transient controls, ask “Delete all locally saved uploads across every namespace?” once per initiated action, and send `{confirmed:true}` once on confirmation. Read counts on normal or partial scan-error responses and refresh saved namespace discovery and the selected collection. Keep the result visible with the surviving row, including when deletion spanned a different selected namespace. Require a new explicit request on retry.
- [x] Move the connection probe logic from `cloud/cloudReachability.ts` to a shared `app/browserReachability.ts`; retain the Cloud refresh/recovery behavior and supply the expected profile in each shell. In `app/App.tsx` use the shared probe in the paired workspace, show the same notice, and refresh the current local route on recovery with a read revision that leaves the URL and its selection intact. Revalidate the paired session after recovery through `security/BrowserSessionProvider.tsx`, retaining normal re-pair behavior after a process restart. Preserve the distinction between target scope navigation and browser recovery. Report transport failures from saved upload requests to the shell. Abort or invalidate stale reads and disable actions while disconnected. A write with an unknown result is reconciled by read refresh after recovery, with no effect, retry callback, or refreshed credential replaying it. Preserve the existing Cloud discovery and management refresh behavior.
- [x] `platform/README.md` and the browser fixtures in the testing plan — Document Open and Import separately. Verify real browser routes, recognizable navigation, exact downloads, two-tab state, offline persistence, and disconnect recovery.

### Automated verification

- [x] From `platform`, run `npm --prefix web run test -- TraceStorage SavedUploads CloudApplicationWorkspace BrowserSessionProvider`, `go run ./internal/buildtool build`, `go run ./internal/buildtool build-cloud`, and `npm --prefix web run test:e2e` under the locked fixture environment. The build commands both execute shared verification. Run the signed-token scopes and paired saved-store tests described in the testing plan.

### Optional developer checks

- None for this ticket. The integrated installed-volume and live companion checks follow the Go roadmap and PR 2.4.15.

## Test Strategy

Use small transport and explorer tests to pin protocol shape and stale-read behavior, then exercise both user workflows in Chromium. Use the real paired Console executable for standalone persistence, raw bytes, restart and offline operations. Drive Cloud through its browser authentication/workspace and scoped HTTP fixture, and corroborate server behavior separately with actual signed-token PostgreSQL REST and HTTP MCP. Exercise the deterministic second-deletion storage failure and the corresponding browser partial/retry workflow. Record actual verification and hand off only the integrated phase-close scenarios to PR 2.4.15.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Both profiles redirect a save to a different destination, cancel and confirm a duplicate, verify list size and raw bytes, and open the same trace through shared navigation. Direct access and enabled modules respect profile rules. | Shared Trace Storage and detail, evidence-bound explorer and both profile request adapters. | Both saved-upload Playwright specs use common fixture data and compare original/replacement bytes. Cloud tests exercise Manager/Owner and direct Caller/inaccessible access, backed by signed-token Go checks. Standalone direct link requires pairing and has no Cloud management routes. |
| Open offline, connect to an empty destination, confirm import, restart offline, inspect/download, then use a second target with the same namespace and remove offline. | Local route selector merges connected namespaces with persisted destinations. Separate transient import and persistent save, inspect, and raw/remove adapters. | Real Console Playwright start, same-profile restart and two distinct authenticated loopback targets. Browser checkpoints bracket opening, upload, target changes, overwrite prompt, and individual removal. |
| Offline bulk cancellation, second-of-three failure and retry, intact sources, and incompatible stored upload visibility/download/delete. | Local bulk action renders counts and refreshes persisted views. Shared detail keeps raw and removal independent of the analyzer. | Real standalone browser bulk workflow with working and partial/remediated cases, deterministic store and HTTP count checks, fixture source byte comparisons, and incompatible stored-copy browser tests in both profiles. |
| Scoped item selectors work for accepted IDs that cannot be placed directly in a URL, and across the analysis body limit. | Go store, REST, and MCP share `uploadId`. Both browser profiles route and mutate by that selector. | Signed Cloud REST/MCP fixture selects dot-only and large recorded IDs and compares exact originals. Browser tests cover dot-only item actions, literal percent-escape collisions, and local long-ID inspection. |
| Disconnect, tab-local selection, no write replay, diagnostics and quota visibility at save time. | Shared reachability and route revisions, scoped error decoder, per-action confirmation. | Browser recovery tests from lost write replies in both profiles, unit tests for late reads and application versus transport 503, profile-specific selection in independent tabs and signed-token quota fixtures. |

## Risks and Rollback/Recovery

There is no intended inter-ticket build break. If verification reveals a genuine named handoff, record the affected check and its downstream owner under the ticket's approved rule. This change uses the existing storage layout, so reverting the browser change leaves saved originals addressable by the current Go APIs. A failed or interrupted write is resolved through an authorized reread. Partial local deletion is already recoverable by explicitly retrying against the surviving collection. Preserve exact version enforcement and follow PR 2.4.15 for resulting phase evidence.

## References

- [Ticket](../tickets/PR-2.4.4-manage-uploads-in-console.md) · [Research](../research/PR-2.4.4-manage-uploads-in-console.md) · [Testing plan](PR-2.4.4-manage-uploads-in-console-testing.md)
- [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Trace files](../future/roadmap.md#opening-a-trace-file) · [Console navigation](../future/roadmap.md#console-navigation-and-modules)
- [Upload authorization](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Manual upload quota](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Phase 3 API](../future/phase-3-api.md)
- [Phase 4 evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Phase-close ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
