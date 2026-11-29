# Restart published applications testing plan

## Change Summary

Restart accepts the durable current publication as an independent operation, resolves the saved values and settings for its immutable ZIP, and confirms Java's new generation before recording success. It shares Publish's queue and caller budgets. A fresh authenticated snapshot establishes presence or absence before dispatch, and later same-JVM observations may confirm the original request after its caller returns.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Public REST and ingress | Unscoped Restart, request body altering the target, inconsistent readiness response, or an early route deadline | Signed route checks, Go policy classifier, disposable installer tests |
| Durable state and retention | Wrong version or bytes after queued acceptance, unrelated receipt promotion, or a second history row | Native SQL, exact engine ZIP comparison, by-ID GET and retained history/download |
| Confirmation and ordering | 204 treated as success, stale/foreign observation, deadline restarted on refresh or reconnect, duplicate sends | Synthetic 30/45/60/90-second timings, authenticated TLS witness, and recorded marker checks |
| Current connection | Fresh probe not tied to the dispatch session, or loss treated as namespace absence | In-process observer and authenticated engine placement races |
| Java generation | New work uses old values, in-flight work loses captured settings or child, or other namespace changes | Signed real Java integration and pinned Java cutover and generation suites |

## Existing Coverage and Environment Constraints

- `publication_test.go` already uses Go `testing/synctest` with a memory journal and `ops.exchange`/refresh seams. It covers multiple predecessor timing, delayed progress, and confirmation releasing the queue before persistence. Keep exact 30/60/90-second timing in that environment. Use channel gates and `synctest.Wait` for deterministic ordering and avoid real kernel I/O in the synthetic-time bubble.
- `publication_integration_test.go`, `publication_dispatch_integration_test.go`, and `pack_history_integration_test.go` use disposable Postgres, a signed owner and authenticated TLS fixtures. They cover origin identity, marker/crash boundaries and actual reply loss for earlier Publish. Use the native fixture for final transactional assertions and the existing exchange seam to move only the clock origin where a full hold is out of scope for that test. A seam must wrap the real exchange when the assertion concerns actual bytes, request count, or lost-reply classification.
- `publication_java_integration_test.go` and `invocation_java_integration_test.go` use `launchStageJava`, authorized loopback mTLS, the locked wrapper and adjacent compiled fixture classes. The exact Framework pin and offline Maven setup are recorded in the [PR 2.2.4 handoff](../implementation/PR-2.2.4-select-mission-timeouts.md).
- Supply disposable `LOOMSPAN_TEST_PG*` inputs for native SQL and `LOOMSPAN_TEST_STAGE_ENGINE_JAR` pointing to the rebuilt locked wrapper for real Java. Verify each focused integration actually runs with these inputs. Use the provided disposable local loopback fixture, independent transient databases, and approved sandbox escalation for loopback when required. No external cluster or credential is needed.

## Failing Test First

- **Name** `TestRestartREST`.
- **Type** Signed route test.
- **Location** `platform/internal/cloudbackend/publication_rest_test.go`.
- **Arrange/Act/Assert** Install the signed REST fixture, seed an accessible application, and configure the fake publication store to return the pre-first-publication selection. POST an empty body to `/restart` as owner. Assert 409 JSON with `code: "not_yet_published"`, zero receipt fields, and one operation-specific admission attempt.
- **Expected pre-fix failure** The ready handler returns 404 because no Restart route exists. Capture this before enabling the route where practical, then complete the authorization and response matrix.

## Tests to Add or Update

### 1. `TestRestartREST` and route budgets

- **Location** `publication_rest_test.go`, `http_policy_test.go`, and `platform/deploy/k3s/installer_test.go`.
- **Inputs and fixtures** Reuse signed caller, application service and publication-store fakes. Cover no bearer, inaccessible/unknown, insufficient role using existing access double, verifier or admission unavailable, Deleting, no publication with staged content, and valid owner. Assert startup JSON 503 through `servingHandler`, terminal failure status/diagnostic, and 200 GET of a failed Restart receipt. A nonempty counted or chunked body returns 400 before admission. Reject non-POST and subpath/trailing-slash budget matches.
- **Proof** Only exact POST Publish and Restart receive 210 seconds in Go and the rendered priority-300 Traefik route. Check shared route match on both paths and retained generic/Invoke budgets. Keep earlier parent deadline behavior.

### 2. `TestRestartConfirmation` and `TestRestartPublicationQueue`

- **Location** `platform/internal/cloudbackend/publication_test.go`.
- **Inputs and fixtures** Extend the memory journal with distinct Restart IDs and fixed same-version origin. Record dispatch time, first refresh, result time, and release time with fake monotonic time. The scripted outbound result supplies pre-dispatch evidence and the captured 204 or lost-reply timestamp. Resolve timer behavior independently of native SQL. Reference both operation and original request ID in assertions.
- **Proof of 30, 45 and 60 seconds** Gate the initial post-204 refresher with an unchanged generation, hold it or return a wrong generation/version/JVM, and queue a successor before the deadline. The first refresh starts at the 204. Caller returns the original ID as unconfirmed at exactly 30s while the successor remains queued. A valid new generation at 45s releases the successor at 45s, and the receipt later succeeds. In a separate branch the successor dispatches once at 60s while the previous receipt remains unconfirmed. Reconnect the scripted observation before expiry and check the elapsed time still refers to the original 204. Preserve the existing blocked unconfirmed progress and delayed durable success cases with a Restart predecessor.
- **Proof of 90 seconds** Put two accepted predecessors ahead of a mixed-operation target. Release the first, verify the target's first enqueue time remains fixed, and test eligibility just before, exactly at, and after the 90-second deadline. When still queued at 90s, by-ID returns the same pending receipt, wire dispatch count is zero, and the attempt eventually dispatches once in original position. At equality the original caller waits for the ordinary result. If the exchange later loses its reply, the caller remains attached until that operation's own 30-second window ends.
- **Proof of the operation predicate** Use absent/present baselines, unchanged generation, empty or malformed generation evidence, wrong namespace, wrong version, and wrong JVM. Require exact same-version generation difference or exact presence after explicit absence. Run two Restart attempts after one hold expires, capture a separate marker for each, and deliver an observation that differs from both baselines. Each original ID can succeed and each sends once. Include a case where only one baseline matches to exercise per-attempt evidence.
- **Inherited coverage** Keep existing `TestPublishQueueDeadline`, `TestPublishConfirmation`, `TestPublishConfirmationDeadlineWithDelayedProgress`, and `TestPublishConfirmationReleasesQueueBeforeDurableSuccess`. Assert one exchange per request and no unrelated corrective engine call.

### 3. `TestRestartPublicationIntegration` and `TestRestartPlacement`

- **Location** `platform/internal/cloudbackend/publication_integration_test.go` or a focused `restart_integration_test.go`.
- **Inputs and fixtures** Use `postgresIsolate`, `stageSQLBackend`, signed owner exchange, controlled Pod source, and current authenticated engine harness. Count only engine-side `POST /internal/v1/publish` and `/internal/v1/validate` after each baseline Stage/Publish setup. Parse outbound multipart original archive, namespace, version, settings and value map using the existing publication wire fixtures. Gates observe SQL/engine state before allowing the next action. Poll with bounded test contexts and avoid draining failures through unbounded waits.
- **Basic REST and durable evidence** Stage a pack on an unpublished application and request Restart. Check 409 with no rows and no engine call. Publish first, edit values and settings, and then Restart with the Java snapshot held on the old generation after 204. Inspect the persisted `pod_uid`, `instance_id`, prior generation and absence flag before releasing the successful engine response. Hold success until an eligible same-JVM replacement observation and verify the stable by-ID result and unchanged original version, ZIP, publisher and first confirmation. Test Java preparation rejection with one engine Publish, zero Validate, exact status/message, and previous generation still available. For local missing values exercise all authored occurrences with zero engine Publish or Validate.
- **Lost replies and placement** Exercise a real TLS connection drop with the original namespace present, then a sole Ready=False engine with an authenticated empty snapshot and stored durable intent. In each case inspect the committed marker, confirm from correct post-dispatch evidence, and observe one Publish and zero Validate. An unavailable pre-probe, unsynchronized watch, terminating/overlap transition, and changed target/session during the marker boundary produce failed accepted receipts and zero sends. Confirm that a same-JVM Console reconnect after dispatch still allows the original request to succeed. Assert interrupted or stale snapshots do not establish absence.
- **Publish then Restart** With P durable, stage B, admit Publish B and block its observation on dropped reply. Accept Restart R before B confirms. Read R's pending receipt and original ZIP reference under SQL and prove it selected P. Confirm B and verify B's receipt succeeds while the pointer stays at P. At R's actual engine exchange check original P bytes/version, then confirm a fresh P generation and verify both by-ID records, durable current and serving state.
- **Restart then Publish and same-version overlaps** Admit newer Publish during held Restart, then use the early release and hold expiry proof from fake-time tests. Verify native acceptance ordering with success and rejection, including late receipt success without promotion over a newer failed receipt. Check the original publication history remains singular for distinct same-version Restart IDs.
- **Late Publish routing** Extend existing native late-confirmation evidence to verify P durable after newer B failure and older A late success, with new Invoke following the authenticated observed namespace even when it serves A. Reuse the current invoke helper and return a version-distinguishing result from the local fake engine. Verify A/B by ID, latest acceptance and durable current separately. Confirm no corrective Publish while processing the late match. Reuse the existing successful-B and A/B/C pack-history scenarios for the alternative outcome.

### 4. `TestRestartRealJavaIntegration`, `InvocationCutoverTest`, and `PublicationGenerationTest`

- **Location** `platform/internal/cloudbackend/restart_java_integration_test.go`, `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationCutoverTest.java`, `PublicationGenerationTest.java`, and test fixture `fixture/MilestoneExecutorConfiguration.java`.
- **Inputs and fixtures** Start the locked wrapper with compiled milestone classes, application fixtures in two private namespaces and distinct saved values. Stage each ZIP once, record each digest/version and authenticated generation. Use authored fixture markers to feed a synthetic value into the echo result. A real slow request uses `{"text":"slow"}`. Count the current slow-entry markers, start it, and wait for a new one before editing the first namespace. Use the exact Java Publish/Validate counters from the existing integration tests. The phase fixture verifies the locked worked provider/executor values separately with `PublicationGenerationTest`.
- **Proof** Signed Restart uses zero Validate and one Publish. Active generation changes for the selected namespace with the same publication version, new settings and old ZIP. A new call reads the edited value, an admitted call returns the original captured value, and the other namespace still returns its original value/generation. Look up the Restart ID and verify offline pack selectors, exact available bytes and original provenance. If authenticated probe is intentionally stopped for the history check, allow any pending admitted Java invocation to finish before shutting down the fixture.
- **In transit** Reuse the deterministic Java planner gate plus deliberately undelivered request body from `InvocationCutoverTest`. Extend it with a same-pack, same-version rotation that changes a variable-controlled result. Keep parent reachability and child invocation across the change. The request already admitted completes with the captured child and prior timeout. The request still in transit and the new request use the replacement generation. Keep local provider doubles. Reuse `PublicationGenerationTest` for exact worked input isolation and for the actual Java preparation-rejection behavior.

## Safe Verification Commands

- Red and focused REST: `go -C platform test ./internal/cloudbackend -run '^TestRestartREST$' -count=1 -v`.
- Exact clocks and established Publish regression: `go -C platform test ./internal/cloudbackend -run 'Test(PublishQueueDeadline|PublishConfirmation|RestartConfirmation|RestartPublicationQueue)' -count=10`.
- Native integration: `go -C platform test ./internal/cloudbackend -run 'Test(RestartPlacement|RestartPublicationIntegration|PublicationRequestIntegration|PublishPlacement|RetainedPackLateConfirmationIntegration)' -count=1 -v`.
- Race: with the local C compiler and `CGO_ENABLED=1` as prescribed in `platform/AGENTS.md`, `go -C platform test -race ./internal/cloudbackend -run 'Test(PublishQueueDeadline|PublishConfirmation|RestartConfirmation|RestartPublicationQueue|RestartPublicationIntegration|RestartPlacement)' -count=1`.
- Budgets and installer: `go -C platform test ./internal/cloudbackend ./deploy/k3s -run 'Test(HTTPResponseBudgets|RestartREST|Installer)' -count=1`.
- Real Java with signed Go: `go -C platform test ./internal/cloudbackend -run '^Test(RestartRealJavaIntegration|PublishRealJavaIntegration|InvokeRealJavaIntegration)$' -count=1 -v -timeout=5m`. Prove fresh adjacent fixture classes and correct wrapper provenance before running.
- Pinned Java wrapper: from the workspace use `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' verify`. Resolve `$offline` and `$reactor` from the PR 2.2.4 implementation handoff and copy the current wrapper source to the disposable reactor before building. Verify the locked starter provenance.
- Full safe suite: `go -C platform test ./... -count=1` with the configured fixtures. Run `git diff --check` and check new files as well. Capture exact invoked commands and outcomes in the handoff. Use the opt-in inherited outbound timing suite if exchange classification or budgets changed.

## Optional Developer Checks

None. Process restarts and deployed JVM replacement are tracked by PR 2.2.9 and PR 2.2.12. Record any deferred verification with its exact owning ticket and evidence.

## Exit Criteria

- [x] Signed Restart route red demonstrates the missing capability or an equivalent narrow pre-fix case.
- [x] The mixed queue tests prove exact 30/45/60/90-second behavior, stable receipt IDs, one outbound dispatch, and reconnect without resetting a hold.
- [x] Native tests prove Manager scope, durable pre-send generation and absence, stale-target gates, exact retained P selection, and receipt versus durable-current ordering.
- [x] Signed real Java and the pinned Java suites demonstrate distinct active generations, already admitted values, in-transit work and isolation. No required Java or Postgres checks are skipped.
- [x] Route budget parity, related races, broad suite, and whitespace checks pass using only disposable local fixtures.
- [x] The handoff gives PR 2.2.9 and PR 2.2.12 the exact queue test locations, acceptance evidence and any owned follow-up.
