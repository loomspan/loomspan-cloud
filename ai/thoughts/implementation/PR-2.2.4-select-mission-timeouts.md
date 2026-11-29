# PR 2.2.4 implementation and verification

## Timeout policy

Cloud reads `startup.mission-timeout-default` and `startup.mission-timeout-maximum` independently. The defaults are `60s` and `120s`. An invalid setting leaves the process unready while it rereads the configuration. A ready process keeps both values through reload.

The Manager settings PUT persists a nullable duration in PostgreSQL. It accepts a positive duration strictly below the current maximum or an explicit null. A saved override survives a lower maximum, and preparation caps its effective value at that maximum. Stage, Publish admission, and the Publish exchange use the same policy rules. An accepted Publish holds one settings snapshot through Validate and Publish.

Go uses integral seconds, milliseconds, or nanoseconds in the Spring request. This preserves compound and fractional input exactly within Go's nanosecond resolution. Framework enforces the captured duration at nanosecond precision and saturates oversized durations at the clock boundary. It reports exact decimal seconds from the same generation as the version, generation ID, and trace policy. The maintained Console validates the wire format without converting it to Go's smaller duration type. The Go status projection shows the saved selection and effective timeout even if the authenticated fresh read cannot supply an active duration.

## Framework candidate and build

The Framework candidate is commit `f7644166cbd4495f5ff33171f8180bfd2e109424` relative to base `4046cbcf5fb00df8967381706585336221b0aefc`. The detached worktree is `execution-engine/target/pr224-framework-worktree`. Its commit contains the production snapshot, producer tests, and regenerated instance fixture. The sibling Framework main checkout still has its six pre-existing unstaged documentation deletions.

The compatibility version remains `1.0.0-beta.10-SNAPSHOT`. The Cloud lock changes only the commit and instance fixture digest. After candidate lock generation, Cloud materialized and verified all 232 files. The maintained Console's REST, MCP, and browser model receive the added field. The historical Framework Console passed its existing consumer checks against the corpus with its source unchanged.

The verified local build is `execution-engine/target/pr224-reviewed-pin/engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar`. Its adjacent `test-classes` and `pinned-framework.json` support real Java and deployed fixture runs. The exact candidate commit is available in the sibling repository's Git object store.

| Build evidence | SHA-256 |
| --- | --- |
| Wrapper | `7b1088c59e2fbb1608d3ea5796e676fd1aba731c0b795d2b27f8d645e0d77878` |
| Fresh starter and embedded starter | `0f3f14ad30360265140c524f9c211c109b6bc5c8ae5771ab56212a85eb56e26b` |
| Embedded cached pinned JSLT | `d21ca4fa8e216d8be2f292b12d8ce50cee16a1419b9af5eeeb12025ed623f5b8` |

The offline reactor exports `pom.xml`, `.mvn`, `src` and both corpora via `git archive` from the exact locked commit, then copies the current wrapper POM and source. It reuses the verified file-only Maven cache and settings in `execution-engine/target/pr215-offline-pin`. Running the candidate reactor with Java 21 built a fresh starter, compared the exact embedded bytes against the starter, and checked its POM against the lock. The wrapper did not reuse an old starter JAR.

## Acceptance evidence

| Criterion | Evidence |
| --- | --- |
| Exact pin preflight | The real `Fixture.preflight()` read the commit from Cloud's lock and emitted that commit for the packaged wrapper. The preflight driver copied the same wrapper and fixture classes with a stale commit in the provenance. It rejected the copy with `wrapper pin provenance differs` before creating a build context or starting a cluster. |
| Startup pair, edits, cap and observation | `TestMissionTimeoutStartupConfig`, `TestApplicationMissionTimeoutREST`, `TestMissionTimeoutSelectionPreservesCappedOverride`, `TestPostgresMigrationIntegration` and `TestEngineObservationReconnectAndRefresh` exercise YAML defaults and errors, signed Manager auth and validation, durable nullable overrides, cap without rewriting the selection, and fresh versus unavailable observations. |
| Effective Validate and Publish, saved versus active, admitted timeout | `TestPublishCapturedInputsIntegration` checks the exact wire settings at Stage, fresh Validate and Publish, including an edit while Validate is in flight. `TestPublishRealJavaIntegration` binds `1m10.125000001s` and observes `70.125000001s` before any invocation. Clearing returns the saved selection to inheritance while the original generation keeps its timeout. The Java `InvocationCutoverTest` holds an admitted old-generation call longer than the replacement's new timeout, while new and in-transit calls use the replacement. |
| Same process startup recovery | `TestMissionTimeoutStartupRecoversOnSameListener` sees unready status and a field-specific log without a database attempt, corrects the file, then observes readiness on the original listener. `TestConfigReloadPublishesOneSnapshot` also verifies that later reloads preserve initialized timeout settings. |

The required MCP property added 52 bytes to discovery. Condensing the existing trace-tool description preserved the documented 26 KiB ceiling, the accounting-scope guidance, and all schema constraints. The refreshed discovery snapshot measures 26,622 bytes.

## Verification

| Command | Observed result |
| --- | --- |
| `go -C platform test ./internal/cloudconfig -run '^TestMissionTimeoutStartupConfig$' -count=1` | Failed on baseline with `startup: unknown field at line 2`, the expected red test. |
| `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run 'MissionTimeout\|TestEngineObservationReconnectAndRefresh\|TestConfigReloadPublishesOneSnapshot\|TestPublishCapturedInputsIntegration\|TestPublishRealJavaIntegration\|TestPostgresStagingIntegration\|TestPostgresMigrationIntegration' -count=1 -v` | Passed with the disposable PostgreSQL and freshly pinned Java wrapper. |
| `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=MissionLifecycleTest,PublicationControllerTest,PublicationGenerationTest,InvocationCutoverTest,ConsoleRestFixtureCorpusTest,SkillGenerationManagerTest,ObservabilityRestIntegrationTest,LoomspanPublicSurfaceArchitectureTest' '-Dsurefire.failIfNoSpecifiedTests=false' verify` | Passed 63 Framework and 13 wrapper tests. Produced the pinned engine. |
| `go -C platform run ./internal/buildtool framework-inputs verify` and `go -C platform run ./internal/buildtool framework-inputs version` | Passed for all 232 input files and the existing compatibility version. |
| `python -I execution-engine/target/pr224-reviewed-pin/preflight.py` | Passed matching and stale provenance cases. Uses only cached local Docker image metadata, checked manifests, temporary files, and local Go builds. |
| `go test ./internal/applicationclient ./internal/observability ./internal/mcpadapter -count=1` in the detached historical Framework Console | Passed the historical consumers against the new producer fixture. |
| `go -C platform run ./internal/buildtool verify` | Passed typecheck, 612 frontend tests, UI build and Go tests with pinned Node `24.18.0`, npm `12.0.2`, offline npm cache, disposable PostgreSQL and the initial candidate's pinned Java wrapper. The replacement keeps the frontend source identical. |
| `go -C platform test ./... -count=1` | Passed the uncached full Go suite with disposable PostgreSQL and the rebuilt pinned Java wrapper. |
| `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts` | Passed with the current Go Console executable and the cached Chromium browser. |
| `go -C platform test ./internal/cloudbackend -run '^TestPublishRealJavaIntegration$' -count=1` | Passed the final nanosecond-precision wire and authenticated snapshot assertions. |

## Handoff

- PR 2.2.5 consumes `RuntimeState.Startup.MissionTimeout.Maximum` for installation transport budgets. PR 2.2.4 applies the generation policy only.
- PR 2.2.6 can reuse `stagingOperations.validateConfiguredNames` for explicit revalidation. PR 2.2.8 gets immutable policy in the store that accepts the current publication. PR 2.2.9 can reuse `effectivePublicationSettings` with the installed policy during restore.
- PR 2.2.10 uses `freshNamespacePublication` and `applicationMissionTimeoutStatus` in the Manager status route. The one fresh row is also suitable for active trace policy and publication facts.
- PR 2.2.12 owns deployed ingress verification. Use the fresh candidate wrapper, its sibling fixture classes and provenance, and the lock-derived preflight.
