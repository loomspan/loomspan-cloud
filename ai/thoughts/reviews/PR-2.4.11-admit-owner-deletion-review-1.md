# PR 2.4.11 Code Review — Cycle 1

## Scope and Repository State

Independent Full 5-Step Pipeline review of the complete ticket diff relative to `4459b4e`. The review included the unstaged Go production and test changes, untracked deletion implementation and fixtures, research, and both plans. The index was empty. The pre-existing untracked `platform/web/debug.log` was excluded and preserved without reading it.

The review followed the real handler paths through authorization, operation admission, PostgreSQL and SQLite transactions, detached validation, publication, recovery, saved-upload filesystem operations, and Java dispatch. It checked the one-replica `Recreate` deployment and verified that config reloads keep the same `ApplicationOperations` instance. The signed operation paths, browser adapter, and V1 delivery timing follow the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).

## Findings

No actionable findings remain after the fix and re-review.

## Findings Resolved in This Context

### [P2] Release admission before writing restore diagnostics to the operator log

- Location — `platform/internal/cloudbackend/publication_recovery.go:299` in the corrected diff, with the signed PostgreSQL regression in `platform/internal/cloudbackend/application_deletion_integration_test.go:865`.
- Scenario — An ordinary restore selects an Active application and reaches a failing preparation result. It records its diagnostic while holding the namespace admission gate and the application's PostgreSQL row lock. The synchronous operator log writer stalls.
- Impact — Owner Delete cannot reach its durable transition despite there being no admitted restore exchange or Manager write. The same gate delays other management admissions. The admission mutex does not honor request cancellation while it waits.
- Evidence — The new test blocked only the restore log handler after the authenticated target, selected receipt, and locked rechecks succeeded. Before the production fix, Delete timed out while waiting at the regression barrier. The same test now admits Delete while the log handler remains blocked.
- Fix — Keep the in-memory restore diagnostic update within the final selection check and emit the operator warning after both locks are released. The stale-restore check also uses a fresh, eligible authenticated target so an unavailable session cannot obscure the admission ordering.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| An admitted upload wins and finishes. Delete-first stops writes, receipt allocation, routing, and ordinary restore. Terminal publication releases its hold. | The namespace gate spans deferred management input and synchronous effects. Detached validation owns its own continuation. Publish and Restart hand off occupancy to the durable pending receipt. The restore final claim revalidates lifecycle, intent, pending Manager work and authenticated target before taking an exchange hold. | A held signed REST ZIP produces the busy result before its reader resumes, and its exact bytes and staging revision persist. The reverse ordering blocks every listed management writer. Detached Stage and Validate remain busy past caller cancellation. Real SQL verifies pending occupancy, final receipt status and Delete before each held response tail for success, failure and unknown. The authenticated restore fixture exercises both orders and rejects a stale selection on an eligible target. | Implemented |
| A pending invocation and final trace append allow durable Delete. REST and MCP refuse new calls despite old skills remaining loaded. Denied and unverifiable access disclose neither lifecycle nor occupancy. | The Owner gate uses verified access before occupancy or state disclosure. Invoke retains its separate Caller or integration-key path and rejects Deleting before operation input and Java dispatch. The transaction commits Deleting before returning the original creation. | Signed role, audience and access-failure matrix, concurrent owner calls, separate SQL readers, and real Java `TRACE_COMPLETED` append suspended at exact writer entry. The live observation remained available, both signed invocation surfaces rejected later requests, and Java invocation and history counts showed no extra dispatch. The initial invocation and its trace completed for the same session after release. | Implemented |
| A passed save or overwrite allows Delete. Restart preserves Deleting and reserves the owner's slug. | Save and overwrite retain their initial access and lifecycle snapshot without a management gate at quota admission or rename. The application row and unique owner/slug constraint remain. Startup skips ordinary recovery of Deleting applications. | Real filesystem saves and overwrites crossed their existing quota and duplicate boundaries before Delete. Both completed with exact bytes after release. A fresh backend reused the database and file roots, restored only the Active application, and returned the reserved creation through signed REST and HTTP MCP Create conflicts for both draft and published applications. | Implemented |
| Preserve one owner-facing state and route through the shared operation as delivery lands. | The existing row has only the Active to Deleting transition. The shared runtime returns the committed creation with private history ID and exposes no cleanup or repair entry point. | Lifecycle persists across backend restart. Shared management gates are exercised through real REST and HTTP MCP and the browser regressions. Public owner Delete and positive lifecycle presentation are scheduled in [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md). | Implemented with the planned delivery handoff |

## Active Project Guardrails

- The design lens records no additional project-specific entries. The explicit authorization and prompt/trace fidelity guardrails hold. The Java gate inspects the record type and correlates the root session on disposable fixtures. No production trace, prompt, input, or result transformation was introduced.
- The change uses the existing Postgres lifecycle and private creation identity. It needs no migration, compatibility shim or compatibility-version increment. The in-process admission registry follows the supported single Go lifetime. [Go backend components](../future/go-backend-roadmap.md#go-backend-components) · [Application permissions](../future/go-backend-roadmap.md#application-permissions)
- The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) specifies REST and MCP Invoke for V1 and the browser playground for V2. Browser management mutations use REST and inherit the shared guard. Owner Delete in all three interfaces remains scheduled together in PR 2.4.14.

## Open Questions and Assumptions

None. An unrelated row lock may cause a retryable storage failure without granting admission. This follows the implementation plan and the separately verified storage behavior. A held management operation or visible pending Manager receipt receives the distinct busy result.

## Verification Results

- PASS — SHA-256 checks of the prepared execution-engine wrapper and its nested Framework starter against the adjacent `pinned-framework.json`, with the manifest commit checked against `platform/framework-inputs.lock`. The wrapper hash is `73835da1b78331a6952742e8b44ea51ad017c73c0a4d65b16b623585cb779e6d` and the starter hash is `d06dce77210cb74a6a432eb32a0f9cc9b79de14d9f81502441d9f5a93df00d87`. The pinned Framework source shows `finalizeTrace` entering the writer for the `TRACE_COMPLETED` record before final file publication.
- FAIL, expected before the fix — `go test -count=1 -v ./internal/cloudbackend -run 'TestApplicationDeletionPublicationAndRestore/restore_ordering'` — The new diagnostic log barrier prevented Delete from reaching its conclusion.
- FAIL, sandbox attempt — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|InvokeRealJavaIntegration|PublicationRecovery|PostgresSavedUpload)'` — The sandbox could not access the prepared loopback PostgreSQL fixture. The subsequent host run used the same disposable fixtures.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|InvokeRealJavaIntegration|PublicationRecovery|PostgresSavedUpload)'` — All 16 top-level tests passed with the configured PostgreSQL and pinned Java fixtures, including the held final writer and the active restore-log regression.
- PASS — `go test -count=1 ./internal/cloudbackend -run 'Test(.*Application|.*Membership|.*IntegrationKey|.*SkillRole|.*Promotion|.*Variable)'`.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend ./internal/savedupload -run 'Test(ApplicationDeletion|.*Publication|.*Stage|.*Invoke|.*SavedUpload|.*Retention)'` — PostgreSQL and Java acceptance fixtures ran under race-enabled Go. The separately opt-in outbound deadline cases for Invoke and Stage skipped as configured.
- PASS — `go test -count=5 ./internal/cloudbackend -run 'TestApplicationDeletion(AdmissionUploadOrdering|ManagementWriteOrdering|PublicationAndRestore)'`.
- PASS — `go test ./...`.
- PASS — `go run ./internal/buildtool framework-inputs verify` — All 233 locked files matched.
- PASS — `go run ./internal/buildtool verify` — The canonical frontend and Go checks completed, including 683 frontend tests. The prepared ignored Framework target was held outside the strict input tree for the full and pin checks, then restored.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts` — All seven application and saved-upload browser regressions passed.
- PASS — `git diff --check 4459b4e`.

## Residual Risks and Optional Developer Checks

- The verification of `priorGenerationsDrained` production and consumption belongs to [PR 2.4.12](../tickets/PR-2.4.12-verify-namespace-drain.md). The verified append gate supplies admission evidence for this ticket.
- Empty-pack publication, cleanup of original creation files and records, draining history-producing work, and namespace reuse remain with [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md). Its history drain needs to account for terminal publication bookkeeping and existing invocations that were admitted before Delete.
- Installed shared-volume locking and rename evidence and the live-companion walkthrough remain with [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Disposition

- `fixes-applied` — A fresh Step 5 review must independently review the production and test changes.
