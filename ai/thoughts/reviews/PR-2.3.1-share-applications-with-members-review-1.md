# PR 2.3.1 — Code Review, Cycle 1

## Scope and Repository State

Reviewed the unstaged Go, SQL, deployment and test changes against `a43cbe0`, plus the untracked membership implementation, migration, acceptance tests and PR 2.3.1 pipeline artifacts. The index was empty. PR 2.3.2 and PR 2.3.3 artifacts were outside this review.

Traced the production mux, credential verifier and shared operations through application admission, namespace-scoped storage, filesystem writes, publication queue, engine dispatch and operations history. Reviewed the installer-to-runtime public origin path and the existing system recovery entry points.

## Findings

No actionable findings remain in this context after the fixes below.

## Findings Resolved in This Context

### [P2] Report a reserved slug from shared application creation

- Location: `platform/internal/cloudbackend/applications.go:91`.
- Scenario: Repeating Create for the verified owner's slug after its application enters Deleting supplied a successful shared result. REST separately inspected lifecycle state and supplied the conflict.
- Impact: A caller of the shared operation could report successful creation or reuse while the slug was still reserved. The same creation rule would have to be reimplemented at a second interface.
- Evidence: The direct assertion added to `TestPostgresOwnerApplicationsIntegration` failed with a Deleting application, `existing=true` and a nil error. The existing REST assertion demonstrated the required 409 with the application ID and state. [Creation contract](../future/go-backend-roadmap.md#application-creation) · [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- Fix: Return the application snapshot and a Deleting error from shared creation. REST maps that error to the existing conflict envelope.

### [P2] Return the standard startup response for the new REST routes

- Location: `platform/internal/cloudbackend/server.go:83`.
- Scenario: A discovery or member-management request reaches the production server before runtime is ready.
- Impact: The readiness gate intercepted the new paths and sent an unstructured 503 instead of the retryable JSON message used by application operations.
- Evidence: `TestApplicationMembershipStartupResponse` independently reproduced the text/plain 503 for collection GET and members GET, PUT and DELETE.
- Fix: Add those four registered patterns to the startup route gate. The existing shared REST authentication entry point now returns the same startup response used by the prior operations.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Membership persistence, normalization, roles and discovery | `migrations/00009_application_memberships.sql` restricts direct grants to Manager and Caller. `applications.go` reads owner or direct role in one query. `application_memberships.go` lists only accessible apps and builds absolute links from the installation origin. | `TestPostgresApplicationMembershipIntegration` exercises signed Owner, Manager and Caller discovery, pre-sign-in grant, removal, same-role retries, invisible unrelated apps, explicit role nulls and warning on append failure. `TestApplicationMembershipREST` checks individual role minima and credential-before-storage. | Implemented |
| Manager lifecycle and attribution with unchanged Phase 2 shape | `application_operations.go`, `application_status.go` and `invocation.go` admit in the shared service. `staging.go`, `publication_store.go`, `variables.go` and `application_settings.go` preserve transactional state checks and scope storage by namespace. Publication and staging records retain the supplied verified actor. | `TestPostgresApplicationMembershipLifecycleIntegration` exercises signed staging, validation, Publish, Restart, receipt and history reads, exact retained and audit actors, settings and denied writes with database, pack and engine checks. | Implemented |
| Admission survives revocation and downgrade, with Deleting gates | Publish checks membership before its input callback and its queue uses namespace-only storage. Invoke checks Caller and gates Deleting before dispatch. Stage, Publish and owner-managed membership writes recheck lifecycle under the namespace lock. | `TestPostgresApplicationMembershipAdmissionIntegration` pauses a shared Publish after admission, revokes or downgrades through signed REST, and confirms continued Publish plus fresh 404 or 403. It also verifies successful Caller Invoke and no Deleting side effects. | Implemented |
| Owner, Manager and Caller settings parity, unavailable access and empty discovery | A single shared request-toggle operation owns admission and mutation. `writeOperationError` adapts unavailable access and insufficient roles. `ListApplications` gives an empty array for a user with no access. | `TestApplicationMembershipSettingsParity` compares direct and REST use, including a deliberately unavailable admission store with healthy mutation and audit stores. The discovery tests check the empty array. | Implemented |
| Creation repeat and dedicated installation origin | Shared Create preserves owner/slug identity and reports Deleting while REST preserves its status and body. K3s renders HTTPS from the installer hostname into `LOOMSPAN_PUBLIC_ORIGIN`. | `TestPostgresOwnerApplicationsIntegration` checks same-slug repeats, reservations and cleanup. `TestApplicationMembershipPublicOrigin` checks allowed and rejected origins. The PostgreSQL discovery test sets a conflicting forwarded host and still observes the configured origin. | Implemented |
| Browser and MCP delivery | REST and later interface adapters use the shared operations. PR 2.3.3 delivers MCP discovery, PR 2.3.5 delivers MCP membership and management, PR 2.3.7 delivers the documentation route, and PR 2.3.10 delivers the Phase 3 browser workflows. [Phase handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) | This ticket's signed REST and service tests establish the shared behavior used by the subsequent interfaces. | Implemented |

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. The platform prompt and data fidelity rule is unaffected. This change enforces the application boundary before using operation data.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go test ./internal/cloudbackend -run 'TestApplicationMembership|TestApplicationPermission|TestPostgres(ApplicationMembership.*|Migration)Integration' -count=1 -v` — initial independent run, with disposable PostgreSQL.
- FAIL — `go test ./internal/cloudbackend -run '^Test(ApplicationMembershipStartupResponse|PostgresOwnerApplicationsIntegration)$' -count=1` — both new assertions reproduced the findings before the fixes, with disposable PostgreSQL.
- PASS — `go test ./internal/cloudbackend -run 'TestApplicationMembership|TestApplicationPermission|TestPostgres(ApplicationMembership.*|Migration|OwnerApplications)Integration' -count=1 -v` — post-fix run, with the SQL tests executed against disposable PostgreSQL.
- PASS — `go test ./...` — post-fix platform suite with disposable PostgreSQL.
- PASS — `go build -o build/phase3-review1-loomspan-cloud.exe ./cmd/loomspan-cloud` — compiled the Full Cloud entry point.
- PASS — `go run ./internal/buildtool framework-inputs verify` — verified 232 pinned input files.
- PASS — `git diff --check`.

## Residual Risks and Optional Developer Checks

The optional packaged Java integration checks require `LOOMSPAN_TEST_STAGE_ENGINE_JAR`. The local fixture provided real HTTP engine dispatch, observations and causal checks for the Go authorization and lifecycle behaviors in scope. There are no optional developer checks for this ticket.

## Disposition

`fixes-applied`. Run a fresh independent review against the revised working tree.
