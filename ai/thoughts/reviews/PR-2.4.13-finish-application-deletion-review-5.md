# Remove a drained application and release its slug — Code Review Cycle 5

## Scope and Repository State

Reviewed the cumulative ticket diff from `880a33a`, including tracked and untracked Go, Java, SQL, package, and contract inputs. Traced owner admission, engine Publish/Invoke/Restore, synchronized Pod evidence, proof, filesystem cleanup, SQLite and PostgreSQL ordering, and same-namespace reuse through their production callers. Reviewed namespace-scoped data access and stream replay around slug reuse. The pre-existing untracked `platform/web/debug.log` was preserved without opening it. No changes were staged or committed in this context.

## Findings

No actionable findings remain after the correction below.

## Findings Resolved in This Context

### [P2] Preserve the authenticated Invoke rejection message across the JVM fence

- Location `execution-engine/src/main/java/ai/loomspan/cloud/engine/EngineClientIdentityConfiguration.java:88`.
- Scenario — An Invoke exchange reaches a different JVM after Go selected its target. The filter rejected the request before invoking the skill with HTTP 503 and a plain-text explanation.
- Impact — Go correctly confirmed that the skill never started, but its JSON envelope reader discarded the specific reason, so REST and MCP returned the generic engine rejection. The existing contract calls for a JSON `message` from the wrapper. [Invoke responses](../future/execution-engine-api.md#invoke-responses)
- Evidence — The new `TestApplicationDeletionCleanupRealPinnedJava` assertion failed against the incoming exact wrapper. Its engine client received `InvokeRejected`, HTTP 503, and a nil message. The Java mTLS test now checks the Invoke JSON and Publish plain-text response bodies independently.
- Fix — Write expected-instance failures through the existing JSON `message` envelope for Invoke. Publish continues to use its plain-text diagnostic and mismatch header. The filter still rejects before application work.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Keep the slug reserved through final trace writes and a Console gap. Accept fresh matching drain or either confirmed exit path. | `application_deletion.go`, `application_deletion_worker.go`, `application_writers.go`, `pod_watch.go`, `namespace_drain.go`, Java `NamespaceAdmissions` and the mTLS witness filter. | Real final append via JDI with two populated apps, lost empty-Publish reply, fresh reconnect, and separate same-pod and replacement LIST/WATCH fixtures. The pinned drain producer separately holds work across generations and checks independence of another namespace. | Implemented |
| Directly clean all three roots, dependent rows and both history tables, preserving sibling bytes and history. Fail closed on interrupted or failed cleanup. | Root-confined `os.Root` removal, creation recheck, producer references, SQLite transaction, final UUID-conditional PostgreSQL release and cascades. | Direct file and history comparisons, missing trace directory and invalid quota, filesystem and database failure injection, transactional SQLite rollback, no startup retry with the original JVM still alive, operator event assertions. | Implemented |
| Protect the new application during reuse and retain the accepted manual Save outcomes. | Creation checks in Invoke, reads, retained indexes, and usage acceptance. Trace retention uses pinned handles. Fresh status and catalog require this creation's durable publication state. | Real same-JVM recreation, late signed-user and integration Invoke, stale pack/trace/history and quota observations, paused manual saves, first new publication, and restored routing/catalog. | Implemented |
| Preserve live replay scope and the existing subscription contract. | The authenticated probe samples the scoped replay tail after ingress and Framework drain. Replay clear and stale-upstream filtering retain existing relay cursor sequence. | `TestCloudLiveDiagnosticsDeletionClearsReplayWithoutClosingRelay`, retained-index ordering, authenticated wire tests and same-JVM recent-activity assertions. Integrated subscription permission checks across recreation belong to PR 2.4.15. | Implemented |
| Use the shared authorized owner operation across Full Cloud. | `RuntimeState.DeleteApplication` owns admission and kicks off one backend operation. | Signed owner admission, Manager rejection, REST/MCP Invoke behavior during deletion, and existing browser regressions. PR 2.4.14 wires owner Delete and persisted lifecycle through REST, MCP, and the browser. | Implemented for this ticket |

The interface handoffs follow the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces), [owner interface ticket](../tickets/PR-2.4.14-delete-applications-through-cloud.md), and [phase-close ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The wrapper, Go clients and fixtures use the same creation and JVM identity contract. The exact Framework pin and Console compatibility version are unchanged. The correction forwards the wrapper diagnostic without transforming recorded prompts or trace data.

## Open Questions and Assumptions

- No product decision remains. If the original writer cannot be proven, or Go restarts after admission, the row retains `Deleting` and reserves the slug. Already admitted manual saves follow their documented save-time outcomes. [Deletion lifecycle](../future/go-backend-roadmap.md#application-permissions) · [Manual save](../future/roadmap.md#opening-a-trace-file)

## Verification Results

- EXPECTED FAIL — `go test -count=1 -v ./internal/cloudbackend -run '^TestApplicationDeletionCleanupRealPinnedJava$'` on the incoming wrapper with signed PostgreSQL/SQLite fixtures. The new assertion found a nil message on the authenticated 503 response.
- PASS — `mvn -o -B -ntp -f (Join-Path $stage pom.xml) "-Dmaven.repo.local=$($handoff.mavenRepository)" "-Dloomspan.version=$($handoff.frameworkVersion)" clean verify` through the byte-checked disposable wrapper recipe. Java 21 ran 78 tests without failures or skips. Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, starter SHA-256 `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302`, wrapper SHA-256 `fb51afa45cdbe23e5a7e9240a4832b9ad05e3b8cfcb71510b07fe00a696a5e77`. The embedded starter hash matched the installed immutable-pinned artifact. The refreshed ignored receipt `platform/build/pr-2.4.13-handoff.json` identifies the wrapper and offline recipe.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test.*(Deletion|DeleteApplication|NamespaceDrain|PinnedJava|SavedUpload|RetentionPass|LiveDiagnostic|RetainedRun|PublicationDispatch|ApplicationStatus)'` on the incoming wrapper with signed PostgreSQL/SQLite fixtures. All selected current-wrapper cases ran. The historical pre-drain fixture skipped for the reason below. The initial sandbox attempt could not reach loopback PostgreSQL. The same command passed with host fixture access.
- PASS — `go test -count=5 ./internal/cloudbackend -run 'TestNamespaceDrain|TestCloudLiveDiagnosticsDeletionClearsReplayWithoutClosingRelay|TestRetainedRunsIndexCommitOrdersWithDeletionAndReuse' -skip 'RealPinnedJava|PinnedBaselineMissingField'`.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test.*(ApplicationDeletion|NamespaceDrain|WriterAttribution|Retention|SavedUpload|CloudLiveDiagnosticsDeletion|RetainedRunsIndexCommit)' -skip '^TestNamespaceDrainPinnedBaselineMissingField$'` with the final wrapper, disposable PostgreSQL and SQLite, GCC and `CGO_ENABLED=1`. The exact-JVM drain and Invoke diagnostic regression, both confirmed-exit paths, Go restart, failure injection, retention reuse, and replay/index checks passed without race reports.
- FAIL, corrected by focused rerun — `go test -count=1 -v ./... -skip '^TestNamespaceDrainPinnedBaselineMissingField$'` with the final wrapper and disposable PostgreSQL/SQLite. The configured `cloudbackend` package passed in 312.782 seconds, including real Stage, Publish, Restart, JSON/multipart Invoke, retained runs, and deletion. All other executed packages passed except the buildtool path check described below. The suite skipped optional configured issuer OAuth, the optional quotas Chromium fixture, slow outbound deadline fixtures and host-inapplicable macOS and open-lock replacement checks.
- PASS — `go run ./internal/buildtool framework-inputs verify` and `go run ./internal/buildtool verify`. Strict verification matched all 233 files. The script checked both literal paths and rejected reparse points before holding `.framework-inputs/target` at an unused workspace sibling. It restored the original directory in `finally` and verified the hold was absent. Offline build verification included the standard Go suite and 683 frontend tests.
- PASS — `go test -count=1 ./internal/buildtool` with the same guarded hold and verified restoration. The configured module run initially found the ignored Framework target during strict version-mismatch validation. The uncached rerun of the affected package passed with the correct input tree visible.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts --workers=1` with pinned Node/npm and prepared Chromium. Seven passed.
- PASS — `git -c core.safecrlf=false diff --check 880a33a`. `gofmt -l` showed no formatting differences across tracked and untracked changed Go files.
- NOT RUN — `go test -count=1 -v ./internal/cloudbackend -run '^TestNamespaceDrainPinnedBaselineMissingField$'`. The historical exact wrapper's receipt is present and its binary is absent. Current positive producer behavior, rejection of missing drain fields, and creation fencing have independent executable coverage.

## Residual Risks and Optional Developer Checks

- Installed K3s proof, cross-node lock contention and release, installed encrypted-volume same-directory atomic rename, access mounts, and retained lookup after engine replacement remain with PR 2.4.15. The local fixtures verify authenticated Pod event parsing and real JVM interruption. The external test suite owns the live companion demonstration. [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Disposition

- `fixes-applied`. A fresh independent review context must assess the resulting change.
