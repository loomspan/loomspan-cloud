# PR 2.3.2 — Grant skill roles within an application and forward the admitted caller

## Outcome

Owners can prepare skill access for a member before sign-in. Framework receives the correct role names when the member invokes, including when that member is an owner or Manager.

## Requirements

- Provide owner-only shared and REST operations to define, list and delete application skill roles and grant, inspect and revoke direct-user assignments. A direct grant requires existing application membership. Use normalized verified emails. Definitions and assignments belong to one namespace, including when two applications have the same owner.
- Changing Manager/Caller membership preserves skill roles. Removing membership clears its grants as part of removal. Deleting a definition removes all its direct assignments in one Postgres transaction. Recreating a role or re-adding a user starts without the former grants. Record effective access changes with actor, affected role/user, action and time in the existing operations log.
- At Invoke admission obtain only the user’s assigned skill roles for that app. Send issuer `loomspan-cloud`, normalized verified email as subject and an array of wire role names (empty is valid). The Java wrapper adds `ROLE_` once to each wire name and Framework enforces entry and child-skill requirements. Cloud roles confer no implicit skill roles. User input cannot supply trusted identity or roles.

- Treat the owner as a member for direct skill grants. An owner may hold zero assigned skill roles. Admission captures the user's current application and skill permissions for this call. A subsequent grant or revocation takes effect on the next invocation. MCP management is delivered by PR 2.3.5 through these same owner-authorized operations.

## Acceptance criteria

- [ ] Grant before first sign-in. Exercise invocation with an assigned role and with none, including for the owner. Inspect trusted engine metadata and verify a normal role-denied skill outcome can propagate. Identically named roles in another app confer no access here.
- [ ] Reject grants to nonmembers and access changes by non-owners before mutation. Verify downgrade preserves grants, removal/re-add clears them and delete/recreate clears all assignments only in the selected app. Verify effective audit entries and isolated history.

- [ ] For the same signed user, invoke with a grant, revoke it, and invoke again. Verify the first engine request keeps its admitted role names and the second carries an empty array. A wire grant of `reviewer` yields `ROLE_reviewer` at the wrapper exactly once.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md). [Permissions and role lifecycle](../future/go-backend-roadmap.md#application-permissions) · [Invocation identity](../future/execution-engine-api.md#invocation-identity-and-roles) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Role deletion, revocation and trusted invocation identity cross persistence and authorization boundaries.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
