# Full Cloud Application Deletion Implementation Plan

## Overview

- Ticket [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md)
- Research [Full Cloud Application Deletion Research](../research/PR-2.4.14-delete-applications-through-cloud.md)
- An owner can request deletion from REST, HTTP MCP or the existing application management page. A successful admission reports durable `Deleting` and reconnect reads show that state until cleanup removes the application row.

## Current State

Baseline `d0cba9a` includes `RuntimeState.DeleteApplication` in `platform/internal/cloudbackend/application_deletion.go`. It checks current access before lifecycle, checks the shared management admission gate and publication slot, commits `Deleting` on the original row and starts process-owned work. The worker in `application_deletion_worker.go` waits for writer proof, clears application data and releases the row last. `startup.go` already skips Deleting applications during ordinary recovery. Neither Full Cloud route registry nor the browser exposes Delete.

`Backend.ApplicationStatus` in `application_status.go` reads the authorized application row and publication records in one repeatable-read snapshot. `applicationStatusView` currently omits the row's `Application.State`. Its `ServingStatus` has independent requests-disabled, publication and routing rules. `ListApplications` in `application_memberships.go` already lists authorized rows until the worker removes the original application row.

`ApplicationManagementPage.tsx` uses the shared status and pack reads, a local write guard and a reconnect flow. Its serving label map contains an unused `deleting` entry. The existing route and keyed workspace outlet supply the current app identity and role. The pre-existing untracked `platform/web/debug.log` is unrelated and must be preserved unopened.

## Desired End State

| Operation | REST | HTTP MCP | Browser |
| --- | --- | --- | --- |
| Admit deletion | `DELETE /api/cloud/v1/applications/{applicationId}` returns HTTP 202 with `{applicationId, namespace, state: "Deleting"}` | `delete_application(applicationId)` returns the same three fields as a structured success | The Owner opens a local confirmation for the selected application, then one explicit confirmation sends the REST request. Cancel sends zero requests. |
| Read lifecycle | Existing status includes required `state: "Active" \| "Deleting"` | The existing status tool returns the same field | Management shows `Deleting` promptly on admission and reads it on reload and reconnect. Serving and latest publication facts retain their meanings. |
| Denied or busy | Standard invalid-credential, permission and hidden/absent responses. An admitted management write yields HTTP 409 with “Application management work is in progress. Retry deletion later.” | Existing authentication and permission tool errors, with the same retry message for busy | Manager retains the existing diagnostics and quota access and sees no Delete affordance. An owner sees the same retry message after a busy response. |
| Finish or stop cleanup | Fresh discovery omits the row after success and status becomes 404. Failure/interruption keeps `Deleting` and the existing create conflict with the prior application ID. | Equivalent discovery, status and create conflict | Fresh discovery removes the picker entry after success. Failure/interruption keeps the same lifecycle display and reserved application. |

Both result identity fields are the assigned namespace. The required `state` field follows the existing reserved-slug conflict and Go type `ApplicationState`. Keep busy message-only as a standard actionable problem, retain structured `reason: "Deleting"` for an already deleting application and structured `state: "Deleting"` on reserved create. Map admission uncertainty to HTTP 503 and the equivalent safe tool error with the existing retry message. Owner-facing deletion lifecycle has one Deleting value for running, failed and interrupted cleanup. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Application status](../future/go-backend-roadmap.md#application-status) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md#reading-the-tables)

## Scope

### In scope

- Full Cloud REST and HTTP MCP admission, shared status response, existing management UI, corresponding API documentation and signed service tests.
- Ordinary application access masking, management conflicts, status during missing packs or engine disconnect, one local confirmation, reconnect without resubmission, and disappearance after successful cleanup.

### Out of scope

- Worker or persistence redesign, operator repair and automatic restart resumption, new history events or surfaced worker stages, Console-only application deletion and API/compatibility version increments. [Accepted V1 deletion decision](../future/go-backend-roadmap.md#application-permissions) · [Phase 4 scope](../phases/go-backend-phase-4-diagnostics-and-deletion.md#what-belongs-here)
- Phase-wide live-subscription and stale retention selection/report scenarios across recreation, installed K3s and volume checks, and the external live-companion walkthrough. [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md) · [Verification ownership](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Active Project Guardrails

The design lens records no active project-specific guardrails. The root Go backend instructions require the same capability across all Full Cloud interfaces. `platform/AGENTS.md` and the approved ticket notes allow lockstep contract updates in the development checkout. Update all consumers and fixtures together. Preserve diagnostic data fidelity. The orchestrator owns any exact-title local commit. The run has no sync authorization.

## Impact and Risk Analysis

- A duplicate adapter-side authorization or a separate write path would duplicate checks and risk acknowledging before commit. Both transports must use the existing runtime method and ordinary access error mapping. Keep Caller and Manager denials ahead of any lifecycle hint and hide the application from unrelated principals.
- Resource status may be fresh with an offline engine or deleted pack directory. Read lifecycle from the same authorized row as existing status and keep management status accessible even if an independent pack request fails. A browser Delete action depends on current Owner discovery and fresh Active status. Pack availability matters to Stage and Validate.
- A status response begun before Delete can show Active. Keep the accepted state visible while invalidating pre-admission reads with the existing refresh mechanism. Clear the pending confirmation on loss of scope, access or connectivity. Reconnection performs read-only reconciliation of a lost result. The shared gate remains authoritative across tabs and processes.
- A published application's worker may be held on drain; an idle unpublished application may disappear immediately after admission. Let a fresh status 404 and discovery omission replace any provisional browser display. Do not promise a minimum Deleting display duration or hold the application in the listing after row release.
- Tests use disposable filesystem roots and loopback DB/issuer/engine. Real Chromium must run with current embedded assets. A sandbox-only launch or filesystem failure needs a narrowly scoped host retry. See the testing plan for the exact local fixture and pin checks.

## Implementation Approach

Keep one owner mutation in `RuntimeState.DeleteApplication`. Define the small shared accepted wire projection from the returned `Application` once and use it in both adapters. The existing asynchronous worker, drain proof, recovery state and row release govern the result. `Backend.ApplicationStatus` exposes the database state without changing the meaning of serving status or querying the filesystem. The browser follows the same auth, response and scoped refresh behavior for Delete as it does for existing operations, with a confirmation local to management.

## Phase 1: Shared public admission and lifecycle wire fields

### Changes

- [x] `platform/internal/cloudbackend/backend.go`, `server.go`, and new `application_deletion_rest.go` — register and readiness-allowlist `DELETE` on `createApplicationPath + "/{applicationId}"`. Authenticate with `authenticateREST`, read the route variable, pass the caller and namespace to `RuntimeState.DeleteApplication`, and serialize the shared accepted projection with `writeJSON` at 202. Avoid a second lookup after admission, since cleanup may already have released the row. Authenticate before admission and return the standard readiness response while starting.
- [x] `platform/internal/cloudbackend/mcp_application_tools.go` — register `delete_application` with `cloudApplicationInput`, the application's normal required string field and strict input schema. Describe owner-only permanent deletion and accepted background cleanup, and use the adapter's write-tool convention. Return the same accepted projection or let `cloudMCPError` handle errors. The Console-only tool registry remains governed by the profile contract.
- [x] `platform/internal/cloudbackend/applications_rest.go` and `mcp_application_tools.go` — map `errApplicationDeletionBusy` to conflict and matching retry text, and `errApplicationDeletionUnavailable` to service-unavailable and matching retry text. Publish stable sentinel messages and log only internal reasons using existing conventions. Reuse `writeOperationError`/`cloudMCPError` for standard access and Deleting conflict. Preserve POST/create's separate reserved-slug response.
- [x] `platform/internal/cloudbackend/application_status.go` — add required `State ApplicationState` serialized as `state` in `applicationStatusView` and populate it from `app.State` after the existing creation-scope validation. Current REST and MCP adapters already return that view. Preserve serving precedence, saved/effective settings and last publication/restore information. The discovery query needs no production change.
- [x] Update `ai/thoughts/future/go-backend-roadmap.md` under Application status and deletion, `phase-2-rest-api.md` under application status, and `phase-3-api.md` under discovery/access and the status tool. Document the required lifecycle field and this Phase 4 addition to the existing resource and tool contract. Preserve other historical PR attributions. Document accepted versus ordinary errors and that status/discovery reflect the row rather than the worker stage.
- [x] `platform/internal/cloudbackend/application_status_rest_test.go`, `application_status_integration_test.go`, `mcp_application_tools_test.go`, and new `application_deletion_interfaces_integration_test.go` — add the route readiness, exact tool inventory/schema and signed REST/MCP cases in the testing plan.

### Automated verification

- [x] From `platform`, run `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^Test(ApplicationLifecycleRoutes|ApplicationLifecycleStatusIntegration|CloudMCPApplicationToolSchemasIntegration|PostgresApplicationDeletionInterfaces)$'` and verify logs show the selected DB cases actually ran.

### Optional developer checks

None.

## Phase 2: Confirm once and reconcile in management

### Changes

- [x] `platform/web/src/cloud/applicationApi.ts` — make `ApplicationStatus.state` a required `Active | Deleting` type and define the accepted result with `state: "Deleting"`. Add a canonical bare application resource URL using existing encoding, composing subresource paths on it without adding a trailing slash to Delete. Implement the DELETE request through `applicationJSON` and the signed session.
- [x] `platform/web/src/cloud/ApplicationManagementPage.tsx` — use an accessible single confirmation with focus management, an explicit Cancel and “Delete application”, and copy naming the current application and permanent removal of the application, packs, traces and history. No slug field. Open only for the selected Owner on fresh Active status; recheck scope, eligibility and the immediate in-flight ref on confirmation. Use the existing outlet key and abort lifetime for application/role changes and clearing the dialog on loss of eligibility or connectivity. Share the local pending-write guard with Stage and Validate. Let an external concurrent management write reach Go's actionable busy handling.
- [x] In the same page, render a lifecycle fact with `Deleting` when the authoritative field reports it and remove the unused serving alias. Apply a scoped hint only after reading a durable accepted response, invalidate the outstanding Active read and refresh status/discovery. Keep writes disabled while the hint or status reports Deleting. Stop loading and displaying pack controls for the deleting application, using the status/management section for Delete feedback. Let the fresh post-admission status replace the hint, including when rapid cleanup and recreation returns a new Active row at the same namespace. Clear sensitive view on confirmed absence or access loss. Prevent late pack errors or transient read issues from replacing known Deleting with a misleading Active presentation. A lost response uses the existing reconnect flow and tells the owner to check status after reconnecting. Busy and permission use the existing problem message. An already-deleting conflict refreshes authoritative status. Reconnect, reload, polling and selection changes issue reads only. A new manual submission after an Active reconciliation requires a new confirmation.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` and `platform/web/e2e/cloud-applications.spec.ts` — update status fixtures to include `state`, and add focused browser-component behavior cases including drop-after-submit and no replay. Preserve existing upload, validation and document flows. Reuse existing dialog styles where possible, and apply any scoped styling in `platform/web/src/styles/index.css` only as needed.

### Automated verification

- [x] From `platform`, run `npm --prefix web run typecheck` and `npm --prefix web test -- CloudApplicationWorkspace.test.tsx`. The browser sends zero Delete requests on cancel or reconnection, exactly one on confirmation, and shows the persisted lifecycle independently of pack and engine state.

### Optional developer checks

None.

## Phase 3: Signed shared-service verification

### Changes

- [x] New `platform/internal/cloudbackend/application_deletion_browser_integration_test.go` and `platform/web/e2e/cloud-application-deletion.spec.ts` — use one real Go service per scenario with Playwright, authenticated REST and local signed HTTP MCP. Follow quota browser fixture conventions for origin, signed storage and Go checkpoints. Reuse the pinned Java deletion test's held final-trace gate for successful browser deletion. Exercise pending upload, accepted and interrupted reads and a cleanup failure after file removal. Keep existing component cases for detailed isolation/termination proof and use publicly admitted Delete here. See test plan for control boundaries, test matrix, and safe execution.

### Automated verification

- [x] Run the focused signed native and Chromium suite and broad Go/web checks in the testing plan. A Playwright skip or a server without current assets does not satisfy this gate.

### Optional developer checks

See [installation and live-companion handoff](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). The ticket-owned three-interface checks are automated gates here.

## Test Strategy

Start with a signed owner DELETE of an idle application without an eligible engine against a real ready service and check the durable 202 contract. Use targeted contract tests for exact schema and error mapping, component tests for browser races and transport loss, and real signed Chromium with a bounded local controller to prove public behavior on the same service. Keep the existing native tests for deeper worker semantics and independent SQL/filesystem proof.

## Implementation Notes

- An observed Deleting transition invalidates staged-pack reads, file selections and pending browser mutation callbacks within the current scope. If the same namespace returns Active after recreation, management waits for a new pack read. A brief accepted-state hint also suppresses stale serving facts until the authoritative status arrives.
- The signed deletion browser suite uses deterministic checkpoints for a real upload hold, JVM final-trace hold, Console disconnect and reconnect, late release failure, and a real Go restart. It uses private disposable roots and disables Playwright trace capture.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Owner REST, local HTTP MCP and browser on the same service; cancel, then confirm while a real invocation drains | Route and tool delegate to `RuntimeState.DeleteApplication`; management confirms locally | Wire checks exercise all three admission paths on separate fixture applications. Chromium counts zero requests on Cancel and exactly one on confirm while the pinned JVM holds a final trace write. SQL verifies the accepted creation persisted `Deleting`. |
| Reload or reconnect sees Deleting; fresh list omits successfully removed application | Required state from `Backend.ApplicationStatus`; management reads it after reconnect; current discovery joins the live row | Chromium reload and signed REST/MCP read Deleting before proof; release writer and verify fresh discovery in all three interfaces omits the row. |
| Manager diagnostics and quota without Delete affordance or permission | Shared Owner check and existing scoped management navigation | Active Manager uses real diagnostics and quota, sees no Delete and receives ordinary denial from direct signed REST/MCP. Hidden apps stay hidden. |
| Busy management conflicts, failure/interruption and reservation across interfaces | Retryable mapping for admission; existing durable row and reserved-slug response | Established upload hold yields prompt matching conflicts. Force late cleanup failure and perform Go restart during separate admitted cleanup. Signed status and browser agree on Deleting and create conflicts identify the same reserved namespace. |

## Risks and Rollback/Recovery

Repository rollback is a coordinated source and generated-asset rollback. The existing Deleting row and file removal semantics are irreversible through Cloud. V1 leaves interrupted/failed rows reserved for operator intervention. Tests constrain all cleanup failures to owned disposable roots. This ticket expects its public checks to pass. Record any genuinely deferred intermediate build under the approved named handoff with exact command, failure, residual risk, and PR 2.4.15 as receiving owner, then verify the integrated sequence at phase close. [Ticket pipeline notes](../tickets/PR-2.4.14-delete-applications-through-cloud.md#pipeline-notes)

## References

- [Ticket](../tickets/PR-2.4.14-delete-applications-through-cloud.md) · [Research](../research/PR-2.4.14-delete-applications-through-cloud.md) · [Testing plan](PR-2.4.14-delete-applications-through-cloud-testing.md)
- [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Phase-close ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
