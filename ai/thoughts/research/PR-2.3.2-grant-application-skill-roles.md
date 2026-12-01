---
date: 2026-11-30
repository: loomspan-cloud
branch: main
commit: a43cbe0957977c0dcb4c07c9d13398786d21390d
ticket: ai/thoughts/tickets/PR-2.3.2-grant-application-skill-roles.md
tags: [full-cloud, application-access, skill-roles, invocation]
---

# Application skill role research

## Research Question

How does the current membership boundary admit a user, where does Invoke create trusted engine identity, and what database, history, and test facilities cover skill-role grants and removals?

## Summary

The in-progress PR 2.3.1 code resolves the current Cloud role and application row together, with ownership and assignable roles stored separately. The Go Invoke operation uses that shared access check and sends a verified email with an empty skill-role array. The Java wrapper already converts wire roles into Spring Security authorities and delegates policy to Framework. The checkout has no persisted skill role definitions or assignments.

## Repository State

Inspected `C:/opendev/code/loomspan-cloud` on 2026-11-30 at 17:19 PST. `main` matched `origin/main` at the recorded HEAD. The working tree contained the in-progress PR 2.3.1 implementation and its pipeline artifacts. The anchors below describe that working tree, including new files and uncommitted changes under `platform/internal/cloudbackend`. Its tests and independent review were still in progress. No PR 2.3.2 implementation changes were present during research.

## Current Behavior and Data Flow

### Cloud authorization and membership writes

- `platform/internal/cloudbackend/backend.go:47` registers `POST /api/cloud/v1/applications/{applicationId}/invoke`. `platform/internal/cloudbackend/applications_rest.go:59` authenticates REST credentials before handing the verified identity to a shared operation. `platform/internal/cloudauth/verifier.go:28` holds the email in a private field, and `:162` builds the caller from verified claims. `platform/internal/cloudidentity/email.go:6` implements the trim-and-lowercase normalization used for both the signed identity and owner-submitted email.
- `platform/internal/cloudbackend/applications.go:98` rejects an empty caller identity, asks `applicationStore.findAccessible` for the application and role, and distinguishes absent access, insufficient permission, and an unverifiable store read. The Postgres query at `:128` joins the application to its owner and left-joins only the membership for this namespace and verified email. It obtains the application snapshot and role in one statement. The Owner role is derived from owner email. Manager and Caller are derived from membership rows. `platform/internal/cloudbackend/startup.go:125` wires this store to the shared operations and their operations log.
- `platform/internal/cloudbackend/migrations/00002_owner_applications.sql:2` stores unique owner email and a required owner ID on each application. `platform/internal/cloudbackend/migrations/00009_application_memberships.sql:2` stores assignable roles by `(namespace, email)` and cascades on application deletion. A non-owner from another application cannot satisfy the target application join through an assignment in that other namespace. The owner appears in member listing via a union query, with ownership retained on the application row. [Source](../../../platform/internal/cloudbackend/application_memberships.go#L162)
- `platform/internal/cloudbackend/application_memberships_rest.go:43` authenticates Set Member Role and passes deferred JSON decoding into the shared operation. Remove Member uses the same boundary with an `email` query argument at `:67`. `platform/internal/cloudbackend/application_memberships.go:97` admits both as Owner management writes, normalizes email, and waits for the store result. The shared `admitWrite` at `platform/internal/cloudbackend/application_operations.go:20` also checks the admitted lifecycle state.
- `platform/internal/cloudbackend/application_memberships.go:184` locks the application row in the mutation transaction, checks the immutable owner email, reads the previous role, and commits a membership deletion or upsert. `platform/internal/cloudbackend/staging.go:62` shows the namespace-scoped `FOR UPDATE OF a` and lifecycle check. A same-role update or removal of an absent member returns unchanged. In this snapshot the removal transaction deletes only the membership row. There is no assignment state to clear.

### Invoke, transport, and Framework

- `platform/internal/cloudbackend/invocation_rest.go:19` authenticates the signed REST user and calls `Backend.Invoke` with deferred input decoding. Its input contains `skill` and `input` only. Caller-supplied `caller`, namespace, publication version, and view metadata are ignored by this path. `platform/internal/cloudbackend/invocation.go:30` invokes `admitInvocation` before decoding. `:49` requires Caller and checks Deleting and disabled requests against the admitted application. `:63` checks confirmed publication and engine eligibility before sending one request. The outbound `caller` at `:79` uses `loomspan-cloud`, the verified email and an explicit empty slice for every Cloud role.
- `platform/internal/applicationclient/invocation.go:17` defines `InvokeCaller` with required `issuer`, `subject`, and `roles` JSON fields. `Client.Invoke` at `:49` marshals that request and sends it to the authenticated engine endpoint. Its status projection at `:90` treats a valid known engine rejection such as 403 as a completed exchange with the original status, message, and available session ID and issues. `platform/internal/cloudbackend/invocation_rest.go:79` returns that status and envelope to the caller.
- `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationController.java:43` receives JSON on `/internal/v1/invoke` and requires issuer, subject, and an array of nonblank strings. `InvocationService.java:29` constructs the authenticated principal and gives each role a `ROLE_` prefix if it does not already have it, then calls `SkillTemplate.invoke` under that security context. The wrapper restores the prior context in `finally`. `InvocationController.java:112` maps Spring `AccessDeniedException` to HTTP 403. Its `failureBody` carries the original message and any available failure details. The Cloud operations decide who can invoke the application. Framework decides which skills that caller can execute. [Engine identity and roles](../future/execution-engine-api.md#invocation-identity-and-roles) · [Phase 3 access responsibilities](../phases/go-backend-phase-3-access-and-companions.md#access-control-responsibilities)

### Operations history

- `platform/internal/cloudbackend/application_memberships.go:115` appends history only after an effective committed membership change. `platform/internal/cloudbackend/operations_log.go:16` already has `actor`, `at`, `action`, `name` and `email` fields. Membership entries marshal their prior and new roles with explicit nulls where applicable. `operationsLog.append` at `:55` reports an append failure to the operator logger. `:64` serializes append per namespace and normalizes timestamps to UTC. The management operation retains its committed outcome if the append fails.

## Key Components

| Component | Source evidence |
| --- | --- |
| Current access query and role inheritance | `platform/internal/cloudbackend/applications.go:36`, `:76`, `:100`, `:132` |
| Owner and assignable-role storage | `platform/internal/cloudbackend/migrations/00002_owner_applications.sql:2`, `platform/internal/cloudbackend/migrations/00009_application_memberships.sql:2` |
| Owner-scoped membership management and write transaction | `platform/internal/cloudbackend/application_memberships.go:71`, `:97`, `:184` |
| Direct user admission and engine identity | `platform/internal/cloudbackend/invocation.go:30`, `:49`, `:79` |
| Engine JSON request and Framework authorities | `platform/internal/applicationclient/invocation.go:17`, `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationController.java:55`, `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationService.java:29` |
| Effective-change operations log | `platform/internal/cloudbackend/operations_log.go:16`, `:31`, `:55`, `:102` |

## Affected Areas

| Area | Current behavior and evidence |
| --- | --- |
| Definition and assignment operations | There are no skill-role management routes or shared operations. The Phase 3 wire contract defines GET, PUT, and DELETE under `/skill-roles` and `/skill-role-grants`, specifies Owner as the minimum permission, and gives successful result-free REST changes status 204. Owner membership eligibility is explicit in the ticket. The supported skill role scope is one namespace even for applications sharing an owner. [Discovery and access wire contract](../future/phase-3-api.md#discovery-and-access) · [Application permissions](../future/go-backend-roadmap.md#application-permissions) |
| Membership and role lifecycle | The current role upsert retains the same `(namespace, email)` row. Removal deletes that row under the application lock. The ticket requires transactional removal of related assignments and the same cleanup on role deletion. The phase wire contract also requires an effective `skill_role_revoked` history entry for every affected email and role during either cleanup. [Access history wire contract](../future/phase-3-api.md#access-changes-in-the-operations-log) |
| Request-time identity | Invoke currently captures Cloud permission and settings but has no grant data. The ticket requires this request to retain the admitted skill roles through dispatch. The same signed user on a new request observes revocation. Later integration keys use a distinct identity and asserted roles, and file and execution-view work keeps both direct and integration identity paths. [Integration ticket](../tickets/PR-2.3.4-invoke-with-rotatable-integration-keys.md) · [Invoke ticket](../tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md) |
| Interface delivery | REST is the immediate skill-role interface. MCP skill-role management is scheduled in PR 2.3.5 using the shared operations. The full browser access administration workflow goes to the administration UI workstream. Browser documentation later describes each published entry point irrespective of the viewer's grants, and browser Invoke is scheduled in the V2 playground. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) · [Documentation ticket](../tickets/PR-2.3.7-describe-the-serving-skill-catalog.md) |

## Existing Tests and Fixtures

- `platform/internal/cloudbackend/applications_rest_test.go:75`, `:110`, and `:135` provide a local asymmetric issuer, signed default claims and token generation for any fixture email. `:163` creates the REST runtime with an injected `applicationStore`. The PR 2.3.1 membership REST test in `application_memberships_rest_test.go:9` already checks signed-user discovery admission. Its additional membership and publication evidence was still being added during research.
- `platform/internal/cloudbackend/invocation_integration_test.go:37` runs the production REST router, isolated Postgres and a lightweight engine. Its engine callback at `:82` checks exact trusted caller JSON. Its calls at `:170` include untrusted caller and view fields, and its denial checks at `:186` prove zero dispatch. `platform/internal/cloudbackend/invocation_rest_test.go:36` covers transport admission with injected application access responses.
- `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationControllerTest.java:62` publishes a restricted `reviewer` skill in the Java fixture. It checks a 403 with no roles and success for `reviewer` and `ROLE_reviewer` at `:77` and `:80`. At `:170` it checks the actual Spring authorities with a recording template. `platform/internal/cloudbackend/invocation_java_integration_test.go:21` additionally exercises Go through the packaged Java engine, gated on `LOOMSPAN_TEST_STAGE_ENGINE_JAR` and disposable Postgres. Its fixture currently observes an empty role array at `:122`.
- `platform/internal/cloudbackend/operations_log_integration_test.go:87` runs the production operation-log path under Postgres, and `:273` checks best-effort failure. `platform/internal/cloudbackend/database_integration_test.go:240` documents the disposable loopback fixture requirements in the test gate and `:296` starts the actual backend HTTP server for such tests. The database fixture creates isolated databases under the configured test role. No tests or live services were run in this research step.

## Historical Context

The Phase 1 behavior sent an explicit empty role array for every authorized direct user. The documented transition to Phase 3 changes the source of role names to application grants and preserves the wire shape and Framework enforcement. PR 2.3.1 establishes the preceding membership and admission boundary. [Invocation identity contract](../future/execution-engine-api.md#invocation-identity-and-roles) · [Membership prerequisite](../tickets/PR-2.3.1-share-applications-with-members.md)

## Open Questions

The wire contract defines role names as strings. The Java wrapper requires nonblank strings and maps wire values `reviewer` and `ROLE_reviewer` to the same authority. The pinned Framework commit `f7644166cbd4495f5ff33171f8180bfd2e109424`, `src/main/java/ai/loomspan/internal/security/SkillRoleEvaluator.java:28`, adds its configured prefix to literal policy names. Its `SkillRoleEvaluatorTest.java:36` verifies that a literal policy name `ROLE_SALES` expects `ROLE_ROLE_SALES` with the default prefix. That difference matters for deciding which names the new direct-grant API accepts as wire role names. The contract does not prescribe a role name length or the specific REST error for granting an undefined role or an ineligible email. No product decision was needed to finish the research. [Engine identity and roles](../future/execution-engine-api.md#invocation-identity-and-roles)
