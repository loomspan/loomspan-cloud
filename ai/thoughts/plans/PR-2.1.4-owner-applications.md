# PR 2.1.4 Owner Applications Implementation Plan

## Overview

- Ticket: [PR 2.1.4](../tickets/PR-2.1.4-owner-applications.md)
- Research: [Owner applications research](../research/PR-2.1.4-owner-applications.md)
- Outcome: A signed-in owner can create and safely retry creation of a durable Cloud application. Stage, Publish and Invoke can reuse the same authentication and current ownership checks.

## Current State

The checkout is at `e9fb6c8` with the Step 1 research file as the only working-tree change at planning start. `cmd/loomspan-cloud/main.go` calls `Backend.Serve`. Its readiness gate publishes `RuntimeState` after configuration validation, database connection and embedded Goose migrations. The Cloud mux is empty. Reloads replace only reloadable settings and retain the startup issuer and database pool. `cloudidentity.ValidApplicationNamespace` already applies the portable validator and Cloud length rule to a complete namespace. The standalone browser pairing flow and Full Cloud engine observer have independent credentials. [Composition](../../../loomspan-console/internal/cloudbackend/backend.go) · [Startup](../../../loomspan-console/internal/cloudbackend/startup.go) · [Naming](../../../loomspan-console/internal/cloudidentity/namespace.go)

## Desired End State

`POST /api/cloud/v1/applications` reads the verified bearer identity, validates the slug and uses Postgres to create or retrieve the owner/slug pair. The namespace is the database key and both REST identity fields. A new row returns 201 with `existing:false`. A repeat returns 200 with `existing:true`; a reserved Deleting row returns 409 with its application ID, state and message. The shared authorization operation reads the current row for the verified email, grants the owner Manager and Caller, and returns lifecycle and application settings to the authorized consumer. The acceptance trace below identifies the executable evidence for each case.

## Scope

### In scope

- Process-owned issuer verification and cache, reusable verified caller and application operations, Goose business schema and Create REST adapter.
- A reusable HTTPS JWKS and token fixture for local tests and isolated deployment, including a backend-pod reachability check on an authorized isolated deployment.

### Out of scope

- PR 2.1.5 through PR 2.1.7 own the downstream REST routes and the phase-close deployed workflow. Phase 3 owns Cloud UI sign-in, MCP, members and role administration. Phase 4 owns entering Deleting and its cleanup.
- The post-V1 `loomspan-cloud-test-suite` owns real email-code sign-in. The existing PR 2.1.2 and PR 2.1.3 deployment ledgers retain their original checks and prerequisites.

## Active Project Guardrails

None recorded in the [design lens](../design-lens.md). The repository and module instructions govern authentication, access boundaries, pre-release contract changes and verification.

## Impact and Risk Analysis

- **Issuer trust and key rotation.** A process can stay ready during issuer downtime. Trust derives exclusively from the startup issuer and normal HTTPS verification. Key selection and cache refresh must resist algorithm confusion and observe the fixed freshness cutoff, including under concurrent verification. Installer Postgres and engine trust stores belong to their respective clients.
- **Concurrent creation.** Owner allocation and application insert must survive retries and concurrent requests across connections. Uniqueness belongs to Postgres. Transaction boundaries prevent a partly created owner/application pair, and idempotency preserves existing settings and timestamps.
- **Information exposure.** Identity comes from the signed top-level claims. Auth failure occurs before the store is called. An equality comparison of the two authenticated 404 responses covers the nonowner/missing boundary, including Deleting state. Database detail belongs in operator logs and public errors carry a message.
- **Deployment evidence.** Provisioning a local issuer, Postgres and a normal backend process supports complete behavioral checks. The isolated backend Pod still needs its own DNS, HTTPS trust and actual egress evidence. The inherited ledgers contain separate prerequisites for their live checks.

## Implementation Approach

Keep bearer authentication and owned application operations separate from their HTTP adapter. Attach the verifier and store to the startup runtime when the database gate succeeds. The existing reload loop copies those references to later snapshots, so the signing cache survives reload and belongs to the configured issuer for the serving process. Construct the HTTP client without any network I/O. Route Create through the existing mux and readiness gate, using the REST JSON message for this exact operation even before startup completes. Authentication establishes the caller before body parsing or application operations. Future handlers can use the same verifier with their own contract-selected expected audience and call the same application operations. Only REST wires the fixed `authenticated` audience here.

Build the JWKS URL by appending `/.well-known/jwks.json` to the issuer path and retain the configured issuer string for exact signed-claim matching. Supabase documents the issuer-relative path, hosted ES256 and RS256, and sources additional asymmetric algorithms for self-hosted Auth. Accept ES256/P-256, ES512/P-521, RS256, RS512 and EdDSA/Ed25519 from verified public signing JWKs with the same `kid` and matching algorithm, curve and key type. Use the maintained Go JOSE library for compact JWS parsing, key decoding and signature verification. Require a single compact signature, a nonempty string `kid`, a locally allowed `alg`, and eligible public verification keys. Use the key's declared algorithm when present and check signing use/key operations when present. Resolve JWKS only from configuration with a bounded client and response, request cancellation and redirect rejection. [Hosted signing keys](https://supabase.com/docs/guides/auth/signing-keys) · [Self-hosted JWKS](https://supabase.com/docs/guides/self-hosting/self-hosted-auth-keys#verifying-the-setup) · [Auth signing implementation](https://raw.githubusercontent.com/supabase/auth/master/internal/conf/jwk.go) · [Go JOSE releases](https://github.com/go-jose/go-jose/releases)

## Phase 1: Verify Cloud user tokens

### Changes

- [x] `loomspan-console/internal/cloudidentity/email.go` — add the exported `NormalizeEmail` using surrounding whitespace trim and whole-string lowercase. Make the typed verified caller returned by the verifier carry that canonical email for database access and later invocation.
- [x] `loomspan-console/internal/cloudauth/verifier.go`, `jwks.go`, `loomspan-console/go.mod` and `go.sum` — pin `github.com/go-jose/go-jose/v4` at v4.1.9 for JWT/JWK handling. The verifier uses a single immutable successful key-set snapshot and a test-controlled clock. Use the current snapshot if it has a matching key younger than ten minutes. Otherwise fetch once for the verification, atomically replace the complete snapshot on success and timestamp it at completion. Leave the prior snapshot and fetch time intact after failure. Coordinate overlapping refreshes with cancellation-aware per-verifier synchronization so an older result cannot overwrite a newer set and fresh known-key callers can proceed. A successfully fetched empty set is still a set, and an unknown key can cause a later request to refresh again. Count outbound attempts in tests.
- [x] `loomspan-console/internal/cloudauth/verifier.go` — parse only bearer compact JWS, verify against the selected key, then validate exact issuer, required expiry strictly in the future, and exact required audience using the string or array form. Decode the signed top-level `email` and `is_anonymous` with exact claim names and presence/type checks, and require false/nonblank. Return an invalid-credential outcome or an issuer-key-unavailable outcome. A valid key-set response with an absent key is invalid credentials. A known key with an incompatible algorithm or invalid signature also yields invalid credentials, without a second fetch. A required failed fetch, including malformed JWKS or TLS error, is issuer-key-unavailable.
- [x] `loomspan-console/internal/cloudauth/verifier_test.go` and `jwks_test.go` — cover fixed-window expiry, rotation, concurrency, signed claim shape, normal HTTPS and negative TLS cases.

### Automated verification

- [x] From `loomspan-console/`, `go test ./internal/cloudauth ./internal/cloudidentity -count=1` passes and measures fetch counts at the exact expiry edge.

### Optional developer checks

None.

## Phase 2: Persist applications and expose authorized operations

### Changes

- [x] `loomspan-console/internal/cloudbackend/migrations/00002_owner_applications.sql` — add `cloud_owners` (positive bigint generated identity primary key, unique normalized email) and `cloud_applications` (namespace primary key, owner FK, slug, unique owner/slug, creation timestamp, lifecycle, requests enabled, nullable current publication, execution views off and ONERROR trace persistence). Use `Active` as the internal initial state and the contract's literal `Deleting`. Keep the owner independent of application deletion. Validate names through the existing Cloud helper with a single shared 61-character limit for prefix-based diagnostics.
- [x] `loomspan-console/internal/cloudbackend/applications.go` — add a Postgres-backed store and shared application operations. Derive the owner from a verified caller. Use a database transaction and unique indexes for both lookup-or-insert paths. Read the existing owner before attempting an insert to avoid consuming an identity on ordinary repeat requests. At READ COMMITTED, use `INSERT ... ON CONFLICT DO NOTHING RETURNING` and a separate subsequent lookup for a skipped insert so a just-committed competitor is visible. Keep repeat creation read-only with respect to existing business rows. Validate the exact assembled namespace after obtaining the actual owner ID. Compute maximum slug length as 61 minus the byte length of `u<id>-`; return that length in the 400 message when the bound is exceeded and roll back the failed creation. Persist the new row only on successful commit.
- [x] `loomspan-console/internal/cloudbackend/applications.go` — expose `RequireApplication(ctx, caller, namespace, permission)` for Manager and Caller and return the stored application snapshot. Query by namespace and the verified normalized owner email using parameterized SQL on every call. A successful no-row result is the common not-found result. Report a failed lookup as unavailable and retain lifecycle on successful authorization so later handlers can enforce their own 409 contract. Constrain the internal permission type and fail closed if misused. Keep unrelated store failures distinct from not-found.
- [x] `loomspan-console/internal/cloudbackend/database_integration_test.go` and `applications_integration_test.go` — assert the embedded baseline plus business migration inventory and migration upgrade/restart. Reuse the explicit disposable loopback fixture for owner/app uniqueness, stable prefixes across deletion/recreate, defaults, state retention, seeded Deleting and current access.

### Automated verification

- [x] From `loomspan-console/` with explicitly provisioned fixture settings, `go test ./internal/cloudbackend -run '^TestPostgres(Migration|OwnerApplications)Integration$' -count=1 -v` runs both tests without skips.

### Optional developer checks

None.

## Phase 3: Serve Create and deliver the reusable test issuer

### Changes

- [x] `loomspan-console/internal/cloudbackend/backend.go`, `server.go`, `startup.go` and `applications_rest.go` — register only the exact Create POST. Publish verifier and application operations with runtime, with the server's logger available for underlying failures. Use a single JSON object with string `slug`, handling malformed input and invalid slug as 400. Derive the identity exclusively from the bearer verifier. Map auth failures to 401 or 503 before any store call. Map create outcomes to 201, 200 and 409 with the exact REST fields. Use the same JSON error writer for permission results and failed required data reads, and return 500 for unexpected internal errors. Create does not select an engine or write packs.
- [x] `loomspan-console/internal/cloudbackend/applications_rest_test.go` and `cmd/loomspan-cloud/main_test.go` — exercise the actual Create route, readiness gate and shared permission entry point with real signed credentials. Use a test-only permission route or direct adapter inside tests to verify status and byte equality while keeping the public route set limited to Create.
- [x] `loomspan-console/internal/testissuer/`, `loomspan-console/deploy/k3s/testissuer/main.go` and `loomspan-console/deploy/k3s/testissuer/README.md` — deliver a fixture with generated local asymmetric signing key, distinct owner/nonowner email claims, bounded token lifetimes, JWKS at the configured path and a hostname-valid HTTPS server. Provide a serve/mint workflow usable locally or from an isolated fixture pod. Keep the signing material in the fixture and expose only the public keys over HTTP. Mint for the test runner through a local invocation or scoped fixture exec and capture the bearer without displaying it. Support issuer unavailable/recovered and key replacement without replacing the backend. Document repeatable isolated pod Service/DNS and SAN setup, needed trust files, and their mount in the isolated backend only. Linux fixture trust can use a read-only combined PEM file selected with `SSL_CERT_FILE` in that backend container. Leave the normal system-root verifier and production manifests intact.

### Automated verification

- [x] From `loomspan-console/`, `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudauth ./internal/cloudidentity ./internal/testissuer ./deploy/k3s/...` passes; the explicit database run also exercises the composed path.
- [x] `go test ./...`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool build-cloud` and the targeted race run in the testing plan pass. Build and run a production artifact with local HTTPS and real Postgres to confirm system trust and mounted config integration.
- [x] In an authorized isolated deployment, prove the backend Pod reaches the named HTTPS service through the ordinary verifier and the same Pod/process returns 503 while the issuer is offline and 201 after recovery. Record that separately from local behaviors. See the [testing plan](PR-2.1.4-owner-applications-testing.md#required-verification-in-an-authorized-isolated-deployment).

### Optional developer checks

None. Hosted sign-in and the full deployed Create-to-Invoke workflow have their assigned downstream owners.

## Test Strategy

Use deterministic clocks for the 9:59/10:00 transition, locally signed tokens for actual claim and signature checks, spies only at the persistence and downstream boundaries for sequencing, and disposable native Postgres for transaction and restart evidence. Validate fixture packaging and TLS with the real process before the authorized deployment check. [Testing plan](PR-2.1.4-owner-applications-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Trusted HTTPS fixture with local asymmetric signer and owner/nonowner tokens reachable from the backend Pod | Shared fixture, installer-specific test instructions and configured JWKS client | `TestIssuerFixtureHTTPS`, packaged local process and authorized deployed probe |
| Offline empty cache keeps Go ready, 503 precedes app access, same process recovers to 201 | Startup runtime and verifier request ordering | `TestCreateApplicationIssuerRecovery`, packaged local process and deployed probe |
| Fresh at 9:59, refresh and fail at 10:00, recovered fetch opens new window | Immutable key sets timestamped only on successful fetch | `TestVerifierKeyCacheWindow` |
| Unknown key refreshes once and returns 503, 401 or verified identity; no app side effects on either failure | Single-refresh verification and auth-before-store route | `TestVerifierUnknownKeyRefresh` and `TestCreateApplicationAuthentication` |
| Required identity claims and ignored metadata | Signed claim parsing and canonical email | `TestCreateApplicationAuthentication` |
| Exact REST audience, trusted issuer and valid expiry; body cannot choose owner | Shared verifier and Create adapter | `TestCreateApplicationAuthentication` and `TestPostgresOwnerApplicationsIntegration` |
| Repeated and concurrent creates, owner isolation, existing state and Deleting conflict | SQL transaction, constraints and shared Create response | `TestPostgresOwnerApplicationsIntegration` |
| Matching identity fields, name boundaries, owner normalization and defaults | Namespace validation and persisted defaults | `TestPostgresOwnerApplicationsIntegration` |
| Owner Manager and Caller, equal missing/nonowner 404, unavailable lookup yields 503 before write/dispatch | Shared authorized application read and status mapping | `TestApplicationPermission` and `TestPostgresOwnerApplicationsIntegration` |

## Risks and Rollback/Recovery

Use the on-request retry path to verify issuer recovery after an unsuccessful fetch. A lost or ambiguous commit response is safe to retry with the same signed owner and slug. The roadmap leaves backend rollback after a newer schema migration outside V1. Retain the applied migration and repair a failed installation through the existing startup migration procedure.

If pod evidence is unavailable after the independent work, record the exact unrun command, actual reason, prerequisite and remaining assertion, and request designation or explicit disposition of this check. The earlier handoffs explicitly defer their own live checks. Carry their open observations forward with their original command, prerequisite and actual status. [Readiness ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) · [Engine observation ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification)

## References

- [Phase 1 REST](../future/phase-1-rest-api.md) · [Go backend roadmap](../future/go-backend-roadmap.md#application-creation) · [Authentication roadmap](../future/roadmap.md#authentication) · [Naming rules](../future/publication-package-format.md#namespace-and-skill-names) · [Phase 1 evidence](../phases/go-backend-phase-1-first-application.md#completion-evidence)
- [Console baseline](../implementation/PR-2.1.1-console-home.md) · [Readiness](../implementation/PR-2.1.2-backend-readiness.md) · [Engine observation](../implementation/PR-2.1.3-engine-observation.md)
