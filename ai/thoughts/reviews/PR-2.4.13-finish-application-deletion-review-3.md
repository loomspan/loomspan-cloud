# PR 2.4.13 Code Review — Cycle 3

## Scope and Repository State

Independent Step 5 review under the Full 5-Step Pipeline. Compared the complete tracked and ticket-related untracked changes against `880a33a`. The scope includes Go and Java production code, migration, protocol contract, changed fixtures, and the supplied ticket, research, and both plans. The index was empty. The pre-existing untracked `platform/web/debug.log` was preserved without reading it.

## Findings

No actionable findings.

## Findings Resolved in This Context

### [P2] Wait for the published namespace before invoking in the real-JVM fixture

- Location — `platform/internal/cloudbackend/application_deletion_java_integration_test.go:116`
- Scenario — The fixture published the sibling application and immediately invoked it. Manager Publish commits its receipt independently of the asynchronous Console refresh.
- Impact — The lifecycle fixture could fail before reaching deletion, hiding its backend-restart assertions. The first native Windows race run returned 503 `no_eligible_engine` in `TestApplicationDeletionBackendRestart` before reaching its suspended trace marker.
- Evidence — `publication.go` schedules the refresh independently of the receipt. `engine_observation.go` admits Invoke only for a namespace in the live authenticated observation, as required by the [Full Cloud routing contract](../future/roadmap.md#internal-apis-and-external-interfaces).
- Fix — The fixture's shared Publish helper waits for the exact namespace and receipt version in the authenticated observation from the same JVM. This covers the sibling seed and same-namespace reuse without changing production admission or retrying Invoke.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Durable admission, owner disconnect, zero-skill publication, and fresh drain from the exact old JVM | `application_deletion.go`, `application_deletion_worker.go`, `namespace_drain.go`, `publicationpack/deletion.go`, `EngineClientIdentityConfiguration.java`, and `NamespaceAdmissions.java` tie the attempt to the original creation and writer. The internal request is fenced before Java acts. Ingress and Framework drain are checked together. | `TestApplicationDeletionCleanupRealPinnedJava` suspends the real final trace append, loses the empty Publish reply, disconnects Console, and requires fresh proof after reconnect. The independent read proves that a finalized trace and a ready JVM remain insufficient while Go is disconnected. `TestNamespaceDrainRealPinnedJava` independently exercises multiple cutovers and unrelated namespace work. | Implemented |
| Same-pod JVM exit and pod replacement, with other data preserved | `application_writers.go` and migration 00015 attribute Manager Publish, Restart, and Restore before dispatch. `pod_watch.go` and `engine_observation.go` latch positive matching termination. Proof must cover every possible writer. `application_deletion_worker.go` removes the three scoped subtrees, purges both history tables in one transaction, and releases the exact Postgres row last. | `TestApplicationDeletionKubernetesWriterExit` uses the actual writing JVM marker and synchronized local LIST/WATCH for both branches. The real JVM scenarios check both SQLite payloads, dependent Postgres rows, and sibling bytes directly. Stub tests cover an unresolved predecessor, unavailable Publish, a missing trace directory, and an invalid quota override. | Implemented |
| Cleanup failure or Go restart preserves the row and slug with distinct operator logs | Serving lifetime owns the worker. Startup skips Deleting for ordinary restore and starts no replacement cleanup job. The worker logs the stage of failure and logs completion only after final release. The history producer barrier precedes the SQLite transaction. | `TestApplicationDeletionBackendRestart` restarts Go with the same live JVM and obtains fresh proof without resuming cleanup. `TestApplicationDeletionHistoryAndFailure` exercises routing and terminal producer barriers, root failure, atomic SQLite rollback, unavailable SQLite, and final Postgres failure. | Implemented |
| Same-slug recreation gets fresh identity, defaults, routing, and catalog | Postgres generates a new history UUID. `invocation.go`, `application_status.go`, and `invocation_documentation.go` fence current identity and publication availability. The wrapper rejects old-creation activation and Invoke even on the same JVM. | The real pinned deletion case checks a different history UUID, original empty generation, fresh defaults, Invoke refusal before dispatch, empty versionless documentation, first confirmed Publish, and ordinary routing and catalog afterward. The signed and integration requests held across reuse and the stale direct engine Invoke fail, as does the delayed former Manager pack read. | Implemented |
| Old retention work and activity cannot contaminate the replacement. Contracted in-flight saves still finish with their defined outcomes. | Retention uses creation identity under the database fence or a pinned namespace handle, and usage remains creation-keyed. Retained index mutations revalidate directory identity under the mutation lock. Namespace reads select or recheck creation identity. The diagnostic relay clears replay and drops delayed old-JVM activity through an authenticated post-drain cursor while retaining the namespace subscription. | The real reuse fixture resumes old trace retention and reports after recreation and exercises manual Save interleavings. `TestPostgresRetentionPassReuse` and `TestRetainedRunsIndexCommitOrdersWithDeletionAndReuse` verify other retention and index boundaries. Retained and saved-upload HTTP/MCP coverage, `TestApplicationQuotaReadScope`, and live diagnostics isolation, replay, and permission tests passed. | Implemented |
| Shared deletion is available to the downstream owner interfaces | The shared owner operation already used by the configured integration fixture is the handoff to [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md). The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) governs all three interfaces. The [Phase 4 completion contract](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) assigns integrated workflow and subscription evidence to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). | Existing browser application and trace-upload regressions pass. REST and MCP Invoke already agree on the Deleting rejection in the signed local lifecycle fixture. | Implemented for this ticket |

## Active Project Guardrails

- No active project-specific guardrails are recorded in the design lens.
- The wrapper and Go adopt the revised internal Publish and Invoke fields together. The pinned Framework and existing Console compatibility version are unchanged.
- Access remains enforced at authenticated engine, namespace, and creation boundaries. The change preserves prompt, trace, and artifact content fidelity.
- Verified the copied wrapper sources against the working tree, the 233 pinned Framework inputs, and the wrapper's embedded starter bytes. Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, starter SHA-256 `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302`, and wrapper SHA-256 `0f91d15c380a0777f92d77d48845922088ac71e3b83ab98372179a2de8cd3b83` match the local handoff.

## Open Questions and Assumptions

None. The local Kubernetes events represent actual identities observed in the disposable JVM fixtures. Installed workload and volume evidence belongs to the named phase-close handoff.

## Verification Results

- PASS — `git -c core.safecrlf=false diff --check 880a33a`.
- PASS — `go run ./internal/buildtool framework-inputs verify` with the generated Framework target held outside the input tree and restored after verification.
- FAIL — `go test -count=1 -v ./internal/applicationclient ./internal/cloudbackend ./internal/publicationpack ./internal/savedupload -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|PublicationRecovery|InvocationDocumentation|DeletionEmptyPack|RetainedRun|ApplicationStatus|LiveDiagnostics|RealJavaIntegration)'` in the Windows sandbox. It denied disposable PostgreSQL loopback, native rename, and DACL operations.
- PASS — exact same focused Go command with native Windows fixture access, disposable PostgreSQL, and the receipt-verified Java 21 wrapper. The optional historical `TestNamespaceDrainPinnedBaselineMissingField` skipped because its historical wrapper was unavailable. All required exact-current JVM scenarios ran.
- PASS — `go test -count=1 -v ./internal/applicationclient -run 'Test(InvokeWire|EnginePublishWire|Activity|Probe)'`.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationLifecycle|CloudLiveRelay|ApplicationQuotaReadScope)'` with disposable PostgreSQL.
- PASS — `go test -count=5 ./internal/cloudbackend -run 'TestNamespaceDrain' -skip 'RealPinnedJava|PinnedBaselineMissingField'`.
- FAIL — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|RetainedRuns|LiveDiagnostics|ApplicationStatus)'` initially hit Windows sandbox fixture restrictions. The native Windows rerun found the `TestApplicationDeletionBackendRestart` observation-ordering failure above. No race detector warnings were reported.
- PASS — exact same scoped race command after aligning the fixture's Publish and Invoke observations. The real-JVM restart case and all current-wrapper lifecycle, writer, retained-index, and reuse cases passed. The optional historical-wrapper test skipped again.
- FAIL — `mvn -o -B -ntp "-Dmaven.repo.local=$repository" "-Dloomspan.version=$version" "-Dtest=NamespaceAdmissionsTest,EngineClientIdentityTest,InvocationControllerTest,InvocationMultipartControllerTest,PublicationControllerTest,PublicationGenerationTest" test`. Stopped the initial sandbox run after the Windows JVM attach pipe was denied. An offline retry using the first cached Mockito JAR selected an older library without a startup agent and stopped before running tests.
- PASS — `mvn -o -B -ntp "-Dmaven.repo.local=$repository" "-Dloomspan.version=$version" "-DargLine=-javaagent:$agent" "-Dtest=NamespaceAdmissionsTest,EngineClientIdentityTest,InvocationControllerTest,InvocationMultipartControllerTest,PublicationControllerTest,PublicationGenerationTest" test` from the byte-checked wrapper copy with the cached Mockito 5 startup agent. All 34 tests passed across authentication, invocation, multipart ingress, publication, and the two activation races.
- FAIL — `go run ./internal/buildtool verify` with the generated Framework target still in the strict input tree.
- PASS — `go run ./internal/buildtool verify` after moving only the verified generated Framework target outside the input tree. The command ran 683 web unit tests and `go test ./...`. The held directory was restored and its temporary location was absent afterward.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1`. Seven tests passed.

## Residual Risks and Optional Developer Checks

- [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md) connects the public owner Delete and lifecycle state to the shared operation.
- [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md) owns installed K3s and shared-volume checks, and integrated REST/MCP/browser and live subscription reuse evidence. Verification here used disposable local fixtures.

## Disposition

`fixes-applied`. The final re-review found no remaining actionable issue. The only change outside this review artifact is the Go lifecycle fixture's synchronization with the observed publication.
