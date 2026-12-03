# PR 2.4.10 Code Review — Cycle 2

## Scope and Repository State

Independent Full 5-Step Pipeline review of the worktree against `92e4284`. The index was empty. The change comprises the shared quota read, REST/MCP registration, Cloud-only screen and navigation, signed and deterministic tests, and the ticket, research and plans. The unrelated `platform/web/debug.log` was preserved without reading it. No prior review document was read.

Traced the read from each interface through admission, the immutable reload snapshot, committed-file enumeration, the retention observation pair and the second permission check. Compared write admission and cleanup behavior against the baseline. Reviewed unavailable and cancellation paths, error disclosure, creation reuse, and fixture startup, restart and teardown. The filesystem scan reuses the save-time scanner and runs without holding an application row lock or changing save admission.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context wrote only this review.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| REST, MCP and browser agree before and after the first report, a limit reload and Go restart. Replacements and deletes appear in the next read. | `application_quotas.go:40` supplies all three surfaces. `CloudApplicationQuotaRoute.tsx:21` reads on entry and refresh. Startup initializes a new observation store, and reload preserves it while publishing a new settings snapshot. | `TestPostgresApplicationQuotas` and `TestPostgresApplicationQuotasChromium` exercised signed REST, a local HTTP MCP client and Chromium against Go. They checked explicit nulls, measured zero, distinct source timestamps, an exact count above JavaScript's safe integer range, zero and maximum limits, inheritance, restart and post-restart reports. Chromium checked valid overwrite and delete. | Implemented |
| Concurrent overshoot is visible. A lower limit preserves originals, denies growth and permits neutral or smaller replacements and delete. | `application_quotas.go:49` reuses `SavedUploads.Usage` on every available read. The existing check in `saved_uploads.go:96` uses the current limit, a replacement delta and committed usage. | `TestPostgresSavedUploadConcurrentQuotaAdmission` observed zero committed bytes with two saves paused after admission, then observed exact usage above the limit. It verified downloadable originals through an actual cleanup pass, structured growth rejection and exact rereads after neutral overwrite, decreasing overwrite and delete. `TestSavedUploadQuotaReloadAndReplacement` covered post-reload save enforcement. | Implemented |
| A bad override makes the whole namespace unavailable for quota reads and saves, including overwrites. Correction restores normal reads and processing. | `application_quotas.go:45` resolves the same namespace-wide result as saves via `QuotasFor`. REST and MCP share the unavailable problem. The existing private retention snapshot excludes skipped apps. | Signed Go tests checked the REST 503, the same MCP code and message, rejected saves with preserved originals, continued service for a valid neighbor and recovery. Signed Chromium showed the alert and recovered through Retry. A separate injected storage failure verified the public response and operator diagnostic. | Implemented |
| Recheck Manager access, isolate recreated applications and preserve the last successful count and time when cleanup fails. | `application_quotas.go:41` authorizes before accessing quotas, and the final lookup checks Manager access and the same history ID before releasing any result. `retention_usage.go:42` keys the read by creation. The private handler validates the active creation before recording. | Signed REST and MCP reused their credentials after downgrading or removing membership. `TestApplicationQuotaReadScope` rejected a read spanning recreation. `TestPostgresRetentionPassReuse` rejected the stale report and showed the replacement using its inherited namespace override with fresh observations. `TestPostgresRetentionPassPartialFailure` checked last successful counts and both timestamps, plus the case where Go accepted a report but the acknowledgment was lost. | Implemented |
| The browser scopes the route and pending reads, hides stale rows on refresh or error, and keeps Console-only disk controls local. | `modules.tsx:151` mounts the route only in Full Cloud. `CloudApplicationWorkspace.tsx:111` exposes the Manager/Owner link. The route uses the shared abortable resource and hides data until the current refresh completes. | The workspace suite covered Owner and Manager entry, Caller and undiscovered direct links, exact rendering, retry, delayed responses after scope and access changes, and disconnect recovery. Related Chromium covered Cloud and Console-only saved uploads and Cloud diagnostics. | Implemented |

## Active Project Guardrails

- The [design lens](../design-lens.md) records no active project-specific guardrails.
- REST and HTTP MCP share the Manager-authorized Go operation, and the browser uses the scoped REST route. Quota visibility applies to Full Cloud, while Console-only retains its local controls. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Quota visibility](../future/go-backend-roadmap.md#quota-visibility)
- Byte strings preserve exact values throughout the JSON and browser paths. The result exposes current quota values and observations, with storage scan details logged to operators. No prompt or recorded trace content is changed. [Platform instructions](../../../platform/AGENTS.md)
- The route and tool use current authorization and native wire types without a compatibility version change or shim. Users continue to use the scoped invocation document for Caller invocation. [Invocation documentation](../future/go-backend-roadmap.md#invocation-documentation)

## Open Questions and Assumptions

None. The read uses the immutable configuration snapshot admitted for the request. A later request uses newly published settings. A count reflects the live committed files observed by the scanner or the latest completed retention observation, according to the row. [Configuration](../future/go-backend-roadmap.md#go-backend-configuration) · [Manual quota](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Quota visibility](../future/go-backend-roadmap.md#quota-visibility)

## Verification Results

Commands ran from `platform/` unless noted. Signed database checks used the existing disposable loopback PostgreSQL fixture. The web checks used the pinned tools and the signed browser check used the current embedded production assets.

- FAIL — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|CloudMCPApplicationToolSchemasIntegration|(?:Postgres)?SavedUpload.*Quota|CloudMCPSavedUpload|PostgresRetention(Pass|Usage))'` — The sandboxed run could not reach PostgreSQL and failed a Windows saved-upload storage operation. The complete host rerun passed.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|CloudMCPApplicationToolSchemasIntegration|(?:Postgres)?SavedUpload.*Quota|CloudMCPSavedUpload|PostgresRetention(Pass|Usage))'` — Host execution ran the signed quota lifecycle, scope and storage failures, MCP schema and saved uploads, retention pass/reuse/partial failure, and concurrent save fixtures.
- PASS — `go test -p 1 -count=1 ./internal/cloudbackend ./internal/cloudconfig ./internal/savedupload ./internal/mcpadapter` — All four related Go packages passed in host execution with the fixture enabled.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestSavedUploadConcurrentQuotaAdmission$'` — Standalone concurrent-save test passed in host execution with the PostgreSQL gate unset.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web test -- --run src/cloud/CloudApplicationWorkspace.test.tsx` — Typecheck and 21 tests passed.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotasChromium$'` — Host run with `LOOMSPAN_TEST_QUOTAS_CHROMIUM=1` passed one signed Chromium scenario with REST/MCP parity checks at the controlled checkpoints on the same runtime.
- PASS — `npm --prefix web run test:e2e -- --workers=1 cloud-saved-uploads.spec.ts local-saved-uploads.spec.ts cloud-live-diagnostics.spec.ts` — 18 Chromium scenarios passed in host execution.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|(?:Postgres)?SavedUpload.*Quota|PostgresRetention(Pass|Usage))'` and `go test -race -p 1 -count=1 ./internal/savedupload` — Both host race checks passed with CGO enabled and the PostgreSQL fixture active for Cloud.
- PASS — `git diff --check 92e4284` from the workspace root. `gofmt -l` on the 12 changed Go files returned no paths. A PowerShell trailing-whitespace check also passed on all seven untracked implementation and test files.
- NOT RUN — `go test -p 1 -count=1 ./...`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool verify` — The final review used the independent signed, related and race suites above. Step 4 ran the broad and canonical gates, and the changes under review require no Framework input or build configuration change.

## Residual Risks and Optional Developer Checks

The reuse fixture verifies namespace recreation with controlled database and filesystem ordering. PR 2.4.13 owns the real owner-initiated deletion, cleanup and retention overlap, PR 2.4.14 owns the Manager quota versus Owner Delete integration, and PR 2.4.15 owns remaining phase-close installation and live-companion checks. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)

## Disposition

- `clean`
