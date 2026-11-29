# Per-namespace mission timeout implementation plan

## Overview

- [PR 2.2.4](../tickets/PR-2.2.4-select-mission-timeouts.md)
- [Research](../research/PR-2.2.4-select-mission-timeouts.md)

Managers can save or clear a timeout override. New generations receive the resolved duration. Go can report the saved selection, effective value, and active generation duration independently.

## Current State

Cloud starts at `1348a74`. `platform/internal/cloudconfig/decode.go` validates the file before `cloudbackend/startup.go` acquires Postgres and prepares the service. Configuration retries continue while Go is unready. After readiness, reload replaces only the reloadable snapshot. The application row already stores a trace policy, and `validateConfiguredNames` and the publication intent currently use `effectivePublicationSettings` with a fixed `60s`.

Framework starts at `4046cbcf5fb00df8967381706585336221b0aefc`. `ExecutionRuntime` copies each generation's timeout, and the mission executors resolve it from the admitted generation. `SkillGenerationManager.namespaceSnapshots` reads generation ID, version, and trace policy under the publication monitor. Its REST mapping omits the timeout. The current Go snapshot type also feeds Console REST, MCP, and browser views.

## Desired End State

- `startup.mission-timeout-default` and `startup.mission-timeout-maximum` independently default to `60s` and `120s`. Both effective values are positive explicit-unit durations, with default at or below maximum. Unready Go retries invalid configuration. Ready Go keeps its initialized policy until restarted.
- An authorized Manager can PUT an override strictly below the current maximum or clear it with explicit JSON null. Invalid edits preserve the saved value. A lower installation maximum caps effective use after restart and preserves the override.
- Stage Validate, Publish Validate, and engine Publish consistently receive resolved full runtime settings. The same resolver is available to explicit revalidation, Restart, and recovery. Each successful Publish captures the timeout in that Framework generation.
- A fresh authenticated namespace row includes the generation's timeout before any invocation. Go reports unknown active duration when a fresh matching row is unavailable. The lock, materialized corpora, wrapper provenance, and preflight input report all identify the same local Framework commit.

## Scope

### In scope

- Cloud startup policy, saved settings migration and Manager write, input resolution, and a shared mission timeout status projection.
- Framework snapshot producer, fixtures and consumer types across the maintained Cloud Console. No compatibility version increment.
- Local Framework commit, Cloud pin refresh, engine build and provenance verification.

### Later tickets

- PR 2.2.5 adjusts Invoke transport and ingress budgets and installation restart procedure.
- PR 2.2.6 owns explicit Validate REST and PRs 2.2.8 and 2.2.9 own Restart and recovery dispatch. They reuse this settings resolver.
- PR 2.2.10 owns the public Manager status endpoint and combines timeout fields with serving status and request evidence. PR 2.2.12 owns the deployed ingress cutover.
- PR 2.1.1 established Cloud as the maintained Console home. The former Framework Console still has CI and a tolerant extra-field decoder. Check its fixture-consuming packages and leave module and workflow retirement to the separate cutover.

## Active Project Guardrails

No entries in [the design lens](../design-lens.md). Repository guidance requires the protocol and fixtures to change in place, preserving the current compatibility version and diagnostic fidelity. Framework requires `LoomspanPublicSurfaceArchitectureTest` after changes to production types.

## Impact and Risk Analysis

- Go accepts fractional and compound duration spelling that the engine's Spring Boot simple-duration parser can reject. Resolve the Go value first and send a lossless integral unit across that boundary. Keep an explicit-unit response string.
- Postgres must retain a saved selection even when a new maximum is lower. A nullable positive bigint of nanoseconds is lossless over Go's duration domain. A database check must never depend on the running maximum.
- The connected engine session also stores old observations for diagnostics and retains a disconnected copy. Status requires a fresh authenticated read guarded by current placement and exact JVM identity. Timeout, generation, publication version, and trace policy must come from the same row.
- The detached Framework candidate commit is a technical prerequisite to hashing and building exact inputs. Six unrelated unstaged documentation deletions in the sibling checkout are outside this ticket. Build and review the candidate in the detached worktree and only then advance sibling main to the reviewed commit. Operations remain local.

## Implementation Approach

Use the existing startup config, owned application row, Manager settings flow, publication intent and authenticated observation. Keep YAML and Manager input in Go's explicit-unit syntax. Canonicalize effective outputs with a whole seconds suffix where exact, otherwise use whole milliseconds where exact, and nanoseconds for remaining precision. Spring accepts these integral-unit strings without rounding. Framework snapshot formatting can use an exact seconds decimal with suffix through `BigDecimal` and avoid `Duration.toNanos()` overflow when serving a standalone Framework duration. Go's maintained reader requires a positive explicit unit and preserves the returned string on the Console surface.

## Phase 1 — Startup policy and Manager saved settings

### Changes

- [x] Extend `platform/internal/cloudconfig/config.go` with a `MissionTimeoutPolicy` value on `Startup`, carrying the effective default and maximum as `time.Duration`. In `decode.go` register both flat keys, seed their independent defaults, parse each present YAML string with `time.ParseDuration` and require a positive result. For an invalid pair, identify `startup.mission-timeout-default` and `startup.mission-timeout-maximum` in the error. Follow the existing retry and immutable post-readiness startup path in `cloudbackend/startup.go`.
- [x] Document keys and startup behavior in `platform/deploy/k3s/cloud.example.yaml` and `README.md`. Seed readable defaults in the example while exercising omission independently in tests. Describe the saved override separately from effective runtime values.
- [x] Add `platform/internal/cloudbackend/migrations/00007_mission_timeout.sql` using the Goose convention. Add nullable `mission_timeout_override_ns bigint` with a positive-value check in `cloud_applications`. Existing and newly created rows inherit via null. Add a nullable duration to `Application` and include it in `applicationColumns` and `scanApplication` so the owned and locked application reads agree. Update the migration test inventory.
- [x] In `cloudbackend/application_settings.go`, implement the mission timeout write using the existing Manager/owned application transaction pattern and row lock. Reject Deleting before change and update only the override column. Apply the current immutable policy for strict-less-than validation, then store the parsed quantity exactly. Treat clear as SQL null.
- [x] In `cloudbackend/application_settings_rest.go` and `backend.go`, register `PUT /api/cloud/v1/applications/{applicationId}/settings/mission-timeout` in the ready mux. Reuse `authorizeManager` and the settings JSON media and request bound convention. Decode one object with required `override`, using raw JSON or equivalent to distinguish omitted from explicit null. Return 204 after persistence, 400 for wrong type, malformed or nonpositive duration, or a quantity at or above maximum. Preserve existing scoped auth, unavailable and Deleting outcomes. [Settings contract](../future/phase-2-rest-api.md#settings-status-and-history)

### Automated verification

- [x] `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run 'MissionTimeout|TestPostgresMigrationIntegration' -count=1` passes with disposable Postgres.

## Phase 2 — Resolve inputs at existing publication boundaries

### Changes

- [x] In `cloudbackend/validation.go`, change `effectivePublicationSettings` to accept immutable policy and resolve `default` for nil override or `min(saved, maximum)` for an explicit override. Format an exact Spring-compatible timeout string and preserve fixed budgets, attachments, depth, and the saved trace policy.
- [x] In `cloudbackend/staging.go`, supply the initialized policy to `stagingOperations` and use it in `validateConfiguredNames`. In `publication_store.go`, supply the same policy to `postgresPublicationStore` and resolve settings against the locked application during acceptance into the existing intent. Keep Publish Validate and engine Publish on that captured settings object. Update constructors and test fixtures in place with a real default policy. `startup.go` wires both from `state.Startup`. No settings reread between acceptance and dispatch.
- [x] In `cloudbackend/engine_observation.go`, add one reusable fresh namespace-row lookup. Capture the eligible current observation target, refresh under its Pod/JVM identity with `RefreshEngine`, recheck that placement identity, and find the exact namespace in the returned rows. Failure, disconnection, ineligible placement or absence yields unknown. Preserve the pre-existing refresh semantics used for publication confirmation. In `application_settings.go`, compose a shared mission timeout status with `override`, `maximum`, `effective`, `aboveMaximum` and `active` from the policy and optional row, ready for PR 2.2.10. Only a stored override strictly above a lowered maximum sets `aboveMaximum`. [Status contract](../future/phase-2-rest-api.md#settings-status-and-history)

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run 'MissionTimeout|TestPublishCapturedInputsIntegration|TestPostgresStagingIntegration' -count=1` verifies application writes, input resolution and fresh evidence with signed REST and TLS doubles.

## Phase 3 — Update the producer, pin, and Console contracts

### Changes

- [x] Use only the temporary detached Framework worktree at `execution-engine/target/pr224-framework-worktree`. In Framework `src/main/java/ai/loomspan/internal/skill/SkillGenerationManager.java`, add a `Duration` to `NamespaceSnapshot`. Read it from `generation.runtime().properties().getSession().getMissionTimeout()` under the same monitor and from the same generation as the existing row fields. For synthetic generations without a runtime, use Framework's existing session default via `LoomspanProperties.Session`, as the current trace path already uses the defaults only for these fixtures.
- [x] In Framework `src/main/java/ai/loomspan/internal/observability/web/dto/ObservabilityDtos.java` add the explicit-unit `missionTimeout` string to `NamespaceStatus`. In `ObservabilityRestController.java` convert the captured `Duration` with exact second and fractional nanosecond precision, using a plain decimal string with `s`. Update `SkillGenerationManagerTest`, `ObservabilityRestIntegrationTest` and `ConsoleRestFixtureCorpusTest` with distinct values and regenerate `loomspan-console-fixtures/application-rest/instance-status.json` with its producer. Compare all changed fixture bytes with expected wire changes.
- [x] Update `platform/internal/applicationclient/instance.go` to require positive explicit-unit `missionTimeout` on each namespace row and expose it as a string. Update compiled literals and JSON fixtures, including local engine observer, publication, invocation, and webhost tests. `observability/dto.go` aliases the shared type. Update `mcpadapter/instance.go` text and required structured output, tests and tools-list snapshot with the existing size budget and update convention. Bring `web/src/api/contracts.ts`, browser test objects and `web/e2e/namespace-publications.spec.ts` into agreement for the maintained instance model. Check the historical Framework Console's instance fixture consumers without changing its source.
- [x] Produce the local detached Framework candidate Git commit using the ticket's exact first line. Generate `platform/framework-inputs.lock` from the candidate Git commit using the documented `framework-inputs lock` command, then materialize and verify. Review deliberate fixture and commit differences, maintaining the original POM version and other fixture bytes. Do not update sibling `main` during Step 4.
- [x] Use `execution-engine/build-pinned.ps1` with that worktree when dependencies are available. Prefer the existing verified offline reactor if network restrictions prevent the canonical build. Export Framework tracked sources, root POM and corpora anew from the candidate, build the starter and wrapper with the previously checked pinned JSLT cache, and verify that the embedded starter hash equals the fresh starter hash. Write wrapper provenance containing the exact lock commit, POM version, wrapper hash and embedded starter hash. Keep fixture artifacts and Maven output out of source commits.
- [x] Update `platform/deploy/k3s/phase1-acceptance/verify.py` preflight to read `commit` from `MODULE / "framework-inputs.lock"` and use that value for comparison and the `inputs` event. Preserve existing framework-input verification, version, wrapper, starter, images, classes and manifest validation. Smoke-test preflight with matching and stale provenance without launching a node.

### Automated verification

- [x] Framework snapshot, architecture and corpus tests pass and fresh pinned engine package provenance verifies.
- [x] `go -C platform run ./internal/buildtool framework-inputs verify` and `go -C platform run ./internal/buildtool verify` pass. Focused real Java timeout integration passes with the freshly built wrapper, including a compound/fractional Go setting.

## Test Strategy

Test omission and startup boundaries with parser and real service readiness tests. Use signed-owner REST, disposable PostgreSQL, and authenticated engine fixtures for write and selection behavior. Use the fresh Java wrapper for snapshot and settings binding across the actual Validate and Publish routes. Exercise the production generation-retention boundary in the pinned wrapper's cutover test. Use preflight's existing non-cluster method for provenance tests.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Matching pin accepted and reported. Mismatch rejected before cluster startup. | Lock generated from candidate Git object, exact materialization, `verify.py` compares and reports the lock's commit. | Run `Fixture.preflight()` with fresh wrapper and real local inputs. Repeat with only provenance commit changed in a disposable copy and require the pin assertion. |
| Omission, pair validation, override boundaries, fresh observation and unknown on disconnect. | Startup parser, nullable persisted setting, settings PUT, policy resolver and identity-scoped snapshot. | Table-driven parser and resolver tests, signed Manager REST against Postgres, and authenticated probe refreshing past cached data then becoming unavailable. |
| Validate and Publish use selected duration. Active survives a saved clear until replacement. Admitted missions keep their deadlines. | Shared settings resolution, captured publication intent, atomic Framework namespace row. | Authenticated HTTP metadata tests, real Java Publish before first mission, clear and read fresh active versus saved, and the Java cutover test with differing deadlines. |
| Invalid file keeps the same process unready until corrected. | Existing startup retry path with field-specific parse error and immutable initialized policy. | Mounted-file replacement test on one Go listener with controlled retry and log assertions. Existing reload task verifies policy stays fixed while reloadable settings change. |

## Risks and Rollback/Recovery

The Cloud lock and Framework candidate must be reviewed together. If review changes producer or fixture sources, create the replacement candidate in the detached worktree and repeat lock, materialization, wrapper build and provenance verification. The orchestrator fast-forwards sibling `main` only after a clean review and preserves the six unrelated unstaged deletions. A failed run preserves ticket work and records the usable candidate and verification. For a pre-release rollback, revert the producer, pinned fixture and consumer together and rematerialize the selected inputs.

## References

- [Mission timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy)
- [Engine observation and request contracts](../future/execution-engine-api.md)
- [Phase 2 REST settings](../future/phase-2-rest-api.md#settings-status-and-history)
- [Phase 2 boundary](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Framework input workflow](../../../platform/README.md)
