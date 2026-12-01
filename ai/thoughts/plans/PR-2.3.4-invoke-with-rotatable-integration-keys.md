# Rotatable Application Integration Keys Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.3.4-invoke-with-rotatable-integration-keys.md`
- Research `ai/thoughts/research/PR-2.3.4-invoke-with-rotatable-integration-keys.md`
- Outcome. An owner can rotate two separately tracked credentials while requests continue under the same integration identity. Each key works solely for REST Invoke on its application.

## Current State

The inspected source includes the pending PR 2.3.1 implementation and reviews. Its `ApplicationOperations.RequireApplication` and `admitWrite` centralize Cloud permissions. `lockApplication` serializes namespace writes and rechecks lifecycle. `Backend.Invoke` admits a signed Caller before reading the REST body, then checks the confirmed publication and engine eligibility and sends one synchronous request. The signed admission currently derives a verified email and sends empty roles. PR 2.3.2 adds the direct-user role snapshot in this path. PR 2.3.3 establishes a separate signed-user MCP authentication boundary. Verify symbol names, source behavior and migration numbering after the preceding commits, and adopt the delivered interfaces in place.

`applications_rest.go` writes JSON with `Cache-Control: no-store` and maps common authentication and application errors. `backend.go` registers application routes and `server.go` classifies readiness-time application responses. `operationLogEntry` carries the actor, action, time and name and `operationsLog.append` is best effort. Neither the SQL schema nor the shared Go API currently has integrations or keys. [Research](../research/PR-2.3.4-invoke-with-rotatable-integration-keys.md)

## Desired End State

An Owner lists and creates named integrations, issues up to two simultaneously active keys for each, and revokes one key at a time. Creation yields a new stable integration ID. An integration remains listed with an empty keys array when its keys are all revoked. Issuance returns public metadata and the generated bearer exactly once. A later listing supplies only metadata, with `lastUsedAt` explicitly null for an unused key. A successful credential admission advances only that key's timestamp even when its skill returns an error.

On the REST Invoke route, an invalid or revoked prefixed key receives a normal bearer challenge before consulting Supabase, reading the request body or dispatching. A verified key scoped elsewhere receives the ordinary inaccessible-application response. Target-app Invoke authenticates the key and uses its integration ID to derive an issuer, then forwards its supplied subject and role names. Signed users retain their verified identity and current assigned roles. Both enter one shared lifecycle and dispatch path and retain the Phase 1 response behavior. [API key lifecycle](../future/go-backend-roadmap.md#application-api-keys) · [Invoke behavior](../future/phase-1-rest-api.md#invoke)

## Scope

### In scope

- Postgres integration and key persistence, concurrent issuance and revocation, current credential verification and monotonic last use.
- Owner authorization in shared Go operations, four REST administration methods and effective-change history.
- Target-application REST JSON Invoke for a key and preserved signed-user admission. Direct and public verification with local fixtures.

### Out of scope

- MCP integration administration arrives in PR 2.3.5 through the same Owner operations. Browser integration administration belongs to the administration UI workstream. The machine credential restriction to target-app REST Invoke is permanent under the [API key contract](../future/go-backend-roadmap.md#application-api-keys), while the Owner's administration interfaces follow the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).
- PR 2.3.7 delivers application documentation, PR 2.3.8 delivers REST multipart and MCP user Invoke, and PR 2.3.9 records invocation history. Preserve the inputs needed by those delivery paths. [Phase 3 API](../future/phase-3-api.md) · [Phase handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)

## Active Project Guardrails

No project-specific design lens decisions are recorded. The platform preserves submitted domain content and trusted invocation metadata. The ticket explicitly excludes key credentials from storage and history. Use narrow credential DTOs and never place raw bearers in those paths. [Platform agent notes](../../../platform/AGENTS.md) · [Phase 3 access history](../future/phase-3-api.md#access-changes-in-the-operations-log)

## Impact and Risk Analysis

- Key creation and verification have distinct persistence needs. A digest over a random opaque token provides lookup and verification while public key IDs and stable integration IDs stay independent of the token. Separate the issuance and listing DTOs to make credential emission explicit.
- Key admission races with revocation. Serialize verification and the timestamp update on the selected key row and commit before continuing. A subsequent revoke affects the next credential check. The admitted request can complete with its captured identity.
- Multiple API instances can issue keys for one integration. Use database lock ordering and a unique constrained slot to protect the cap. Keep engine and request I/O outside SQL transactions.
- Scope errors must have consistent outcomes. Verify the key before comparing scope, use the same 404 as a missing application, and leave last-used unchanged on bad credentials or wrong scope. Keep operational messages free of raw credential material.
- User and integration identity must stay distinguishable through shared dispatch. PR 2.3.9 will need the integration ID and asserted end-user ID separate from the ordinary engine issuer string.

## Implementation Approach

Use namespace-scoped integration rows and active-key rows. Generate independent random public identifiers with the existing `crypto/rand.Text` convention. Mint a bearer starting with `lsk_` and a canonical raw URL-base64 encoding of 32 random bytes. Persist the SHA-256 digest of the complete token as an indexed unique 32-byte value. Validate the prefix and encoded shape before SQL. Keep the verified integration ID, selected namespace and application snapshot in a private request-scoped principal. Derive the engine issuer as `loomspan-cloud-integration:<integrationId>`. Do not construct a synthetic `cloudauth.Caller` from integration identity.

Serialize administration writes by namespace through `lockApplication`, then identify the integration within that namespace. Model each key as occupying slot 1 or 2 with a unique namespace/integration/slot constraint. Revoke by deleting the active key row; history already carries the visible key ID. For key use, look up by digest in a bounded transaction with `FOR UPDATE` on the key row only. Read the key’s own namespace and compare it with the path, then read its target application snapshot and advance the timestamp on the locked key. A plain application snapshot read avoids taking an application lock while holding the key lock. Update with `GREATEST(last_used_at, accepted_at)`, including an initial null case, and commit before body parsing, lifecycle decisions or dispatch. The recorded event is acceptance of the target-app credential. A later Cloud rejection, such as invalid input, disabled requests or Deleting, preserves its original response and dispatch behavior. No per-request operations history entry is added for key use. [Credential timing](../future/go-backend-roadmap.md#application-api-keys) · [Lifecycle precedence](../future/phase-1-rest-api.md#invoke) · [Invocation logging](../future/go-backend-roadmap.md#application-invocation-log)

Define display names as trimmed nonblank text and honor the existing bounded administration request size. Names are labels and distinct generated IDs disambiguate repeated labels. Return 201 for creation and issuance, 200 for listing and 204 for successful revocation. Return scoped 404 for a missing integration or key, including repeated revocation, and 409 for exhausted key slots with a message telling the Owner to revoke an active key before issuance. These choices follow existing application creation, scoped reference and conflict conventions. [Phase 1 REST API](../future/phase-1-rest-api.md) · [Phase 3 wire contract](../future/phase-3-api.md#discovery-and-access)

## Phase 1 — Store and manage integrations

### Changes

- [x] Add `platform/internal/cloudbackend/migrations/00011_application_integrations.sql`, using the next free Goose version after verifying prerequisites. Create `cloud_application_integrations` with composite namespace/integration ID primary key and the existing application namespace FK with cascade. Create `cloud_application_integration_keys` with composite FK to its integration and cascade, key ID, bounded slot, unique slot and digest, `created_at` and nullable `last_used_at`. Use the existing exact identifier collation and timestamp patterns. Keep the original migrations intact. Update fixed migration expectations in `database_integration_test.go`.
- [x] In `application_integrations.go` and `applications.go`, add `ApplicationOperations.ListIntegrations`, `CreateIntegration`, `IssueIntegrationKey` and `RevokeIntegrationKey`. Use `RequireApplication(..., OwnerPermission)` for listing and `admitWrite(..., OwnerPermission)` before input decoding or any mutation. Use `postgresApplicationStore` for bounded SQL and update its test implementation where required. Namespace-scope every query. For listing, use a single snapshot with a left join and deterministic ordering by integration name and ID and key creation time and ID. Represent empty collections as arrays and use a separate issued-key result with a secret field.
- [x] In the management store methods, take the established application row lock for writes. For issuance, check integration existence and determine the lowest free slot under the lock, insert digest and metadata and return the plaintext only after commit. For revocation, delete by namespace, integration and key ID, with no alternate key affected. A zero-row deletion returns scoped 404. Map expected reference and slot errors at the shared boundary. Unverifiable database access returns retryable 503 without exposing query arguments.
- [x] In `operations_log.go`, add optional `integrationId` and `keyId` fields and append `integration_created` (with `name`), `integration_key_issued` and `integration_key_revoked` after successful commits. Use the verified signed Owner email and effective time. Do not append for a denied, failed or ineffective mutation. Preserve failure logging through the existing best-effort component.
- [x] In `application_integrations_rest.go` and `backend.go`, register `GET/POST /integrations`, `POST /integrations/{integrationId}/keys` and `DELETE /integrations/{integrationId}/keys/{keyId}` under the application's base path. Reuse `authenticateREST`, delayed bounded decoding, `writeOperationError` and JSON responses. Map typed integration errors to scoped 404, exhausted slots to 409 and unexpected store failures to retryable 503. Recognize the new method patterns in the startup response in `server.go`; if the prerequisite replaces the allowlist, verify coverage through its replacement.

### Automated verification

- [x] With disposable PostgreSQL, from `platform/` run `go test ./internal/cloudbackend -run 'TestIntegrationKeyREST|TestPostgres(ApplicationIntegrations|Migration)Integration' -count=1 -v`. Verify Owner-only REST and direct shared behavior, metadata and audit, two-key concurrency, persisted digests, and startup method coverage.

### Optional developer checks

None.

## Phase 2 — Admit and route integration Invoke

### Changes

- [x] In `platform/internal/cloudauth/verifier.go`, extract the existing Bearer header grammar for reuse by REST without changing signature, audience or JWKS verification. In `cloudbackend/invocation_rest.go`, require one valid Authorization header and route an `lsk_` bearer only into the integration branch. Route other Bearer input to the existing signed-user verifier and audience. Keep classification out of user-only management, documentation and MCP authentication paths. Never fall back between authentication methods.
- [x] In `platform/internal/cloudbackend/application_integrations.go`, add a private key verification/admission operation used only by the REST integration branch. After a prefix/encoding check, hash the bearer, lock and read by digest, distinguish expired-by-revocation or invalid credentials (401) from wrong target (ordinary 404), load the verified target application snapshot, advance the correct key monotonically and commit. If lookup/write/commit fails, return the common retryable verification error and prevent dispatch. Log no credential or digest.
- [x] In `invocation.go`, retain `Backend.Invoke` as the signed-user entry point (reconcile with the preceding skill-role implementation). Add an unexported REST integration entry and converge both on one internal operation that applies the same lifecycle, delayed decode, input validation, confirmed-publication lookup, eligibility and synchronous dispatch. Keep the request-scoped verified integration principal distinct from a signed caller. Pass only trusted `applicationclient.InvokeCaller` to the engine transport, with the integration ID still available for PR 2.3.9. Preserve direct-user permissions and the PR 2.3.2 admitted role snapshot. Preserve Deleting and disabled responses before body reading and dispatch. Release the key transaction before any shared routing or engine work.
- [x] Add raw `caller` JSON to `invocationInput` or the corresponding input envelope. For integration calls decode its object locally requiring a nonblank string `subject` and an array of nonblank string `roles`, with explicit `[]` accepted. Distinguish omitted and null arrays/elements from valid strings. Check blankness without modifying any accepted subject or role value, retain order and repetitions, and ignore any issuer field. Do no grant lookup for these assertions. For signed users ignore the raw field entirely, accepting malformed assertion shape when the outer JSON and ordinary Invoke fields remain valid. Keep the 20 MiB raw-body limit in its existing location and count the original assertion bytes unchanged. PR 2.3.8 will reuse this validator for multipart. [Invoke assertions](../tickets/PR-2.3.4-invoke-with-rotatable-integration-keys.md) · [Multipart handoff](../tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md)
- [x] Extend `invocation_rest_test.go` and add `integration_keys_integration_test.go`. Reuse the real REST mux, signed issuer, disposable database and lightweight placement/engine fixture. Exercise wrong route/target, installed MCP user boundary where present, malformed assertions, role snapshots, exact identity, application lifecycle and sustained key rotation.

### Automated verification

- [x] With disposable PostgreSQL, run `go test ./internal/cloudbackend -run 'TestIntegrationKeyREST|TestPostgres(ApplicationIntegrations|IntegrationInvoke|Migration)Integration|TestInvoke' -count=1 -v` from `platform/`. Confirm the SQL cases run and that existing REST and engine routing regressions pass.
- [x] Run `go test ./...` from `platform/` with the same fixture and `git diff --check` from the repository root. See the testing plan for parameterization and evidence.

### Optional developer checks

None.

## Test Strategy

Use the existing route fixture for a red missing-route check and early unauthenticated or bounds checks. Use isolated Postgres through the established test gate for owner checks, persisted metadata, locking, last-used semantics and revocation. Exercise issued bearers through the production REST route and the existing authenticated lightweight engine network boundary to observe admitted identities and actual dispatch. Use the signed issuer to verify ordinary signed identity and role forwarding. [Testing plan](PR-2.3.4-invoke-with-rotatable-integration-keys-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Bearer and assertions, empty roles, malformed rejection, signed assertions ignored | REST classifier, shared admitted invocation, trusted engine caller construction | `TestPostgresIntegrationInvokeIntegration` captures integration and signed-user caller metadata and counts dispatches |
| Wrong and missing app identical 404, invalid/revoked 401 before Supabase | Digest verification plus scope check, route-exclusive prefix classification | `TestIntegrationKeyREST` and `TestPostgresIntegrationInvokeIntegration` exercise classifier and disjoint failure paths, compare whole responses and check last use and dispatch |
| Owner manages two keys, metadata and issuance-only secrets | Shared Owner admission, two constrained key slots, listing DTO and one-time result | `TestPostgresApplicationIntegrationsIntegration` covers REST and shared methods, authorization, row state, digests and audit |
| Both keys advance independently including skill failure and concurrent use; reject outside Invoke | Transactional `GREATEST` and target match, user-only authentication on other operations | `TestPostgresIntegrationInvokeIntegration` captures timestamps, blocks engine when needed, rejects publication, members, integrations and MCP; docs endpoint coverage follows PR 2.3.7 and 2.3.11 |
| Rotation drains the original key, keeps identity after zero keys and distinguishes separate integrations | Stable integration ID, slot deletion on revocation, admitted snapshot for in-flight requests | `TestPostgresIntegrationInvokeIntegration` exercises key reuse, rotation and a separate integration identity |
| Simultaneous issuance into the final slot; accurate audit | Namespace lock, unique database slots, post-commit audit records | `TestPostgresApplicationIntegrationsIntegration` uses distinct requests and an observed lock barrier and inspects actor, time, IDs, action and persisted content |

## Risks and Rollback/Recovery

Versioned SQL starts from a clean or existing development database. The migration creates new tables and needs no compatibility shim. For development rollback use a disposable database. Never rebuild a key secret from its metadata. An interrupted issuance after the database commits may occupy a slot with a secret the client did not receive. The Owner can identify the slot by key metadata, revoke that key and reissue while retaining the integration ID. Credential verification fails closed while Postgres is unavailable. Audit append failure is reported operationally and leaves completed administration writes intact under the existing history contract.

## References

- [Ticket](../tickets/PR-2.3.4-invoke-with-rotatable-integration-keys.md) · [Research](../research/PR-2.3.4-invoke-with-rotatable-integration-keys.md) · [Phase 3 API](../future/phase-3-api.md) · [Phase 3 plan](../phases/go-backend-phase-3-access-and-companions.md)
- [Existing invocation](../../../platform/internal/cloudbackend/invocation.go) · [REST authorization](../../../platform/internal/cloudbackend/applications_rest.go) · [Integration fixture conventions](../../../platform/internal/cloudbackend/database_integration_test.go)
