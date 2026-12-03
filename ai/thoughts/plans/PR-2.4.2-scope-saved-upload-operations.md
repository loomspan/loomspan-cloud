# Scoped Saved Upload Operations Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.4.2-scope-saved-upload-operations.md`
- Research `ai/thoughts/research/PR-2.4.2-scope-saved-upload-operations.md`
- Outcome. Full Cloud and Console-only serve the same persistent upload workflow through their authenticated Go operations. Each applies its own destination authority and streaming transport policy.

## Current State

The cumulative baseline is `ee70150`. The research and two plans were present when implementation started. `savedupload.Store` validates a preview without persistence. `Store.Save` validates the original, observes the duplicate once, calls `SaveRequest.Admit`, and publishes by same-directory rename. `Store.Inspect` applies current reader compatibility, while `List`, `Usage`, `OpenRaw`, and `Delete` use the committed original directly. Full Cloud constructs the store in `startupLoop.run`. Console-only prepares its root in `console.Run` and at baseline discards the path.

`Backend.authenticateREST`, `ApplicationOperations.RequireApplication`, and `admitWrite` provide signed-user authentication, current role lookup, and lifecycle admission. `target.Context.Capture` and `target.Scope.Probe` provide authenticated standalone target discovery. The browser’s loopback router already implements host, origin, paired-session, and mutation CSRF checks. `traceanalysis.Service` opens derived artifact components by source-qualified handle, while the saved store currently returns processor metadata and original bytes. Existing transient import is owned by a process-local imported-evidence reference.

## Desired End State

- Preview validates complete bytes and reports trace ID, recorded namespace, proposed destination, and the permitted destinations. The recorded namespace wins when permitted. The explicitly selected current namespace supplies the fallback. If the Cloud current namespace is Deleting and the recorded namespace is ineligible, return the available choices without proposing the Deleting destination. Preview produces no persistent or management state. Save validates the resubmission and requires an explicit confirmed destination. A duplicate observed in the confirmed destination produces its own overwrite diagnostic.
- Cloud uses a signed user in public and internal installations. It authorizes Manager or Owner for every scoped operation. Save checks the destination lifecycle before reading the stream or touching upload storage. Saved-upload reads and selected-copy deletion use diagnostic access while the application row and file exist. This follows the explicit current-role rule for saved-copy deletion and the lifecycle contract’s distinction between reads and new management writes. An already admitted manual save may race with owner Delete under the three contracted outcomes.
- Cloud checks live effective quota and observed committed usage during Save. Rejection preserves existing data and reports current, limit, and proposed excess bytes. Over-limit neutral or decreasing overwrites proceed. Independent increases can overshoot. Console-only reconnects to an authenticated target to discover destinations for preview and Save and uses paired local authentication for existing uploads and local bulk deletion. Namespace identity is independent of the selected target.
- Both profiles list `sizeBytes` and `confirmedAt`, return the existing processor diagnostic on inspection of incompatible evidence, and allow raw streaming and removal of that saved copy. Detailed queries reuse Console analysis under the saved source and explicit destination. Local bulk deletion reports successes and failures, including across namespaces, and later retries enumerate survivors.

## Scope

### In scope

- Shared preview, confirmed save, original-file selection and deletion, and authorized analysis operations.
- Full Cloud signed-user REST and the authenticated loopback Console API, including the local bulk operation for Trace Storage.
- Verification through those actual adapters and disposable profile, JWKS, PostgreSQL, and target fixtures.

### Out of scope

- MCP registration and range adapter in PR 2.4.3, browser workflows in PR 2.4.4, retained-source delivery in PR 2.4.7, quota screen in PR 2.4.10, real owner Delete and cleanup in PRs 2.4.11 and 2.4.13, and integrated and installed verification in PR 2.4.15. These tickets consume the same authorized operations under the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).
- Local bulk deletion is an installation-scoped Trace Storage action under the [opening contract](../future/roadmap.md#opening-a-trace-file). Single-upload deletion is the shared three-interface capability. Application deletion and source files on the user’s disk are distinct from saved-copy deletion.

## Active Project Guardrails

The design lens records none. Apply `platform/AGENTS.md` for trace fidelity and pre-release contract changes. Preserve original data and precise processor diagnostics. The approved development changes use one current contract, without shims or compatibility-version increments.

## Impact and Risk Analysis

The path scope is an authority boundary. A recorded namespace, prior preview, target identity, cached handle, or continuation must never authorize a different path destination. Authentication and Cloud application admission run before body processing or storage access. Local saved reads must work when target state is absent. Individual and bulk deletion touch only confined committed originals. Cache lookups for detailed queries must select the current copy before consulting derived state.

Quota reads and replacement observations are intentionally independent. Reload can publish configuration while an import streams. Deletion can remove a directory after save admission. Preserve the current atomic publication and explicitly contracted races. Use no quota reservation, namespace save lock, or save-time management hold. The installed encrypted-volume behavior belongs to final acceptance. [Manual quota and accepted races](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Application deletion](../future/go-backend-roadmap.md#application-permissions) · [Imports and saved-copy lifecycle](../future/roadmap.md#opening-a-trace-file)

## Implementation Approach

Use `savedupload` for shared storage and file-workflow rules and keep credential handling at each profile’s operation boundary. Both routers pass authenticated, explicitly scoped calls to those operations. Keep preview stateless. For Save, carry the confirmed destination, previewed recorded namespace, and previewed trace ID as separate values and verify recorded facts from the resubmitted stream before the duplicate/quota checks. Clients can choose any permitted destination. The server records the confirmation time when it accepts the Save request. An explicit overwrite choice is independent of destination confirmation and applies to the duplicate as observed by that Save. [Opening a trace file](../future/roadmap.md#opening-a-trace-file)

Use one NDJSON body per preview or Save. Keep selectors URL-encoded and strictly parse recognized fields once. For the two import routes, require `Content-Type: application/x-ndjson`. Use `mode=preview` with the path as current destination. Use `mode=save&destination=...&recordedNamespace=...&traceId=...` with optional `overwrite=true`; the confirmed destination must equal the path. Permit an empty recorded namespace only if the real processor reports that value, and require the field’s presence. Reject repeated or unknown fields and mismatched confirmations. Use the store’s known and unknown length cap, 4 GiB in Cloud and `artifact.Service.ImportLimit()` in Console-only. Preserve existing pack, invocation and MCP budgets. Cloud’s existing general ingress and server path have no pack body cap. Keep that route selection and confirm it with source and focused tests. [Phase 3 REST conventions](../future/phase-3-api.md#reading-the-tables) · [Trace import limits by transport](../future/go-backend-roadmap.md#uploaded-trace-permissions)

| Operation | Full Cloud, under `/api/cloud/v1/applications/{applicationId}/uploads` | Console-only, under `/api/console/v1/uploads` | Result |
| --- | --- | --- | --- |
| Preview or Save | `POST` | `POST /{namespace}/import` | Preview 200 with `traceId`, `recordedNamespace`, `proposedDestination` and `permittedDestinations`. Save 200 with the current request’s persisted entry and recorded metadata. |
| List persisted namespaces | Application ID comes from Cloud discovery | `POST /namespaces` | `namespaces` array discovered from persistent storage. |
| List uploads | `GET` | `POST /{namespace}/list` | `uploads` array with saved entry fields, empty array for an empty collection. |
| Inspect | `GET /{traceId}` | `POST /{namespace}/{traceId}/inspect` | Saved entry and processor metadata with explicit `SAVED_UPLOAD` source. |
| Detailed analysis | `POST /{traceId}/analysis/{operation}` | `POST /{namespace}/{traceId}/analysis/{operation}` | Existing analysis operations, DTOs, page/range limits and continuations. |
| Raw | `GET /{traceId}/raw` | `GET /{namespace}/{traceId}/raw` | Stream the selected original in one attachment response. |
| Delete | `DELETE /{traceId}` | `POST /{namespace}/{traceId}/delete` | 204 after individual removal. |
| Delete all local uploads | Local installation operation | `POST /delete-all`, JSON `{"confirmed":true}` | `deletedCount` and `failedCount`, with partial results retained. |

Use the existing Cloud application responses for credential/access failures (401, 404, 403, 503) and 409 with `reason: "Deleting"` for rejected Save admission. Use the Console error code/details for trace diagnostics consistently, including `ARTIFACT_ALREADY_EXISTS` and `INCOMPATIBLE_ARTIFACT` as 409, malformed trace as 422, transport limit as 413, bad selectors as 400, and missing uploads as 404. Add a typed Cloud quota error with `code: "manual_upload_quota_exceeded"`, `message`, `currentUsageBytes`, `effectiveLimitBytes`, and `excessBytes`. Return 409 because the current storage state determines whether Save can proceed. The fields always appear on quota rejection, including zero. Publish invalid-override unavailability as 503. Follow the existing Console browser envelope for paired API domain errors and the Cloud JSON `message` convention with the operation-specific `code` and optional details. Keep adapter-specific envelopes outside shared operations.

## Phase 1: Establish the shared operations and admission boundaries

### Changes

- [x] `platform/internal/savedupload/validation.go`, `store.go` and new `workflow.go` — reuse `Preview` and factor proposal selection, typed stream/confirmation inputs, and saved selection into transport-neutral functions. Extend `SaveRequest` with the recorded-fact comparison for the operation’s required confirmation. Run it after validation, before observing a duplicate or running quota. Existing direct store fixtures may keep using the low-level primitive through an explicit call boundary. Export a reportable, exact public-field projection of processor metadata and the store import limit for adapters.
- [x] `platform/internal/savedupload/reads.go` — implement `DeleteAll` by walking valid confined namespace collections and committed filenames. Factor the regular-file check and removal used by `Delete` into the same confined routine for both callers. Bulk removal should attempt originals whose headers cannot be read because it already has authority for all local collections. Keep deterministic enumeration, continue past removal errors, and count each attempted failure once. Keep known counts if a directory cannot be scanned, continue other collections and include a storage failure for the unenumerated work so the response cannot imply completion. Ignore staging files and unrelated directories. A retry starts with a fresh scan.
- [x] `platform/internal/cloudbackend/saved_uploads.go`, `application_memberships.go`, `startup.go` — add backend operations taking `cloudauth.Caller` for Preview, Save, List, Inspect, Raw, Delete and analysis selection. Preview verifies Manager on the current app and obtains Manager/Owner candidates from the existing discovery query, carrying current lifecycle internally to exclude Deleting apps from eligible destinations without changing the existing discovery DTO. Save uses `admitWrite(..., ManagerPermission)` before processing inputs. Reads and individual removal use `RequireApplication(..., ManagerPermission)` and the authorized row namespace. Do not use user-supplied filesystem paths or any resolved engine connection.
- [x] `platform/internal/cloudbackend/saved_uploads.go` — add `checkManualUploadQuota` in the Save admission callback. Read the current atomic runtime snapshot at that check, reuse the existing `cloudconfig.Reloadable.QuotasFor(namespace)`, sum `Store.Usage(namespace)`, and apply `delta = incomingSizeBytes - observedReplacedSizeBytes`. Accept `delta <= 0` or `current + delta <= limit`. Otherwise report current usage, effective limit and `current + delta - limit`. Compute the comparison with byte arithmetic that cannot wrap and preserve the exact contracted values in their representable range. Detect an already-invalid override before opening storage and read the current quota again at the actual save-time callback, handling a newly invalid override as 503. No later permission, duplicate, quota, or creation check gates the rename. Keep the filesystem usage helper accessible for PR 2.4.10.
- [x] `platform/internal/console/service.go`, new `platform/internal/console/saved_uploads.go` — construct the saved store with the protected persistent root and existing `artifactService.ImportLimit()`. Compose local operations independently of HTTP. Preview and Save capture the selected `target.Scope`, check a fresh authenticated `Scope.Probe` response, and call `RequireCurrent` before storage. Map target authentication, unavailable, incompatible and rotated scope failures using the existing `applicationclient.Failure` and Console error conventions. Use only probe-advertised namespaces, retain per-request explicit current and confirmed destinations, and reject a stale or unavailable target for a new Save. Keep existing local reads and all removal operations independent of target state. Keep transient open on its original artifact route.

### Automated verification

- [x] From `platform/`, `go test ./internal/savedupload ./internal/cloudconfig ./internal/cloudbackend ./internal/console -run 'SavedUpload|ConfigReload' -count=1` — covers core validation, save admission, retryable local deletion, and fresh configuration.

### Optional developer checks

None for the shared operations.

## Phase 2: Share authorized analysis and expose the two HTTP adapters

### Changes

- [x] `platform/internal/evidence/owner.go`, `artifact/import.go`, `artifact/service.go`, `savedupload/reads.go` and new `savedupload/analysis.go` — add an explicit saved evidence reference whose owner is destination-specific. Expose a confined original snapshot with metadata from its open handle. Extend the existing bounded, evictable artifact import/bundle installation to accept the authorized saved snapshot and to resolve a handle by saved destination, trace ID, and selected copy. Compare file identity from the open handle (`os.SameFile` with size and modification time), not from a later path stat. Check the saved file on every detailed request before reusing an analysis bundle. Bind paged analysis to the existing artifact handle/cursor and expire stale continuations when the selected copy changes. A request already using a snapshot can finish with that snapshot. Save and raw streaming remain independent of derived-cache availability. Existing TARGET and IMPORTED references retain their behavior. Keep all derived cache files disposable and subject to existing capacity and expiry policy.
- [x] `platform/internal/cloudbackend/startup.go` and `server.go` — compose the shared trace-analysis service over a protected temporary workspace with existing Console artifact defaults for derived data. Keep that workspace separate from installed data roots and close the service before cleaning it after requests stop. Use an isolated workspace with production startup/shutdown fixtures. Adapt artifact construction to permit an explicitly file-only Cloud instance with no target loader or stream opener as a coherent constructor mode. Ensure an unavailable derived cache cannot make saved listing, raw or deletion unavailable. Basic inspection can use `Store.Inspect` independently.
- [x] `platform/deploy/k3s/manifests/backend.yaml` and `installer_test.go` — provide and verify the writable temporary filesystem needed under the read-only Cloud container root. The dedicated disk-backed `emptyDir` supplies a stable workspace path with a 5 GiB volume limit. The persistent original stays on the encrypted upload mount. The protected workspace reclaims abandoned caches on same-pod startup, and pod replacement discards the volume. [Full Cloud durable trace storage](../future/roadmap.md#durable-execution-traces)
- [x] `platform/internal/browserapi/trace_analysis.go` and `router.go` — factor the existing detailed request/query/response handlers to accept an authorized saved selection resolver. Reuse the same analysis service, limits, DTO conversions and cursor behavior for both adapter paths. Scope comes from the authenticated path and resolver. Do not permit generic transient analysis endpoints to select an arbitrary saved handle by changing a JSON source field. Include explicit saved source in analysis responses. Forward shared typed operations for upcoming MCP reuse, plus the authorized raw snapshot for PR 2.4.3 ranges and PR 2.4.7’s later retained source.
- [x] New `platform/internal/cloudbackend/saved_uploads_rest.go`, `platform/internal/browserapi/saved_uploads.go` and `platform/internal/cloudbackend/backend.go` — register the table above using method-specific Cloud mux handlers and existing loopback route policy. Parse import selectors strictly, preserve store limits and declared length checks, and map shared diagnostics. Apply no-store, fixed safe attachment headers and content length from the opened file. Share saved raw response streaming across adapters, retaining bounded copying, closing on completion/cancellation, and no JSON after the response commits. Do not send transport-supplied trace IDs into filesystem paths or unsanitized headers. Use existing loopback same-site download policy for GET and paired session/Origin/Host for all routes, with tab CSRF on Save and both deletion mutations. Preview holds no persistent state and uses the same local import CSRF policy. Use the browser console’s POST model for local JSON reads and `GET` for same-site raw navigation.
- [x] `platform/internal/cloudbackend/saved_uploads_integration_test.go`, `platform/internal/browserapi/saved_uploads_test.go`, `platform/internal/console/saved_uploads_integration_test.go` — implement the accompanying testing plan. Compare original file bytes and permission outcomes through actual router/composition entry points.

### Automated verification

- [x] From `platform/`, `go test -p 1 ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/console ./internal/cloudconfig ./internal/cloudbackend -count=1` using the supplied loopback PostgreSQL fixture — sibling regressions, signed REST, paired Console-only, and derived-analysis isolation pass.
- [x] From `platform/`, `go test -p 1 ./...` with the same fixture, resolving the pre-existing locked-input condition as described in the testing plan — all Go packages pass. Run the focused Windows cgo race checks in the testing plan.

### Optional developer checks

Final installation acceptance for concurrent same-directory rename and large streamed uploads over the installed ingress stays with PR 2.4.15. No installed or live companion service is needed here. [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Test Strategy

Start with a real signed REST request that currently has no upload route. Use real processor originals and the existing signed-user and PostgreSQL fixture for role, lifecycle, and route proof. Drive the production Console-only host twice over the same test profile and workspace to verify restart with no target. Use deterministic channel barriers at the quota admission boundary and targeted test doubles for fault injection, never a production save lock. Reuse prior store tests for both last-writer cases and filesystem containment. Verify detailed queries at shared route entry points using the same trace ID across isolated sources and destinations. The testing plan records exact commands and Windows fixture handling.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Signed REST operations, destination mismatch and lifecycle, isolated namespaces, incompatible inspect, exact raw and selected removal | Cloud operations and HTTP mux, shared `Store` and source-qualified analysis | `TestPostgresSavedUploadRoutesIntegration`, `TestSavedUploadRouteAdmission`, `TestSavedUploadAnalysisSelection` |
| Exact quota rejection bytes, no loss on reduction, neutral/shrinking overwrite, accepted overshoot, malformed override isolation and recovery | Cloud `checkManualUploadQuota`, latest snapshot and `Store.Usage`, existing Save admission callback | `TestSavedUploadQuotaReloadAndReplacement`, `TestSavedUploadConcurrentQuotaAdmission` |
| Offline restart and local auth, connected target for Save, same namespace across targets, bulk partial counts and retry | `console.Run`, fresh local probe, paired adapter, persistent `Namespaces`, `Delete` and `DeleteAll` | `TestConsoleSavedUploadsOfflineAndAcrossTargets`, `TestLocalSavedUploadRoutes`, `TestSavedUploadDeleteAllContinues` |

## Risks and Rollback/Recovery

Keep the existing on-disk original layout and trace version. Invalid streams, unconfirmed duplicates and quota rejections leave committed bytes and timestamps untouched. Unexpected local removal failure leaves the file for the next confirmed bulk operation. Recovery from a malformed Cloud override consists of fixing the entry and loading a fresh configuration snapshot. Reverting this ticket’s adapters would remove access through those entry points while leaving persisted originals in the PR 2.4.1 layout.

The approved numeric handoff leaves MCP and browser feature tests to PRs 2.4.3 and 2.4.4. The locked frontend install and integrated artifact rebuild from `go run ./internal/buildtool verify` can move to PR 2.4.15 when the backend-only changes pass the focused, installer and full Go checks. Record unexpected build failures separately from that planned verification handoff. The orchestrator owns any local commit, with the exact ticket title and no sync.

## Implementation Notes

- Published saved originals and existing derived bundles have independent lifetimes. The cache keeps selected saved snapshots under their destination and open file identity, allowing active leases to finish. Saved analysis is charged to the shared artifact cache capacity. The transient evidence inventory continues to report its own entries, and the persistent upload routes list committed originals.
- Derived analysis charges the raw working copy and each derived write to the 4 GiB aggregate cache. A saved trace can reach the import cap even if detailed analysis cannot fit that trace and its indexes in the cache. List, basic inspection, raw download and deletion use the saved original independently. The disk-backed pod workspace follows the Engine’s existing temporary-volume convention and gives filesystem allocation room beyond the artifact budget. The backend has no installed memory sizing prerequisite for a multi-GiB temporary filesystem. The durable trace contract covers persistent originals on the encrypted mount.
- Content references preserve the existing maximum identifier length. The opaque token has a compact discriminator for the saved source and analysis responses use `SAVED_UPLOAD`.
- A failed local bulk scan responds with storage unavailability and the known counts. A failed individual removal in an otherwise successful scan contributes one failed count and leaves that original for the next request.

## References

- [Ticket](../tickets/PR-2.4.2-scope-saved-upload-operations.md) · [Research](../research/PR-2.4.2-scope-saved-upload-operations.md) · [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)
- [Profile and import workflow](../future/roadmap.md#opening-a-trace-file) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Manual quota](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Uploaded trace permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions)
