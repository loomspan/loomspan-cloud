# PR 2.4.13 Code Review — Cycle 1

## Scope and Repository State

Independent Step 5 of the Full 5-Step Pipeline. Reviewed the ticket-scoped working tree against `880a33a`, including tracked and new Go/Java code, migration, contract, and tests. Traced admission, Java activation and ingress, exact Pod/JVM proof, retention, storage, and read authorization. The pre-existing untracked `platform/web/debug.log` was left untouched. The Framework lock remains unchanged.

## Findings

No actionable findings remain after the fixes below.

## Findings Resolved in This Context

### [P1] Accept exact engine exit after an unavailable empty Publish

- Location — `platform/internal/cloudbackend/application_deletion_worker.go:168` and `platform/internal/cloudbackend/namespace_drain.go:64`.
- Scenario and impact — The deleting app has a live authenticated Console session when Go claims the empty Publish. The JVM then stops accepting connections, or its lifecycle filter returns 503, before the watch reports termination. The worker used to exit with a terminal error, leaving all application data and the slug reserved indefinitely even after the original writer's exact positive exit arrived.
- Evidence and fix — Both listener refusal before TLS handoff and a wrapper readiness-shaped 503 reproduced the stranded deletion. Both now wait for exact exit proof. A proven unsent exchange can be attempted on a newly authenticated session for the same writer. An exchange that may have been delivered keeps its one dispatch claim and can only resolve through fresh proof or exit. Other definitive rejections still reserve the slug and log the failure. [Deletion and termination rules](../future/go-backend-roadmap.md#application-permissions)

### [P1] Keep a previously authorized read within its application creation

- Location — `platform/internal/cloudbackend/application_operations.go:190` and `platform/internal/cloudbackend/applications.go:131`.
- Scenario and impact — An old Manager starts a pack list and pauses inside request decoding. The owner deletes the app and republishes a new app under that slug, without restoring this person's membership. The original code listed pack history by namespace even though the new data belonged to an application the caller could not access.
- Evidence and fix — The SQL metadata reads, filesystem paths, and live/retained lookup key use the namespace. The real deletion fixture pauses the Manager's pack read across exact drain, release, recreation, and first publication. Shared one-shot reads now recheck the authorized creation after selecting data and before returning it. This covers pack and publication reads, promotion's source lookup, variable names, saved uploads, retained traces, and live diagnostic reads. File-returning paths close handles when the recheck fails. A new live subscription rechecks after selection and before its first frame. Previously established subscriptions continue to follow their scheduled namespace permission checks. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

### [P1] Clear recent live activity before releasing a deleted namespace

- Location — `platform/internal/cloudbackend/live_diagnostics_provenance.go:191` and `platform/internal/cloudbackend/application_deletion_worker.go:168`.
- Scenario and impact — The bounded recent activity buffer used only the namespace. A newly authorized Manager could receive the deleted application's recent events through REST or MCP. Clearing the buffer alone would allow delayed activity already queued for provenance lookup to restore those events after recreation.
- Evidence and fix — The pinned Framework appends terminal activity synchronously when closing observation, and the wrapper holds ingress through completion. On matching drain, Go reads the exact writer's current authenticated activity cursor. Go clears the namespace's replay and old diagnostic pages before reuse and filters delayed old events through that cursor. Exact writer exit still permits completion. The relay retains its cursor progression and opened subscriptions, which continue to follow only their scheduled permission checks. [Console replay access](../future/go-backend-roadmap.md#console-proxy) · [Subscription permission rules](../future/go-backend-roadmap.md#application-permissions)

### [P2] Keep observed settings after a first Publish reply is lost

- Location — `platform/internal/cloudbackend/application_status.go:101`.
- Scenario and impact — Java activates the application's first publication but Go loses its response. There is no confirmed pointer, so status omitted both active settings even when an authenticated instance snapshot showed the active version.
- Evidence and fix — The regression test records `outcome_unknown`, supplies the matching observed activation, and checks the active policy and timeout. Status now accepts an observed version that the exact active creation could have dispatched. An unrelated version, including a prior creation's deletion publication, supplies no active settings. Routing eligibility and the receipt remain tied to the durable confirmed pointer. [Runtime settings](../future/go-backend-roadmap.md#staging-revisions-and-validation) · [Application status](../future/go-backend-roadmap.md#application-status)

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Reserve slug and files until the original writer can no longer write, then remove only A across three roots and both SQLite tables | Worker starts after durable owner admission and uses serving lifetime. Go names each possible writer before dispatch, Java seals its creation, and the gate requires matching fresh Framework drain and the same-response wrapper witness or exact exit. Scoped filesystem cleanup and the SQLite transaction precede final Postgres deletion. | `TestApplicationDeletionCleanupRealPinnedJava`, `TestApplicationDeletionKubernetesWriterExit`, `TestApplicationDeletionWriterAttribution`, `TestApplicationDeletionConfinesDirectoryRemoval`, `TestApplicationDeletionWriterExitAfterUnavailablePublish`. The real JVM fixtures hold the final append, disconnect Console, and compare sibling bytes and raw history payloads. | implemented |
| Missing trace and invalid quotas allow cleanup. Failure and backend restart leave Deleting with the slug reserved and distinct events | Cleanup uses configured roots directly. No startup job is created for the Deleting row. The worker logs stage-specific failure, positive termination, and completion separately. | `TestApplicationDeletionCleanupRequiresWriterProof`, `TestApplicationDeletionHistoryAndFailure`, `TestApplicationDeletionBackendRestart`. The history test rejects the second SQLite statement and confirms the rollback, covers unavailable history and final SQL failure, and waits for both producer classes. | implemented |
| Fresh same-slug creation survives stale work, rejects Invoke before first confirmed publish, and restores serving after first confirmed publish | Retention carries the original history ID and pins the original directory. Index updates validate directory identity while serialized with mutation. Wire creation fencing and Go's durable confirmed pointer isolate reuse. Status verifies the observed version belongs to the app's creation. | Same-JVM real deletion and reuse, stale trace candidates before and after creation check, stale pack/history/usage inputs, old Invoke bodies and wire request, empty catalog before publish and normal routing afterward. `TestRetainedRunsIndexCommitOrdersWithDeletionAndReuse` checks index ordering. | implemented |
| Keep a prior creation's diagnostic data out of replacement reads while maintaining established subscriptions | Shared post-selection creation checks, exact-JVM activity cutoff and per-namespace replay cleanup preserve one-shot scope and ongoing scheduled authorization. | Real same-JVM cleanup rejects a paused former Manager pack read and excludes previous activity; `TestCloudLiveDiagnosticsDeletionClearsReplayWithoutClosingRelay` checks delayed activity, earlier cursors, an already open relay, new replay, and a sibling. | implemented |
| Preserve manual Save outcomes and use one shared delete operation | Direct cleanup uses confirmed-destination mapping. Previously admitted Save does not acquire a deletion hold. The service operation is the basis for the public REST, MCP, and management-page handoff in PR 2.4.14. | Same-JVM deletion covers an opened removed collection and an admitted Save arriving after recreation. `TestApplicationDeletionManualSaveAndRestart` verifies preceding Save admission behavior. [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md) | implemented |

## Active Project Guardrails

- The design lens has no active project-specific entries. The platform's lockstep contract applies to creation IDs and authenticated engine identity. Go, Java, and fixtures use the changed contract directly. The lock, compatibility version, and recorded trace contents are unchanged.
- One-shot REST, MCP, and browser reads share their creation checks. Long-lived subscription authorization retains the accepted scheduled policy. The local fixtures used an isolated PostgreSQL database, SQLite file, and disposable backing directories.

## Open Questions and Assumptions

- None for this ticket. The phase requires a fresh independent context after these fixes. Current V1 storage cleanup identifies the files and both SQLite histories. The scheduled subscription contract continues to follow the namespace while access checks pass.

## Verification Results

- FAIL as expected before the fixes — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletionWriterExitAfterUnavailablePublish|ApplicationLifecycleStatusFirstPublicationReplyLost)$'` — both unavailable exchanges stranded the unconfirmed writer and first-Publish active settings were empty.
- FAIL as expected with only the pack-list guard removed in a disposable Go source overlay — `go test -overlay <test-overlay> -count=1 -v ./internal/cloudbackend -run '^TestApplicationDeletionCleanupRealPinnedJava$'` — the old Manager received one published pack from the replacement after an actual pinned JVM deletion and recreation.
- FAIL as expected with only deletion's recent-activity cleanup undone in a separate disposable overlay — `go test -overlay <test-overlay> -count=1 -v ./internal/cloudbackend -run '^TestApplicationDeletionCleanupRealPinnedJava$'` — the replacement recent endpoint returned activity from the removed application.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|ApplicationWriter|NamespaceDrainRealPinnedJava|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration|PublishRealJavaIntegration|StageRealJavaIntegration|PublicationRecovery)'` — initial independent actual JVM review and configured PostgreSQL/SQLite evidence before review fixes. Both exact Kubernetes event variants used distinct actual Java fixture runs.
- PASS — `go test -count=1 ./internal/applicationclient ./internal/publicationpack ./internal/savedupload ./internal/cloudbackend` — all four packages with configured PostgreSQL and the verified pinned JVM after the transport/status fixes.
- PASS — `go test -count=1 ./internal/cloudbackend ./internal/traceanalysis -run 'Test.*(ApplicationDeletion|ApplicationLifecycle|NamespaceDrain|InvocationDocumentation|LiveDiagnostic|Retained|SavedUpload|Range|Promotion|PublishedPack|MCPApplication)'` — actual pinned cleanup, read and retention isolation, startup interruption, scoped diagnostic routes, and affected operation regressions after the review fixes.
- PASS — `go test -count=1 ./internal/applicationclient ./internal/live ./internal/cloudbackend -run 'Test.*(ActivityCursor|ApplicationDeletion|ApplicationLifecycle|NamespaceDrain|LiveDiag|LiveRelay|Retained|SavedUpload|InvocationDocumentation|EngineObserver)'` — deletion and scope integration after adding the exact activity boundary, plus authenticated cursor and relay regressions.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run '^Test(ApplicationDeletionCleanupRequiresWriterProof|ApplicationDeletionCleanupRealPinnedJava|ApplicationDeletionKubernetesWriterExit|CloudLiveDiagnosticsDeletionClearsReplayWithoutClosingRelay)$'` — final check of cursor failure and recovery, real reuse with delayed activity, same-Pod JVM exit, replacement, and open relay continuity.
- PASS — `go test ./internal/cloudbackend ./internal/applicationclient ./internal/live` — final affected packages without fixture configuration.
- PASS — `go test -race -count=1 ./internal/cloudbackend -run 'Test.*(ApplicationDeletion|ApplicationLifecycle|NamespaceDrain|Retention|SavedUpload|RetainedRunsIndexCommit|LiveDiag)'` — configured race run, including the real deletion cases.
- PASS — `go test -race -count=1 ./internal/applicationclient ./internal/live ./internal/cloudbackend -run 'Test.*(ActivityCursor|ApplicationDeletion|ApplicationLifecycle|NamespaceDrain|LiveDiag|LiveRelay|Retained|SavedUpload|InvocationDocumentation|EngineObserver|Retention)'` — configured race coverage of activity fencing, deletion, application status, and retention.
- PASS — `go test -count=1 ./internal/cloudbackend -run 'Test(CloudLiveRelayReloadAndOverflow|PostgresCloudLiveDiagnosticsPermissions)$'` — an initial run exposed an in-memory fixture lacking the current-creation lookup. After updating the fixture, scheduled permission checks and unrelated relays behaved as before.
- PASS — `go test -count=1 -v ./deploy/k3s` — local installer contract and storage fixtures, including isolated backend history and shared trace access. The installed storage semantics below are a separate check.
- PASS — `go test ./...` — module suite with the local materialization output held and restored. The first attempts discovered a disposable `.go` overlay as a package and the known local strict-input directory. The overlay was moved beneath a dot-prefixed directory and the strict-input output was restored after the successful retry.
- PASS — `go test -count=5 ./internal/cloudbackend -run 'TestNamespaceDrain' -skip 'RealPinnedJava'` — repeated observer checks.
- PASS — `go test -race -count=1 ./internal/cloudbackend -run '^TestCloudLiveRelayReloadAndOverflow$'` — focused relay fixture after adding the creation check.
- PASS — `mvn -o -B -ntp -Dmaven.repo.local=<prepared-repository> -Dloomspan.version=1.0.0-beta.10-SNAPSHOT -Dtest=EngineClientIdentityTest,NamespaceAdmissionsTest,PublicationGenerationTest,InvocationMultipartControllerTest,PublicationControllerTest,InvocationControllerTest surefire:test` — 33 tests, zero failures or skips, in the independently checked Java stage.
- PASS — `go run ./internal/buildtool framework-inputs verify` and `go run ./internal/buildtool framework-inputs version` — verified all 233 locked files at version `1.0.0-beta.10-SNAPSHOT`. A local ignored materialization output caused the first command attempt to reject the extra directory. The strict check passed while that exact directory was held in the workspace, and the original directory was restored and the hold path verified absent.
- PASS — Verified wrapper SHA-256 `facaa1447f144396eb6be42a87f12dffc3427162cd8df2aa374d82c715ecbe8f`, its single nested starter SHA-256 `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302` and pinned Framework `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The wrapper's build stage has byte-identical POM and Java source inputs. The review fixes are confined to Go, so the verified wrapper remains current.
- The first sandboxed test attempt reported fixture loopback and symlink privilege restrictions. Configured test commands were retried with narrow local-fixture escalation.

## Residual Risks and Optional Developer Checks

- PKI and Pod events in the local tests exercise the same parsers and identity boundaries. Positive Pod termination behavior on an installed K3s workload, two-node exclusive lock contention and release, same-directory atomic rename on the encrypted shared volume, and retained trace lookup after engine replacement await an installed environment under [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).
- Public owner Delete and lifecycle display are the [PR 2.4.14 handoff](../tickets/PR-2.4.14-delete-applications-through-cloud.md). Phase close owns integrated cross-interface deletion and subscription checks. The live AI companion walkthrough is external to this repository.

## Disposition

- `fixes-applied`
