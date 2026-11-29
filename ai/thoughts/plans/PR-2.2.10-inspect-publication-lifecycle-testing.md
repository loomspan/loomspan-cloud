# Application status and request admission testing plan

## Change Summary

Add signed Manager reads for status and latest operation and a durable write for request admission. Verify the relationship among the last accepted receipt, last confirmation, durable publication, live placement and active settings. Preserve offline by-ID lookup and the existing Invoke rejection behavior.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Startup and authorization | A registered route bypasses the JSON startup response or leaks application data to another owner. | Route tests with startup unavailable, signed owner and foreign tokens, invalid credentials and unavailable authorization. |
| Durable chronology | Resuming after a lost response confuses latest acceptance with last confirmation or changes the current origin. | Native PostgreSQL and authenticated TLS ordering with a real caller cancellation, later failure and late success. |
| Live status and recovery | A cached disconnected row supplies active settings, a pending receipt masks Serving, or a cleared diagnostic returns after disconnect. | Controlled observation, readiness, failed probe, disconnect, saved override and version changes, and real Java recovery status. |
| Admission and persistence | Disable interrupts an admitted call, sends a new Invoke, blocks Manager remediation or is lost during another write or Go restart. | Signer, held TLS invocation, exact outbound counts, real Publish and Restart receipt flows, and a fresh serving lifetime over the same PostgreSQL application. |

## Existing Coverage and Environment Constraints

`TestPublicationRequestIntegration` checks durable by-ID authorization and expected response shapes. `TestInvokePlacementIntegration` covers database-backed routing and disabled admission using SQL writes. `TestEngineObservationReconnectAndRefresh` exercises authenticated refresh and watch eligibility. `TestRestartRealJavaIntegration` already verifies real cutover with a slow admitted call. These remain regressions. Extend `TestPublicationRecoveryRealJava` with HTTP status assertions at its existing restore failure and repair witnesses. Reuse the signed loopback issuer, `postgresFixtureSettings`/`postgresIsolate`, and `stageSQLBackend` to exercise production routing and startup with isolated databases and pack roots. [Research fixtures](../research/PR-2.2.10-inspect-publication-lifecycle.md#existing-tests-and-fixtures)

Configure `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` for the disposable loopback server. Use `LOOMSPAN_TEST_STAGE_ENGINE_JAR` with an absolute path to the verified PR 2.2.9 offline build at `execution-engine/target/pr229-pinned/engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar`. Keep its adjacent compiled milestone classes and provenance. Integration is incomplete if these configured-path tests skip during the ticket check. No hosted database, real issuer or external cluster is needed. [Pinned fixture handoff](../implementation/PR-2.2.9-recover-intended-publications.md#pinned-local-fixtures)

## Failing Test First

- Name `TestApplicationLifecycleRoutes`.
- Type signed HTTP route test.
- Location `platform/internal/cloudbackend/application_status_rest_test.go`.
- Use `New()` and `servingHandler` with startup unavailable. Send the exact three new route methods and require JSON 503 with the existing startup message. In a ready mock RuntimeState, verify each normal method reaches current signed Manager authorization, beginning with 401 for missing credentials.
- Before the change, the unregistered methods return the startup wrapper's plain-text 503. The ready request returns 404. Run the focused test before wiring the handlers and record the observed failure.

## Tests to Add or Update

### 1. `TestApplicationLifecycleRoutes` and `TestApplicationRequestsSettingsREST`

- Type signed/unsigned HTTP and current access regression. Use `application_status_rest_test.go` for route and read handling and extend `application_settings_rest_test.go` for writes. Use the existing signer/verifier and application authorization fixture, with disposable PostgreSQL for successful writes and row-lock cases.
- For the recognized new methods before startup, check the status, JSON content type and common `message` body. For unrelated unregistered paths and readiness, preserve current startup handling. Exercise authorized reads in Deleting and reject its valid or malformed PUT before body handling and side effects. Invalid bearer returns 401 with the standard challenge. Unknown application and signed other owner receive identical 404s. Authorization storage failure returns JSON 503 without contacting Java. The V1 owner-only database fixture can exercise 404 for non-owners. Keep the existing shared permission/error boundary for future roles.
- Check that explicit true and false both round-trip, including the normal 204 with no body for a repeated value. Reject absent, null, non-boolean, malformed, oversized and trailing JSON according to the existing settings request convention. Verify neither an unauthorized nor malformed request changes the row. Test concurrent calls to the shared setting operation choosing the same new value and assert exactly one returns `changed` after commit. Test a Delete/state change between the initial check and the shared writer under the row lock and verify the request leaves the setting unchanged.

### 2. `TestApplicationLifecycleHistoryIntegration`

- Type signed REST, native PostgreSQL and authenticated TLS fixture. Location `platform/internal/cloudbackend/application_status_integration_test.go`. Build on the controllable peer and `startReviewedRequest`, `readRetainedHistory` and `publicationCall` helpers from `reviewed_packs_integration_test.go`, `pack_history_integration_test.go` and `publication_integration_test.go`. Use an atomic observation and a call counter on the fixture peer's Probe and Java work paths. Reuse the clock seam from `TestRestartPublicationIntegration` and retained-pack late confirmation so the 60-second hold is never a wall-clock sleep.
- For an authorized fresh namespace, require both `latestOperation` and `lastConfirmation` present as null and latest-only `{"latestOperation":null}`. Publish P and observe it serving. Stage different bytes A, issue the signed Publish with a caller-only cancelable context, and wait for the authenticated engine exchange to prove acceptance already committed before canceling. Assert the caller receives no receipt. While the attempt remains pending, recover A's original ID and target from signed latest and status. Read that exact ID through signed by-ID and assert Serving independently of pending.
- Release the engine exchange with a real TLS connection drop. Through the deterministic hold seam accept a later B. Have B fail with a known diagnostic, then reveal A's matching authenticated generation on the original JVM. Verify A's by-ID receipt becomes succeeded with its confirmation timestamp and operation `publish`. Verify status's last confirmation equals that receipt while both latest endpoints still return B's failed receipt and message. Verify the original P remains durably current, both retained Publish origins carry their own original provenance and a signed Invoke can follow the actual observed namespace. Run a same-version successful Restart case to assert the last-confirmation operation can be `restart` without adding a history origin. Use independent saved data for foreign-namespace IDs.
- Disconnect engine placement and wait for the controller to register it. Take the peer call baseline once background work has settled. Poll both known A and B, the missing ID and the foreign ID under the same authorized namespace. Require unchanged durable receipt fields, identical 404 body and zero additional probes, Validate, Publish or Invoke exchanges across those polls. Verify latest-only remains readable offline. Separately verify status gives the documented unavailable state and null active fields. No by-ID read should try to refresh an unconfirmed receipt.

### 3. `TestApplicationLifecycleStatusIntegration` and `TestPublicationRecoveryRealJava`

- Type native PostgreSQL plus authenticated engine fixture, with a pinned Java extension. Implement the projection test in `platform/internal/cloudbackend/application_status_integration_test.go`. Extend `platform/internal/cloudbackend/publication_recovery_java_integration_test.go` at its existing failed sales restore and successful Manager Restart, retaining its own exact engine exchange checks.
- Exercise disabled precedence, enabled/currentless with a leftover namespace, Ready=False with an authenticated row, confirmed/eligible with a different live version, Deleting with an otherwise routable confirmed namespace, disconnect, and a failed optional probe that leaves the router's live eligibility usable. Test a multi-row snapshot so both active settings come from the same requested namespace. Confirm a matching Ready=False observation can carry active fields even while serving is temporarily unavailable. Prove startup or disconnected fallback cannot source active fields from the last known snapshot. Make unavailable required durable SQL separately observable after authorization, for example with a test-only isolated-store read failure or rolled-back table fixture, and require the documented 503 from status and latest. Do not change real database schemas outside disposable test databases.
- Save a trace policy different from the active row and verify both fields. Cover inherited timeout, a saved explicit override, and an above-max saved override after the maximum changes. Verify the original override, maximum, capped effective duration, above-limit boolean and separate actual Java value. Reuse the existing mission timeout helper when asserting representative subsecond formatting and the strict `>` comparison from its current regression.
- Show a diagnostic only for the durable version it describes, show a later failure replacing it, and suppress an older version after a newly confirmed origin. A fresh exact-version observation must clear the diagnostic even if no recovery-loop tick occurs before the read. Immediately disconnect after this confirmation and check it remains cleared. On pinned Java assert status shows the failed namespace's restore diagnostic and null active values while the other namespace serves. After a successful signed same-version Restart, verify immediate `restoreFailure:null` and active trace/timeout from the real matching row.

### 4. `TestApplicationRequestsAdmissionIntegration`

- Type signed REST, native PostgreSQL, authenticated TLS engine and Go serving restart. Location `platform/internal/cloudbackend/application_requests_integration_test.go`. Use `makeStageTLS`, the loopback issuer, `stageSQLBackend`, and a controlled Ready pod source. Use a channel signaled by the engine Invoke handler after its request is accepted, and a release channel for its reply. Use the same pack root, fixture database, tokens and retained engine observation when starting a new Backend/listener after stopping the first.
- Publish a valid pack and wait for its placement. Start an authorized invocation and wait for engine entry. Disable the application through the signed PUT, verify `requests_disabled`, and send a new valid Invoke over the real listener. Assert HTTP 503, `reason:"requests_disabled"`, `outcome:"rejected_before_execution"`, no `Retry-After` and the same Java call count. Use the raw fixture response headers or `http.DefaultClient` for the header check. Release the first call and verify its successful result and session.
- While disabled, use Manager inspection, stage and Publish a different pack and perform a same-version Restart. Verify accepted receipts, correct generations and a disabled status after those changes. Restart Go using the same PostgreSQL and engine fixtures, check `requestsEnabled:false` with a rejected new call, then re-enable through the signed PUT. With placement disconnected, expect ordinary no-eligible-engine rejection. After reconnecting a Ready matching row, expect a successful new Invoke. Use channels and `eventually` for state transitions and counts, avoiding fixed sleeps. Retain the prior `TestInvokePlacementIntegration` first-publication gate fixture.

## Safe Verification Commands

- Red and focused route: `go -C platform test ./internal/cloudbackend -run '^TestApplicationLifecycleRoutes$' -count=1 -v`.
- Native production-path evidence, with all loopback fixtures configured: `go -C platform test ./internal/cloudbackend -run '^(TestApplicationLifecycle(Routes|HistoryIntegration|StatusIntegration)|TestApplicationRequests(SettingsREST|AdmissionIntegration)|TestPublicationRequestIntegration|TestInvokePlacementIntegration|TestPublicationRecoveryRealJava|TestRestartRealJavaIntegration|TestEngineObservationReconnectAndRefresh|TestMissionTimeoutSelectionPreservesCappedOverride)$' -count=1 -v`.
- Concurrent regression, with native PostgreSQL: `go -C platform test -race ./internal/cloudbackend -run '^(TestApplicationLifecycle(HistoryIntegration|StatusIntegration)|TestApplicationRequests(SettingsREST|AdmissionIntegration))$' -count=1`. Use the local MinGW-w64 toolchain on Windows and retain the configured disposable database. Repeat focused deterministic wire/history/admission tests when diagnosing a race.
- Broad: `go -C platform test ./... -count=1` with the same disposable PostgreSQL and pinned Java. Check `go -C platform run ./internal/buildtool framework-inputs verify` for fixture provenance and verify the wrapper against its local pin record before use.
- Run `git diff --check`, check newly created files for trailing whitespace and a final newline, and confirm `gofmt -l` reports no changed Go source.

## Optional Developer Checks

None. Signed live ingress across phase features is the separately tracked PR 2.2.12 implementation and verification work. [Phase closeout ticket](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md#acceptance-criteria)

## Exit Criteria

- [x] Pre-change route regression reproduces the missing capability. The configured focused and race runs pass after implementation.
- [x] Signed latest and by-ID recover a lost ID. Serving, latest acceptance and last confirmation are independently verified with late success and later failure. Offline older-ID polling makes zero Java calls and missing and foreign IDs match.
- [x] Disable blocks every new dispatch in the fixture and lets the admitted call finish. Manager writes remain usable. Disable survives Publish, Restart and a new Go serving lifetime. Re-enable restores the ordinary eligibility path.
- [x] Signed status demonstrates the serving precedence, explicit nulls, durable read failures, saved and active settings, and version-scoped restore failure and clearing on a current authenticated generation.
- [x] Full configured Go, fixture provenance, formatting and whitespace checks pass. Verification uses only disposable test state and records exact results for the phase closeout.
