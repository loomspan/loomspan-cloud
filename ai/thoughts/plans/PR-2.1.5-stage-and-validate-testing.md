# Stage a pack and validate its revision Testing Plan

## Change Summary

Verify the authenticated Stage route, exact ZIP acceptance and inspection, native PostgreSQL staging state, per-revision sharing and recovery, and authenticated validation against the real Java wrapper. Exercise both a complete invalid report and failures that leave an accepted revision with unavailable feedback.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| HTTP and permission | Unauthorized or deleting requests read bodies or write packs | Signed bearer listener tests with body-read, store and Java counters, and a real Deleting row |
| ZIP and YAML | Incorrect resource boundaries, archive interpretation or authored locations | Exact-sized archives, format/layout table and the complete pinned corpus |
| Durability and concurrency | Mis-scoped digest files, revision replacement, stale writes or a second active Validate | Real migrated PostgreSQL with locks, filesystem checks, barriers and process-lifecycle tests |
| Engine transport | Short observation limits cut off replies, or an incomplete report leaks findings | Actual mTLS loopback peers with delayed headers, stalled body, silent server and invalid response cases |
| Placement | An overlapping replacement or terminating Pod gets new Validate | Controlled Kubernetes LIST/watch, authenticated Console observation and Stage on the real mux |
| Interoperability | A valid Go response does not correspond to a real Framework report | Authorized Stage against the pinned wrapper, test-only local executor and independently meaningful diagnostics |

## Existing Coverage and Environment Constraints

- `applications_rest_test.go` supplies signed bearer/issuer helpers and owner access checks. `database_integration_test.go` and `applications_integration_test.go` provide real Goose setup, isolated PostgreSQL databases, `serveFixture` and clean stop/restart helpers. Default Go runs stay off PostgreSQL unless the explicit `LOOMSPAN_TEST_PG*` fixture variables are set.
- `engine_observation_test.go` supplies controlled watches and resumable authenticated snapshots. `applicationclient/cloud_tls_test.go` verifies direct IP dialing with a DNS-only certificate. Reuse these fixture patterns to exercise the real placement and secured POST rather than substituting a successful placement function.
- `PublicationControllerTest` and `PublicationGenerationTest` cover the Java multipart and real Framework paths. `InvocationTestEngine` already uses `MilestoneExecutorConfiguration` to register a deterministic Java test executor. Build the wrapper and test classes from the pinned Framework source using `execution-engine/build-pinned.ps1`. Verify `target/pinned-framework.json` and artifact SHA-256 before running the loopback acceptance fixture.
- `traceanalysis/fixture_corpus_test.go` supplies precedent for locating the workspace-root `.framework-inputs` corpus and failing on missing inputs. The corpus is pinned with the Console fixtures and maintained in Framework, so tests enumerate from `.framework-inputs/loomspan-variable-fixtures` instead of maintaining a second copy.
- Go 1.26.5, production buildtool's Node/npm dependencies and Windows MSYS2 gcc for race testing follow `loomspan-console/AGENTS.md`. The required explicit fixture gate needs Java 21 or newer, pinned wrapper output, and a disposable PostgreSQL container or equivalent local instance. Use an explicit local Docker daemon, loopback ports and throwaway certificates, credentials and pack root. No ambient Kubernetes context, production service, cloud identity or external engine is required.

## Failing Test First

- Name `TestStageRouteRequiresBearer`
- Type Ready-state HTTP mux regression
- Location `loomspan-console/internal/cloudbackend/staging_rest_test.go`
- Arrange/Act/Assert Reuse the ready signed-bearer fixture, POST a raw ZIP media type to `/api/cloud/v1/applications/u1-sales/staging` without a bearer, and expect 401 JSON plus zero application calls, zero body reads and zero Java calls.
- Expected pre-fix failure The ready mux returns 404 because Stage has no route. Capture this before adding the handler.

## Tests to Add or Update

### 1. `TestPackLimits` and `TestPackLayout`

- Type Go unit and archive contract
- Location `loomspan-console/internal/publicationpack/pack_test.go`
- Proves Whole ZIP 1,000,000 passes and 1,000,001 fails, actual combined expanded 10,000,000 passes and 10,000,001 fails, and 1,000 total entries pass and 1,001 fail. Use an explicit directory in the entry test. Measure actual content including companions, even for a hostile declared size. Verify CRC/read failure rejection, exact names, path diagnostics and 64/65 qualified boundaries without any engine.
- Inputs/fixture Build deterministic original bytes. Use a stored companion filler to measure raw ZIP size with overhead, compressed repeated bytes for the expansion boundary, and compact empty companion entries and directories for the entry boundary. Include valid pack-relative `SKILL.md`, one configuration document and a source whose skill filename differs from its declared name.
- Doubles or boundary isolation In-memory archive input. Assert ZIP byte equality after inspection and use distinct companion asset fixtures for the bounds. Use ZIP64, legacy CP437 and comment fixtures corresponding to Java's accepted reader cases.
- Edge cases Accept correctly spelled explicit and implicit directories. Reject wrong or second root, duplicate explicit entry, case-colliding files and implied directories, file used as a directory, `../` and separator/control ambiguity, special file types in ZIP metadata, local-central name/method/flag mismatch, malformed or unsupported entries, directory payload, missing or invalid companion fields or body, unexpected execution subtree content, uppercase path component, duplicate/invalid skill name, invalid or multi-document YAML, reserved `session` and `execution-trace` and mismatched executor owner. Assert authored source and field names in relevant failures.

### 2. `TestVariableFixtureCorpus` and `TestVariableExpansionLimits`

- Type Cross-language corpus and Go YAML guard tests
- Location `loomspan-console/internal/publicationpack/variables_test.go`
- Proves Enumerate every immediate case, use `documents` order with exact fixture source strings, and compare every occurrence including name/source/path and the first-occurrence distinct names. For discovery failures compare reason/locations. Compare the success expectations of `collision` and leave its substitution failure to Java. Test recursive and over-million logical expansions and the inclusive node limit, with repeated alias uses in authored paths.
- Inputs/fixture Read the materialized corpus. Use narrow generated YAML fixtures for limit cases and any missing Java whitespace, scalar typing, quoted/explicit tags or authored key/path boundaries. Keep comparison on the ordinary production discovery entry point.
- Doubles or boundary isolation No engine or detached copy of the traversal. Preserve ordinary fields, complex key paths and path escaping.
- Edge cases Excluded selectors and shape controls, quoted numbers, multi-key markers, malformed blank/padded/null/non-string markers, aliases, and the string key spelling `<<` or merge semantics where the pinned Framework differentiates them.

### 3. `TestStageAdmission`

- Type Signed bearer REST and body boundary regression
- Location `loomspan-console/internal/cloudbackend/staging_rest_test.go` and current route-inventory test in `applications_rest_test.go`
- Proves 401 missing/invalid bearer, 503 issuer/SQL access outage, indistinguishable missing/other-owned 404, 409 Deleting with exact reason, 400 media type/preflight failures, accepted exact-byte upload, and 413 on one extra byte with and without Content-Length. Assert authorization and lifecycle precede body reads, pack writes and engine calls. Assert JSON shape and no partial feedback when unavailable.
- Inputs/fixture Existing locally signed REST-audience owner, other owner and issuer fixture, synthetic read and operation counters and valid/malformed original bytes. Keep Create's existing wire response and all deferred route inventory checks.
- Doubles or boundary isolation Use the actual listener/mux and request-body readers. Use the cheapest fake for database behavior in this test. Exercise one real chunked request through the listener, since a prefilled response recorder cannot prove the streaming-byte gate.
- Edge cases Deleting even with an otherwise valid upload, invalid marker with an authored location, wrong Content-Type, and unchanged prior feedback after preflight denial.

### 4. `TestPostgresStagingIntegration`

- Type Full Cloud listener with native PostgreSQL migrations and writable temporary pack mount
- Location `loomspan-console/internal/cloudbackend/staging_integration_test.go`
- Proves Apply migrations to a fresh database and upgrade a v2 fixture with an existing application/publication. Compare bytes and SHA-256 on disk, format version, actor, staging timestamp and scoped pointer/row IDs. Restage A after B and assert A's file identity/mtime retained with a new revision. Check preserved publication pointer and cross-namespace selection isolation.
- Inputs/fixture Real Goose, PostgreSQL `SELECT ... FOR UPDATE`, test issuer, temporary pack tree, controlled Validate server and synchronization barriers. Seed a Deleting app carrying prior saved feedback. In a separate case hold the application row while changing lifecycle to Deleting after initial authorization, then release it to verify the final locked guard. Inspect original files and SQL revision/report rows directly.
- Doubles or boundary isolation Synchronize concurrent A/A and A/B over the actual REST path, holding the first Java response while the second request reaches its stage claim. Assert one Validate for concurrent identical attempts, including a shared unavailable response. Assert saved valid and invalid reports cause zero later calls, and simultaneous retry after an incomplete response joins one new attempt. Complete older A after B commits and assert response/feedback stay on A. Use explicit gates rather than racing process sleeps.
- Edge cases Stop the first Backend after staging commits and before report save, and create a fresh Backend and SQL handle with the same settings/root. Re-upload A, confirm report, original actor/time and same ID. Test canceling one caller or its connection while another receives the shared result. Verify file write failure cannot change the pointer or call Java. Verify a failed feedback save leaves the same ZIP/revision staged and allows retry. Upload valid bytes under offline placement, restore it and assert one call on the same revision. Reject invalid-blank with zero new calls and unchanged feedback, then accept a replacement valid marker with a missing occurrence.

### 5. `TestStagePlacement`

- Type Authorized Stage with actual observer decisions and a controlled HTTPS fixture
- Location `loomspan-console/internal/cloudbackend/staging_placement_test.go`
- Proves Stage with the watch unsynchronized, engine offline or a sole terminating Pod yields staged/unavailable. During overlap, both a terminating Pod and replacement remain visible for the entire request and get zero Validate requests. The sole replacement's fresh authenticated observation enables a new attempt for the original revision even with Ready false and zero namespaces.
- Inputs/fixture Reuse controlled LIST/watch and Console snapshot machinery from `engine_observation_test.go`. Install a Stage counter on each of the peers and use an explicit transition barrier before requesting Stage. Assert the unavailable response omits `engineReport`, `cloudIssues` and `missingVariables`. Match the staged/explicit-Publish language and unsent/shutting-down language when applicable.
- Doubles or boundary isolation Local Kubernetes wire fixture and loopback engine fixture. Keep the production placement predicate and Stage handler. Verify admitted work can finish after termination or watch loss while later requests are denied placement.
- Edge cases Old snapshot, current watch interruption, replacement present with or without a current snapshot, and sole non-Ready empty JVM.

### 6. `TestValidateWireProtocol` and `TestStageOutboundDeadline`

- Type Go engine wire tests and wall-clock acceptance through Stage
- Location `loomspan-console/internal/applicationclient/publication_test.go` and `loomspan-console/internal/cloudbackend/staging_deadline_test.go`
- Proves Validate uses a management leaf and exact original raw ZIP in `application/zip` `pack` and a JSON `metadata` part with the assigned namespace and every required runtime setting. No Publish-only metadata is present. The production 30-second budget spans the whole call. A delayed-header case waits at least 11 seconds then completes the body before 30 seconds. A silent response and a flushed 200 with a stalled or partially complete JSON body time out near 30 seconds and Stage returns the committed revision as unavailable. Assert no partial findings. The timeout case includes attached identical requests, one engine call, and one new shared attempt on retry.
- Inputs/fixture Loopback TLS server verifies trust, DNS SNI, the management client certificate and the multipart bytes. Use cancellable server gates with actual elapsed-time assertions and generous scheduling tolerance. Start independent wall-clock scenarios concurrently if they isolate their Stage instances and read/write state.
- Doubles or boundary isolation Production HTTP transport and timeout. Keep the slow focused test explicit or use top-level parallel fixtures to avoid serial 30-second waits. Protocol tests exercise redirect, wrong CA or certificate, non-200, malformed/two-object/rejected JSON, missing required fields, complete arrays, an invalid report and a complete report exceeding the ordinary 64 KiB Console response cap.
- Edge cases Empty successful `issues`/`skills` arrays as appropriate, valid exact saved feedback, no response cache across different revision IDs, and Validate continues after 10 seconds even though the short Console request budget remains unchanged.

### 7. `TestStageRealJavaIntegration`

- Type Authorized end-to-end Go Stage against real local Java and PostgreSQL
- Location `loomspan-console/internal/cloudbackend/staging_java_integration_test.go` and `loomspan-console/internal/cloudbackend/testdata/staging/`
- Proves Create then Stage as the signed owner with a valid reference-free, one-skill portable pack and the real Framework report identifying that skill. Compare exact file bytes at the computed path and save the authored sample for Publish and Invoke. Stage another otherwise acceptable pack with repeated missing variables and an independent authored Vertex policy or unknown-executor finding. Assert Java's actual source/field and every ordered missing name, source, and YAML path in the completed invalid response. Repeat exact bytes to verify saved invalid feedback. Verify the invalid-blank variant's diagnostic and absence of engine dispatch before replacing it with a valid missing marker.
- Inputs/fixture Use the packaged wrapper plus test-only `MilestoneExecutorConfiguration`. An opt-in Java runner can launch the packaged JAR's Spring Boot `PropertiesLauncher` with `target/test-classes` in `loader.path` and the fixture configuration as a Spring source under the existing `milestone-fixture` profile. Keep the actual application, mTLS filter, adapter and reloader. Start the engine on an ephemeral loopback port, use a temporary trace directory and fixture TLS PEMs via the `application-k3s.properties` certificate settings, and establish an authenticated observation before the Stage attempt. Generate a DNS-SAN server leaf, URI-SAN management leaf and local issuer/CA. Use timeouts and process cleanup scoped to the launched test JVM. If `PropertiesLauncher` needs a dedicated test main, add it only under `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/`. Use the existing engine wire fixtures as references for required settings and expected diagnostics.
- Doubles or boundary isolation Controlled pod watch and local signed bearer identity. Run actual Go REST/store/client and Java validation with native PostgreSQL. No external provider initialization, external connection or Kubernetes context. Reuse the sample `echo` from `InvocationTestEngine` with known input and output and document its fixture host requirement for PR 2.1.7.
- Edge cases File name versus declared name, exact saved bytes, issue/skill array shape and authorship, and nil versus completed report persistence. Pair with Java's `PublicationGenerationTest` for actual serving-generation continuity and with the Go SQL test for an unchanged durable publication pointer.

## Safe Verification Commands

Run Go commands from `loomspan-console/`. Use the existing dependency and fixture commands before the first focused run.

- Inputs `go run ./internal/buildtool framework-inputs verify`. If the lock inputs need materialization, use `go run ./internal/buildtool framework-inputs materialize --source ../../loomspan-framework` and reverify.
- Red `go test ./internal/cloudbackend -run '^TestStageRouteRequiresBearer$' -count=1 -v`.
- Focused `go test ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend -count=1`. Gate the exact-duration test with `LOOMSPAN_TEST_STAGE_DEADLINE=1`, with fast transport behavior covered in the normal suite. Set the test flag and run `go test ./internal/cloudbackend -run '^TestStageOutboundDeadline$' -count=1 -v` for required full timing evidence.
- Related `go test ./internal/cloudbackend ./internal/applicationclient ./internal/cloudidentity ./cmd/loomspan-cloud ./deploy/k3s/... -count=1`.
- Disposable native database Start an explicitly local throwaway PostgreSQL 17 container using an already available image, for example `docker run --pull=never --rm -d --name loomspan-pr215-postgres-fixture -p 127.0.0.1::5432 --env POSTGRES_USER=stage_fixture --env POSTGRES_DB=loomspan_test_stage --env POSTGRES_PASSWORD_FILE=/fixture/db-password --mount "type=bind,source=<absolute fixture password file>,target=/fixture/db-password,readonly" postgres:17.12`. Create the password file with a random fixture-only password and use `docker port loomspan-pr215-postgres-fixture 5432/tcp` and `docker exec loomspan-pr215-postgres-fixture pg_isready -U stage_fixture -d loomspan_test_stage`. Set `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` to those explicit fixture values. Run `go test ./internal/cloudbackend -run '^TestPostgres(Migration|OwnerApplications|Staging)Integration$' -count=1 -v`. Record pass with no fixture skip. Stop only the container created for this run with `docker stop loomspan-pr215-postgres-fixture` after all fixture checks and remove the temporary password file.
- Java wrapper From `execution-engine/`, run `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework`. Record the pin, hashes and wrapper test result. Back in `loomspan-console/` with the same isolated PostgreSQL variables, set `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to the absolute `execution-engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar` path. Run `go test ./internal/cloudbackend -run '^TestStageRealJavaIntegration$' -count=1 -v`. Verify the fixture actually started Java and returned Framework reports. Restore fixture-specific environment variables afterward.
- Full safe suites `go test ./...`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool build-cloud`, and `git diff --check`. With the documented Windows gcc path and cgo enabled, run `go test -race ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1`, including the local SQL staging fixture under race when available. Unset test-specific flags for the ordinary broad suite.

## Optional Developer Checks

None for this ticket. The PR 2.1.2 and PR 2.1.3 implementation ledgers retain their independent, deferred designated-environment checks.

## Exit Criteria

- [x] The red test fails with the ready mux 404 before implementation and passes with the authenticated Stage route.
- [x] The corpus and archive tests prove all documented limits, outcomes and diagnostic ordering with the pinned inputs.
- [x] The precise production deadline test finishes all three response patterns and verifies both partial-results withholding and one shared timeout.
- [x] The PostgreSQL and real Java tests run against disposable fixtures and pass with their actual dependencies, including restart/retry, exact storage, invalid-marker rejection and completed missing-variable plus Java findings.
- [x] The broadest relevant Go, buildtool, production build and race checks pass. Required checks run in the local fixtures without ambient deployments or external services.
- [x] The implementation handoff documents commands, observed outcomes, shared Publish boundaries and the reference-free authored Stage sample. Inherited live ledgers retain their original open status.
