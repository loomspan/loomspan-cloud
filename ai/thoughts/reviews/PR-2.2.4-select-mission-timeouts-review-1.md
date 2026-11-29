# PR 2.2.4 Code Review — Cycle 1

## Scope and Repository State

Reviewed Cloud `1348a74` through its tracked and untracked ticket work and the detached Framework `4046cbc..9d59776` candidate. The Cloud scope includes startup configuration, signed Manager settings, PostgreSQL migration, publication capture, engine observation, Console contracts and fixtures, and pin preflight. The Framework scope includes the generation snapshot, its authenticated producer, and test corpus. Sibling Framework `main` still has its six unrelated documentation deletions.

## Findings

### [P2] Enforce the captured timeout at nanosecond precision

- Location — Framework `src/main/java/ai/loomspan/internal/core/MissionLifecycle.java:103`.
- Scenario and impact — Cloud accepts and sends `123456ns` as a positive override. Framework publishes that duration and reports it in the snapshot, but mission admission converts through `Duration.toMillis()`. This gives the mission a zero execution budget. Larger fractional durations also lose their sub-millisecond component.
- Evidence — The lifecycle regression set a `123,456ns` budget on a controlled monotonic clock. After 20ns, the original candidate reported zero time remaining instead of `123,436ns`.
- Fix — Convert directly to nanoseconds while retaining saturation if conversion exceeds the clock's range. The regression also preserves verification for elapsed time across clock wrap and saturation for an oversized timeout.

### [P2] Preserve Framework timeout values outside Go's duration range

- Location — `platform/internal/applicationclient/instance.go:65`.
- Scenario and impact — Framework can use durations larger than a signed nanosecond integer because the runtime saturates deadline conversion. Its authenticated producer emits the full value in decimal seconds. The new Go decoder parsed that display value into `time.Duration`, so one valid namespace row made the entire Console target unavailable.
- Evidence — The snapshot test passed `9223372036854775807.999999999s`, the positive maximum representable Java `Duration`. The original decoder rejected the instance.
- Fix — Validate the producer's positive decimal-seconds format directly and preserve the value as a string. An ordinary nanosecond value and the standalone upper bound both round-trip. The engine contract documents the producer's `s` suffix.

## Findings Resolved in This Context

Both findings are fixed. The detached Framework candidate is now `f7644166cbd4495f5ff33171f8180bfd2e109424`, with the same ticket subject and baseline parent. Re-exported the tracked source from that commit, rebuilt the pinned wrapper, regenerated the Cloud lock, and materialized the pinned inputs. The referenced fixture bytes and compatibility version remained identical between candidates. The handoff identifies the replacement wrapper and verified provenance.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Match the exact local pin and reject a stale build before cluster actions | `framework-inputs.lock` names the detached commit. `verify.py:141` uses the lock in provenance and the input event. | Real preflight emitted the replacement commit and rejected the stale commit copy before context creation. The input verifier checked all 232 files. | Implemented |
| Resolve independent startup defaults and validate the default and maximum pair | `cloudconfig/decode.go:110` resolves both values and reports invalid settings. Reload replaces the reloadable snapshot while keeping the initialized startup policy. | `TestMissionTimeoutStartupConfig`, `TestMissionTimeoutStartupRecoversOnSameListener`, and `TestConfigReloadPublishesOneSnapshot` cover omission, invalid inputs, same-process recovery, and reload behavior. | Implemented |
| Save, reject, clear and cap an override | `application_settings_rest.go:55` authorizes the Manager before decoding. `application_settings.go:39` validates the duration and updates the still-owned, writable row in its transaction. Migration 7 preserves null inheritance. | Signed REST and native PostgreSQL tests verify denied access, invalid edits preserving data, strict maximum, clear, Deleting, database failure and durable state. The cap test distinguishes selection from effective duration. | Implemented |
| Apply effective settings, report a fresh active value, and retain admitted deadlines | Stage and publication admission apply the same policy. `SkillGenerationManager.namespaceSnapshots` captures IDs and timeout from a single generation. `engine_observation.go:130` rechecks eligibility and JVM identity around its authenticated refresh. | Capture tests inspect Stage Validate, Publish Validate, and Publish metadata and exercise a mid-attempt saved edit. Real Java reports the fractional timeout before the first invocation and after clearing the saved override. The observation test rejects stale and disconnected evidence. The Java cutover and lifecycle tests cover admitted deadlines and precise conversion. | Implemented |
| Update the maintained Console and Framework producer together | The instance decoder, MCP output, TypeScript type, and Framework JSON fixture all describe the timeout. The existing Console version is `1.0.0-beta.10-SNAPSHOT`. | Pinned Framework producer and architecture checks, the historical Console's fixture consumers, Cloud Console verify, and the namespace browser scenario pass. | Implemented |

## Active Project Guardrails

The design lens has no active entries. Authentication, access rules, and source diagnostic handling are preserved. Framework's architecture test passed for the producer and lifecycle changes. The timeout field preserves its serialized value across the Console boundary.

## Open Questions and Assumptions

None. PR 2.2.5 owns installed Invoke transport budgets. PR 2.2.10 owns wiring the shared projection into the Manager status route. PR 2.2.12 owns the deployed ingress walkthrough.

## Verification Results

- FAIL — `go -C platform test ./internal/applicationclient -run '^TestInstancePreservesNamespacePublicationIdentity$' -count=1` before the fix. The valid oversized standalone timeout made the instance unavailable.
- FAIL — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl framework '-Dtest=MissionLifecycleTest#executionDurationConversionSaturatesAndMonotonicElapsedHandlesClockWrap' test` before the fix. The positive sub-millisecond budget became zero.
- PASS — `go -C platform test ./internal/applicationclient -run '^TestInstancePreservesNamespacePublicationIdentity$' -count=1` after the decoder fix.
- PASS — `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run 'MissionTimeout|TestEngineObservationReconnectAndRefresh|TestConfigReloadPublishesOneSnapshot|TestPublishCapturedInputsIntegration|TestPublishRealJavaIntegration|TestPostgresMigrationIntegration' -count=1 -v` with the first candidate and disposable PostgreSQL.
- PASS — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=MissionLifecycleTest,PublicationControllerTest,PublicationGenerationTest,InvocationCutoverTest,ConsoleRestFixtureCorpusTest,SkillGenerationManagerTest,ObservabilityRestIntegrationTest,LoomspanPublicSurfaceArchitectureTest' '-Dsurefire.failIfNoSpecifiedTests=false' verify` on the replacement pin. The reactor passed 63 Framework tests and 13 wrapper tests.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` after materializing the replacement. All 232 inputs verified.
- PASS — `python -I execution-engine/target/pr224-reviewed-pin/preflight.py`. The matching wrapper passed and stale provenance failed before cluster actions.
- PASS — `go -C platform run ./internal/buildtool verify` on the initial candidate. Typecheck, 612 browser unit tests, asset build, and Go checks passed. The frontend source is identical on the replacement.
- PASS — `go -C platform test ./... -count=1` on the replacement with disposable PostgreSQL and its pinned Java wrapper.
- PASS — `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts` with the Console rebuilt after the decoder fix.
- PASS — `go test ./internal/applicationclient ./internal/observability ./internal/mcpadapter -count=1` in the historical Framework Console. The two Framework candidates contain the same instance fixture.
- PASS — `git diff --check` in Cloud and `git -C execution-engine/target/pr224-framework-worktree diff --check 4046cbc..HEAD` for Framework.

## Residual Risks and Optional Developer Checks

No optional checks for this ticket. Deployed ingress verification remains with PR 2.2.12.

## Disposition

`fixes-applied`. A fresh independent review must assess the new decoder, precise deadline conversion, and replacement Framework pin.
