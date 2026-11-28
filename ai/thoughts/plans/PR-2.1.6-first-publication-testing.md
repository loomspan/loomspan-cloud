# First Publication Testing Plan

## Change Summary

Verify that a Manager can publish the selected current staged revision, that a confirmed installation refers to its exact retained ZIP, and that the accepted operation can be read by ID across caller timeouts and overlapping Publishes. The full-profile gates cover the coordinator clock, live mTLS wire behavior, PostgreSQL, real Java installation, and a long POST through real local Traefik and the Go listener.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Admission and authorization | Lifecycle, advisory report, old revision or missing ZIP can affect acceptance incorrectly | Named REST route tests and direct row/count, ZIP and engine call assertions with disposable SQL. |
| Queue and process lifetime | A caller timeout resets or cancels work, tied expiry wins incorrectly, or concurrent handlers queue out of order | Controlled time and barriers for at least three queue positions, before/equal/after deadline transitions, cancellation and one dispatch. |
| Wire and placement | A client replays a potentially sent Install, fails to distinguish a definite rejection, or confirms on a replacement | Authenticated wire fixture with call counters and original Pod/JVM tests against the existing observation boundary. |
| Durability | Success escapes before commit, late A replaces B or previous P, or a failed request holds the ZIP | Real PostgreSQL transactions, paused writes, persistent scoped GET and accepted ordering/protection assertions. |
| Deployment | Only rendered YAML or the direct Go listener is exercised | Real controller and CRD, rendered IngressRoute, signed HTTPS POST, measured latency, durable GET and controller route/access evidence. |

## Existing Coverage and Environment Constraints

- In `loomspan-console/internal/cloudbackend`, `stageSQLBackend`, `postgresIsolate`, and the REST issuer fixtures exercise the real routes and startup migrations. `database_integration_test.go` restricts explicit fixtures to loopback and a `loomspan_test_*` database. Use synthetic owners, credentials and packs.
- `staging_placement_test.go` and `engine_observation_test.go` supply controlled watched Pod sets and a live authenticated instance endpoint. `internal/applicationclient/publication_test.go` verifies Stage Validate on an mTLS wire. `staging_deadline_test.go` is an opt-in real 30-second deadline test.
- `staging_java_integration_test.go` supplies the pinned Java launcher and the already verified exact pack under `loomspan-console/internal/cloudbackend/testdata/staging`. It accepts `LOOMSPAN_TEST_STAGE_ENGINE_JAR` and expects the milestone fixture classes next to the pinned JAR. Keep the Java process and generated certificates loopback-only. Use the PR 2.1.5 handoff JAR or rebuild the same pinned Framework/wrapper using its handoff procedure.
- Ordinary Go tests and installer rendering require no cluster. The production Go image, fixture issuer and local PostgreSQL have a disposable K3s precedent using an overlayfs node and generated kubeconfig. The ingress gate additionally requires a running matching Traefik 3.8+ controller and CRD with both timeout fields. Check availability of those assets during execution in the disposable setup.

## Failing Test First

- Name: `TestPublishREST` / `no_staged_revision`.
- Type: Focused REST handler acceptance with current signed Manager and a known active application with no staged revision.
- Location: `loomspan-console/internal/cloudbackend/publication_rest_test.go`.
- Arrange/Act/Assert: Register the normal backend mux, seed an authorized app with no stage, POST one valid selected revision ID, and expect HTTP 409 with `code: "no_staged_revision"` and a stage-first message. Assert no receipt fields and zero engine calls.
- Expected pre-fix failure: The Publish path falls through the existing router and returns 404 instead of the scoped 409 JSON response. Use the normal router and test fixture, avoiding a compile-only failure from referring to missing production symbols before running the test.

## Tests to Add or Update

### 1. `TestPublishREST`

- Type: Focused signed REST route and request contract test.
- Location: `loomspan-console/internal/cloudbackend/publication_rest_test.go`.
- Proves: Exact POST and GET paths and JSON shape, valid Manager bearer, malformed/missing credentials (401), verifier failure (503), application access precedence, no-stage conflict, and deleting conflict with `reason: "Deleting"`. Verify wrong Content-Type, missing selection, invalid JSON and trailing JSON fail admission. Check startup JSON behavior on the serving handler.
- Inputs/fixture: Existing signed issuer and owner application fixture, small JSON selection, malformed bodies, wrong namespace, and other owner. Record exact response fields for each path.
- Doubles or boundary isolation: A durable fixture or a narrow store double behind the runtime. Measure Java call counters and reject attempts to reserve an ID from pre-admission checks.
- Edge cases: Deleting with stale, already-published and otherwise publishable selection. GET with a valid Manager retains read access under the deleting lifecycle.

### 2. `TestPublicationRequestIntegration`

- Type: Real PostgreSQL, exact ZIP storage and signed Cloud REST integration, with controlled authenticated engine.
- Location: `loomspan-console/internal/cloudbackend/publication_integration_test.go`.
- Proves: Upgrade 00003 to 00004 while keeping persisted staged ZIP/revision, settings and advice. Under the application lock accept and persist namespace, revision, actor, version, immutable ZIP reference and acceptance order. Hold Stage/admission transactions to prove that neither current pointer nor selected revision can be read from a stale transaction, and hold/observe a success commit to prove no success escapes early. Verify GET reads committed state with no engine calls.
- Inputs/fixture: Signed owner(s), staging revisions A/B, serving P, staged validation reports including one cached success with fresh engine failure, and digest-verified ZIPs using `packStore`. Compare direct SQL snapshots around early returns and real engine requests.
- Doubles or boundary isolation: Explicit native PostgreSQL and owned temp files. Use a wire peer for Validate/Install and controllable snapshot identity. Use SQL transactions or barriers for concurrency without assuming real clock scheduling.
- Edge cases: After publishing A while still staged, repeat for a 200 no-op. Replace the JVM or Pod with an empty namespace snapshot and repeat. Stage B, then select A twice to get the same two-ID warning. Delete only the scoped retained ZIP before admission and verify 409 re-upload. An authenticated foreign owner and unrecognized namespace cannot accept. An authorized Manager sees byte-identical 404s for a missing or foreign request ID. Hold a real accepted request long enough with controlled time to GET pending, then let it complete in order, GET the same ID again, and compare dispatch counts by unique version.
- Edge cases: Invalid candidate (422) with fresh authored diagnostic, missing and blank occurrence feedback (422), Validate unavailable (503) with no partial advice, and engine rejection with unchanged status/text including whitespace. All carry the stable ID, round-trip through GET, retain staged/current pointers and release that request's outstanding protection. ZIP digest, same-namespace reference, and any active protections from other requests persist. Test that duplicate terminal persistence cannot change the first confirmation and a temporary SQL failure cannot cause a second Install.
- Edge cases: Complete A with a late snapshot first when no newer operation exists, then with B pending/successful/failed. Assert both records' own states and times, latest acceptance order without using timestamp tie-breaking, P's preservation when the later B failed, and no corrective install. Include a same-application overlapping Stage/Publish under the shared row lock and independent progress for a different namespace.

### 3. `TestPublishQueueDeadline`

- Type: Deterministic coordinator test with controlled clock and synchronization barriers.
- Location: `loomspan-console/internal/cloudbackend/publication_test.go`.
- Proves: With A and B ahead of C, move C forward without changing its first queue deadline. Just before 90 seconds C remains waiting. If still held at 90, return HTTP 202 pending with original ID, operation and target version, and preserve its place. Release predecessors and observe exactly one ordered C dispatch and outcome. Re-run with C eligible just before and exactly at 90, including when the timer wakes the waiter before the dispatch goroutine runs. Keep the original POST open through the ordinary result and separately exercise its own unconfirmed result after dispatch.
- Inputs/fixture: Production duration constants, scripted validation/Install outcomes, controlled terminal transitions, separate application queue and one ended HTTP context.
- Doubles or boundary isolation: Use Go's controlled goroutine time or an injected internal clock with explicit barriers. Keep all real network and SQL out of exact equality assertions. Drive the same queue state transitions the handler uses. Exercise the independent SQL and mTLS cases at their boundaries.
- Edge cases: Head entry may never wait in queue. Compare actual scheduled eligibility against queue expiry even when callbacks are delayed. Later caller cancellation and earlier 202 responses must leave service workers running. Server shutdown must cancel wait and confirmation workers before SQL closes.

### 4. `TestPublishConfirmation` and `TestPublishPlacement`

- Type: Clock-controlled orchestration and authenticated placement/observation integration.
- Location: `loomspan-console/internal/cloudbackend/publication_test.go` and `publication_integration_test.go`, reusing the watched Pod and mTLS peer helpers from `staging_placement_test.go`.
- Proves: Possible dispatch lost at second 4 or silent through second 30 starts an immediate original-identity refresh and the two independent deadlines at the relevant moment. A blocked first refresh consumes both windows. Verify caller unconfirmed at start plus 30, and B released when A confirms at start plus 45 or when start plus 60 arrives. After expiry capture A on the same Pod/JVM with no newer acceptance, with B still pending, after successful B, and after rejected B. Verify each state and pointer with test 2's real SQL cases.
- Inputs/fixture: A/B target versions, planned refresh responses with missing namespace, wrong version, changed JVM under same UID, replacement UID with matching target version, and fresh matching original snapshot. Use a held authorized Console stream. Count actual snapshot and internal API requests relative to route boundaries.
- Edge cases: Disconnected and terminating single pod each yield an accepted failed request and distinct diagnostic. Hold two visible UIDs for the entire new request and assert zero new Validate or Install while preserving the separate case where an already dispatched request can refresh its still-observed original UID/JVM. Change placement after Validate so Install rechecks eligibility. Cover the eligible Ready=False sole Pod with authenticated empty namespace snapshot.
- Edge cases: 204 triggers a fresh routing observation independently of GET. An old, retired, nonmatching or disconnected snapshot never confirms. Wrong identity produces no replay to the original or replacement. Refresh continues after a pending/unconfirmed HTTP response until successful persistence or server shutdown.
- Hold the successful write for A while a fresh authenticated snapshot confirms its version. Verify it releases B's dispatch at observation time and A's POST only reports success after its confirmation transaction commits.

### 5. `TestInstallPublicationWire` and `TestPublishOutboundDeadline`

- Type: Local authenticated HTTP protocol and opt-in production wall-clock integration.
- Locations: `loomspan-console/internal/applicationclient/publication_test.go` and `loomspan-console/internal/cloudbackend/publication_deadline_test.go`.
- Proves: The Install wire uses the original pack bytes, exact metadata names, full runtime settings, assigned namespace/version, explicit `{}` values and mTLS. Record 204, exact complete rejection, no dispatch on connection/TLS failure, and one wire attempt in each case with partial write, dropped connection, partial diagnostic, unexpected response or redirect. Assert redirect target receives zero requests. Read failures after transmission lead to confirmation. Use fixture HTTP counts at both possible peers.
- Inputs/fixture: Existing stage mTLS certificates and installation DNS identity, plus scripted before-handshake close, successful slow Validate, Install 204 headers at 25 seconds, drop at 4 seconds after read, and silence through the fixed 30-second Install deadline.
- Doubles or boundary isolation: Keep in-memory clock tests for strict queue and relative confirmation boundaries. The real wire test uses the production exchange budgets and tolerant local event measurements, without relying on a precise scheduler wake. A held refresh fixture records start time and observed calls. For Validate include silent and incomplete report cases. Document real timeout, 503 with same durable ID, and zero Install. Verify a successful slow Validate plus Install completes after more than 30 seconds combined. An opt-in matched test skipped by the ordinary suite cannot count as acceptance.
- Edge cases: Preserve complete multiline valid UTF-8 and control characters through the Install result and durable REST round trip. An incomplete response must not produce truncated public text. Existing 16 MiB Validate and 32 MiB Stage diagnostic boundary tests remain regression tests.

### 6. `TestPublishRealJavaIntegration`

- Type: Signed HTTP, disposable PostgreSQL and pinned Java with direct mTLS.
- Location: `loomspan-console/internal/cloudbackend/publication_java_integration_test.go`.
- Proves: Create and Stage original sample bytes, Publish the accepted revision with explicit default settings/empty values, and assert HTTP 200/GET agree on the original ID, version and confirmation time. Read the confirmed version-to-revision/ZIP relation and compare bytes to the original. Observe the same application ID and version on the original Pod/JVM with authenticated fresh refresh and expected active trace policy. Java's access log should show fresh Validate after Stage and exactly one Install. Repeat the selected revision and confirm the already-published response with zero new Java calls.
- Inputs/fixture: Follow `TestStageRealJavaIntegration` and the PR 2.1.5 handoff for the pinned JAR and exact sample pack. Reuse the milestone fixture and temporary CA, issuer, and pack mount.
- Edge cases: Launch the original empty-JVM publication case with an authoritative single eligible observation. Confirm Phase 1 routing evidence is available for the Invoke handoff.

### 7. Long Publish through K3s/Traefik

- Type: Required disposable deployment acceptance. The existing installer/HTTP policy tests supplement this run.
- Location: Production `loomspan-console/deploy/k3s/manifests/ingress.yaml`, `identity.yaml`, and `backend.yaml`, the production Dockerfile, and the [K3s README](../../../loomspan-console/deploy/k3s/README.md). Preserve reproducible fixture instructions and results in the implementation handoff.
- Provision a new local node and separate fixture bridge with a default route, using the PR 2.1.4 K3s 1.34 overlayfs precedent where supported. Use only the kubeconfig generated inside that node, for example `docker exec <owned-node> kubectl --context default ...`, and keep its API unexposed. Use the production Linux Go build and container image, disposable Postgres, HTTPS issuer and temporary certificate material. Reuse the K3s fixture testissuer and local mount/projection technique. Create the production namespaces, relevant Service/ServiceAccount/RoleBinding and management credentials so the actual Cloud process runs `NewInCluster`. Use disposable pack storage and the engine Pod selector with a controlled peer that serves Console snapshots and validates the management mTLS and Console key and tracks Validate and Install on the actual wire. This gate can use the controlled peer because the pinned Java gate separately proves the real Install.
- Start a running version-tagged Traefik 3.8+ with the matching served CRD. If bundled Traefik lacks the fields, disable it in the new node and use a compatible controller/chart and its matching CRDs with CRD provider enabled and `websecure` reachable through a loopback-only port. Apply the repository IngressRoute with the usual host and TLS Secret substitutions. Verify served CRD, controller version, live object and absence of route errors. Obtain an access log or equivalent explicit router/service evidence for the exact POST, including the priority-300 Publish route and 210-second read/write settings. Use trusted fixture CA and host/SNI with `curl.exe --cacert <fixture-ca> --resolve <fixture-host>:<https-port>:127.0.0.1` or an equivalent loopback HTTPS client that verifies certificates. Keep the backend port private and send the timed request through Traefik's HTTPS entrypoint.
- Create and Stage A, start A's Publish, and wait for the peer to observe A's fresh Validate. Stage B while A's fresh validation or Install is held. Quickly accept B and use engine-controlled latency to hold it until A loses its reply and the 60-second hold starts from that loss. Example timeline for margin: A's Validate takes about 8 seconds and Install reply drops about 15 seconds after dispatch, B is admitted during A's validation, A's ambiguous confirmation never matches, and B's own Validate and acknowledged Install consume about 12 and 15 seconds. Distinguish Stage validation from the later Publish attempt using the retained bytes and per-revision call order. Verify B is eligible at release within its original 90-second queue window. Observe B's ordinary HTTP 200 between elapsed 90 and 210 seconds, authenticated durable GET agreement, current pointer B, and exactly one Install per target version. Capture the caller timing, peer events and final SQL/GET state without printing bearer credentials or private keys.
- Tear down only the local named fixture resources. If the required controller or served schema cannot be obtained within authorized scope, retain exact attempted setup, errors and missing prerequisites, and return the ingress acceptance gate unresolved. Port-forward to Cloud, rendered YAML, a sleepy upstream, and a generic ingress route do not establish this result.

## Safe Verification Commands

Run from `loomspan-console/` unless the fixture handoff specifies a different directory.

- Focused: `go test ./internal/cloudbackend -run '^(TestPublishREST|TestPublishQueueDeadline|TestPublishConfirmation|TestPublishPlacement)$' -count=1 -v` and `go test ./internal/applicationclient -run '^(TestValidateWireProtocol|TestInstallPublicationWire)$' -count=1 -v`.
- Related suite: `go test ./internal/cloudbackend ./internal/applicationclient ./internal/publicationpack ./cmd/loomspan-cloud ./deploy/k3s -count=1`.
- Disposable database: Set `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` to an explicit loopback fixture with privileges to create isolated test databases, as in the installer README. Run `go test ./internal/cloudbackend -run '^(TestPostgresMigrationIntegration|TestPublicationRequestIntegration)$' -count=1 -v`.
- Pinned Java: In the same disposable database session, set `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to the absolute verified packaged JAR path and run `go test ./internal/cloudbackend -run '^(TestStageRealJavaIntegration|TestPublishRealJavaIntegration)$' -count=1 -v`. Verify both cases ran.
- Real outbound deadlines: Follow the existing fixture gate using `$env:LOOMSPAN_TEST_STAGE_DEADLINE='1'` for the shared Stage/Publish timing checks, and run `go test ./internal/cloudbackend -run '^(TestStageOutboundDeadline|TestPublishOutboundDeadline)$' -count=1 -v -timeout=12m`. Record elapsed events and clear test-only environment settings after the fixture.
- Race: With `C:\msys64\mingw64\bin` on PATH and `CGO_ENABLED=1`, run `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1`.
- Full safe suite: `go test ./...`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool build-cloud` and `git diff --check`.
- Disposable ingress: Run the preceding HTTPS fixture scenario with an explicit local node, then record its actual resolved commands, controller and CRD identities, route and timestamps in the implementation handoff.

## Optional Developer Checks

- The [PR 2.1.2 readiness and storage ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) and the [PR 2.1.3 observation ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification) remain open pending their designated environment prerequisites. Their required checks for those tickets remain independent of this local ingress run. Query no ambient K3s context or external services for these checks.

## Exit Criteria

- [x] A red REST test fails on the missing Publish route before implementation.
- [x] New and related Go checks pass, with the production race and buildtool verification commands exercised.
- [x] Explicit database and pinned Java tests run without skips and prove durable acceptance, SHA-256 and byte fidelity, single dispatch, terminal state lookup and current observation.
- [x] Controlled tests prove the first queue deadline, exact equality rule, original identity and relative confirmation windows, while real mTLS timing proves separate exchange budgets and an Install response at 25 seconds.
- [x] The actual local HTTPS route succeeds after 90 seconds with a durable confirmed B record, single dispatch evidence and the production timeout classifier. The handoff records any failed or unrun gate as such.
- [x] Each ticket acceptance criterion maps to executable evidence in the implementation plan and final verification.
- [x] Automated and deployment fixtures use only disposable resources. Optional designated-environment checks remain unexecuted and retain their ledger status.
