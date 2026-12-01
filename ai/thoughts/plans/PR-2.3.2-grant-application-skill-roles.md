# Application skill roles implementation plan

## Overview

- Ticket — [PR 2.3.2](../tickets/PR-2.3.2-grant-application-skill-roles.md)
- Research — [Application skill role research](../research/PR-2.3.2-grant-application-skill-roles.md)
- Outcome — Owners can assign literal, application-scoped skill roles before member sign-in. Invoke captures the effective grants when it admits a verified user and forwards them to Framework.

## Current State

The production path inspected for this plan includes PR 2.3.1 changes awaiting verification and review. Recheck these symbols after its local commit and adapt to final names before implementing. `ApplicationOperations.RequireApplication` in `platform/internal/cloudbackend/applications.go` checks inherited Cloud permission from a single namespace-scoped query. The query derives Owner from `cloud_owners.email` and looks up assignable access in `cloud_application_memberships`. `postgresApplicationStore.changeMember` in `application_memberships.go` serializes mutation on the lifecycle-checked application row. `Backend.Invoke` in `invocation.go` admits Caller before reading the request, then constructs `applicationclient.InvokeCaller` with the verified email and an empty slice.

`InvocationService.invoke` in the Java wrapper currently treats already-prefixed inputs as authorities. The engine contract instead requires adding the prefix to each wire **name** once. Framework's pinned `SkillRoleEvaluator` concatenates the prefix with the literal policy name, so name `ROLE_reviewer` requires authority `ROLE_ROLE_reviewer`. Carry literal identifiers end to end and update the existing wrapper tests that assumed the two names were aliases. [Engine identity and roles](../future/execution-engine-api.md#invocation-identity-and-roles)

## Desired End State

Owner-only REST and shared operations list, define, and delete role definitions and list, grant, and revoke member assignments. Definitions and grants are independent per namespace. Owners participate as implicit members. Removing a member or deleting a definition clears the corresponding grants atomically. Downgrading a member preserves grants. Every effective definition or assignment change produces its contracted best-effort audit entry. A signed user's Invoke forwards only the grants captured at admission. Framework evaluates entry and child-skill policies and can return its ordinary denial to the caller.

## Scope

### In scope

- Postgres schema, owned transactions, common Cloud admission, REST routes, operations history, trusted outbound roles, and Java authority conversion.
- Direct shared operation tests, production REST path with disposable PostgreSQL and signed credentials, and the Java execution engine tests.

### Out of scope

- PR 2.3.5 exposes these shared administration operations through MCP. The administration UI workstream delivers browser role management. The V2 playground uses the same Invoke permission and operation. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)
- PR 2.3.4 owns integration identities and asserted grants. PR 2.3.8 adds the MCP and file Invoke entry points. The shared admission and engine caller representation established here support those follow-ups. [Integration ticket](../tickets/PR-2.3.4-invoke-with-rotatable-integration-keys.md) · [File Invoke ticket](../tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md)

## Active Project Guardrails

None recorded in [Design Lens](../design-lens.md). Respect the platform instructions on breaking contracts directly and preserving invocation and diagnostic content exactly.

## Impact and Risk Analysis

- A later role lookup after Cloud admission could use a different grant state. Return Cloud role and requested grants from one SQL statement and carry the admitted slice through dispatch. An error in the combined check fails closed with the existing retryable access response before dispatch.
- Membership removal and grants can race. The same namespace row lock serializes every membership and skill-role write, including grants to the implicit owner. Constrain each assignment's definition with a composite foreign key and delete grants together with their owning member or role. Use a consistent read for eligible-member grant listing.
- Separate audit writes could hide partial cleanup. Return the actual deleted assignments from the committed transaction and attempt an entry for each. The existing operator warning and best-effort outcome apply independently of file access.
- Distinct role literals must remain distinct in Framework. Prefix every literal exactly once and update assertions that previously passed already-prefixed authorities as role names.

## Implementation Approach

Keep application ownership on the application row and assignable memberships in their existing table. A foreign key to assignable memberships alone excludes the implicit Owner. Instead, enforce eligibility under the same application-row lock used by membership mutations and constrain assignments to definitions with a composite foreign key. Use the shared application operation as the single admission layer. REST authenticates and decodes transport inputs through `operationInput`. MCP can call the same operation with `inputValue` in its delivery ticket.

Accept literal case-sensitive names, preserving internal and surrounding whitespace when the string has a non-whitespace character. Reject NUL and blank names before SQL. Use the existing 256 UTF-8-byte application name convention to bound indexed name fields and reject malformed UTF-8 on typed input. Normalize email with `cloudidentity.NormalizeEmail`, and reject blank or NUL email values. Treat missing referenced member or definition on a grant and missing member on a grant listing as 404 inside the admitted application. Remove, revoke, and repeated define/grant requests are idempotent. Use `400` for malformed input and existing shared outcomes for application-level errors. [Phase 3 wire contract](../future/phase-3-api.md#discovery-and-access) · [Existing application-scoped lookup errors](../future/phase-2-rest-api.md)

## Phase 1 — Persist and manage application roles

### Changes

- [x] `platform/internal/cloudbackend/migrations/00010_application_skill_roles.sql` — add `cloud_application_skill_roles` keyed by `(namespace, name)` with an application FK and delete cascade. Add `cloud_application_skill_role_grants` keyed by `(namespace, email, name)` with composite FK `(namespace, name)` and delete cascade, plus an index `(namespace, name, email)` for deletion by role. Use `COLLATE "C"` for scoped text and enforce nonblank stored values and the role byte limit. Preserve earlier migration numbering.
- [x] `platform/internal/cloudbackend/application_skill_roles.go` and `applications.go` — add `ApplicationOperations.ListSkillRoles`, `DefineSkillRole`, `DeleteSkillRole`, `ListSkillRoleGrants`, `GrantSkillRole`, and `RevokeSkillRole` with typed results and inputs. Each list calls `RequireApplication` with `OwnerPermission`. Each mutation calls `admitWrite` with `OwnerPermission` before decoding. Keep semantic validation, typed reference errors and the existing bounded DB context in the shared operations. Return sorted arrays including `[]` for no roles, and normalized `email` in the grant listing.
- [x] `platform/internal/cloudbackend/application_skill_roles.go` — implement the Postgres queries scoped by admitted namespace. Define and grant use conflict-safe inserts that report whether a row changed. Grant uses a locked application row while checking the owner email or the assignable membership, then checks the definition. Grant listing obtains eligibility and the assignment list in the same SQL snapshot. Revoke deletes the selected row. Delete locks the application, deletes and collects grants with `RETURNING`, and deletes the definition within the transaction. Reuse the common lock's `Deleting` check for all writes. Update test doubles of `applicationStore` for its new methods.
- [x] `platform/internal/cloudbackend/application_memberships.go` — extend `postgresApplicationStore.changeMember` and its test doubles to return the previous role, whether it changed, and the skill roles cleared by committed removal. On membership deletion only, delete and collect `(namespace, email)` grants in the same transaction. Append the membership entry and one `skill_role_revoked` per affected role after commit. Use `operationLogEntry` fields `Name` and `Email` for explicit and implicit grant changes. Definition deletion logs the definition change and one revocation per removed member. Emit no entries for no-ops or unsuccessful transactions.
- [x] `platform/internal/cloudbackend/backend.go` and `application_skill_roles_rest.go` — register GET/PUT/DELETE at `/skill-roles` and `/skill-role-grants` under the existing Cloud application routes. Authenticate before invoking the corresponding shared operation. Use bounded `application/json` bodies for PUT and exact single-value URL query parameters for relevant GET/DELETE, with 204 for successful writes. Reuse `writeOperationError` for the common outcomes, map typed missing references to scoped 404s, and report subsequent database failures through the operator logger and retryable 503.
- [x] `platform/internal/cloudbackend/database_integration_test.go` and `application_skill_roles_integration_test.go` — update fixed migration expectations and add isolated PostgreSQL tests for lifecycle, authorization, namespace isolation, scoped errors and audit, including member removal and definition deletion covering all affected assignments.

### Automated verification

- [x] With disposable PostgreSQL configured, from `platform/` run `go test ./internal/cloudbackend -run '^(TestPostgresMigrationIntegration|TestPostgresApplicationSkillRolesIntegration|TestPostgresApplicationMembershipIntegration)$' -count=1 -v`. Verify that the tests execute the database path and assert exact effective audit entries.

### Optional developer checks

- None.

## Phase 2 — Snapshot and forward admitted identity

### Changes

- [x] `platform/internal/cloudbackend/applications.go` — extend the private access result and `applicationStore.findAccessible` with an option for an invocation grant projection. Retain the same shared verified caller, role validation, and permission error mapping for all operations. Query the application, actual Cloud role, and ordered grants with a single statement and a correlated JSON array projection for the invocation mode. Use an explicit empty array when no grants qualify. Ordinary application checks can omit the grant projection. If scan or decoding fails, report `ErrApplicationAccess`. Adjust existing store fakes and rejection tests to match the signature in place.
- [x] `platform/internal/cloudbackend/invocation.go` — capture the admitted app and grants before reading the input. Build the trusted `applicationclient.InvokeCaller` with `loomspan-cloud`, the verified normalized email and the captured roles. Carry it by value to `dispatchInvocation` and never reread grants there. Preserve Deleting, disabled, unpublished and unavailable-engine behavior and existing result, error, and dispatch logic.
- [x] `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationService.java` — always construct `new SimpleGrantedAuthority("ROLE_" + role)` from each literal wire role. Keep identity binding, observer routing, and security context restoration. `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationControllerTest.java` — assert `reviewer` maps to `ROLE_reviewer`, `ROLE_reviewer` maps to `ROLE_ROLE_reviewer`, and a prefixed literal alone cannot satisfy the unprefixed policy. Retain success and normal denial through the actual Framework test skill.
- [x] `platform/internal/cloudbackend/application_skill_roles_integration_test.go` and applicable existing Invoke tests — exercise a pre-sign-in assigned Manager or Caller, a verified Owner with zero grants and then a grant, and same role name in a second application with independent assignment. Capture trusted data at the engine endpoint. Revoke a role after first admission before dispatch and verify the first call retains the role, then invoke as the same user and observe an explicit empty array and the normal engine role-denied response.

### Automated verification

- [x] From `platform/`, run `go test ./...` and the disposable PostgreSQL command in the testing plan. Verify the role tests execute and existing Phase 1–2 authorization and invocation behavior stays covered.
- [x] From `execution-engine/`, run `mvn --offline --batch-mode --no-transfer-progress -Dtest=InvocationControllerTest test` with Java 21 and the locked Framework version available. The Java test exercises real entry-point enforcement for the unprefixed and prefixed literals.

### Optional developer checks

- A pinned wrapper and disposable database can additionally run the existing `TestInvokeRealJavaIntegration` as a packaged smoke. Its baseline covers the role-free owner and response projection. The new signed REST and Java policy tests independently cover the explicit role acceptance criteria.

## Test Strategy

[Testing plan](PR-2.3.2-grant-application-skill-roles-testing.md) uses the actual REST router, signed fixture issuer and isolated Postgres for persistence and permission behavior. It uses a controlled lightweight authenticated engine for admission timing and trusted payload capture and the existing Java controller harness for Framework restriction and exact authorities.

## Implementation Evidence

- Verified the planned prerequisite symbols at commit `9464c02`. Added all six skill-role routes to the normal retryable startup response path.
- The role request parser reuses the existing strict Unicode escape validation. An unpaired surrogate fails before storage so it cannot turn into a different role name during JSON decoding.
- Used a disposable loopback Postgres instance and an offline Maven reactor at the exact Framework input commit `f7644166cbd4495f5ff33171f8180bfd2e109424`. The project's default Maven cache held an older build under the same snapshot version. The exact-pin reactor supplied the expected execution APIs without modifying that cache's starter.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Pre-sign-in grants, assigned and empty roles including Owner, normal role denial, application isolation | Role/grant schema, implicit Owner eligibility, combined Invoke projection and unchanged result propagation | `TestPostgresApplicationSkillRolesIntegration`, `TestPostgresInvokeSkillRolesIntegration`, `InvocationControllerTest` |
| Reject nonmember grants and non-owner management, preserve on downgrade, clear on membership/definition removal and audit only effective effects | Owner admission, locked transactions, change results collected before commit and namespace-scoped best-effort logs | `TestPostgresApplicationSkillRolesIntegration` checks signed and direct shared authorization, membership/grant lifecycle, cross-app state, audit payloads and no-op behavior |
| Revoke after admission, fresh call sees empty array, exact Java prefix | One statement and immutable admitted caller, literal authority construction | `TestPostgresInvokeSkillRolesIntegration` with controlled request input, `InvocationControllerTest` with both distinct literal names |

## Risks and Rollback/Recovery

The repository is pre-release. Apply the additive Goose migration and modify the internal role interpretation and all known Java test callers together. Roll back source only as part of a development reset with a disposable database. Application mutations commit atomically and a failed audit append is observable in the operator log. No configured issuer or live companion is needed for this ticket.

## References

- [Phase 3 wire contract](../future/phase-3-api.md#discovery-and-access) · [Access history fields](../future/phase-3-api.md#access-changes-in-the-operations-log)
- [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Operations log](../future/go-backend-roadmap.md#application-operations-log) · [Invocation identity](../future/execution-engine-api.md#invocation-identity-and-roles)
- [Membership store](../../../platform/internal/cloudbackend/application_memberships.go) · [Invoke](../../../platform/internal/cloudbackend/invocation.go) · [Wrapper](../../../execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationService.java)
