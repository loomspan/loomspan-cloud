# PR 2.3.3 — Sign in to Full Cloud and connect a named companion

## Outcome

The browser and an MCP client use one Cloud identity. The user authorizes a named client once and it can immediately discover the user’s accessible applications.

## Requirements

- Deliver Full Cloud browser email-code sign-in, session handling, protected-resource/issuer discovery, consent, callback and the authenticated HTTP MCP entry point with application listing. Use the installation’s dedicated Supabase issuer for code verification, OAuth code exchange and refresh. Support hosted and self-hosted deployments under one contract. Keep the shared Console-only profile’s loopback access, local browser pairing and MCP credentials intact.
- In V1, the installation’s MCP endpoint is the only resource served through the dedicated issuer’s OAuth authorization-code flow. All companion clients target that endpoint. Browser and REST use ordinary Supabase user sessions. Supply and document the issuer setup that gives companion access tokens the installer-derived public MCP URL as their audience on both code exchange and refresh, while ordinary session tokens retain `authenticated`. Support dynamic client registration without per-client configuration by the user or operator.
- Signed-out flow shows the requesting companion, explains it acts with current user permissions, and accepts the six-digit email code in the same browser tab via Sign in and connect. A valid browser session shows the signed-in address and Connect [name] for one-click consent. Redirect to the companion callback with the authorization code. The companion exchanges it for its own tokens and automatically calls discovery without token copying or namespace setup.
- Use the existing local asymmetric verifier and Phase 1 signing-key cache/error policy. Verify signature, issuer, expiry and interface audience on every authenticated request. Browser and REST require `authenticated`. MCP requires the canonical public MCP URL derived by the installer. An exact string or matching array element qualifies. Require boolean false is_anonymous and nonempty normalized top-level email. Ignore user-editable identity metadata.
- Supabase session policy governs silent refresh, browser reauthentication and retry on temporary issuer failure. Multiple companions can coexist. Omit companion inactivity policies, personal API keys and bespoke session brokers. The companion name belongs on consent only. Cloud permissions remain in the shared operation. A scoped MCP call explicitly names its namespace.

- Reuse the Phase 1 signing-key policy. Cache keys for ten minutes from the last successful fetch. An empty/expired set or unknown key ID triggers one fetch for that verification. A failed required fetch returns retryable 503, including if the expired set contains the key. A successful fetch without that key returns 401. Issuer availability is independent of backend readiness. The installation requires Confirm Email and verified addresses for every enabled sign-in method.

## Acceptance criteria

- [ ] With local issuer/client fixtures, exercise both consent states, named client, same-tab code submission or one-click connect, callback, exchange, and first discovery using the companion’s own token. Browser sign-in without a companion also works. Discovery shows Owner and Caller apps with their roles and docs URLs.
- [ ] Verify correct string and array audiences on their intended interfaces, rejected wrong/missing audience and foreign issuer, expired or invalid identity claims before lookup/dispatch, and fixture refresh versus reauthentication. A post-discovery permission change is enforced on the next call.
- [ ] Verify installer-derived public MCP URL matches verification and discovery metadata, Full Cloud uses Cloud credentials, and standalone retains local access. The external suite owns the live email sign-in walkthrough with the intended companion after Phase 4.
- [ ] Verify the documented issuer setup against a named self-hosted Supabase Auth version. Use a lightweight OAuth client to complete dynamic registration, code exchange, and refresh. Verify that Go accepts both issuer-produced companion access tokens at MCP and that an ordinary session token with audience `authenticated` succeeds at REST and returns 401 at MCP. Record the setup and results. The developer assigned the same hosted Supabase check to `loomspan-cloud-test-suite`.

- [ ] Use separately issued browser and MCP fixture tokens. A browser/REST-only audience fails at MCP and an MCP-only audience fails at REST. A refreshed MCP token still names the canonical endpoint as its audience. A temporary issuer outage remains retryable. Verify these results with local fixtures; the external suite owns both real signed-in/signed-out sign-in flows.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md). [Authentication and acceptance](../future/roadmap.md#authentication) · [Session renewal](../future/go-backend-roadmap.md#companion-sign-in) · [Phase 1 verifier contract](../future/phase-1-rest-api.md) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Adds a public OAuth/MCP interface, issuer configuration, consent and profile-specific authentication.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
