# PR 2.3.11 — Verify the complete Phase 3 access and companion workflow

## Outcome

The locally committed tickets work together as a single Full Cloud release slice, with credible evidence for the browser, REST, MCP and integration workflows.

## Requirements

- Close outstanding integration and build breaks from earlier Phase 3 commits. Verify production entry points, shared operations and profile selection together using this repo’s unit, component and lightweight integration checks. Build Full Cloud and Console-only plus affected browser/engine components. Reuse earlier checks rather than duplicating them or creating a new distributed harness.
- Account for every Phase 1–3 user-facing application operation on REST and MCP, including access/key administration, settings, variables, operations and invocation history, pack lifecycle/promotion, documentation and Invoke. Map browser delivery to the Phase 3 workflows, remaining administration UI and V2 playground. Deletion and diagnostic subscriptions/lookup/cleanup belong to Phase 4. Preserve its session ID and filesystem handoff.
- Use the local signed issuer, lightweight Console/engine fixtures and a local HTTP MCP client. `loomspan-cloud-test-suite` owns all live companion selection/setup/testing, real Supabase email sign-in and complex integration tests. Manual cross-phase acceptance is scheduled after the four backend phases. Identify those external checks in the handoff; they are outside this repo’s completion criteria.

- Follow the request through the actual entry points using this repository’s fixtures. REST/browser user tokens use `authenticated`; MCP tokens use the canonical public MCP endpoint URL. Discovery includes Caller applications. Browser consent shows the companion name, invocation history records verified email and interface, and an integration call records authenticated integration ID and asserted end-user ID. A disabled request adds no per-request Go log entry.

## Acceptance criteria

- [ ] Compare the Full Cloud application tools and input schemas returned by `tools/list` with the Phase 3 wire contract, including required and optional arguments and selector rules. As an authorized user, follow the discovery result’s `documentationUrl` through REST and compare its OpenAPI document with `get_invocation_documentation(applicationId)` on MCP.

- [ ] Owner grants a second user Caller access to a published namespace. Using that user’s signed credentials, discover it, read docs, invoke through MCP and REST, then attempt REST Publish. Verify 403. Revoke membership and repeat the same REST request: same 404 as a missing application. Both denials leave Publish receipt and engine dispatch counts unchanged.
- [ ] Account for phase evidence for non-owner Manager admission/revocation, integration key rotation with unchanged issuer, promotion retry and later restaging, current generation docs and disconnect, exact 1,000,000-byte disk round trip, decoded file/count limits and both view modes. Each HTTP MCP size case traverses the Full Cloud endpoint. Reuse PR 2.3.8’s Java multipart evidence. A publish between input preparation and admission is an accepted V1 race, including when the shape changes. Closeout accepts the ordinary invocation outcome without requiring matching generations.
- [ ] Verify the Caller browser documentation and Manager staging/status workflows, independent tab selection, Manager history paging/expiry and standalone profile checks. Run the accumulated applicable suites and both profile builds; fix or explicitly identify any genuine external blocker. Record which automated checks passed and which named live-suite scenarios remain external.

- [ ] Using both active integration keys in turn, verify that only the presented key advances its last-used time on successful authentication for the target Invoke, including skill failure. Present the key on the now-complete docs, MCP and management entry points and against another application. Verify rejection, zero dispatches and unchanged timestamps. Verify browser review/Publish is handed to administration UI and browser Invoke to the V2 playground; neither is an acceptance dependency here.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md), [grant application skill roles](PR-2.3.2-grant-application-skill-roles.md), [connect cloud users and companions](PR-2.3.3-connect-cloud-users-and-companions.md), [invoke with rotatable integration keys](PR-2.3.4-invoke-with-rotatable-integration-keys.md), [manage publications through mcp](PR-2.3.5-manage-publications-through-mcp.md), [promote a retained publication](PR-2.3.6-promote-a-retained-publication.md), [describe the serving skill catalog](PR-2.3.7-describe-the-serving-skill-catalog.md), [invoke skills with files and execution views](PR-2.3.8-invoke-skills-with-files-and-execution-views.md), [inspect application invocation history](PR-2.3.9-inspect-application-invocation-history.md), [discover and stage applications in the browser](PR-2.3.10-discover-and-stage-applications-in-the-browser.md). [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases) · [Interface delivery](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Phase closeout spans public interfaces, build integration and the combined enforcement and lifecycle behavior.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. Close any intermediate build breaks and rerun deferred checks before completing the phase. No remote sync or PR is required.
