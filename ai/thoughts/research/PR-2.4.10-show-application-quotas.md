---
date: 2026-12-03
repository: loomspan-cloud
branch: main
commit: 92e4284e783715104ba18ef7c2a4e5debbf610f1
ticket: ai/thoughts/tickets/PR-2.4.10-show-application-quotas.md
tags: [go, full-cloud, quotas, retention, saved-uploads]
---

# Application quota visibility research

## Research Question

How do Full Cloud's loaded quota settings, committed manual-upload bytes and creation-scoped retention reports reach an application read today, and which authorization, transport, browser and verification seams are available for PR 2.4.10?

## Summary

The baseline has all three effective limits, the save-time filesystem measurement and a creation-scoped in-memory store of successful retention measurements. The current Full Cloud application router, MCP registrations and application workspace do not expose a quota read or screen. PR 2.4.10 owns that read across REST, MCP and the browser under the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [quota visibility contract](../future/go-backend-roadmap.md#quota-visibility).

Live manual-upload bytes and the two last successful retention measurements have different freshness. A successful report updates the two measurements together and records each source's own timestamp. Reload changes the current limits while preserving the measurements. Restart clears the measurements while leaving files and settings available once Go is ready.

## Repository State

The cumulative local baseline is `92e4284` on `main`, nine commits ahead of `origin/main` at research start. The sole pre-existing untracked file, `platform/web/debug.log`, was preserved without reading. This research step inspected source and prior artifacts. It did not run tests, stage changes or commit.

## Current Behavior and Data Flow

### Loaded limits and skip state

- `platform/internal/cloudconfig/config.go:26` defines the shared initial constant of 100,000,000 bytes. The three independent fields are nonnegative signed 64-bit integers. `decode.go:278` initializes the defaults, validates installation-wide values and decodes overrides. `decode.go:318` validates each override by namespace syntax and merges it over the current defaults without consulting the database. Explicit integer zero remains set. Removing an override causes the next valid snapshot to use the new defaults. An invalid named entry is classified separately from valid overrides. `config.go:97` returns false for the entire skipped namespace, even if only a different row's override is invalid.
- `platform/internal/cloudbackend/startup.go:306` loads both sections before readiness and `startup.go:331` logs namespace-specific errors. At `startup.go:194`, the reload loop publishes a shallow copy with the new immutable reloadable snapshot. Invalid global reloads preserve the published snapshot. A corrected namespace entry resumes normal quota access, including its stored observations if Go has not restarted and the creation matches. The loaded configuration keys overrides by namespace, so a valid override continues to apply when the same namespace is recreated.
- The same configuration supplies retention defaults, merged overrides and skips through `cloudconfig/config.go:119`. The retention snapshot uses only its engine and pack fields. A manual-upload override error still excludes that namespace from all three retention steps by removing it from the snapshot's selected creations. An edit during an already selected pass applies to the next pass. The configuration and unavailability rules are in the [Go backend configuration contract](../future/go-backend-roadmap.md#go-backend-configuration) and [cleanup job contract](../future/go-backend-roadmap.md#trace-cleanup-job).

### Manual uploads

- `platform/internal/cloudbackend/saved_uploads.go:71` admits a Manager write to the confirmed namespace. It checks loaded quota availability before calling `ConfirmSave` and again in the save callback at lines 90–122. The callback checks the incoming size less the observed replacement size. A neutral or decreasing overwrite can proceed under a valid configuration even while over quota. Growth calls the store's `Usage`, compares projected bytes against the current limit and reports observed, limit and excess bytes for a rejection. Neither the scanner nor the callback reserves bytes. `platform/internal/savedupload/store.go:75` places the check after staging and duplicate observation, before committing by rename.
- `platform/internal/savedupload/reads.go:96` measures committed originals by enumerating committed filenames and summing regular-file sizes. Absent namespaces count as zero, entries removed during the scan are skipped and read errors or arithmetic overflow return a structured storage error. The scan ignores staging files and does not need the trace processor, a readable trace body or a matching Console compatibility version. List has stricter identity-reading behavior. A replacement's current size and a completed deletion are visible to the next scan. A read concurrent with a mutation observes the filesystem during the scan. No save-lock or strict cap is required by the [accepted manual quota behavior](../future/go-backend-roadmap.md#manual-trace-upload-quota).
- `platform/internal/cloudbackend/saved_uploads.go:125` and `:161` authorize list and individual delete without resolving quotas. The existing skip error for saves is HTTP 503 with `LOCAL_STORAGE_UNAVAILABLE` in `saved_uploads_rest.go:129` and an equivalent structured MCP error in `mcp_saved_uploads.go:117`. Local Console-only uploads use the shared storage implementation through `platform/internal/console/saved_uploads.go` and retain local disk controls. The [manual quota contract](../future/go-backend-roadmap.md#manual-trace-upload-quota) limits operator enforcement to Full Cloud.

### Retention observations and creation identity

- `platform/internal/cloudbackend/retention_api.go:31` identifies each selection by namespace and creation UUID. `loadRetentionSnapshot` at line 75 selects active Postgres rows and excludes skipped namespaces. `retention_pass.go:76` freezes the validated snapshot under the pass lock. `retention_pass.go:125` checks the creation, trims engine traces, records the engine measurement time, calls Go for eligible pack trimming, expires history, then submits both measured values together. A step failure terminates that creation's remaining work and the loop continues with other creations. Files may already have changed when a late step fails, so the displayed successful counts can lag actual disk usage.
- `platform/internal/cloudbackend/retention_traces.go` scans eligible finalized engine trace files, excluding open writes and files in the completion grace period. `application_retention.go:182` rechecks application and pack protection for removals. At `application_retention.go:243`, Go calculates remaining eligible bytes and its own UTC measurement time. Published, currently staged and outstanding operation ZIPs are protected and excluded from the pack quota. The quota read will be consuming usage after these rules have run, as defined in [pack history](../future/go-backend-roadmap.md#pack-history) and the [cleanup job](../future/go-backend-roadmap.md#trace-cleanup-job).
- `platform/internal/cloudbackend/retention_api.go:132` distinguishes omitted counts from zero and validates both timestamps. Its report handler at line 250 locks the matching active application with `application_retention.go:58` before recording. A report for a deleted, deleting or different creation receives an internal HTTP 409. `retention_usage.go:29` stores a pair under namespace and remembers the history ID. It rejects a pair for the same creation when either timestamp is earlier than the accepted source timestamp. `retention_usage.go:42` returns a pair only for the requested history ID. A newly recreated application therefore has no measurement even if the previous pair is still allocated under its namespace.
- `platform/internal/cloudbackend/startup.go:174` allocates a fresh store on process startup. The reload copy at line 204 preserves its pointer. Reports use the original engine and pack measurement times, which may differ. Before either source has a successful measurement, this pair store returns absence. A successful zero has a timestamp and remains distinct from absence. The two rows show current limits even when their measurement comes from a pass using earlier limits.

## Key Components

| Area | Current behavior and evidence |
| --- | --- |
| Shared authorization | `platform/internal/cloudbackend/applications.go:120` runs a current access lookup for each `RequireApplication` call. Owner inherits Manager. A member with insufficient role is forbidden. An inaccessible application is reported as missing. The returned application includes its private history UUID and lifecycle state. This read admission is distinct from write admission. |
| REST | `platform/internal/cloudbackend/backend.go:35` registers scoped routes using the common `/api/cloud/v1/applications/{applicationId}` base. `application_status_rest.go:7` is an adjacent Manager read. `applications_rest.go:62` authenticates a user bearer; `:107` maps ordinary access errors and writes no-store JSON. The scoped invocation OpenAPI describes caller invocation, per [Phase 3 API conventions](../future/phase-3-api.md). |
| MCP | `platform/internal/cloudbackend/mcp.go:52` registers Cloud tools and checks required companion audience, bearer and origin. `:94` binds a tool to the admitted runtime and caller. `mcp_application_tools.go:16` has the scoped input and `:171` an adjacent read-only registration. `:250` maps ordinary auth failures and passes structured tool errors through. `platform/internal/mcpadapter/cloud.go:84` implements typed tool invocation and structured results. |
| Browser | `platform/web/src/app/modules.tsx:120` contains the Cloud-only application child routes. `platform/web/src/cloud/CloudApplicationWorkspace.tsx:58` resolves selectable applications and monitors discovery; lines 104–114 gate Manager links and remount the outlet by application and role. `applicationApi.ts:66` builds scoped REST paths and line 70 builds selected-application browser paths. `applicationApi.ts:122` surfaces JSON application errors, including JSON 503, separately from gateway reachability failures. `useApplicationResource.ts:7` scopes reads and aborts pending requests on scope change. `CloudRunHistoryRoute.tsx:30` illustrates direct-link checks, refresh, error and status behavior. |
| Console-only | `platform/web/src/app/modules.tsx:85` has a separate profile route table with local Trace Storage. `platform/internal/browserapi/router.go` handles local browser sessions separately from Full Cloud signed bearer REST. |

## Existing Tests and Fixtures

- `platform/internal/cloudconfig/config_test.go:13`, `:105` and `:184` cover retention snapshot projection, example defaults and override isolation. `platform/internal/cloudbackend/startup_test.go:151` exercises the reload lifecycle, explicit zero, invalid override isolation and recovery, and coherent concurrent snapshot reads.
- `platform/internal/savedupload/store_test.go:199` verifies usage of originals after a compatibility change. Lines 224 and 326 cover concurrent saves and committed-file selection. `platform/internal/cloudbackend/saved_uploads_integration_test.go:313` covers reload, lowering, replacement, invalid overrides, independent application processing and recovery through verified REST. `:421` deterministically pauses saves for overshoot, excludes staging from usage and checks the later growth rejection. `mcp_saved_uploads_integration_test.go:282` verifies REST/MCP quota rejection parity for saves. The existing tests do not read quota rows through the new interfaces.
- `platform/internal/cloudbackend/retention_pass_integration_test.go:199` drives a real pass with configured limits, skips, active versus deleting creations and reload while an old quota is in use. `:347` pauses the old creation's file selection and simulates deletion ordering by changing Postgres and removing its directories. It then recreates the same namespace, verifies stale trim, expiry and reports are rejected and checks the replacement's measurements. `:420` covers original timestamps, measured zero, older and malformed reports, reload retaining the pair and restart losing it. `:472` exercises partial failures while preserving the prior successful pair. The baseline tests check the internal store and retention responses directly.
- `platform/internal/cloudbackend/reviewed_packs_integration_test.go:68` starts a disposable signed Go fixture with Postgres and configurable startup dependencies. `mcp_pack_tools_integration_test.go:23` signs companion claims and uses a local MCP client against the loopback service. Its result helpers decode structured tool output and distinguish tool errors from HTTP transport errors. `retention_pass_integration_test.go:66` combines the runtime, disposable storage, private retention handler and a real replace-config reload. Its restart helper starts a new runtime on the same backing roots.
- `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx:32` mounts the actual Cloud workspace with fixture requests; lines 166 and 278 cover scope changes, role downgrade and direct routes. `platform/web/e2e/cloud-saved-uploads.spec.ts:206` runs the browser workflow with intercepted Cloud responses. `platform/internal/cloudbackend/retained_runs_browser_integration_test.go:128` demonstrates an environment file with signed sessions and a loopback Go service for Playwright. Its browser spec in `platform/web/e2e/cloud-retained-runs.spec.ts:37` skips without the supplied fixture file. The intercepted saved-upload spec establishes browser behavior, while the retained-runs fixture demonstrates how a browser can exercise real authorized API responses.

## Dependencies and Operational Constraints

- The database fixture in `platform/internal/cloudbackend/database_integration_test.go:248` skips when `LOOMSPAN_TEST_PGPORT` is unset. A real local run requires the disposable loopback database and the accompanying `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` settings. There is no need to contact a hosted identity issuer to sign and verify fixture user or companion tokens.
- Browser checks use the pinned web toolchain from `platform/web/package.json` and Playwright Chromium. The particular retained-runs integration test uses `LOOMSPAN_TEST_STAGE_ENGINE_JAR` and enables its browser leg with `LOOMSPAN_TEST_RETAINED_CHROMIUM=1`. Those guards describe that Java-backed fixture. Reading PR 2.4.9's locally seeded retention reports does not itself require a Java engine or a live installation.
- The browser's generic JSON reader calls `JSON.parse`, which reads JSON numbers as JavaScript numbers. The operator settings parser and retention reports can carry values above JavaScript's safe integer range. Exact byte display in that range is a wire and parsing consideration for planning. Existing upload list `sizeBytes` is numeric, and the roadmap does not specify a serialized quota result shape.

## Historical Context

- The local prerequisite sequence introduced filesystem save behavior in `ee70150`, shared authorized upload operations in `74aba26`, MCP in `7a4e196`, browser upload management in `6591d46`, eligible pack trimming and history expiry in `b6c1d7c`, and the scheduled retention/report flow in `92e4284`. The [operator readiness ticket](../tickets/PR-2.1.2-backend-readiness.md) established the reloadable settings used throughout.
- [PR 2.4.11](../tickets/PR-2.4.11-admit-owner-deletion.md) establishes durable deletion admission. [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md) owns real cleanup regardless of quota validity and the old-pass race through real deletion and recreation. [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md) owns external Delete and requires Managers to keep quota access without owner Delete permission. [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md) owns integrated phase evidence, including real recreation while retention is pending. The current quota ticket can verify creation isolation against the existing simulated database and filesystem sequence independently of the later owner-deletion path.

## Open Questions

The controlling contracts settle authorized scope, the quota sources, startup absence, failure preservation, override semantics and accepted save overshoot. The ticket leaves response field names, absence encoding and browser refresh behavior to implementation planning under existing conventions. No developer decision is required to complete research.

## Step Report: 1_research_codebase

STATUS: complete
ARTIFACTS:
  - ai/thoughts/research/PR-2.4.10-show-application-quotas.md
SUMMARY: Traced loaded quotas, save-time filesystem usage and creation-scoped retention reports. Located application authorization, REST, MCP and browser seams and connected their existing fixture coverage to Phase 4 handoffs.
DECISIONS: none
DEVELOPER QUESTION: none
EVIDENCE: none
RECOMMENDATION: none
NEXT: Run Steps 2 and 3 in a shared planning context.
