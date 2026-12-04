# PR 2.4.14 Code Review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against `d0cba9a`, including tracked changes and ticket-scoped untracked source, tests and planning artifacts. The index was empty. The existing untracked `platform/web/debug.log` was excluded by name and left unopened and unstaged.

Traced owner admission from the REST readiness router and MCP schema through the shared authorization, management-write gate and durable update. Checked the worker and discovery boundaries, browser request lifetime and status races, and the signed fixture checkpoints. The change keeps deletion scoped to the current application and its existing worker. Test storage, issuer, JVM and database are local disposable fixtures.

## Findings

No actionable findings remain after fixes.

## Findings Resolved in This Context

### [P2] Reconcile an unconfirmed admission before reopening writes

- At `platform/web/src/cloud/ApplicationManagementPage.tsx:117`, a structured 503 from Delete left the pre-request Active read marked fresh. A database commit with an unconfirmed result can take this path. Delete and Stage or Validate could be enabled again until polling even while the application was durably Deleting.
- The new component regression at `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx:581` failed because Delete was enabled after the 503. It holds the refresh open, verifies both write controls are disabled and returns authoritative Deleting without another DELETE.
- Reload status and discovery on a structured 503, keep the shared retry message, and allow the existing freshness gate to control subsequent actions.

### [P2] Retire the deletion hint when status confirms absence or access denial

- At `platform/web/src/cloud/ApplicationManagementPage.tsx:28`, the accepted Deleting hint was retired only by a successful status read. A fresh 404 hid that hint, but a later 503 could reveal it again if discovery had yet to remove the old entry. The page could show Deleting again after confirming that the application was gone.
- The new component regression at `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx:608` failed because Deleting reappeared after 202, then 404, then a transient 503.
- Treat an ordinary fresh 403 or 404 as authoritative reconciliation for the hint. Keep a provisional Deleting hint through transient errors before authoritative reconciliation.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Owner confirms once in the browser. REST and MCP share durable admission. | REST handler and Full Cloud tool call `RuntimeState.DeleteApplication` and return `acceptedApplicationDeletion`. Management confirms locally and uses the signed bare-resource route. | Signed interface integration checks exact fields, committed state and existing error contracts. Signed Chromium counts requests on Cancel and confirmation while the JVM final trace write is held. Component tests cover duplicate clicks, Escape and application selection changes. | Implemented |
| Reload and reconnect report Deleting independently of serving status, files and engine connectivity. Fresh discovery omits a released application. | `Backend.ApplicationStatus` projects the persisted row, and existing discovery queries still join that row. Management invalidates pre-admission reads, reconciles absence, and suppresses pack controls while Deleting. | Signed REST/MCP and Chromium observe Deleting during engine disconnect and after dependent files have been removed in the failure scenario. Chromium reload and signed discovery verify successful row removal. Components cover lost response, ambiguous admission and late status reads. | Implemented |
| Manager retains diagnostics and quota access and receives ordinary denial. | Existing management navigation and shared Owner permission remain authoritative. Management offers Delete only to Owners. | Signed Chromium exercises Manager diagnostics, quotas and absence of Delete. Signed requests cover Manager and Caller denial, unrelated/absent masking and invalid credentials. | Implemented |
| Busy admission returns matching actionable guidance. Failure and interruption preserve Deleting and slug reservation. | REST and MCP map the shared busy sentinel and preserve the separate lifecycle and create conflicts. The worker releases the application last. | Signed Chromium, REST and MCP observe the held-upload retry response. Signed fixture cleanup failure and a real Go restart preserve the browser lifecycle and both create conflicts. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- REST, MCP and the web resolve to one shared authorized operation. The Console-only registry keeps its separate profile scope. [Full Cloud contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- The required `state` field and its known browser consumers and fixtures move together in this development checkout. The change preserves diagnostic data fidelity and the existing serving and publication meaning. [Application status](../future/go-backend-roadmap.md#application-status)

## Open Questions and Assumptions

None. The existing application permission, status and accepted V1 deletion contracts settle the lifecycle and access decisions. [Application permissions](../future/go-backend-roadmap.md#application-permissions)

## Verification Results

- FAIL — `npm --prefix web test -- CloudApplicationWorkspace.test.tsx -t 'uncertain deletion admission|does not restore a deletion hint'` — Both added tests reproduced the findings before the fixes.
- PASS — `npm --prefix web run typecheck` — Browser types and their consumers compiled after the fixes.
- PASS — `npm --prefix web test -- CloudApplicationWorkspace.test.tsx` — All 29 workspace tests passed after the fixes.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^Test(ApplicationLifecycleRoutes|ApplicationLifecycleStatusIntegration|CloudMCPApplicationToolSchemasIntegration|PostgresApplicationDeletionInterfaces)$'` — Signed authorization, REST readiness and methods, MCP schema, independent SQL acceptance and status cases ran against disposable Postgres.
- PASS — `go run ./internal/buildtool framework-inputs verify` — 233 files matched the pinned Framework commit.
- PASS — `go test -p 1 -count=1 -v -timeout 15m ./internal/cloudbackend -run '^Test(PostgresApplicationDeletionChromium|ApplicationDeletionCleanupRealPinnedJava|ApplicationDeletionKubernetesWriterExit|ApplicationDeletionBackendRestart|ApplicationDeletionAdmissionUploadOrdering|ApplicationDeletionHistoryAndFailure)$'` — Both signed browser scenarios ran, along with the native writer-exit, Go restart, upload-ordering and history/failure cases.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'ApplicationDeletion|ApplicationLifecycle|CloudMCPApplicationToolSchemas'` — PostgreSQL and pinned JVM tests ran. The race command left the Chromium opt-in unset. The dedicated browser checks exercised both scenarios.
- PASS — `go test -p 1 -count=1 -v -timeout 15m ./internal/cloudbackend -run '^TestPostgresApplicationDeletionChromium$'` — Both signed scenarios passed against the rebuilt assets.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotasChromium$'` — Signed quota workflow passed against the rebuilt assets.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1` — All seven existing Chromium regressions passed.
- PASS — `go run ./internal/buildtool verify` — 691 frontend tests passed across 55 files, embedded assets were rebuilt and verified, and the Go module suite passed with the configured PostgreSQL and Java fixtures. The Cloud backend package reran without a cached result.
- PASS — `git diff --check d0cba9a -- . ':(exclude)platform/web/debug.log'` — Ticket patch whitespace check passed. Confirmed the ignored Framework target was restored after verification.

Verification used Go 1.26.5, Node 24.18.0, npm 12.0.2, Java 21, Playwright 1.62.0 and Chromium revision 1234. The Java wrapper and starter matched the Framework pin and recorded SHA-256 values. The Java suite used the associated milestone test classes.
- PASS — `go test -p 1 -count=1 -v -timeout 15m ./internal/cloudbackend -run '^TestPostgresApplicationDeletionChromium$'` — After the fixes and rebuild, both signed deletion scenarios ran on the newly embedded assets.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotasChromium$'` — The signed quota workflow passed on the newly embedded assets.

## Residual Risks and Optional Developer Checks

- Phase-close work carries installed K3s contention, encrypted-volume rename, retained lookup after engine replacement and the external live-companion walkthrough. [Phase verification handoff](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Disposition

- `fixes-applied`
