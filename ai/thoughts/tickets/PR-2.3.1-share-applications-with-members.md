# PR 2.3.1 — Share applications through one membership-aware authorization boundary

## Outcome

An owner can grant Manager or Caller access to an email address before its first sign-in. A non-owner Manager can use the existing publication lifecycle under their own identity.

## Requirements

- Persist per-application memberships in Postgres. Exactly one owner retains ownership. Only Owner manages access. Owner inherits Manager, Manager inherits Caller. Only Manager and Caller are assignable. Use the shared email normalizer (trim and lowercase the full address). Support grants before first sign-in, without invitations or ownership transfer.
- Expose collection discovery as GET /api/cloud/v1/applications alongside the existing create operation. Provide owner-authorized member listing, grant, role change and removal, and signed-user discovery over REST and shared operations for browser/MCP. Discovery returns every accessible application, including Caller-only, with applicationId and namespace both equal to the assigned namespace, the user’s actual role, and stable authenticated documentation URL. Preserve owner/slug creation and repeat semantics.
- Trace every existing Phase 1–2 user-facing operation from entry point through storage, including status, history, packs, staging/validation, Publish and Restart, variables, runtime settings and Invoke. Authenticate at the interface. Only the shared Go operation enforces the declared Cloud permission at admission. Scope subsequent queries and row locks by admitted application, retain transactional/lifecycle checks and attribute changes to the actual actor. Recovery remains ordinary system work. Phase 4 owns deletion and subscription rechecks.
- Invalid user credentials fail before lookup (401). Missing and inaccessible apps share 404. Insufficient role gives 403. An unverifiable check gives retryable 503 before side effects. Authorized management writes and Invoke against Deleting retain their 409 behavior. A successful admission lasts for that ordinary request. Every new poll or retry checks access afresh.
- Append effective access changes to the existing best-effort application operations log with actor, time, affected member and previous/new roles. A failed append is reported operationally and leaves the actual operation outcome intact. Skill-role grants and associated cleanup arrive in the next ticket.

- Start the authorization audit at the [Publish REST entry point](../../../platform/internal/cloudbackend/publication_rest.go), [status lookup](../../../platform/internal/cloudbackend/application_status.go) and [staging row lock](../../../platform/internal/cloudbackend/staging.go). Keep owner lookups for creation and ownership decisions. Once a Manager is admitted, a later storage lookup by owner email must not veto that request. Check Deleting before writing ZIP bytes, allocating a receipt/version, or dispatching Invoke.

## Acceptance criteria

- [ ] Create a membership for a mixed-case, whitespace-padded email before sign-in. A signed fixture for that address discovers owned and shared apps with the correct roles, IDs and docs URLs, and omits inaccessible apps. Exercise actual role change/removal and the resulting history.
- [ ] Call shared services directly and exercise REST. A non-owner Manager stages, validates, publishes, restarts, reads status/history and edits variables/settings. The staged revision identifies the Manager as its actor, confirmed pack history identifies the requesting publisher, and the operations log attributes the action to that user. Preserve the Phase 2 receipt shape. A Caller cannot edit settings and a Manager cannot manage access. Denied requests leave application data, logs, receipt counts and engine dispatch counts untouched.
- [ ] Revoke a Manager after Publish admission. Publish finishes normally and the next status poll returns the same 404 as a missing app. Repeat with a downgrade to Caller. The poll returns 403 and Invoke remains permitted. Exercise unverifiable access and Deleting before side effects.

- [ ] Compare a direct call to the shared settings operation with its public entry point for Owner, non-owner Manager and Caller. For an unverifiable access check, both paths report retryable unavailability and produce zero changes. For a user with no memberships, discovery returns an empty list.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Build on the completed [Phase 2 lifecycle](PR-2.2.12-verify-phase-two-lifecycle.md). [Role and admission rules](../future/go-backend-roadmap.md#application-permissions) · [Access history](../future/go-backend-roadmap.md#application-operations-log) · [Existing REST operations](../future/phase-2-rest-api.md) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes durable memberships, the common authorization boundary and transaction-scoped lifecycle operations.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
