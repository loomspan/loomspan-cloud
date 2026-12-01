# Application memberships and authorization implementation plan

## Overview

- Ticket: `ai/thoughts/tickets/PR-2.3.1-share-applications-with-members.md`
- Research: `ai/thoughts/research/PR-2.3.1-share-applications-with-members.md`
- Outcome: Owners can grant application access before sign-in. A non-owner Manager runs the existing lifecycle with their own identity, and all interfaces share the same admission rules.
- Baseline: `main` at `a43cbe0957977c0dcb4c07c9d13398786d21390d` with the Step 1 research artifact as the only new file.

## Current State

`ApplicationOperations.RequireApplication` in `platform/internal/cloudbackend/applications.go` accepts Caller and Manager permissions and resolves both through `findOwnedApplication`. `Backend.authorizeManager` in `publication_rest.go` runs that query before most management handlers parse inputs. `admitInvocation` in `invocation.go` runs before the REST body is read and independently of `Backend.invoke`. The settings, Stage, Validate, Publish and Restart storage paths call `lockOwnedApplication` in `staging.go`. Status adds a second owner lookup in a repeatable-read transaction. The remaining reads already use namespace-scoped queries. Startup constructs all of these dependencies and the existing best-effort operations log in `startup.go`.

Existing tests establish that application access and Deleting precede payload validation in several REST paths. For example, `publication_rest_test.go` expects retryable 503 for a failed access lookup with malformed content, `pack_history_rest_test.go` expects 404 for a missing or inaccessible application with an invalid selector, and `invocation_rest_test.go` checks that the body remains unread on rejection. Preserve this order.

## Desired End State

One Postgres snapshot resolves application and current role for ordinary admission. Owner includes Manager and Caller. Manager includes Caller. A verified user with no application access receives the missing-app 404. A role below the operation's minimum receives 403. An unavailable check receives retryable 503 and cannot reach input handling or side effects. Every new poll performs its own check. After admission, subsequent SQL is scoped by namespace and may still enforce lifecycle and data consistency. Audit attribution uses the authenticated actor independently of ownership.

Discovery shows owned and shared applications with actual roles, stable namespace IDs and absolute documentation URLs. Access mutations affect only target membership and append an entry only for real changes. Existing create-repeat semantics, receipt shapes, staged validation, engine routing and recovery rules carry forward.

## Scope

### In scope

- Postgres membership definitions, current-role lookup, discovery, member administration and change history.
- Signed REST entry points and transport-independent shared operations for Phase 1–2 lifecycle, settings, variables, history and Invoke. Tests prove behavior through both layers.
- Installer input needed to construct absolute public documentation URLs.

### Out of scope

- Skill-role grants and cascading assignment cleanup, delivered by PR 2.3.2.
- HTTP MCP discovery and management adapters, delivered by PR 2.3.3 and PR 2.3.5. PR 2.3.7 supplies the OpenAPI route, and PR 2.3.10 supplies the discovery, docs, status and staging browser workflow. The administration UI supplies other browser management workflows. V2 supplies browser Invoke. [Phase handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)
- Delete admission and management-drain tracking, diagnostic subscription rechecks, live companion testing and deployed migration compatibility.

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. The repository's [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) applies to the shared API. Use direct signature changes under `platform/AGENTS.md` and the ticket's pipeline notes.

## Impact and Risk Analysis

- An owner filter in a later lookup can veto an admitted Manager or an admitted request after revocation. Conversely, removing those filters without migrating the entry points to shared operations would bypass role checks. Audit each route and ordinary call path together.
- Snapshot reads and row locks protect different invariants. Obtain application state and actual role together for admission. Keep transactional Deleting checks for writes and use repeatable read for status. Never hold a membership lock over ZIP upload, validation, dispatch, engine confirmation or a response wait.
- Derive discovery URLs from trusted installer data. Client-supplied Host and forwarding headers cannot change those URLs. Use the same configured origin as the basis for the canonical public MCP endpoint in PR 2.3.3.
- Membership state changes are authoritative at commit. A best-effort append failure is observable through the operator log and leaves the committed role intact. Preserve JSON null on the missing side of a membership transition and omit membership-only keys for existing actions.

## Implementation Approach

Keep the durable owner on `cloud_applications.owner_id` and store only assignable roles in a separate membership relation keyed by namespace and normalized email. Owner and direct membership share one lookup query. Use the existing `ApplicationOperations` for common admission and access operations, with named shared service entry points wrapping Phase 1–2 behavior where its dependencies live. Each named operation receives a verified caller and exact namespace and declares its own minimum role. Storage helpers accept the admitted namespace, plus the actor only where it is stored or logged.

For routes with arguments currently read after authorization, keep physical HTTP decoding in a small lazy argument reader that the shared operation calls after its admission and any initial lifecycle gates. Allow a typed-value adapter for service or MCP callers. Forward decode errors to their existing response adapters. This keeps the existing 401/404/403/503 and Deleting precedence and avoids a transport-supplied role or a second admission. Read operations with no input use an ordinary typed call. Introduce only the shared code needed to maintain this behavior.

## Phase 1 — Persist and expose application access

### Changes

- [x] `platform/internal/cloudbackend/migrations/00009_application_memberships.sql` adds `cloud_application_memberships` with namespace FK, email, Manager/Caller role check, uniqueness per namespace/email and indexing for email discovery. Keep owner creation and uniqueness as written. Update the embedded migration inventory test in `database_integration_test.go`.
- [x] `platform/internal/cloudbackend/applications.go` extends `ApplicationPermission` with Owner and introduces the contract's string role values. Replace `applicationStore.findOwned` with a query returning the application and its actual role in one read. Match on owner email or direct membership in the target namespace and give owner precedence. Return `ErrApplicationNotFound` for no matching row, a dedicated forbidden error for insufficient role, and `ErrApplicationAccess` for lookup failures. Reject a zero caller before querying. Add a namespace-only application lookup for already admitted reads. Preserve `postgresApplicationStore.create`.
- [x] `platform/internal/cloudbackend/application_memberships.go` defines shared discovery, list members, set role and remove member operations. Discovery queries accessible namespaces in stable order, returns an empty array for zero applications and uses the wire field names. Member listing includes the immutable Owner, with email and actual role for each accessible member of the named application. Mutations require Owner, check Deleting, normalize the target using `cloudidentity.NormalizeEmail`, and reject blank email, unassignable roles and changes to the owner as invalid input. Removing an absent direct member or setting the same role succeeds without a history entry. At mutation time lock the namespace row, recheck lifecycle, and read old membership with the same transaction as the write so concurrent mutations agree on the effective previous/new roles. Leave the remove operation extensible for PR 2.3.2 to perform grant cleanup in the same transaction.
- [x] `platform/internal/cloudbackend/operations_log.go` records effective membership changes as `member_added`, `member_role_changed` or `member_removed` after commit. Capture normalized target email, actual actor and UTC operation time. Encode the two role keys for membership actions, with explicit null where applicable, and preserve other actions' existing JSON. Add a focused decode/re-encode test because log reads parse persisted JSON before returning it.
- [x] `platform/internal/cloudbackend/backend.go`, `applications_rest.go` and `application_memberships_rest.go` register GET on the existing applications path and GET/PUT/DELETE on the members path. Reuse signed verification and existing bounded JSON handling. Apply the shared operation and map 403 alongside the existing errors. Return 204 for successful mutations, including no-ops.
- [x] `platform/deploy/k3s/install.ps1` and `manifests/backend.yaml` pass `https://$Hostname` to the backend deployment as `LOOMSPAN_PUBLIC_ORIGIN`. `platform/cmd/loomspan-cloud/main.go` supplies it to `StartupDependencies`, and `platform/internal/cloudbackend/startup.go` wires it into discovery. Validate an absolute HTTP(S) origin with a host and without credentials, path, query or fragment and require HTTPS in the installer. Tests inject an explicit fixture origin. Use one helper or constant for the `/openapi.json` URL path to carry into PR 2.3.7. An absent or invalid origin cannot yield request-derived links.

### Automated verification

- [x] From `platform`, `go test ./internal/cloudbackend ./cmd/loomspan-cloud -run 'TestApplicationMembership|TestApplicationPermission|TestFullCloud' -count=1` verifies the signed route and direct admission outcomes.
- [x] With the repository's disposable loopback Postgres fixture, `go test ./internal/cloudbackend -run 'TestPostgres(ApplicationMembership|Migration)Integration' -count=1 -v` proves real membership persistence, migration and audit behavior.

### Optional developer checks

- None for this phase.

## Phase 2 — Admit the existing lifecycle in shared operations

### Changes

- [x] Replace `authorizeManager` with a REST helper that resolves runtime and verifies credentials, leaving application role selection to the shared methods. Move existing application-specific error precedence into the shared methods. Update signed test doubles with actual role results and keep existing response-budget middleware.
- [x] `platform/internal/cloudbackend/staging.go` and `staging_rest.go`: shared Stage and Validate admit Manager; use the admitted namespace in `postgresStagingStore.accept` and `selectRevision`. Replace `lockOwnedApplication` with a namespace-only locking query that retains Deleting checks. Use the actor for staged-by only. Expose post-admission staging internally for destination promotion, which will admit its own targets in PR 2.3.6.
- [x] `platform/internal/cloudbackend/publication.go`, `publication_store.go` and `publication_rest.go`: shared reviewed Publish and Restart admit Manager before input and before queue acceptance. `postgresPublicationStore.admit` locks the application by namespace before selection/version/receipt allocation and retains the supplied actor for audit. Shared request-by-ID and latest-operation reads admit Manager, preserving namespace and request ID scopes, 404 for unknown request, and current typed receipt shapes. Recovery and confirmation keep their system work entry points and namespace scoping.
- [x] `platform/internal/cloudbackend/application_status.go` and `application_status_rest.go`: shared status admits Manager and its existing repeatable-read transaction reads the application by admitted namespace before reading the latest operation and last confirmation. Preserve the serving eligibility and settings view.
- [x] `platform/internal/cloudbackend/pack_history.go`, `pack_history_rest.go`, `operations_log.go` and `operations_log_rest.go`: shared history, download and log read operations admit Manager. Scope reads to the admitted namespace and retain strict selector checks, retention handling and audit ordering.
- [x] `platform/internal/cloudbackend/variables.go`, `variables_rest.go`, `application_settings.go` and `application_settings_rest.go`: shared Manager operations read names, set/remove variables and update requests, trace policy and timeout. Put semantic input validation and request-toggle audit decisions in the shared path. Change write locks to namespace-only checks. Keep actor on variable and toggle log entries. Internal variable reads for Publish and validation remain system work. Preserve configured limits and no secret-return behavior.
- [x] `platform/internal/cloudbackend/invocation.go` and `invocation_rest.go`: one shared entry point admits Caller, checks Deleting and requests-enabled, reads validated typed arguments, and uses the admitted application for confirmed-publication lookup and engine dispatch. Keep current response envelope and early body rejection. Eliminate any callable transport path that dispatches without invoking this operation.
- [x] Search every former `authorizeManager`, `lockOwnedApplication`, `findOwnedApplication`, and `RequireApplication` caller and every existing user-facing route. Confirm authorization happens once through a shared named operation. Keep low-level helpers needed by system recovery and test them through existing fixtures as applicable.

### Automated verification

- [x] From `platform`, run `go test ./internal/cloudbackend -count=1` and `go test ./...`. With the disposable loopback fixture, run the focused membership and broader Phase 1–2 lightweight integration checks described in the testing plan.
- [x] Observe non-owner Manager end-to-end, exact actor attribution, signed/direct settings parity, one admission on the in-flight Publish, fresh poll denial after role change, intact Caller Invoke after downgrade and zero side effects for blocked operations.

### Optional developer checks

- None. The later companion and browser integrations have their own delivery and verification milestones.

## Test Strategy

Retain existing fake-store REST cases as regressions for decoding order, signed verification and response shapes. Use verified fixture callers to test shared admission directly. Use disposable loopback Postgres with existing reviewed-pack and engine fixtures for namespace locks, rows, audit serialization and the revocation race. Coordinate the race after admission and before publication storage acceptance so the test detects a second membership lookup or owner-filtered lock.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Grant before sign-in, discovery, role change/removal and history | Membership SQL, discovery rules, signed routes, audit encoder | Signed mixed-case pre-grant, role/URL/list assertions, actual audit entries and no-op behavior |
| Manager lifecycle, actor attribution, blocked side effects | Shared Manager operations, namespace-only SQL, unchanged receipt model | Reviewed-pack lifecycle fixture under Manager identity, direct and signed denials, staged/published and log actor assertions |
| Revocation or downgrade after admission, fresh polls, access unavailable and Deleting | One access snapshot per named operation, namespace-only continuation, locked lifecycle checks | Coordinated admission/accept race, 404 equality, 403 and successful Invoke, untouched files/rows/dispatch counts for blocked requests |
| Owner, Manager and Caller settings parity, empty discovery | Shared settings method and discovered role query | Same signed caller through service and REST, injected access failure and zero mutations, empty arrays |

## Risks and Rollback/Recovery

Keep schema, Go consumers and fixtures in one ticket commit. Existing owner and publication data require no backfill. Pre-release rollback with a disposable database uses the prior schema and commit. The fixture teardown owns its created databases. Existing publication recovery continues operating from persisted namespace and receipt state after a process restart.

## References

- [Ticket](../tickets/PR-2.3.1-share-applications-with-members.md)
- [Research](../research/PR-2.3.1-share-applications-with-members.md)
- [Phase 3 wire contract](../future/phase-3-api.md)
- [Access control responsibilities](../phases/go-backend-phase-3-access-and-companions.md#access-control-responsibilities)
- [Application permissions](../future/go-backend-roadmap.md#application-permissions)
- [Operations log](../future/go-backend-roadmap.md#application-operations-log)
