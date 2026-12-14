# Publish and restart applications Testing Plan

## Change Summary

Prove browser enforcement of reviewed publication, explicit stale confirmation and confirmed-only restart. Use the developer-approved temporary cluster-local Responses stub for installed verification only.

## Impacted Areas and Risks
| Category | Risk | Planned evidence |
| --- | --- | --- |
| Authorization | Stale controls after access loss | Direct route and downgrade tests |
| Revision | Refresh or consent publishes a different ZIP | Assert exact selections across client races |
| Operation | Duplicate write, lost receipt or false success | Count requests, model JSON and gateway failures |
| State | Failed target appears confirmed | Separate status, packs and response fixtures |
| Installed workflow | Test-only executor or wrong trace | Verify the deployed image, real MCP result and session |

## Existing Coverage and Environment Constraints

`platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` uses Vitest, Testing Library, mount, appPath, currentStatus, report, staged, injected fetch and deferred responses. Preserve direct-route, unavailable validation, lost upload and deletion/recreation coverage. `platform/web/e2e/cloud-applications.spec.ts` exercises tab isolation and upload recovery using Chromium and a built Console. Backend reviewed_packs, restart and publication_recovery integration suites need disposable database infrastructure. Never point them at installed PostgreSQL. Use Ubuntu, Node 24.18.0 and npm 12.0.2 with isolated matching Linux dependencies. The shared build needs pinned Framework inputs, JDK 21, Maven, Go, network and Linux build tools.

## Failing Test First
- Name: publishes the reviewed first pack and enables restart after confirmation
- Type: Vitest workspace interaction
- Location: `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`
- Arrange/Act/Assert: mount Owner before publication, upload ZIP A, await validation, assert Restart unavailable and click Publish. Verify one POST selecting A only. Respond with a receipt, refresh to confirmed V1, then expect Restart enabled.
- Expected pre-fix failure: Management exposes no Publish button after staging.

## Tests to Add or Update

### 1. First publication and authorized operation controls
- Type and location: Vitest, `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- Use the red case for Owner and Manager. Hold the write, attempt repeated clicks and check one request with JSON content type. Hold fresh status, verify stale state cannot enable Restart. Deny direct Caller access and simulate 403/404 after admission checks, deleting state, unsuccessful reads and role change. Assert no unauthorized POST and no leaked review.

### 2. Missing variables and failed candidate
- Type and location: Vitest, `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- Return missing app.region for A. Navigate via Variables, save a sample and return after B was staged. Verify no mutation from saving besides the variable edit, dated feedback remains distinct, revalidation and retry select A. Exercise an unavailable report and a removed reviewed ZIP. Return a failed receipt targeting V2 while V1 stays confirmed and serving. Check diagnostic, next action and matching namespace. Use mocked responses only.

### 3. Conflicting revisions need fresh consent
- Type and location: Vitest, `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- Update the existing competing-stage case to show both IDs. Simulate initially current A, server stale_selection against B, cancel with click and Escape without another POST. Confirm A/B, respond with stale A/C, require another explicit action for A/C. Verify current C remains staged and can be reviewed deliberately. Include refresh while dialog open, already_published without receipt, no staged pack and uncoded 409 re-upload guidance.

### 4. Restart and interruption
- Type and location: Vitest, `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- Mock newer staged B, confirmed V1, failed V2. Assert bodyless Restart once targeting the confirmed publication via server response. Exercise pending status, publication_in_progress, not_yet_published, failure and success independently of serving. For both actions distinguish JSON 502 outcome_unknown with ID from transport loss, broken body, malformed success and generic 502/503. Recover via profile probe and refreshed GETs. Assert unknown persists despite unrelated success and one POST total per explicit attempt. Resolve an old response after switching apps or deleting and verify no stale result appears.

### 5. Installed #5 and #6 acceptance
- Type and location: authorized local K3s scenario recorded in `ai/thoughts/tickets/06-2026-12-13-publish-and-restart-applications.md`.
- Follow Phase 3 with compatible reconcile only. Verify namespace assigned to issue-6-roundtrip, no other application changes and only non-secret sample values. Exercise add, multiline replace, cancel and confirm removal of a disposable name and verify configured names via MCP. Stage a namespace-correct ZIP, fill missing configuration via Variables, rerun validation and publish in Management. Check the receipt and status separately. Stage a distinct candidate, check prior publication after rejection, save edits and restart the same confirmed version. Verify saved settings take effect and staged work remains.
- Use a model skill with explicit cluster-local base-url, dummy key and a connection header supplied by a variable such as app.region. Have the stub map west and east to distinct fixed outputs without echoing saved values. Check the first output via MCP. Save east after west, verify the old generation still returns the first output before restart, then verify the second output on the same version after restart. Use distinct explicit invocations and never replay a lost request.
- Record expected and actual result, namespace, version, session ID and matching Run History and retained trace details. Allow indexing time using reads only. Routing history alone is insufficient. Do not use production credentials, external providers, test-only engine profiles or fixture database setup.
- Remove only this run's temporary stub resources on completion or failure. Confirm their absence, retain the application and evidence and document that another invocation requires recreating the stub.

## Safe Verification Commands
- Focused from Linux `platform/web`: `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx`.
- Related suite: `npm test -- src/cloud` and `npm run typecheck`.
- Full safe suite: `npm test`, `npm run build:web`, then from checkout root `bash platform/scripts/build-cloud.sh` per the Linux guide. With matching freshly built Console and Chromium, `npm run test:e2e -- cloud-applications.spec.ts` from platform/web checks existing reconnect behavior.
- Run the installed scenario separately from these commands. Record any blocked gate. Do not initialize the cluster or run phase1-acceptance against it.

## Optional Developer Checks
- None.

## Exit Criteria
- [x] Red case fails for missing publication controls before implementation.
- [x] Updated tests, typecheck, production build and broad safe suite pass.
- [x] AC1–4 map to interaction tests and AC5 to the installed run with result and retained evidence.
- [x] Routine automated tests isolate writes, authentication and connectivity.
- [x] Access loss, revision races, unavailable validation and uncertain outcomes are exercised.
- [x] Installed checks preserve existing data, credentials and volumes. Confirm temporary resource removal. Document any gap explicitly and distinguish optional observations from required evidence.

## Implementation verification

From an isolated Linux copy of shared main, `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` initially failed for Owner and Manager on the missing Publish button (38 passed). The same command now passes all 53 tests. `npm test -- src/cloud` passed 75 tests and `npm test` passed 715. After including the tracked target fixtures and pinned Framework corpus and correcting a test callback type, `npm run typecheck` passed. `npm run build:web` and `npm run test:e2e -- cloud-applications.spec.ts` passed. The Chromium check used the Console binary linked with the repository's two release versions after a plain Go build failed to start. Chromium libraries were extracted into the temporary Linux directory without changing system packages.
