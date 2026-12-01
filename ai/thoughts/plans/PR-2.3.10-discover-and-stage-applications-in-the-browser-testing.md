# Browser Application Discovery and Staging Testing Plan

## Change Summary

Verify the signed-in Full Cloud browser application workspace through its actual profile, navigation, scoped reads and explicit Stage/Validate submissions. Exercise connection recovery with publicly served routes and reuse the existing local Go service tests for independent authorization, publication, and report persistence.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Modules and identity | Cloud routes leak into standalone or credential providers cross profiles | Existing Console-only route and pairing regression plus Cloud router using the signed Cloud provider |
| Access and scope | Last discovery is mistaken for authorization or shared tab state can change scope | Direct management and docs requests, role transitions, two real tabs, and stale-response test |
| Documentation | Browser presents an old document or sends a token to an untrusted URL | Exact same-origin scope check, raw document fidelity, empty/unavailable cases and refusal to follow a cross-origin URL |
| Lifecycle | Pending target or staged revision is mislabeled as active, or unavailable engine looks disconnected | Contrasted serving, pending and staged-only fixtures, with a live public Go profile response |
| Writes and recovery | A lost response triggers a second POST, or validation feedback lands on a different revision | Interrupted upload under request capture, delayed response isolation and exact explicit validation payload |

## Existing Coverage and Environment Constraints

`platform/web/src/app/routes.test.tsx` exercises profile-route and module behavior with `memoryRouter`. The browser suite already has Testing Library, jsdom, timer mocking and cleanup. Reuse the actual Cloud session provider with the PR 2.3.3 fixture conventions. Confirm fixture builders and Cloud auth names against that commit before adding scaffolding. Existing Playwright configuration runs Chromium and `e2e/fixtures/consoleProcess.ts` supplies the local embedded bundle. Reuse it in the Cloud workflow spec by routing the profile and scoped API in the browser fixture. Use a same-origin synthetic issuer session and Cloud session verification response, through the existing auth and fetch paths.

The disposable PostgreSQL fixture requires explicit `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` with the expected test prefix, and an absolute `LOOMSPAN_TEST_PGPASSWORD_FILE`. Use the repository's isolated databases and lightweight engine/Console fixtures. A skipped PostgreSQL test does not supply service evidence. Browser verification uses the platform-pinned Go and Node/npm versions, materialized pinned Framework inputs, and installed local Chromium. No hosted Auth, live companion, public ingress or real execution cluster participates in the automated browser suite.

## Failing Test First

- Name: `opens Caller application documentation through the Cloud profile`
- Type: Browser component test with production route definitions and simulated same-origin requests.
- Location: `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`
- Arrange/Act/Assert: Create a signed Cloud fixture for a user whose discovery includes one owned application and one Caller application. Mount the Cloud picker route, select the Caller application, follow its docs link, and assert one signed scoped OpenAPI read and a visible document. Assert the same application remains selected and no Management or Invoke control appears.
- Expected pre-fix failure: The Cloud account composition lacks the application picker and scoped docs route. The test fails before any authorized documentation request is sent.

## Tests to Add or Update

### 1. `cloud and standalone enable their own navigation and routes`

- Type: Router/component regression.
- Location: `platform/web/src/app/routes.test.tsx` and `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- Proves: Both router factories use production profile descriptors. Standalone retains its diagnostic navigation and settings and misses all Cloud scoped URLs. Signed-out direct Cloud navigation presents sign-in at the existing URL, and successful verified sign-in restores its requested scope. Companion consent remains routable without mounting the workspace.
- Inputs and isolation: Existing standalone pairing wrappers and Cloud verified session doubles. Use permission-specific application discovery arrays and normal React interaction assertions.
- Edge cases: An empty discovery list offers the signed-in empty state. A Caller sees docs only. Owner and Manager see Management. No browser Invoke control is registered.

### 2. `uses fresh authority for documentation and management`

- Type: Browser component integration and signed service checks.
- Location: `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`. Reuse `application_memberships_integration_test.go`, `application_status_integration_test.go` and the committed PR 2.3.7 documentation fixture in `platform/internal/cloudbackend/`.
- Proves: Docs link follows the exact discovered authenticated URL and returns the same canonical OpenAPI contents as a direct scoped visit. Missing URL for a removed app still reaches the ordinary scoped operation and obtains its missing-app result. Direct Caller manager navigation performs Manager admission and shows the backend's forbidden state. A successful discovery must never authorize a subsequent POST.
- Inputs and isolation: Use an Owner, non-owner Manager, Caller and missing app. Start one view with a published catalog and a discovery membership. Change membership or role between requests, then trigger the next existing read/poll. Return an empty OpenAPI `paths` document for a connected staged-only app and retryable 503 after Console disconnect. Use the real backend Console fixture to substantiate cache/unavailability semantics.
- Edge cases: On downgrade, protect status and retained pack data after the scoped 403 while maintaining docs and discovery. On removal, discovery removes the choice and direct docs or status receives the same 404 as a missing app. Ensure only server-verified user bearer is sent, redirect handling is safe, and a foreign/mismatched docs URL is never followed. Use markup-looking descriptions to prove text rendering. Ensure stale requests from app A cannot change app B.

### 3. `renders serving state independently from operation targets and engine availability`

- Type: Browser component plus existing Go service regression.
- Location: `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` and `platform/internal/cloudbackend/application_status_integration_test.go`.
- Proves: With A serving and latest B pending the page shows **Serving** and **Target version** B, retains the correct latest request and earlier confirmation, and exposes no dedicated active-version field. Engine disconnect changes status to **Temporarily unavailable** while the browser profile still answers and the latest receipt remains readable.
- Inputs and isolation: Mock explicit wire values `servingStatus`, `latestOperation` and `lastConfirmation` using ordinary shapes. Service fixture confirms the real observation state. Include no current publication with a nonempty staged pack list, and then requests disabled.
- Edge cases: Null receipt/confirmation render without fabricated status. No **Disconnected** indication for application/docs/validation 503 or engine loss in an HTTP 200 status.

### 4. `stages raw ZIP bytes and validates the returned revision`

- Type: Browser component integration plus existing Go staging/validation fixtures.
- Location: `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`; reuse `platform/internal/cloudbackend/reviewed_packs_integration_test.go`, `pack_history_integration_test.go`, and `application_memberships_integration_test.go`.
- Proves: A Manager submits one exact original ZIP to the app's `/staging` endpoint with `application/zip`. The result shows its revision and validation details beside unchanged independently loaded serving status. Only explicit Validate submits `{"stagedRevisionId":"rA"}` to the same app even when a different revision has become current elsewhere. No Publish request occurs. The real fixture can check serving bytes and operation/engine Publish counts before and after.
- Inputs and isolation: Use local synthetic ZIP fixtures. Record bodies/headers, controlled completion and unavailable outcomes. Simulate Stage on a new app, preflight rejection, Stage after an existing publication, same revision feedback, missing retained validation revision, and delayed older responses after a browser app switch.
- Edge cases: A completed invalid response shows its new findings and timestamp. A later unavailable attempt shows the explanation beside the unchanged invalid report. A pending write blocks duplicate form activation and retained-read data from another revision cannot replace the write's identified response.

### 5. `keeps two tabs independent and reconnects through the public profile after an interrupted upload`

- Type: Local Playwright Chromium using the embedded bundle and lightweight same-origin application responses.
- Location: `platform/web/e2e/cloud-applications.spec.ts`, using `platform/web/e2e/fixtures/consoleProcess.ts` for local static serving.
- Proves: Two pages in one browser context, sharing their authenticated identity, select different namespaces, retain their route through scope changes in the other page, and remain unchanged when test harness issues a separate REST operation or changes server-side data. Direct documentation navigation works from a third page. Capture one upload and advance fixture saved state, then drop the browser's response. The original tab shows **Disconnected**, disables writes and holds its route. Recover only the normal public paths and verify a successful profile probe followed by discovery/status/pack GETs on the selected scope. Confirm the staged revision shown comes from the backend read and the upload count remains one. Require an explicit user action for any later write.
- Inputs and isolation: Use a deterministic fixture gateway or route interception on the local embedded shell. Give it only the documented public endpoints and record requests. Explicitly reject `/readyz` to mirror production ingress. Return a gateway outage or network abort during the original request and at least one public probe. Exercise recovery completion without depending on wall-clock network timeouts.
- Component coverage exercises a plain-text gateway 503 during an upload and during the public profile probe. The workspace waits through a subsequent JSON 503 from Go startup, then reloads the current view without resubmitting the upload.
- Edge cases: Ensure the second tab's route and view remain independent. Ensure no implicit Validate, Publish or Invoke POST. Exercise successful recovery after an accepted upload lost its reply, and verify the same read-based behavior when the lost request was never applied in the focused component test.

## Safe Verification Commands

Run from `platform/` using the pinned toolchain.

- Focused browser: `npm --prefix web run test -- src/app/routes.test.tsx src/cloud/CloudApplicationWorkspace.test.tsx`
- Related browser: `npm --prefix web run typecheck` and `npm --prefix web run test`
- Signed local service: `go test ./internal/cloudbackend -run '^(TestPostgresApplicationMembershipIntegration|TestPostgresApplicationMembershipLifecycleIntegration|TestPostgresApplicationMembershipAdmissionIntegration|TestApplicationLifecycleStatusIntegration|TestPostgresExplicitValidationIntegration|TestPostgresExplicitValidationOverlap|TestRetainedPackHistoryIntegration|TestCloudMCPInvocationDocumentationIntegration)$' -count=1 -v`. Set the disposable database environment and reconcile the documentation test name against PR 2.3.7 before running.
- Framework and profile verification: `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool build`, and `go run ./internal/buildtool build-cloud`
- Browser process and reconnect: `npm --prefix web run test:e2e -- cloud-applications.spec.ts shell.spec.ts pairing.spec.ts`. Run the full safe Playwright suite with `npm --prefix web run test:e2e` if the local browser prerequisites are present.

## Optional Developer Checks

None. The Phase 3 handoff governs manual and live companion acceptance outside this repository's test plan.

## Exit Criteria

- [x] The focused new browser test fails because the Cloud workspace is missing, then passes once it is registered.
- [x] Browser profile, tab scope, docs, denial, stage and validation, and distinct serving status pass through the planned fixtures.
- [x] The real-browser local reconnect test uses public routes only and verifies the original write is sent once.
- [x] Signed real PostgreSQL and matching Console/engine fixture checks prove existing permissions, history and validation behavior that the browser consumes.
- [x] Both profile builds and the broadest safe applicable browser and Go verification pass. The Full Cloud link retried after a local disk failure.
- [x] Every acceptance criterion links to executable evidence and tests use disposable local fixtures.

## Step 4 Results

Verification ran from `platform/` in the isolated catalog worktree with Node 24.18.0, npm 12.0.2, and the PR 2.3.7 Framework lock. The browser implementation changes only the web source and tests. The Framework reactor's generated target was parked within the worktree before running the verifier.

- The first run of `npm --prefix web run test -- src/cloud/CloudApplicationWorkspace.test.tsx -t 'opens Caller application documentation'` failed because the Cloud profile had no picker or scoped routes.
- `npm --prefix web run typecheck` and `npm --prefix web run test` passed. The complete browser suite passed all 640 tests in 52 files. The explicit `go run ./internal/buildtool verify` also passed the browser, manifest and Go checks. The subsequent view remount on membership changes passed the restored-Manager regression and all 15 focused tests. A second broad profile rebuild was stopped during coverage to free resources for integrated closeout.
- `npm --prefix web run test -- src/app/routes.test.tsx src/cloud/CloudApplicationWorkspace.test.tsx` passed all 15 tests. The workspace cases cover signed direct links, profile and permission gates, OpenAPI URL validation and byte display, distinct serving status, exact Stage and Validate requests, unavailable validation, scope changes, restored Manager access without previously selected Stage feedback, and read-only recovery. The lost-upload test delivers a successful profile response from before the failure. Only a newer probe can recover the connection.
- `go test -p=1 ./internal/cloudbackend -run '^(TestPostgresApplicationMembershipIntegration|TestPostgresApplicationMembershipLifecycleIntegration|TestPostgresApplicationMembershipAdmissionIntegration|TestApplicationLifecycleStatusIntegration|TestPostgresExplicitValidationIntegration|TestPostgresExplicitValidationOverlap|TestRetainedPackHistoryIntegration|TestCloudMCPInvocationDocumentationIntegration|TestInvocationDocumentationAvailabilityIntegration)$' -count=1 -v` passed with disposable PostgreSQL. All nine selected cases ran, including the actual signed HTTP REST and MCP catalog parity, cached catalog unavailability, current application access and ordinary staging/validation.
- `go run ./internal/buildtool framework-inputs verify` verified all 233 inputs. `go run ./internal/buildtool build` completed the standalone build. The final `go run ./internal/buildtool build-cloud` passed the browser, artifact manifest, and full Go verification phases before Windows ran out of disk space during the executable copy. After reclaiming task-generated files, both of the build tool's exact linker commands passed against those verified assets.
- `go build -trimpath -ldflags '-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/loomspan-cloud.exe ./cmd/loomspan-cloud` and `go build -trimpath -ldflags '-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/loomspan-console.exe ./cmd/loomspan-console` produced the final executable for each profile.
- `npm --prefix web run test:e2e -- --workers=1 cloud-applications.spec.ts shell.spec.ts pairing.spec.ts` passed all four cases with the final embedded assets. `npm --prefix web run test:e2e -- --workers=1` passed all 41 local Chromium cases. The Cloud fixture proved independent same-session tab selections, Caller direct access, the pending target label, unchanged serving state, a public profile probe after the lost upload, a recovered saved revision and exactly one ZIP write.
