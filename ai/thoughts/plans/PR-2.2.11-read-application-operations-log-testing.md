# Application operations history testing plan

## Change Summary

Verify that Managers can read complete application-scoped history in append order. Check that only committed mutations and new terminal receipt transitions emit events and that file failures preserve the authoritative operation result.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Signed REST and storage isolation | Anonymous or different owners can inspect history, or a path escapes the application mount | Existing signed issuer with owner and other user, same 404 for absent and foreign applications, invalid namespace and nonregular file coverage |
| Filesystem durability | Concurrent complete records interleave, a torn write hides later entries, or a missing mount looks like empty history | Native temporary-directory tests with concurrent same-namespace appends, deterministic obstruction, and interrupted-tail bytes |
| Staging and settings | Identical current pushes, repeated settings, or rejected requests emit extra entries | Real PostgreSQL transitions under contention and comparison with the shared file |
| Publication and recovery | Retried outcomes duplicate history or a late, interrupted, or unknown receipt loses its identity | Real TLS engine reply loss, PostgreSQL transition facts, and existing child-interruption witness |
| Variable fidelity | Values appear in the operations history or old values get read to classify a PUT | Exact allowed key sets and authored name/action on the signed REST and raw stored records |
| Failure isolation | Audit append failure alters a request result, durable receipt, or subsequent operation | Deliberate per-file obstruction, original status and receipt assertions, and captured namespace-scoped operator warning |

## Existing Coverage and Environment Constraints

- `newRESTIssuer`, `routeRuntime`, and `assertMessage` cover signed tokens, authorization and JSON conventions in `platform/internal/cloudbackend/pack_history_rest_test.go` and `application_status_rest_test.go`.
- `startReviewedPackFixtureWithObservation` and `TestRetainedPackLateConfirmationIntegration` in `pack_history_integration_test.go` use a locally authenticated engine and a controllable dropped reply. `TestPublicationRecoveryProcess` in `publication_recovery_integration_test.go` checks real child interruption and original exit behavior. Reuse their evidence and assert log entries at the same boundaries.
- `serveFixture` and `stageSQLBackend` already scope disposable PostgreSQL, keys, and packs. Add isolated temporary log paths to those helpers. For restart coverage pass the same explicit application-logs root to both instances. Use the existing verified disposable PostgreSQL setup and latest repository-provided pinned Java fixture.
- `TestInstaller` and the Phase 1 ingress fixture exercise the existing mount. PR 2.2.12 owns deployed audit verification. These tests require no external installation.

## Failing Test First

- Name and location — `TestApplicationOperationsLogRoutes` in `platform/internal/cloudbackend/operations_log_rest_test.go`.
- Type — signed local HTTP handler test with a healthy ready Manager lookup and temporary log point.
- Arrange, act, assert — call `GET /api/cloud/v1/applications/<namespace>/operations-log` with the associated owner's signed bearer before any event. Expect HTTP 200, JSON, `Cache-Control: no-store`, and an exact empty `entries` array. Run the assertion against the baseline before wiring a route.
- Expected pre-fix failure — HTTP 404 because the route is absent. Independently assert JSON 503 when the backend is starting.

## Tests to Add or Update

### 1. `TestApplicationOperationsLogRoutes`

- Location — `platform/internal/cloudbackend/operations_log_rest_test.go`.
- After the red test, exercise unready JSON 503, missing or invalid bearer with a challenge, an absent application and a foreign owner with identical 404 responses, and a simulated application lookup failure with 503. Use the current shared auth tests as evidence for the owner-only Manager model.
- Give the authorized application several witnessed file entries and verify the exact `entries` shape, RFC 3339 timestamps, append order, and no store access for denied requests. A current Manager can read a Deleting application.
- For a missing root, assert JSON 503 without paths in the public response. A missing namespace file under a valid root yields `entries: []` and creates no file.

### 2. `TestApplicationOperationsLogStore`

- Location — `platform/internal/cloudbackend/operations_log_test.go`.
- Use `t.TempDir` and a namespaced file. Append events whose time order differs from append order and compare the read sequence with the exact file sequence. Verify a single valid JSON record per successful append with known fields only.
- Start concurrent appends to one namespace alongside reads. Assert a prefix of complete, decodable records during writes and all expected unique records afterward. Add an independent namespace with distinct entries and check no cross-file writes.
- Seed a malformed complete line, an intact line, and an unterminated tail. Verify no read-time changes. Append one valid event, then verify the original bytes are preserved and the new event reads after the intact event. Exercise deterministic nonregular-path rejection with a directory or another case that works on the host. Where creation is supported, test a symlink pointing outside the root and verify the target bytes remain unchanged.
- Exercise namespace validation with an invalid traversal-like identifier at the file helper boundary. Production calls still authorize and validate namespace by the usual store and route.

### 3. `TestApplicationOperationsLogIntegration`

- Location — `platform/internal/cloudbackend/operations_log_integration_test.go`. Reuse the signed issuer, native PostgreSQL, reviewed pack fixture, and existing held validation exchange helpers. Use named subtests to isolate event order and mount errors.
- Stage identical content concurrently with the first validation held so both requests overlap. Verify both report the same ID, the log has one `push` for it with the exact actor and persisted `staged_at`, and a subsequent identical upload adds nothing. Submit a malformed ZIP and verify rejection and no event. Stage a changed ZIP with invalid or unavailable advice, read the corresponding `push`, and check saved advice and staging remain independent. An explicit validation changes no event count.
- Publish a valid selected revision, then Restart it using the existing controllable authenticated same-JVM generation response. Verify the `accepted` and `outcome` pairs carry their own request IDs, correct operation, shared Restart version where applicable, acceptance actor and time, and known terminal status. Compare success time to the by-ID receipt. Include a rejected selection or already-published reply with no append. Check a new terminal result appears once if the store is asked to record the same terminal state again.
- Disable twice and re-enable twice via signed REST. Verify exactly one `requests_disabled` then one `requests_enabled` event. PUT a new variable, PUT to the same existing name, DELETE it, and DELETE the absent name. Expect exactly `variable_set`, `variable_replace`, `variable_remove` using the documented name. Use distinct synthetic values that cannot be mistaken for the name. Check exact allowed field sets and absence of both values in the captured raw line and signed response. Assert absent DELETE still returns 204. Verify rejected attempts generate no events.
- Access the same log as an unrelated authenticated owner and compare with the missing-application response. Create a second owned application and confirm its file and entries are separate. Stop Go and reopen with the same temp mount and database. Remove a test ZIP using the existing retained-pack removal helper on an unprotected older digest, or isolate the deletion to an explicitly staged test file after history is established. Assert history content is preserved, while retained-pack behavior still reports the missing ZIP.
- In a separate subtest make the target application's log path a directory or otherwise obstruct only that file. Capture logs through a test `slog` handler. Stage or toggle through the signed route and compare its actual HTTP result and committed state with the unrestricted path. Force both acceptance and terminal append attempts on an authorized Publish, and verify the signed by-ID route reports the original receipt and result. Match an operator warning on namespace, action and an append error. The operations history route may return generic 503 until storage is usable. Verify a separate application on the same fixture still appends.

### 4. Existing late confirmation and restart witnesses

- Locations — `platform/internal/cloudbackend/pack_history_integration_test.go` in `TestRetainedPackLateConfirmationIntegration`, and `platform/internal/cloudbackend/publication_recovery_integration_test.go` in `TestPublicationRecoveryProcess`.
- For the real TLS loss, assert that acceptance is the only log event while the original ID remains pending or unconfirmed. Observe late same-JVM success and read exactly one matching outcome with the original actor and version. Use the existing publication waiter hooks or a narrowly scoped polling assertion to wait for the post-commit append. The by-ID receipt and file have different commit boundaries.
- Start a native recovery fixture with an acceptance logged for the original queued ID, then use its existing child-process witness around the dispatch marker. Recover on the same log root. Confirm HTTP 200 by-ID with the persisted interruption diagnostic and a single failed outcome under the original ID. Restart against the same database and log again to confirm no duplicate failure event.
- In the marked original that exits before confirmation, verify acceptance only after startup classifies it unconfirmed and after verified exit updates the durable receipt and releases holds. Automatic restoration adds no acceptance or outcome event. Use direct store wiring with the same shared test log for fixture inserts made outside REST, and check those writes do not bypass the code that creates events.

## Safe Verification Commands

- Red route and focused file tests — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogRoutes|TestApplicationOperationsLogStore)$' -count=1 -v`.
- Native integration and inherited recovery boundaries — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRecoveryProcess|TestPostgresStagingIntegration|TestPostgresApplicationVariablesIntegration|TestApplicationRequestsAdmissionIntegration)$' -count=1 -v`.
- Concurrency — `go -C platform test -race ./internal/cloudbackend -run '^(TestApplicationOperationsLogStore|TestApplicationOperationsLogIntegration)$' -count=3` with the repository's configured local C toolchain and disposable PostgreSQL.
- Full safe suite — `go -C platform test ./... -count=1` with the established disposable PostgreSQL and pinned Java fixtures enabled. Avoid any default production application-logs write during these tests.
- Diff checks — `git diff --check`, Go formatting checks and explicit whitespace checks on new files.

## Optional Developer Checks

None. PR 2.2.12 may reuse the native signed history witness and adds audit verification through its disposable deployed ingress workflow.

## Exit Criteria

- [x] The missing route reproduces as HTTP 404 on baseline, and the implemented route passes signed access, isolation and JSON error checks.
- [x] Each of the four ticket acceptance criteria has a named executable witness, including pending or unconfirmed acceptance, late success, unknown original exit, and interrupted queued failure.
- [x] Complete events remain in file append order under parallel reads and writes. Torn and malformed bytes preserve readable complete entries around them.
- [x] File append failure leaves the caller's true result and durable receipt unchanged, reports the scoped operator warning and cannot alter another namespace.
- [x] Submitted variable values are absent from both signed history and raw stored events. Repeated switch selections and an already absent DELETE produce no log event.
- [x] The focused, inherited, race and broad Go suites pass with disposable local fixtures, along with formatting and whitespace checks. The handoff names the audit evidence available to the closeout.
