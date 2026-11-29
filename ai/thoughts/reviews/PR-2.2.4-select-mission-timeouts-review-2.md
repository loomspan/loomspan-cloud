# PR 2.2.4 code review — Cycle 2

## Scope and Repository State

Reviewed the Cloud working tree against `1348a74c8275711c4de4e23267958e4b4392dfb1` and the detached Framework candidate `f7644166cbd4495f5ff33171f8180bfd2e109424` against `4046cbcf5fb00df8967381706585336221b0aefc`. The Cloud scope includes the untracked migration, plans, research and implementation handoff. The detached Framework worktree is clean. Sibling Framework main still points to its baseline and has its six pre-existing unstaged documentation deletions.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Independently default startup settings, reject invalid pairs and recover on the same process | `platform/internal/cloudconfig/decode.go:110` validates the pair before any database attempt. The initialized policy reaches the staging and publication stores through `platform/internal/cloudbackend/startup.go`. Reload updates reloadable settings on a copy of that state. | `TestMissionTimeoutStartupConfig`, `TestMissionTimeoutStartupRecoversOnSameListener` and `TestConfigReloadPublishesOneSnapshot` | Implemented |
| Authorized override edits, inheritance and capping | `platform/internal/cloudbackend/application_settings_rest.go` requires the field and distinguishes null from omission. `platform/internal/cloudbackend/application_settings.go:39` checks the installed maximum and writes under the owned application lock. Migration 7 accepts null and protects positive stored values independently of a running installation. | `TestApplicationMissionTimeoutREST`, `TestMissionTimeoutSelectionPreservesCappedOverride` and `TestPostgresMigrationIntegration` | Implemented |
| Captured settings, real generation admission and exact observed duration | `platform/internal/cloudbackend/validation.go:37` encodes exact integral units for Spring. Publish uses the settings snapshot captured under the application lock. Framework `SkillGenerationManager.java:142` captures duration with the generation's identity and other settings, while `MissionLifecycle.java:103` uses nanoseconds for the execution budget. `platform/internal/applicationclient/instance.go:44` keeps decimal seconds as a string throughout the Framework duration range. | `TestPublishCapturedInputsIntegration` and `TestPublishRealJavaIntegration` cover Validate, Publish and saved versus active behavior. Framework's mission lifecycle, snapshot producer and publication cutover tests cover the admitted deadline and synchronized generation facts. | Implemented |
| Fresh active evidence, unknown when unavailable | `platform/internal/cloudbackend/engine_observation.go:130` refreshes the eligible pod/JVM and rechecks placement. The shared projection copies the exact namespace row's duration into `active` when present. | `TestEngineObservationReconnectAndRefresh` and `TestPublishRealJavaIntegration` | Implemented |
| Exact input pin, unchanged version and preflight provenance | `platform/framework-inputs.lock` changes the commit and the Framework instance fixture digest. `platform/deploy/k3s/phase1-acceptance/verify.py:123` checks and reports the lock commit while retaining version and package hash checks. | Lock materialization verification, archive-byte comparison and matching/stale preflight with the exact rebuilt JAR | Implemented |

The maintained Console's REST alias, MCP schema and browser type carry the updated snapshot field. The legacy Framework Console reader tests pass against the same producer corpus. Public Manager status wiring remains assigned to PR 2.2.10, and transport rollout remains assigned to PR 2.2.5.

## Active Project Guardrails

None recorded in the design lens. Repository access and diagnostic fidelity rules are satisfied. The settings route uses the existing Manager authority, and the snapshot uses the authenticated engine instance path. The Framework compatibility version remains `1.0.0-beta.10-SNAPSHOT` and the Framework public API architecture check passes.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run 'MissionTimeout|TestEngineObservationReconnectAndRefresh|TestConfigReloadPublishesOneSnapshot|TestPublishCapturedInputsIntegration|TestPublishRealJavaIntegration|TestPostgresStagingIntegration|TestPostgresMigrationIntegration' -count=1` with disposable PostgreSQL and the pinned Java engine.
- PASS — `go -C platform test ./... -count=1` with the same disposable integration dependencies.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` verified all 232 pinned files. A separate archive comparison verified the exact bytes of 998 offline Framework reactor source and corpus files, including the POM against the detached commit.
- PASS — `python -I execution-engine/target/pr224-reviewed-pin/preflight.py` reported the locked commit for the rebuilt wrapper and rejected stale provenance before any node or image build.
- PASS — `go test ./internal/applicationclient ./internal/observability ./internal/mcpadapter -count=1` in the detached Framework Console module.
- PASS — `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts` with cached Chromium.
- PASS — `git diff --check` for Cloud and `git diff --check 4046cbc..HEAD` in the detached Framework worktree.
- PASS — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=MissionLifecycleTest,PublicationControllerTest,PublicationGenerationTest,InvocationCutoverTest,ConsoleRestFixtureCorpusTest,SkillGenerationManagerTest,ObservabilityRestIntegrationTest,LoomspanPublicSurfaceArchitectureTest' '-Dsurefire.failIfNoSpecifiedTests=false' test` passed 63 Framework and 13 wrapper tests using the offline reactor with local process and loopback access. The earlier sandboxed attempt stalled during the Java integration suite and was stopped before the successful rerun.
- PASS — `go -C platform run ./internal/buildtool verify` passed typechecking, all 612 frontend tests, web asset generation and Go tests with the cached Node runtime and offline npm dependencies.

## Residual Risks and Optional Developer Checks

PR 2.2.12 owns the deployed ingress walkthrough. No further checks are required for PR 2.2.4.

## Disposition

`clean`. Both repositories' reviewed changes are ready for local integration by the orchestrator.
