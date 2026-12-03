# Application Quota Visibility Implementation Plan

## Overview

- Ticket [PR 2.4.10](../tickets/PR-2.4.10-show-application-quotas.md)
- Research [Application quota visibility](../research/PR-2.4.10-show-application-quotas.md)
- Outcome. A Manager can read three exact byte counts and current effective limits for the selected Full Cloud application through REST, MCP and the browser, with the two cleanup observations dated individually.

## Current State

- `cloudconfig.Reloadable.QuotasFor` resolves all three limits and namespace skip state together. The initial defaults are independent and each is 100,000,000 bytes. Startup publishes a validated runtime snapshot and the reload loop replaces that snapshot without replacing the retention usage store.
- `savedupload.Store.Usage` scans committed original files for a namespace. It counts readable file sizes, including older Console compatibility versions, excludes staging and gives zero for an absent upload directory. Structured storage errors distinguish an unreadable collection from an empty one. The existing save path uses this scan for positive growth and deliberately admits concurrent overshoot.
- `retentionUsageStore.get` takes the namespace and private history ID and returns the accepted pair only for that creation. The private retention report handler already locks the selected active creation and validates observations, including old reports, and the pass only reports completed cleanup. The process starts with an empty observation store.
- `Backend.New`, `Backend.servingHandler` and `Backend.addApplicationMCPTools` register comparable Manager reads. `ApplicationOperations.RequireApplication` reads current access and returns the authorized application snapshot. The Cloud workspace already limits diagnostic links by role and scopes child lifetimes to the selected application and role.

## Desired End State

On every quota read, an authenticated Manager or Owner receives three rows using the configuration snapshot admitted for that request. Manual uploads show the bytes committed when the filesystem is scanned. Retained engine traces and eligible pack history show the latest successful cleanup bytes and each source's original measurement time. Before a successful report for this process and creation, those two rows show their current limits and “Awaiting first measurement.” A successful zero displays as zero alongside its timestamp.

The next read after a valid config reload uses the new limits and preserves successful measurements for that creation. Restart resets those measurements and begins with current settings and on-disk uploads. An explicit zero is effective, removal of an override inherits the current default and a valid override persists by namespace on recreation. A failed pass preserves both previous counts and original times. A late report for an old creation cannot fill either replacement row.

A skipped namespace returns REST 503 and the MCP equivalent after current authorization, with the browser showing the same temporary problem. A storage scan failure also makes the entire read unavailable. A Manager who loses access receives the standard result for their current role and application visibility. Another application remains accessible with its own limits and observations. The browser takes a new reading on entry, Refresh quotas, full page reload and the workspace's reconnect recovery.

## Scope

### In scope

- The shared Manager operation, Full Cloud GET route, read-only MCP tool and scoped `Quota` page.
- Existing filesystem, configuration and report-store integration, including skipped namespaces and error mapping, and the verification specified in the companion testing plan.

### Out of scope

- Operator quota editing through the product, periodic browser usage scans, quota enforcement changes, changes to retention timing or protected-file rules, owner Delete admission and cleanup, and any Console-only route or controls. [Go configuration](../future/go-backend-roadmap.md#go-backend-configuration) · [Quota visibility](../future/go-backend-roadmap.md#quota-visibility) · [Manual quota](../future/go-backend-roadmap.md#manual-trace-upload-quota)
- The real owner deletion/retention overlap depends on PR 2.4.11–13. PR 2.4.13 owns the overlap and verifies real replacement files and reports. PR 2.4.14 owns external Delete and checks the distinction between Manager quota and Owner Delete permissions. PR 2.4.15 owns integrated phase-close, installation and retained live-companion handoffs. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)

## Active Project Guardrails

None recorded in the [design lens](../design-lens.md). The repository's Full Cloud interface contract requires the same scoped permission and behavior on every surface. The development checkout permits direct contract changes and uses no compatibility shims or compatibility-version increments. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Platform instructions](../../../platform/AGENTS.md)

## Impact and Risk Analysis

- Go can represent byte counts above the browser's safe integer range. Ordinary JSON numbers would silently lose the low bits through `applicationJSON` and consumers that use JavaScript numbers. The new shared result carries exact decimal text for all six byte fields.
- A missing measurement and a measured zero must remain distinguishable. The original timestamps are distinct and must survive both later reads and configuration reload. A refresh may combine new limits with older successful counts by design.
- Manual usage lives under a reusable namespace path. A read that spans deletion and reuse must avoid returning bytes from the replacement under the original authorization. Check current Manager access and the same private history ID again after the scan and pair lookup, before returning rows. Keep filesystem enumeration off Postgres row locks and away from retention/write admission. Associated files can still change during an ordinary scan.
- An unavailable namespace, unreadable storage, or access denial can arrive while a screen has prior data. A fresh read and a new selection clear those rows and show loading or the applicable problem. Dedicated quota reads avoid repeated filesystem scans during discovery polling.

## Implementation Approach

Define one shared Go result with the following fixed keys. Field names are lower camel case, and timestamps use the RFC 3339 representation (including original fractional precision when present) used for retained observations. The success body and MCP structured content use the same object.

```json
{
  "manualUploads": {"usedBytes": "741", "effectiveLimitBytes": "100000000"},
  "retainedEngineTraces": {"usedBytes": null, "effectiveLimitBytes": "100000000", "measuredAt": null},
  "eligiblePackHistory": {"usedBytes": "0", "effectiveLimitBytes": "0", "measuredAt": "2026-11-03T04:01:00Z"}
}
```

The values illustrate the contract shape. Each cleanup row is either a pair of explicit nulls or an exact nonnegative decimal string and a timestamp. Manual `usedBytes` is always an exact nonnegative decimal string, including `"0"`, and has no `measuredAt`. All three limits are always present on success. The requested application is identified by the scoped URL or MCP argument. Keep the private creation identity internal. Use typed Go rows with explicit nullable fields and `strconv.FormatInt` (or equivalent string conversion) solely in this result. Existing config, saved-upload and private retention report schemas retain their own established formats.

Select the configured limits from the admitted immutable runtime snapshot for all three rows. A request already admitted can complete with that snapshot during reload. New requests see the newly published snapshot. Reuse current role, unauthorized and disclosure conventions, including Owner inheritance. Use normal read admission. The later Deleting write policy and private retention report guard concern admitted work and observation updates, respectively. [Phase 3 API conventions](../future/phase-3-api.md) · [Application permissions](../future/go-backend-roadmap.md#application-permissions)

## Phase 1: Shared operation and transport wiring

### Changes

- [x] In new `platform/internal/cloudbackend/application_quotas.go`, implement `RuntimeState.ApplicationQuotas(ctx, caller, namespace)` and a typed result carrying the rows above. Call `RequireApplication(..., ManagerPermission)` before inspecting config or disk. Resolve the loaded limits once through `state.Reloadable.QuotasFor(app.Namespace)`, then call `state.SavedUploads.Usage(app.Namespace)` for every available read. Use `state.retentionUsage.get(retentionCreation{namespace: app.Namespace, historyID: app.historyID})` for the paired cleanup values. Recheck Manager access after the read and compare the history ID before releasing data. Return current authorization errors on loss and `ErrApplicationNotFound` if an otherwise accessible replacement is found during this request. A subsequent authorized request can read the replacement. Use the same unavailable result if required storage cannot be read or quotas are skipped. Log the underlying scan error server-side while keeping it out of the caller-facing result. Configuration validation already logs the namespace and skip reason.
- [x] Define the shared unavailable response as `{code: "LOCAL_STORAGE_UNAVAILABLE", message: "Application quotas are unavailable. Retry the request."}`. Reuse `consolecore.CodeLocalStorageUnavailable` for its code. Map it to REST 503 and MCP `CloudToolError` with the same structured data and tool message. Continue using standard transport mapping for missing/invalid credentials, insufficient role, missing or inaccessible applications and unverifiable access. Do not alter saved-upload error mappings. [Cloud API unavailability](../future/go-backend-roadmap.md#go-backend-components)
- [x] Add `applicationQuotasPath` and `Backend.readApplicationQuotas` in `platform/internal/cloudbackend/application_quotas_rest.go`. Authenticate with `authenticateREST` and use `writeJSON` (200, JSON, no-store) or the shared problem and existing `writeOperationError`/application mapping. Register `GET /api/cloud/v1/applications/{applicationId}/quotas` in `backend.go` and its unready-handler allowlist in `server.go` so startup follows the normal JSON readiness response. The scoped OpenAPI generator remains the Caller invocation document under its existing contract. [Invocation documentation](../future/go-backend-roadmap.md#invocation-documentation)
- [x] In `platform/internal/cloudbackend/mcp_application_tools.go`, register `get_application_quotas` alongside `get_application_status` via `addCloudTool` with `cloudApplicationInput`, one required string `applicationId`, and `ReadOnly: true`. Bind the admitted state and companion caller to the shared operation. Update `TestCloudMCPApplicationToolSchemasIntegration` in `mcp_application_tools_test.go` with the tool and its read-only annotation assertion. Keep local Console MCP registration separate from this Cloud capability. [Full Cloud scoped quota](../future/go-backend-roadmap.md#quota-visibility)
- [x] Add the signed REST/MCP and deterministic read tests in `platform/internal/cloudbackend/application_quotas_integration_test.go` and `application_quotas_test.go`, and extend the existing overshoot fixture, as specified in the testing plan.

### Automated verification

- [x] From `platform/`, run `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationQuotas$|ApplicationQuota(Read|Storage)|CloudMCPApplicationToolSchemasIntegration|(?:Postgres)?SavedUpload.*Quota|CloudMCPSavedUpload|PostgresRetention(Pass|Usage))'` with the disposable database. Verify authorization and wire parity, exact observed values/limits, restart, failure and recreation.

### Optional developer checks

None.

## Phase 2: Scoped browser view

### Changes

- [x] Add `"quotas"` to `browserApplicationPath` in `platform/web/src/cloud/applicationApi.ts`. Add `ApplicationQuotaView` and a typed quota getter using `applicationJSON`, `applicationPath(applicationId, "quotas")` and the abort signal, either in this module or next to its route. Add the `Quota` Manager/Owner link in `platform/web/src/cloud/CloudApplicationWorkspace.tsx` and mount `CloudApplicationQuotaRoute` at `:applicationId/quotas` in the Cloud branch of `platform/web/src/app/modules.tsx`.
- [x] Implement `platform/web/src/cloud/CloudApplicationQuotaRoute.tsx` with the existing workspace context and `useApplicationResource`. Enable loading after discovery confirms Manager or Owner. Direct navigation to missing/inaccessible or Caller scope shows the usual error without requesting quota rows. Scope by selected application and workspace recovery, use the workspace refresh/retry and disconnect handling, and do not pass a periodic interval or enable retaining data on unavailability. Scope changes and unmount abort pending requests. Show the loading state until the current refresh completes, including when the old result has the same scope. Use an actionable alert and retry for JSON 503 and other scoped errors, and keep quota rows hidden until a fresh successful response.
- [x] Use a semantic table with `Quota` heading, rows “Manual uploads”, “Retained engine traces”, “Eligible pack history” and columns identifying usage and effective limit in bytes. Render the exact decimal values as strings, including above the safe integer range. Put the original measurement time beside a reported cleanup count in a `time` element with its original `dateTime` and a visible timestamp including timezone. Use “Awaiting first measurement” in the absent usage cells. Use the existing responsive table styles and a `Refresh quotas` control. The workspace handles navigation and role changes as for other diagnostic pages.
- [x] Add route coverage to `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` and a signed Chromium workflow in `platform/web/e2e/cloud-application-quotas.spec.ts` driven by `platform/internal/cloudbackend/application_quotas_browser_integration_test.go`.

### Automated verification

- [x] From `platform/`, run `npm --prefix web run typecheck` and `npm --prefix web test -- --run src/cloud/CloudApplicationWorkspace.test.tsx`. With freshly built embedded assets, the disposable fixture and Chromium enabled, run `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotasChromium$'`. Assert the real signed browser reads the same service/results as the verification clients, including recovery and restart.

### Optional developer checks

None. Phase-close installation checks are carried forward by PR 2.4.15.

## Test Strategy

Start red at the signed REST endpoint and layer in local MCP schema/structured-result coverage, deterministic storage/creation defenses, real on-disk save and cleanup fixtures, and signed Chromium against Go. Use the workspace suite for fast deterministic navigation/late-response checks and leave engine retention algorithms to their already covered worker tests. The [testing plan](PR-2.4.10-show-application-quotas-testing.md) lists exact gates, fixtures and failure evidence.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| REST, MCP and browser agree before/after reports, restart and limit reload. Edits to manual uploads appear on the next read. | Shared result, per-call `Usage`, immutable quota snapshot, original creation report pair and refreshable screen | `TestPostgresApplicationQuotas`, `TestPostgresApplicationQuotasChromium`, workspace refresh checks |
| Concurrent overshoot visible, lower limit preserves files, growth rejected, neutral/decreasing overwrite and deletion allowed, bad override unavailable and recovery works. | Unchanged save-time enforcement, live scan with no clamping, configured namespace-wide skip and standard unavailability | Existing overshoot fixture extended to public quota read, actual reload/send/download checks, browser over-limit and unavailable/retry evidence |
| Fresh Manager access checks, replacement excludes stale results, a failed cleanup leaves original measurements. | `RequireApplication` and same-creation verification, matching private report pair, report validation already in retention path | Handler scope test, signed former Manager and Caller, existing retention failure/reuse scenarios asserted through quotas and signed browser refresh/revocation |

## Risks and Rollback/Recovery

The added operation has no durable state or migrations. Ordinary verification must preserve the prior untracked `platform/web/debug.log` without reading it. Removing the ticket's route, shared observation view and browser linkage together removes the new feature while the prior config, storage, report and save paths remain operational. The expected ticket boundary is buildable. Only record a named deferred gate if implementation encounters an explicitly authorized handoff, with actual evidence and its downstream owner. Run the local exact-title commit through the pipeline orchestrator after the implementation and fresh review are complete. No sync.

## References

- [Ticket](../tickets/PR-2.4.10-show-application-quotas.md) · [Research](../research/PR-2.4.10-show-application-quotas.md) · [Testing plan](PR-2.4.10-show-application-quotas-testing.md)
- [Quota visibility](../future/go-backend-roadmap.md#quota-visibility) · [Manual trace upload quota](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Pack history](../future/go-backend-roadmap.md#pack-history) · [Trace cleanup](../future/go-backend-roadmap.md#trace-cleanup-job) · [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md)
- [Saved-upload scanner](../../../platform/internal/savedupload/reads.go) · [Runtime reload](../../../platform/internal/cloudbackend/startup.go) · [Retention report API](../../../platform/internal/cloudbackend/retention_api.go) · [Browser loading hook](../../../platform/web/src/cloud/useApplicationResource.ts)
