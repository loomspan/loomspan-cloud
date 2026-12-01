# Application skill roles testing plan

## Change Summary

Verify the Owner-only definition and assignment operations and the direct user's admitted grants through production REST, the shared Go boundary, PostgreSQL, the authenticated engine transport, and the Java role evaluator. Use local fixtures. [Implementation plan](PR-2.3.2-grant-application-skill-roles.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| REST and operation admission | A Manager or Caller could edit access, or malformed input could mask a denial. | Signed credential tests plus direct shared calls with input callbacks that must remain unread on denial. |
| Persistence and isolation | Existing member or definition deletes could leave live grants, and equal names across namespaces could leak. | Disposable Postgres lifecycle tests, exact namespace listings and owner eligibility, and concurrent admission/cleanup assertions. |
| Request-time grants | A revocation after access check could affect an admitted request, or first use could forward `null` or user-supplied roles. | Pause after admission through the operation's input callback, revoke via real REST, and check two engine payloads plus normal denial. |
| Framework policy semantics | A literal name beginning with `ROLE_` could incorrectly authorize a different skill. | Java service authority assertions and published skill outcomes for both distinct names. |
| Operations log | No-ops, pre-admission denials or rolled-back changes could add entries, or cleanup could omit entries. | Compare exact effective changes and namespace log state around those operations. |

## Existing Coverage and Environment Constraints

- `platform/internal/cloudbackend/applications_rest_test.go` provides `newRESTIssuer` and locally signed verified user tokens. The prerequisite `application_memberships_integration_test.go` adds `membershipCall`, `memberBody`, and `verifiedFixtureMember` for signed member setup and shared service calls. Recheck these symbols after PR 2.3.1's commit.
- `platform/internal/cloudbackend/database_integration_test.go` provides `postgresFixtureSettings`, `postgresIsolate`, and migration coverage. `staging_java_integration_test.go` supplies `stageSQLBackend` for real REST composition. Set `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, and an absolute `LOOMSPAN_TEST_PGPASSWORD_FILE` only for an explicitly provisioned disposable loopback server. Start with an isolated database per test. Run the disposable suite with the available local fixture and request tool escalation if sandbox loopback disallows that server.
- `platform/internal/cloudbackend/invocation_integration_test.go` demonstrates a real router path, HTTPS headers and payload assertions, signed REST identities, and known versus unknown dispatch outcomes. Use its fixture patterns, with `seedConfirmedPublication` and authenticated observations for the new role test. `operations_log_integration_test.go` demonstrates a blocked log append with the operation still committed and the operator warning asserted.
- `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationControllerTest.java` has a real published restricted skill and a recording template for exact authorities. Run with Java 21 and the starter version matching `platform/framework-inputs.lock`. Exact-commit packaged evidence can use `execution-engine/build-pinned.ps1`, then the existing Java smoke only with intentional local environment setup. No live issuer or companion is required.

## Failing Test First

- Name — `TestPostgresApplicationSkillRolesIntegration` first definition and list.
- Type — Signed REST with production startup and disposable PostgreSQL.
- Location — `platform/internal/cloudbackend/application_skill_roles_integration_test.go`.
- Arrange an owner, verified bearer, and one application. Send `PUT /skill-roles` with `{"name":"reviewer"}`, expect 204, then GET and expect the `reviewer` name. Reuse `membershipCall` with the new relative routes so the initial test compiles on the prerequisite checkout.
- Expected pre-fix failure — The existing mux has no `/skill-roles` entry and returns 404 on PUT. Capture the exact failure before adding its route.
- Add a second Java regression before changing the wrapper. Send `ROLE_reviewer` to a skill requiring only `reviewer` and expect 403. The prior idempotent-prefix conversion produces 200.

## Tests to Add or Update

### 1. `TestPostgresApplicationSkillRolesIntegration`

- Type — Integration with real signed REST authentication, disposable PostgreSQL and the application operations log.
- Location — `platform/internal/cloudbackend/application_skill_roles_integration_test.go`.
- Create two namespaces under the same owner and define `reviewer` in both. On both, list `[]` initially and verify the name after define. Try exact duplicates and missing removes. Grant on the first application using a mixed-case, whitespace-padded email already added through `/members`, before constructing that user's signed token. Grant the implicit owner on the first as well. Verify role listing returns normalized email and an explicit empty array for an eligible member with no assignments. The second app must have a distinct assignment set with the same role names.
- Reject missing member and missing role references on grant, including a member or role that exists only in the other app. Verify Manager and Caller receive 403 at the actual REST entry point. Attempt representative shared operations directly as the verified non-owner with a callback that would fail the test if read. Try an unrelated signed user, bad bearer, malformed inputs, and an authorized mutation against `Deleting`. Assert the appropriate shared outcome and unchanged stored state around each case.
- Downgrade Manager to Caller, verify grants remain, then remove and re-add the member and verify an empty set. Assign several members including Owner on one definition, then delete it and define the same literal again. All affected grants are absent. Keep an unrelated definition and assignment in the target app and a same-name assignment in the second app to prove cleanup isolation. Check committed rows and wire responses.
- Exercise a competing grant and member removal through the real Postgres transactions. Both legal orders leave no grant for the removed user. Use a held application row or a controlled transaction barrier if testing the order, without timing sleeps. At minimum verify the resulting state after both outcomes and re-add to detect resurrection.
- Decode `/operations-log` and account for every effective `skill_role_defined`, `skill_role_deleted`, `skill_role_granted`, and `skill_role_revoked`, including revocations caused by removing a membership and deleting a definition. Assert `actor`, timestamp, `name`, and normalized `email` when the action has a subject. Assert no-op calls, failures and the other application have no unexpected entries. Exercise a controlled log append failure and verify the successful change is still present and the warning identifies the operation.

### 2. `TestPostgresInvokeSkillRolesIntegration`

- Type — Signed production REST and direct Go admission against disposable PostgreSQL and a lightweight authenticated engine.
- Location — `platform/internal/cloudbackend/application_skill_roles_integration_test.go` or the existing adjacent `invocation_integration_test.go` if reusing its placement harness.
- Prepare confirmed publications and eligible engine observations for two apps. Give the first app's member `reviewer` before sign-in, leave the owner temporarily without grants, and define the same name in the second app without granting that member. Assert issuer `loomspan-cloud`, exact normalized subject, and same-app roles only, with `[]` when empty. Send an untrusted `caller` object and `roles` through actual REST and assert they confer no authority. Later grant the owner a role and verify exactly that name reaches the engine.
- Start a shared Invoke with the signed verified member and a deferred `operationInput` that coordinates a revocation after successful admission but before dispatch. The callback may call the signed owner REST revoke and resume synchronously. Assert the first engine payload still holds `reviewer`. Next call through REST with the same member token and assert `roles: []`. Return a deterministic known 403 and exact message from the engine for that invocation and verify the public response preserves both. An injected access lookup failure must read neither input nor engine results and yield retryable 503 through REST with zero dispatches.
- Keep current `TestInvokePlacementIntegration` role-free expectations valid. Confirm there is no unintended change to pre-dispatch failure or result-loss handling.

### 3. `InvocationControllerTest`

- Type — Existing Java wrapper integration and service test.
- Location — `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationControllerTest.java`.
- Publish skills requiring `reviewer` and `ROLE_reviewer` respectively. No roles gives the known 403 without a skill execution. Assert cross-role denials and role-matched success. Update the recording template test to assert authorities `ROLE_reader` and `ROLE_ROLE_owner` for wire values `reader` and `ROLE_owner`. Retain principal identity, normal response, and previously installed security context restoration checks.

### 4. `TestPostgresMigrationIntegration` and prerequisite regressions

- Type — Disposable PostgreSQL migration and contract regression.
- Location — `platform/internal/cloudbackend/database_integration_test.go`, `application_memberships_integration_test.go`, and application route/store tests using fixture implementations.
- Update migration inventory assertions and verify role tables are present after the baseline upgrade. Re-run membership and settings parity tests along with existing invocation tests to detect changed admission, unchanged membership lifecycle and explicit empty role envelopes.

## Safe Verification Commands

- Focused Go from `platform/` with the four disposable `LOOMSPAN_TEST_PG*` variables — `go test ./internal/cloudbackend -run '^(TestPostgresApplicationSkillRolesIntegration|TestPostgresInvokeSkillRolesIntegration|TestPostgresMigrationIntegration|TestPostgresApplicationMembershipIntegration|TestInvokePlacementIntegration)$' -count=1 -v`.
- Related database suite, same environment and working directory — `go test ./internal/cloudbackend -count=1`.
- Full safe Go suite from `platform/` using locally materialized locked Framework inputs — `go test ./...`.
- Focused Java from `execution-engine/` with Java 21 and locally available Maven artifacts — `mvn --offline --batch-mode --no-transfer-progress -Dtest=InvocationControllerTest test`. Run `mvn --offline --batch-mode --no-transfer-progress test` for the wrapper suite when those dependencies are available. Use the documented pinned build to produce missing starter artifacts within the authorized environment if needed.

## Optional Developer Checks

- Packaged smoke, when the pinned JAR, Java 21, and disposable PostgreSQL are ready — set `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to the absolute JAR path and run `go test ./internal/cloudbackend -run '^TestInvokeRealJavaIntegration$' -count=1 -v` from `platform/`. This is additional evidence beyond the required role-specific Go and Java tests above.

## Executed Verification

- The disposable PostgreSQL pre-fix run returned HTTP 404 on `PUT /skill-roles`. The pinned Java controller pre-fix run returned 200 where a prefixed literal must receive 403 and showed that the old wrapper reused the prefixed role as an authority.
- The five focused PostgreSQL tests in the safe command list passed, including both skill-role suites. The admission check test observed six dispatches. An admitted call retained its roles after a revocation and the next request forwarded an empty array. The operations log matched the effective definition and assignment changes, including implicit revocations and append failure behavior.
- `go test -p=3 ./... -count=1` passed with the disposable PostgreSQL fixture. After tightening literal Unicode validation, the two role tests and all application variable tests passed with `go test ./internal/cloudbackend -run 'TestPostgresApplicationSkillRolesIntegration|TestPostgresInvokeSkillRolesIntegration|Test.*Variable' -count=1 -v`.
- Both skill-role suites passed again under the Go race detector with the disposable PostgreSQL fixture. The Full Cloud command built successfully.
- An isolated offline Maven reactor used Framework `f7644166cbd4495f5ff33171f8180bfd2e109424` from the previously verified Phase 2 local starter build and the current wrapper source. `InvocationControllerTest` passed 7 tests, including literal authority mapping, access to each matching published entry point, and denial for the other spelling.
- Offline wrapper verification passed all 67 wrapper tests and packaged the engine JAR. The bundled starter matched the reactor starter byte for byte. The optional `TestInvokeRealJavaIntegration` smoke passed with that JAR and the disposable PostgreSQL fixture.

## Exit Criteria

- [x] Observe the pre-fix failures for the new route and literal-name mapping when practical.
- [x] Run the role and migration tests with the PostgreSQL gate enabled and show no skip of the new scenarios.
- [x] Run the Java wrapper regression and verify the exact authority names and public policy outcomes.
- [x] Run the broadest safe relevant repository suites and record results accurately.
- [x] Verify the ticket's scoped errors, admission snapshot, effective audit entries, namespace isolation, role cleanup and ordinary denial through executable tests.
- [x] Confirm disposable databases and loopback fixtures are the only services exercised. Report any optional packaged smoke separately from completed verification.
