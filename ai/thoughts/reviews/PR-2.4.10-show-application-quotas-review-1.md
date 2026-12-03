# PR 2.4.10 Code Review — Cycle 1

## Scope and Repository State

Reviewed the cumulative checkout against `92e4284`, including tracked changes and new quota source, fixtures, browser tests, and planning artifacts. Nothing was staged. The pre-existing untracked `platform/web/debug.log` was preserved unopened. The review used the ticket, research and both plans, the Phase 4 completion evidence, and the linked Full Cloud interface and Go quota contracts.

The production path is one Manager-authorized operation. It reads the admitted configuration snapshot, measures committed uploads using the existing filesystem scanner, loads the successful cleanup pair for the application creation, and checks current access and creation after the scan. REST and MCP return the same exact decimal fields and observation pairs. The browser uses signed REST, clears prior rows on refresh, and cancels obsolete requests when the selection, recovery, or authorized role changes.

## Findings

No actionable findings remain after the review fixes.

## Findings Resolved in This Context

### [P2] Keep the ordinary-Go quota concurrency regression check executable

- Location: `platform/internal/cloudbackend/saved_uploads_integration_test.go:422`
- Scenario. Run the ordinary Go module tests without a disposable PostgreSQL fixture configured. The initial implementation moved the existing standalone `TestSavedUploadConcurrentQuotaAdmission` into `startQuotaIntegration`. That helper reaches `postgresFixtureSettings`, which skips tests when `LOOMSPAN_TEST_PGPORT` is unset.
- Impact. The standard test gate silently loses its existing verification that concurrent Cloud saves can both pass the soft quota check, both retain their bytes, and cause a subsequent size increase to be rejected. Existing shared storage concurrency tests do not exercise Cloud quota admission.
- Evidence. At `92e4284`, the test constructed a local upload store and a backend loaded with quota settings. The initial diff required PostgreSQL before reaching that same admission barrier. The signed integrated overshoot test is valuable evidence when its fixture is enabled.
- Fix. Restore the standalone assertion and retain the signed REST/MCP scenario in `TestPostgresSavedUploadConcurrentQuotaAdmission`. Reuse the paused-writer fixture, cancel and join the workers on failure, and release both with a channel close so a timed-out writer cannot strand the releasing test. The signed fixture uses the Manager credential for upload mutations, matching the phase's Manager delete and reread evidence. The plans name both checks and the corresponding selectors.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| REST, MCP and browser agree on exact usage, current limits and distinct cleanup timestamps before a report, after a report, after reload and after restart. Manual replacements and deletions are immediately reflected. | `ApplicationQuotas`, quota REST and MCP registration, and `CloudApplicationQuotaRoute` share the scoped result. `Usage` reads committed originals on each available quota request. | `TestPostgresApplicationQuotas` verifies the full REST and structured MCP objects, explicit nulls, measured zero, counts above JavaScript's safe integer range, the maximum signed 64-bit limit and override inheritance. `TestPostgresApplicationQuotasChromium` drives real signed Chromium, REST, and MCP on the same restarting runtime and exercises Manager overwrite and delete. | Implemented |
| Concurrent overshoot remains visible, a lowered limit preserves existing files and refuses growth, and neutral/decreasing replacements and deletion proceed. An invalid override stops quota reads and saves for only the affected namespace until corrected. | The quota read reuses `QuotasFor`, which supplies the loaded skip decision. Existing save admission and cleanup continue to apply distinct quotas and exclude manual originals from retention. | Both concurrent admission tests, `TestSavedUploadQuotaReloadAndReplacement`, `TestCloudMCPSavedUploadQuota`, signed quota and Chromium workflows. The browser observes exact usage above the newly lowered limit. The deterministic overshoot case asserts the same unclamped usage through signed REST and MCP. | Implemented |
| Current Manager access on each read, no observation carried across recreation, and failures preserve the previous successful count and time. | Current Manager lookup before storage and again after scan, internal creation comparison, matching pair lookup, and the existing report lock and pass-success gate. | `TestApplicationQuotaReadScope`, `TestApplicationQuotaStorageUnavailable`, `TestPostgresRetentionPassReuse`, `TestPostgresRetentionPassPartialFailure`, signed downgrade and wrong-audience checks, and workspace cancellation and reconnect cases. | Implemented |
| Console-only controls stay local and the Cloud invocation document follows its existing Caller contract. | Registration lives in the Cloud router, Cloud MCP catalog and Cloud modules. The existing Caller invocation document remains unchanged. | Exact live MCP tool discovery, Cloud workspace route tests, and existing Cloud and Console-only Chromium regression scenarios. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- Each Full Cloud interface uses the same authorized operation and namespace-scoped behavior. The Console-only module stays on its local disk controls. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Quota visibility](../future/go-backend-roadmap.md#quota-visibility)
- The change keeps quota observations creation-scoped and in memory, with original successful times and independent loaded limits. The shared scanner preserves committed originals, and no prompt or trace payload is transformed for quota reporting. [Manual trace upload quota](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Platform agent notes](../../../platform/AGENTS.md)
- The development-stage change adds no compatibility shim, compatibility-version increment, migration, or durable quota observation store. [Platform agent notes](../../../platform/AGENTS.md)

## Open Questions and Assumptions

None. The phase defines the later owner-deletion/recreation handoff. This ticket's real retention flow uses the existing simulated deletion ordering to verify the new quota read's creation boundary. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)

## Verification Results

- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|CloudMCPApplicationToolSchemasIntegration|(?:Postgres)?SavedUpload.*Quota|CloudMCPSavedUpload|PostgresRetention(Pass|Usage))'` — executed signed REST and MCP against disposable local PostgreSQL and exercised concurrent overshoot, failed cleanup, and recreation.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestSavedUploadConcurrentQuotaAdmission$'` — the standalone test ran and passed with `LOOMSPAN_TEST_PGPORT` unset.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotasChromium$'` — with `LOOMSPAN_TEST_QUOTAS_CHROMIUM=1`, one real Chromium scenario ran against the signed Go fixture serving the current embedded assets. It compared REST and MCP at each applicable transition.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|(?:Postgres)?SavedUpload.*Quota|PostgresRetention(Pass|Usage))'` — executed the focused Cloud tests with PostgreSQL and both concurrency cases under the race detector.
- PASS — `go test -race -p 1 -count=1 ./internal/savedupload` — ran shared saved-upload package coverage under the race detector.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web test -- --run src/cloud/CloudApplicationWorkspace.test.tsx` — typecheck and 21 workspace cases passed.
- PASS — `npm --prefix web run test:e2e -- --workers=1 cloud-saved-uploads.spec.ts local-saved-uploads.spec.ts cloud-live-diagnostics.spec.ts` — 18 related Chromium scenarios passed.
- PASS — `git diff --check 92e4284`, `git -c core.safecrlf=false diff --no-index --check -- NUL <path>` for each ticket-related untracked file, and `gofmt -l` over all changed and new Go files — no whitespace or Go formatting issues. Git emitted its line-ending conversion notice for the ticket.
- FAIL, resolved by host reruns — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota|CloudMCPApplicationToolSchemasIntegration|SavedUpload.*Quota|CloudMCPSavedUpload|PostgresRetention(Pass|Usage))'`, `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuotaRead|ApplicationQuotaStorage|SavedUpload.*Quota|PostgresRetention(Pass|Usage))'`, and the dedicated signed Chromium Go command initially could not reach the PostgreSQL fixture in the Windows sandbox. The same environment also returned a local storage error for the fixture-free standalone test. The listed host reruns covered the affected tests and passed.
- NOT RUN — `go test -p 1 -count=1 ./...`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool verify` — Step 4 ran these gates before review. An independent targeted rerun covered the repaired test harness and all quota entry points in this context. Module-wide execution and the full build gate were outside this context's focused reruns.

## Residual Risks and Optional Developer Checks

PR 2.4.13 owns the sequence with actual owner deletion and recreation, and PR 2.4.15 owns the phase integration and deployed-volume observations. This review exercised the specified local simulation and ran no deployment or hosted checks. No optional developer check is needed for this ticket.

## Disposition

`fixes-applied`. A fresh Step 5 context is required.
