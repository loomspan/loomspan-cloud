# Application Quota Visibility Testing Plan

## Change Summary

Full Cloud adds the same Manager-authorized quota read through signed REST, the local HTTP MCP client and the selected application's Quota page. Prove live manual bytes, the three effective limits and the two independently timed reports through normal entry points. Use committed originals, the real configuration reload and disposable application creations.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Representation | Rounding, converting nulls to zero, losing distinct times, or clamping usage at a limit | Inspect raw REST and structured MCP data with string/null assertions. Check the same values and times in Chromium, including a count and limit greater than JavaScript's safe integer range. |
| Storage and reload | Quota screen uses cached usage or mixed limits, treats a failed scan as empty, or falls back when an override is malformed | Commit, replace and delete actual uploads and read again immediately. Use YAML reload, unreadable owned storage, one bad namespace and a valid neighbor, and verify correction. |
| Cleanup and identity | Partial work changes displayed measurements or an old creation fills the replacement's screen | Exercise the real report path, existing deterministic retention pass failure/reuse gates, and a controlled read crossing namespace replacement. Assert both counts and times. |
| Scope and authorization | Stale membership or an out-of-order browser response exposes previous rows | Reuse the same bearer or MCP session after a role change. Switch app while a browser read is pending and check presentation on downgrade, recovery and signed direct navigation. |
| Profile | New navigation appears in Console-only | Check existing Console-only route definitions and the Console-only upload browser regression. |

## Existing Coverage and Environment Constraints

- Reuse `newRESTIssuer`, `serveFixtureWithConfigPath`, `membershipCall`, `cloudMCPSession`, `mcpDecode`, `newRetentionIntegration`, `retentionRecordingPeer` and `savedUploadFixtureBytes`. `retention_pass_integration_test.go` already seeds real retention reports, gates deterministic failures and file-reuse ordering, and starts a new runtime after a real reload.
- `CloudApplicationWorkspace.test.tsx` provides real navigation and component-level request fixtures. `retained_runs_browser_integration_test.go` and `cloud-retained-runs.spec.ts` show the real Go asset host, signed browser sessions and protected temp descriptor. Adapt the fixture strategy to this ticket using Go, SQLite, local Postgres and the retention API. A Java engine is unnecessary for quota observation. Reuse existing save and retained-run browser regressions independently.
- PostgreSQL is the existing disposable loopback cluster. Use the fixture role with isolated `loomspan_test_*` databases. Pass `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` through the environment. Avoid credential output. Require actual execution of new database and Chromium legs in the explicit local run.
- The repository pins Go 1.26.5, Node 24.18.0 and npm 12.0.2, with existing cached locked packages and Playwright Chromium 1.62.0. The race check needs CGO and local GCC. The browser run uses current built web assets, as verified by the canonical gate.

## Failing Test First

- **Name** `TestPostgresApplicationQuotas`, default-row subtest before adding the route.
- **Type and location** Signed REST integration in `platform/internal/cloudbackend/application_quotas_integration_test.go`.
- **Arrange / act / assert** Start the signed disposable Go fixture, create a fresh app, grant Manager and GET its literal `/api/cloud/v1/applications/{applicationId}/quotas` path. Assert the 200 while using strings or an independent test decoder so the test builds before production symbols exist. Then assert no-store JSON, committed usage `"0"`, three `"100000000"` limits and explicit null counts/times on both cleanup rows.
- **Expected pre-fix failure** The signed GET receives an ordinary 404 because the route is missing. Capture the actual result before production changes.

## Tests to Add or Update

### 1. `TestPostgresApplicationQuotas` and `TestCloudMCPApplicationToolSchemasIntegration`

- **Type and location** Signed REST and loopback MCP integration in `platform/internal/cloudbackend/application_quotas_integration_test.go`, with the existing discovery schema test in `mcp_application_tools_test.go`.
- **Lifecycle** Compare exact structured rows on signed REST and the live MCP client's tool call, starting empty. Save a valid original through the normal confirmed save path and read its exact raw byte length. Deliver distinct measurements through the signed private retention client, with one measured zero and one measurement above `2^53` (for example `9007199254740993`), using the report's own distinct fixed RFC 3339 timestamps including fractions. Compare each public response with the fixture expectation and with its counterpart. Deliver an older report and verify both pairs are preserved.
- **Reload and restart** Atomically replace fixture YAML and let the existing reload loop consume it, waiting for `reloadChanged`. Change all three defaults independently, put a zero override and a near-limit precision sentinel such as `9223372036854775807` on different rows and verify each. Remove an override and show current default inheritance. Load a malformed override for one row, preferably pack history, verify all quota rows and both save/overwrite variants are unavailable with no bytes changed, and read a separate namespace successfully. Check loaded skip state through the existing worker snapshot and other retention fixtures. Correct the override and verify live files and successful observations are visible again. On actual new Go runtime with the same database, working config contents and storage roots, require preserved effective limits and committed manual bytes but two null observation pairs. Accept a new report after restart and show its own counts and times.
- **Authorization** Verify owner inheritance and Manager access. Use the same bearer and MCP session after changing Manager to Caller and then removing membership, verifying forbidden then ordinary missing/non-disclosing results. Repeat missing and inaccessible cases at the same boundary and test access failure through the focused handler test. Test invalid credentials and a credential with the wrong transport audience. Check skipped storage does not influence a forbidden or undisclosed reply. Check startup returns the established JSON 503, then 200 on the ready fixture.
- **MCP contract** Extend the exact tool schema list and independently assert a single required `applicationId` string, no extra properties and read-only annotation. Verify unavailable is a tool error with the same code and actionable message as REST, without treating an HTTP transport failure as quota unavailability. Verify no privileged internal fields on success.

### 2. `TestApplicationQuotaReadScope` and `TestApplicationQuotaStorageUnavailable`

- **Type and location** Deterministic handler or shared-operation tests in `platform/internal/cloudbackend/application_quotas_test.go`.
- **Creation and authorization** Use the existing application store fake pattern with a staged return for `findAccessible`. Supply the old creation on the first authorization and a different history ID for the same namespace on the final verification, with distinguishable filesystem bytes and an old reported pair. Verify no quota result escapes. Verify the next separately authorized call returns the replacement's current manual bytes and initially null cleanup fields. Simulate an access lookup failure and assert the existing unavailability path. This controlled scenario uses the real manual scanner and does not require a new production hook.
- **Storage failure** Use a regular file where a namespace's upload directory should be in a test-owned temp root. Assert the read fails entirely with REST 503 and the equivalent MCP problem. Require detailed server-side logging of the scan failure and no file paths or errors in the public response. Clear the fault and verify the next read shows actual committed evidence (or legitimate zero). The missing-directory case must independently show zero.

### 3. Retention pass and manual save regressions

- **Locations** `platform/internal/cloudbackend/retention_pass_integration_test.go` (`TestPostgresRetentionPassReuse` and `TestPostgresRetentionPassPartialFailure`) and `platform/internal/cloudbackend/saved_uploads_integration_test.go` (`TestSavedUploadConcurrentQuotaAdmission`, `TestPostgresSavedUploadConcurrentQuotaAdmission` and existing replacement helpers).
- **Real pass behavior** Reuse the real pass and hooks. Seed distinguishable last successful observations, force a cleanup failure after at least one other step changes, and require both prior counts and timestamps from the public quota operation. Resume and assert the successful replacement pair. In the simulated deletion/recreation case, complete the existing test-induced database and filesystem ordering, verify the old report receives 409, and read the replacement itself through the authorized quota endpoint with the override and initially empty observations. Verify its own report populates both rows and late reports cannot displace it. This uses the prior ticket's isolated simulation. PR 2.4.13 owns the actual owner-delete sequence.
- **Concurrent saves** Share the deterministic barrier between the existing standalone test and the signed PostgreSQL test. Pause two saves after both quota checks and before committed rename. Check the quota read excludes staged bytes while they wait and shows their exact summed usage above the current limit once released. Assert both stored byte streams still download. Attempt a real growing save or overwrite through the fixture and require its existing structured quota error. Reload to a lower limit, run an eligible cleanup pass and show original uploads are still listed, byte-for-byte downloadable, and included in usage. Exercise a neutral and a smaller valid replacement, then deletion, reading exact counts immediately after each step. Use the existing MCP save parity checks to preserve wire behavior of the rejection.

### 4. Quota navigation, refresh and access in `CloudApplicationWorkspace.test.tsx`

- **Type and location** Vitest and Testing Library in `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- **Coverage** Assert Owner and Manager get the Quota link and route, Caller or unknown scope gets the standard direct-link error without an API request, and the Console-only module list remains scoped to its own controls. On authorized entry, scope every request to the selected app. Check the initial awaiting rows, zero observation, high exact string, and timestamp `dateTime` values. On explicit refresh, hold the request and assert the old rows are hidden until the new response arrives. Return JSON 503, confirm quota alert and no disconnected banner or prior values, then use Retry to show current data. Exercise existing workspace reconnect and role changes to verify a new load.
- **Delayed responses** Hold a first application's request and navigate to another app or downgrade the old role. Confirm cancellation, realistic late completion without old rows being restored, and current rendering for the authorized app. Use controlled promise gates or existing fake timers for discovery, without relying on elapsed browser sleeps.

### 5. `TestPostgresApplicationQuotasChromium` / signed real Go quota workflow

- **Type and locations** Go-driven Chromium integration in `platform/internal/cloudbackend/application_quotas_browser_integration_test.go` and `platform/web/e2e/cloud-application-quotas.spec.ts`.
- **Fixture** Model the retained-runs signed workflow with a Go production asset handler and local fake issuer. Reuse the signed/database/config fixture helpers. Use a stable loopback browser origin during Go restart, for example a test-only loopback reverse proxy targeting the active runtime. Set `StartupDependencies.PublicOrigin` to that origin before starting Go so discovery URLs and the MCP resource audience agree. Restart Go via cancellation and fresh startup against the same DB, config and roots. Preserve real public requests through the Go router. Use a test-only loopback controller to run fixture transitions and signal their completion. Compare REST and MCP result objects for those checkpoints on the same runtime the browser reads. Seed the browser session using the protected temporary descriptor convention, with signed Manager and Caller tokens, no trace capture and no token output. Keep any skip tied to an explicit fixture flag for routine test runs, and make absence of required assets or a browser fatal when enabled.
- **Workflow** Open Quota through Manager navigation before any report and assert all limits and both awaiting messages. Save an original and submit a successful report, use **Refresh quotas**, and assert known manual bytes, both separate dates and one exact large byte value. Reload YAML and select a limit below committed manual usage, click refresh and assert the new exact limits, high-precision preservation and above-limit current usage. Use the real 503 from an invalid entry, confirm rows clear while the other application still works, then correct the entry and use Retry. Include overwrite/delete and observable rereads, browser page reload following actual process restart with unchanged config/disk and empty observations, and a subsequent successful report. Check that role downgrade stops access on the same session and the direct Caller URL exposes no quota rows. Use existing Go pass tests for the underlying concurrency/cleanup and simulated namespace reuse rather than recreating them in browser orchestration.

## Safe Verification Commands

Run from `platform/` unless specified, with the disposable fixture vars established above. Keep fixture durations bounded and report test names as executed from verbose runs. Preserve the existing unrelated `platform/web/debug.log` unopened.

- **Red** `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotas$/^defaults$'`
- **Focused Go** `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|CloudMCPApplicationToolSchemasIntegration|(?:Postgres)?SavedUpload.*Quota|CloudMCPSavedUpload|PostgresRetention(Pass|Usage))'`. Also run `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestSavedUploadConcurrentQuotaAdmission$'` with `LOOMSPAN_TEST_PGPORT` unset to exercise the standalone concurrency check.
- **Related Go** `go test -p 1 -count=1 -v ./internal/cloudbackend ./internal/cloudconfig ./internal/savedupload ./internal/mcpadapter`
- **Focused frontend** `npm --prefix web run typecheck` and `npm --prefix web test -- --run src/cloud/CloudApplicationWorkspace.test.tsx`
- **Related Chromium** `npm --prefix web run test:e2e -- --workers=1 cloud-saved-uploads.spec.ts local-saved-uploads.spec.ts cloud-live-diagnostics.spec.ts`
- **Signed Chromium** Build current embedded assets with the canonical gate below. Set `$env:LOOMSPAN_TEST_QUOTAS_CHROMIUM = '1'` for `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotasChromium$'`. The test drives `node web/node_modules/@playwright/test/cli.js test --config web/playwright.config.ts --workers=1 --trace off cloud-application-quotas.spec.ts` using the temp descriptor. Clear the Go gate after the dedicated run. Ensure both Go and Playwright show actual execution.
- **Race** Set `$env:PATH = 'C:\msys64\mingw64\bin;' + $env:PATH` and `$env:CGO_ENABLED = '1'`. Run `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|(?:Postgres)?SavedUpload.*Quota|PostgresRetention(Pass|Usage))'` with the PostgreSQL fixture and `go test -race -p 1 -count=1 ./internal/savedupload` for shared local and Cloud storage. If loopback/DACL/rename or Chromium fails due to the established Windows sandbox restriction, repeat the affected commands in narrowly scoped host execution with the same local fixture and temp paths.
- **Full safe module and canonical gate** `go test -p 1 -count=1 ./...`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool verify` with the pinned tools and locked local npm cache. For the canonical gate use local offline cache/serial Go execution as in the previous verified ticket. The buildtool checks the Framework lock, typechecks and tests frontend, builds embedded assets and tests Go. Leave unrelated live/Java gates at their established defaults.
- **Source checks** From the workspace root, run `git diff --check 92e4284` and `gofmt -l` on the changed Go paths. Inspect added files as well as tracked hunks. Expect no formatting output.

### Strict Framework input handling

Inspect the previously existing ignored root `.framework-inputs/target` only for safe path handling if it is present. Verify `git check-ignore -- .framework-inputs/target` identifies that exact path. Resolve the workspace root, the parent and the exact child, verify both directories are physical directories without reparse points and within the current workspace, and verify a unique absent sibling hold path inside the workspace root and outside `.framework-inputs`. Use one PowerShell session with absolute literal paths. Move only the verified child to that hold inside a `try`, verify source absence and hold presence, then run the full safe module, strict Framework and canonical gates. Restore the original in `finally` and verify source presence and hold absence. Preserve both directories and report the blocker if a replacement unexpectedly appears. With no old target, run the gates directly. [Previous verified procedure](PR-2.4.9-run-retention-passes-testing.md#strict-framework-input-handling)

## Implementation evidence

- The pre-fix signed REST run `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotas$/^defaults$'` reached the disposable PostgreSQL fixture and failed with `GET quotas status = 404, want 200`. The completed route passed the same defaults assertions under the focused suite.
- The reload fixture changes the permission-check interval on every controlled YAML transition so `reloadChanged` signals publication. The signed browser reruns the same quota assertions through the restarted Go server at a stable loopback origin, using the original YAML, database and storage roots.
- The creation scope test verifies that a scan failure cannot replace the ordinary missing-application response when the namespace changes creation between authorization checks. The concurrent save scenario verifies that real retention removes both eligible evidence files while the committed originals and their quota usage remain available.
- The focused browser suite passed 21 workspace cases and the related Chromium run passed 18 Cloud and Console-only scenarios. The dedicated signed Chromium invocation ran one Playwright scenario against the embedded assets and the disposable Go, PostgreSQL and SQLite fixture, with REST and MCP checked at each controlled transition.
- The related Go packages passed with the disposable PostgreSQL fixture, and the focused Cloud race checks passed. The planned race filter matched no test names in the saved-upload package, so the separate `go test -race -p 1 -count=1 -v ./internal/savedupload` run covered that package, including its concurrent saves and overwrites.
- The strict Framework gate verified all 233 locked files. The canonical offline build passed with the pinned toolchains, 683 frontend tests, the production asset build and Go tests. The dedicated signed Chromium test passed again using those assets, and a fresh full Go module run passed. The verification session restored the original ignored Framework target and verified the hold path was absent.

## Optional Developer Checks

No manual or hosted check is required for this ticket. PR 2.4.15 owns the existing installation handoff for mounted volume behavior and deployment observations. PR 2.4.13 owns the required real owner-delete overlap in the local sequence, with PR 2.4.15 verifying that phase integration.

## Exit Criteria

- [x] The signed REST test fails at the missing route before implementation and passes with the complete result.
- [x] Signed REST, live local MCP and real Chromium agree on current limits, live manual counts, original observations and absent reports before first measurement and after restart.
- [x] Actual config reload, valid inheritance and precision edges, bad override and storage failure, revocation, late reports, failed cleanup, replacement creation and concurrent overshoot have direct executable evidence with the required fixtures activated.
- [x] Browser reads are correctly reissued, stale and denied rows are removed, and Console-only upload workflows still pass.
- [x] Focused, related, race, full safe, strict Framework and canonical checks pass. Report any genuine gated condition and its named handoff with the actual evidence under the pipeline's approved rules.
- [x] Temporary state is confined to the intended fixture, any prior Framework hold is restored, and the unrelated developer file is preserved. No live or deployment operation is part of routine verification.

## Step Report: 2_create_plan + 3_testing_plan

STATUS: complete
ARTIFACTS:

  - ai/thoughts/plans/PR-2.4.10-show-application-quotas.md
  - ai/thoughts/plans/PR-2.4.10-show-application-quotas-testing.md

SUMMARY: Planned the shared Manager read and verification across REST, MCP and Chromium.
DECISIONS:

  - Use exact decimal strings for byte values and explicit nulls for cleanup observations before first successful measurement. Provide an explicit browser refresh and recheck the creation before returning quota data.

DEVELOPER QUESTION: none
EVIDENCE: none
RECOMMENDATION: none
NEXT: Run Step 4 with the ticket, research and both plans.
