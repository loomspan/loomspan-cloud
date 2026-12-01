# Full Cloud sign-in and companion connection implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.3.3-connect-cloud-users-and-companions.md`
- Research `ai/thoughts/research/PR-2.3.3-connect-cloud-users-and-companions.md`
- A user signs into Full Cloud with an email code. A signed-in or signed-out user can connect a named companion, which exchanges its own code and discovers application memberships through authenticated HTTP MCP.

## Current State

- `cloudconfig.decodeStartup` loads an exact HTTPS issuer separately from the Cloud database. `startupLoop.run` initializes `cloudauth.Verifier` without asking the issuer for keys. `verifyRESTCaller` passes `authenticated` and the verifier checks signature, issuer, expiry, audience and identity claims. Its JWKS cache and errors already implement the ticket's ten-minute policy. See `platform/internal/cloudconfig/decode.go`, `platform/internal/cloudbackend/startup.go`, `platform/internal/cloudbackend/applications_rest.go` and `platform/internal/cloudauth/verifier.go`.
- In the PR 2.3.1 prerequisite, installer `install.ps1` supplies `LOOMSPAN_PUBLIC_ORIGIN`, and `ApplicationOperations.ListApplications` returns the same namespace in both identity fields, role and absolute documentation URL. This prerequisite was in the working tree during planning. Recheck symbols against the preceding committed work before editing.
- `mcpadapter.NewServer` implements Console-only HTTP MCP with the pinned MCP Go SDK, loopback restrictions and a local credential. `webhost.Routes`, `web/src/main.tsx` and `app/routes.tsx` select standalone browser pairing and its module list. Full Cloud `Backend.Handler` registers REST only, and `buildtool`'s `build-cloud` branch bypasses browser asset generation.
- GoTrue v2.199.0 redirects to the browser with `authorization_id`, a 32-character lowercase base32 handle. The pinned implementation lowercases its unpadded base32 output, which was confirmed by the disposable issuer's authorization redirect. Its native consent details route requires a user bearer and can approve an already granted authorization as part of the GET. The OAuth token generator includes `client_id` when invoking the custom access-token hook on both the authorization-code grant and the matching session's refresh. [Authorization flow](https://github.com/supabase/auth/blob/v2.199.0/internal/api/oauthserver/authorize.go#L125-L270) · [Refresh and token generation](https://github.com/supabase/auth/blob/v2.199.0/internal/tokens/service.go#L273-L289)

## Desired End State

- The browser uses its own issuer session, verified by Cloud before it displays the signed-in identity or executes any application operation. A signed-out user sees the registered companion label before entering an email and submitting a six-digit code in the same tab. A signed-in user sees the verified email alongside **Connect [name]**. One explicit submit completes either path, following only the issuer's callback URL. Direct browser sign-in works independently.
- MCP uses the issuer's companion access token, scoped by exact canonical audience. A bearer challenge leads the client to the protected-resource metadata and then to the issuer's own discovery. The client registers dynamically and manages PKCE, callback state, code exchange, refresh and reauthentication using Supabase. Cloud provides `list_applications()` through the same operation REST calls.
- Both profile builds embed the same verified browser bundle. The serving composition selects the appropriate modules and provider. Cloud mounts its browser and MCP functions, while Console-only retains pairing and local MCP credential management.

## Scope

### In scope

- Operator configuration for Supabase browser sign-in, custom OAuth audience and pending companion display metadata in hosted and self-hosted Supabase.
- Full Cloud browser auth, consent route, canonical protected-resource metadata, verified HTTP MCP and discovery tool.
- Both serving compositions, static assets, installer verification, local signed issuer, named disposable self-hosted issuer, and the hosted compatibility handoff.

### Out of scope

- Scoped application MCP tools from PR 2.3.5 and the browser picker and application workflow from PR 2.3.10. Later private browser requests use this provider and call the shared services through the authorized API.
- Live AI companion testing and real email acceptance owned by `loomspan-cloud-test-suite` after Phase 4. The developer moved hosted issuer compatibility verification to that suite.

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply the repository's three-interface, pre-release and data fidelity policies. The signed user is the Cloud identity, and the companion display name is used only on its consent screen.

## Impact and Risk Analysis

- A mismatch between installer hostname, `resource` metadata, MCP bearer challenge and verifier audience breaks a correctly issued token. Derive the three Cloud values from one configured canonical public origin. Never derive a trusted authority from the request or forwarding headers. `startup.issuer` remains the exact JWT issuer advertised in metadata.
- A regular browser session presented to MCP would confer access outside its intended resource. Reuse one verifier, supply the MCP audience at HTTP entry, and set only the MCP audience for tokens with the issuer-populated OAuth `client_id`. Changing `role` or falling back to `authenticated` would change authorization.
- Rendering consent from a supplied client name enables mislabeling. Resolve the pending issuer authorization handle through a single-purpose issuer Data API function. Its input is a 160-bit random capability encoded as 32 lowercase base32 characters. Treat the handle as opaque and compare its exact spelling. Its output is only the registered display string, and the function cannot approve, attach a user, return a code or list requests. Keep the function's dependency on provider-managed tables isolated in the issuer installation script and validate it against the named version.
- Issuer readiness and outage handling must remain independent of Go readiness. Initial fetch and key refresh errors use retryable outcomes. An already verified request may finish. Avoid client-side auto-replay of application writes or automatic OAuth approval after a session refresh.
- Cloud browser access must not mount Console-only pairing, targets or local MCP credential management. A failed profile bootstrap remains retryable in its own shell, without inferring a profile from network failure. A local builder must be able to create either profile from clean assets.

## Implementation Approach

Use the installation's exact issuer and its metadata rather than minting or proxying OAuth credentials. The Cloud browser uses the pinned Auth client with its documented session lifecycle. It reads the displayed name for an active pending authorization from the issuer-side function before presenting either connect button. On explicit submit it uses the authenticated issuer details and consent endpoints. A read before explicit consent is unsuitable because native details can return an OAuth callback automatically for an existing grant. The dedicated issuer owns origin and redirect-URI checks, actual grant decisions, code generation, delegation and refresh.

Choose the issuer Data API for the pre-sign-in name read. Hosted and the standard self-hosted Supabase gateway expose `/rest/v1/rpc`. This allows the browser to call one narrow function using the same publishable key it needs for Auth. The native authenticated details endpoint alone cannot satisfy signed-out naming. A separate privileged database connection or service-role key in Cloud would unnecessarily expand the control plane and couple the Cloud application database to the issuer. The function's result does not authorize anything. Keep the provider-specific OAuth schema dependency in that script and include a probe that fails separately from Cloud readiness. [Auth data function guidance](https://supabase.com/kb/troubleshooting/permission-errors-when-granting-custom-roles-access-to-the-auth-schema-9e32e7) · [Supabase function privileges](https://supabase.com/docs/guides/api/securing-your-api)

### Phase 1 — Installation identity, issuer contract and MCP admission

#### Changes

- [x] `platform/internal/cloudconfig/config.go` and `decode.go` — add the installation `startup.supabase-publishable-key` public browser setting, with a startup error that identifies the field without printing the rejected value. Accept only the `sb_publishable_` key form from the standard hosted/self-hosted gateway and update the owned config fixtures. The public key is deliberately delivered to the browser. Do not permit a service or secret key to enter browser bootstrap. Derive the issuer gateway origin from its parsed URL for the standard `/rest/v1/rpc` path and CSP. Leave exact issuer matching and JWT verification unchanged. Document use of the standard HTTPS gateway topology, including when Cloud's Postgres project differs from the issuer's.
- [x] `platform/internal/cloudbackend/startup.go` and new `mcp.go` — retain the normalized installed origin on the runtime, derive `origin + "/mcp"` and `origin + "/.well-known/oauth-protected-resource/mcp"` once from it, and use those values on every request. The installed route is `/mcp` and is independent of the application namespace. Do not extend `normalizePublicOrigin` to accept paths, headers or forwarding rewrites. Keep HTTPS for installed public endpoints and disposable loopback for fixture serving.
- [x] `platform/internal/cloudbackend/backend.go`, `server.go` and `mcp.go` — register `/.well-known/oauth-protected-resource/mcp` and the origin fallback `/.well-known/oauth-protected-resource`, with `resource`, `authorization_servers` containing the exact issuer, and `bearer_methods_supported` containing `header`. Serve them without credentials. Issuer OAuth and OIDC metadata stays at the issuer's standard path-aware discovery endpoints. For `/mcp`, reject a supplied mismatching or ambiguous Origin before handing off to the SDK. Native companion HTTP requests do not need Origin. Verify one bearer in the authorization header via the shared verifier and canonical MCP audience before calling the SDK. Use 401 with a Bearer `resource_metadata` challenge for missing or invalid credentials, and a separate retryable 503 when `ErrIssuerUnavailable` or runtime is unavailable. Do not put verifier internals, bearer or client labels in credential errors. Preserve existing REST status and key semantics.
- [x] `platform/internal/cloudbackend/mcp.go` — create one stateless SDK Streamable HTTP handler and server for the Full Cloud composition. Set an explicit HTTP body cap local to this adapter, initially 1 MiB for the no-payload discovery profile. PR 2.3.5 raises it for encoded packs and PR 2.3.8 establishes the final file-envelope cap. Carry verified `cloudauth.Caller` in a private request context, and register only `list_applications` with the empty input object. Call `runtime.Applications.ListApplications` for every tool call and return the existing structured `applications` fields, including an empty array. Map availability failures to tool errors without returning raw SQL errors. Expose no Console-only tools or credentials and no credential or companion display name in application context.
- [x] `platform/deploy/k3s/supabase-cloud-auth.sql` and `README.md` — supply an issuer-project SQL template. The Auth hook function in a private schema reads trusted `event -> 'claims' ->> 'client_id'`; if nonempty, set only `claims.aud` to the installer-derived canonical `/mcp` URL configured in the template. Keep all original claims, especially `role`, and leave ordinary events unchanged, including refresh. Grant only `supabase_auth_admin` execution and required schema access for the hook. Revoke inherited/default execute from public Data API roles. In the issuer project, also install `public.loomspan_pending_companion_name(requested_authorization_id text)` with a fixed empty `search_path`, qualified identifiers, static SQL, a strict whole-handle format `^[a-z2-7]{32}$`, unique equality, `pending` and `expires_at > statement_timestamp()`, join to non-deleted OAuth client, and `RETURNS TABLE(client_name text)` as its only field. Use a security definer created by the issuer project operator and explicit revocation from `PUBLIC`, `authenticated` and `service_role` with an explicit grant to the unauthenticated Data API `anon` role. The query can read only the matched pending row and active client label. A valid unnamed request has one row with null name and can be identified as **Unnamed companion**. Any absent, finished or expired request yields zero rows. Do not accept or emit client IDs, resource identifiers, users, callback URLs, tokens or any useful enumeration from this function.
- [x] `platform/deploy/k3s/cloud.example.yaml`, `README.md` and `installer_test.go` — document hosted and self-hosted paths for asymmetric signing, Confirm Email, the six-digit `{{ .Token }}` email template, OAuth server and public dynamic registration, `SITE_URL` set to the canonical browser origin, `/oauth/consent` as authorization path, the issuer hook and Data API RPC. Use `LOOMSPAN_PUBLIC_ORIGIN` rendered by the installer and `/mcp` as the only companion resource. Document the issuer's endpoint, `sb_publishable_` key, independently configured Cloud storage and official self-hosted gateway routes. Include named GoTrue version evidence and separate provider check results. Do not run SQL against a hosted project unless the developer has authorized that configured environment.

#### Automated verification

- [x] `go test ./internal/cloudbackend ./internal/cloudauth ./internal/cloudconfig ./deploy/k3s -count=1` from `platform/` proves audience isolation, metadata path/config, issuer retry behavior and unchanged verifier and installer semantics. Run the ticket's Postgres-backed rediscovery case with the explicit disposable fixture.
- [x] Exercise the issuer SQL functions with a disposable issuer Postgres and record the ACLs, predicate outcomes, browser token audience and DCR exchange/refresh results for GoTrue v2.199.0. See the testing plan's configured-run commands and gates.

#### Optional developer checks

- Live companion and real email sign-in in the external suite after Phase 4. The hosted issuer protocol check also belongs to the external suite.

### Phase 2 — Embedded profile-aware browser and one-submit consent

#### Changes

- [x] `platform/internal/webhost/routes.go`, `static.go`, `platform/internal/cloudbackend/backend.go`, `server.go` and new `browser.go` — expose same-origin, no-store `GET /api/browser/profile` on both profiles. The standalone response contains only the profile enum and uses the existing host policy. Cloud returns `profile: "cloud"`, the configured exact issuer, publishable key and derived standard Data API RPC URL. Add `GET /api/cloud/v1/browser/session` using `authenticateREST` to return only the verified email. Mount the shared static handler only for browser paths. Preserve unknown API and metadata 404 behavior instead of falling through to the SPA. Use existing browser headers, extending `connect-src` only to the parsed HTTPS issuer origin on Cloud browser responses. Keep standalone CSP unchanged. Use no-store for dynamic responses and shell links and continue immutable hashed asset caching. The SPA owns `/oauth/consent` deep links.
- [x] `platform/cmd/loomspan-cloud/main.go`, `platform/internal/buildtool/main.go`, `pipeline.go`, `runner.go`, `pipeline_test.go` and `platform/README.md` — reuse pinned toolchain, npm install, browser type-check/test and asset generation/manifest verification stages for `build-cloud`, then link the Cloud command with the version from the same Framework pin. Preserve standalone build and package order. The production Cloud command opens and verifies `webassets.Embedded()` before listening, passes the verified assets to its composition, and keeps version and config inspection flags usable without starting HTTP. Docker already copies only the binary, so no browser files are needed in the runtime image. Verify both builds from a clean generated-asset state.
- [x] `platform/web/src/main.tsx`, `app/routes.tsx`, `app/modules.tsx` and `vite.config.ts` — bootstrap the same-origin profile before choosing the shell. Keep `BrowserSessionProvider`, pairing-fragment handling and diagnostics routes exclusive to standalone. Use typed profile selection with a Cloud module contribution list so grouped Cloud navigation and route registration remains available for PR 2.3.10. Cloud can start with the sign-in/home and consent routes, without application browsing. Bootstrap network failure shows retryable startup and never mounts the other profile. `/api/browser/profile` continues to work through the existing standalone loopback development proxy.
- [x] `platform/web/package.json`, `package-lock.json` and new `platform/web/src/cloud/auth.ts`, `CloudSessionProvider.tsx` — pin the official standalone `@supabase/auth-js` at `2.119.2` and instantiate one lazy Cloud-only GoTrueClient per page with the exact issuer URL, explicit `apikey`, `persistSession` and `autoRefreshToken`, and `detectSessionInUrl: false`. Use `signInWithOtp` and `verifyOtp({ email, token, type: "email" })` for both screens. The SDK owns normal refresh/persistence, including its cross-tab session coordination. Let browser APIs send the session access token as a Bearer with same-origin fetch. Admit a restored or newly acquired browser session only after `GET /api/cloud/v1/browser/session` verifies it and returns the displayed email. A confirmed invalid/expired session that cannot renew returns to code sign-in. Temporary network or issuer errors keep the request retryable without prematurely discarding refresh state or acting as an unauthenticated session. Share this provider and auth fetch with future browser application routes. [Pinned Auth client](https://github.com/supabase/supabase-js/blob/v2.119.2/packages/core/auth-js/src/GoTrueClient.ts#L382-L482) · [Verify email OTP](https://supabase.com/docs/reference/javascript/auth-verifyotp)
- [x] `platform/web/src/cloud/CloudSignInPage.tsx`, `CompanionConsentPage.tsx` and `auth.ts` — accept one `authorization_id` query parameter matching `^[a-z2-7]{32}$` as received, without case normalization. Read no client identity from URL or storage. POST only that handle to the fixed issuer RPC with the publishable key, no user bearer, no redirects and no cache. Render the label as text with the explanation about current permissions. Show one same-tab email/code flow with **Sign in and connect**, or the locally verified email with **Connect [name]**. Cancel stale UI responses when the handle, user or tab route changes. When the user submits, verify OTP if needed, obtain the locally verified browser identity, refresh the pending name as necessary to refuse a stale changed label, then call `oauth.getAuthorizationDetails` through the SDK. If the issuer returns a prior-grant `redirect_url`, use it only after the explicit submit. Otherwise check that the details match the pending authorization and label, then call `oauth.approveAuthorization` with browser redirect suppressed until the response is handled. Follow only the issuer-returned registered callback via same-tab navigation, accepting HTTPS and HTTP loopback URLs used by the issuer and lightweight client. Never turn a query-supplied target into a redirect or copy a token. Disable duplicate submits while a request is outstanding. On expired requests ask the user to restart the connection. On a transient outage present retry without automatically consenting after refresh. If OTP succeeded before a transient consent error, retain the browser session and allow the signed-in Connect attempt without demanding another code.

#### Automated verification

- [x] `npm --prefix web run typecheck` and `npm --prefix web test -- src/cloud src/app/routes.test.tsx src/security/BrowserSessionProvider.test.tsx` from `platform/` prove the new Cloud state transitions and existing standalone behavior.
- [x] `go run ./internal/buildtool build-cloud` and `go run ./internal/buildtool build` from `platform/` against materialized inputs. Both profile and shell HTTP fixtures passed. Both linked binaries reported the pinned version, and the standalone binary passed pairing and MCP settings in Chromium.

#### Optional developer checks

- The external suite exercises the same-tab experience with enabled email delivery and the intended live companion. The local implementation and test fixtures exercise both UX paths independently of those live checks.

## Test Strategy

Use Go HTTP tests with the pinned SDK and signed TLS issuer fixture for authentication transport, shared discovery and failures, and full signed tests with disposable loopback Postgres for changed access. Exercise actual browser components using deterministic issuer wire responses, including native details and approval paths. Keep browser assets and both profiles under buildtool's manifest verification. Use the pinned self-hosted Auth implementation with its actual SQL and lightweight DCR/PKCE client, then verify the same setup independently on the hosted deployment if authorized. Record independent results instead of attributing fixture results to the hosted service. The browser and REST user token and companion token are separately issued throughout.

## Implementation notes

- The SDK ownership test keeps the Cloud transport and tool registration in
  `internal/mcpadapter/cloud.go`. The Cloud backend owns verification and
  shared application dispatch. Cloud HTTP tests reach the real SDK via
  `internal/mcpadapter/mcptest`.
- The browser uses the Supabase SDK for email code and session lifecycle. Its
  explicit consent operation sends the same Cloud-verified access token to
  the issuer's native details and approval endpoints. A second tab changing
  its current SDK session between those two calls cannot change which
  signed-in identity approves the displayed companion. Replacing the browser
  session immediately ends pending consent for the old identity, including
  when the previous email code still awaits Cloud verification.
- The browser components cover signed-in and signed-out consent against
  deterministic issuer responses. The checked-in opt-in
  `TestConfiguredCloudIssuerOAuth` covers the actual issuer protocol and
  first SDK tool call through Cloud. GoTrue v2.199.0 behind a disposable
  TLS loopback gateway with PostgREST 14.18 passed dynamic registration of
  two clients, code exchange, refresh and cross-interface audience isolation.
  Issuer SQL ACLs and the pending, malformed, unnamed, expired, denied and
  soft-deleted cases passed in a rolled-back transaction. Hosted provider
  compatibility verification belongs to `loomspan-cloud-test-suite` by
  developer decision.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Named browser consent in both states, callback, exchange and first discovery | Cloud profile router, email OTP provider, pending name RPC, native consent, DCR/PKCE and `list_applications` | `CloudSignInPage.test.tsx`, `CompanionConsentPage.test.tsx`, `TestCloudCompanionOAuthFlow` with a lightweight issuer/client |
| Exact string and array audiences, rejection before lookup, refresh vs reauth, current access | HTTP entry verifier, separate audience inputs, shared application calls | `TestCloudMCPAuthentication`, `TestCloudBrowserSession`, `TestPostgresCloudCompanionDiscoveryIntegration` and provider refresh tests |
| Installer-derived URL and profile isolation | Installer origin, exact resource metadata/challenge, explicit browser profile and section separation | `TestCloudMCPMetadata`, `TestCloudBrowserProfile`, installer and buildtool tests, standalone pairing/MCP regressions |
| Hosted and named self-hosted setup verified with DCR/code/refresh plus ordinary REST credential | Dedicated issuer SQL/metadata setup and checked Cloud resource audiences | Separate configured evidence for GoTrue v2.199.0 and hosted Supabase. The developer assigned hosted verification to the external acceptance suite. |
| No cross-interface credentials and issuer availability retry | Reused verifier/key policy, one verified bearer per request, distinct outage handling | Signed fixture matrix, issuer refresh and retry assertions covering both audiences and runtime readiness |

## Risks and Rollback/Recovery

An issuer outage should act as retryable auth failure while Cloud readiness remains unchanged. A missing or mismatched provider hook makes OAuth tokens fail with 401 and leaves ordinary sign-in functional. A provider schema change can break pending name reads without giving the caller access or letting approval fall back to untrusted data. Verify the setup probe before rolling out a different source version. The issuer function and hook are installed independently of Cloud's own Go migrations. There are no deployed customers or data migrations for this change. Preserve the immediately preceding ticket state and its clean commit boundaries.

## References

- [Ticket](../tickets/PR-2.3.3-connect-cloud-users-and-companions.md) · [Research](../research/PR-2.3.3-connect-cloud-users-and-companions.md) · [Authentication contract](../future/roadmap.md#authentication) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md)
- [Supabase hosted OAuth setup](https://supabase.com/docs/guides/auth/oauth-server/getting-started) · [Self-hosted OAuth setup](https://supabase.com/docs/guides/self-hosting/self-hosted-oauth-server) · [Auth custom token hook](https://supabase.com/docs/guides/auth/auth-hooks/custom-access-token-hook) · [Auth v2.199.0](https://github.com/supabase/auth/tree/v2.199.0)
