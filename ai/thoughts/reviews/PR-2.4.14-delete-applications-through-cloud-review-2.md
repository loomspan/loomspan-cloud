# PR 2.4.14 Application Deletion Code Review — Cycle 2

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against baseline `d0cba9a`, including the unstaged API, status, UI, contract, and fixture edits, the untracked REST handler and integration specs, and the ticket, research, and plans. The index was empty. The pre-existing `platform/web/debug.log` was inventoried by name only.

Traced Delete from signed REST and HTTP MCP through the shared Owner check, management admission, committed lifecycle transition, and process-owned cleanup. Traced status from its authorized Postgres snapshot and discovery from live application rows. Reviewed browser confirmation, in-flight guards, error and reconnect handling, late responses, and the same-namespace recreation path.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| The owner can explicitly request deletion through signed REST, local HTTP MCP, and the management page. Acceptance reports durable `Deleting`. | The REST handler and MCP tool delegate to `RuntimeState.DeleteApplication` and serialize the same result. The browser submits the bare REST resource after the local confirmation. | Signed wire tests assert 202 and the equivalent MCP receipt, exact identity and state, and the committed row through an independent Postgres read. Both signed Chromium scenarios exercise the public operation. | Implemented |
| Cancel sends no request. Confirm names the selected application and permanent removal, then sends once while an invocation drains. | Management uses one confirmation with an immediate write guard, focus on Cancel, and no slug input. | Component checks cover Cancel, Escape, duplicate clicks, and switching application scope. Signed Chromium counts the exact resource requests while the pinned JVM holds the final trace append. | Implemented |
| Reload or reconnect sees the persisted lifecycle and a fresh listing omits the application after successful cleanup. | `ApplicationStatus` reports persisted `state` independently of serving status. The page refreshes after acceptance or uncertain admission and the workspace lists from the current row. | Signed Chromium reloads while the Console observer is disconnected, then checks fresh discovery after row release across all three interfaces. Component checks cover response loss without replay, stale status, absence, and stale pack or upload results after recreation. | Implemented |
| Managers can use diagnostics and quotas and cannot use Delete. | The page gates Delete on Owner discovery and current Active status. Go checks current Owner access before exposing lifecycle or admitting deletion. | A signed Manager reads diagnostics and quotas in Chromium and sees no Delete control. Direct signed REST and MCP deny Managers and Callers and preserve the ordinary hidden-application response. | Implemented |
| Busy writes return actionable conflict. Failure and interruption preserve the same owner-visible state and slug reservation. | REST and MCP map the shared busy and uncertain-admission errors. Failure and interruption retain the durable row, while creation keeps the existing reserved-slug conflict. | A held signed upload returns the same retry message across the three interfaces. The Chromium reservation scenario checks separate applications after a late cleanup failure and a Go restart before writer proof. Signed status and create checks cover both. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- Full Cloud shares owner admission and its state across REST, MCP, and the browser. Console-only retains its separate registry. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- The change updates the development wire contract and its fixtures together. It uses current ownership and the namespace identity at admission. It leaves the established diagnostic content policy and the existing private creation identifier intact. [Platform instructions](../../../platform/AGENTS.md) · [Application creation and permissions](../future/go-backend-roadmap.md#application-permissions)

## Open Questions and Assumptions

None. The V1 contract explicitly accepts namespace identity at admission and one persisted `Deleting` state while cleanup runs, after failure, or after interruption. [Application deletion contract](../future/go-backend-roadmap.md#application-permissions)

## Verification Results

Go and frontend commands ran from `platform`. The configured integration checks used a disposable loopback Postgres fixture. Independently verified Go 1.26.5, Node 24.18.0, npm 12.0.2, Java 21.0.2, Chromium revision 1234, and the Framework commit and starter/wrapper digests from the local pin.

- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^Test(ApplicationLifecycleRoutes|ApplicationLifecycleStatusIntegration|CloudMCPApplicationToolSchemasIntegration|PostgresApplicationDeletionInterfaces)$'` — Signed Postgres admissions, lifecycle and permission checks, readiness, and the MCP tool schema ran.
- PASS — `npm --prefix web run typecheck`
- PASS — `npm --prefix web test -- CloudApplicationWorkspace.test.tsx` — 29 tests.
- PASS — `go run ./internal/buildtool framework-inputs verify` — 233 files at Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`.
- PASS — `go run ./internal/buildtool verify` — Pinned toolchains, 691 frontend tests in 55 files, rebuilt and verified embedded assets, and the standard Go module suite.
- PASS — `go test -count=1 ./...` — Uncached Go module suite with the real local Postgres and pinned Java fixtures. Chromium opt-ins ran separately. The ignored Framework build target was restored after verification.
- PASS — `go test -p 1 -count=1 -v -timeout 15m ./internal/cloudbackend -run '^Test(PostgresApplicationDeletionChromium|ApplicationDeletionCleanupRealPinnedJava|ApplicationDeletionKubernetesWriterExit|ApplicationDeletionBackendRestart|ApplicationDeletionAdmissionUploadOrdering|ApplicationDeletionHistoryAndFailure)$'` — With Chromium enabled, both signed scenarios and all selected native tests ran, including both writer-exit cases.
- PASS — `go test -p 1 -count=1 -v -timeout 15m ./internal/cloudbackend -run '^TestPostgresApplicationDeletionChromium$'` — Both signed scenarios passed again on the rebuilt assets.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'ApplicationDeletion|ApplicationLifecycle|CloudMCPApplicationToolSchemas'` — With Windows CGO enabled, all selected native tests passed, including real Postgres and pinned JVM cases. Chromium was disabled for this command and exercised in its dedicated run.
- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run '^TestPostgresApplicationQuotasChromium$'` — Signed quota browser regression passed on rebuilt assets.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1` — Seven Chromium regressions passed.
- PASS — `git diff --check d0cba9a` — No whitespace errors.

## Residual Risks and Optional Developer Checks

Installed K3s and shared-volume checks and the live companion walkthrough remain in the designated phase-close and external verification paths. [Phase-close ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Disposition

`clean`
