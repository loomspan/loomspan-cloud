# Rotatable Application Integration Keys Testing Plan

## Change Summary

Verify signed Owner administration, two-key rotation, namespace and interface scope, concurrent key activity and trusted invocation metadata. The integration credential enters the same routing flow as an admitted signed user. The database is the authority for active keys and usage. [Implementation plan](PR-2.3.4-invoke-with-rotatable-integration-keys.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| REST credential selection | Wrong scheme, malformed header or prefixed credential enters the wrong verifier | Table-driven classification, production router, unchanged body/dispatch on denial |
| Application authorization | A key invokes outside its application or manages resources | Byte-identical inaccessible and missing 404, signed Manager and Caller denial, credential exclusion on the actual user-only routes |
| Credential persistence | An issued secret can be retrieved again, or key metadata is conflated with integration identity | Compare stored digest with expected digest of the synthetic secret, validate public metadata and audit JSON |
| Concurrent issuance and use | Duplicate issuance exceeds two active slots, older update regresses last use, or revocation invalidates an already admitted call | Real Postgres, separate concurrent requests, observed DB lock and controlled engine response |
| Invocation assertion trust | An untrusted issuer overrides integration identity or asserted roles override the signed user's roles | Captured outbound engine JSON for both credentials, empty/null/invalid assertions and actual response/dispatch assertions |

## Existing Coverage and Environment Constraints

- `applications_rest_test.go` provides `routeRuntime`, `newRESTIssuer`, signed tokens and application spies. `invocation_rest_test.go` provides `invokeUnreadBody`, checked error envelopes and the inclusive 20 MiB boundary cases. Use the route fixtures for in-process HTTP checks and the exact production paths.
- `database_integration_test.go` provides `postgresFixtureSettings`, `postgresIsolate` and `serveFixture`. `application_memberships_integration_test.go` demonstrates signed and direct shared application calls plus deterministic engine gates. `invocation_integration_test.go` has a lightweight authenticated placement and engine fixture that seeds a confirmed application and inspects outbound wire metadata. Extend that pattern and extract only the common setup needed to avoid duplicating the longer engine harness.
- `application_settings_rest_test.go` and `publication_integration_test.go` show an observed lock-wait barrier via a held transaction and `pg_stat_activity`. `operations_log_integration_test.go` shows temporary audit file isolation and reads. When prerequisites have committed, confirm helper names and retained fixtures. [Research](../research/PR-2.3.4-invoke-with-rotatable-integration-keys.md)
- The SQL cases require an explicitly selected disposable localhost PostgreSQL instance with a test user able to create isolated databases. The repo checks an absolute fixture password file and a database prefixed `loomspan_test_`. Configure it through the documented `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, `LOOMSPAN_TEST_PGPASSWORD_FILE` inputs. Keep real credentials out of fixtures and avoid any configured deployment.
- Use the local signed issuer and authenticated fake engine. The preceding companion ticket provides the actual Full Cloud user-only MCP boundary. The new behavior is in Go and can be observed at the lightweight engine boundary. The Java role mapping was exercised by the preceding ticket's Java tests. Live sign-in and companion verification is outside these checks. [Platform verification](../../../platform/AGENTS.md) · [Phase 3 scope](../phases/go-backend-phase-3-access-and-companions.md)

## Failing Test First

- Name `TestIntegrationKeyREST/management_route_requires_user`.
- Type. In-process production REST mux test.
- Location `platform/internal/cloudbackend/application_integrations_rest_test.go`.
- Arrange/Act/Assert. Start a ready route fixture using `New` and `routeRuntime`. Send unauthenticated GET to `/api/cloud/v1/applications/u1-sales/integrations`. Require 401 JSON, `WWW-Authenticate: Bearer` and no user lookup or JWKS activity.
- Expected pre-fix failure. The absent route returns 404 rather than the signed-user challenge. Confirm the failure before registering the endpoint and record the command and outcome.

## Tests to Add or Update

### 1. `TestIntegrationKeyREST`

- Type. REST authentication boundary and request-classification tests.
- Location `platform/internal/cloudbackend/application_integrations_rest_test.go` and focused existing Invoke tests in `invocation_rest_test.go`.
- Proves. The four methods are mounted and return standard retryable startup JSON. Ready requests authenticate before owner lookup and before create input. On Invoke use tests of the small credential classifier to cover exact single-header Bearer grammar, case-insensitive scheme, invalid or absent header, recognized prefix with malformed suffix, no prefix, and legitimate opaque key. Inspect production control flow to confirm a key classification leads to the key path only. The existing asymmetric verifier can reject invalid compact JOSE before any JWKS request, so an absence of fetches alone is insufficient evidence of branch selection.
- Inputs and doubles. Signed fixture issuer, existing store spy, `invokeUnreadBody`, absent runtime for startup, and an isolated invalid-key store or closed database for unavailable-operation responses. Include valid-format unknown key through the real database in test 3. Verify its 401 differs from a verifier-unavailable signed JWT's 503 when the fixture stops serving JWKS. Verify an unavailable database attempts the key verification path and produces retryable 503 before body consumption and dispatch.
- Edge cases. Wrong HTTP method, blank name and trailing JSON, multiple Authorization headers, extra whitespace under existing grammar, malformed prefixed key, protected user-only path, and normal signed JWT still working. Use the actual wire error contract in helpers.

### 2. `TestPostgresApplicationIntegrationsIntegration`

- Type. Production REST and shared-operation PostgreSQL integration.
- Location `platform/internal/cloudbackend/integration_keys_integration_test.go`.
- Setup. Isolate one database and log root. Create signed Owner, Manager and Caller fixtures and at least two applications. Bind members through the existing operation and record the initial audit entries. Use the production routes and at least one direct unauthorized shared call to detect a missing shared Owner check. A denied mutation uses an unread input callback when possible and leaves SQL rows and audit unchanged.
- Management. Create two integrations, including a repeated display label if useful, and verify distinct opaque integration IDs. List with explicit `keys: []`. Issue one or two keys and verify issuance-only secret, visible key ID, RFC 3339 dates and explicit null last-use. Confirm the listing has no secret fields or values. Inspect the corresponding synthetic fixture row for exactly its 32-byte digest, matching SHA-256 of the complete issued bearer, and no plaintext. Check no credential data or digest appears in raw audit JSON. Verify 404 references are constrained by namespace, integration ID and key ID. Repeated revoke changes no other key and produces no extra event.
- Concurrency. Leave one active slot. Hold the namespace row lock in a separate transaction, start two independent signed Owner requests, and observe both waiting for the fixture lock. Release it and require one 201 and one 409 with no issued key in the losing response. Count exactly two persisted active rows and two effective issue history entries including the initial key. After revoking one, issue a replacement without changing the integration ID.
- Audit. Decode raw namespace entries and compare the relevant action, actor and IDs with responses. Check the name on creation only, nonzero UTC timestamps and zero entries for denied, conflicting or repeated actions. Check another app's records remain isolated. Existing operations-log tests cover append failure behavior, so direct duplicate coverage is unnecessary unless the new path changes it.

### 3. `TestPostgresIntegrationInvokeIntegration`

- Type. Production HTTP integration with signed issuer, disposable Postgres and lightweight authenticated engine.
- Location `platform/internal/cloudbackend/integration_keys_integration_test.go`, reusing fixture patterns in `invocation_integration_test.go`.
- Valid invocation. Provision a serving application A and another application B. Under the Owner, create integration A1, issue two keys, and use each via the public Bearer header. Capture trusted namespace, exact supplied subject, exact roles in original order including a nonblank unknown role, and derived issuer identical across both keys. Use deliberate fake issuer and namespace fields in incoming JSON and ensure they have no effect. Exercise `roles: []` and verify the engine receives an explicit array. Invoke under a different integration for a different engine issuer. Exercise an engine failure with a verbatim message and count one dispatch.
- Assertions. Table-test missing or non-object caller, omitted or blank subject, nonstring subject, omitted/null/nonarray roles, and nonstring, null or blank role elements. Expect 400 and zero dispatch. Exercise ordinary HTTP size and rejected content rules through existing checks. Use the same request body with a signed fixture user who has a known skill grant. Verify normalized verified subject, `loomspan-cloud` issuer and exactly the signed user's roles even for an integration-shaped request or a syntactically valid malformed caller value.
- Scope and lifecycle. Present the valid A key to B and to a missing application and compare complete 404 bodies to a signed caller's missing-application response. Check no dispatch and identical saved timestamps. Submit a well-formed unknown key and revoke an issued key, then confirm both give 401 Bearer challenge without key-use updates. Check key rejection on Publish, membership and integration routes, and on installed Full Cloud HTTP MCP using its user-only credential boundary. Where the documentation handler is absent, keep its user-only guard fixture or boundary evidence in this ticket and exercise the real documentation endpoint in PR 2.3.7 or 2.3.11. Assert affected management rows and audit are unchanged. Verify deleting, disabled and confirmed-publication rejections keep the ordinary response shapes, no engine dispatch and no new per-request history entries. A verified target-app key is counted at credential acceptance, including subsequent request rejection, under the [API key timing contract](../future/go-backend-roadmap.md#application-api-keys).
- Last use. Start with null times. Invoke with key one while key two stays null, then with key two for a skill failure, observing only key two advance. Compare exact stored values across negative attempts. For an overlapping call hold the first engine reply until the second invocation reaches the engine and its timestamp is visible. Release the calls in reverse order and require the latest value survives completion. Separately seed a known newer timestamp in isolated SQL and prove an earlier accepted-time update cannot replace it. Use timestamp intervals or known sentinels and compare PostgreSQL microsecond precision rather than waiting for wall-clock ticks.
- Revocation. Pause an invocation after admission, revoke its key while its engine call is held, and release the request. Require the admitted response and a new same-key 401 with no dispatch. The second key continues under the same issuer and updates only its own metadata. Revoke it, verify the integration lists zero keys, then issue another and observe the same integration issuer. Verify the final event fields and that the revoked key remains unusable.

### 4. Migration and accumulated regressions

- Type. Existing migration and repository-wide Go checks.
- Location `platform/internal/cloudbackend/database_integration_test.go` and dependent Go suites.
- Proves. Fresh and fixture-upgrade migrations include the new version, with constraints for namespace scope and cap. Run the default signed-user invocation regressions, application discovery and access, status/readiness, engine routing, audit and existing MCP credential tests. Passing a default suite with skipped new SQL cases does not meet this ticket's exit criteria.

## Safe Verification Commands

Run Go commands from `platform/`. Export the four fixture variables described above in the test process. Resolve the password file locally without printing its contents. If normal sandbox execution cannot reach a Docker loopback, use the already authorized isolated host execution for these test commands. Map any named tests to their final names after implementation.

- Red before production registration `go test ./internal/cloudbackend -run '^TestIntegrationKeyREST/management_route_requires_user$' -count=1 -v`.
- Focused SQL and HTTP `go test ./internal/cloudbackend -run 'TestIntegrationKeyREST|TestPostgres(ApplicationIntegrations|IntegrationInvoke|Migration)Integration' -count=1 -v`.
- Related Go regression `go test ./internal/cloudauth ./internal/cloudbackend ./internal/applicationclient -count=1`.
- Full safe suite `go test ./...` with the same disposable database configuration.
- Whitespace and isolation use `git diff --check` and `git status --short` from the repo root.

## Optional Developer Checks

None. The fixture tests cover the ticket's accepted support paths. Packaged-engine, live provider and real companion setup are owned by their existing workflow.

## Exit Criteria

- [x] The red management route case fails with the expected pre-implementation 404 and passes with the 401 challenge afterward.
- [x] The four methods, signed Owner checks, readiness contracts, isolated SQL and audit responses match the Phase 3 wire contract.
- [x] No subject assertion or role changes the signed identity. Machine Invoke sends exact accepted subject and role names under the stable integration issuer and preserves the engine result.
- [x] Wrong-scope and invalid/revoked credentials produce the expected distinct outcomes, with no engine dispatch or last-use change. Both keys retain independent monotonic timestamps, including skill failure and overlapping use.
- [x] Concurrent issuances fill the last slot once. Rotation and all-keys-revoked behavior preserve integration identity and respect revocation on new requests.
- [x] Focused Postgres tests execute rather than skip, the full safe Go suite passes, and no routine verification uses a hosted service or shared database.

## Observed Verification

- The missing management route returned 404 in the red case. After registration it challenges unsigned requests with 401 before an application lookup.
- Disposable PostgreSQL exercised baseline migration, Owner-only management, concurrent issuance into one remaining slot, exclusion from other application and management paths, and per-key last use. The signed issuer and authenticated lightweight engine captured asserted identity, an empty role array, ordinary signed Caller grants, overlap and revocation. The revocation test commits removal during an admitted request's deferred body read and then verifies that request still dispatches under its captured identity.
- From the worktree root, `go -C platform test -p=2 ./internal/cloudbackend -run 'TestIntegrationKeyREST|TestPostgres(ApplicationIntegrations|IntegrationInvoke|Migration)Integration|TestInvoke' -count=1 -v` passed the focused checks. `go -C platform test -p=2 ./... -count=1` passed with the same disposable database after the final REST message and timestamp assertions.
- This isolated implementation uses the committed PR 2.3.2 baseline. The credential check exercises the signed-user verifier with the MCP audience. The Full Cloud MCP and docs endpoint checks are assigned to PR 2.3.5, PR 2.3.7 and phase closeout by the ticket.
