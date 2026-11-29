# Deployed publication lifecycle testing plan

## Change Summary

Finish the Phase 2 verification on the final checkout using the signed REST path through real disposable Traefik, Full Cloud, PostgreSQL and Java. Add the composed timeout, worked variables and Manager scenarios, complete deployed original-exit coverage, and build both binaries. Record exact check boundaries in the implementation handoff. [Implementation plan](PR-2.2.12-verify-phase-two-lifecycle.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Admission and time policy | A submitted request may still be in transit, or a fixture can exercise the wrong router | Java admission marker before mutation, live route budgets, correlated durable and authenticated generation observations |
| Restore | A fresh Manager publication could hide broken automatic recovery | Committed intent and history checks before and after restoring original version on replacement, with no new Manager acceptance |
| Namespace configuration | Signed Cloud IDs differ from the authored executor key and settings can leak between generations | Locked corpus, only namespace key rebound, built provider and invoked executor checks for each namespace before/after cutover and restore |
| Request results | Lost caller or Java replies may be mistaken for the same case, or latest may overwrite historical outcomes | Client-side disconnect after admission, delayed Java reply after applying, same-session evidence, independent receipt, latest, durable and live values |
| Persistent operations and transfers | A successful REST envelope could conceal duplicate audit events, altered archives or authorization leakage | Exact action fields/order, matched receipt IDs and owner, original byte/digest comparison while engine is offline, cross-owner negative |
| Build and provenance | Stale Java or browser artifacts can make results misleading | Materialized pin vended by buildtool, fresh fixture classes, matching embedded starter and wrapper, canonical native builds |

## Existing Coverage and Environment Constraints

- Reuse `platform/deploy/k3s/phase1-acceptance/verify.py` and `verify.ps1`. The current runner uses a locally scoped Docker endpoint, cached images, a single disposable K3s node, repository manifests, local mTLS and a signed test issuer. Use its observation and interruption controls. The single-node fixture can verify application behavior and actual Traefik budgets. Hosted infrastructure and designated production-like storage tests have separate ledgers.
- PR 2.2.5 covers the increase/decrease, inspector and sustained route changes. PR 2.2.8 covers exact synthetic clocks and native concurrent operation order. PR 2.2.9 covers real deployed process cuts and replacement, with the candidate proven-exit addition planned here. PR 2.2.10/11 cover signed status/admission and logging, including injected persistence failure. Rerun the final-checkout cases listed below. [Research evidence inventory](../research/PR-2.2.12-verify-phase-two-lifecycle.md#existing-tests-and-fixtures)
- The local fixture needs the cached K3s, Traefik, PostgreSQL 17 and Java 21 images and both exact-hash Traefik manifests. The existing defaults locate the cached CRD/RBAC under `platform/build/pr216-fixture`. Reuse the approved current node tooling and OpenSSL. No remote Docker endpoint is used.
- Native tests use disposable PostgreSQL with `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, `LOOMSPAN_TEST_PGPASSWORD_FILE` and the absolute `LOOMSPAN_TEST_STAGE_ENGINE_JAR`. Run loopback and Docker work through the permitted local execution mode. Keep password contents out of output. Use the pinned Java wrapper and adjacent fixture classes compiled from current sources. The existing offline Maven cache and verified build inputs are documented in [PR 2.2.9](../implementation/PR-2.2.9-recover-intended-publications.md#pinned-local-fixtures).
- Native Windows Console build uses exact Go 1.26.5, Node 24.18.0 and npm 12.0.2. Reuse the local pinned Node and npm cache at `../loomspan-framework/loomspan-console/target/pr37-tools/` and cached Chromium used by PR 2.2.4. Serialize buildtool operations that share generated assets. Run Docker and real-clock native checks in isolation when contention would obscure their timing. [Platform build prerequisites](../../../platform/README.md#exact-build-prerequisites)

## Failing Test First

- Name: `phase_two_lifecycle` installation restore and signed cutover witness.
- Type: Disposable deployed acceptance.
- Location: `platform/deploy/k3s/phase1-acceptance/verify.py` and `verify.ps1`.
- Arrange/Act/Assert: Demonstrate that the baseline runner does not accept `--phase-two-lifecycle`. The current rollout case cannot meet the new same-version automatic-restore witness because it performs a new Publish after lowering the cap. Record the missing mode or missing witness baseline. A deliberate production red applies only if execution identifies a product defect. In that case add a focused regression at the boundary and record the failure before fixing it.

## Tests to Add or Update

### 1. `phase_two_lifecycle` echo, applied policy and admission

- Type: Deployed, real time, signed REST.
- Location: `platform/deploy/k3s/phase1-acceptance/verify.py`, with the unchanged slow branch marker in `MilestoneExecutorConfiguration.java`.
- Arrange two private namespaces owned by the signed test subject. Start from 15s default, 60s maximum, with a 50s override for the second namespace. Read the live priority-200 Traefik route and require both 90s budgets. Publish each echo pack, inspect both authenticated namespace rows on one JVM and require 15s and 50s active respectively.
- Run the inherited and overridden slow calls. For failure check signed 500, matching Java session and retained ONERROR trace, and elapsed cutoff near the intended 15s budget. For success require the expected echo result beyond 15s. Count exact `MILESTONE_EXECUTOR_STARTED slow` lines after those calls. Submit a new slow call, wait for the increment and then clear the second namespace override. Compare the full timeout view: null override, 15s effective and 50s active. Restart same version on the same JVM, prove a different generation and 15s active, validate the first call's original success and the next call's 15s timeout.
- Verify disable with an already-admitted call plus a new signed invocation rejected with reason `requests_disabled` and omitted `Retry-After`. Compare Java call counts around the denied call. Verify equivalent disable has no event and the authorized in-flight call and a management request complete. Use the timeout-cutover call for this case if it permits the same observable sequence. Enable before the post-cutover slow request, and check ordinary routing.
- Save 50s, reject an edit above 60s, and check saved selection is still 50s. Capture both durable versions and latest operation references. Change the installed maximum to 25s with 15s default using the existing configuration inspector and workload stop sequence. Wait for new Go and JVM and the live route's 55s read and write budgets. Verify automatic restore of both original versions, unchanged Manager latest/history, exactly one restore per desired namespace and signed serving status. Require preserved 50s override, 25s maximum/effective/active and above-limit flag. The next slow call fails around 25s with Java/REST/trace parity. A valid lower edit and a clear update saved values while the currently restored runtime stays at 25s.

### 2. `phase_two_lifecycle` reviewed A, independent reply losses and Manager reads

- Type: Deployed, signed REST with controlled engine exchange.
- Location: `verify.py` `PublicClient.request` and the test-only `MilestonePublicationEvidence.java` gate.
- Stage distinct A and B. Before confirmation read latest, then verify 409 with exact A/B, no receipt or target, and unchanged latest. Send the confirmed selection with pending public response through a test-owned HTTPS connection. Wait for the engine to enter the configured publish gate, close the caller without reading the response, release the gate, and obtain the ID via signed status or latest. Match the subsequent by-ID succeeded result and the independent durable origin and Java serving version. Stage B remains current for staging. The closure must happen after admission so a lost response test cannot pass solely because client cancellation prevented work.
- Exercise same-JVM Restart with a lost Java reply separately. Hold the response at the post-apply gate past the production engine exchange deadline and verify the authenticated generation already advanced. Use a newly observed gate and exact one engine dispatch. Check the original signed receipt and same target version become succeeded through same-JVM generation observation, keeping the underlying transport loss distinct from the caller disconnect. Release the fixture gate in cleanup or after the expected outcome.
- Capture admissible operations log order for pushes, exact paired Publish and Restart events, one effective disable and enable, and variable actions using exact field sets. Include an explicit replace/remove witness while preserving or restoring the necessary variable set before restore. Reading this log with a different signed owner yields the ordinary 404. Native `TestApplicationOperationsLogIntegration` covers append failure and delayed terminal states.
- Stop Java in the disposable node. Before replacing it, wait for signed temporarily unavailable serving state and null active policy. Fetch both selectors for A and B as appropriate, with at least A by published version and B by staged revision. Require HTTP 200, original retained byte-for-byte contents, `Content-Type: application/zip`, lowercase `X-Content-SHA256`, independent current markers and correct stored report/provenance. Read the operations log while Java is offline. Verify a foreign owner cannot fetch either operation history or a ZIP. Do not replace the deployed proof with SQL alone.

### 3. `phase_two_lifecycle` worked values

- Type: Deployed signed REST plus a real pinned Java generation witness.
- Location: `verify.py` and test-only Java under `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/`.
- Read the two locked authored documents and `expected.json`. Bind exactly one authored executor owner key per application, following `TestPublishCapturedInputsIntegration`. Qualify the public fixture executor reference as in `PublicationGenerationTest`, preserving all other authored bytes. Initially verify ordered missing occurrences against all six expected paths and four distinct names. Set differing synthetic values for both namespaces with signed REST. Compare live authenticated namespace/generation data with the real built primary OpenAI connection's driver and effective synthetic key/region witness. Compare issued executor results with the original URL, header/nested region, Accept and path values, without an external provider or executor request.
- Hold one worked invocation in the imported Java test executor after it has captured its config. Save a replacement value for the first namespace, Restart using the same ZIP/version, verify new provider/executor settings and unchanged other generation. Release the held call and require its original captured result. Replace Java, allow both namespaces to restore through the durable same versions, and check provider/executor evidence for both. Verify no new Manager receipt. Use an isolated bounded fixture latch/gate and clean it even if assertions fail.
- Rerun `TestPublicationRecoveryRealJava` with pinned engine for the separate failure/repair witness. Require one restore failing while the other namespace serves new saved settings, preserved intended version, and repair via signed Restart. The native execution is sufficient for that branch because it uses signed REST, PostgreSQL and two real JVMs. Do not represent it as an ingress observation.

### 4. `publication_recovery` and exact queue/timing evidence

- Type: Deployed process interruption and native deterministic clocks.
- Location: `verify.py` `publication_recovery`, `platform/internal/cloudbackend/publication_test.go`, `restart_test.go` and `restart_integration_test.go`.
- Keep real Go interruptions before and after the durable marker, after Java apply with a queued successor, during the former hold, and replacement after a newer failure. For every emitted witness correlate the original by-ID receipt and operation target, latest acceptance, durable installed origin and actual signed invoked/observed Java state. Cover one newer success and one newer failure. Reuse the deployed fixture's exact stopped process checks. Check ready route and fresh authenticated observations around replacement before evaluating business responses.
- Extend exact original-container-exit to a candidate Publish and keep the existing same-version Restart case. Prove exact original identity and Java exit while the response is unavailable, original ID remains unconfirmed with exit diagnostic, the restore serves the original durable version, and closure survives Go restart. Keep the missed-exit test with original hold intact. The successful restoration does not confirm an original lost attempt. Check one direct restore for each replacement.
- Run the native fake-time suites proving 30s caller completion, early 45s release, 60s hold expiry and 90s queue deadline including exact eligibility at the boundary. Include signed mixed ordering, same-version generation predicates and admitted/in-transit behavior, and relevant delayed durable progress variants. Preserve the distinction between phase-timing evidence and local wall-clock observations.

### 5. Final-checkout builds and regressions

- Type: Native full build and production check, frontend build and browser, Go and pinned Java.
- Location: `platform/internal/buildtool`, `platform/web/e2e/namespace-publications.spec.ts`, `platform/internal/cloudbackend`, `execution-engine/src/test/java/ai/loomspan/cloud/engine`.
- Verify all locked inputs and version provenance, recompile the modified test fixtures from the final sources and rerun offline pinned Java tests and Go suites. Build and version-check both profiles. Verify the Chromium namespace publication case against the final browser and embedded assets. Rerun the ordinary deployed walkthrough and standalone installation timeout rollout to verify common fixture changes and earlier deployed claims. Confirm successful cleanup for each run.

## Safe Verification Commands

Use the current disposable fixture credentials and absolute paths without recording them in the handoff. Run UI buildtool commands sequentially.

- Baseline/syntax: `python -I platform/deploy/k3s/phase1-acceptance/verify.py --help`, then include `--phase-two-lifecycle` in its documented mode set. Use AST parse, PowerShell parser and `git diff --check` including new-file whitespace.
- Inputs: `go -C platform run ./internal/buildtool framework-inputs verify` and `go -C platform run ./internal/buildtool framework-inputs version`.
- Pinned build: with the copied executable reactor and the verified offline cache, run `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest,PublicationControllerTest,MissionLifecycleTest,ObservabilityRestIntegrationTest,ConsoleRestFixtureCorpusTest' '-Dsurefire.failIfNoSpecifiedTests=false' verify`. Compare the exact pin/embedded starter/JSLT/wrapper and compile current fixture classes next to the wrapper. Existing scripts in [PR 2.2.9](../implementation/PR-2.2.9-recover-intended-publications.md#pinned-local-fixtures) establish local build conventions.
- From `platform/`, run `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PhaseTwoLifecycle -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. Run that command separately with `-PublicationRecovery`, `-MissionTimeoutRollout`, and no mode switch. Require each process to exit successfully and emit its cleanup event.
- Exact clocks and native scope: `go -C platform test ./internal/cloudbackend -run '^(Test(Publish|Restart)(Confirmation.*|QueueDeadline|PublicationQueue|PublicationIntegration|Observation)|TestPublication(DispatchPersistence|RequestIntegration|Recovery.*)|TestRestartRealJavaIntegration|TestPublishCapturedInputsIntegration|TestReviewedPublicationIntegration|TestPostgresExplicitValidation.*|TestRetainedPack.*|TestApplication(Lifecycle.*|RequestsAdmissionIntegration|OperationsLog.*))$' -count=1` with the real PostgreSQL and pinned Java prerequisites.
- Deferred loopback clocks: set `LOOMSPAN_TEST_STAGE_DEADLINE=1` and `LOOMSPAN_TEST_INVOKE_DEADLINE=1`. Run `go -C platform test ./internal/cloudbackend -run '^Test(Invoke|Stage|Publish)OutboundDeadline$' -count=1 -v -timeout=9m` and record observed timing from output. Run the broad configured `go -C platform test ./... -count=1` and a focused race pass such as `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|Restart|ApplicationLifecycle|ApplicationRequestsAdmission|ApplicationOperationsLog|RetainedPack|ReviewedPublication)' -count=1` with CGO and the existing MSYS2 compiler on PATH.
- Build both profiles with `go -C platform run ./internal/buildtool build-cloud` and `go -C platform run ./internal/buildtool build`. Then run `./platform/build/loomspan-cloud.exe --version` and `./platform/build/loomspan-console.exe --version` and require the verified matching product version. Run `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts` in the pinned frontend toolchain. The canonical Console build includes the buildtool verification graph, so a separate identical graph run adds no required coverage.

## Optional Developer Checks

- The Phase 1 handoffs preserved in Git at `28dec27:ai/thoughts/implementation/PR-2.1.1-console-home.md`, `PR-2.1.2-backend-readiness.md` and `PR-2.1.3-engine-observation.md` record hosted CI/package jobs and the designated cluster, cert-manager, Longhorn and multi-node checks. Retain their prerequisites and pending state. Leave synchronization and hosted dispatch to the developer.
- Real sign-in and the manual cross-phase walkthrough retain their scheduled ownership under the roadmap. The acceptance fixture supplies signed tokens. [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases)

## Exit Criteria

- [x] The new mode rejects assumptions about stale configuration, unproven admission and fresh republish substituting for restore.
- [x] Combined deployed mode and extended recovery pass with current fixture classes and release all fixture resources.
- [x] The durable/latest/live matrix records both candidate Publish and Restart exact exit, missed exit, lost Java reply and client response, before/after dispatch, later success and later failure.
- [x] Native, Java, real-clock and related deployed regressions pass on the final source. Both profiles build and report the pinned product version.
- [x] Each acceptance criterion maps to executable evidence with actual results and commands in the handoff. Pending hosted and designated-environment observations carry their prerequisites.
