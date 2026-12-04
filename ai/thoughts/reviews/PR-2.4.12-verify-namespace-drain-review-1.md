# PR 2.4.12 Code Review — Cycle 1

## Scope and Repository State

Reviewed the Cloud diff from `a747456a065f9cefa0ec79cc1ceb64c16f17f1e2`, including unstaged and ticket-owned untracked files, and the independent Framework diff from `982497f6868dc3a2b5e12346116fca16b028afc0` to `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The Framework candidate was clean. Cloud's unrelated untracked `platform/web/debug.log` was preserved unopened. Review included the ticket, research, implementation and test plans, the build recipe and receipt, the governing contracts, and the downstream tickets.

Traced Framework admission through generation capture, physical completion of child work, the final append and rename or immediate unlink, and the two paths to deferred unlink. The generation monitor orders admission and publication with snapshot assembly. The synchronous owner covers finalization until the deferred mutation hold is installed. The expiry callback and last reader retain that hold until their unlink returns. Shutdown cancels unclaimed mutation and cannot release a hold for a claimed unlink that is still running. This preserves the previous generation's independently timed resource retirement.

Traced Go from the synchronized Pod watch and authenticated Console session to dispatch registration, a bounded fresh probe, and revalidation under the observer lock. The gate binds the first exact namespace and empty-pack version even while drain is false. A later refresh must match the bound generation and must come from the captured Pod UID and JVM. The Kubernetes branch latches the marker for the captured identity from the exact engine container's terminal state, including a terminal `DELETED` before the old routing entry is dropped. The engine writes the marker from the active Framework runtime before authenticated management traffic can pass when the mount is configured. The existing mTLS and Console key checks still govern engine access. [Drain and identity contracts](../future/execution-engine-api.md#pod-and-jvm-identity) · [Kubelet v1.34.3 mount and termination-message handling](https://github.com/kubernetes/kubernetes/blob/v1.34.3/pkg/kubelet/kuberuntime/kuberuntime_container.go#L435-L565)

## Findings

No actionable findings.

## Findings Resolved in This Context

None. Review made no changes to implementation artifacts.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| The consumed Framework reports the required boolean for the active namespace generation and the authenticated JVM. | Framework `SkillGenerationManager.namespaceSnapshots`, `ObservabilityRestController` and `ObservabilityDtos.NamespaceStatus`. Cloud computes the same POM and fixture lock from the exact candidate. | Generated REST fixture byte comparison, baseline direct-JAR check, exact archive comparison and nested starter digest, and raw authenticated JSON from the running candidate. | Implemented |
| An admitted call two generations behind prevents drain before registration and through final trace IO. Another namespace stays active. | Root and child ownership plus deferred mutation accounting in `SkillGenerationManager` and `ScheduledCompletionGraceRetention`. | `TestNamespaceDrainRealPinnedJava` uses constructor and NDJSON writer debugger barriers and confirms the same-directory rename and original invocation result. Framework tests cover physical child completion, immediate removal, deferred expiry and last-reader unlink. | Implemented |
| A fresh matching true after reconnect clears the gate. Cached snapshots, malformed or false values, wrong identity, wrong generation or publication, and authority changes during refresh do not. | `namespace_drain.go`, `engine_observation.go` and the required boolean decoder in `applicationclient/instance.go`. | Authenticated Go fixtures exercise rejected inputs, a watch/session change during refresh, and a new request on the same JVM after reconnect. The pinned Java test independently witnesses that reconnect against Framework. | Implemented |
| Same-Pod restart and Pod replacement have separate positive exit evidence. Terminating, disappearance, stale container binding and replacement alone cannot clear the gate. | `EngineClientIdentityConfiguration.java`, K3s `engine.yaml` and Go `pod_watch.go` and `engine_observation.go`. | Actual HTTP LIST/WATCH fixture covers `lastState.terminated`, the terminal relist, old-UID terminal `DELETED`, replacement-only relist, and the stale first-bind race. Pinned wrapper verifies the written instance marker and fail-closed behavior for an absent mount. | Implemented locally |
| Keep the compatibility release and the shared Console wire contract. | Same `1.0.0-beta.10-SNAPSHOT` coordinate, required REST alias and MCP structured and text fields, and TypeScript instance shape. The browser continues to consume the shared private engine status in both Console profiles. | Go REST and MCP schema and round-trip tests, producer fixture check and both browser profiles. MCP tools-list response is 26,609 bytes, within the existing 26 KiB ceiling. | Implemented |
| The gate is a shared internal dependency of the eventual Full Cloud deletion operation. | No cleanup runs in the gate. Positive drain or exit is returned to its single caller. Worker cleanup and owner entry points are assigned to the next tickets. | Packaged test verifies the Deleting row and ZIPs survive while the gate is pending. Physical cleanup and slug reuse are verified downstream. | Implemented for this ticket |

The downstream worker must register against the actual old writing JVM and use a never-reused version for its single empty-pack dispatch. The test does this on the captured authenticated writer. The state remains pending if the watcher loses the only terminal evidence and no fresh drain can be obtained. Owner-visible behavior is governed by the shared lifecycle contract. [Go deletion contract](../future/go-backend-roadmap.md#application-permissions) · [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Worker and cleanup](../tickets/PR-2.4.13-finish-application-deletion.md) · [Owner interfaces](../tickets/PR-2.4.14-delete-applications-through-cloud.md)

## Active Project Guardrails

- The Cloud design lens records no active guardrails. Cloud and Framework repository rules on prompt and data fidelity were preserved. The wire change adds only lifecycle metadata and does not alter recorded diagnostic content or authentication scope.
- The current development wire contract moves together without a shim or release change. No Framework Java allowlisted API type changed. The public surface architecture test passed.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `mvn -o -B -ntp "-Dmaven.repo.local=$repo" test '-Dtest=NamespacePublicationObservationIntegrationTest,SkillGenerationManagerTest,FrameworkExecutionLifecycleTest,ScheduledCompletionGraceRetentionTest,LoomspanPublicSurfaceArchitectureTest,ConsoleRestFixtureCorpusTest,ObservabilityArtifactIntegrationTest' '-DfailIfNoTests=true'` — 82 Framework tests, zero failures or skips, from the exact source candidate with the prepared offline cache. The first restricted run failed during Mockito agent initialization. The approved retry passed.
- PASS — `git --no-replace-objects -C $source archive --format=tar "--output=$reviewArchive" $commit pom.xml .mvn src ai/scripts/install-jslt.ps1 third-party/jslt` — independently generated archive matched the build archive byte for byte. The POM matched the lock and all 34 wrapper build inputs matched Cloud sources. The sole embedded starter matched the independent installed starter's SHA-256 `9f2dce48076d8dc611868f0a39ab4a919811b9433f6af1ecc2997a736bd87302`. The wrapper SHA-256 was `81b7a238bf8acccc2bb141e8b6ff1478086723c3aa60043138e7500acb337362`.
- PASS — `go run ./internal/buildtool framework-inputs verify` — verified all 233 materialized inputs from the exact lock commit. The existing ignored target was held aside at a checked path, restored, and verified after the strict run. A separate `framework-inputs version` call with that ignored target present reported the expected strict-input error.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run '^TestNamespaceDrainPinnedBaselineMissingField$'` — direct launch of the digest-checked baseline installed its publication and emitted its generation, with the drain boolean absent.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(NamespaceDrainRealPinnedJava|ApplicationDeletionFinalTraceWriteRealJava|StageRealJavaIntegration|InvokeRealJavaIntegration|PublishRealJavaIntegration|PublicationRecovery)'` — 12 top-level configured tests passed with no skips, including the exact packaged producer witness and the invalid mount case. The restricted run could not reach the disposable loopback database. The approved retry passed against the same wrapper.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend -run 'Test.*(Pod|EngineObservation|NamespaceDrain)' -skip 'RealPinnedJava'` — Go watch, reconnect, stale binding and both affirmed exit paths passed with the race detector. The baseline wrapper was verified in its separate opt-in run.
- PASS — `go test -count=1 ./internal/applicationclient ./internal/cloudbackend ./internal/observability ./internal/mcpadapter ./deploy/k3s` — passed wire, schema, observation and installer package checks. The configured Java and SQL cases were exercised explicitly above.
- PASS — `go test ./...` — full standard Cloud Go suite passed in the byte-checked isolated copy, with configured cases separately run against the verified wrapper and disposable database as recorded above.
- PASS — `go run ./internal/buildtool verify` — offline verification in the byte-checked isolated copy passed the pinned toolchain check, TypeScript typecheck, 683 frontend tests, production asset build and Go tests with the embedded assets.
- PASS — `npm --prefix web run test:e2e -- --config playwright.pr2412.config.ts --workers=1 cloud-applications.spec.ts cloud-saved-uploads.spec.ts namespace-publications.spec.ts local-saved-uploads.spec.ts` — all 18 tests passed using installed Chrome in the isolated Cloud copy. All 40 changed platform inputs were byte-checked against the reviewed checkout.
- PASS — `gofmt -l` on changed Go paths, `git -c core.safecrlf=false diff --check a747456` in Cloud, and `git diff --check 982497f6868dc3a2b5e12346116fca16b028afc0 HEAD` in Framework.
- NOT RUN — full Framework Maven suite in this review context. The focused source suite directly exercises the changed ownership, runtime REST endpoint, saved artifact behavior, fixture and architecture boundaries. The packaged candidate supplied a separate integration run. The implementation testing plan records the earlier full-suite result.

## Residual Risks and Optional Developer Checks

- Verify the deployed termination mount for the non-root Java UID and both observed K3s exit sequences in an operator-designated environment. The local checks used the real Java marker writer with a temporary file and actual Go LIST/WATCH parsing against disposable fixtures. Installed volume atomic rename, cross-node locking, retained lookup after replacement, and the live companion walkthrough remain phase-close checks. [Phase-close verification](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
- Actual file and history cleanup, slug reuse and owner-facing behavior remain with PR 2.4.13 and PR 2.4.14. [Worker and cleanup](../tickets/PR-2.4.13-finish-application-deletion.md) · [Owner interfaces](../tickets/PR-2.4.14-delete-applications-through-cloud.md)

## Disposition

`clean`
