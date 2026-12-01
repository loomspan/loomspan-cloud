# PR 2.3.3 Code Review — Cycle 2

## Scope and Repository State

Reviewed Full Cloud browser sign-in, named companion consent, issuer configuration, HTTP MCP discovery, and standalone profile separation against `0775c06`. The review included the ticket's tracked and untracked implementation, tests, configuration, and build changes. Other tickets' plans and worktrees were outside scope. The developer moved hosted issuer verification to `loomspan-cloud-test-suite`.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle changed only the review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Named signed-in and signed-out consent, with same-tab callback and first discovery | `platform/web/src/cloud/CompanionConsentPage.tsx` resolves the issuer name before showing controls. `CloudSessionProvider.tsx` binds interactive verification and pending consent to the verified session. `auth.ts` sends the same verified browser token for issuer details and approval and accepts only the issuer's supported callback URL. `platform/internal/cloudbackend/mcp.go` delegates discovery to the shared application operation. | `platform/web/src/cloud/auth.test.tsx` covers both consent paths, direct OTP sign-in, callback validation, expiry, and session replacement while consent or OTP verification is pending. The configured local issuer test recorded in the testing plan exercises actual code exchange, refresh, and first MCP discovery. | Implemented |
| Exact per-interface audience, identity verification, retryable issuer failure, and fresh application access | `platform/internal/cloudbackend/browser.go` uses the same authenticated admission as REST. `mcp.go` passes the installed MCP resource as the expected audience. `platform/internal/cloudauth/verifier.go` checks signature, issuer, expiry, audience and verified email before access lookup. | `TestCloudBrowserSession`, `TestCloudMCPAuthentication`, verifier cache and deadline tests, and `TestPostgresCloudCompanionDiscoveryIntegration` exercised the browser and native MCP entry points and observed fresh membership with the same companion credential. | Implemented |
| Canonical resource metadata and profile separation | `platform/deploy/k3s/install.ps1` supplies the public origin. Cloud derives the bearer challenge and metadata without request-provided authority. `platform/web/src/app/BrowserBootstrap.tsx` chooses the browser provider and route set from the serving profile. `platform/internal/buildtool/pipeline.go` verifies assets before linking Full Cloud. | `TestCloudMCPMetadata`, `TestCloudBrowserProfile`, buildtool and installer tests, and the browser bootstrap, route, and standalone session suites passed. The implementation testing plan records both packaged profile builds and the standalone Chromium regressions. | Implemented |
| Named self-hosted issuer produces ordinary and companion credentials that remain isolated through refresh | `platform/deploy/k3s/supabase-cloud-auth.sql` sets the canonical audience for issuer OAuth user grants and exposes only a live pending handle's name through the narrowly granted RPC. `platform/deploy/k3s/README.md` documents the issuer setup and opt-in fixture. | The implementation testing plan records passing provider verification with GoTrue v2.199.0 and PostgREST 14.18, including registration of two clients, code exchange, refresh, audience isolation and RPC predicates. The current cycle reran the signed Go and browser checks. | Implemented |
| Hosted compatibility and live companion acceptance | The governing ticket assigns these checks to `loomspan-cloud-test-suite`. | The documented setup and configured test remain available for the external suite. | Developer-approved handoff |

## Active Project Guardrails

- The design lens records no additional guardrails. Cloud transports use the shared application service and the signed user remains the identity for application access. Companion names stay on consent screens. Browser profile selection preserves the independent standalone credential model.

## Open Questions and Assumptions

None. The existing self-hosted protocol run supports this review because the provider SQL and configured issuer test remain intact. The current browser regressions independently verify the session and consent behavior.

## Verification Results

- PASS — `go test -p=1 ./internal/cloudbackend ./internal/cloudauth ./internal/cloudconfig ./internal/webhost ./internal/mcpadapter/... ./internal/buildtool ./deploy/k3s -count=1` from `platform/` with disposable PostgreSQL.
- PASS — `go test -p=1 ./internal/cloudbackend -run '^TestPostgresCloudCompanionDiscoveryIntegration$' -count=1 -v` with disposable PostgreSQL. The test ran and passed.
- PASS — `npm --prefix web run typecheck` from `platform/` with Node 24.18.0.
- PASS — `npm --prefix web test` from `platform/` with Node 24.18.0 and `VITEST_MAX_WORKERS=2`. All 630 tests in 51 files passed.
- PASS — `git diff --check 0775c06`.
- NOT RUN — `go test ./internal/cloudbackend -run '^TestConfiguredCloudIssuerOAuth$' -count=1 -v`. The handoff includes the passing self-hosted issuer run. This cycle used the signed local Go fixture.
- NOT RUN — `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud`. The implementation testing plan records their packaged results. This cycle verified the current affected Go packages, frontend typecheck and complete browser component suite.

## Residual Risks and Optional Developer Checks

Hosted issuer compatibility, live companion workflows, and real email delivery remain external acceptance checks. The local evidence covers the configured self-hosted issuer and both browser states independently.

## Disposition

`clean`
