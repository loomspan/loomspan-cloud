# PR 2.3.4 — Invoke a single application with rotatable integration keys

## Outcome

An owner can give a calling backend its own stable identity and rotate its secret while calls continue under that identity.

## Requirements

- Add owner-authorized shared and REST operations to create and list named integrations, issue up to two active keys per integration and revoke a selected key. Show the secret once. Store only its verification hash. Use the application’s Postgres data and shared Go operations for issuance and verification. List visible key ID, creation and last-used times. A new key shows null (Never used). Keep an integration with zero active keys. A new integration has a distinct identity.
- Accept the key only at its target app’s REST skill invocation endpoint. Verify credential and scope on each request. An integration authenticates its end users and supplies a nonblank stable subject and role-name array. Go derives issuer from the authenticated integration’s stable ID. Forward asserted role names unchanged, including unknown names, with no Cloud privileges or validation against direct-user role definitions. Preserve ordinary Invoke lifecycle, limits and response rules.
- Advance last-used for the presented key when Go accepts it as an invocation credential, including subsequent skill failure. Concurrent uses retain the latest time. Rejected credentials and wrong scope leave times untouched. Enforce two-key maximum under concurrent issuance. Log effective integration and key access changes with actual actor, time and affected identity, excluding secrets. Integration invocation logging is completed in the history ticket.

- Present the key as `Authorization: Bearer <integration-key>`. Give issued keys a recognizable prefix and route prefixed credentials directly to integration-key verification. An invalid or revoked key returns 401 without a Supabase verification attempt. A valid key for application A sent to another application's Invoke route returns the same 404 as a missing application, before dispatch and without advancing last-used.
- For an integration Invoke, send the assertions in the top-level JSON body, for example `{"skill":"echo","input":{"text":"hello"},"caller":{"subject":"customer-42","roles":["reviewer"]}}`. Require a nonblank string `caller.subject` and a `caller.roles` array of role-name strings. An empty array is valid. Missing or malformed assertions return 400 before dispatch. Go builds the engine caller from the integration’s stable issuer and the asserted subject and roles. A supplied issuer cannot override it. For a signed-in user, ignore the entire supplied top-level `caller` field and construct the engine caller from verified user identity and current application grants.
- The stable integration issuer is distinct from the direct-user issuer `loomspan-cloud`. Key rotation preserves the issuer/subject pair for the same end user. The Owner manages the integration using user credentials; PR 2.3.5 adds those MCP tools. Browser management follows in the administration UI workstream.

## Acceptance criteria

- [ ] Exercise the public bearer and JSON format. Verify the derived integration issuer, asserted subject and roles (including an empty array) at the engine. Missing or malformed assertions yield 400 and zero dispatches. Send the same assertions with a signed-in user token and verify that the engine receives the user's identity and current grants.
- [ ] Present a valid key for A to B’s Invoke route and to a missing application's Invoke route. Verify identical 404 responses, zero dispatches and unchanged last-used. Invalid and revoked prefixed keys return 401 without consulting the Supabase verifier.
- [ ] Owner creates an integration, issues two keys, lists metadata, and cannot obtain the secrets again. A third issuance is rejected. Non-owner Manager and Caller cannot administer keys. Key secrets are absent from persisted records and history.
- [ ] Invoke with each key separately, including skill failure. Inspect stable issuer, asserted subject and exact role names in the engine request. Verify only the presented key advances, including overlapping uses. Reject the key on another app, pack Publish and membership changes before side effects or timestamp changes. Exercise docs and MCP exclusion at the credential boundary here and through the actual endpoints once available (PR 2.3.5, PR 2.3.7 and closeout).
- [ ] Rotate by issuing and testing a second key before revoking the first. Old key fails on its next request. Revoke both, list zero keys and issue a new one under the original identity. Another integration has a different issuer.

- [ ] Race two issuances with one free slot. Exactly one new active key can be returned. Revoking one key leaves the other usable. Verify effective key-management history identifies the actual owner and affected integration/key, and contains no secret.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md), [grant application skill roles](PR-2.3.2-grant-application-skill-roles.md). [Integration keys](../future/go-backend-roadmap.md#application-api-keys) · [Engine identity](../future/execution-engine-api.md#invocation-identity-and-roles) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes credential storage, public authentication and concurrent key lifecycle.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
