---
date: 2026-12-13
repository: loomspan-cloud
branch: main
commit: 72650e3a71205a1f545881dbbe5b1e57de9c5a6e
ticket: ai/thoughts/tickets/06-2026-12-13-publish-and-restart-applications.md
tags: [full-cloud, browser, publication, restart]
---

# Publish and restart applications research

## Research Question

Which parts of the reviewed publication lifecycle already exist, and what can the Full Cloud browser know about selection, confirmation and serving after an interruption?

## Summary

REST and MCP already share authorized operations, transactional revision checks, fresh configuration resolution and durable receipts. Management stages and validates, but has no Publish or Restart action. The current browser transport classifies even a JSON 502 unknown-outcome receipt as a disconnect before reading its body.

## Repository State

At 2026-12-13T16:55:13-08:00 Ubuntu WSL2 saw main two commits ahead of origin/main in the shared checkout. WSL reported existing differences in .vscode, ai and execution-engine that disappeared with git diff --ignore-cr-at-eol --stat. Those differences predate this work. The separate Linux checkout is behind this baseline.

## Current Behavior and Data Flow

Paths in this section are relative to platform/web/src.

- app/modules.tsx:138 registers Management. cloud/CloudApplicationWorkspace.tsx:47-75,109-121 refreshes discovery and reads on recovery, shows management navigation to Owners and Managers, and remounts the view on application or role change. Direct links still rely on authorized reads.
- cloud/ApplicationManagementPage.tsx:19-88 polls status every 15 seconds and separately reads packs with validation. The reviewed ID comes from a stage or validation response during the current recovery epoch, otherwise from the current staged entry. The explicit selection is local to the page. Navigating to Variables, then returning, loses it. Deleting clears old creation state. cloud/useApplicationResource.ts:21-47 aborts stale reads. Its fresh flag tracks scope and refresh even when a read returned an error.
- cloud/ApplicationManagementPage.tsx:130-178 serializes writes with a ref and pending state, retains a matching completed report when validation is unavailable and refreshes packs after staging. Lines 190-300 show the namespace, lifecycle, serving, latest attempt, confirmation time and validation data separately. Only the reviewed revision is shown when it differs from current. cloud/ApplicationVariablesPage.tsx:50-51,150-154 derives missing names exclusively from the current staged report. The report can predate a saved edit.
- cloud/CloudSessionProvider.tsx:201-209 sends one authenticated fetch. cloud/applicationApi.ts:157-188 parses non-OK details into ApplicationProblem after the gateway check, casts successful JSON without shape validation, and treats failed body reads as disconnections. app/browserTransport.ts:5-9 intercepts all 502/504 and non-JSON 503 responses. An interrupted POST can leave the browser without a request ID. A subsequent latest operation may belong to a different client.

## Key Components

Go paths below are relative to platform/internal/cloudbackend.

- publication_rest.go:21-94 and mcp_pack_tools.go:86-99 call application_operations.go:129-176. Manager write admission and busy checks precede input processing. Publish takes selectedRevisionId and optionally currentStagedRevisionId. Restart takes no body. Manager receipt lookup uses the namespace and request ID (publication_rest.go:96-114).
- publication_store.go:153-165,188-286 checks for an outstanding request, returns publication_in_progress with its ID, and compares current staging to the selected ID or explicit confirmation ID under the application lock. stale_selection carries both IDs. A second stage invalidates an older confirmation. already_published is a 200 selection message without a new receipt. Missing packs can yield a 409 message without a code. Restart requires a confirmed publication and uses its digest and version. Only Publish allocates a new version.
- publication.go:59-97 switches from caller cancellation to backend lifetime after acceptance. Lines 100-184 inspect the ZIP and resolve saved values. Publish validates afresh, Restart checks required values, and both dispatch settings and values to the engine. Lines 209-229 encode diagnostics including missing names in text. execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationService.java:39-59 prepares before activating. Acknowledgement schedules an independent refresh of observed serving state.
- publication_store.go:41-58,444-495 persists failed and unknown diagnostics. Failed receipts retain their failure HTTP status and outcome_unknown uses 502. Only successful Publish updates the confirmed pointer. No terminal update changes staging. publication_recovery_store.go:44 distinguishes interrupted requests by possible dispatch. Recovery does not replay them.

## Affected Areas

| Area | Current behavior and evidence |
| --- | --- |
| Version identity | application_status.go:87-154 separates latest receipt, confirmation and serving. publication_store.go:382-397 exposes only operation and time on last confirmation. pack_history.go:23-42,81-124 lists current published version and staged revision separately, filtering unavailable ZIPs. Management reads only the staged array. Latest target may be a failed candidate. |
| Invocation and diagnostics | mcp_invocation_tools.go:42,60 invokes the skill. invocation_response.go:15,30 carries result and optional session ID. platform/web/src/cloud/CloudRunHistoryRoute.tsx:15-32 scopes retained reads by application and session. docs/product-intent.md distinguishes retained runs from best-effort invocation routing records and defers browser invocation. |

## Existing Tests and Fixtures

- platform/web/src/cloud/CloudApplicationWorkspace.test.tsx:450,630,666,824,910,946,1017 covers direct access changes, missing variables, lost writes, uncertain deletion, recreation, a competing stage and stale responses. No browser submission exists for either publication operation. platform/web/package.json:14-17 lists Vitest, Playwright and Vite commands.
- Under platform/internal/cloudbackend, reviewed_packs_integration_test.go:392, restart_integration_test.go:70,270, publication_recovery_integration_test.go:90 and mcp_pack_tools_integration_test.go:215,331 cover reviewed selection, restart, interruption and MCP conflicts. database_integration_test.go:251 requires explicit disposable loopback PostgreSQL settings. restart_java_integration_test.go:18 exercises real Java separately. The echo executor in restart_integration_test.go:74 and test-only milestone-host in invocation_java_integration_test.go:801 do not establish installed executor availability.

## Dependencies and Operational Constraints

docs/publication-packs.md requires the assigned namespace in the ZIP root and SKILL.md, portable execution configuration and local skill files. docs/deployment/local.md:122-149 and docs/runbook-k3s.md:78 distinguish compatible reconciliation with both image overrides from initialization. The ticket pairs #5 and #6 on the existing installation, preserving credentials, database and volumes. The approved application slug is issue-6-roundtrip with non-secret sample values. Research did not contact the installation or run mutations.

## Historical Context

Commit 72650e3 added Variables after 893ff45 added application creation and workspace changes. ai/thoughts/tickets/05-2026-12-13-manage-application-variables.md:37-43 records deferred installed testing and isolated Linux web verification to preserve Windows dependencies.

## Open Questions

The checkout's backend test doubles do not demonstrate which deterministic skill runs on the installed production engine or whether its current retention settings preserve that run. Installed evidence remains outstanding.
