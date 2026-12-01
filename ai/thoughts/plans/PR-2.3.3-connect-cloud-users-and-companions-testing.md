# Full Cloud sign-in and companion connection testing plan

## Change Summary

Full Cloud adds issuer-backed six-digit browser sign-in, a same-tab named companion consent flow and one HTTP MCP tool. Browser and REST credentials keep audience `authenticated`. The companion access and refresh-token grants produce access tokens whose audience is the canonical public MCP endpoint. All discovery paths query the current shared application service. The standalone profile keeps its existing local credentials and routes.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Cloud credential admission | Browser token reaches MCP, companion token reaches REST, or invalid identity reaches a store | Signed audience, issuer, expiry, malformed-header and identity matrix with store counters |
| Issuer retry and readiness | Expired keys or failed required fetch are treated as invalid credentials or as a readiness failure | Controlled clock and JWKS fixture fail/recover paths against HTTP and unchanged readiness |
| Consent | Untrusted name, premature approval, callback substitution, simultaneous requests or error-driven duplicate approval | Real components against deterministic RPC and GoTrue endpoint fixtures, with issuer-bound route and duplicate-submit assertions |
| Issuer setup | OAuth refresh restores `authenticated`, ordinary session acquires MCP audience, or the RPC exposes another protected field | Issuer SQL ACL/predicate checks, real client exchanges in named disposable self-hosted setup and separate hosted verification |
| Application permissions | Discovery uses cached memberships or an interface-specific access rule | Production REST and HTTP MCP over one signed Postgres-backed store, with membership changes between calls |
| Profile separation | Cloud invokes local pairing or standalone serves Cloud identity/API, or an empty asset tree fails deployment | Production composition coverage, standalone scripts and independent verified builds |

## Existing Coverage and Environment Constraints

- `platform/internal/cloudauth/verifier_test.go` and `jwks_test.go` exercise signed verification, unknown key, cache expiry, simultaneous key refresh and retry. `applications_rest_test.go` covers the signed REST request and lookup boundary. Keep these tests as independent existing coverage.
- `platform/internal/testissuer/issuer.go` supports local certificates, claiming, signing and JWKS. Extend it only with reusable pieces required by the new signed fixtures. For live HTTP MCP setup, the SDK client pattern is in `platform/internal/mcpadapter/server_test.go`.
- `application_memberships_integration_test.go` and `database_integration_test.go` establish the disposable loopback repository convention. PostgreSQL runs only with the explicit `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and synthetic password file `LOOMSPAN_TEST_PGPASSWORD_FILE`. The role must create isolated databases. PR 2.3.1 prerequisite may still be under review during planning and must be committed before implementation.
- `platform/web/src/security/BrowserSessionProvider.test.tsx`, `web/e2e/pairing.spec.ts`, `web/src/app/routes.test.tsx` and `platform/internal/buildtool/pipeline_test.go` provide profile and build validation. Browser tests must use local doubles or lightweight issuer fixtures. The local toolchain uses the Framework lock, repository-pinned Go, Node and npm, and the existing browser runners.
- Supabase Auth v2.199.0 is the target of the disposable self-hosted test. Its HTTP container may sit behind a trusted loopback TLS fixture gateway, but its emitted issuer and the Cloud verifier must both use the same exact HTTPS gateway URL, including `/auth/v1` for the standard topology. The fixture's Postgres is isolated from the Cloud Postgres test database. Route the original Auth and PostgREST endpoints. Keep fixture credentials, TLS CA and session tokens out of transcripts and the repository. The developer moved the hosted criterion to the external acceptance suite. A live AI companion or real email delivery is outside this repository's acceptance harness.

## Failing Test First

- Name `TestCloudMCPMetadata`.
- Type Go HTTP entry point.
- Location `platform/internal/cloudbackend/mcp_test.go`.
- Start the Full Cloud handler with fixture origin and ready runtime. Request `/mcp` without a token and assert 401 with the canonical path-aware `resource_metadata` pointer. Follow the URL path and assert the exact MCP resource and installed issuer. Check that the body never uses incoming `Host` or forwarding headers as the advertised authority.
- Expected pre-fix failure is 404 for `/mcp` or the missing metadata route. Keep the existing REST-only test suite passing through the red stage.

## Tests to Add or Update

### 1. `TestCloudMCPMetadata` and `TestCloudMCPAuthentication`

- Type Go HTTP integration with signed local issuer and genuine SDK client.
- Location `platform/internal/cloudbackend/mcp_test.go`.
- Use a configured origin distinct from the loopback connection address. Verify both protected-resource discovery paths and challenge, escaped input resistance, unauthenticated metadata without asking JWKS or storage, `Cache-Control`, public `Origin` handling, and correct SDK initialize, tools list and `list_applications` round trip. Confirm `list_applications` expects no scoped arguments and the Full Cloud tool set has no standalone tool. Confirm method handling stays owned by the SDK where applicable.
- Mint exact string and array MCP audiences independently of browser fixtures. Reject regular `authenticated`, absent audience, other MCP URL, foreign issuer, signature mismatch, expired token, malformed/multiple Authorization, wrong `is_anonymous` type/value and blank/missing email. Include a valid token with conflicting `user_metadata.email`, which must not change the verified email. Use a store double to prove rejected requests reach neither SDK tool nor access lookup. Use transport response counters to show one verification per request. Integration key acceptance is covered by later tickets when that key exists.
- Force required JWKS fetch failures with empty and expired cache and unknown key. Assert retryable 503, no tool/store activity, and `/readyz` stays successful for a ready runtime. Recover the issuer and retry the same request. A successful set missing the `kid` remains 401. Take the clock control from the existing verifier tests rather than waiting ten minutes.

### 2. `TestCloudBrowserSession`, `TestCloudBrowserProfile` and existing profile cases

- Type Go HTTP and build composition tests.
- Location `platform/internal/cloudbackend/browser_test.go`, `platform/internal/webhost/routes_test.go`, `platform/internal/buildtool/pipeline_test.go` and `platform/deploy/k3s/installer_test.go`.
- Verify browser session HTTP accepts ordinary signed string or matching array, returns the normalized email, and rejects a valid MCP-only audience, absent audience and otherwise invalid claims before reaching any operation. Verify browser and REST share the exact audience while Cloud readiness ignores issuer reachability. Assert no new browser session token or cookie is issued by Cloud.
- From the Cloud handler, assert that the shell and `/oauth/consent` deep link use the verified assets, Cloud bootstrap returns the configured public projection only, CSP `connect-src` includes exactly the parsed issuer origin in addition to self, and API/metadata misses do not become shell responses. Assert that protected routes are no-store, long-lived hashed asset policy is unchanged, and a configured secret key is rejected without appearing in output. Check startup and unknown readiness behavior. From Console-only, assert the same profile path returns only the standalone profile and all existing Host/Origin and pairing protections still apply. Add command/pipeline tests proving `build-cloud` performs required asset phases and does not mutate package/build behavior for Console-only.

### 3. `CloudSignInPage.test.tsx`, `CompanionConsentPage.test.tsx` and session provider tests

- Type frontend component and network-boundary tests using Vitest and Testing Library.
- Location `platform/web/src/cloud/CloudSignInPage.test.tsx`, `CompanionConsentPage.test.tsx`, `CloudSessionProvider.test.tsx` and existing `platform/web/src/app/routes.test.tsx` as appropriate.
- Exercise standard direct OTP against mocked issuer requests using an ordinary browser token, preserving leading zero in a six-digit code and verifying the identity through Cloud before entering the signed-in shell. Check retryable outage separately from invalid or exhausted sign-in, restored/renewed sessions, reauthentication when the issuer refuses refresh, and no parsing of companion callback state or storage as a browser identity. Use stable injected navigation in tests to assert where the real browser path would navigate.
- Use a synthetic lowercase handle such as `abcdefghijklmnopqrstuvwxyz234567` and return the authorizing client name only through the configured issuer RPC. Assert that uppercase, mixed-case and noncanonical handles are rejected before lookup and never case-normalized. Assert it is visible before requesting OTP, invalid query or no match cannot prompt consent, and a conflicting query name and callback URL are ignored. After submitting **Sign in and connect**, verify the code, locally verify the resulting browser session, retrieve native details and approve one time in the same tab. For preexisting ordinary session, render normalized email and **Connect [name]**, make no native details or consent request before the click, and approve without an OTP request. Include already approved client with issuer details returning the callback on click, stale/renamed client, mismatching handle, expiry, async unmount/navigation, duplicate click, invalid issuer callback schemes and temporary failures. When code was accepted but consent failed transiently, recover using the valid browser session without silently approving. Never assert on a token in UI or diagnostics.
- Assert Cloud-shell profile selection avoids `BrowserSessionProvider` and local pairing. Standalone retains existing pairing on its own profile. Verify a failed bootstrap retries that bootstrap and does not switch credential systems.

### 4. `TestCloudCompanionOAuthFlow` and `TestPostgresCloudCompanionDiscoveryIntegration`

- Type lightweight OAuth and production HTTP integration.
- Location `platform/internal/cloudbackend/companion_oauth_test.go` and `companion_discovery_integration_test.go`.
- Exercise issuer metadata discovery from the exact advertised issuer, dynamic registration with no preprovisioned client, S256 authorization request with distinct callback state, Cloud consent deep link, authorized callback URL with code and matching state, token exchange and refresh for the same client, and an SDK tool call following the callback with its new token. Build only the test issuer protocol surface needed for this flow and use signed tokens, including wrong-audience rejection. The component flow verifies how actual browser code triggers those consent actions. Assert a refreshed companion token still accesses MCP and cannot access REST, and that expired refresh can only recover with a new issuer authorization. Do not expose a test issuer route in a shipping profile.
- Use the real repository Postgres fixture for one user who owns an app and is Caller on another, plus a third inaccessible app. Compare REST and MCP discovery results with both identity fields correct, actual roles, installation documentation URLs and excluded third app. After removal or grant change, execute a fresh discovery with the same companion JWT and assert the current membership. Use a caller with no apps to verify an empty array.

### 5. Issuer SQL and configured provider compatibility

- Type disposable self-hosted provider test and separately configured hosted provider check with a lightweight OAuth client. The test may live in `platform/internal/cloudbackend/companion_issuer_integration_test.go` and should explicitly opt in to a configured test issuer rather than treating the default signed fixture as provider behavior.
- Locations `platform/deploy/k3s/supabase-cloud-auth.sql` and its documented instructions in `platform/deploy/k3s/README.md`. Run the exact installed SQL on the disposable issuer Postgres. Verify the hook succeeds for `supabase_auth_admin` and is not callable by API roles. Verify the RPC returns one exact name to `anon` for a live, active-client pending handle, distinguishes an unnamed valid handle from no match, and returns no rows for malformed/unknown, uppercase variants of valid lowercase handles, past expiry, approved/denied/expired status, or soft-deleted client rows. Ensure lookup never mutates the authorization, exposes no extra field, and gives `anon` no raw Auth-table access. Exercise the RPC through the configured Data API to check the actual JSON shape and permissions. Test name rendering with markup-like text as plain visible content.
- Configure GoTrue v2.199.0 with asymmetric signing, public DCR, native consent, the same audience hook and a local HTTPS issuer gateway. Use a split fixture so no real email is sent. An explicitly approved confirmed synthetic test user can obtain an ordinary issuer session in the disposable provider. GET authorization metadata, DCR with authorization-code and refresh support, send S256 PKCE and the canonical resource, assert the issuer's authorization redirect contains a handle matching `^[a-z2-7]{32}$`, read the metadata label before passing the user bearer, run details and consent from the Cloud origin, capture callback code and exchange it with the original verifier. Refresh with the same OAuth client and obtain a new access token. A second registration and correct client exchange prove no hardcoded client allowlist. Give ordinary refresh its own browser token and verify it retains `authenticated`.
- Run all issued tokens through Cloud HTTP, including the real SDK `list_applications` path on original and renewed companion sessions, 401 for companion tokens at REST, successful ordinary session at REST, and 401 for ordinary session at MCP. Record provider identity/version, config shape and outcome only. Use the same proof recipe against hosted Supabase if the authorized environment becomes available. Keep that result separate from local/self-hosted evidence. No hosted account or fixture is supplied to planning.

## Safe Verification Commands

- Focused Go, from `platform/`: `go test ./internal/cloudbackend -run 'TestCloud(MCP|Browser|CompanionOAuthFlow)' -count=1`.
- Related Go, from `platform/`: `go test ./internal/cloudauth ./internal/cloudconfig ./internal/webhost ./internal/mcpadapter ./internal/buildtool ./deploy/k3s -count=1`.
- Disposable SQL integration, from `platform/` with the explicit loopback test variables: `go test ./internal/cloudbackend -run '^TestPostgresCloudCompanionDiscoveryIntegration$' -count=1 -v`. Run the same package broadly once with the disposable Postgres environment to detect interaction with previous admission and publication tests.
- Browser, from `platform/`: `npm --prefix web run typecheck` and `npm --prefix web test -- src/cloud src/app/routes.test.tsx src/security/BrowserSessionProvider.test.tsx`. After building standalone and using the existing local Chromium harness, run `npm --prefix web run test:e2e -- e2e/pairing.spec.ts e2e/mcp-settings.spec.ts`.
- From `platform/` using the already materialized Framework inputs and repository toolchain: `go run ./internal/buildtool build-cloud` and `go run ./internal/buildtool build`. Verify both pipelines also from a clean generated-assets state under the usual buildtool policy. Do not remove unrelated local build or Framework inputs.
- Configured protocol verification uses the test command `go test ./internal/cloudbackend -run '^TestConfiguredCloudIssuerOAuth$' -count=1 -v` after provisioning the opt-in runtime settings and following the documented provider-specific setup. Make it skip clearly with missing explicit test issuer, publishable credentials or synthetic ordinary session input. The external acceptance suite owns the hosted run. Default `go test` must not run any issuer provider check against remote services.

## Optional Developer Checks

- External `loomspan-cloud-test-suite` runs the real Supabase email flow and intended live AI companion after Phase 4. The developer also assigned the distinct hosted protocol check to this suite.

## Executed provider evidence

- The metadata red test was run with `go test ./internal/cloudbackend -run '^TestCloudMCPMetadata$' -count=1`. It failed at the missing MCP route with HTTP 404 before implementation.
- `go test ./internal/cloudbackend -run '^TestConfiguredCloudIssuerOAuth$' -count=1 -v` passed with actual GoTrue v2.199.0 and PostgREST 14.18 at the temporary HTTPS gateway. The test discovers issuer metadata, registers two clients, presents S256 and the canonical resource, checks the limited pending-name RPC, approves via the native API with an ordinary browser credential, validates callback state, and exchanges and refreshes each client access token. Each companion grant connects through the official HTTP MCP client and fails at REST. Both ordinary user tokens pass REST and fail MCP.
- A disposable issuer Postgres transaction verified role grants and the exact-name, unnamed, malformed, expired, denied and soft-deleted cases and rolled back. The configured OAuth test verified the anonymous API response shape and that an approved handle no longer exposes a row.
- `go test ./internal/cloudbackend -run 'Test(ConfiguredCloudIssuerOAuth|PostgresCloudCompanionDiscoveryIntegration)' -count=1 -v` ran against isolated PostgreSQL. REST and MCP reported the same Owner and Caller apps. The next MCP call with the same signed token saw the membership removal.
- `src/cloud/auth.test.tsx` covers both browser consent states and the ordinary session recovery paths. The packaged SDK still owns issuer renewal and storage. The configured Go issuer test supplies protocol evidence independently of the browser doubles.
- Hosted issuer exchange and refresh remain unverified. Disposable GoTrue and PostgreSQL evidence applies to the self-hosted setup.
- Both `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` passed with the pinned toolchains. The final Cloud pass ran 628 browser tests. Both linked binaries reported the pinned Framework version. All three standalone browser tests passed with `npm --prefix web run test:e2e -- --workers=1 e2e/pairing.spec.ts e2e/mcp-settings.spec.ts`. The serialized build retry also passed the unchanged TraceExplorer assertion that had failed in an earlier run.

## Exit Criteria

- [x] The metadata test fails before implementation because Full Cloud has no discovery endpoint.
- [x] Signed HTTP tests prove intended audiences and retry statuses, and rejected requests never reach the application store or tool.
- [x] Signed-out and signed-in component flows show the registered name, approve only on the required submission, return the issuer's callback and preserve expected renewal, outage and reauthentication behavior.
- [x] The disposable Postgres and local SDK client prove fresh membership access on the production routes.
- [x] Provider SQL and the DCR, exchange, and refresh sequence passed against the named self-hosted issuer. The external acceptance suite owns hosted verification.
- [x] Both verified profile builds and relevant Go and browser suites pass, with stand-alone credentials and browser policy covered by regression tests.
- [x] Routine tests use no live endpoint. Report optional external-suite observations separately from local and configured protocol evidence.
