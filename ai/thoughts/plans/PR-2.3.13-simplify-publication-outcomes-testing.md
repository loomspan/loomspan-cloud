# Publication Outcomes Testing Plan

## Change Summary

Verify that Publish and Restart commit one final Cloud outcome per accepted attempt. On crash, startup can decide from the dispatch marker alone. An authenticated 204 supplies the Restart confirmation timestamp and does not require a changed generation or a live Console connection to commit the receipt. [Ticket](../tickets/PR-2.3.13-simplify-publication-outcomes.md) · [Implementation plan](PR-2.3.13-simplify-publication-outcomes.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Migration and startup | Existing dispatch knowledge lost, or marked attempt failed without a known reply | Real PostgreSQL predecessor schema migration, real child process interruption, and terminal receipt read |
| Marker and engine eligibility | A blocked marker allows a call to an ineligible engine, or a rejected marker permits a call | Cross-connection SQL witness, row-lock gate with changing pod observations, and denied update |
| Outcome and durability | Misclassified response, second exchange on write retry, or half-committed current publication | Production dispatch against authenticated loopback peer and transaction rollback/retry |
| Restart and serving | Timed-out or disconnected Console delays a confirmed Restart, or active settings stay incorrectly coupled to the receipt | Deterministic Restart test, observation held or absent, REST and MCP status checks and browser rendering |
| Restore, catalog and lifecycle | Removing history changes live observation or selects an unconfirmed version for restore | Existing watch, catalog and restore suites, including late B observed but A restored and lifecycle admission |

## Existing Coverage and Environment Constraints

`platform/internal/cloudbackend/database_integration_test.go` opts in to disposable loopback PostgreSQL with `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE`. The fixtures create and drop their own `loomspan_test_*` databases. Configured PostgreSQL execution is required for the crash, migration and atomicity claims. A local cached `postgres:17-alpine` image was confirmed. Use a fresh disposable container with an ephemeral loopback-only port and no mounts, or a separately provided disposable loopback instance. Running Go tests without the settings skips these claims. [Local PostgreSQL integration](../../../platform/deploy/k3s/README.md#local-postgresql-integration)

The real-HTTP fixture provides mTLS, a local Console activity stream, and a controllable Java response. Tests do not need a cluster to exercise the Go success condition. `restart_java_integration_test.go` can exercise real engine cutover if the packaged pinned JAR and a compatible Java launcher are available. A candidate JAR and a launcher under the local `JAVA_HOME` exist. Check that the JAR matches the fixture's pinned Framework input before attributing a real-Java run. The full K3s runner also needs its local artifacts and images. Frontend tests run with the repository's Vitest and production route/rendering code. The design lens records no active project-specific guardrails.

## Failing Test First

- **Name and location** `TestRestartAcknowledgementCompletesWithoutObservation` in `platform/internal/cloudbackend/restart_test.go`.
- **Type** Deterministic Go executor test with `testing/synctest` and the memory publication journal. Preserve the existing exchange seam for the red run so it compiles on the old implementation. Exercise actual dispatch against the authenticated loopback peer in the integration regression as well.
- **Arrange, act, assert** Provide an acknowledged wire reply with a fixed `ObservedAt` and a Console refresh that cannot find a replacement, either by returning unavailable or reporting the old generation. Execute Restart and assert immediate success under synthetic time, `P-version`, and the exact acknowledgement time in the returned and saved receipt. If retaining a shared asynchronous serving refresh, hold it separately or check that it cannot block the result or change its receipt.
- **Expected pre-fix failure** The old code polls on synthetic time, then returns `outcome_unknown` after the 30-second deadline. Record the exact red command and failure. Once the exchange seam is refactored, keep the integration path testing the actual wire-to-outcome mapping.

## Tests to Add or Update

### Startup, migration and immutable receipts

- `TestPublicationDispatchPersistence` in `platform/internal/cloudbackend/publication_dispatch_integration_test.go` kills the fixture child before or after the marker write with no Java call. Read the saved row from another connection, assert the boolean and stable ZIP digest, then assert the full persisted classification after `classifyInterrupted`. Unmarked means failed with status 503 and “Interrupted before dispatch.” Marked means unknown with the existing possible-dispatch diagnostic and no confirmation. A second classification must preserve both receipts.
- `TestPublicationRecoveryProcess` and `TestPublicationRecoveryRestoresCurrentAfterLostReply` in `publication_recovery_integration_test.go` cover startup before public work, late observation, independent restore of A, and terminal unknown B. Adapt current-schema pending predicates to the boolean. Keep genuine live observations for the separate restore assertions.
- `TestPublicationRequestIntegration` in `publication_integration_test.go` upgrades old rows, checks true and false backfills, historical confirmation and current pointer, and asserts that the dropped fields are absent from the upgraded schema. Historical inserts use only the migrations that supplied those columns. Add the new applied version to `TestPostgresMigrationIntegration` in `database_integration_test.go`.

### Marker and placement safeguards

- `TestPublishPlacement` in `publication_integration_test.go` observes `dispatch_possible=true` from an independent PostgreSQL connection when the Publish body arrives. The fixture constraint denies a marker write and the Java handler must see zero calls. The pending-row lock plus watch change verifies that committing the marker does not dispatch to an overlapping or terminating pod. Keep the one-call assertion after a lost response while placement changes.
- `TestRestartPlacement` in `restart_integration_test.go` holds the marker boundary and covers losing watch, terminating overlap and a replaced session. Replace the obsolete pre-generation probe test with a no-namespace or stale-observation case where ordinary live placement remains eligible and authenticated 204 succeeds.
- Existing `engine_observation_test.go`, `pod_watch_test.go`, and `engine_catalog_test.go` cover current container termination/replacement, watch relist, authenticated target identity, changed JVM, catalog generation and stale refresh. Replace old exit bookkeeping tests with current-state assertions as needed. Existing lifecycle and restore tests cover current admission safeguards. No new deletion workflow is part of this ticket.

### One wire outcome and durable write

- `publication_test.go` and the loopback fixture in `publication_integration_test.go` or `restart_integration_test.go` should exercise production execution against an acknowledged 204, a complete supported rejection including verbatim diagnostic, a definitive pre-handoff connect failure with the known-unsent message, and a lost-body or lost-reply exchange with terminal unknown. A local transport failure before handoff or a real client request whose local TLS handshake is refused can exercise `PublishUnsent`. The existing `TestEnginePublishWire` verifies all client wire dispositions independently. Keep the raw result out of persistence, and assert one actual exchange per accepted attempt.
- `TestPublicationRetriesOnlyOutcomePersistence` captures retries of the same decided outcome and its timestamp while the exchange seam is called exactly once. The terminal atomicity subtest of `TestPublicationRequestIntegration` injects a current-pointer write failure and verifies both durable mutations roll back, then checks the successful retry and immutability. Restart success leaves the original current pointer and version intact.

### Acknowledged Restart and shared status

- `TestRestartPublicationIntegration` confirms prerequisites, same ZIP bytes and version, saved values and settings, exact rejection and lost reply. Leave the generation unchanged until the success receipt returns and require a `confirmedAt` in the result and durable by-ID read. For the disconnect case, use deterministic ordering: once the authenticated acknowledgement has reached the outcome write boundary, interrupt the Console session or deny placement before letting that write commit. A stale or failed serving probe must not change the receipt. Read the browser-facing REST status and confirm latest and last confirmation refer to the Restart while serving is `temporarily_unavailable`.
- `TestCloudMCPReviewedPublishIntegration` in `mcp_pack_tools_integration_test.go` acknowledges Restart without setting a replacement generation first. Compare MCP latest, by-ID and application status reads against the same REST results after placement goes offline. Assert original pack history, exact rejection, and no extra engine exchange. `TestCloudMCPPublicationBusyIntegration` and existing REST busy tests cover shared per-application admission during a pending operation. Existing staging and validation tests cover saved staging and fresh Publish validation.
- `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` feeds the same response shape and requires the successful Restart, original target version and confirmation alongside “Temporarily unavailable.” Use the real management route and the existing fetch fixture. This composes with Go REST integration evidence for the response itself.
- `TestRestartRealJavaIntegration` verifies Java actually replaces the generation using the same version and saved settings, existing work keeps its original generation, and other applications are unaffected. Its generation checks observe live runtime state independently of Manager receipt confirmation.

## Safe Verification Commands

Run Go commands from `platform` and the frontend command from `platform/web`.

- Red and green `go test ./internal/cloudbackend -run '^TestRestartAcknowledgementCompletesWithoutObservation$' -count=1 -v`
- Focused Go with the disposable PostgreSQL fixture `go test ./internal/applicationclient ./internal/cloudbackend -run 'Test(EnginePublishWire|Publication|PublishPlacement|Restart|PostgresMigrationIntegration|CloudMCP.*(Publication|Publish)|ApplicationLifecycleStatusIntegration|Engine(Dispatch|Observation|Catalog)|PodWatch)' -count=1 -v`. Inspect skip messages for the PostgreSQL cases and require those tests to run.
- Browser `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx`
- Broad Go with PostgreSQL settings `go test ./... -count=1`
- Repository verification once the locked toolchains and package dependencies are available `go run ./internal/buildtool verify`
- Acceptance script syntax and checkout hygiene from repository root `python -c "from pathlib import Path; import ast; ast.parse(Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"` and `git diff --check`
- If the matching pinned JAR and Java launcher are available, set `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to its absolute path while keeping the disposable database fixture. Run `go test ./internal/cloudbackend -run '^TestRestartRealJavaIntegration$' -count=1 -v`.

For a new Docker-backed local fixture, use an image cached locally and assign a unique container name. Example from PowerShell, with the current task's disposable database credential generated in memory and kept out of output. Docker Desktop may need sandbox approval to reach its local pipe.

```powershell
$fixtureName = 'loomspan-pub-outcomes-' + [guid]::NewGuid().ToString('N')
$fixturePasswordPath = Join-Path ([System.IO.Path]::GetTempPath()) ($fixtureName + '.txt')
$env:POSTGRES_PASSWORD = [guid]::NewGuid().ToString('N')
$env:LOOMSPAN_TEST_PGDB = 'loomspan_test_publication_outcomes'
$env:LOOMSPAN_TEST_PGUSER = 'postgres'
$env:LOOMSPAN_TEST_PGPASSWORD_FILE = $fixturePasswordPath
[System.IO.File]::WriteAllText($fixturePasswordPath, $env:POSTGRES_PASSWORD)
docker run --pull=never --detach --rm --name $fixtureName --publish '127.0.0.1::5432' --env POSTGRES_PASSWORD --env "POSTGRES_DB=$env:LOOMSPAN_TEST_PGDB" postgres:17-alpine
$env:LOOMSPAN_TEST_PGPORT = (docker port $fixtureName '5432/tcp').Split(':')[-1]
```

Check readiness using `docker exec $fixtureName pg_isready -h 127.0.0.1 -U postgres -d $env:LOOMSPAN_TEST_PGDB`. Run the Go checks after readiness. Stop only the named fixture via `docker stop $fixtureName`; `--rm` cleans up its test data. Remove the specific temporary password file and clear task-local fixture variables after use. If network syntax or sandbox restrictions require adjustment, retain the same loopback-only exposure and isolation. Do not borrow non-fixture credentials or databases.

## Optional Developer Checks

- Run the repository's disposable local K3s acceptance profiles only in their explicitly designated environment. Observe the existing before/after process interruption, historical restore and same-version lost-reply lifecycle cases using real Java. Local PostgreSQL and authenticated loopback tests are the required execution evidence for this ticket. [Acceptance prerequisites](../../../platform/deploy/k3s/phase1-acceptance/README.md#prerequisites)

## Exit Criteria

- [x] The deterministic red test fails because the old path requires observation, and succeeds with the change.
- [x] PostgreSQL-backed tests execute and pass for migration, crash after marker and before bytes, unchanged terminal receipts, dispatch gating, and atomic current-pointer outcome.
- [x] The four engine dispositions are exercised, with exact failure diagnostics, no duplicate exchange, and observable success only after the durable commit.
- [x] REST, MCP and existing browser status prove same-version successful Restart with serving unavailable. Busy admission, staging, validation, live watch, catalog and restore coverage passes.
- [x] Safe broad suite and syntax checks pass or any environment-limited optional command is accurately recorded with residual scope. No verification targets an existing application or deployment.


## Implementation Verification Results

The PostgreSQL-backed checks used a disposable PostgreSQL 17 container on an ephemeral loopback port. The fixture and its temporary credential file were removed after the checks.

| Command | Result |
| --- | --- |
| `go test ./internal/cloudbackend -run '^TestRestartAcknowledgementCompletesWithoutObservation$' -count=1 -v` | The pre-fix regression returned `outcome_unknown` at 30 seconds of synthetic time. After the change, immediate durable success passed. |
| `go test ./internal/applicationclient ./internal/cloudbackend -run 'Test(EnginePublishWire\|Publication\|PublishPlacement\|Restart\|PostgresMigrationIntegration\|CloudMCP.*(Publication\|Publish)\|ApplicationLifecycleStatusIntegration\|Engine(Dispatch\|Observation\|Catalog)\|PodWatch)' -count=1 -v` | Passed with PostgreSQL. This covered persistence at both crash boundaries, migration and atomicity, live placement, restore, all wire outcomes and interface reads. |
| `go test ./internal/applicationclient ./internal/cloudbackend -run 'Publication\|PublishPlacement\|Restart' -count=1` | Passed with PostgreSQL. |
| `go test ./internal/cloudbackend -run '^TestRestartRealJavaIntegration$' -count=1 -v` | Passed with the local engine JAR matching the pinned Framework version and PostgreSQL. Java kept the existing version while changing the generation and applying saved settings. |
| `go test -race ./internal/cloudbackend -run 'Test(RestartAcknowledgement\|RestartKnownUnsent\|RestartPlacement\|EngineDispatchRevoked\|PublicationRetriesOnlyOutcomePersistence\|CloudMCPPublicationBusyIntegration)' -count=1` | Passed with PostgreSQL and MSYS2 GCC. |
| `go test ./... -count=1` | Every package except `internal/buildtool` passed, including the PostgreSQL-backed Cloud backend and deployment package. The package-version test stopped on the existing `.framework-inputs/target` directory. |
| `go test ./internal/buildtool -count=1` | Passed in a disposable copy of the current sources with only the locked Framework inputs. |
| `go run ./internal/buildtool verify` | The original checkout stopped on the extra `.framework-inputs/target` directory. With only locked inputs in the disposable copy, verification reached the Node version gate. This host uses Node v24.22.1 and the build requires v24.18.0. |
| `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` | Passed all 12 focused tests. |
| `npm test` and `npm run typecheck` | Passed all 642 frontend tests and TypeScript type checking. |
| `python -c "from pathlib import Path; import ast; ast.parse(Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"` and `git diff --check` | Passed. The K3s profile remains an optional configured-environment check. |
