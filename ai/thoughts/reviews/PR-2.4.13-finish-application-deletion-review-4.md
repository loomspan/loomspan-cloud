# PR 2.4.13 Code Review — Cycle 4

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against `880a33aa812e18298ae55b8a82967ea265850bb9`. The review covered the tracked Go and Java diff, the new deletion worker, writer migration and persistence code, empty-pack builder, tests, and the ticket, research, implementation and testing plans. No files were staged. The preexisting untracked `platform/web/debug.log` was preserved without reading it.

## Findings

No actionable findings remain.

## Findings Resolved in This Context

### [P1] Use the matching drain probe for the live activity boundary

- Location — `platform/internal/cloudbackend/application_deletion_worker.go:214` on the incoming change, now handled in `execution-engine/src/main/java/ai/loomspan/cloud/engine/EngineClientIdentityConfiguration.java:121`.
- Scenario — Console has an authenticated connection and the sealed empty generation proves drain, but the JVM returns 503 from active-execution listing. The pinned Framework gates the listing on live monitoring independently of the instance snapshot. Even with Go history producers finished, the deletion worker used the failed listing to block writer resolution.
- Impact — The old application and slug could stay in Deleting indefinitely after the required writer proof.
- Evidence — The signed PostgreSQL deletion fixture kept the active-execution read unavailable after connection. The incoming worker reached matching drain and then timed out waiting for removal even after the fixture released its last Go history producer. The same fixture passed once the authenticated instance response supplied the replay tail.
- Fix — The management wrapper samples the Framework replay cursor after observing idleness at wrapper ingress and Framework drain for the exact empty publication. It returns the canonical cursor on the same authenticated instance probe. Go checks the same session, generation and witness and applies the cursor before releasing the slug. Existing relay subscriptions keep their sequence and scheduled permission checks. The Framework pin remains unchanged.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Durable owner admission launches backend-owned work. Deleting stops subsequent writes and ordinary Restore. | `application_deletion.go`, `application_operations.go`, `invocation.go`, `publication_recovery.go`, `startup.go` | Owner admission and busy ordering, direct and MCP rejection, ordinary restore and real cancellation fixtures | Implemented |
| Fresh proof precedes cleanup of two populated apps. Same-Pod JVM exit and Pod replacement have independent positive proofs. | `application_writers.go`, migration 15, `engine_observation.go`, `namespace_drain.go`, `application_deletion_worker.go`, Java `NamespaceAdmissions` and `EngineClientIdentityConfiguration` | Real pinned JVM final write barrier, dropped empty Publish response, Engine mTLS, and authenticated Kubernetes LIST/WATCH cases. Root bytes and both raw histories independently checked. | Implemented |
| Missing trace root child and invalid quota allow cleanup. Failure and Go restart reserve the slug. Logs distinguish exit, failure, and completion. | Root-confined deletion, transactional SQLite purge, creation-qualified final SQL delete and joined backend lifetime | History producer and store failure fixtures, interrupted Go restart with same live JVM, negative and positive exit proofs | Implemented |
| A replacement has new history and defaults. Old retention files, snapshots and measurements cannot act on it. | `application_status.go`, `invocation_documentation.go`, `retained_runs.go`, `retention_traces.go`, `retention_usage.go`, creation rechecks on shared reads | Same-JVM reuse, first new Publish and Invoke, positive and stale index operations, pinned trace removal, old quota/history/pack candidates and authorized delayed reads | Implemented |
| Previously admitted manual saves preserve the recorded outcomes. Recent diagnostics do not expose buffered activity from the old creation. | Confirmed-destination upload path, original directory handle, live replay clearing with exact writer tail and namespace subscriptions | Real paused Save interleavings, signed authenticated unavailable-active-list regression, missing/malformed tail guards, live replay and relay fixture | Implemented |

## Active Project Guardrails

- The design lens records no active guardrails. Platform lockstep applies to the Go client, wrapper DTOs, wire fixtures, and tests. The change preserves canonical trace and diagnostic payloads and rechecks authorization by application creation when reading namespace data.
- The shared owner operation is the delivery path for this ticket. Owner REST, MCP, browser and persisted state exposure are assigned to [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md). Integrated subscription and interface verification is assigned to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). Both follow the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).

## Open Questions and Assumptions

None.

## Verification Results

- FAIL before the fix / PASS after the fix — `go test -count=1 -v ./internal/cloudbackend -run '^TestApplicationDeletionCleanupRequiresWriterProof$'` and the focused client/observer suite. The regression reproduces refusal to release the slug with active listing unavailable.
- PASS — `mvn -o -B -ntp -f "$wrapperPom" "-Dmaven.repo.local=$pinnedRepository" "-Dloomspan.version=$frameworkVersion" clean verify`. All 78 Java 21 tests passed using the source-verified isolated copy. Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, embedded starter SHA-256 `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302`, wrapper SHA-256 `a559e28560aa9b46e4d48bbaca9fe85d4802117f08d347de6f52b8efe0b93e5e`. The local receipt is `platform/build/pr-2.4.13-handoff.json`.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|NamespaceDrainRealPinnedJava|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration|PublishRealJavaIntegration|StageRealJavaIntegration|PublicationRecovery)'`. Configured disposable PostgreSQL, protected SQLite and exact rebuilt Java wrapper. Includes all three writer proofs and the separate backend-restart case.
- PASS — `go test -race -count=1 -v ./internal/applicationclient ./internal/cloudbackend ./internal/publicationpack ./internal/savedupload ./internal/live -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|LiveDiagnostics|EnginePublishWire|ActivityCursor|DeletionEmptyPack)'` using the same PostgreSQL and wrapper fixtures. The optional historical baseline JVM case skipped.
- PASS — `go test -count=5 ./internal/cloudbackend -run '^TestNamespaceDrain' -skip 'Pinned'`. Tests exercised missing, malformed, wrong-session and delayed authenticated responses and positive Kubernetes LIST/WATCH exits.
- PASS — `go test -count=1 -v ./...` with the incoming receipt before the fix. The Windows sandbox attempts on the then-current sources failed on protected DACLs and directory rename handles. The corresponding native runs passed.
- PASS — `go test ./...` with the final sources and generated Framework target held using the checked literal-path move. The initial attempt with the generated target present failed the buildtool smoke test's strict file inventory.
- PASS — `go run ./internal/buildtool framework-inputs verify` with the generated target held. All 233 pinned files passed. The generated target was restored and the temporary hold was absent afterward.
- PASS — `go run ./internal/buildtool verify` with native permissions and the locked npm dependencies available offline. It typechecked, bundled, and passed all 683 web tests and its Go checks. This run started on the incoming sources. The final wrapper, signed Go, race and module checks cover the review changes.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1`. Seven Chromium tests passed.
- PASS — `git -c core.safecrlf=false diff 880a33a --check`.
- NOT RUN — `TestNamespaceDrainPinnedBaselineMissingField` requires the historical pre-drain engine JAR. The current exact-pin positive producer and fresh/invalid proof cases ran separately.

## Residual Risks and Optional Developer Checks

- The Kubernetes proof parser was exercised through authenticated local LIST/WATCH fixtures against the actual writing JVM identity. Installed same-Pod exit, replacement, cross-node lock and release, same-directory atomic rename on the encrypted shared volume, and retained lookup after replacement remain with [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). The external live-companion walkthrough remains with the test suite.
- The V1 contract keeps Deleting and reserves the slug after a failed or interrupted worker. Incomplete pre-instrumentation writer attribution also preserves the row and data. [Application permissions](../future/go-backend-roadmap.md#application-permissions)

## Disposition

`fixes-applied`. A fresh independent Step 5 context is required.
