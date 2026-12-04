# PR 2.4.11 Code Review — Cycle 3

## Scope and Repository State

Independent review of the working tree against `4459b4e` in the Full 5-Step Pipeline. Scope included the 22 modified tracked files, the new shared deletion operation, the new PostgreSQL acceptance tests and Java writer gate, and the supplied research and plans. The index had no staged changes. The existing untracked `platform/web/debug.log` was preserved. No earlier review artifact was used as input.

I traced the changed calls through signed authorization, namespace admission, PostgreSQL and SQLite persistence, saved-upload storage, the Console session observer, and the engine exchange. I checked every management writer against the shared gate, the publication slot across pre-acceptance and terminal results, and ordinary restore across selection, claiming and the completion of engine work. I checked the authorization errors before lifecycle and occupancy disclosure, the separation of invocation and manual-save lifetimes, and the single-runtime deployment and reload assumptions.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle changed only the review document.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| An admitted upload returns a retry-later conflict to Delete and can finish. | `application_operations.go:31` grants the write hold before operation input. `application_deletion.go:79` checks established occupancy before entering the gate and again before changing state. `staging.go:343` gives detached validation its own hold. | `TestApplicationDeletionAdmissionUploadOrdering` held the signed REST body pending, observed a busy result and an unchanged row, and then confirmed exact ZIP persistence. `TestApplicationDeletionManagementWriteOrdering` also held Stage and Validate work after caller cancellation, and verified progress on other namespaces. | Implemented |
| Delete-first stops new writes, publication receipt creation, and ordinary restore. Terminal receipts release the hold. | `application_operations.go:31` checks current lifecycle and creation inside the gate before operation-specific input. `publication.go:82` hands occupancy to the durable pending receipt. `application_deletion.go:103` checks that receipt before using the row lock. `publication_recovery.go:255` rechecks lifecycle, creation, intent, pending slot and JVM session before reserving the exchange. Startup classification filters to Active. | `TestApplicationDeletionManagementWriteOrdering` covered subordinate mutations through the shared operation and representative signed routes. `TestApplicationDeletionPublicationAndRestore` covered pre-receipt and durable pending occupancy, all terminal outcomes during the response tail, stale and active restore claims, blocked diagnostic logging, and startup filtering. `TestPublicationRecoveryRealJava` exercised a real replacement session. | Implemented |
| Only a current Owner can admit Delete, which acknowledges after persistence. A pending final trace write does not block it. New REST and MCP calls refuse even with the original generation loaded. | `application_deletion.go:79` authorizes Owner before disclosure. `application_deletion.go:125` updates the original creation under lock and treats uncertain commit as success only when the same creation reads back as Deleting. `invocation.go:51` checks authorized lifecycle before operation input or dispatch. | `TestApplicationDeletionAdmissionAccess` verified signed Owner and nonowners, missing and inaccessible applications, failed access lookup, concurrent Owner calls and internal row contention. `TestApplicationDeletionFinalTraceWriteRealJava` suspended the pinned Framework's exact `TRACE_COMPLETED` append before its first bytecode. A separate SQL connection observed Deleting before release. Both signed interfaces rejected valid and malformed new invocation input, and history and Java evidence each showed one actual arrival. The authenticated old generation remained visible and the suspended session finalized after release. | Implemented |
| Pending manual save and overwrite remain independent of admission. The state and slug survive a restart for both draft and published applications. | `saved_uploads.go:71` uses authorization and lifecycle only for manual save and overwrite, while a separate saved-upload removal uses the management gate. `applications.go:110` returns the existing Deleting creation on slug repeat, and `startup.go:170` rebuilds runtime coordination without deletion repair. | `TestApplicationDeletionManualSaveAndRestart` held each save after real quota and overwrite checks and before rename. It verified byte-for-byte results, fresh Go runtime behavior, restore activity for the independent Active namespace, and signed REST and HTTP MCP Create conflicts with the original identities. | Implemented |
| Carry the creation identity into cleanup and share the public behavior across the three interfaces. | The admission result carries the original private history UUID. Existing browser writes go through the checked REST handlers. The V1 Invoke restriction comes from the shared interface contract. | The configured checks covered signed REST and MCP behavior and the seven existing application and upload browser regressions. The drain producer, completed cleanup and explicit owner-facing Delete/status are scoped to their named tickets. | Implemented for PR 2.4.11 |

## Active Project Guardrails

- The design lens records no active project-specific entries.
- The root and platform instructions apply. The code keeps credential and application permission checks at the shared operation, preserves behavioral parity across its current interfaces, retains original upload and trace content, and changes internal signatures in place. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- The namespace registry runs in the supported single-replica Recreate deployment. A runtime settings reload copies the runtime with the same `ApplicationOperations` pointer, so admission survives reload without another registry. [Deployment](../../../platform/deploy/k3s/manifests/backend.yaml)

## Open Questions and Assumptions

None. Tests used explicit disposable loopback PostgreSQL, local signed identities, and the exact packaged Java fixture.

## Verification Results

- FAIL — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|InvokeRealJavaIntegration|PublicationRecovery|PostgresSavedUpload)'` — the Windows sandbox could not reach the prepared PostgreSQL fixture. The permitted host-mode superset below passed.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|InvokeRealJavaIntegration|PublicationRecovery|PostgresSavedUpload|.*Settings|.*Membership|.*IntegrationKey|.*Promotion)'` — required PostgreSQL and packaged Java cases ran, including the exact final-writer witness and Java restore. The local manifest, wrapper hash and nested starter hash matched the locked Framework commit `982497f6868dc3a2b5e12346116fca16b028afc0`. Java 21 ran both the engine and the debugger fixture.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresApplicationSkillRolesIntegration|PostgresApplicationVariablesIntegration|CloudMCPPackTransferIntegration|CloudMCPReviewedPublishIntegration)'` — all four ran.
- PASS — `go test -count=5 ./internal/cloudbackend -run 'TestApplicationDeletion(AdmissionUploadOrdering|ManagementWriteOrdering|PublicationAndRestore)'` — all five repetitions of the PostgreSQL admission and restore cases passed.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend ./internal/savedupload -run 'Test(ApplicationDeletion(Admission|Management|Publication|Manual)|.*Publication|.*Stage|.*Invoke|.*SavedUpload|.*Retention)'` — both packages passed with configured fixtures. The existing opt-in outbound deadline tests for Invoke and Stage skipped. The exact completion-writer test ran separately in the configured acceptance pass.
- PASS — `go run ./internal/buildtool framework-inputs verify` — checked 233 pinned files. The guarded temporary hold restored the ignored prepared target to its original path and verified matching inventories and file hashes.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts` — seven browser tests.
- PASS — `git diff --check 4459b4e`, `gofmt -l` on all 24 ticket Go files, and a trailing-whitespace check on the six new implementation, fixture, research and plan files.
- NOT RUN — `go test ./...` and `go run ./internal/buildtool verify` in this context. This cycle independently exercised the affected package and storage paths with the real fixtures, scoped race checks, strict input verification and browser regressions. It supplies no new full-repository build evidence.

## Residual Risks and Optional Developer Checks

- PR 2.4.12 owns the Framework namespace drain signal, PR 2.4.13 owns background deletion and creation-scoped cleanup, and PR 2.4.14 owns explicit owner-facing Delete and status delivery. [Drain producer](../tickets/PR-2.4.12-verify-namespace-drain.md) · [Cleanup](../tickets/PR-2.4.13-finish-application-deletion.md) · [Public delivery](../tickets/PR-2.4.14-delete-applications-through-cloud.md)
- Installed shared-volume locking and rename and live companion verification remain Phase 4 closeout checks. [Phase 4 verification](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Disposition

`clean`.
