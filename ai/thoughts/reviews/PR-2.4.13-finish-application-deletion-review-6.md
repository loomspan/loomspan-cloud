# PR 2.4.13 Code Review — Cycle 6

## Scope and Repository State

- Independent Step 5 of the Full 5-Step Pipeline. Compared the complete tracked and ticket-scoped untracked change with `880a33aa812e18298ae55b8a82967ea265850bb9`. Checked the index and working tree before review. The pre-existing untracked `platform/web/debug.log` was left untouched and unread.
- Traced owner admission through the backend worker, durable writer attribution, Kubernetes watch evidence, Wrapper Publish and Invoke admission, Framework drain, the shared roots, both databases, and namespace reuse. Reviewed shared REST/MCP read and diagnostic paths affected by deletion, including saved uploads, retained runs, pack history, status, and documentation. Checked the [ticket](../tickets/PR-2.4.13-finish-application-deletion.md), research, implementation and testing plans, and governing [application lifecycle](../future/go-backend-roadmap.md#application-permissions), [drain](../future/execution-engine-api.md#namespace-drain-observation), and [retention](../future/go-backend-roadmap.md#trace-cleanup-job) contracts.

## Findings

No actionable findings remain after the fixture correction below.

## Findings Resolved in This Context

### [P2] Isolate the Invoke transport fault from Console recovery

- Location — `platform/internal/cloudbackend/invocation_integration_test.go:143`.
- Scenario — The signed placement fixture reconnects Console with a durable publication and an older observed generation. The fixture can serve an asynchronous recovery probe while measuring its deliberately refused Invoke TLS handshake.
- Impact — The pre-handoff case can receive the correct `503` with zero Invoke requests but fail its one-attempt assertion. The fixture also blocked the unrelated Console handshake, which could invalidate the eligible connection the test was exercising.
- Evidence — The configured broad run failed `TestInvokePlacementIntegration` with two fixture TLS refusals and zero Invoke requests at the pre-handoff assertion. The single counter and refusal hook covered both the standard Console transport and the single-use HTTP/1.1 Invoke transport. Recovery uses the same fixture server for its probe.
- Fix — Count and fail only HTTP/1.1-only engine exchanges. Explicitly refresh Console over a fresh connection during the Invoke fault and check that it succeeds without incrementing the Invoke counter. Keep the older observed generation by seeding the confirmation ZIP outside the backend's pack root, so Restore can observe the namespace without sending a competing mutation. Gate reconnect on the stream break instead of the ordinal number of instance probes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Canceling the owner request leaves the durable worker running. Cleanup waits through a Console disconnect and can proceed through fresh drain, same-Pod process exit, or replacement-Pod exit. | `application_deletion.go:125`, `application_deletion_worker.go:98`, `namespace_drain.go:102`, `application_writers.go:19`, and `pod_watch.go:240` | `TestApplicationDeletionCleanupRealPinnedJava`, `TestApplicationDeletionKubernetesWriterExit` (both subtests), `TestApplicationDeletionWriterAttribution`, `TestApplicationDeletionWriterExitAfterUnavailablePublish`, and `TestNamespaceDrainRealPinnedJava`. Fixtures assert original JVM identity, preserve the files before proof, and compare both applications directly afterward. | Implemented |
| Remove all three scoped roots and both histories before releasing the row. Missing trace directories and invalid quotas permit completion. File or database failures and backend restart preserve `Deleting` and reserve the slug. | `application_deletion_worker.go:49`, `application_deletion_worker.go:224`, `application_deletion_worker.go:249`, and `application_history.go:318` | `TestApplicationDeletionHistoryAndFailure` covers paused producers, file failure, second-table SQLite rollback, unavailable SQLite and final PostgreSQL failure. `TestApplicationDeletionBackendRestart` restarts Go with the writer still alive. The real packaged JVM cases check both history tables, dependent rows, the owner's independent row, sibling bytes, and operator events. | Implemented |
| Seal the old creation against late Publish, Restore or Invoke. Bind mutating requests to the observed JVM. Require the wrapper ingress witness and fresh Framework proof. | `PublicationService.java:39`, `NamespaceAdmissions.java:46`, `EngineClientIdentityConfiguration.java:69`, `EngineClientIdentityConfiguration.java:115`, `namespace_drain.go:102`, and `invocation.go:109` | `EngineClientIdentityTest`, `InvocationMultipartControllerTest`, `PublicationGenerationTest`, `NamespaceAdmissionsTest`, and `TestApplicationDeletionCleanupRealPinnedJava`. The Java ingress test holds the wrapper reference before Framework registration. The real JVM fixture loses the empty Publish reply, checks wire mismatches and resumes delayed old Go and Java work. | Implemented |
| Recreate with fresh defaults and history ID. Keep stale retention, measurements, index work and application-scoped reads isolated. Preserve the admitted Save outcomes. Resume normal routing on confirmed first publication. | `application_status.go:86`, `invocation_documentation.go:18`, `applications.go:129`, `retained_runs.go:534`, `retention_traces.go:92`, and `retention_usage.go:28` | `TestApplicationDeletionCleanupRealPinnedJava`, `TestPostgresRetentionPassReuse`, `TestRetainedRunsIndexCommitOrdersWithDeletionAndReuse`, `TestApplicationDeletionAdmissionUploadOrdering`, and `TestCloudLiveDiagnosticsDeletionClearsReplayWithoutClosingRelay`. The real JVM fixture checks same-path replacement files, both old/new identities, saved bytes, pre-publication status and catalog, and post-publication routing. | Implemented |
| Carry the owner capability across interfaces through the shared operation. | Shared `RuntimeState.DeleteApplication` plus the named [PR 2.4.14 interface handoff](../tickets/PR-2.4.14-delete-applications-through-cloud.md). The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) permits staged delivery across phase tickets. | Shared owner admission is exercised directly. Signed fixtures cover supporting REST and MCP operations and affected reads. The browser regression covers existing application and saved-upload workflows. | Implemented for this ticket's backend scope |

## Active Project Guardrails

- The design lens records no extra project-specific guardrails. The Go wrapper wire changes use one contemporary contract and leave trace and invocation content fidelity intact per `platform/AGENTS.md`. The pre-instrumentation migration records incomplete writer attribution conservatively under the development-only upgrade decision in the implementation plan.
- The [manual Save contract](../future/roadmap.md#opening-a-trace-file) allows a previously admitted Save to finish before deletion, fail on its removed collection, or complete in a recreated namespace. Existing live subscriptions retain the namespace behavior and periodic access checks in the [application permissions contract](../future/go-backend-roadmap.md#application-permissions).

## Open Questions and Assumptions

None. The supplied development checkout has no deployed migration population. The worker leaves uncertain writer attribution or interrupted cleanup in the durable `Deleting` state, as specified by the plan and lifecycle contract.

## Verification Results

- PASS — Wrapper provenance from `platform/build/pr-2.4.13-handoff.json`. Java 21.0.2, 36 byte-matched source/POM inputs, the matching handoff receipt and on-disk wrapper SHA-256 `fb51afa45cdbe23e5a7e9240a4832b9ad05e3b8cfcb71510b07fe00a696a5e77`, exact Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, and exactly one embedded starter matching the offline artifact's SHA-256 `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302`.
- PASS — `mvn -o -B -ntp -f $stagedPom "-Dmaven.repo.local=$($h.mavenRepository)" "-Dloomspan.version=$($h.frameworkVersion)" '-Dtest=EngineClientIdentityTest,InvocationMultipartControllerTest,NamespaceAdmissionsTest,PublicationGenerationTest' surefire:test`, where `$h` is the local handoff and `$stagedPom` is the source-matched wrapper copy's POM. All 18 selected tests passed, and the wrapper digest was unchanged afterward.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|CloudLiveDiagnosticsDeletion|RetainedRunsIndexCommit)' -skip '^TestNamespaceDrainPinnedBaselineMissingField$'` with the verified wrapper and explicit disposable PostgreSQL fixture. Scope included real JVM work, signed backend paths, SQLite history and concurrent storage operations.
- PASS — `go test -count=5 ./internal/cloudbackend -run 'TestNamespaceDrain' -skip 'RealPinnedJava|PinnedBaselineMissingField'`. Repeated the deterministic observer and proof gate scenarios five times.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1`. All seven Chromium cases passed.
- PASS — `go run ./internal/buildtool framework-inputs verify`. Verified 233 exact Framework inputs.
- PASS — `go run ./internal/buildtool verify`. Passed 683 web unit tests, production assets, and the standard Go suite. Both strict commands ran with the exact ignored `.framework-inputs/target` held in a checked workspace sibling. Confirmed restoration and an absent hold directory.
- FAIL — `go test -count=1 -v ./... -skip '^TestNamespaceDrainPinnedBaselineMissingField$'` on the incoming checkout with the verified wrapper and disposable PostgreSQL. The real JVM deletion, Stage, Publish, Restore, Invoke and multipart Invoke checks passed. The PostgreSQL migration and first-publication status tests also passed. The package smoke test found the pre-existing ignored Framework target, and signed Invoke placement exposed the competing TLS probes described above. Strict build verification and the placement reruns cover those two failures.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|CloudLiveDiagnosticsDeletion|RetainedRunsIndexCommit|InvokePlacementIntegration)' -skip '^TestNamespaceDrainPinnedBaselineMissingField$'`. Verified the deletion scope and the Invoke placement test together after isolating the transport fault.
- PASS — `go test -race -count=10 -v ./internal/cloudbackend -run '^TestInvokePlacementIntegration$'`. Ten signed runs passed with the final fixture, the older observed generation, the real Console refresh during the Invoke TLS fault, and exact Invoke-only handshake and dispatch counts.
- PASS — `git -c core.safecrlf=false diff 880a33a --check`.

## Residual Risks and Optional Developer Checks

- The historical pre-drain wrapper check uses a separately identified artifact. This cycle excluded that optional check from the configured suites. Fresh authenticated missing/malformed drain and witness tests, the exact current pinned producer, and all three real-JVM deletion paths cover this change.
- No installed K3s workload or shared encrypted volume was used. The positive exit cases use the production Kubernetes parser and authenticated local LIST/WATCH endpoints with the actual writing JVM identities. Installed same-directory rename, shared-volume locking, cross-node storage, and the integrated deletion and subscription workflow remain assigned to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Disposition

`fixes-applied`. Launch a fresh Step 5 context to review the Invoke placement fixture correction.
