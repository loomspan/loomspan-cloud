# PR 2.3.3 Code Review — Cycle 1

## Scope and Repository State

Reviewed the unstaged PR 2.3.3 change on `main` against `0775c06`, including the
untracked Cloud browser and MCP implementations, Supabase SQL, fixtures, and
pipeline artifacts. Other untracked ticket plans and research were outside the
review. The developer assigned hosted provider verification to the external
acceptance suite.

## Findings

No actionable findings remain after the fix and re-review.

## Findings Resolved in This Context

### [P2] End the prior browser identity's consent on session replacement

- Location `platform/web/src/cloud/CloudSessionProvider.tsx:101` and `platform/web/src/cloud/CompanionConsentPage.tsx:53`.
- Scenario. Sign-in in a second tab can replace the current browser session while Go is still verifying that identity, or while Go is still verifying an earlier email-code submission. The SDK delivers the new `SIGNED_IN` event in either case.
- Impact. The prior account stayed visible, and its consent could finish and follow the issuer callback during the replacement. The email-code path ignored the replacement event and could start consent for the displaced account even after the newer session was available.
- Evidence. Two local component tests use real SDK auth notifications and hold the browser-identity or consent response open. The first reproduced the stale displayed email and the second reproduced consent for the displaced session.
- Fix. Scope consent to the verified browser identity and abort that scope immediately on session replacement. While verifying a submitted email code, compare the issued access token with subsequent SDK session notifications and restore the current issuer session if a replacement displaced the attempt. Both regressions now require the newer verified identity and reject the stale callback.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Named signed-in and signed-out consent, same-tab code, callback and first discovery | Browser profile, `CloudSignInPage`, `CompanionConsentPage`, issuer-native consent and shared discovery via the SDK adapter | Browser auth component tests and prior configured OAuth protocol run through the real HTTP MCP entry point | Implemented |
| Local verification, interface audience, refresh versus reauthentication and current access | `cloudbackend/mcp.go` and `browser.go` use the shared verifier. The tool dispatches the shared application operation for each call | `TestCloudMCPAuthentication`, `TestCloudBrowserSession`, `TestPostgresCloudCompanionDiscoveryIntegration`, and browser renewal and replacement regressions | Implemented |
| Canonical metadata and profile separation | Installer supplies public origin, bootstrap selects one profile, and buildtool links Cloud with verified assets | `TestCloudMCPMetadata`, `TestCloudBrowserProfile`, installer/buildtool tests and browser bootstrap regressions. The implementation recorded both packaging builds and standalone Chromium checks | Implemented |
| Self-hosted issuer setup with real registration, exchange and refresh | Dedicated issuer SQL, setup guide, exact audience hook and pending-name RPC | Prior configured `TestConfiguredCloudIssuerOAuth` run against GoTrue v2.199.0 and PostgREST 14.18. No issuer SQL or issuer-native protocol code changed in this review | Implemented |
| Hosted provider protocol check | Same recorded protocol remains available to the external suite | Developer reassigned the hosted run to `loomspan-cloud-test-suite` | Handoff |
| Signed token separation and retryable issuer outage | REST/browser and MCP select exact audience independently and reuse Phase 1 JWKS policy | Browser/MCP matrices and backend issuer unavailability plus readiness assertions | Implemented |

## Active Project Guardrails

- Shared application discovery remains available through REST and MCP and is the browser picker path assigned to PR 2.3.10. Browser profile and session routes do no application authorization.
- The companion display name appears on consent only. The application operation receives the verified email, with the companion protocol and issuer credentials kept outside application context.
- None recorded in the design lens.

## Open Questions and Assumptions

None affecting this review. The user identity in this slice is the Cloud-verified normalized email.

## Verification Results

- FAIL before fix — `npm --prefix web test -- src/cloud/auth.test.tsx -t 'replacement sign-in'` reproduced the stale prior signed-in email during a replacement.
- FAIL before the complete fix — `npm --prefix web test -- src/cloud/auth.test.tsx -t 'displaced session'` reproduced the displaced email-code identity continuing to consent.
- PASS — `npm --prefix web run typecheck`.
- PASS — `npm --prefix web test -- src/cloud src/app/BrowserBootstrap.test.tsx src/app/routes.test.tsx src/security/BrowserSessionProvider.test.tsx` with 28 tests.
- PASS — `npm --prefix web test` with 630 tests in 51 files.
- PASS — `go test -p=1 ./internal/cloudbackend ./internal/cloudauth ./internal/cloudconfig ./internal/webhost ./internal/mcpadapter/... ./internal/buildtool ./deploy/k3s -count=1` with disposable PostgreSQL.
- NOT RUN in this review — `go test ./internal/cloudbackend -run '^TestConfiguredCloudIssuerOAuth$' -count=1 -v` against GoTrue. The implementation ran it against the named disposable provider and recorded the result before stopping that fixture. This review changed local browser session cancellation. The signed HTTP, PostgreSQL and browser component paths reran independently.
- NOT RUN in this review — `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud`. The implementation recorded successful profile builds. The review reran browser typecheck, profile tests, and buildtool tests. The combined phase closeout repeats both profile builds.

## Residual Risks and Optional Developer Checks

- The external suite owns hosted issuer compatibility, live companion callback behavior and real email delivery. The opt-in provider check is documented in the deployment guide.

## Disposition

`fixes-applied`. A fresh review context should rerun the two session replacement regressions against the complete ticket change.
