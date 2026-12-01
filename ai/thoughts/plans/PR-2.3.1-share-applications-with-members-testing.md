# Application memberships and authorization testing plan

## Change Summary

Verify email-based pre-sign-in sharing, current role checks inside shared operations, per-request authorization lifetime, real Manager persistence, and accurate access and lifecycle history. Verify signed REST dispatch through the production mux without live Auth or Java dependencies for this ticket.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Signed discovery and membership | Incorrect identity handling, missing Caller applications, unstable URLs or unauthorized changes | Signed Owner/Manager/Caller/outsider cases, normalized emails, actual response bodies and Postgres membership rows |
| Shared operation admission | A handler supplies a missing role check, a second lookup vetoes a previously admitted request, or malformed inputs alter rejection precedence | Direct service and REST assertions, exact lookup counts, existing malformed and unread-body regressions |
| Writes and Invoke | Owner-only SQL prevents Manager use, or denial writes stage data, audit entries or receipts or dispatches engine work | Real Postgres, temporary pack and audit roots, recorded engine Validate/Publish/Invoke calls and captured persisted actors |
| Audit and deployment wiring | Null role keys dropped on read, audit failure turns a committed mutation into a failure, or client controls URL origin | Read/re-encode history checks, failed archive append with captured warning, and configured-origin tests |

## Existing Coverage and Environment Constraints

`applications_rest_test.go` has a local asymmetric issuer and store spy. `application_settings_rest_test.go`, `publication_rest_test.go`, `staging_rest_test.go`, `pack_history_rest_test.go` and `invocation_rest_test.go` exercise production handler registration and early errors. Preserve those checks while moving their fakes to current-role lookup.

`database_integration_test.go` defines `postgresFixtureSettings`, `postgresIsolate` and `serveFixture`. It uses explicit disposable loopback PostgreSQL, a database name starting with `loomspan_test_`, an absolute test password-file path and a role that can create isolated fixture databases. The orchestrator has provisioned that fixture and confirmed the baseline migration test. Use it for required SQL evidence. Generic `go test` without the fixture can pass with these tests skipped. `reviewed_packs_integration_test.go` and `invocation_integration_test.go` provide actual lightweight Console/engine paths and observation control. Use temp roots for packs and logs. None of the checks reach a deployed instance or live issuer.

## Failing Test First

- Name: `TestApplicationMembershipDiscoveryRequiresSignedUser`, incorporated into `TestApplicationMembershipREST` after the route was added
- Type: Signed REST against the served router and in-process application store double.
- Location: `platform/internal/cloudbackend/application_memberships_rest_test.go`
- Arrange/Act/Assert: Request GET on the applications collection without credentials and expect 401. The completed discovery test also exercises signed invalid and empty discovery, and the PostgreSQL test covers owned, Manager and Caller records, the equal ID and namespace fields, and the exact configured URL.
- Expected pre-fix failure: GET has no registered collection handler and returns 405.

## Tests to Add or Update

### 1. `TestApplicationMembershipREST` and `TestApplicationPermission`

- Type: Signed REST fixture and direct admission check.
- Location: `platform/internal/cloudbackend/application_memberships_rest_test.go` and `applications_rest_test.go`
- Proves: Credentials are checked before lookup. Owner, Manager and Caller satisfy only their inherited permissions. Both no-match cases use the same 404. A role below the requested minimum yields 403. Lookup faults yield retryable 503. A signed user with no entries receives `{"applications":[]}`. The REST payload and documentation URL agree with the Phase 3 contract. An arbitrary Host and X-Forwarded-Host cannot change the configured origin. Member mutation routes normalize the target and accept only assignable roles.
- Inputs and isolation: Signed fixture issuers, role-aware application spy and injected public origin. Include absent, altered and valid tokens. Record store calls to separate check failures from transport authentication failures.

### 2. `TestPostgresApplicationMembershipIntegration`

- Type: Real Postgres and signed REST, with direct service reads and status transitions as useful.
- Location: `platform/internal/cloudbackend/application_memberships_integration_test.go`
- Proves: New migration works. Owner grants a padded mixed-case email before that address first signs in. Signed discovery reports its owned app and Manager/Caller apps with matching namespace fields and exact absolute URL and omits another owner's unrelated app. Member listing includes the unchanged Owner and normalized address. Repeat create follows the owner/slug contract.
- Inputs and isolation: Use `postgresIsolate`, `serveFixture`, signed tokens and a temporary operations-log root. Change Manager to Caller, remove the membership and repeat both a matching grant and absent removal as no-ops. Compare the SQL row and the public operations-log response. Check actor, normalized target, timestamp, exact action names, both old/new wire keys and explicit null sides. Try changing/removing owner and assigning Owner. Check no state or history change. Exercise warning capture by making the disposable log path unusable for a fresh effective mutation, then confirm its membership is durable.
- Expand `TestPostgresMigrationIntegration` in `database_integration_test.go` for the embedded migration inventory and membership relation. Preserve earlier checks of partial migration and recovery.

### 3. `TestApplicationMembershipSettingsParity`

- Type: Direct service and signed REST against the same role-aware fixture.
- Location: `platform/internal/cloudbackend/application_settings_rest_test.go` or `application_memberships_integration_test.go`
- Proves: Owner and non-owner Manager can both change the requests setting using each path. Caller receives the same role denial in both paths. An injected access read fault produces retryable unavailability directly and 503 via REST. Denials preserve setting, history and zero writer invocations. Use non-no-op desired values to catch absent mutations and spurious writes. One access lookup per attempted operation is observable through the fake.
- Inputs and isolation: Mint and verify the same signed identities for direct and REST calls. Use the disposable SQL settings and temporary log root for persistence, or inject the access failure around the real SQL store to keep the rest of the operation unchanged.

### 4. `TestPostgresApplicationMembershipLifecycleIntegration`

- Type: Disposable Postgres, signed REST, direct shared service calls and a lightweight Console/engine fixture.
- Location: `platform/internal/cloudbackend/application_memberships_integration_test.go`, reusing `reviewed_packs_integration_test.go` fixtures
- Proves: A distinct Manager stages and explicitly validates, publishes, restarts, reads status and requests/history, lists and downloads packs, reads operations log, and updates variable and runtime settings. Preserve Phase 2 status, receipt and pack shapes. Persist staged-by as Manager, preserve actor on confirmed Publish origin in retained pack history, and record that actor in acceptance/outcome and relevant setting or variable actions.
- Inputs and isolation: Use Owner only to create the namespace and grant access. Use a distinct Manager for actions and a Caller for denial cases. Provide suitable local ZIP bytes, controlled validation report and publication observation. A denied Caller Stage/Publish/settings call and denied Manager access mutation cannot change stage pointer or files, application data, operations log, receipt count or engine dispatch counters. Compare before/after snapshots rather than relying on an HTTP status alone.

### 5. `TestPostgresApplicationMembershipAdmissionIntegration`

- Type: Coordinated shared-operation test and signed REST fresh-poll check.
- Location: `platform/internal/cloudbackend/application_memberships_integration_test.go`
- Proves: Each ordinary Publish uses one access check. Pause the Publish after that check and before its queue/storage acceptance using the lazy argument supplier or an equivalent explicit signal. Commit a revocation or downgrade through the Owner operation before releasing Publish. Observe a success confirmation using the local engine fixture. The next signed status poll after revocation returns a response identical to unknown application, and after downgrade returns 403 while Caller Invoke dispatches successfully on that published application. Use new staged data or separate applications in both cases to avoid the same-publication shortcut.
- Lifecycle cases: Set the fixture namespace to Deleting. Verify no Stage bytes or revision, Publish receipt/version, setting mutation or Invoke dispatch. Existing row-lock contention tests cover Deleting winning between initial admission and locked write. For inaccessible or unavailable checks, verify no argument callback and zero writes or engine calls.

### 6. Audit wire and origin setup

- Type: Focused serialization and configuration checks.
- Location: `TestPostgresApplicationMembershipIntegration` covers persisted and re-encoded audit entries. `TestApplicationMembershipPublicOrigin` is in `platform/internal/cloudbackend/application_memberships_rest_test.go`.
- Proves: Both role keys survive persisted JSON parsing and response encoding for membership transitions. Existing actions omit the membership fields. Configured fixture origin determines all links. Configuration handling rejects an origin containing credentials, path, query or fragment, and absent configuration cannot generate a client-derived URL. Use existing deployment template tests if present or statically check the installer-to-template-to-command value.

## Safe Verification Commands

Run Go commands from `platform`.

- First red test: `go test ./internal/cloudbackend -run '^TestApplicationMembershipDiscoveryRequiresSignedUser$' -count=1`.
- Focused with disposable loopback Postgres configured: `go test ./internal/cloudbackend -run 'TestApplicationMembership|TestApplicationPermission|TestPostgres(ApplicationMembership.*|Migration)Integration' -count=1 -v`. Check verbose output for actual SQL test execution.
- Existing route and lifecycle suite with the same fixture configured: `go test ./internal/cloudbackend -count=1`. Tests requiring a real Java artifact may skip. Report them separately if unavailable.
- Broad offline-safe Go suite and Full Cloud command compile: `go test ./...` and `go build ./cmd/loomspan-cloud`. Prefer a build output under the repo's ignored build directory via `-o build/loomspan-cloud.exe` on Windows if writing a binary.
- Inspect all old locking/admission call sites with `rg -n 'authorizeManager|lockOwnedApplication|findOwnedApplication|RequireApplication' internal/cloudbackend`. The removed paths have no production callers. Remaining lookup callers have explicit operation minimums.

## Optional Developer Checks

None. External live companion and deployment acceptance are assigned to later workstreams by the phase plan.

## Exit Criteria

- [x] The signed GET collection test initially identifies the missing operation, then passes with the full membership contract.
- [x] Signed REST, direct-service and real Postgres membership/lifecycle cases pass. Required SQL cases show execution using the disposable fixture.
- [x] Allowed operations preserve Phase 2 outcomes and record the actual Manager as actor.
- [x] Denials preserve files, state, logs, receipts and engine counts. A successful admission survives revocation or downgrade, and the next request sees the new role.
- [x] The broad safe suite and Full Cloud command compile pass, with separately documented pre-existing or unavailable checks.
- [x] All acceptance criteria have executable evidence and no configured live services were used.
