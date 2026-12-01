# PR 2.3.10 Code Review — Cycle 1

## Scope and Repository State

Reviewed `platform/web/` and the PR 2.3.10 plans in the isolated catalog worktree based on `d1505d8`. The handoff lists the complete browser diff, including untracked React, TypeScript and Chromium files. PR 2.3.7 changes in the same worktree are prerequisites outside this review's edit scope. Checked the application routes and Go response writers to establish the authorization and recovery behavior.

## Findings

No outstanding actionable findings.

## Findings Resolved in This Context

### [P2] Recover when the gateway reports an unavailable Go backend

- **Location** `platform/web/src/cloud/applicationApi.ts:98` and `platform/web/src/cloud/cloudReachability.ts:34` before the fix.
- **Scenario and impact** A gateway returns plain-text HTTP 503 when a write loses its response or a profile probe cannot reach Go. The browser treated that reply as an ordinary application error or ignored it during probing. It stayed connected in the UI and skipped the read-based recovery path. If the gateway response followed an accepted upload, the user could submit another upload without the reconnect read reconciling the staged revision.
- **Evidence** Both new browser cases failed waiting for **Disconnected**. Application and startup errors from the Go endpoints use `writeMessage` and `writeJSON`, which set `Content-Type: application/json`. An existing 503 catalog regression also verifies the app-level outcome stays visible when Go is reachable.
- **Fix** Share the gateway classification between scoped reads and writes and the public probe. A non-JSON 503 now enters recovery. A Go JSON 503 continues through its application or startup path. A valid later profile response reloads scoped reads and preserves the single submission count.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Per-tab application selection, Caller discovery, authorized docs and revocation | `SignedInWorkspace` uses the scoped URL. `InvocationDocumentationPage` uses signed reads with an exact same-origin path and renders raw OpenAPI text. A scoped denial refreshes discovery. | Current workspace tests cover direct links, refusal of altered paths, empty and unavailable docs, Manager downgrade and removal. Step 4 ran the two-tab Chromium fixture. | Implemented |
| Non-owner Manager staging and exact-revision validation while serving remains independent | `ApplicationManagementPage` posts the original ZIP and submits the displayed revision ID for validation. An unavailable attempt retains the existing completed result. Status badges and receipt details come from a separate read. | Current workspace tests assert the exact ZIP object, validation payload and four explicit write calls, as well as the pending target label and invalid report replacement. Step 4 ran the signed service fixtures. | Implemented |
| Profile-appropriate routes and controls | `cloudModules` registers the Cloud workspace with documentation and management child routes. The standalone descriptor retains its local modules. Direct management navigation calls the Manager operation. | Current route and workspace tests passed. Step 4 paired both profiles with local browser and profile checks. | Implemented |
| Interrupted upload, recover by reading and keep one write | `cloudReachability.ts` uses the public profile with a generation check and reload callback. Accepting gateway 503 as a loss reuses this path. Stage remains an explicit form submit. | Both current upload-loss cases, the startup-probe case and Step 4 Chromium cover recovery. The workspace cases keep the upload count at one and reload only after a current successful probe. | Implemented |
| Engine-only outage while Go responds | `StatusFacts` projects `temporarily_unavailable` and latest receipt independently of the public Go reachability probe. | Current Manager status and documentation-unavailable tests verify the engine/application outcome without **Disconnected**. | Implemented |
| Stage before publication, latest validation result, and access changes | Status and staged revision are separate. The selected revision preserves its completed report on an unavailable attempt. A role change remounts the view and aborts its former scope. | Current test stages while **Not yet published**, replaces the valid report with a completed invalid result, retains it across an unavailable retry and verifies downgrade and restored access. | Implemented |

## Active Project Guardrails

- The design lens records no additional guardrails. The browser sends verified bearer credentials only to the exact same-origin Cloud route. It renders the canonical document and reports as text, which preserves their content and avoids interpreting markup.
- The shared operations continue to enforce current authorization. The staged pack and documentation workflows use those existing REST paths. Browser Publish, diagnostics and Invoke remain with their governing Phase 3 handoff.

## Open Questions and Assumptions

- The gateway check uses the response content type because Go emits JSON 503 errors on the relevant operations and browser profile. The local tests exercise a generic plain-text 503 along with the existing Go JSON shapes.

## Verification Results

- FAIL before fix — `npm --prefix web run test -- src/cloud/CloudApplicationWorkspace.test.tsx -t 'gateway 503'` — both new cases reproduced the missing **Disconnected** state.
- PASS — `npm --prefix web run test -- src/app/routes.test.tsx src/cloud/CloudApplicationWorkspace.test.tsx` — all 17 tests passed on Node 24.18.0 with two Vitest workers.
- FAIL to start — `npm --prefix web run typecheck` — npm hit `ENOSPC` after the focused tests. The earlier implementation typecheck passed. Run the exact final source through typecheck on the integrated checkout.
- NOT RUN — `npm --prefix web run test:e2e -- --workers=1 cloud-applications.spec.ts shell.spec.ts pairing.spec.ts` — the integrated checkout must embed the reviewed source before this would test the fix. The Step 4 browser suite passed and the new focused regressions exercise both review changes.

## Residual Risks and Optional Developer Checks

The final integrated checkout should run typecheck and packaged browser verification. No live acceptance run was required in this cycle.

## Disposition

- `fixes-applied`. The browser and test edits are to paths already listed in the handoff. Transfer the updated plans and this review artifact with the current source, then run a fresh independent review.
