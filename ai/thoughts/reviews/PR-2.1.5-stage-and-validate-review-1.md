# PR 2.1.5 Code Review — Cycle 1

## Scope and Repository State

Full 5-Step Pipeline. The clean baseline was `55591358edbf1d7a885d237ea3b718a2b7aeb0a6`. At pickup, the Stage work consisted of unstaged Go route, startup, observer, client and migration-test changes plus untracked ticket research, plans, handoff, ZIP inspector, validation and storage code, SQL migration and test fixtures. The index had no changes. This review traced the ready Cloud listener through bearer verification, owner authorization, ZIP preflight, locked PostgreSQL and pack-volume writes, per-revision validation sharing, observed placement, the management mTLS client and the pinned Java wrapper. It also reviewed the Stage fixtures and inherited handoffs. The fixes add two wrapper files to the code and test scope.

## Findings

No actionable findings remain after the fixes and verification below.

## Findings Resolved in This Context

### [P2] Apply the outbound deadline to pending TCP and TLS setup

- Location `loomspan-console/internal/applicationclient/publication.go:23` and `loomspan-console/internal/applicationclient/client.go:108`.
- Scenario A selected engine accepts a connection and sends no TLS ServerHello. `net/http` intentionally strips the request context's cancellation and deadline from pending pooled dials. The publication transport removed the client-side TCP and TLS limits while relying on the request deadline.
- Impact Stage can return unavailable while its connection setup remains open. Repeated attempts can leave additional pending connections and goroutines.
- Evidence The loopback `TestValidateCancelsPendingTLSHandshake` reproduced a returned context cancellation with the peer socket still open through its read deadline. Go 1.26.5 `net/http.Transport.getConn` and `wantConn.cancel` explain the behavior.
- Fix Use the publication request context for the TCP dial and TLS handshake as well as the HTTP exchange. Preserve cancellation when the transport explicitly abandons a pending dial, along with its existing TLS configuration and pooling. Use `publicationRequestContext` for the Install call when it lands.

### [P2] Require exact names for the execution directories

- Location `loomspan-console/internal/publicationpack/layout.go:14` and `execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationZipAdapter.java:245`.
- Scenario A lowercase alternate spelling of `skills` can compare equal under Unicode case folding. Lowercase validation by itself admits that directory as an execution subtree.
- Impact A skill outside the documented `loomspan/skills/` tree can be accepted and passed to Framework. The authored file then disagrees with the canonical execution layout.
- Evidence The Go fixture for `loomspan/ſkills/file.yaml` returned success before the fix. Java's layout check used the same case-fold followed by lowercase sequence.
- Fix Require the exact `loomspan` and `skills` components before recognizing the subtree. Keep the original spelling in the preflight diagnostic and retain case-insensitive collision detection across the archive. Added Go and Java regressions.

### [P2] Apply the Framework alias rule to portable execution YAML

- Location `execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationZipAdapter.java:49`.
- Scenario An authored execution YAML reuses a mapping across 51 connection or executor-configuration entries. The pinned Framework's authored YAML parser accepts this and enforces a one-million logical-node limit. The Java wrapper's Compose settings used SnakeYAML's default cap of 50 collection aliases while checking reserved fields and composing runtime settings.
- Impact A pack that passes Stage and the Framework alias contract can receive `validation.status: unavailable` even with a reachable Java engine.
- Evidence `PublicationZipAdapterTest#acceptsFrameworkConfigurationWithRepeatedCollectionAliases` reproduced `Invalid YAML` with the underlying max-50 error. The shared wrapper Compose settings feed both reserved-field checking and `PublicationConfiguration.compose`.
- Fix Align the wrapper Compose setting with the pinned Framework. Go still checks expanded nodes before accepting the ZIP and the Framework checks logical expansion and recursive aliases when it processes the composed graph. The real Java Stage fixture also covers the shared executor configuration.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| One 30-second outbound budget through connection, upload, headers and body | `applicationclient/publication.go` shares the context with TLS, the request and body decoding through EOF | `TestValidateCancelsPendingTLSHandshake`, `TestStageOutboundDeadline` | Implemented |
| Manager authorization and Deleting guard before pack writes or Validate | `staging_rest.go` checks current access before reading the body. `lockOwnedApplication` rechecks under the SQL row lock. | `TestStageAdmission`, `TestPostgresStagingIntegration` check initial and racing Deleting with zero writes and calls | Implemented |
| Exact-byte namespace-scoped persistence and revision-specific real reports | `pack_store.go`, migration 3 and `staging.go` write the exact digest path and save by namespace and revision | Native SQL exact bytes and supersession tests, `TestStageRealJavaIntegration` | Implemented |
| Inclusive archive limits, invalid layout diagnostics and 64/65 offline name boundary | `publicationpack` inspects ZIP records and actual member data before acceptance | `TestPackLimits`, `TestPackLayout`, `TestPackZIPMetadata`, `TestStageAdmission` | Implemented |
| Concurrent identical uploads, reuse after success, shared retry after timeout | `postgresStagingStore.accept` locks digest selection and `stagingOperations.claim` coalesces by revision | Native SQL test, wall-clock timeout and shared retry tests, saved invalid report repeat in real Java test | Implemented |
| Offline and terminating engine, including overlap, then recovery | `engine_observer.target` eligibility, `staging.go` and `unavailableFeedback` | `TestStagePlacement` holds old and replacement Pods visible, counts zero new engine calls, and retries the original ID after authenticated recovery | Implemented |
| Go shutdown before report save, then replay | `server.go` and `staging.go` couple validation to server lifetime and keep revision metadata in SQL | `TestPostgresStagingIntegration` restarts the Go Backend and checks original revision, actor and time | Implemented |
| Pinned corpus discovery, including substitution-only collision | `publicationpack/variables.go` traverses authored nodes and their aliases in order | All 11 cases through `TestVariableFixtureCorpus` and expansion and typing unit cases | Implemented |
| Invalid blank-variable rejection and successful correction | Preflight diagnostic reason and locations in `publicationpack/pack.go`, rejection before persistence | `TestStageRealJavaIntegration` checks 400, original report preserved, zero dispatch and the corrected upload | Implemented |
| Missing references and independent Java findings | `validatePack` combines completed Java findings with every unresolved occurrence | Real Java `executor` error with three ordered unresolved occurrences, plus shared configuration alias regression | Implemented |
| Publication continuity, settings and sample handoff | Separate staged and published SQL pointers, shared effective settings, documented `testdata/staging` sample | `TestPostgresStagingIntegration`, `TestValidateWireProtocol`, `TestStageRealJavaIntegration`, Java `PublicationGenerationTest` | Implemented |

## Active Project Guardrails

- The design lens records no active guardrails. The Console's authored-content rule applies. Stage preserves the submitted ZIP byte for byte, keeps authored names and paths, and preserves valid Java issue content. Its data access is scoped by verified identity and application namespace.
- Phase 1 uses its single-process validation-attempt model and PostgreSQL application-row convention. The two readers apply the same canonical execution layout.

## Open Questions and Assumptions

None. The Java alias change follows the pinned Framework's existing logical-node rule.

## Verification Results

- PASS — `go run ./internal/buildtool framework-inputs verify` — 232 inputs match Framework `4046cbcf5fb00df8967381706585336221b0aefc`. Independently checked 358 Framework production files, including the POM, against Git blob IDs. Confirmed the locked JSLT hash and exact embedded starter bytes.
- PASS — `go test ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend -count=1` — focused baseline passed, including archive limits, fixture corpus, placement and wire coverage.
- FAIL (regressions before fixes) — `go test ./internal/applicationclient ./internal/publicationpack -run 'TestValidateCancelsPendingTLSHandshake|TestPackLayout/noncanonical_skill_directory' -count=1 -v` — reproduced both Go findings. The corrected packages passed `go test ./internal/applicationclient ./internal/publicationpack -count=1`.
- FAIL (regression before fix) — `mvn -o --batch-mode --no-transfer-progress --no-snapshot-updates "-Daether.offline.protocols=file" "-Dmaven.repo.local=$reviewReactor/repository" -s "$reviewReactor/settings.xml" -f "$reviewReactor/pom.xml" -pl engine -am "-Dtest=PublicationZipAdapterTest#acceptsFrameworkConfigurationWithRepeatedCollectionAliases" "-Dsurefire.failIfNoSpecifiedTests=false" test` — reproduced the default 50-alias cap. `$reviewReactor` is the absolute location of `execution-engine/target/pr215-offline-pin`.
- PASS — `mvn -o --batch-mode --no-transfer-progress --no-snapshot-updates "-Daether.offline.protocols=file" "-Dmaven.repo.local=$reviewReactor/repository" -s "$reviewReactor/settings.xml" -f "$reviewReactor/pom.xml" verify` — 66 wrapper tests passed on Java 21.0.2. Rebuilt wrapper SHA-256 `b34afdef187162100148cbf3a4ec1535c98b49611ffb08cf1e946abd2b95353f`.
- PASS — `go test ./internal/cloudbackend -run '^Test(Postgres(Migration|OwnerApplications|Staging)Integration|StageRealJavaIntegration)$' -count=1 -v` — baseline and final runs used disposable loopback PostgreSQL 17.12 and the pinned Java wrapper. The final run returned the exact valid sample digest, combined the engine's executor finding and unresolved references, preserved prior feedback on blank-marker rejection and checked 52 authored occurrences in the shared executor configuration.
- PASS — `go test ./internal/cloudbackend -run '^TestStageOutboundDeadline$' -count=1 -v` with `LOOMSPAN_TEST_STAGE_DEADLINE=1` — final measured delayed-header completion in 11.013 seconds and silent and partial-report timeouts in 30.009 seconds each. Identical caller pairs shared the same feedback and one retry per timeout.
- PASS — `go test -race ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` — MSYS2 GCC, `CGO_ENABLED=1` and disposable PostgreSQL.
- PASS — `go run ./internal/buildtool verify` followed by `go test ./...` — Go 1.26.5 with native Windows ACLs, Node 24.18.0, npm 12.0.2 and offline npm cache. The first verification attempt saw the test password file in the input inventory. The next run passed all Go and 612 frontend tests after the fixture file was moved to the ignored Java build directory.
- PASS — `go run ./internal/buildtool build-cloud` — linked the Full Cloud binary at Framework release `1.0.0-beta.10-SNAPSHOT`.
- PASS — `git diff --check` and `git -c core.safecrlf=false diff --no-index --check -- NUL <file>` for each untracked file — tracked and 29 untracked files checked from the repository root.

## Residual Risks and Optional Developer Checks

The existing PR 2.1.2 readiness and storage ledger and PR 2.1.3 engine observation ledger remain open for their designated environment. Local PostgreSQL and Java fixtures used loopback. Stage has no external test prerequisite beyond those inherited checks.

## Disposition

`fixes-applied`. A fresh independent review is required.
