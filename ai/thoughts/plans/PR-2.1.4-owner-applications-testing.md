# PR 2.1.4 Owner Applications Testing Plan

## Change Summary

Exercise authenticated application Create through the Full Cloud listener and the same shared current-access operation that Stage, Publish and Invoke will call. Prove issuer recovery and cache boundaries with signed user tokens, and prove durable creation with native Postgres. Verify Pod-specific issuer reachability in an authorized isolated deployment.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Authentication | Untrusted signatures or malformed claims authorize an operation | Real signed bearer tokens and zero calls to the application boundary for each rejection |
| Signing-key lifetime | Cache refreshes early, uses stale keys at the deadline, misses rotation or advances the deadline on failure | Clock-controlled HTTPS tests, exact outbound counts, full replacement and recovery tests |
| Persistence | Parallel creates allocate competing owners or overwrite state | Isolated native Postgres, concurrent REST requests and direct row inspection |
| Current access | Application existence, its deleting state or stale permission is exposed | Real signed owner and nonowner, byte-equal 404 responses, explicit lookup outage and fresh successive lookups |
| Deployment trust | Fixture works with an in-process client but fails in a real backend's trust store or Pod network | Real process and image with fixture trust, then a separate backend-Pod proof |

## Existing Coverage and Environment Constraints

`cmd/loomspan-cloud/main_test.go` already tests loopback startup and the readiness transition on the same listener. `internal/cloudbackend/startup_test.go` verifies retained startup settings on reload. `internal/cloudbackend/database_integration_test.go` exercises Goose, native pgx, restart and real TLS with an explicit disposable loopback database. `internal/cloudidentity/namespace_test.go` covers the lexical Cloud naming helper. `internal/applicationclient/cloud_tls_test.go` demonstrates CA and hostname verification for the separate engine client. The Full Cloud router has no Create handler on the baseline.

Use locally generated TLS and signing keys, a test clock, and bounded waits. The standard Go suite has no database, K3s or Supabase prerequisite. The explicit Postgres integration needs a disposable PostgreSQL service on a loopback port, a fixture database with the `loomspan_test_` prefix, a fixture role with CREATE DATABASE, and its absolute password-file path. Use the module's normal Go toolchain, the pinned Framework input for the buildtool checks and MSYS2 gcc for race testing on Windows, as documented in `loomspan-console/AGENTS.md`. Native Windows fixtures that need DACL support can require the normal host environment. Public dependency downloads may require build environment access.

The scope and data rules come from the repository and module instructions. The design lens lists no active application-specific guardrails. Fixture credentials are generated for the test scope and excluded from evidence.

## Failing Test First

- Name: `TestCreateApplicationRouteRequiresBearer`
- Type: Full Cloud HTTP entry-point test
- Location: `loomspan-console/cmd/loomspan-cloud/main_test.go`
- Arrange/Act/Assert: Reuse the existing `run` readiness harness with syntactically valid HTTPS issuer settings, controlled successful connect/migrate steps and no token or reachable issuer. Wait for `/readyz` to return 200. POST a valid JSON slug to the public Create route, require 401 and a JSON `message` with no issuer request.
- Expected pre-fix failure: The ready process returns the mux's 404 because the Create POST is unregistered.

## Tests to Add or Update

### 1. `TestVerifierKeyCacheWindow` and `TestVerifierUnknownKeyRefresh`

- Type: Verifier component integration
- Location: `loomspan-console/internal/cloudauth/verifier_test.go`
- Proves: First successful fetch at time A establishes a ten-minute window. With a matching signing key and issuer offline, A+9:59 succeeds with no fetch, A+10:00 attempts one fetch and returns unavailable, and recovery on the next request starts a new window. Measure A from fetch completion by advancing the clock while a response is held. An unknown `kid` under a fresh set attempts one fetch per verification, returning unavailable on failure, invalid credentials on a successful response without its key and a verified caller when it is published.
- Inputs/fixture: Sign short-lived tokens extending through the simulated scenario or mint a fresh token using the test clock at each boundary. The same still-valid token is used across the offline-to-online retry. Use two `kid` values and controllable HTTPS responses.
- Edge cases: Failed refresh leaves the last successful time intact. A successful refresh with a replaced or empty key set replaces the entire cache. The removed key must no longer authorize without a new fetch. Exercise a held refresh and cancellation, simultaneous access under the race detector, fresh known-key access during an unknown-key refresh, and simultaneous rotated-token verification with no stale-set overwrite.

### 2. `TestIssuerJWKSHTTPS` and `TestIssuerFixtureHTTPS`

- Type: HTTPS fetch and runnable fixture integration
- Location: `loomspan-console/internal/cloudauth/jwks_test.go`, `loomspan-console/internal/testissuer/issuer_test.go`
- Proves: The issuer path is appended correctly, normal TLS requires a matching SAN and CA, network/dial and non-success HTTP or malformed JWKS result in unavailable, redirects are rejected, and token headers cannot select the key server. A valid empty set leads to invalid credentials for a missing key. Exercise oversized responses and malformed or ambiguous key entries without accepting them as verification keys.
- Inputs/fixture: Fresh local CA and a certificate with a designated DNS/IP SAN as appropriate, bounded HTTP client, real HTTPS JWKS from the same reusable fixture implementation used by the CLI. Confirm owner and nonowner have distinct normalized email claims, the correct issuer, required claims and bounded expiry. Verify the fixture publishes public keys only and supports changing reachable keys. Test no extra network calls when the HTTPS key is served normally.
- Edge cases: Wrong hostname with trusted CA, matching hostname with wrong CA, bounded hanging response, and same authority with a different issuer path. Include valid signature/store verification samples for Auth's allowed EC, RSA and Ed25519 algorithms and failure for a signature that disagrees with the key algorithm or curve. Use local issuer trust for these tests.

### 3. `TestCreateApplicationAuthentication` and `TestCreateApplicationIssuerRecovery`

- Type: Full Cloud HTTP integration
- Location: `loomspan-console/internal/cloudbackend/applications_rest_test.go`
- Proves: The process becomes ready with an issuer offline and cold key cache. Create returns 503 before application lookup, writes or dispatch. Once HTTPS is available, the same process and same still-valid token reach creation and return 201. A fresh-cache unknown key yields both 503 and 401 under the conditions in the ticket, each before application access.
- Inputs/fixture: Route through the real verifier with signed tokens and a spy at the store boundary. Separate lookup, write and engine dispatch counters and assert no calls for every rejected request. Where the Create composition has no engine dependency, also confirm a configured observer does not receive any Create-triggered dispatch. Count HTTP fetches independently from database calls. Cover JSON content type, 201/200/409 response field names, malformed JSON, invalid slug and exact method and path dispatch. Confirm a body-supplied identity has no effect on owner selection even when the caller is valid.
- Edge cases: Accept email with metadata omitted, exactly `authenticated` as a string, and a string array containing it. Reject email missing, null, nonstring, empty or whitespace; reject `is_anonymous` true, missing, null, or the string `"false"`. Include both absent top-level email and anonymous tokens with `user_metadata.email_verified: true`. Reject absent/malformed audience, case-only or substring match and MCP-only audience, expired at and before the clock, missing expiry, other issuer, wrong key signature, unsupported/symmetric/unsigned algorithms, missing or nonstring `kid`, malformed and missing bearer credentials. Include a correctly signed token with metadata supplied for another email and assert the normalized top-level email is the sole identity. Present the same invalid bearer cases to the shared permission path for representative wrong signature and expiry.

### 4. `TestApplicationPermission`

- Type: Shared operation and REST status mapping
- Location: `loomspan-console/internal/cloudbackend/applications_rest_test.go`
- Proves: Verified owner meets Manager and Caller, and the successful authorized result carries lifecycle. For a verified second caller compare the entire decoded response and body bytes for a missing and other-owned namespace. Both are 404 with the same error message, including when the stored application is Deleting. A failed lookup returns 503, distinct from an authorized or 404 result, and no downstream mutation or dispatch runs. Permission is queried anew between calls.
- Inputs/fixture: Use the same signed-token verifier and shared operation as production. Exercise response mapping through an in-test wrapper only. A store spy or failing lookup seam proves sequencing; test the actual SQL path in the following integration.

### 5. `TestPostgresOwnerApplicationsIntegration` and `TestPostgresMigrationIntegration`

- Type: Native PostgreSQL + Full Cloud service integration
- Location: `loomspan-console/internal/cloudbackend/applications_integration_test.go`, `database_integration_test.go`
- Proves: Goose applies the new migration on a fresh database and to a preexisting baseline history. Restart reuses the version and persisted rows. Race concurrent Create HTTP requests for one normalized owner and slug using independent connections and a release barrier; expect exactly one 201, all other requests 200, one owner and one application, with exact namespace returned in both fields. Include two simultaneous different-slug requests from a brand-new owner, a distinct owner using the same slug and a repeat after process restart. Seed changed timestamps/settings/publication state and assert exact survival on repeat. Seed Deleting and assert 409 with existing application ID, literal state and message. In test SQL, remove the application, verify the owner row still exists and recreate at the original namespace with creation defaults.
- Inputs/fixture: Real Goose, PostgreSQL and signed bearer path with local issuer. Inspect row counts, IDs and foreign keys directly inside independently created disposable databases. Seed a multi-digit owner ID or move only an isolated database's identity sequence to cover prefix-dependent 61/62 boundaries and rollback of failed inserts. Include a digit-leading valid slug, disallowed portable names, spacing and case, and normalized whitespace/case variants of the same owner's email.
- Edge cases: Two different owners cannot see each other's namespace or choose ownership from Create input. Test current SQL access at both permission levels. Interrupt the dedicated connection or make the application read fail through a scoped database seam and assert the shared lookup's unavailable outcome. Observe persisted defaults as requests enabled, absent publication, views off and ONERROR. Assert no new table effects before successful token verification and no engine dispatch on any Create.

## Safe Verification Commands

Run from `loomspan-console/`.

- Red test: `go test ./cmd/loomspan-cloud -run '^TestCreateApplicationRouteRequiresBearer$' -count=1 -v`.
- Focused: `go test ./internal/cloudauth ./internal/cloudidentity ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud -count=1`.
- Related deployment suite: `go test ./deploy/k3s/... -count=1`.
- Real fixture gate: Set `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` to the explicitly provisioned disposable loopback fixture. Run `go test ./internal/cloudbackend -run '^TestPostgres(Migration|OwnerApplications)Integration$' -count=1 -v` and require both named tests to execute. Unset fixture variables for subsequent ordinary runs.
- Full safe suite: `go test ./...` and `go run ./internal/buildtool verify`.
- Race: On Windows, run `$env:PATH = "C:\msys64\mingw64\bin;" + $env:PATH` and `$env:CGO_ENABLED = "1"` in the test shell, then `go test -race ./internal/cloudauth ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud -count=1`.
- Build and fixture: `go run ./internal/buildtool build-cloud`, `go build -o ./build/loomspan-testissuer.exe ./deploy/k3s/testissuer` on Windows and `go build -o ./build/loomspan-testissuer ./deploy/k3s/testissuer` on Linux. Produce a Linux binary using pinned build inputs before testing the Linux container.
- Authenticated production artifact: In an explicitly local Docker daemon, `docker build --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr214-local:verify .`. Use a disposable Docker network with a DNS alias matching the temporary issuer leaf and real disposable PostgreSQL. Mount the Cloud YAML, PostgreSQL password file, and fixture trust chain read-only into the backend. Use `SSL_CERT_FILE` on the Linux backend process only. Bind the backend port only to loopback. Check `/readyz` 200 with the issuer stopped, POST the signed request for 503, start the same HTTPS host, then POST the original token/slug for 201 and 200, verifying no backend replacement. Verify missing fixture trust or a wrong issuer hostname yields 503 in a separately configured local process. Record actual commands and observations; use named fixture cleanup scoped to this run. Use no ambient deployment context.
- Diff validation: `git diff --check`.

## Required Verification in an Authorized Isolated Deployment

Use a designated non-production environment or an explicitly authorized disposable local K3s environment. The goal here is a real backend Pod with the production binary, ready against dedicated PostgreSQL, resolving a fixture Service and fetching the JWKS over normally verified HTTPS. For a disposable fixture deployment, use explicit mounted input settings and dedicated Postgres. For the existing installer path, its volume and mounted Secret prerequisites apply, including the management-client Secret. The inherited storage and engine verification still use their original ledgers.

1. Build the production backend and fixture from the checkout. Provide an HTTPS issuer Service hostname with a matching SAN and an isolated CA. Configure the backend startup issuer with that hostname and issuer path. Mount the CA chain in this backend only and select it through the Linux trust path. Keep the JWT signing private key and TLS leaf private key in the fixture. Use a test-only Pod/Service deployment, DNS, egress and startup settings from the fixture README.
2. In the designated context and namespace, capture backend Pod UID, container ID and restart count with selected `kubectl --context $cloudTestContext -n $cloudTestNamespace get pod $goPod` fields. Forward the actual backend with `kubectl --context $cloudTestContext -n $cloudTestNamespace port-forward pod/$goPod 18080:8080`. The configured dependency names and explicit context come from this test installation. Use the designated HTTPS endpoint for a REST repeat when ingress is part of the environment. Read `/readyz` via the Pod port-forward.
3. Start with the fixture HTTPS listener unavailable while both the Service DNS name and dedicated database are configured. Verify readiness 200 and ordinary REST Create 503. Restore only the issuer, resubmit the same still-valid bearer and slug, and verify 201 followed by a stable 200. Mint a distinct second caller from the fixture and confirm independent namespace on the same slug. Capture listener status, network request counts or scoped fixture request facts, backend identity before/after and HTTP status plus response fields. Keep credentials out of command transcripts, evidence and process output.
4. Local component tests supply the exact 9:59/10:00 clock boundary, zero-side-effect assertions, claim matrix and current permission behavior through shared Go operations. The Pod run proves reachability through the actual production verifier and isolated trust settings, with same-Pod recovery. The phase-close deployed Create-to-Invoke walkthrough is recorded under PR 2.1.7.

If this check remains pending after local and provisionable fixture work, identify the exact unavailable command and missing prerequisite, and surface designation or explicit disposition as a developer decision before certification. The PR 2.1.2 and PR 2.1.3 deferrals already authorize those checks to stay open; record any actual results in their existing ledgers. [PR 2.1.2 ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) · [PR 2.1.3 ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification)

## Optional Developer Checks

None for PR 2.1.4. The required configured-environment check is above.

## Exit Criteria

- [x] The red test fails with the ready mux's 404 before implementation and passes with JSON 401 afterward.
- [x] The focused, deployment, full Go, buildtool, build and race checks pass. The explicit Postgres run executes its acceptance cases without skips.
- [x] A real served HTTPS fixture authenticates the ordinary production process against Postgres, with observed cold-cache outage and same-process recovery.
- [x] Required Pod HTTPS reachability and same-Pod recovery have actual evidence or a developer-authorized disposition recorded with the outstanding observation and receiving ticket.
- [x] HTTP/status ordering, exact cache expiry, race behavior, durable defaults and state, and equal permission denials all have executable acceptance evidence.
- [x] Verification uses explicit disposable local fixtures or a designated isolated deployment, with no credentials in evidence and inherited checks recorded with their actual observation status.
