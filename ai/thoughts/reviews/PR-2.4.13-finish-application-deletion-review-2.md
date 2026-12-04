# PR 2.4.13 Code Review — Cycle 2

## Scope and Repository State

Independent Step 5 review for the Full 5-Step Pipeline. Compared the cumulative tracked and ticket-owned untracked changes with `880a33a`. Reviewed the Go publication, routing, cleanup, retention, and diagnostics paths and their Java contracts and fixtures. The existing untracked `platform/web/debug.log` was preserved. No changes were staged or committed in this review context.

## Findings

No open actionable findings after the cycle's fix.

## Findings Resolved in This Context

### [P2] Serialize empty preparation and activation against late publications

- Location — `execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationService.java:39`.
- Scenario — A Publish whose Go receipt became `outcome_unknown` can still finish on Java. If it activates after Framework prepares the deletion pack and before the empty candidate activates, it changes the Framework base generation.
- Impact — Framework rejects the empty candidate, the wrapper cannot seal the old creation, and the admitted deletion ends in reserved `Deleting` even though the old JVM remains available to drain.
- Evidence — On the incoming production sources, `PublicationGenerationTest.emptyPreparationCannotBeOvertakenByALateOrdinaryActivation` paused an already-prepared empty candidate, let the ordinary Publish activate, and raised `Skill update is stale; target generation changed since preparation` at empty activation. The test uses the exact pinned Framework reloader.
- Fix — Run empty preparation and activation within the existing per-namespace admission lock. A late ordinary candidate rechecks creation state before activating. Ordinary preparation remains outside the lock, and the existing witness still requires released wrapper ingress and Framework drain.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Durable owner admission, detached work, zero-skill cutover, and exact proof before cleanup | `application_deletion.go`, `application_deletion_worker.go`, `namespace_drain.go`, `NamespaceAdmissions.java`, and `publicationpack/deletion.go` | Signed PostgreSQL and real JVM final-write barrier, lost Publish response, same-pod exit and replacement with authenticated JVM marker, and Java ingress and publication-cutover tests | Implemented |
| Remove the original app's files and both histories, preserve B and release Postgres last | `removeDeletionDirectory`, `purgeCreation`, `releaseDeletedApplication`, and dependent-row cascades | Direct byte comparisons across all three roots and both SQLite tables, scoped filesystem and SQL failure injection, and held history producers | Implemented |
| Missing trace directory and invalid quota permit deletion. Failures and Go restart reserve the slug with appropriate logs | Quota-independent deletion worker, serving cancellation and shutdown join, and no startup repair | Stub-backed signed integration, missing trace and quota override success, failures at packs/history/final SQL, and real backend restart with the writer JVM alive | Implemented |
| Same-namespace replacement starts fresh and late work respects creation identity | Creation fences on Invoke and reads, retained handle and index checks, usage acceptance, exact Java creation IDs, and diagnostics replay cleanup | Real same-JVM reuse, empty catalog and predispatch rejection before publication, late retention, usage report, index and upload checks, plus active diagnostics and signed read validation | Implemented |
| Publish and Invoke bind to the exact JVM. The internal deletion witness requires both authentication boundaries | Expected-instance and witness filters in `EngineClientIdentityConfiguration.java`, `applicationclient` headers, and `namespace_drain.go` | mTLS and API-key conformance, stale and wrong observation cases, and matched proof from the packaged JVM | Implemented |

## Active Project Guardrails

- The roadmap and Phase 4 route all user-facing deletion through the common Go owner operation. PR 2.4.14 supplies REST, MCP, and browser deletion plus the persisted state display. PR 2.4.15 supplies the integrated live-subscription replay and installation checks. [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md) · [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
- The internal Java and Go wire contract moves together. The wrapper keeps the exact Framework pin and Console compatibility version. Go checks creation and file identity while preserving original diagnostic data and the contracted admitted-save interleavings. [Execution engine API](../future/execution-engine-api.md#namespace-drain-observation) · [Save-time behavior](../future/roadmap.md#opening-a-trace-file)
- The code assumes the V1 single-replica Go backend, which the deployed manifest configures with the Recreate strategy. [Go backend components](../future/go-backend-roadmap.md#go-backend-components)

## Open Questions and Assumptions

None. The accepted V1 behavior holds the slug when deletion is interrupted or fails. Local verification uses isolated PostgreSQL databases, temporary roots, a real packaged Java writer, and synthetic Pod LIST/WATCH messages with the original writer's real termination marker.

## Verification Results

- FAIL (expected regression on incoming Java) — `mvn -o -B -ntp "-Dmaven.repo.local=$($proof.mavenRepository)" "-Dloomspan.version=$($proof.frameworkVersion)" '-Dtest=PublicationGenerationTest#emptyPreparationCannotBeOvertakenByALateOrdinaryActivation' test` on the incoming sources. Framework rejected the empty candidate after the ordinary activation changed its base.
- PASS — `mvn -o -B -ntp "-Dmaven.repo.local=$repo" "-Dloomspan.version=$version" clean verify` in the byte-checked wrapper copy. All 78 tests passed with no skips. The final handoff supplies the rebuilt JAR and adjacent test classes. The Framework commit is `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, the embedded pinned starter SHA-256 is `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302`, and the wrapper SHA-256 is `0f91d15c380a0777f92d77d48845922088ac71e3b83ab98372179a2de8cd3b83`. Java 21 ran the build and runtime checks.
- PASS — `go run ./internal/buildtool framework-inputs verify` with the exact ignored target temporarily held and restored. All 233 pinned inputs matched.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|NamespaceDrainRealPinnedJava|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration|PublishRealJavaIntegration|StageRealJavaIntegration|PublicationRecovery)'` with the incoming receipt and signed PostgreSQL fixture. The initial sandbox run could not reach local PostgreSQL. The same command passed outside the sandbox.
- PASS — `go test -count=5 ./internal/cloudbackend -run 'TestNamespaceDrain' -skip 'RealPinnedJava|PinnedBaselineMissingField'`. The repeated observer checks use authenticated local fixtures.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1`. All seven browser regressions passed against the locally rebuilt Console binary.
- PASS — `git diff --check 880a33a`. Git reported its existing line-ending conversion notices.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|Diagnostic|Retained|InvocationDocumentation|RealJavaIntegration|PublicationRecovery)' -skip '^TestNamespaceDrainPinnedBaselineMissingField$'` with the signed isolated PostgreSQL fixture and the rebuilt wrapper selected by `LOOMSPAN_TEST_STAGE_ENGINE_JAR`. Verified both local writer exit variants, authenticated fresh drain, Go restart, raw storage and history cleanup, same-JVM reuse, stale retention and diagnostics, and ordinary Java publication and invocation in 304.897 seconds.
- PASS — `go run ./internal/buildtool verify` with offline npm and the exact guarded Framework target hold. The Go module suite, frontend typecheck, all 683 web tests, and asset verification passed. The original target was restored and the hold path is absent. An unguarded configured `go test ./...` reported the extra Framework target in the buildtool package and passed the configured Cloud backend package. The guarded build and the final configured race run supplied the corresponding passing checks.
- NOT RUN — `go test -count=1 -v ./internal/cloudbackend -run '^TestNamespaceDrainPinnedBaselineMissingField$'` with the separately identified pre-drain wrapper. The prepared local handoff did not supply the historical pre-drain wrapper. The real current-pin producer demonstrated false and true states and the observer tests exercised missing, stale, wrong, and malformed proof.

## Residual Risks and Optional Developer Checks

PR 2.4.15 owns installed K3s writer-termination and retained-lookup evidence, cross-node lock contention and release, same-directory atomic rename on the encrypted shared volume, and the integrated subscription scenario. The external test suite owns the live companion walkthrough. The local Java termination cases stopped the original writer and supplied its real marker through the actual Go LIST/WATCH parser. [Phase-close handoff](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Disposition

`fixes-applied`. A fresh context must review the fix against the rebuilt wrapper. The local handoff is `platform/build/pr-2.4.13-handoff.json`.
