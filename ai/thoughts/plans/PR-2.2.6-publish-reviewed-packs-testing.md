# Reviewed publication and explicit revalidation testing plan

## Change Summary

Verify named fresh revalidation, revision-specific cache evolution, and reviewed Publish selection through signed REST, native PostgreSQL and the authenticated engine client. Keep the existing archive and exchange limits and verify under-lock protection by physical ZIP digest.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Route and authorization | Unknown or foreign revision leaks storage state, or Deleting can start engine work | Route-level signed checks and native selection with zero side effects on rejection |
| Validation | Cached advice masquerades as fresh, settings are stale, values are read, or a partial report overwrites last completed advice | Signed validation of superseded bytes with variable edits, multipart assertions and persisted report/timestamp comparison |
| Concurrent Stage | Automatic work duplicates requests, returns another revision's advice, or loses immutable authorship | Existing Stage suite plus gated explicit and automatic overlap at the same revision |
| Publish | A changed warning accepts the wrong bytes or allocates a receipt | Signed A/B/C selection, expectation counters, exact wire ZIP and durable pointers |
| Retention | Removing a reused digest blocks accepted work | Native transaction and confined temporary pack root with all three protection sources |
| Engine placement | Reusing stale placement dispatches to terminating or unsynchronized pods | Per-peer exchange counters, immutable prior durable current and production fake Kubernetes watch regressions |

## Existing Coverage and Environment Constraints

- `staging_integration_test.go` covers signed Stage with native PostgreSQL, duplicate/current digest races, invalid cache, superseded revisions, rejected discovery and persistence failure. `staging_fixture_test.go` has the in-memory store, stage ZIP helpers and authenticated peers. `staging_java_integration_test.go` contains `stageSQLBackend`, `stageFrameworkVersion` and the pinned Java Stage integration.
- `publication_integration_test.go` covers durable and scoped receipts, real SQL ordering, digest protection through receipts and signed placement. `publication_inputs_integration_test.go` proves one captured value/settings snapshot. `publication_test.go` covers queue/confirm mechanics. Keep these current as store signatures change.
- `engine_observation_test.go` and `pod_watch_test.go` use a loopback Kubernetes API. The existing `TestEngineDispatchPausesDuringWatchLoss` distinguishes watch loss, relist without a live watch, a synchronized terminating observation, and a fresh authenticated target. `TestEngineDispatchEligibility` checks Ready=False eligibility without routing Invoke.
- PostgreSQL integration requires explicit `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` in the disposable loopback fixture. `postgresIsolate` creates isolated test databases under that fixture. The opt-in Java tests use the absolute `LOOMSPAN_TEST_STAGE_ENGINE_JAR` for the current Framework pin. This ticket needs no live cluster or production database. Use the local pinned build from the PR 2.2.4 handoff. Run real-clock regressions with `LOOMSPAN_TEST_STAGE_DEADLINE=1`.

## Failing Test First

- Name and location. `TestValidateRoute` in `platform/internal/cloudbackend/staging_rest_test.go`.
- Type. Ready route and authentication test without native PostgreSQL. Use the existing signer/verifier and the ready backend harness.
- Arrange and act. POST a syntactically valid `{"stagedRevisionId":"A"}` to the ready backend, initially without a bearer. Assert the 401 JSON response from the Manager gate and zero operation/store calls.
- Expected baseline failure. The absent route returns 404. Assert the readiness response separately after route registration. Start the signed historical case before revising SQL logic so the test detects cache reuse or missing `completedAt`.

## Tests to Add or Update

### 1. Validate route and selection admission

- Location. `platform/internal/cloudbackend/staging_rest_test.go` and `staging_integration_test.go`.
- Expand `TestValidateRoute` with startup 503, missing and invalid bearer 401, access denial/unavailable behavior through current Manager enforcement, and malformed content type and JSON, empty, missing, null and wrong-type revision IDs, and a trailing JSON value. Assert zero validation and SQL mutation on rejection.
- Use signed callers to prove the same 404 for an unknown, other-namespace or unretained revision. Seed Deleting and verify 409 before ZIP read or engine call, including a transition before the app lock is acquired if the fixture permits controlled ordering. Distinguish actual DB or unreadable-storage errors from absence. Assert no staging or publication pointer changes on any validation attempt.

### 2. Fresh and interrupted explicit validation

- Location and type. `TestPostgresExplicitValidationIntegration` in `platform/internal/cloudbackend/staging_integration_test.go` or a neighboring explicit-validation integration file. Use signed-owner REST, real SQL, a temporary pack directory and loopback mTLS.
- Give A two authored references to one missing name and one reference to a name initially configured. Stage A and cache a completed report, which may be invalid. Capture A's actor, staging time, diagnostics and `checked_at`. An identical upload returns the same ID, actor, time and completed feedback without another Java call.
- Stage B, change the Manager's trace or mission-timeout selection and configured names, then explicitly validate A. Check original A bytes and latest effective settings in the multipart request, with no `variableValues`. Instrument the configured-names callback and existing value-reader boundary if practical or reuse the PR 2.2.3 evidence that the shared helper only reads names. Require every missing location in authored order alongside Java's complete diagnostics. A completed invalid response still uses HTTP 200 and its RFC 3339 `validation.completedAt` must equal A's persisted `checked_at`. B's feedback and current staging pointer stay independent.
- Gate A's validation response while a different ZIP becomes the current staged revision, then release it. Compare A's persisted report/time with the attempt and verify the newer revision's report/time is unchanged by A's completion. Reupload A's historical bytes once current differs and verify a new revision with distinct current ID and a fresh check, one shared digest file, and unchanged historical advice and provenance.
- Break a later A check at the engine body or respond with partial malformed JSON. Expect 200 unavailable for A with a message and no report, missing paths or completion time. Read the durable reports and timestamps for both revisions. Assert A retains its previous completed result and that the prior cache is returned on an identical upload when A is current. Reuse the Stage save-failure path to exercise the common worker save behavior.
- Seed an accepted revision without a saved result using the store fixture, or leave it uncached after an unavailable Stage. Gate a fresh explicit attempt, then submit an identical Stage and prove it shares that active attempt. Exercise an overlapping explicit request with changed settings and verify it dispatches independently. Use gates for outcome ordering and check that only the last actual completed write is saved. Ensure shutting down drains registered workers and that one caller's cancellation does not cancel a shared attempt.

### 3. Reviewed Publish selection and receipt

- Location and type. `TestReviewedPublicationIntegration` in `platform/internal/cloudbackend/publication_integration_test.go` or a neighboring integration file. Reuse `newRESTIssuer`, `stageSQLBackend`, `makeStageTLS`, `publicationObservationPeer` and existing receipt readers. Give the signed Publish test helper a selection body with the warned-about field when needed.
- Stage A and B, submit A, and assert A/B warning with the exact IDs. Stage C before the confirmation. Confirm A/B and assert A/C warning with no ID or version. Confirm A/C and require one additional fresh Validate and one Publish exchange. Check exact A bytes in both calls, captured settings, and a value map only on Publish. Assert successful receipt projected by ID, current publication points to A, current stage remains C, and A's saved advisory advice is untouched by the Publish attempt.
- Stage another newer revision, remove a variable needed by already published A and make placement unavailable. Assert A first produces the fresh warning and then 200 `already_published` with no request ID, target version, Validate, Publish or new DB receipt after matching confirmation. Validate a malformed confirmation before the store with an authorized caller. Retain no-staged selection and authenticated by-ID scoping checks.
- For a new historical selection, also check missing referenced values after a cached valid Stage yields 422 and an accepted failed ID. Repeat for known engine rejection preserving status and diagnostic and for unavailable fresh validation producing 503 with the ID and zero Publish call for that attempt. Use existing targeted wire/deadline tests for expensive timings and prefer real SQL/receipt effects at the new historical selection boundary.

### 4. Digest protection and simulation

- Location and type. Update the retention ordering subtest of `TestPublicationRequestIntegration` in `platform/internal/cloudbackend/publication_integration_test.go`. Use the same PostgreSQL application lock as admission and the shared predicate. Run file removal only inside the temp pack root while the transaction owns the lock. Use a superseded candidate on both orders.
- Confirm Publish first then simulated removal skips the retained file. Remove an unprotected superseded ZIP first, then confirm its reviewed revision through signed REST and verify 409 re-upload, no receipt or version, no Java exchange and no staging movement.
- Test the three sources independently by advancing staging or publication as necessary. Keep a second pending/unconfirmed receipt referencing a different revision with the first failed operation's digest. Show removal stays blocked after the first fails and that unrelated digests/namespaces do not qualify. Old successful history without a current pointer and terminal failures do not protect alone. Observe actual filesystem existence, not only query output. Preserve the historical schema rows for PR 2.2.7.

### 5. Engine placement and real exchange contracts

- Location. `platform/internal/cloudbackend/publication_integration_test.go` under `TestPublishPlacement`, along with `engine_observation_test.go` and `pod_watch_test.go`.
- Hold the Validate response for an accepted historical Publish with an existing durable current version. Observe the original terminating alongside a replacement before release. Use distinct peer identities or counters so the test detects dispatch to either pod. Require zero Publish to both, 503 placement failure on the original receipt, by-ID 200 with failed state and an unchanged current publication pointer. Retain the post-marker-write overlap and lost-reply fixtures.
- Prove the actual shared gate with `TestEngineDispatchPausesDuringWatchLoss`, including the relist/watch handshake and the new authenticated observation after peer replacement. Add a signed Publish or explicit validation admission with loopback peer counters during an unsynchronized update if needed to observe zero outbound calls from the new paths. Exercise an initial Publish to a sole nonterminating Ready=False peer reporting an empty authenticated snapshot. Its Validate and Publish each dispatch once and the 204 confirms a durable first publication.
- Reuse `TestStageOutboundDeadline`, `TestPublishOutboundDeadline`, Java Stage/Publish and applicationclient report-limit tests. Preserve 32 MiB encoded discovery, independent 16 MiB Java report, complete exchange or unavailable, and separate full 30s budgets. Preserve routing refresh on Java Publish 204 and the existing outcome handling when an already dispatched reply goes missing.

## Safe Verification Commands

- Red and focused route. `go -C platform test ./internal/cloudbackend -run '^TestValidateRoute$' -count=1 -v`.
- Staging and reviewed publication. `go -C platform test ./internal/cloudbackend -run '^(TestValidateRoute|TestPostgresExplicitValidationIntegration|TestPostgresStagingIntegration|TestStagePlacement|TestPublicationRequestIntegration|TestReviewedPublicationIntegration|TestPublishPlacement|TestPublishCapturedInputsIntegration)$' -count=1 -v` with native PostgreSQL enabled.
- Watch/placement and bounds. `go -C platform test ./internal/cloudbackend ./internal/applicationclient ./internal/publicationpack -count=1` with native PostgreSQL enabled.
- Exact clock regressions. Set `LOOMSPAN_TEST_STAGE_DEADLINE=1` and run `go -C platform test ./internal/cloudbackend -run '^Test(Stage|Publish)OutboundDeadline$' -count=1 -v -timeout=9m` with the disposable database.
- Full suite. `go -C platform test ./... -count=1` with disposable PostgreSQL and the locked Java fixture enabled. Finish with `git diff --check` and verify the new plan and code files are within scope.

## Optional Developer Checks

None. Signed ingress verification belongs to the integrated lifecycle acceptance ticket.

## Exit Criteria

- [x] Confirm the initial route test fails on baseline because the route is absent, then passes with current authorization.
- [x] Signed REST, PostgreSQL, and authenticated engine suites verify all five ticket acceptance criteria with the native fixture enabled.
- [x] Verify unpublished and already-published selection paths allocate no receipt when their contract says no acceptance. Accepted failures remain queryable.
- [x] Verify revoked eligibility, exact byte and diagnostic fidelity, and last completed report preservation.
- [x] Run the focused, deadline, broad Go and diff checks, recording the required test results in the implementation handoff.
- [x] Tests use only controlled local processes, isolated schemas and temporary ZIP or engine fixtures.
