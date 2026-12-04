# PR 2.4.13 Code Review — Cycle 7

## Scope and Repository State

Reviewed the current Go and Java changes against `880a33a`, including the unstaged implementation, new writer migration, new worker and wrapper admission code, test fixtures, and internal API contract. The index was empty. The pre-existing untracked `platform/web/debug.log` was left untouched. Earlier cycle reviews were excluded from this independent review.

Traced owner admission through PostgreSQL, dispatch attribution through Manager Publish, Restart and Restore, and live and terminated writer proof through Java ingress, the authenticated instance probe, and the Kubernetes watcher. Reviewed shutdown, SQLite producer accounting, confinement of the three filesystem roots, retained index and activity turnover, and creation checks on reads that use the namespace after authorization.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Preserve two populated applications until proof permits deleting A. Resolve live drain, same-pod JVM exit, and pod replacement independently. | Dispatch markers identify possible writers by Pod UID and JVM UUID. Java seals the creation around the zero-skill cutover. The worker requires fresh version and generation proof with wrapper ingress settled, or exact positive exit evidence for every possible writer. | `TestApplicationDeletionCleanupRealPinnedJava`, both variants of `TestApplicationDeletionKubernetesWriterExit`, `TestApplicationDeletionWriterAttribution`, and `TestNamespaceDrainRealPinnedJava` cover the final write, Console loss, old writer confirmation, and sibling preservation. | implemented |
| Clean only A across all roots and both SQLite tables. Release its PostgreSQL row last. | The worker waits for creation-scoped history producers, confines recursive removal to each canonical application leaf, purges both SQLite tables in one transaction, and deletes the original Deleting row by namespace, owner and creation. | `TestApplicationDeletionConfinesDirectoryRemoval`, `TestApplicationDeletionHistoryAndFailure`, and the real JVM lifecycle fixtures check direct filesystem and database observations. | implemented |
| An absent trace directory or invalid quota allows cleanup. Failure or backend restart keeps the slug reserved. | Cleanup runs independently of retention configuration. Serving lifetime owns the worker and startup skips Deleting. Log entries distinguish completion, cleanup failure and confirmed JVM exit. | `TestApplicationDeletionCleanupRequiresWriterProof`, `TestApplicationDeletionHistoryAndFailure`, `TestApplicationDeletionBackendRestart`, and the JVM exit variants. | implemented |
| Reuse preserves fresh defaults and history identity. Old work and old retention reports cannot affect the replacement. Previously admitted saves retain the contracted outcomes. | Retention rechecks creation and directory identity. Invoke rechecks the authorized creation and confirmed publication before routing. Java fences stale mutation requests. Status and catalog handle the old empty generation, and Save keeps its save-time admission semantics. | Real JVM reuse covers delayed signed and integration Invoke, retention, pack reads and Save, then verifies status, empty documentation and the replacement's first publication. The scoped suite checks retained index mutation and status after an ambiguous first publication. | implemented |
| Keep interface parity and verification ownership across the phase. | The shared operation is the handoff for [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md). The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md) govern the integrated client and subscription checks. | Signed local REST and MCP exercises verify current invocation guards. Browser regressions cover existing application and saved-upload flows. | implemented within ticket scope |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- The wrapper and Go client change the internal request contract together. The installed Framework pin, ordinary instance DTO and Console compatibility version stay in lockstep. Diagnostic and storage paths preserve recorded content.

## Open Questions and Assumptions

- No open product question. The backend's history producer accounting, overlapping saves, and behavior after interruption follow the existing V1 contracts. [Single-process Go deployment](../future/go-backend-roadmap.md#go-backend-components) · [Save-time race](../future/roadmap.md#opening-a-trace-file) · [Interrupted deletion](../future/go-backend-roadmap.md#application-permissions)

## Verification Results

- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|NamespaceDrainRealPinnedJava|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration|PublishRealJavaIntegration|StageRealJavaIntegration|PublicationRecovery)'` — signed local fixtures with isolated PostgreSQL, SQLite, Java 21 and the receipt-verified wrapper. Drain, both exit variants, backend restart, namespace reuse, validation, Publish, JSON and multipart Invoke, and recovery ran without skips. The first sandboxed run failed to connect to loopback PostgreSQL. The narrow fixture retry passed.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run '^TestRestartRealJavaIntegration$'` — same-version Restart on the same packaged wrapper with the signed local fixtures.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1` — seven browser cases passed after retrying outside the profile/DACL sandbox restriction that prevented the first run from pairing.
- FAIL — `go test -race -count=1 -v ./internal/applicationclient ./internal/cloudbackend ./internal/publicationpack ./internal/savedupload ./internal/live ./internal/traceanalysis -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|PublicationRecovery|InvocationDocumentation|DeletionEmptyPack|Diagnostic|Retained)' -skip 'RealJava|RealPinnedJava'` — the sandbox prevented protected trace workspace setup. The checks for those packages ran with DACL access in the next attempt.
- FAIL — `go test -race -count=1 ./internal/applicationclient ./internal/cloudbackend ./internal/publicationpack ./internal/savedupload ./internal/live ./internal/traceanalysis -skip 'RealJava|RealPinnedJava|TestApplicationDeletionKubernetesWriterExit|TestApplicationDeletionBackendRestart'` — five packages passed. The backend package's existing `TestApplicationHistoryStoreInvocationByteBudget` exceeded its SQLite operation deadline while seeding data. The run reported no data race. The affected store write path is unchanged by the ticket and passed on the focused retry.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|PublicationRecovery|InvocationDocumentation|LiveDiagnostics|RetainedRuns|ApplicationLifecycleStatus|ApplicationHistoryStoreInvocationByteBudget)' -skip 'RealJava|RealPinnedJava|PinnedBaseline|TestApplicationDeletionKubernetesWriterExit|TestApplicationDeletionBackendRestart'` — configured race check passed, including the history byte-budget test. Native Java and exit scenarios ran in the configured non-race suite.
- PASS — `go run ./internal/buildtool framework-inputs verify` — 233 files matched Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The exact local `target` directory was held outside the materialized input tree and restored.
- PASS — `mvn -o -B -ntp -f "$reviewWrapperPom" "-Dmaven.repo.local=$pinnedRepo" "-Dloomspan.version=$frameworkVersion" clean verify` — byte-checked source copy, Java 21, 78 tests with zero failures, errors, or skips. The initial sandboxed run was interrupted after Windows denied Mockito's JDK attach pipe. The isolated retry completed and the built JAR's embedded starter matched the pin. The configured Go tests used the existing verified handoff wrapper.
- PASS — `git -c core.safecrlf=false diff --check 880a33a`.
- PASS — checked the local handoff against the lock and immutable receipt. The wrapper used in configured Go tests has SHA-256 `fb51afa45cdbe23e5a7e9240a4832b9ad05e3b8cfcb71510b07fe00a696a5e77`. The single embedded Framework starter and the pinned installed starter both matched SHA-256 `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302`.
- NOT RUN — `go test ./...` and `go run ./internal/buildtool verify` — cycle verification selected the changed packages, native wrapper, configured backend and browser regressions. Unrelated Go packages and the full web unit suite were outside this run.

## Residual Risks and Optional Developer Checks

The local JVM and authenticated Kubernetes protocol fixtures do not replace deployment evidence. The installed K3s termination paths, cross-node locking, shared-volume same-directory rename, retained lookup after replacement, and the full interface and subscription walkthrough are [Phase 4 handoffs](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence). The external test suite owns live-companion verification.

## Disposition

`clean`. The independent review found no actionable issues. This cycle wrote only the review document.
