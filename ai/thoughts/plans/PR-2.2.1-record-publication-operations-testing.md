# Publication identities and dispatch evidence testing plan

## Change Summary

Verify the new receipt schema against real Postgres, startup migration from Phase 1 and the process boundary before Go sends engine Publish. Use the established signed owner, isolated Postgres database and loopback engine fixtures.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Migration | A version can be mistaken for the originating request ID or current bytes can be lost | Upgrade migration 4 to 5 with unrelated distinct version and ID, a retained ZIP, and saved provenance |
| Admission and retention | A receipt can outlive its ZIP, or validation can prevent generation of an accepted receipt | Interleave simulated removal and admission on the application row lock, and test offline engine receipt |
| Dispatch | A Java call can precede the committed evidence or overwrite it | Read evidence on Java request arrival, force marker failure, and kill a Go fixture process on each side of the write |
| Durable ordering | Late success can replace current after a newer queued or failed acceptance | Read older receipt, last confirmation, latest acceptance, and current separately after reopening SQL |
| Authorization and wire | Foreign lookup or a changed engine method can bypass current protection | Signed REST scoped lookup, local mTLS client tests, and Phase 1 Publish regressions |

## Existing Coverage and Environment Constraints

`platform/internal/cloudbackend/publication_integration_test.go` provides isolated migration, owner REST, placement and terminal-ordering subtests. `publication_test.go` exercises the in-process queue with fake store results, and `platform/internal/applicationclient/publication_test.go` exercises the engine wire request and acknowledgment, rejected, unsent and ambiguous dispositions. `database_integration_test.go` provides the disposable PostgreSQL fixture and migration gate. `staging_integration_test.go` and `invocation_integration_test.go` are affected by the current pointer fixture updates.

Set `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` as documented in [Local PostgreSQL integration](../../../platform/deploy/k3s/README.md#local-postgresql-integration). Use a disposable loopback test server, an absolute temporary password file and a `loomspan_test_`-prefixed database. The suite makes no PostgreSQL connections without this fixture. No deployed infrastructure or live credentials are required here.

## Failing Test First

- Name `TestPublicationRequestIntegration/restart_receipts_share_origin`.
- Type PostgreSQL integration in `platform/internal/cloudbackend/publication_integration_test.go`.
- Seed a successful Publish with distinct version and request ID. Before the new store helper exists, exercise the receipt constraint with a direct SQL insert of a Restart with its own request ID and the same target version. Verify it can commit under the planned schema. The current schema rejects the insertion because `operation` only allows Publish and versions are globally unique per namespace across receipts.
- After observing that pre-fix failure, retain the constraint assertion and expand the test through real Restart admission and outcome writes.

## Tests to Add or Update

### 1. `TestPublicationRequestIntegration`

PostgreSQL-backed and signed-owner REST tests in `platform/internal/cloudbackend/publication_integration_test.go`.

- Keep the migration 3 staging-advice regression. Add a migration 4 fixture with a successful Publish whose version differs from its request ID, a current application pointer, retained original ZIP, and a pending receipt with no original evidence. Use the embedded migrations to upgrade. Assert the new pointer resolves by request ID, current exposes the same version, exact ZIP and provenance survive, and only the ambiguous pending receipt was removed. Include a receipt with existing outcome or evidence to prove it is preserved. Assert the same version still cannot be allocated twice to Publish in one namespace.
- For `restart_receipts_share_origin`, accept two Restarts using the actual transaction helper against the same retained version. Assert distinct IDs and exact matching revision and digest. Supply original engine evidence, covering both a prior generation and observed absence, and confirm each independently. Assert the original Publish ID remains current with its original actor and first confirmation time. Use the authorized by-ID handler for the original and both Restarts, verify the latest and last confirmation select the later Restart, and keep foreign lookup coverage. Storage-level Restart admission must reject an application before first publication without creating a receipt.
- In the existing ordering cases keep P current, lose A's reply, and accept B through the same store. Verify queued B fences A's later success. Repeat with failed B and successful B. Close and reopen the fixture database connection and verify A by ID is succeeded at its actual confirmation time, latest B is still failed, last confirmation is A, and current stays P in the failed-B case. Duplicate confirmation must preserve the first timestamp. Include a mixed-operation later acceptance in the ordering coverage where it adds proof of the shared comparator.
- Exercise retention on both sides of the application row lock. In the admission-first case stage another ZIP so the selected digest's live protection comes from the pending receipt, then have a simulated remover acquire the same lock and recheck the persisted digest. Assert it keeps the file. In the removal-first case remove the selected ZIP under the same lock, then submit it and assert the 409 re-upload response and zero added receipts. A regular file with corrupted content still reaches acceptance, then full read/digest verification fails before Java. Verify symbolic links or other nonregular entries cannot be accepted where the fixture platform permits creation.
- In the existing scoped REST test verify authorization and selection still precede acceptance while unavailable validation or placement follows acceptance and returns the same receipt ID with a read-back terminal status.

### 2. `TestPublicationDispatchPersistence` and `TestPublishPlacement`

Process-boundary and engine-wire checks in `platform/internal/cloudbackend/publication_integration_test.go` or a focused `publication_dispatch_integration_test.go`.

- Use the existing isolated Postgres fixture. Create accepted requests using the real store. Start a separate Go test process of the same test binary via `os.Executable` and `exec.CommandContext` and pass only fixture identifiers and the credential file path in its environment. Synchronize with the parent before the marker call in one case and after `recordDispatch` has returned success in the other. Hold the child at the boundary and terminate it, then reopen SQL from the parent. The first row remains pending with no identity. The second remains pending with the committed original pod and JVM, even when no engine request was sent. Both retain the accepted request ID and digest. Use bounded waits and exact process cleanup. The separate-process test proves abrupt interruption of the dispatch marker boundary. Deployed startup recovery is exercised by PR 2.2.9 and PR 2.2.12.
- Drive ordinary Publish through signed REST and a loopback TLS fake. When the fake receives `POST /internal/v1/publish`, read the pending receipt's original pod and JVM through a separate SQL connection and assert both were committed. Fail the marker write with a bounded fixture failure and verify there are zero engine Publish calls and the original accepted receipt can be read as failed. Exercise a lost reply to verify unconfirmed and eventual confirmation retain the same persisted identity. Cover invalid or duplicate marker attempts at the store boundary.
- Reuse the placement and queue regression checks after the extra placement recheck. Exercise a target that is no longer eligible when the marker returns and assert no wire request to either target. Keep the existing queue and caller deadlines.

### 3. Related tests and fixtures

- `platform/internal/cloudbackend/database_integration_test.go` recognizes migration 5 and still verifies an original startup process recovers and applies migrations under lock.
- `platform/internal/cloudbackend/applications_integration_test.go`, `staging_integration_test.go` and `invocation_integration_test.go` seed and use an originating request ID distinct from its version. `publication_deadline_test.go` refers to the new pointer column.
- `platform/internal/applicationclient/publication_test.go` exercises `Publish` with the same route, parameters, dispositions and exact engine diagnostics. `platform/internal/cloudbackend/publication_test.go` retains queue behavior and implements the new store boundary for the fake.

## Safe Verification Commands

Run from `platform/` unless noted. Run the PostgreSQL-dependent commands with the loopback fixture configured and inspect named subtests for PASS rather than SKIP.

- Red `go test ./internal/cloudbackend -run '^TestPublicationRequestIntegration/restart_receipts_share_origin$' -count=1 -v`
- Focused `go test ./internal/cloudbackend -run '^Test(PublicationRequestIntegration|PublicationDispatchPersistence|PublishPlacement|PostgresMigrationIntegration)$' -count=1 -v`
- Related `go test ./internal/applicationclient ./internal/cloudbackend -count=1`
- Broad `go test ./... -count=1`
- Diff hygiene `git diff --check` from the repository root.

## Optional Developer Checks

None for this ticket. The local fixture gives executable evidence for its persistence and dispatch boundaries. The existing deployed lifecycle runner will cover cross-ticket Java restart and receipt reconciliation at closeout.

## Exit Criteria

- [x] Repeated Restart against one version fails on the Phase 1 schema for the expected constraint and passes after migration 5.
- [x] Migration, admission, wire dispatch, independent receipt reads and late-confirmation tests pass against local PostgreSQL with no skipped required subtests.
- [x] The broad safe Go suite and diff check pass.
- [x] Each acceptance criterion has executable evidence, including both interruption and retention orderings.
- [x] Routine verification uses only disposable local test state and loopback connections.
