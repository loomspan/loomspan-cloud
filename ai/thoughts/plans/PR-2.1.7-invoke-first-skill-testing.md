# PR 2.1.7 Invoke the first published skill testing plan

## Change Summary

Exercise the first authenticated Invoke through its public REST handler and the shared Cloud operation. Prove the critical gates and error distinctions with observable request counts. Then run the production Full Cloud route through disposable HTTPS K3s with the pinned Java wrapper, native Postgres and persistent fixture storage. Re-run the Console-only browser diagnostic workflow against pinned Framework.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Permissions, lifecycle, publication | A signed nonowner, Deleting app or row without a confirmed pointer could dispatch | Ready-mux signed REST tests and native SQL fixtures, including a Ready peer already hosting the namespace. |
| Discovery | Stale, terminating or disconnected observation could route, or Invoke could probe | Live controlled watch/Console session, explicit transition barriers, per-path request counts and a deliberately different observed version. |
| Request wire | Raised limit, hidden metadata or precision conversion could alter input | Exact public-byte tests with and without Content-Length, synthetic client capture and real Java including mixed-case signed owner and exact body sizes. |
| Response wire | Broken envelope could masquerade as an engine decision, or session identity could be lost | Complete and incomplete mTLS fixtures, exact string assertions and independent response capture at the real Java controller. |
| Deadlines and replay | A short timeout could cap a long skill or ambiguous transport loss could hide a prior execution | Real 75-second header/body faults under the 90-second outer deadline, one attempt under proven-unsent and uncertain loss, ingress success above 30 seconds, cancellation with Java completion. |
| Deployed durability and regression | A local mock could hide ingress, Java, mount or standalone regressions | Private disposable K3s with real ingress workload, retained trace digest after engine replacement and migrated Windows browser smoke. |

## Existing Coverage and Environment Constraints

- The previous [Go and ingress policy tests](../../../loomspan-console/internal/cloudbackend/http_policy_test.go) establish exact route matching and long Console streams. `engine_observation_test.go` supplies a controlled authenticated watch and Console peer and can gate fresh probes. `applications_rest_test.go` supplies a signed issuer and auth checks. `staging_java_integration_test.go` and `publication_java_integration_test.go` supply the native database, wrapper launcher, deterministic ZIP sample and verified metadata.
- `InvocationControllerTest.java` and `InvocationCutoverTest.java` already cover the Java response shape, delimiter/number fidelity, pre-session and started errors, caller cancellation and Framework active-generation admission. Extend the existing test fixture. New tests cover the Go boundary and independently compare the IDs from that Java controller with public REST.
- Standard Go tests use loopback and synthetic fixtures. The native tests need a separately owned Postgres fixture, loopback port, `loomspan_test_*` DB, role with CREATE DATABASE and a fixture password file. The real Java tests use an absolute pinned JAR path with sibling compiled test-only classes, Java 21 and temporary mTLS/trace paths. Each required fixture-enabled gate needs an explicit pass.
- Disposable K3s needs Docker with the proven privileged K3s 1.34 overlayfs configuration, Traefik 3.8 supporting per-router budgets, the pinned wrapper and private fixture images. Follow the [PR 2.1.4](../implementation/PR-2.1.4-owner-applications.md#required-isolated-pod-acceptance) and [PR 2.1.6](../implementation/PR-2.1.6-first-publication.md#disposable-https-ingress) handoffs for working runtime and pinned image/CRD inputs. Use explicit temporary credentials and a generated fixture CA. The only host mapping is a reserved loopback HTTPS port and all Kubernetes calls use the named fixture node's own kubeconfig.
- The standalone gate is native Windows with Java 21, Maven, pinned Framework source, Node/Playwright and Chromium. Keep Windows ACL-sensitive verification in the environment used by the earlier handoffs. The race job needs cgo and MSYS2 GCC as documented in `loomspan-console/AGENTS.md`.

## Failing Test First

- Name `TestInvokeRouteRequiresBearer`
- Type Go HTTP adapter regression
- Location `loomspan-console/internal/cloudbackend/invocation_rest_test.go`
- Arrange a ready backend using the existing signed REST fixture. POST the exact Invoke route with legal JSON and no bearer. Require 401 and a JSON message. Verify the application store and engine see zero operations. Separately verify exact Invoke gets startup JSON 503 while runtime is absent.
- The ready mux returns the generic 404 before route registration. Record the initial red result before route changes, then repeat after the fix.

## Tests to Add or Update

### 1. `TestInvokeREST` and `TestInvokeBodyLimit`

- Type Go HTTP handler and unit tests.
- Location `loomspan-console/internal/cloudbackend/invocation_rest_test.go`.
- Use the normal bearer verifier with owner and nonowner synthetic tokens. Supply narrow application and dispatch doubles following existing handler conventions. Assert 401 for missing and invalid credentials, 503 for unavailable issuer or failed permission lookup, and identical 404 form for missing or inaccessible names. Verify authorization precedes body consumption. See the native case for joined publication evidence.
- Send the authorized combinations for Deleting, disabled, no durable publication, no target and available target. Check exact statuses and reasons, absence of Retry-After on disabled, no result or session fields on pre-start rejection and zero dispatch for each rejection. Test no false `not_yet_published` on durable database failure.
- Test media type, absent/non-object input, top-level arrays, empty/non-string skill, trailing tokens, and ordinary valid empty input. Ensure client-supplied caller, namespace, version and view fields never affect derived metadata. Preserve nested values and unrounded JSON numbers including large integer, decimals and exponent spellings in the trusted exchange.
- Construct valid byte-counted bodies with a single ASCII string. Test exact limit, one above, and a limited-size valid prefix followed by excess whitespace. Exercise Content-Length and a true chunked network request where the client cannot compute it. Count the extra byte before decoding, exclude headers and derived metadata, and assert 413 carries `body_too_large`, the byte limit and a skill-did-not-start message. Confirm the exact accepted payload reaches dispatch once.

### 2. `TestInvokeWire`

- Type Go Cloud-only mTLS client boundary.
- Location `loomspan-console/internal/applicationclient/invocation_test.go`.
- Reuse the local mounted-client fixture from publication tests. Verify HTTPS Pod-IP credentials and DNS SNI, trusted URI in the authenticated management cert, exact method/path/media type, ordinary required request fields and the byte-exact caller object fields. No caller bearer, Console API key, publication pin, view or transfer replay.
- Return JSON-looking and empty string results, whitespace and Unicode in exact strings, a realistic ID, a failure with complete issues/ID and a pre-session error with no ID. Assert the public response projection also strips `executionView`, `debug` and `diagnosis`. Preserve case and whitespace in genuine messages and IDs.
- Record a trusted 503 with a complete message and an authenticated 503 with interrupted/incomplete JSON after headers. Assert the confirmed rejection classification and exact message or fallback respectively. Send intermediary-looking HTML errors, malformed 200 including missing ID, partial non-503 JSON, redirects and silent handoff. Assert unknown for every ambiguous result and zero followed redirects. Use a counted listener that rejects TLS before authenticated connection handoff or a counted dial failure to establish the proven-unsent result with one connection attempt and zero Invoke requests.
- Count accepted calls under abrupt loss and request cancellation. Use zero retries at the application or transport level. Return a completed response after a header delay above the diagnostic-client cap in the timing suite.

### 3. `TestInvokePlacementIntegration`

- Type Go full REST service integration with disposable native Postgres, controlled K3s API watch and authenticated Console/Invoke peer.
- Location `loomspan-console/internal/cloudbackend/invocation_integration_test.go`.
- Build valid staged and publication journal rows using existing fixture paths and the real joined pointer. Seed an authorized Deleting row with enabled requests, durable publication and eligible Ready observer. Assert 409 `Deleting`, zero Invoke and unchanged publication. Restore fixture state, then exercise disabled, null pointer despite existing journal and live namespace, inaccessible, missing namespace, failed/stale connection, not Ready, terminating, and watch unsynchronized. Use mutable SQL only inside the disposable database and restore each case independently.
- Take baseline method/path counts after the observer has an authenticated Ready namespace, leave the observed version different from the durable version, and return 200 for one Invoke. With controlled watch and stream unchanged, assert only the actual Invoke counter increments and that instance snapshot, activity cursor and probe counts have no delta. Explicitly break the live Console stream, gate the reconnect probe, verify pre-start rejection while only disconnected evidence is retained, then wait for an authenticated fresh snapshot. Recheck success only when that snapshot includes the exact namespace. Use fixture synchronization barriers to prove order.
- Establish eligible placement and keep that observation live during both transport cases. First, induce a provable pre-handoff dial or handshake failure for the fresh Invoke connection while leaving the Console stream established. Assert exact 503 JSON fields `outcome: "rejected_before_execution"`, `reason: "no_eligible_engine"` and `message: "Could not reach the selected engine. The skill did not start."`. Assert one outbound attempt and zero Invoke requests at the engine. Then let the authenticated peer accept one exact Invoke and reset the connection without a response. Assert 502 `outcome: "unknown"`, a warning that retry can repeat side effects, one outbound attempt and one engine Invoke. Count attempts independently of accepted requests to detect retries in both cases. Use a fresh seeded eligible state for each case.

### 4. `TestInvokeOutboundDeadline`

- Type Opt-in Go loopback transport/deadline test with controlled mTLS peer.
- Location `loomspan-console/internal/cloudbackend/invocation_deadline_test.go`.
- Gate real wall-clock cases with `LOOMSPAN_TEST_INVOKE_DEADLINE=1`. Start the clock before dialing and measure through response EOF. Complete a legal response delayed beyond 30 seconds, drop one response after accepted dispatch, hold first headers through 75 seconds, and flush partial JSON before holding the remaining body beyond the budget. Run independent slow peers in parallel, each with its own counters. Assert successful delayed result below 60s and prompt loss or deadline at roughly 75s before the 90-second public deadline. Use tolerances that distinguish both early diagnostic timeout and outer deadline. Count one accepted dispatch per case. The post-handoff timeout and reset cases must return 502 unknown with a single exchange, proving that the raw transport error is insufficient to classify an exchange as unsent.
- Use a short test-owned parent context to check effective shorter deadline and cancellation. Existing Java cancellation coverage observes an invocation already started continuing after HTTP peer disconnect. The real HTTP integration should additionally use a completion barrier and counters showing Java ran once when Go's caller left.
- Retain the exact Publish 210s and Validate/Install 30s fixtures and shared Console stream verification.

### 5. `TestInvokeRealJavaIntegration`

- Type Real Go REST service integration with native Postgres, packaged pinned wrapper and test-only milestone Spring configuration.
- Location `loomspan-console/internal/cloudbackend/invocation_java_integration_test.go`, `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/MilestoneExecutorConfiguration.java` and fixture evidence class in that package.
- Use the existing Stage/Publish Java launcher with an absolute JAR and the compiled fixture classes. Stage the unchanged reference-free ZIP sources, check retained SHA-256, Publish and GET the journal status and compare the Console observation's namespace/version and Pod/JVM. Invoke `hello`, `fail` and `{}` input with views off. Compare captured top-level ID and status from the real internal HTTP replies to public REST. Pre-session validation must supply issues but no ID in either actual response. Post-session failure must preserve message and ID. The success is `staged/hello` and must include a nonblank ID.
- Capture actual Java request/response metadata independently with a test-only servlet observation hook or equivalent real-wire fixture method. Wrap only the Invoke endpoint to capture the typed caller fields, namespace, count and top-level response fields. Be mindful that a request wrapper has to tee bytes as Java reads them and avoid recording large payloads or changing read semantics. Recording response identity must use the actual outgoing Java JSON, independently of Go decoding. Keep first-party execution and authentication active and emit only required synthetic fields. Correlate one request/response at a time with a sequence counter.

### 6. Disposable deployed Phase 1 walkthrough

- Type Local deployment acceptance through trusted HTTPS ingress.
- Location `loomspan-console/deploy/k3s/phase1-acceptance/verify.ps1` and `README.md` and the Java evidence fixture. The scripts are Step 4 deliverables. The runner should reject absent prerequisites or ambiguous fixture identity before deployment and emit structured evidence plus nonzero exit on any failed assertion.
- Build or import the Linux Full Cloud image with the verified linker version and the real pinned Java engine image plus compiled fixture classes only. Use repository namespace/identity assets, one real Java engine with the repository selector/mTLS readiness, ordinary Go `NewInCluster`, production service, actual Traefik CRD and a native isolated Postgres and fixture issuer. Apply the production IngressRoute with synthetic hostname and ingress TLS Secret. Verify DNS/SNI/CA, priority 200 and effective 90s read and write budgets. Record fixture node, backend and engine identities and only the Secret names and key names as needed.
- Begin with zero application rows. Mint fresh normal REST-audience bearers, including `Owner@Example.com` and a distinct nonowner. Prove Create 201 and repeat 200 with the same `applicationId == namespace`. Observe signed Invoke returning 409 before publication and same 404 for inaccessible as missing, with no Java Invoke delta. Stage the exact bytes and compare durable ZIP digest. Require valid report, `echo`, empty variable findings, confirmed Publish/GET, one durable version tied to the staged revision and an authenticated Console observation naming that namespace and version.
- Assert `hello`, `fail` and pre-session validation result/field parity with Java, including the ID and no-view fields. The real Java request observation must record the exact caller object `{"issuer":"loomspan-cloud","subject":"owner@example.com","roles":[]}` and the same namespace. Compare the session ID dynamically with the runner. Reissue real synthetic inputs for disabled and offline placement and compare counters. Use the native controlled watch for a deterministic terminating state and Console reconnect proof.
- Run the delayed Java executor below 60 seconds with an actual elapsed duration above 30 seconds and the expected real result and nonblank ID. Generate two byte arrays with exact sizes of 20,971,520 and 20,971,521 bytes for the public body. Use an ASCII string and measure the full serialized envelope. Confirm the boundary invocation reaches Java once and returns a small known result and an ID. The excess request returns the Go 413 outcome and produces no Invoke at Java. Run both as explicit Content-Length and chunked requests through ingress. Repeat the exact-size request at about 300 KiB/s with the fast large-input executor to exercise the local read-budget override after 60 seconds. Record path, active route, read/write budgets, byte lengths, elapsed times and engine counts. Keep these local checks distinct from the designated HTTPS responder ledger.
- Prove at least one real Java invocation completed while Go lost the response. Test-only behavior can wait to release the response beyond the 75-second exchange only after the real executor and Framework have finished, using a one-shot synthetic trigger. Assert 502 unknown before 90 seconds and matching single invocation evidence. Use controlled-peer partial and dropped responses for exact fault injection alongside this run.
- Use the same real started-failure ID under default `ONERROR` to find the completed `<namespace>/<sessionId>.<traceId>.execution-trace.ndjson` on the mounted trace directory. Wait with a bounded retry for the writer's atomic rename. Verify terminal `TRACE_COMPLETED`, canonical entry namespace, and same relative path and digest from both management and engine mounts. Replace only the fixture-owned engine Pod via Deployment rollout, wait for a new UID and readiness, and hash the same path from the new engine mount. Keep the native DB and single-node durable root alive through this transition. The SQL publication pointer remains durable, even while the newly observed engine awaits Phase 2 restoration.
- Review fixture cleanup in the failure path and after success. Remove only runner-owned containers, storage, bridge and generated credentials. Record synthetic evidence, image and wrapper provenance, versions, command, route budgets and digests for Phase 2. Never use ambient kubeconfig, external PostgreSQL, live issuer, or active cluster resources.

### 7. Console-only diagnostic smoke

- Type Existing local browser end-to-end regression.
- Location `loomspan-console/scripts/verify-framework-target.ps1` and the migrated Framework target fixtures.
- Launch the canonical Console-only executable with paired access and the pinned loopback Framework target. Assert unauthenticated rejection, pairing, authenticated connection and a known recorded model response in Chromium for `default / trace-single-attempt-success / session-single-attempt-success`. Compare both binary version outputs to the verified Framework pin. Record the browser outcome and trace evidence in the Phase 2 handoff.

## Safe Verification Commands

Run from `loomspan-console/` unless specified.

- Red `go test ./internal/cloudbackend -run '^TestInvokeRouteRequiresBearer$' -count=1 -v`.
- Focused `go test ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s/... -count=1`.
- Broad ordinary `go test ./...`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud`. Use `go run ./internal/buildtool framework-inputs verify` and `go run ./internal/buildtool framework-inputs version` for pin validation. Use `./build/loomspan-console.exe --version` and `./build/loomspan-cloud.exe --version` for native Windows artifact checks.
- Pinned Java from `execution-engine/` using `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework`. The [byte-verified offline rebuild](../implementation/PR-2.1.5-stage-and-validate.md#local-verification) is available if pinned dependency acquisition fails. The Java suite must include InvocationController and InvocationCutover and provide current fixture classes.
- Explicit fixture setup exports `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, `LOOMSPAN_TEST_PGPASSWORD_FILE` and `LOOMSPAN_TEST_STAGE_ENGINE_JAR`. Set `JAVA_HOME` for Java 21 when necessary. Set `LOOMSPAN_TEST_STAGE_DEADLINE=1` and the planned `LOOMSPAN_TEST_INVOKE_DEADLINE=1` only in the fixture shell.
- Accumulated native phase verification with fixture setup above uses `go test ./internal/cloudbackend -run '^(TestPostgres(Migration|OwnerApplications|Staging)Integration|TestPublicationRequestIntegration|Test(Stage|Publish|Invoke)RealJavaIntegration|Test(Stage|Publish|Invoke)OutboundDeadline|TestInvokePlacementIntegration)$' -count=1 -v -timeout=12m`. Check explicit PASS for each expected test. Enable every applicable timing and fixture gate for this run.
- Race with the documented MSYS2 `PATH` and `CGO_ENABLED=1`, using `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1 -timeout=12m`.
- Deployed local verification uses the Step 4 runner command `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar`. It targets only its newly created fixture node via `docker exec <fixture-node> kubectl --context default`. The argument resolves to the verifiably pinned JAR with current test classes.
- Standalone acceptance `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource ../../loomspan-framework` and change hygiene `git diff --check`.

## Optional Developer Checks

None for local implementation acceptance. Live Supabase email-code belongs to the post-V1 suite.

## Deferred Designated-Environment Gates for Phase 1 Sign-off

The existing operator-designated [PR 2.1.2 ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) and [PR 2.1.3 ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification) retain their original commands, prerequisites and approved deferral. They include installed encrypted Longhorn, actual cross-node exclusion, installed identity and CNI enforcement, designated HTTPS responder checks and startup/recovery with designated dependencies. Keep isolated topology, wire and storage evidence labeled with its actual environment. Local implementation can proceed. Phase 1 sign-off requires actual verification recorded in both designated ledgers.

## Exit Criteria

- [x] The signed Invoke route red test initially returns the missing-route status and passes after implementation.
- [x] New targeted, ordinary broad/race and explicitly fixture-enabled Go tests pass, including proof of zero pre-dispatch calls, zero probes on an established generation, no replay, and bounded outbound and public timing.
- [x] With an eligible placement already selected, the proven-unsent case returns the exact 503 with zero engine requests. A reset or timeout after possible dispatch returns 502 unknown. Counters show one attempt for each exchange.
- [x] Current pinned Java and both supported Go profiles build and verify. The real Java session parity test covers all three cases. The existing Console-only Chromium smoke shows the known Framework trace.
- [x] The portable deployment runner reproduces the no-app-to-Invoke walkthrough through the real K3s ingress and Java wrapper, including owner claim normalization, durable Stage/Publish correlation, real ingress delay, fixed and chunked byte boundaries, slow ingress upload, and the changed-Pod identical trace digest.
- [x] Evidence is recorded against every ticket acceptance criterion in the implementation handoff. The walkthrough and generated outputs use only the disposable fixture environment. Deferred ledgers retain their open status and actual outstanding checks.
