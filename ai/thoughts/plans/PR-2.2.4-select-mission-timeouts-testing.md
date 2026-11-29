# Per-namespace mission timeout testing plan

## Change Summary

Verify that the installation initializes a positive default and maximum, Manager changes affect the saved namespace selection, and a fresh authenticated snapshot reports the timeout that actually belongs to the serving generation. Verify the rebuilt wrapper and both corpora against the new Framework pin before any node starts.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Configuration | Independent omission defaults or readiness retries may regress. | Table-driven parser coverage and a running Go service with controlled config-file correction. |
| Persistence and REST | Null and omitted edits can be confused, and an invalid duration or lowered maximum could overwrite the override. | Signed Manager REST and disposable PostgreSQL, including preservation and scoped permission checks. |
| Engine input | Go's accepted duration spelling can fail during Spring parsing. Stage and Publish could apply different values. | Inspect authenticated multipart metadata and publish a nonintegral, compound selection with the real pinned Java wrapper. |
| Observation | A cached or disconnected snapshot could claim an active timeout. Crossed generations could combine mismatched fields. | Authenticated refresh and replacement cases in Go, synchronized generation tests and byte-exact fixture validation in Framework. |
| Generation cutover | A newly published timeout could cancel already admitted work using the old generation. | Latch-controlled wrapper invocation cutover with distinct old and new timeouts. |
| Build provenance | A mutable source tree or stale wrapper could match the product version but contain different code. | Rebuild from exact Git object, verify starter and wrapper hashes, validate matching and altered provenance before cluster launch. |

## Existing Coverage and Environment Constraints

`platform/internal/cloudconfig/config_test.go` reads the shipped example. `cloudbackend/startup_test.go` already controls retries and reloads on a live loopback listener. `application_settings_rest_test.go`, `publication_inputs_integration_test.go`, `publication_java_integration_test.go`, and `engine_observation_test.go` offer signed-owner, disposable PostgreSQL, placement, refresh, and Java wrapper fixtures. No designated external installation is needed. Supply the existing `LOOMSPAN_TEST_PG*` settings for the disposable service, and point `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to the new verified artifact. Use sandbox escalation for loopback when required. Keep transient credentials and paths out of committed artifacts.

The Framework detached worktree is reviewed separately from the sibling working copy. Use cached Maven dependencies and checked JSLT artifact from `execution-engine/target/pr215-offline-pin` for an offline candidate build. Export candidate Framework sources from Git and copy current wrapper sources into isolated build space. No external release actions are needed. Full local K3s walkthrough remains with PR 2.2.12. Preflight itself only inspects cached images and local manifests and builds binaries in a disposable directory.

## Failing Test First

- Name and type — `TestMissionTimeoutStartupConfig`, deterministic parser test.
- Location — `platform/internal/cloudconfig/config_test.go`.
- Arrange and act — add `mission-timeout-default: 90s` to existing valid startup YAML while omitting the maximum.
- Assert — the configured override value is accepted and the omitted setting inherits `120s`. Use the existing parser and pre-existing returned fields when first recording the red run, then assert the typed policy after implementation.
- Expected baseline failure — the startup mapping rejects the timeout key. Record the exact command and observed error.

## Tests to Add or Update

### 1. Startup and migration

- `platform/internal/cloudconfig/config_test.go` — omitted pair `60s/120s`, default-only `90s/120s`, maximum-only `60s/80s`, explicit equal pair and explicit lower/upper values with mixed units. A lone `45s` maximum and a lone `150s` default fail with addresses of the invalid pair. Reject unitless YAML numbers and quoted unitless numbers, null, malformed, zero and negative values. Verify the shipped example.
- `platform/internal/cloudbackend/startup_test.go` — copy the existing controllable retry pattern. Serve against a file with invalid timeout policy, verify 503 readiness, a field-specific startup log and no database attempt, then replace the same file. Release retry, verify 200 from the same listener and verify its initialized pair. Extend the reload test to prove a subsequent valid startup duration change leaves the initialized pair intact when reloadable values take effect.
- `platform/internal/cloudbackend/database_integration_test.go` — update migration order and verify null inheritance from an existing and a new application row, positive stored override and rejection of direct nonpositive writes. Check override survives migration-free process reopening.

### 2. Signed REST, cap, and authored engine payload

- `platform/internal/cloudbackend/application_settings_rest_test.go` — real ready backend, signed-owner Manager PUT and database reads. Set a positive value strictly below the maximum, reject equal and greater values, wrong JSON type, missing field, extra JSON value, malformed, unitless and nonpositive input. Check prior saved quantity after failures. Explicit null clears it. Denied cross-namespace attempts, invalid credentials, and Deleting do not alter state. Check unavailable operation behavior using existing fixture patterns.
- `platform/internal/cloudbackend/application_settings.go` focused resolver tests — cover inherited, override below maximum, saved override equal to and above a lowered maximum. Establish that only strictly above sets `aboveMaximum` and capped output preserves the saved quantity. Exercise a fractional duration as `time.Duration`, showing the formatted Spring wire string round-trips as the same exact value.
- `platform/internal/cloudbackend/publication_inputs_integration_test.go` — extend existing signed REST/TLS request capture. Assert the expected timeout independently on Stage Validate, Publish Validate and engine Publish. Retain JWT, original ZIP, variables, fixed budgets and trace fields. Edit the saved override while Publish is between Validate and engine Publish, then verify both requests used the original captured settings. Check later Publish uses the new selection. Assert no effect on Phase 1 publication or Invoke time budgets in this ticket.

### 3. Authenticated snapshot and downstream consumers

- `platform/internal/cloudbackend/engine_observation_test.go` — start with a connected cached row showing one timeout and return a different timeout from the direct authenticated probe. Shared status reports the fresh row's exact namespace and duration alongside saved and effective settings. Check missing namespace, failed probe despite cached row, and disconnected states have unknown active value. Exercise JVM or eligibility change while refresh is in flight and verify stale results never become active.
- `platform/internal/applicationclient/client_test.go` and `platform/internal/observability/dto_test.go` — consume the regenerated instance fixture and verify the required duration row. Reject absent, null, wrong type, blank, unitless, nonpositive and malformed strings. Preserve version text and exact compatibility checking.
- `platform/internal/mcpadapter/instance_test.go`, `output_schemas_test.go`, `parity_test.go`, and `server_test.go` — verify compact text, structured required property, fixture parity and discovery frame quota. Update the checked tools-list byte count for the intended addition and regenerate with `LOOMSPAN_UPDATE_SNAPSHOTS=1` before rerunning with default settings.
- `platform/web/src/observability/ObservabilityProvider.test.tsx`, `Overview.test.tsx`, and `platform/web/e2e/namespace-publications.spec.ts` — update nonempty row fixtures and preserve reconnect and publication cutover checks under the typed wire model.
- Historical Framework Console — verify `internal/applicationclient`, `internal/observability`, and `internal/mcpadapter` in the detached worktree against the changed producer fixture. Check that its independent source and fixtures remain outside the ticket diff.

### 4. Java generation evidence with the new pin

- Framework `SkillGenerationManagerTest.java` — extend synchronized snapshot assertions so the old and new rows carry their own timeouts along with generation ID, trace policy and version. Also cover the default session for a synthetic generation.
- Framework `ObservabilityRestIntegrationTest.java` and `ConsoleRestFixtureCorpusTest.java` — prove authorized instance rows report explicit units before first invocation, including fractional seconds. Regenerate and compare exact fixture bytes. Run `LoomspanPublicSurfaceArchitectureTest` for the changed internal record signatures.
- `platform/internal/cloudbackend/publication_java_integration_test.go` — use the freshly pinned wrapper. Save a compound timeout such as `1m10.125s`, Stage Validate and Publish a real pack, check success and read the authenticated same-generation row before invoking it. Clear with signed REST. Verify shared status projects inherited `60s` and the unchanged active `70.125s` from a fresh row. Read all application settings through the existing database-backed operation.
- `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationCutoverTest.java` — extend the real engine test to send long timeout metadata for the old generation and a shorter timeout for its replacement. Keep the already admitted call behind the existing first-planner latch long enough to exceed the replacement's deadline, observe that it remains pending, then release it with substantial slack under the old deadline and assert old generation success. Preserve the existing in-transit and newly admitted results. Update the existing shared `InvocationTestEngine.publish` helper and callers as needed to supply the chosen duration. The deployed 33-second invocation and Restart belong to PR 2.2.12.

### 5. Exact pin and preflight

- Use a local automation driver to import `platform/deploy/k3s/phase1-acceptance/verify.py` and invoke only `Fixture.preflight()`, with the already cached local image and manifest prerequisites, a real new pinned wrapper, its fixture classes, and a disposable output directory. Verify that the emitted `inputs.frameworkCommit` exactly equals the new lock. The driver does not call `build_images`, `start_node` or deployment helpers.
- Prepare a temporary copy with the same wrapper bytes and compiled fixture classes. Change only the sibling provenance's `frameworkCommit` to the previous value. Run the same preflight and require `wrapper pin provenance differs` before context builds or any cluster actions. Use the correct fixture source path for the positive test so a false pass cannot use a stale pin or bypass image, manifest and fixture integrity checks.

## Safe Verification Commands

- `go -C platform test ./internal/cloudconfig ./internal/cloudbackend -run 'MissionTimeout|TestPostgresMigrationIntegration' -count=1`
- `go -C platform test ./internal/cloudbackend -run 'MissionTimeout|TestConfigReloadPublishesOneSnapshot|TestPublishCapturedInputsIntegration|TestPublishRealJavaIntegration|TestPostgresStagingIntegration' -count=1 -v` with the disposable PostgreSQL and rebuilt Java worker.
- `go -C platform test ./internal/applicationclient ./internal/observability ./internal/mcpadapter -count=1`
- `go -C platform run ./internal/buildtool framework-inputs verify` and `go -C platform run ./internal/buildtool framework-inputs version`.
- `go -C platform run ./internal/buildtool verify` for the maintained Console frontend and full Go suite. Run `go -C platform test ./... -count=1` with both isolated integrations enabled and no external installation.
- From Framework's detached `loomspan-console` module, `go test ./internal/applicationclient ./internal/observability ./internal/mcpadapter -count=1`.
- Use local Maven and Java 21 in the isolated reactor. With candidate Framework sources, run `mvn -o -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl framework -Dtest=SkillGenerationManagerTest,ObservabilityRestIntegrationTest,ConsoleRestFixtureCorpusTest,LoomspanPublicSurfaceArchitectureTest test`. Run the producer once with `-Dloomspan.console.fixtures.regenerate=true` and copy the intended fixture into the detached worktree before candidate commit. The independent build and verify use the new candidate export.
- From the reactor, run `mvn -o -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am -Dtest=PublicationControllerTest,PublicationGenerationTest,InvocationCutoverTest -Dsurefire.failIfNoSpecifiedTests=false verify`. Build the exact pin as described in the implementation plan. Record the actual command, test outcomes, hash comparisons, and preflight driver invocation in the handoff.
- `git diff --check` in Cloud and `git diff --check 4046cbcf5fb00df8967381706585336221b0aefc..HEAD` in the detached Framework worktree. Verify the sibling main still has exactly its unrelated six documentation deletions before handoff.

## Optional Developer Checks

None for this ticket. PR 2.2.12 owns the deployed ingress verification.

## Exit Criteria

- [x] The first config test reproduces the missing timeout key on baseline and passes with valid policy after the change.
- [x] Parser, readiness recovery, immutable startup policy, Manager permissions and persistence, cap, capture, and authenticated snapshot checks pass.
- [x] The fresh Framework build, committed fixture corpus, compatibility version, Cloud lock and materialized inputs agree.
- [x] Both preflight cases run before any K3s node launches, with matching provenance reported and the mismatched commit refused.
- [x] The real Java wrapper proves the selected timeout binds and appears in a snapshot before first invocation. Its cutover test verifies the old admitted deadline.
- [x] Relevant Framework, legacy Console fixture consumers, and the maintained Cloud Console suite pass. Go integration enables known local fixture dependencies.
- [x] Detached Framework candidate is available for independent review and sibling changes are preserved.
