# Browser Application Discovery and Staging Implementation Plan

## Overview

- Ticket: `ai/thoughts/tickets/PR-2.3.10-discover-and-stage-applications-in-the-browser.md`
- Research: `ai/thoughts/research/PR-2.3.10-discover-and-stage-applications-in-the-browser.md`
- Outcome: Signed-in users discover and select applications in their current tab and read the authorized OpenAPI document. Managers also read serving status and stage and validate a ZIP.

## Current State

The committed Go baseline implements shared discovery, Manager status, retained pack reads, Stage, and explicit Validate. `ListApplications` emits the assigned namespace, actual role and absolute documentation URL. `Backend.ApplicationStatus` returns independent serving status, latest operation and last confirmation. `RuntimeState.Stage` and `RuntimeState.Validate` enforce admission and use ordinary staging and validation. `retainedStagedPack` supplies the current marker, original actor and time, and the last completed report when requested.

PR 2.3.3 is in progress in this checkout. Its latest preview has `BrowserBootstrap` loading `/api/browser/profile`, a Cloud router with account and consent routes, and `CloudSessionProvider.authenticatedFetch` sending verified direct-user credentials to same-origin `/api/cloud/v1/` paths. The PR 2.3.7 OpenAPI handler is planned. Check the committed route composition, signed-in fetch and profile shapes from PR 2.3.3 and the document producer from PR 2.3.7 before editing. The currently observed implementations and plans establish the needed contracts without requiring an alternate Cloud backend or provisional auth path.

The Cloud K3s ingress explicitly excludes `/readyz`. The public profile endpoint is available under the normal ingress branch. Existing application paths return application and engine outcomes independently of that public profile endpoint.

## Desired End State

The Cloud profile has a signed-in application picker, an application-scoped documentation link and a Management link for a discovered Owner or Manager. A direct management URL receives a fresh check from the shared operation. Signed-in discovery shows Caller applications. A second tab or companion activity leaves the first tab's selected namespace unchanged. The Console-only profile continues to use its local session, local MCP credentials and diagnostic modules.

The application workspace displays independent serving and publication facts, an upload result with its returned revision, and the latest completed validation report for that same revision. A check that completes with invalid findings replaces the saved report. An unavailable check leaves the saved report and time visible. A connection outage to Go shows **Disconnected** and reconnect reloads the tab's data with GET requests. A reachable Go response that describes engine unavailability remains visible as an application outcome.

## Scope

### In scope

- Browser profile and module composition, signed-in discovery, per-tab route scope, Caller documentation and Manager status, Stage and Validate.
- Retry and reconnect behavior on the public Cloud application surface, sharing the existing authentication provider and operation paths.
- Browser component evidence and reusable local service evidence for permission, scope, validation and status.

### Out of scope

- Browser reviewed Publish, Restart, promotion, access, settings and history management, assigned to the administration UI workstream.
- Browser Invoke and its tests, assigned to the V2 playground. REST and MCP deliver V1 Invoke.
- Application-scoped Cloud diagnostic subscriptions and retained reads, assigned to Phase 4. Existing standalone diagnostics remain configured through the Console-only modules.

[Phase 3 browser delivery and handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply the platform instruction to preserve Cloud and Framework data and enforce role boundaries through the application operation. Render descriptions, errors and report content as text.

## Impact and Risk Analysis

| Risk | Boundary |
| --- | --- |
| Stale discovery opens a privileged route or leaves protected information visible after a denial | Scope every request by current URL, render access and missing states from the shared operation, discard old-scope results, and clear affected resource data when a fresh scoped read denies access. |
| A stored selection leaks across tabs or a slow result from A affects B | Use the scoped router URL as the selected application. Key requests, feedback and writes by route application, and cancel or ignore old view reads when the route changes. |
| A documentation link sends a bearer to a foreign origin or renders executable content | Validate the returned URL against the current origin and exact encoded application docs path, then use the existing signed fetch with redirects refused. Render the authoritative document as text. |
| Reconnect repeats a possibly applied write | Separate read reload from user-triggered POST handlers. A lost reply leaves the outcome uncertain and reconnect fetches saved state. |
| Engine outage looks like a lost browser connection | Keep Go reachability independent of serving status, catalog availability, validation availability and permission errors. Public recovery uses the profile route that production ingress forwards. |
| UX associates report or target with the wrong state | Keep staged revision, latest operation target, serving status and confirmation distinct. Key report feedback by revision ID. |

## Implementation Approach

Use `/applications`, `/applications/:applicationId/documentation` and `/applications/:applicationId/management` as browser routes. The URL expresses each tab's selection and preserves the current view on reload and direct navigation. Keep sign-in and consent usable without mounting the application workspace or polling it. After ordinary sign-in, route the home index to the picker and preserve direct scoped links across signing in. Extend the shared profile module descriptor in one place for the application picker and the scoped documentation and management routes. Compose the Cloud shell using the selected profile's descriptors. If extracting generic link rendering from `App`, keep Console-only pairing, target and activity providers with the standalone shell. The workspace projects scoped links using the currently discovered role. Direct route loading calls the authorized REST adapter whether or not the last discovery offered that link.

Reconcile fresh discovery on initial mount, focus, recovery, explicitly requested refresh and a modest workspace read poll. Poll the active status view for independent status transitions. Treat 403 and 404 on the current scoped read as authority for that view and schedule a discovery refresh. Do not infer revocation from a validation-only 404 for a missing retained revision. When discovery changes the current app's membership or role, refresh the currently mounted scoped resource and remove stale controls. On scope changes cancel or supersede requests by captured namespace and use the existing session provider for 401. The selected view also remounts on a discovered role change, so a later Manager grant starts from fresh protected state and cannot resurrect an older tab-local upload result. A successful in-flight mutation can update only its original namespace view.

Classify a non-aborted transport rejection or gateway failure (502, 504 or a non-JSON 503 on these requests) separately from Go application responses such as 403, 404, JSON 503 or `servingStatus: "temporarily_unavailable"`. Track reachability once in the Cloud application workspace. Use a public, no-cache `GET /api/browser/profile` probe on mount/focus and on a bounded timer, with a prompt probe after a failed application request. Maintain one in-flight probe and cancel on unmount. A good Cloud profile response after an interruption triggers discovery and current view GETs once. A startup profile 503 defers reloading until a usable profile is available. Present **Disconnected** during lost transport, retaining route scope and disabling writes until the current protected state is refreshed. A background normal-data refresh cannot cause a replay. No new Go route or ingress scope is needed.

## Phase 1 — Register the authorized application workspace

### Changes

- [x] `platform/web/src/app/modules.tsx` and `platform/web/src/app/routes.tsx`, using the existing `platform/web/src/app/BrowserBootstrap.tsx` — register the picker and scoped page descriptors in Cloud module selection. Preserve the PR 2.3.3 bootstrap, consent route and authentication provider. Exercise the same route definitions in the browser and a Cloud memory-router fixture.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.tsx` — add the signed-in layout, a labelled application picker, current role and scoped links. Treat the URL namespace as the tab selection, with no persisted cross-tab preference. Use `CloudSignInPage` or its shared form for direct links needing sign-in, retaining the requested route after verified sign-in.
- [x] `platform/web/src/cloud/applicationApi.ts` — model the actual discovery list and common HTTP status errors using `useCloudSession().authenticatedFetch`. Encode route params as path segments and keep responses scoped to their request. Avoid mirroring role enforcement from Go.
- [x] `platform/web/src/app/routes.test.tsx` and the new `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` — cover both profile module sets, role-appropriate links, direct route behavior and independent application selections.

### Automated verification

- [x] `npm --prefix web run test -- src/app/routes.test.tsx src/cloud/CloudApplicationWorkspace.test.tsx` — Cloud picker applies discovery and route scope and standalone retains its existing routes.

### Optional developer checks

None.

## Phase 2 — Present authoritative documentation and serving status

### Changes

- [x] `platform/web/src/cloud/InvocationDocumentationPage.tsx` and `applicationApi.ts` — use the selected discovery item's absolute `documentationUrl` after validating same-origin, exact application path and absence of unexpected credentials/hash/query. Pass its path to signed fetch. On direct links where discovery no longer returns the app, call the same contracted namespace URL through the shared adapter to obtain the backend's missing/inaccessible result. Display the complete OpenAPI document and the observed publication metadata if present. Empty valid `paths` shows **No published skills** with the producer explanation. An unavailable response replaces the document with an unavailable state and a retry. Preserve statuses and treat all document strings as text.
- [x] `platform/web/src/cloud/ApplicationManagementPage.tsx` — load Manager `GET /status` through the shared endpoint on direct or picker navigation. Display `servingStatus` using the contract names and `latestOperation` as its kind, request ID, outcome and **Target version** where supplied. Show last confirmation's operation and time separately when present. Avoid deriving an active version from the target or a staged revision.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` — cover docs path safety, access loss, the connected empty case, unavailable with previously rendered bytes, and independent pending/serving and engine disconnect status.

### Automated verification

- [x] `npm --prefix web run test -- src/app/routes.test.tsx src/cloud/CloudApplicationWorkspace.test.tsx` — signed scoped reads, document availability and status presentation use the existing wire shapes.
- [x] Run the consolidated signed PostgreSQL integration command recorded in the testing plan.

### Optional developer checks

None.

## Phase 3 — Stage and validate a specific revision, then recover by reading

### Changes

- [x] `platform/web/src/cloud/ApplicationManagementPage.tsx` and `applicationApi.ts` — read `GET /packs?includeValidation=true` for the current staged revision and its saved report on mount and recovery. Keep Stage and Validate as explicit user actions, with one in-flight submission per visible form. Stage posts the original file with `Content-Type: application/zip` to `/staging`. Display the returned `stagedRevisionId` and feedback, preserving linked actor and timestamp from retained pack reads where present. Validate posts the displayed exact revision ID to `/validate`, including when another interface stages a different ZIP. Treat completed reports as replacements regardless of validity. An unavailable result has separate attempt feedback. When the prior completed report is absent locally, reconcile it from the matching retained row.
- [x] `platform/web/src/cloud/ApplicationManagementPage.tsx` — render the completed timestamp, engine report, Cloud issues and missing variable occurrences by revision. Handle a structured Stage preflight rejection without replacing the currently staged revision. If a concurrent new Stage occurs, retain the current user's displayed receipt and revision through completion and avoid attaching a delayed feedback response to another revision. Recovery reads the latest saved state and identifies the returned revision on any observed mutation success.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.tsx` and `platform/web/src/cloud/cloudReachability.ts` — use the public profile probe and active route read generation described above. Show a common live-region connection state. Guard both write handlers by connection/pending state. Preserve Retry affordances for read failures, uncertain upload and unavailable validation without replaying either POST on recovery.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`, `platform/web/e2e/cloud-applications.spec.ts` and `platform/web/src/styles/index.css` — add accessible file input, status feedback and focused browser tests. Exercise two independent tabs and a single interrupted upload using the existing embedded-web fixture with deterministic loopback responses for the Cloud endpoints. Reject requests to private `/readyz` in the reconnect fixture.

### Automated verification

- [x] `npm --prefix web run typecheck` and `npm --prefix web run test` — compiler and browser suite pass.
- [x] Run the consolidated signed PostgreSQL integration command recorded in the testing plan.
- [x] Run both profile builds with the pinned toolchains and verify the asset manifest. The testing plan records the full commands and the completed Full Cloud link recovery after disk exhaustion.
- [x] `npm --prefix web run test:e2e -- --workers=1 cloud-applications.spec.ts shell.spec.ts pairing.spec.ts` — exercised profile routing, two real tabs and a reconnect using publicly available paths.

### Optional developer checks

None. The external live companion and deployed acceptance scope remains governed by the Phase 3 handoff.

## Test Strategy

Use the real React router and profile modules in browser components, a controllable signed browser session and deterministic HTTP fixtures. Reuse the repository's signed issuer, disposable PostgreSQL and lightweight Console/engine tests to prove the endpoints enforce existing role and lifecycle contracts. Cover two-tab state and a transport loss during a pending upload through one local Chromium spec, using the existing embedded-web executable for assets. Keep fixture requests local. The fixture can simulate separate browser connectivity and engine states without requiring a Kubernetes deployment.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Owned and Caller apps in separate tabs, direct docs, denied Manager link, revocation, empty/unavailable docs | Cloud route-scoped workspace, fresh discovery and authoritative docs route | Two-tab Chromium test, component denial/revalidation cases, signed discovery and docs fixture |
| Non-owner Manager stages and reruns explicit validation, saved report survives unavailability, no Publish, A serving while B is pending | Manager page reads status independently, sends Stage and exact-revision Validate, treats pending version as target | Component wire/body and labels, existing PostgreSQL Manager lifecycle, status and validation tests |
| Menu and routes match profile and permission, no browser Invoke | Cloud module descriptors and role-filtered navigation, existing Console-only modules | Profile/router tests plus Full Cloud and Console-only build and standalone shell/pairing specs |
| Browser loses Go during upload | Failed transport and public profile probe, one user-submitted write, reload GETs | Chromium outage/reconnect spec with request counts and first returned saved revision |
| Engine disconnect while Go remains reachable | Separate reachability and application status | Component status transition with reachable profile and unchanged latest receipt, existing engine fixture |
| Stage before first publication, invalid and unavailable rechecks, downgrade and removal | Distinct staging feedback and status, report reducer keyed by revision, fresh read denial | Component transitions and PostgreSQL tests for validation, membership and status |

## Risks and Rollback/Recovery

This ticket changes the browser and adds local verification. It needs no database migration, credential change or deployment route. On reconnect the browser recovers by reading the current tab scope. If a response was lost after mutation, the ordinary status and pack operations show saved state and the user decides whether to submit again. A full browser reload reproduces the route's selection. Before accepting final results, recheck that documentation and auth tests exercise the committed prerequisites rather than a transitional mock contract.

## References

- [PR 2.3.10 ticket](../tickets/PR-2.3.10-discover-and-stage-applications-in-the-browser.md) · [Research](../research/PR-2.3.10-discover-and-stage-applications-in-the-browser.md)
- [Phase 3 API](../future/phase-3-api.md) · [Phase 2 status and pack wire shapes](../future/phase-2-rest-api.md)
- [Console navigation and modules](../future/roadmap.md#console-navigation-and-modules) · [Status](../future/go-backend-roadmap.md#application-status) · [Staging and validation](../future/go-backend-roadmap.md#staging-revisions-and-validation)
